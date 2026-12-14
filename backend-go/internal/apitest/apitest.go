// Package apitest is the shared setup of the API tests (port of tests/conftest.py, tests/helpers.py and
// tests/api_setup.py): a fresh database and a fake family hub with the parent Admin per test, requests straight into
// the handler, and the helpers' names in Go form (bearer → Bearer, add_person → AddPerson, …).
package apitest

import (
	"errors"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/frankandreas/family-survey/backend-go/internal/api"
	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/auth"
	"github.com/frankandreas/family-survey/backend-go/internal/db"
	"github.com/frankandreas/family-survey/backend-go/internal/hub"
	"github.com/frankandreas/family-survey/backend-go/internal/hub/fakehub"
	"github.com/frankandreas/family-survey/backend-go/internal/people"
)

// Admin is the parent every test starts with.
const Admin = "Admin"

// The test routes: only the test handler has them (see testRoutes).
const (
	// ChangeRoute is a POST route behind the login for the tests of the change header (conftest's change_route): it
	// answers {"changed": true}.
	ChangeRoute = "/api/_test/change"
	// RefuseRoute is a POST route behind the login that always refuses with 409 {"detail": {"code": "refused",
	// "n": 3}}, for what the login adds to an answer that is an error.
	RefuseRoute = "/api/_test/refuse"
	// ValidateRoute is a POST route without login that takes a Validated body, for the tests of the 422 contract.
	ValidateRoute = "/api/_test/validate"
	// FailRoute is a GET route without login whose handler returns a plain error (errors.New("x")), for the 500 log.
	FailRoute = "/api/_test/fail"
)

// Validated is the body of ValidateRoute. Name may be at most 5 long, a Tag at most 3; a Code is refused as a
// validator of Pydantic would: ValueError(Code).
type Validated struct {
	Name  string   `json:"name" maxLength:"5"`
	Count int      `json:"count"`
	Tags  []string `json:"tags,omitempty" maxLength:"3"`
	Code  string   `json:"code,omitempty"`
}

func (v *Validated) Resolve(_ huma.Context, prefix *huma.PathBuffer) []error {
	if v.Code != "" {
		return []error{apierr.ValueError(prefix.With("code"), v.Code)}
	}
	return nil
}

// Headers are request headers, as the Python helpers pass them around.
type Headers map[string]string

// With is a copy of h with more headers added (later ones win).
func (h Headers) With(more ...Headers) Headers {
	out := Headers{}
	for _, part := range append([]Headers{h}, more...) {
		for k, v := range part {
			out[k] = v
		}
	}
	return out
}

var (
	// CSRF is what a change made with the hub's cookie must carry (auth.CSRFValue).
	CSRF = Headers{auth.CSRFHeader: auth.CSRFValue}
	// OutsideIP marks a request as coming through the Cloudflare tunnel (helpers.OUTSIDE).
	OutsideIP = Headers{auth.TunnelHeader: "203.0.113.7"}
)

// Bearer logs in with a hub token as Authorization: Bearer.
func Bearer(token string) Headers { return Headers{"Authorization": "Bearer " + token} }

// Cookie logs in with the person's hub_session cookie, as the browser does at home; csrf adds the header a change
// needs.
func Cookie(name string, csrf bool) Headers {
	h := Headers{"Cookie": auth.CookieName + "=" + fakehub.Token(name)}
	if csrf {
		return h.With(CSRF)
	}
	return h
}

// Outside is a request through the Cloudflare tunnel, logged in with Cloudflare Access's token for name.
func Outside(name string, extra ...Headers) Headers {
	return OutsideIP.With(append([]Headers{{auth.CloudflareHeader: fakehub.CloudflareToken(name)}}, extra...)...)
}

// World is one test's app: its database, hub client, fake hub, login and people, and the handler.
type World struct {
	t       *testing.T
	DB      *sql.DB
	Client  *hub.Client
	Hub     *fakehub.Hub
	Auth    *auth.Auth
	People  *people.People
	Handler http.Handler

	// H and ID: the logins and ids of the family NewFamily sets up (api_setup.World's h and id).
	H  map[string]Headers
	ID map[string]int64

	// FetchLink answers the picture links (the route's fetcher override of the Python tests): nil is a link that
	// does not work. The web is never reached.
	FetchLink func(ctx context.Context, link string) ([]byte, error)

	mu  sync.Mutex
	now time.Time
}

// SetNow fixes the app's clock at `at` (naive UTC, as the database holds it), as conftest's now fixture does; call it
// again to move it. Until it is called the clock is the real one.
func (w *World) SetNow(at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.now = at
}

// Now is the app's clock (Deps.Now): the moment SetNow fixed, or the real time.
func (w *World) Now() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.now.IsZero() {
		return time.Now().UTC()
	}
	return w.now
}

// New is conftest's setup: an empty database, a data folder of its own, and a fake hub with the parent Admin. The
// routine people refresh runs inline (People.InBackground false), so a test sees its effect at once.
func New(t *testing.T) *World {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	t.Setenv("DEFAULT_LANGUAGE", "de")
	conn, err := db.Open("sqlite:///" + filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Setup(conn); err != nil {
		t.Fatal(err)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	client := &hub.Client{}
	a := auth.New(conn, client, quiet)
	a.People.InBackground = false
	w := &World{t: t, DB: conn, Client: client, Auth: a, People: a.People, H: map[string]Headers{}, ID: map[string]int64{}}
	w.Hub = fakehub.New(client, a.People.Forget)
	w.Hub.Add(Admin, "PARENT")

	mux := http.NewServeMux()
	mux.Handle("/api/_test/", testRoutes(a))
	mux.Handle("/", api.New(api.Deps{DB: conn, Hub: client, Auth: a, Now: w.Now, FetchLink: w.fetchLink}))
	w.Handler = mux

	t.Cleanup(func() {
		// A refresh still running beside a request finishes before the database goes
		a.People.WaitForRunning(5 * time.Second)
		client.Forget(nil)
		a.People.Forget()
		a.Forget()
		conn.Close()
	})
	return w
}

func (w *World) fetchLink(ctx context.Context, link string) ([]byte, error) {
	if w.FetchLink == nil {
		return nil, apierr.New(http.StatusBadRequest, "link_failed", nil)
	}
	return w.FetchLink(ctx, link)
}

// Serve makes the picture links answer from `pages` (link to bytes); any other link is not found.
func (w *World) Serve(pages map[string][]byte) {
	w.FetchLink = func(_ context.Context, link string) ([]byte, error) {
		if data, ok := pages[link]; ok {
			return data, nil
		}
		return nil, apierr.New(http.StatusBadRequest, "link_failed", nil)
	}
}

// NewFamily is api_setup.World: Admin writes, Lena answers, Tim is not asked, Mia is a spare; all logged in once,
// with their headers in H and their ids in ID.
func NewFamily(t *testing.T) *World {
	t.Helper()
	w := New(t)
	for _, name := range []string{"Lena", "Tim", "Mia"} {
		w.Hub.Add(name, "CHILD")
	}
	for _, name := range []string{Admin, "Lena", "Tim", "Mia"} {
		w.H[name] = w.Login(name)
		w.ID[name] = int64(w.Get("/api/me", w.H[name]).JSON()["id"].(float64))
	}
	return w
}

func testRoutes(a *auth.Auth) http.Handler {
	mux := http.NewServeMux()
	config := huma.DefaultConfig("test", "0")
	config.CreateHooks = nil
	h := humago.New(mux, config)
	loggedIn := huma.Middlewares{a.Middleware(h)}
	huma.Register(h, huma.Operation{
		OperationID: "test-change", Method: http.MethodPost, Path: ChangeRoute, Middlewares: loggedIn,
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body map[string]bool }, error) {
		return &struct{ Body map[string]bool }{map[string]bool{"changed": true}}, nil
	})
	huma.Register(h, huma.Operation{
		OperationID: "test-refuse", Method: http.MethodPost, Path: RefuseRoute, Middlewares: loggedIn,
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body map[string]bool }, error) {
		return nil, apierr.New(http.StatusConflict, "refused", map[string]any{"n": 3})
	})
	huma.Register(h, huma.Operation{
		OperationID: "test-validate", Method: http.MethodPost, Path: ValidateRoute,
	}, func(ctx context.Context, in *struct{ Body Validated }) (*struct{ Body map[string]bool }, error) {
		return &struct{ Body map[string]bool }{map[string]bool{"valid": true}}, nil
	})
	huma.Register(h, huma.Operation{
		OperationID: "test-fail", Method: http.MethodGet, Path: FailRoute,
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body map[string]bool }, error) {
		return nil, errors.New("x")
	})
	return mux
}

// Response is an answer of the handler.
type Response struct {
	t      *testing.T
	Status int
	Header http.Header
	Body   []byte
}

// Decode reads the JSON body into v.
func (r *Response) Decode(v any) {
	r.t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		r.t.Fatalf("answer %d is not the JSON expected (%v): %s", r.Status, err, r.Body)
	}
}

// JSON is the body as a JSON object.
func (r *Response) JSON() map[string]any {
	r.t.Helper()
	var m map[string]any
	r.Decode(&m)
	return m
}

// List is the body as a JSON list of objects.
func (r *Response) List() []map[string]any {
	r.t.Helper()
	var l []map[string]any
	r.Decode(&l)
	return l
}

// Detail is the body's "detail" (an error's code, or the code with its values).
func (r *Response) Detail() any { return r.JSON()["detail"] }

// Do sends a request to the handler; body (unless nil) goes as JSON.
func (w *World) Do(method, path string, body any, headers ...Headers) *Response {
	w.t.Helper()
	if body == nil {
		return w.send(method, path, nil, headers)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		w.t.Fatal(err)
	}
	return w.send(method, path, bytes.NewReader(raw), headers)
}

// DoRaw is Do with a body as it is, JSON or not.
func (w *World) DoRaw(method, path, body string, headers ...Headers) *Response {
	w.t.Helper()
	return w.send(method, path, strings.NewReader(body), headers)
}

func (w *World) send(method, path string, body io.Reader, headers []Headers) *Response {
	w.t.Helper()
	req := httptest.NewRequest(method, path, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, h := range headers {
		for k, v := range h {
			req.Header.Set(k, v)
		}
	}
	rec := httptest.NewRecorder()
	w.Handler.ServeHTTP(rec, req)
	return &Response{t: w.t, Status: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

// Get is Do with GET and no body.
func (w *World) Get(path string, headers ...Headers) *Response {
	w.t.Helper()
	return w.Do(http.MethodGet, path, nil, headers...)
}

// Call is a request as `who`, logged in with their hub token (Bearer logins need no CSRF header).
func (w *World) Call(who, method, path string, body any) *Response {
	w.t.Helper()
	return w.Do(method, path, body, Bearer(fakehub.Token(who)))
}

// Login is the (fake) hub's login of a person it lists, as the app gets it; their first request is made.
func (w *World) Login(name string) Headers {
	w.t.Helper()
	headers := Bearer(fakehub.Token(name))
	if r := w.Get("/api/me", headers); r.Status != http.StatusOK {
		w.t.Fatalf("login of %s: %d %s", name, r.Status, r.Body)
	}
	return headers
}

// AddPerson adds a family member in the (fake) hub with access to the surveys (role "" is CHILD) and returns their
// headers. The app's row for them appears with their first request (or the next refresh of the people).
func (w *World) AddPerson(name, role string) Headers {
	if role == "" {
		role = "CHILD"
	}
	return Bearer(w.Hub.Add(name, role))
}

// RemoveFromHub: the hub no longer lists the person for the surveys; their data stays here, hidden.
func (w *World) RemoveFromHub(name string) { w.Hub.RemoveAccess(name) }

// Survey is what Create sends; the zero value is api_setup.World.create's defaults (Admin asks Lena about "Strand" and
// "Zoo" in "Ausflug").
type Survey struct {
	Participants []string
	Items        []string
	Title        string
	Author       string
}

// Create makes a yes/no survey through the API (api_setup.World.create) and returns its id.
func (w *World) Create(s Survey) string {
	w.t.Helper()
	if s.Participants == nil {
		s.Participants = []string{"Lena"}
	}
	if s.Items == nil {
		s.Items = []string{"Strand", "Zoo"}
	}
	if s.Title == "" {
		s.Title = "Ausflug"
	}
	if s.Author == "" {
		s.Author = Admin
	}
	ids := []int64{}
	for _, name := range s.Participants {
		ids = append(ids, w.ID[name])
	}
	r := w.Call(s.Author, http.MethodPost, "/api/surveys", map[string]any{"title": s.Title, "items": s.Items, "participants": ids})
	if r.Status != http.StatusCreated {
		w.t.Fatalf("create: %d %s", r.Status, r.Body)
	}
	return r.JSON()["id"].(string)
}

// View is GET /api/surveys/<sid> as `who`.
func (w *World) View(who, sid string) *Response {
	w.t.Helper()
	return w.Call(who, http.MethodGet, "/api/surveys/"+sid, nil)
}

// Items is the current round's entries as `who` sees them.
func (w *World) Items(who, sid string) []map[string]any {
	w.t.Helper()
	var view struct {
		Round struct {
			Items []map[string]any `json:"items"`
		} `json:"round"`
	}
	w.View(who, sid).Decode(&view)
	return view.Round.Items
}

// AnswersBody is what the page would send: the round and each entry's changed_at as `who` sees them now (or as
// items, unless nil), every entry answered with value.
func (w *World) AnswersBody(who, sid, value string, items []map[string]any) map[string]any {
	w.t.Helper()
	var view struct {
		Round struct {
			Number int              `json:"number"`
			Items  []map[string]any `json:"items"`
		} `json:"round"`
	}
	w.View(who, sid).Decode(&view)
	if items == nil {
		items = view.Round.Items
	}
	answers := []map[string]any{}
	for _, i := range items {
		answers = append(answers, map[string]any{"item_id": i["item_id"], "value": value, "changed_at": i["changed_at"]})
	}
	return map[string]any{"round": view.Round.Number, "answers": answers}
}

// Answer submits value for every entry as `who`.
func (w *World) Answer(who, sid, value string) *Response {
	w.t.Helper()
	return w.Call(who, http.MethodPut, "/api/surveys/"+sid+"/answers", w.AnswersBody(who, sid, value, nil))
}

// Home is GET /api/home as `who`, which must answer 200.
func (w *World) Home(who string) map[string]any {
	w.t.Helper()
	r := w.Call(who, http.MethodGet, "/api/home", nil)
	if r.Status != http.StatusOK {
		w.t.Fatalf("home of %s: %d %s", who, r.Status, r.Body)
	}
	return r.JSON()
}

// JPEG is a generated picture (picture_samples.jpeg): a single colour, size × height pixels. A different colour is a
// different picture.
func JPEG(width, height int, c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// Upload is POST /api/pictures as `who`: the file under the name, and the form's other fields.
func (w *World) Upload(who, name string, data []byte, fields map[string]string) *Response {
	w.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := form.WriteField(k, v); err != nil {
			w.t.Fatal(err)
		}
	}
	part, err := form.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="` + name + `"`},
		"Content-Type":        {"image/jpeg"},
	})
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		w.t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		w.t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/pictures", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	for k, v := range Bearer(fakehub.Token(who)) {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	w.Handler.ServeHTTP(rec, req)
	return &Response{t: w.t, Status: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

// Picture is a generated picture in `who`'s collection (api_setup.World.picture): its id. A different colour is a
// different picture.
func (w *World) Picture(who string, c color.RGBA) string {
	w.t.Helper()
	r := w.Upload(who, "bild.jpg", JPEG(300, 200, c), nil)
	if r.Status != http.StatusCreated {
		w.t.Fatalf("picture of %s: %d %s", who, r.Status, r.Body)
	}
	return r.JSON()["id"].(string)
}

// Red is picture_samples.jpeg's default colour.
var Red = color.RGBA{200, 60, 40, 255}

// Pictures are n different pictures in Admin's collection (api_setup.World.pictures).
func (w *World) Pictures(n int) []string {
	w.t.Helper()
	out := []string{}
	for i := range n {
		out = append(out, w.Picture(Admin, color.RGBA{uint8((10 + 37*i) % 256), uint8((200 - 15*i + 256*2) % 256), uint8((7 * i) % 256), 255}))
	}
	return out
}

// Pair is a pair as the API takes it (api_setup.pair_body): the two pictures, labels optional (label_a, label_b).
func Pair(a, b string, labels ...string) map[string]any {
	labels = append(labels, "", "")
	return map[string]any{"picture_a": a, "picture_b": b, "label_a": labels[0], "label_b": labels[1]}
}

// PictureSurvey is what CreatePictures sends; the zero value is api_setup.World.create_pictures's defaults (Admin asks
// Lena "Welches gefällt dir besser?" in "Ferien").
type PictureSurvey struct {
	Pairs        []map[string]any
	Participants []string
	Question     string
	Title        string
}

// CreatePictures makes a picture survey through the API (api_setup.World.create_pictures) and returns its id.
func (w *World) CreatePictures(s PictureSurvey) string {
	w.t.Helper()
	if s.Participants == nil {
		s.Participants = []string{"Lena"}
	}
	if s.Question == "" {
		s.Question = "Welches gefällt dir besser?"
	}
	if s.Title == "" {
		s.Title = "Ferien"
	}
	people := []int64{}
	for _, name := range s.Participants {
		people = append(people, w.ID[name])
	}
	r := w.Call(Admin, http.MethodPost, "/api/surveys", map[string]any{
		"title": s.Title, "kind": "pictures", "question": s.Question, "pairs": s.Pairs, "participants": people,
	})
	if r.Status != http.StatusCreated {
		w.t.Fatalf("create pictures: %d %s", r.Status, r.Body)
	}
	return r.JSON()["id"].(string)
}
