package api_test

// The error contract: what a 422 and a refusal look like on the wire (backend/app/errors.py, main.py's
// validation_error), and what the login adds to an answer.

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
	"github.com/frankandreas/family-survey/backend-go/internal/hub/fakehub"
)

// Request validation answers 422 with a list of {type, loc, msg}, as FastAPI does, but never with the value that was
// sent (FastAPI's "input"): a person's text may be private, and logs and error trackers see answers.
func TestValidationAnswersTheContractShape(t *testing.T) {
	w := apitest.New(t)
	secret := "SECRET-TEXT-NOBODY-SHOULD-SEE-AGAIN"
	for name, body := range map[string]string{
		"a field missing":       `{"count": 1}`,
		"one that is too long":  `{"name": "` + secret + `", "count": 1}`,
		"one of the wrong type": `{"name": "ok", "count": "` + secret + `"}`,
		"an item too long":      `{"name": "ok", "count": 1, "tags": ["ab", "` + secret + `"]}`,
		"not JSON":              `{"name": "` + secret,
	} {
		t.Run(name, func(t *testing.T) {
			r := w.DoRaw("POST", apitest.ValidateRoute, body)
			if r.Status != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d: %s", r.Status, r.Body)
			}
			if strings.Contains(string(r.Body), secret) {
				t.Fatalf("the answer echoes what was sent: %s", r.Body)
			}
			var answer map[string][]map[string]any
			r.Decode(&answer)
			if len(answer) != 1 || len(answer["detail"]) == 0 {
				t.Fatalf("not {\"detail\": [...]}: %s", r.Body)
			}
			for _, item := range answer["detail"] {
				keys := make([]string, 0, len(item))
				for k := range item {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				if !reflect.DeepEqual(keys, []string{"loc", "msg", "type"}) {
					t.Fatalf("an item has the keys %v: %s", keys, r.Body)
				}
				if loc, ok := item["loc"].([]any); !ok || len(loc) == 0 || loc[0] != "body" {
					t.Fatalf("loc = %v, want a list starting with body", item["loc"])
				}
			}
		})
	}
}

func TestValidationLocatesTheField(t *testing.T) {
	w := apitest.New(t)
	for body, want := range map[string][]any{
		`{"count": 1}`:                                         {"body", "name"},
		`{"name": "toolong", "count": 1}`:                      {"body", "name"},
		`{"name": "ok", "count": 1, "tags": ["ab", "abcdef"]}`: {"body", "tags", float64(1)},
	} {
		items := w.DoRaw("POST", apitest.ValidateRoute, body).JSON()["detail"].([]any)
		if got := items[0].(map[string]any)["loc"]; !reflect.DeepEqual(got, any(want)) {
			t.Errorf("%s: loc = %v, want %v", body, got, want)
		}
	}
	// A missing field is called what Pydantic calls it
	items := w.DoRaw("POST", apitest.ValidateRoute, `{"count": 1}`).JSON()["detail"].([]any)
	if got := items[0].(map[string]any)["type"]; got != "missing" {
		t.Errorf("type of a missing field = %v", got)
	}
}

// A validator that raises ValueError("<code>") in Pydantic is "Value error, <code>" on the wire: the page reads the
// code from there.
func TestCustomCodesReadAsPydanticValueErrors(t *testing.T) {
	w := apitest.New(t)
	r := w.DoRaw("POST", apitest.ValidateRoute, `{"name": "ok", "count": 1, "code": "items_not_unique"}`)
	if r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d: %s", r.Status, r.Body)
	}
	want := `{"detail":[{"type":"value_error","loc":["body","code"],"msg":"Value error, items_not_unique"}]}`
	if got := strings.TrimSpace(string(r.Body)); got != want {
		t.Fatalf("body = %s\nwant   %s", got, want)
	}
	// A body that is fine is
	if r := w.DoRaw("POST", apitest.ValidateRoute, `{"name": "ok", "count": 1}`); r.Status != http.StatusOK {
		t.Fatalf("a valid body answered %d: %s", r.Status, r.Body)
	}
}

// A refusal with values for its text: {"detail": {"code": ..., <values>}}; without: {"detail": "<code>"}
func TestRefusalsKeepTheirCodeAndValues(t *testing.T) {
	w := apitest.New(t)
	r := w.Do("POST", apitest.RefuseRoute, nil, apitest.Bearer(fakehub.Token(apitest.Admin)))
	if r.Status != http.StatusConflict {
		t.Fatalf("status = %d: %s", r.Status, r.Body)
	}
	if got, want := strings.TrimSpace(string(r.Body)), `{"detail":{"code":"refused","n":3}}`; got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
	var plain map[string]any
	if err := json.Unmarshal(w.Get("/api/me").Body, &plain); err != nil || plain["detail"] != "not_logged_in" {
		t.Fatalf("a code alone is {\"detail\": code}: %v %v", plain, err)
	}
}

// FastAPI drops the headers a dependency set when the endpoint raises: the hub's renewal request goes only with an
// answer that went well.
func TestTheRenewHeaderGoesOnlyWithAnswersThatWentWell(t *testing.T) {
	w := apitest.New(t)
	w.Hub.Renewing(apitest.Admin)
	w.Client.Forget(nil)
	login := apitest.Bearer(fakehub.Token(apitest.Admin))

	refused := w.Do("POST", apitest.RefuseRoute, nil, login)
	if refused.Status != http.StatusConflict {
		t.Fatalf("status = %d: %s", refused.Status, refused.Body)
	}
	if got := refused.Header.Values("X-Hub-Renew"); len(got) != 0 {
		t.Fatalf("X-Hub-Renew on a 409: %v", got)
	}
	if got := me(w, login).Header.Get("X-Hub-Renew"); got != "1" {
		t.Fatalf("X-Hub-Renew on a 200 = %q, want 1", got)
	}
}

// An error no handler named (not an apierr) answers 500 as before, and is logged once with its text: uvicorn logs a
// traceback for every unhandled exception, and nothing else here would.
func TestAnUnexpectedErrorIsLogged(t *testing.T) {
	var logged bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	w := apitest.New(t)
	r := w.Get(apitest.FailRoute, apitest.Headers{"Authorization": "Bearer tok-SECRET"})
	if r.Status != http.StatusInternalServerError {
		t.Fatalf("status = %d: %s", r.Status, r.Body)
	}
	if r.Detail() != "unexpected error occurred" {
		t.Fatalf("body = %s", r.Body)
	}
	lines := strings.Split(strings.TrimSpace(logged.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "level=ERROR") || !strings.Contains(lines[0], "x") {
		t.Fatalf("log = %q", logged.String())
	}
	if strings.Contains(logged.String(), "SECRET") {
		t.Fatalf("the log has the token: %q", logged.String())
	}
}
