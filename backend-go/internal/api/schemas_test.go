package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

// Datetimes are written as FastAPI writes them: naive UTC, the microseconds only when there are some.
func TestTimeIsWrittenAsFastAPIWritesIt(t *testing.T) {
	zurich, _ := time.LoadLocation("Europe/Zurich")
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{time.Date(2026, 12, 14, 10, 16, 47, 0, time.UTC), `"2026-12-14T10:16:47"`},
		{time.Date(2026, 12, 14, 10, 16, 47, 120000000, time.UTC), `"2026-12-14T10:16:47.120000"`},
		{time.Date(2026, 12, 14, 10, 16, 47, 123456789, time.UTC), `"2026-12-14T10:16:47.123456"`},
		{time.Date(2026, 12, 14, 11, 16, 47, 0, zurich), `"2026-12-14T10:16:47"`},
	} {
		got, err := json.Marshal(Time{c.at})
		if err != nil || string(got) != c.want {
			t.Errorf("%v: %s %v, want %s", c.at, got, err, c.want)
		}
	}
}

func TestTimeReadsWhatThePageSendsBack(t *testing.T) {
	for in, want := range map[string]time.Time{
		`"2026-12-14T10:16:47"`:        time.Date(2026, 12, 14, 10, 16, 47, 0, time.UTC),
		`"2026-12-14T10:16:47.120000"`: time.Date(2026, 12, 14, 10, 16, 47, 120000000, time.UTC),
		`"2026-12-14T10:16:47Z"`:       time.Date(2026, 12, 14, 10, 16, 47, 0, time.UTC),
		`"2026-12-14T11:16:47+01:00"`:  time.Date(2026, 12, 14, 10, 16, 47, 0, time.UTC),
	} {
		var got Time
		if err := json.Unmarshal([]byte(in), &got); err != nil || !got.Equal(want) {
			t.Errorf("%s: %v %v, want %v", in, got, err, want)
		}
	}
	var got Time
	if err := json.Unmarshal([]byte(`"yesterday"`), &got); err == nil {
		t.Error("yesterday is a datetime")
	}
}

// The request types take what Pydantic takes: properties they don't know are ignored, a field with a default may be
// left out (and then has it), and nullable fields take null.
func TestRequestTypesTakeWhatPydanticTakes(t *testing.T) {
	mux := http.NewServeMux()
	cfg := huma.DefaultConfig("test", "0")
	cfg.CreateHooks = nil
	h := humago.New(mux, cfg)
	var got SurveyIn
	huma.Post(h, "/survey", func(_ context.Context, in *struct{ Body SurveyIn }) (*struct{}, error) {
		got = in.Body
		return nil, nil
	})
	allowUnknownProperties(h.OpenAPI().Components.Schemas)

	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/survey", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(rec, req)
		return rec
	}
	if rec := post(`{"title": "T", "participants": [1], "unknown": {"a": 1}, "question": null}`); rec.Code != 204 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if got.Title != "T" || got.Kind != "yes_no" || got.Question != nil || len(got.Items) != 0 {
		t.Errorf("got %+v", got)
	}
	if rec := post(`{"participants": [1]}`); rec.Code != 422 || !strings.Contains(rec.Body.String(), `"loc":["body","title"]`) {
		t.Errorf("a missing title: %d %s", rec.Code, rec.Body)
	}
	if rec := post(`{"title": "T", "participants": [1], "kind": "dice"}`); rec.Code != 422 {
		t.Errorf("a kind that doesn't exist: %d %s", rec.Code, rec.Body)
	}
}
