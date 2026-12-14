package api_test

// Who sees what, through HTTP: the author sees everything, a participant only the open round's questions, anyone
// else nothing (404, never 403). Port of tests/test_visibility.py; its picture cases come with the picture routes.
// Invented people.

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
)

func TestOutsiderGets404Everywhere(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	item := w.Items(admin, sid)[0]["item_id"]
	base := "/api/surveys/" + sid
	for _, c := range []struct {
		method, url string
		body        any
	}{
		{http.MethodGet, base, nil},
		{http.MethodPatch, base + "/round", map[string]any{"title": "Neu"}},
		{http.MethodPost, base + "/round/close", nil},
		{http.MethodPost, base + "/rounds", map[string]any{"title": "x", "items": []any{map[string]any{"item_id": item, "text": "a"}}, "participants": []int{1}}},
		{http.MethodPut, base + "/answers", map[string]any{"round": 1, "answers": []any{map[string]any{"item_id": item, "value": "yes", "changed_at": nil}}}},
		{http.MethodDelete, base, nil},
		{http.MethodGet, base + "/results", nil},
	} {
		if r := w.Call("Tim", c.method, c.url, c.body); r.Status != 404 || r.Detail() != "not_found" {
			t.Errorf("%s %s: %d %s", c.method, c.url, r.Status, r.Body)
		}
	}
	// And nothing happened
	if v := w.View(admin, sid).JSON(); v["title"] != "Ausflug" || v["round"].(map[string]any)["closed_at"] != nil {
		t.Errorf("view %v", v)
	}
}

func TestParticipantCannotSeeResultsOrParticipants(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	view := w.View("Lena", sid).JSON()
	if view["participants"] != nil || view["default_participants"] != nil {
		t.Errorf("view %v", view)
	}
	if view["is_participant"] != true || view["is_author"] != false {
		t.Errorf("view %v", view)
	}
	base := "/api/surveys/" + sid
	for _, c := range []struct {
		method, url string
		body        any
	}{
		{http.MethodGet, base + "/results", nil},
		{http.MethodPatch, base + "/round", map[string]any{"title": "x"}},
		{http.MethodPost, base + "/round/close", nil},
		{http.MethodPost, base + "/rounds", map[string]any{"title": "x", "items": []any{}, "participants": []any{}}},
		{http.MethodDelete, base, nil},
	} {
		if r := w.Call("Lena", c.method, c.url, c.body); r.Status != 404 || r.Detail() != "not_found" {
			t.Errorf("%s %s: %d %s", c.method, c.url, r.Status, r.Body)
		}
	}
}

func TestParticipantLosesSightWhenClosed(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	mustStatus(t, w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/round/close", nil), 200, nil)
	// The link tells them it is closed; they are not left with an unexplained "not found"
	mustStatus(t, w.View("Lena", sid), 409, "round_closed")
	if a := w.Home("Lena")["to_answer"].([]any); len(a) != 0 {
		t.Errorf("to_answer %v", a)
	}
	// Closed-round participants still see nothing of the author-only routes
	mustStatus(t, w.Call("Lena", http.MethodGet, "/api/surveys/"+sid+"/results", nil), 404, "not_found")
	mustStatus(t, w.View("Tim", sid), 404, "not_found")
}

func TestPastParticipantNotInNewRound(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{Participants: []string{"Lena", "Tim"}})
	w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/round/close", nil)
	items := []map[string]any{}
	for _, i := range w.Items(admin, sid) {
		items = append(items, map[string]any{"item_id": i["item_id"], "text": i["text"]})
	}
	r := w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/rounds", map[string]any{"title": "Ausflug", "items": items, "participants": []int64{w.ID["Tim"]}})
	mustStatus(t, r, 200, nil)
	if n := r.JSON()["round"].(map[string]any)["number"]; n != 2.0 {
		t.Errorf("round %v", n)
	}
	mustStatus(t, w.View("Lena", sid), 404, "not_found")
	if a := w.Home("Lena")["to_answer"].([]any); len(a) != 0 {
		t.Errorf("to_answer %v", a)
	}
	mustStatus(t, w.View("Tim", sid), 200, nil)
}

func TestAuthorWhoIsParticipant(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{Participants: []string{admin, "Lena"}})
	home := w.Home(admin)
	if a, m := list(home["to_answer"]), list(home["mine"]); len(a) != 1 || a[0]["id"] != sid || len(m) != 1 || m[0]["id"] != sid {
		t.Errorf("home %v", home)
	}
	if v := w.View(admin, sid).JSON(); v["is_author"] != true || v["is_participant"] != true {
		t.Errorf("view %v", v)
	}
}

func TestMalformedIDIs404(t *testing.T) {
	w := apitest.NewFamily(t)
	mustStatus(t, w.Call(admin, http.MethodGet, "/api/surveys/not-a-uuid", nil), 404, "not_found")
	mustStatus(t, w.Call(admin, http.MethodDelete, "/api/surveys/not-a-uuid", nil), 404, nil)
}

func TestOnlyTheCanonicalSpellingOfAnIDIsFound(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	mustStatus(t, w.View(admin, sid), 200, nil)
	// Other spellings of the same uuid are not the id we handed out
	for _, other := range []string{
		stripDashes(sid), "{" + sid + "}", "urn:uuid:" + sid, " " + sid,
	} {
		if r := w.View(admin, url.PathEscape(other)); r.Status != 404 || r.Detail() != "not_found" {
			t.Errorf("%q: %d %s", other, r.Status, r.Body)
		}
	}
}

func stripDashes(s string) string {
	out := []rune{}
	for _, r := range s {
		if r != '-' {
			out = append(out, r)
		}
	}
	return string(out)
}

func TestResultsNeverLeakPrivateFields(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{Participants: []string{"Lena", "Mia"}})
	w.Answer("Lena", sid, "yes")
	res := w.Call(admin, http.MethodGet, "/api/surveys/"+sid+"/results", nil).JSON()
	view := w.View(admin, sid).JSON()
	home := w.Home(admin)
	var keys func(node any) []string
	keys = func(node any) []string {
		var out []string
		switch n := node.(type) {
		case map[string]any:
			for k, v := range n {
				out = append(out, k)
				out = append(out, keys(v)...)
			}
		case []any:
			for _, v := range n {
				out = append(out, keys(v)...)
			}
		}
		return out
	}
	for _, doc := range []any{res, view, home} {
		for _, k := range keys(doc) {
			if k == "email" || k == "role" || k == "theme" || k == "language" {
				t.Errorf("private field %q in %v", k, doc)
			}
		}
	}
	person := list(list(res["rounds"])[0]["answers"])[0]["person"].(map[string]any)
	if len(person) != 3 || person["id"] == nil || person["name"] == nil {
		t.Errorf("person %v", person)
	}
	if _, ok := person["color"]; !ok {
		t.Errorf("person %v", person)
	}
}
