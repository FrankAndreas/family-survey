package linkfetch

// Port of tests/test_linkfetch.py (the fetch itself; the route's tests are in package api). No test touches the
// network: a fake resolver answers every name with 127.0.0.1 or an address that is never connected to, and an
// httptest server on 127.0.0.1 stands in for the web. The test fetcher allows only 127.0.0.1, which is how the
// address rules are relaxed for it, and dials the server's port for 80 and 443.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
)

const (
	local   = "127.0.0.1" // what the test's "public" addresses are
	private = "192.168.1.5"
)

func TestIsPublic(t *testing.T) {
	for _, c := range []struct {
		address string
		public  bool
	}{
		{"8.8.8.8", true},
		{"2a00:1450:4001:80b::200e", true},
		{"127.0.0.1", false},
		{"10.1.2.3", false},
		{"172.16.0.1", false},
		{"192.168.1.1", false},
		{"169.254.1.1", false},
		{"100.64.0.1", false},
		{"224.0.0.1", false},
		{"0.0.0.0", false},
		{"240.0.0.1", false},
		{"::1", false},
		{"::", false},
		{"fc00::1", false},
		{"fe80::1", false},
		{"ff02::1", false},
		{"::ffff:192.168.1.1", false},
		{"::ffff:127.0.0.1", false},
		// NAT64 (well-known prefix) of a private and of a public address; the local-use NAT64 prefix
		{"64:ff9b::c0a8:101", false},
		{"64:ff9b::808:808", true},
		{"64:ff9b:1::a00:1", false},
		// 6to4 of a private address; IPv4-compatible (deprecated); site-local (deprecated); Teredo
		{"2002:c0a8:101::1", false},
		{"::192.168.1.1", false},
		{"::8.8.8.8", false},
		{"fec0::1", false},
		{"2001:0:4136:e378:8000:63bf:3fff:fdd2", false},
		{"not an address", false},
		// Python 3.14's registry: RFC 9637 documentation space; the reachable exceptions inside the blocks
		{"3fff::1", false},
		{"192.0.0.9", true},
		{"192.0.0.8", false},
		{"2001:3::1", true},
		{"2001:2::1", false},
		{"2002:808:808::1", true},
	} {
		a, err := netip.ParseAddr(c.address)
		if err != nil {
			a = netip.Addr{}
		}
		if got := IsPublic(a); got != c.public {
			t.Errorf("IsPublic(%q) = %v, want %v", c.address, got, c.public)
		}
	}
}

// seen is what the server was sent.
type seen struct {
	Host, URI, UserAgent, Encoding, Authorization string
}

type rig struct {
	f       *Fetcher
	srv     *httptest.Server
	mu      sync.Mutex
	hits    []seen
	lookups []string
}

// newRig is a fetcher whose names resolve through table (a name missing from it does not exist), against a server
// that answers with handler.
func newRig(t *testing.T, table map[string][]string, handler http.HandlerFunc) *rig {
	t.Helper()
	r := &rig{}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.hits = append(r.hits, seen{req.Host, req.RequestURI, req.UserAgent(),
			req.Header.Get("Accept-Encoding"), req.Header.Get("Authorization")})
		r.mu.Unlock()
		handler(w, req)
	}))
	t.Cleanup(r.srv.Close)
	r.f = r.fetcher(table)
	return r
}

func (r *rig) fetcher(table map[string][]string) *Fetcher {
	port := r.srv.Listener.Addr().(*net.TCPAddr).Port
	return &Fetcher{
		resolve: func(_ context.Context, host string) ([]netip.Addr, error) {
			r.mu.Lock()
			r.lookups = append(r.lookups, host)
			r.mu.Unlock()
			texts, ok := table[host]
			if !ok {
				return nil, errors.New("no such host")
			}
			var out []netip.Addr
			for _, text := range texts {
				out = append(out, netip.MustParseAddr(text))
			}
			return out, nil
		},
		allow:    func(a netip.Addr) bool { return a == netip.MustParseAddr(local) },
		dialPort: func(int) int { return port },
	}
}

func (r *rig) requests() []seen {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]seen(nil), r.hits...)
}

func (r *rig) hosts() []string {
	var out []string
	for _, h := range r.requests() {
		out = append(out, h.Host)
	}
	return out
}

var example = map[string][]string{"example.org": {local}}

func ok(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
}

func codeOf(t *testing.T, err error) string {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) {
		t.Fatalf("not a refusal: %v", err)
	}
	code, _ := e.Detail.(string)
	return code
}

func fetch(t *testing.T, r *rig, link string) []byte {
	t.Helper()
	data, err := r.f.Fetch(context.Background(), link)
	if err != nil {
		t.Fatalf("fetch %s: %v", link, err)
	}
	return data
}

func refused(t *testing.T, r *rig, link string) string {
	t.Helper()
	data, err := r.f.Fetch(context.Background(), link)
	if err == nil {
		t.Fatalf("fetch %s gave %q", link, data)
	}
	return codeOf(t, err)
}

func TestFetchesTheBody(t *testing.T) {
	r := newRig(t, example, ok("bytes"))
	if got := fetch(t, r, "http://example.org/bild.jpg?w=1"); string(got) != "bytes" {
		t.Errorf("body %q", got)
	}
	h := r.requests()[0]
	if h.URI != "/bild.jpg?w=1" || h.UserAgent != "family-survey" || h.Host != "example.org" {
		t.Errorf("request %+v", h)
	}
}

func TestRefusesSchemeAndPort(t *testing.T) {
	for _, link := range []string{
		"ftp://example.org/bild.jpg",
		"file:///etc/passwd",
		"http://example.org:8080/x.jpg",
		"https://example.org:8443/x.jpg",
		"http:///x.jpg",
		"kein link",
	} {
		r := newRig(t, nil, ok("x"))
		if code := refused(t, r, link); code != "link_not_allowed" {
			t.Errorf("%s: %s", link, code)
		}
		if n := len(r.requests()); n != 0 {
			t.Errorf("%s: %d requests", link, n)
		}
	}
}

func TestRefusesAHostWithAnyPrivateAddress(t *testing.T) {
	for _, addresses := range [][]string{{local, private}, {private}, {"::ffff:10.0.0.1"}, {}} {
		r := newRig(t, map[string][]string{"example.org": addresses}, ok("x"))
		if code := refused(t, r, "http://example.org/x.jpg"); code != "link_not_allowed" {
			t.Errorf("%v: %s", addresses, code)
		}
		if n := len(r.requests()); n != 0 {
			t.Errorf("%v: %d requests", addresses, n)
		}
	}
}

func TestRefusesAPrivateAddressLiteral(t *testing.T) {
	for _, link := range []string{"http://192.168.1.1/x.jpg", "http://[::1]/x.jpg", "http://127.0.0.1:80/x.jpg"} {
		r := newRig(t, nil, ok("x"))
		// The test fetcher allows 127.0.0.1: the real rules refuse it, as the others
		r.f.allow = func(a netip.Addr) bool { return IsPublic(a) }
		if code := refused(t, r, link); code != "link_not_allowed" {
			t.Errorf("%s: %s", link, code)
		}
		if n := len(r.requests()); n != 0 {
			t.Errorf("%s: %d requests", link, n)
		}
	}
}

func TestTheRealRulesRefuseALoopbackServer(t *testing.T) {
	r := newRig(t, example, ok("x"))
	r.f.allow = nil
	if code := refused(t, r, "http://example.org/x.jpg"); code != "link_not_allowed" {
		t.Errorf("code %s", code)
	}
	if n := len(r.requests()); n != 0 {
		t.Errorf("%d requests", n)
	}
}

func TestAnUnknownHostIsLinkFailed(t *testing.T) {
	r := newRig(t, nil, ok("x"))
	if code := refused(t, r, "http://nowhere.example/x"); code != "link_failed" {
		t.Errorf("code %s", code)
	}
}

func TestConnectsToTheCheckedAddressWithHostAndSNI(t *testing.T) {
	var serverName atomic.Value
	srv := httptest.NewUnstartedServer(ok("bytes"))
	srv.TLS = &tls.Config{GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		serverName.Store(h.ServerName)
		return nil, nil
	}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	r := &rig{srv: srv}
	// The certificate of the test server is for example.com
	r.f = r.fetcher(map[string][]string{"example.com": {local, local}})
	r.f.tlsConfig = &tls.Config{RootCAs: pool}
	if got := fetch(t, r, "https://example.com/bild.jpg"); string(got) != "bytes" {
		t.Errorf("body %q", got)
	}
	if name, _ := serverName.Load().(string); name != "example.com" {
		t.Errorf("SNI %q", name)
	}
	if lookups := r.lookups; len(lookups) != 1 {
		t.Errorf("lookups %v", lookups)
	}
}

func TestAnIPv6AddressIsBracketed(t *testing.T) {
	l, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skip("no IPv6 loopback")
	}
	var host atomic.Value
	srv := &httptest.Server{Listener: l, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		host.Store(req.Host)
		_, _ = w.Write([]byte("v6"))
	})}}
	srv.Start()
	t.Cleanup(srv.Close)
	f := &Fetcher{
		resolve: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("::1")}, nil
		},
		allow:    func(a netip.Addr) bool { return a == netip.MustParseAddr("::1") },
		dialPort: func(int) int { return l.Addr().(*net.TCPAddr).Port },
	}
	got, err := f.Fetch(context.Background(), "http://example.org/x.jpg")
	if err != nil || string(got) != "v6" {
		t.Fatalf("%q %v", got, err)
	}
	if h, _ := host.Load().(string); h != "example.org" {
		t.Errorf("Host %q", h)
	}
}

func TestCredentialsInTheLinkAreNotSent(t *testing.T) {
	r := newRig(t, example, ok("x"))
	fetch(t, r, "http://user:secret@example.org/x.jpg")
	h := r.requests()[0]
	if h.Host != "example.org" || h.Authorization != "" {
		t.Errorf("request %+v", h)
	}
}

func redirect(status int, location string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Location", location)
		w.WriteHeader(status)
	}
}

func TestARedirectIsFollowedAndCheckedAgain(t *testing.T) {
	r := newRig(t, map[string][]string{"example.org": {local}, "cdn.example.net": {local}},
		func(w http.ResponseWriter, req *http.Request) {
			if req.Host == "example.org" {
				redirect(302, "http://cdn.example.net/echt.jpg")(w, req)
				return
			}
			_, _ = w.Write([]byte("echt"))
		})
	if got := fetch(t, r, "http://example.org/x.jpg"); string(got) != "echt" {
		t.Errorf("body %q", got)
	}
	if got := strings.Join(r.hosts(), ","); got != "example.org,cdn.example.net" {
		t.Errorf("hosts %s", got)
	}
	// Each hop looked its host up itself
	if got := strings.Join(r.lookups, ","); got != "example.org,cdn.example.net" {
		t.Errorf("lookups %s", got)
	}
}

func TestARelativeRedirectKeepsTheHost(t *testing.T) {
	r := newRig(t, example, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/x.jpg" {
			redirect(301, "/y.jpg")(w, req)
			return
		}
		_, _ = w.Write([]byte("y"))
	})
	if got := fetch(t, r, "http://example.org/x.jpg"); string(got) != "y" {
		t.Errorf("body %q", got)
	}
	if got := strings.Join(r.hosts(), ","); got != "example.org,example.org" {
		t.Errorf("hosts %s", got)
	}
}

func TestEveryKindOfRedirectIsFollowed(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308} {
		r := newRig(t, example, func(w http.ResponseWriter, req *http.Request) {
			if req.URL.Path == "/x" {
				redirect(status, "/y")(w, req)
				return
			}
			_, _ = w.Write([]byte("y"))
		})
		if got := fetch(t, r, "http://example.org/x"); string(got) != "y" {
			t.Errorf("%d: body %q", status, got)
		}
	}
}

func TestARedirectIntoPrivateIsRefused(t *testing.T) {
	for _, location := range []string{"http://192.168.1.1/", "http://router.home/", "http://[::ffff:192.168.1.1]/", "file:///etc/passwd"} {
		r := newRig(t, map[string][]string{"example.org": {local}, "router.home": {local, "192.168.1.1"}},
			redirect(302, location))
		if code := refused(t, r, "http://example.org/x.jpg"); code != "link_not_allowed" {
			t.Errorf("%s: %s", location, code)
		}
		// Only the first, public host was ever asked
		if got := strings.Join(r.hosts(), ","); got != "example.org" {
			t.Errorf("%s: hosts %s", location, got)
		}
	}
}

func counting(stop int) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		n, _ := strconv.Atoi(strings.Trim(req.URL.Path, "/"))
		if n == stop {
			_, _ = w.Write([]byte("da"))
			return
		}
		redirect(302, fmt.Sprintf("/%d", n+1))(w, req)
	}
}

func TestThreeRedirectsAreFine(t *testing.T) {
	r := newRig(t, example, counting(3))
	if got := fetch(t, r, "http://example.org/0"); string(got) != "da" {
		t.Errorf("body %q", got)
	}
	if n := len(r.requests()); n != 4 {
		t.Errorf("%d requests", n)
	}
}

func TestMoreThanThreeRedirectsFail(t *testing.T) {
	r := newRig(t, example, counting(-1))
	if code := refused(t, r, "http://example.org/0"); code != "link_failed" {
		t.Errorf("code %s", code)
	}
	if n := len(r.requests()); n != 4 {
		t.Errorf("%d requests", n)
	}
}

func TestARedirectWithoutLocationIsLinkFailed(t *testing.T) {
	r := newRig(t, example, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(302) })
	if code := refused(t, r, "http://example.org/x"); code != "link_failed" {
		t.Errorf("code %s", code)
	}
}

// endless sends 300-byte chunks until the client has gone; written counts them, finished is closed at the end.
type endless struct {
	written  atomic.Int64
	finished chan struct{}
}

func (e *endless) handler(w http.ResponseWriter, _ *http.Request) {
	defer close(e.finished)
	chunk := []byte(strings.Repeat("x", 300))
	for range 1 << 20 {
		if _, err := w.Write(chunk); err != nil {
			return
		}
		w.(http.Flusher).Flush()
		e.written.Add(int64(len(chunk)))
	}
}

func TestStopsPastTheSizeLimit(t *testing.T) {
	e := &endless{finished: make(chan struct{})}
	r := newRig(t, example, e.handler)
	r.f.maxBytes = 1000
	if code := refused(t, r, "http://example.org/x"); code != "link_too_big" {
		t.Errorf("code %s", code)
	}
	// Stopped past the limit, not after reading everything: the server's writes failed long before its 300 MB
	select {
	case <-e.finished:
	case <-time.After(5 * time.Second):
		t.Fatal("the server is still sending")
	}
	if n := e.written.Load(); n > 50<<20 {
		t.Errorf("the server wrote %d bytes", n)
	}
}

func TestABodyAtTheLimitIsFine(t *testing.T) {
	r := newRig(t, example, ok(strings.Repeat("x", 1000)))
	r.f.maxBytes = 1000
	if got := fetch(t, r, "http://example.org/x"); len(got) != 1000 {
		t.Errorf("%d bytes", len(got))
	}
}

func TestAnAnnouncedSizePastTheLimitIsRefusedBeforeReading(t *testing.T) {
	r := newRig(t, example, func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Length", "30000")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		// Nothing follows: reading the body would wait until the server gives up
		<-req.Context().Done()
	})
	r.f.maxBytes = 1000
	if code := refused(t, r, "http://example.org/x"); code != "link_too_big" {
		t.Errorf("code %s", code)
	}
}

func TestATimeoutIsLinkFailed(t *testing.T) {
	r := newRig(t, example, func(w http.ResponseWriter, req *http.Request) { <-req.Context().Done() })
	r.f.timeout = 200 * time.Millisecond
	started := time.Now()
	if code := refused(t, r, "http://example.org/x"); code != "link_failed" {
		t.Errorf("code %s", code)
	}
	if time.Since(started) > 2*time.Second {
		t.Errorf("took %v", time.Since(started))
	}
}

func TestTheOverallDeadlineStopsASlowBody(t *testing.T) {
	r := newRig(t, example, func(w http.ResponseWriter, req *http.Request) {
		for req.Context().Err() == nil {
			_, _ = w.Write([]byte("x"))
			w.(http.Flusher).Flush()
			time.Sleep(20 * time.Millisecond)
		}
	})
	r.f.timeout = 300 * time.Millisecond
	started := time.Now()
	if code := refused(t, r, "http://example.org/x"); code != "link_failed" {
		t.Errorf("code %s", code)
	}
	if time.Since(started) > 2*time.Second {
		t.Errorf("took %v", time.Since(started))
	}
}

func TestSlowRedirectsDoNotAddUpPastTheDeadline(t *testing.T) {
	// Each hop's headers take 200 ms of the 300: the third is never sent
	r := newRig(t, example, func(w http.ResponseWriter, req *http.Request) {
		time.Sleep(200 * time.Millisecond)
		redirect(302, "/weiter")(w, req)
	})
	r.f.timeout = 300 * time.Millisecond
	if code := refused(t, r, "http://example.org/x"); code != "link_failed" {
		t.Errorf("code %s", code)
	}
	if n := len(r.requests()); n > 2 {
		t.Errorf("%d requests", n)
	}
}

func TestASlowNameLookupIsLinkFailed(t *testing.T) {
	r := newRig(t, example, ok("x"))
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	// A resolver that does not honour ctx: the fetch gives up on it
	r.f.resolve = func(context.Context, string) ([]netip.Addr, error) {
		<-release
		return []netip.Addr{netip.MustParseAddr(local)}, nil
	}
	r.f.timeout = 200 * time.Millisecond
	started := time.Now()
	if code := refused(t, r, "http://example.org/x"); code != "link_failed" {
		t.Errorf("code %s", code)
	}
	if time.Since(started) > 2*time.Second {
		t.Errorf("took %v", time.Since(started))
	}
	if n := len(r.requests()); n != 0 {
		t.Errorf("%d requests", n)
	}
}

func TestAsksForTheBodyUnpacked(t *testing.T) {
	r := newRig(t, example, ok("x"))
	fetch(t, r, "http://example.org/bild.jpg")
	if got := r.requests()[0].Encoding; got != "identity" {
		t.Errorf("Accept-Encoding %q", got)
	}
}

func TestAConnectionErrorIsLinkFailed(t *testing.T) {
	r := newRig(t, example, ok("x"))
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := l.Addr().(*net.TCPAddr).Port
	l.Close()
	r.f.dialPort = func(int) int { return closed }
	if code := refused(t, r, "http://example.org/x"); code != "link_failed" {
		t.Errorf("code %s", code)
	}
}

func TestAnHTTPErrorIsLinkFailed(t *testing.T) {
	for _, status := range []int{404, 500, 204} {
		r := newRig(t, example, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		if code := refused(t, r, "http://example.org/x"); code != "link_failed" {
			t.Errorf("%d: %s", status, code)
		}
	}
}

var badNames = []string{strings.Repeat("a", 64) + ".com", "a..b"}

func TestAHostThatCannotBeANameIsNotAllowed(t *testing.T) {
	for _, name := range badNames {
		// The default resolver: the name is refused before any lookup, so no network
		f := &Fetcher{}
		_, err := f.Fetch(context.Background(), "http://"+name+"/x")
		if code := codeOf(t, err); code != "link_not_allowed" {
			t.Errorf("%s: %s", name, code)
		}
	}
}

func TestARedirectToAHostThatCannotBeANameIsNotAllowed(t *testing.T) {
	for _, name := range badNames {
		r := newRig(t, example, redirect(302, "http://"+name+"/x"))
		if code := refused(t, r, "http://example.org/x"); code != "link_not_allowed" {
			t.Errorf("%s: %s", name, code)
		}
		if got := strings.Join(r.hosts(), ","); got != "example.org" {
			t.Errorf("%s: hosts %s", name, got)
		}
	}
}

func TestANonASCIIHostIsLookedUpAsPunycode(t *testing.T) {
	r := newRig(t, map[string][]string{"xn--bcher-kva.example": {local}}, ok("x"))
	fetch(t, r, "http://bücher.example/x")
	if got := strings.Join(r.lookups, ","); got != "xn--bcher-kva.example" {
		t.Errorf("lookups %s", got)
	}
}

// Review Focus 5: the address that is checked is the one dialled.

// A resolver that answers differently the second time it is asked (DNS rebinding): a public address, then a private
// one. The fetch asks once, so the private answer is never heard of and never connected to.
func TestDialsTheCheckedAddress(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.2:0")
	if err != nil {
		t.Skip("no 127.0.0.2")
	}
	var privateHits atomic.Int64
	privateServer := &httptest.Server{Listener: l, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		privateHits.Add(1)
		_, _ = w.Write([]byte("private"))
	})}}
	privateServer.Start()
	t.Cleanup(privateServer.Close)
	privateAddr := netip.MustParseAddr("127.0.0.2")
	r := newRig(t, nil, ok("public"))
	var asked atomic.Int64
	r.f.resolve = func(context.Context, string) ([]netip.Addr, error) {
		if asked.Add(1) == 1 {
			return []netip.Addr{netip.MustParseAddr(local)}, nil
		}
		return []netip.Addr{privateAddr}, nil
	}
	// The private server answers on the port the fetch dials, so a connection to it would show
	r.f.dialPort = func(int) int { return l.Addr().(*net.TCPAddr).Port }
	r.f.allow = func(a netip.Addr) bool { return a == netip.MustParseAddr(local) }
	// The public answer is 127.0.0.1, on the port of the private server: nothing listens there, so it fails, but
	// the fetch never turns to the second answer
	if _, err := r.f.Fetch(context.Background(), "http://rebinding.example/x"); err == nil {
		t.Error("127.0.0.1 has no server on that port")
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("the name was looked up %d times", n)
	}
	if n := privateHits.Load(); n != 0 {
		t.Errorf("the private server was connected to %d times", n)
	}
	// Asked for the private answer straight away, the fetch is refused without a connection
	r.f.resolve = func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{privateAddr}, nil }
	if code := refused(t, r, "http://rebinding.example/x"); code != "link_not_allowed" {
		t.Errorf("code %s", code)
	}
	if n := privateHits.Load(); n != 0 {
		t.Errorf("the private server was connected to %d times", n)
	}
}

// The check at the socket stands on its own: an address that passed the dialler's check but is refused when the
// socket connects (here: allowed once, then not) is never connected to.
func TestTheSocketsCheckStopsAConnection(t *testing.T) {
	r := newRig(t, example, ok("x"))
	var calls atomic.Int64
	r.f.allow = func(a netip.Addr) bool { return calls.Add(1) == 1 && a == netip.MustParseAddr(local) }
	if code := refused(t, r, "http://example.org/x"); code != "link_not_allowed" {
		t.Errorf("code %s", code)
	}
	if n := len(r.requests()); n != 0 {
		t.Errorf("%d requests", n)
	}
	if n := calls.Load(); n != 2 {
		t.Errorf("the address was checked %d times, want the dialler's and the socket's", n)
	}
}

// The port written in the link is the one dialled, for a name as for an address.
func TestTheWrittenPortIsDialled(t *testing.T) {
	for link, want := range map[string]int{
		"http://example.org:443/x": 443,
		"https://example.org:80/x": 80,
		"http://example.org/x":     80,
		"http://127.0.0.1:443/x":   443,
		"http://example.org:80/x":  80,
	} {
		r := newRig(t, example, ok("x"))
		var ports []int
		inner := r.f.dialPort
		r.f.dialPort = func(p int) int { ports = append(ports, p); return inner(p) }
		// https to the plain test server fails after the dial, which is all this looks at
		_, _ = r.f.Fetch(context.Background(), link)
		if len(ports) != 1 || ports[0] != want {
			t.Errorf("%s: dialled %v, want %d", link, ports, want)
		}
	}
}

// A resolver that answers a public address first and a private one second: the host is refused as a whole, and
// neither is connected to.
func TestAHostWithAPublicAndAPrivateAddressIsNeverConnectedTo(t *testing.T) {
	r := newRig(t, map[string][]string{"mixed.example": {local, "127.0.0.2"}}, ok("x"))
	if code := refused(t, r, "http://mixed.example/x"); code != "link_not_allowed" {
		t.Errorf("code %s", code)
	}
	if n := len(r.requests()); n != 0 {
		t.Errorf("%d requests", n)
	}
}

// The socket's own check: whatever the dialler decided, a connection to a disallowed address does not happen.
func TestTheSocketChecksTheAddressItConnectsTo(t *testing.T) {
	f := &Fetcher{}
	for _, address := range []string{"192.168.1.5:80", "127.0.0.1:80", "[::1]:443", "[::ffff:10.0.0.1]:80", "not an address"} {
		if code := codeOf(t, f.control("tcp", address, nil)); code != "link_not_allowed" {
			t.Errorf("%s: %s", address, code)
		}
	}
	if err := f.control("tcp", "8.8.8.8:443", nil); err != nil {
		t.Errorf("a public address: %v", err)
	}
}

// Through a proxy the request line would carry the whole link (the test's dial hook sends any connection to its
// server, the proxy's too): it arrives as a plain path.
func TestNoProxyFromTheEnvironment(t *testing.T) {
	for _, name := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy"} {
		t.Setenv(name, "http://proxy.example:3128")
	}
	t.Setenv("NO_PROXY", "")
	r := newRig(t, map[string][]string{"example.org": {local}, "proxy.example": {local}}, ok("direct"))
	if got := fetch(t, r, "http://example.org/x"); string(got) != "direct" {
		t.Errorf("body %q", got)
	}
	if h := r.requests()[0]; h.URI != "/x" || h.Host != "example.org" {
		t.Errorf("request %+v", h)
	}
}

func TestACancelledRequestGivesItsError(t *testing.T) {
	r := newRig(t, example, func(w http.ResponseWriter, req *http.Request) { <-req.Context().Done() })
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	if _, err := r.f.Fetch(ctx, "http://example.org/x"); !errors.Is(err, context.Canceled) {
		t.Errorf("error %v", err)
	}
}
