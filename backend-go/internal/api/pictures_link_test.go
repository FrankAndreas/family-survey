package api_test

// POST /api/pictures/from-link: the route around the fetcher (the API part of tests/test_linkfetch.py). The
// fetching itself is tested in package linkfetch; here the web is a map.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/api"
	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
	"github.com/frankandreas/family-survey/backend-go/internal/hub/fakehub"
)

const fromLink = "/api/pictures/from-link"

func TestRouteStoresAFetchedPicture(t *testing.T) {
	w := apitest.New(t)
	w.Serve(map[string][]byte{"https://example.org/bild.jpg": jpegOf(apitest.Red)})
	r := w.Call(admin, http.MethodPost, fromLink, map[string]any{"url": "https://example.org/bild.jpg"})
	mustStatus(t, r, 201, nil)
	out := r.JSON()
	if out["label"] != "" || out["width"] != float64(300) || out["uses"] != float64(0) {
		t.Errorf("picture %v", out)
	}
	listed := w.Call(admin, http.MethodGet, "/api/pictures", nil).List()
	if len(listed) != 1 || listed[0]["id"] != out["id"] {
		t.Errorf("collection %v", listed)
	}
}

func TestRouteStripsTheLink(t *testing.T) {
	w := apitest.New(t)
	w.Serve(map[string][]byte{"https://example.org/bild.jpg": jpegOf(apitest.Red)})
	r := w.Call(admin, http.MethodPost, fromLink, map[string]any{"url": "  https://example.org/bild.jpg \n"})
	mustStatus(t, r, 201, nil)
}

func TestRouteHTMLPageIsPictureUnreadable(t *testing.T) {
	w := apitest.New(t)
	w.Serve(map[string][]byte{"https://example.org/seite": []byte("<!doctype html><html><body>Hallo</body></html>")})
	r := w.Call(admin, http.MethodPost, fromLink, map[string]any{"url": "https://example.org/seite"})
	mustStatus(t, r, 422, "picture_unreadable")
	if got := w.Call(admin, http.MethodGet, "/api/pictures", nil).List(); len(got) != 0 {
		t.Errorf("collection %v", got)
	}
}

func TestRouteAnswersTheFetchRefusal(t *testing.T) {
	w := apitest.New(t)
	w.FetchLink = func(context.Context, string) ([]byte, error) {
		return nil, apierr.New(http.StatusBadRequest, "link_not_allowed", nil)
	}
	r := w.Call(admin, http.MethodPost, fromLink, map[string]any{"url": "http://192.168.1.1/"})
	mustStatus(t, r, 400, "link_not_allowed")
}

func TestRouteNeedsALogin(t *testing.T) {
	w := apitest.New(t)
	w.Serve(map[string][]byte{"https://example.org/bild.jpg": jpegOf(apitest.Red)})
	r := w.Do(http.MethodPost, fromLink, map[string]any{"url": "https://example.org/bild.jpg"})
	mustStatus(t, r, 401, nil)
}

// Without a fetcher in Deps the real one answers, and refuses a private address before any connection.
func TestRouteDefaultsToTheRealFetcher(t *testing.T) {
	w := apitest.New(t)
	h := api.New(api.Deps{DB: w.DB, Hub: w.Client, Auth: w.Auth})
	req := httptest.NewRequest(http.MethodPost, fromLink, strings.NewReader(`{"url": "http://192.168.1.1/x.jpg"}`))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range apitest.Bearer(fakehub.Token(admin)) {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"link_not_allowed"`) {
		t.Errorf("answer %d %s", rec.Code, rec.Body)
	}
}
