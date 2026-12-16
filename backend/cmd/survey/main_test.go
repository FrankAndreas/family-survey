package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/frankandreas/family-hub/go/hub"
	"github.com/frankandreas/family-hub/go/hub/fakehub"

	"github.com/frankandreas/family-survey/backend/internal/apitest"
	"github.com/frankandreas/family-survey/backend/internal/db"
)

func TestServeListensOn8000OrTheGivenPort(t *testing.T) {
	cases := []struct {
		args []string
		addr string
	}{
		{nil, ":8000"},
		{[]string{"--port", "8101"}, ":8101"},
		{[]string{"--port=8101"}, ":8101"},
	}
	for _, c := range cases {
		addr, err := serveAddr(c.args)
		if err != nil || addr != c.addr {
			t.Errorf("%v: %q %v, want %q", c.args, addr, err, c.addr)
		}
	}
	for _, bad := range [][]string{{"--port"}, {"--port", "x"}, {"--port", "0"}, {"--port", "70000"}, {"other"}} {
		if addr, err := serveAddr(bad); err == nil {
			t.Errorf("%v: %q, want an error", bad, addr)
		}
	}
}

func TestBackupWritesTheDatabaseOfDatabaseURL(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DATABASE_URL", "sqlite:///"+filepath.Join(dir, "survey.db"))
	conn, err := db.Open(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Setup(conn); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	var out bytes.Buffer
	if err := backup([]string{"-"}, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("SQLite format 3\x00")) {
		t.Error("not an SQLite file")
	}
	for _, bad := range [][]string{nil, {"a", "b"}} {
		if err := backup(bad, &out); err == nil {
			t.Errorf("%v: no error", bad)
		}
	}
}

// A port that is taken ends serve before anything else is begun: the empty database tells that the start wasn't reached.
func TestATakenPortEndsServeBeforeTheStart(t *testing.T) {
	taken, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	t.Setenv("DATABASE_URL", "sqlite:///"+filepath.Join(t.TempDir(), "survey.db"))
	ended := make(chan error, 1)
	go func() { ended <- serve([]string{"--port", strconv.Itoa(taken.Addr().(*net.TCPAddr).Port)}) }()
	if err := within(t, "serve", ended); !errors.Is(err, syscall.EADDRINUSE) {
		t.Errorf("serve: %v, want the port in use", err)
	}
	conn, err := db.Open(databaseURL())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var tables int
	if err := conn.QueryRow("SELECT count(*) FROM sqlite_master").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Errorf("the start ran: %d tables and indexes", tables)
	}
}

// captureLog collects what is logged through the default logger until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	return &out
}

// within is what comes through the channel; the test ends when nothing does.
func within[T any](t *testing.T, what string, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("%s: nothing after 5 seconds", what)
		panic("unreachable")
	}
}

// blocked is a step that tells when it is reached and then waits to be released, at the latest when the test ends.
type blocked struct{ entered, release chan struct{} }

func newBlocked(t *testing.T) (b blocked, release func()) {
	b = blocked{make(chan struct{}), make(chan struct{})}
	release = sync.OnceFunc(func() { close(b.release) })
	t.Cleanup(release)
	return b, release
}

func (b blocked) wait() {
	close(b.entered)
	<-b.release
}

// running is the app of w, serving on an address of its own. stop is the stop signal; ended is what serve returned.
func running(t *testing.T, w *apitest.World, handler http.Handler, grace time.Duration) (addr string, stop func(), ended <-chan error) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	a := &app{conn: w.DB, people: w.People, handler: handler}
	go func() { done <- a.serve(ctx, listener, grace) }()
	return listener.Addr().String(), cancel, done
}

// wantStopping: the app takes no more connections, but hasn't ended, and its database is still open.
func wantStopping(t *testing.T, w *apitest.World, addr string, ended <-chan error) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			break
		}
		conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("still takes connections")
		}
	}
	select {
	case err := <-ended:
		t.Fatalf("ended before its work did: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if err := w.DB.Ping(); err != nil {
		t.Errorf("the database: %v", err)
	}
}

func wantEnded(t *testing.T, w *apitest.World, ended <-chan error) {
	t.Helper()
	if err := within(t, "the end", ended); err != nil {
		t.Error(err)
	}
	if w.DB.Ping() == nil {
		t.Error("the database is still open")
	}
}

func TestARunningRequestGetsItsAnswerWhenTheAppStops(t *testing.T) {
	w := apitest.NewFamily(t)
	survey := w.Create(apitest.Survey{Title: "Ausflug"})
	request, release := newBlocked(t)
	addr, stop, ended := running(t, w, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		request.wait()
		w.Handler.ServeHTTP(rw, r)
	}), 5*time.Second)
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/api/surveys/"+survey, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range w.H[apitest.Admin] {
		req.Header.Set(k, v)
	}
	answer := make(chan string, 1)
	go func() {
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			answer <- err.Error()
			return
		}
		defer r.Body.Close()
		body, err := io.ReadAll(r.Body)
		if err != nil {
			answer <- err.Error()
			return
		}
		answer <- r.Status + " " + string(body)
	}()
	within(t, "the request", request.entered)
	stop()
	wantStopping(t, w, addr, ended)
	release()
	if got := within(t, "the answer", answer); !strings.HasPrefix(got, "200 OK") || !strings.Contains(got, "Ausflug") {
		t.Errorf("answered %s", got)
	}
	wantEnded(t, w, ended)
}

func TestARunningPeopleRefreshIsFinishedBeforeTheDatabaseCloses(t *testing.T) {
	w := apitest.New(t)
	fetch, release := newBlocked(t)
	w.Client.Transport = func(path string, headers map[string]string) (int, []byte, error) {
		fetch.wait()
		return w.Hub.Transport(path, headers)
	}
	logged := captureLog(t)
	w.People.Log = nil // the default: a refresh that meets a closed database would say so
	w.People.InBackground = true
	addr, stop, ended := running(t, w, w.Handler, 5*time.Second)
	w.People.RefreshSoon(hub.Login{Token: fakehub.Token(apitest.Admin)})
	within(t, "the refresh", fetch.entered)
	stop()
	wantStopping(t, w, addr, ended)
	release()
	wantEnded(t, w, ended)
	if logged.Len() != 0 {
		t.Errorf("logged: %s", logged)
	}
}

func TestWhatNeverEndsDoesNotHoldTheStop(t *testing.T) {
	w := apitest.New(t)
	logged := captureLog(t)
	fetch, _ := newBlocked(t)
	w.Client.Transport = func(string, map[string]string) (int, []byte, error) {
		fetch.wait()
		return 503, nil, nil
	}
	w.People.InBackground = true
	w.People.RefreshSoon(hub.Login{Token: fakehub.Token(apitest.Admin)})
	within(t, "the refresh", fetch.entered)
	entered, cutOff := make(chan struct{}), make(chan struct{})
	addr, stop, ended := running(t, w, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
		close(cutOff)
	}), 100*time.Millisecond)
	go func() {
		if r, err := http.Get("http://" + addr); err == nil {
			r.Body.Close()
		}
	}()
	within(t, "the request", entered)
	stop()
	wantEnded(t, w, ended)
	within(t, "the request's end", cutOff)
	if !strings.Contains(logged.String(), "Requests") {
		t.Errorf("logged %q, want a line about the requests", logged)
	}
}
