package api_test

// Drafts: a survey saved unfinished, seen only by its author, sent later (port of tests/test_drafts.py). Invented
// people. The cases that need pictures (a pair with one picture, sending a picture draft, switching to pictures, a
// draft's pictures counting as used) come with the picture routes.

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
)

// refusal checks the answer is the refusal `code` with `status` and returns its detail (the code, or the code with
// its values).
func refusal(t *testing.T, r *apitest.Response, status int, code string) any {
	t.Helper()
	detail := r.Detail()
	got := detail
	if m, ok := detail.(map[string]any); ok {
		got = m["code"]
	}
	if r.Status != status || got != code {
		t.Fatalf("answer %d %s, want %d %s", r.Status, r.Body, status, code)
	}
	return detail
}

func newDraft(t *testing.T, w *apitest.World, body map[string]any) string {
	t.Helper()
	r := w.Call(admin, http.MethodPost, "/api/drafts", body)
	if r.Status != http.StatusCreated {
		t.Fatalf("new draft: %d %s", r.Status, r.Body)
	}
	return r.JSON()["id"].(string)
}

func saveDraft(w *apitest.World, sid, who string, body map[string]any) *apitest.Response {
	return w.Call(who, http.MethodPut, "/api/drafts/"+sid, body)
}

func sendDraft(w *apitest.World, sid, who string, people ...string) *apitest.Response {
	ids := []int64{}
	for _, n := range people {
		ids = append(ids, w.ID[n])
	}
	return w.Call(who, http.MethodPost, "/api/drafts/"+sid+"/send", map[string]any{"participants": ids})
}

// textsOf are the texts of the view's entries.
func textsOf(view map[string]any) []string {
	out := []string{}
	for _, i := range view["round"].(map[string]any)["items"].([]any) {
		out = append(out, i.(map[string]any)["text"].(string))
	}
	return out
}

func viewOf(t *testing.T, w *apitest.World, who, sid string) map[string]any {
	t.Helper()
	r := w.View(who, sid)
	mustStatus(t, r, 200, nil)
	return r.JSON()
}

func TestSaveUnfinishedDraft(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "", "items": []string{"Zoo", ""}})
	view := viewOf(t, w, admin, sid)
	if view["draft"] != true || view["title"] != "" {
		t.Errorf("draft %v title %q", view["draft"], view["title"])
	}
	if p, ok := view["participants"].([]any); !ok || len(p) != 0 {
		t.Errorf("participants = %v, want []", view["participants"])
	}
	if view["round"].(map[string]any)["opened_at"] != nil {
		t.Errorf("opened_at = %v", view["round"])
	}
	// A blank entry is the form's empty row: not stored
	if got := textsOf(view); !slices.Equal(got, []string{"Zoo"}) {
		t.Errorf("texts %v", got)
	}
}

func TestSaveReplacesTheContent(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "Ferien", "items": []string{"Zoo"}})
	r := saveDraft(w, sid, admin, map[string]any{"title": "Sommerferien", "items": []string{"Strand", "Berge"}})
	mustStatus(t, r, 200, nil)
	view := r.JSON()
	if view["title"] != "Sommerferien" || !slices.Equal(textsOf(view), []string{"Strand", "Berge"}) {
		t.Errorf("saved %v", view)
	}
	// The old entries are gone, not left behind as items
	if n := count(t, w, "items"); n != 2 {
		t.Errorf("%d items, want 2", n)
	}
}

func TestDraftLimitsStillApply(t *testing.T) {
	w := apitest.NewFamily(t)
	many := []string{}
	for n := range 31 {
		many = append(many, fmt.Sprintf("P%d", n))
	}
	post := func(body map[string]any) *apitest.Response {
		return w.Call(admin, http.MethodPost, "/api/drafts", body)
	}
	refusal(t, post(map[string]any{"items": many}), 400, "too_many_items")
	refusal(t, post(map[string]any{"items": []string{"Zoo", "zoo"}}), 400, "items_duplicate")
	refusal(t, post(map[string]any{"title": strings.Repeat("x", 121)}), 400, "title_too_long")
	refusal(t, post(map[string]any{"items": []string{strings.Repeat("x", 201)}}), 400, "item_too_long")
	if n := count(t, w, "surveys"); n != 0 {
		t.Errorf("%d surveys after the refusals", n)
	}
}

func TestADraftTakesItsOwnKindsFieldsOnly(t *testing.T) {
	w := apitest.NewFamily(t)
	post := func(body map[string]any) *apitest.Response {
		return w.Call(admin, http.MethodPost, "/api/drafts", body)
	}
	refusal(t, post(map[string]any{"question": "Welches?"}), 400, "fields_wrong_kind")
	refusal(t, post(map[string]any{"kind": "pictures", "items": []string{"Zoo"}}), 400, "fields_wrong_kind")
	// Switching a draft to pictures with its entries still sent is the same refusal, and changes nothing
	sid := newDraft(t, w, map[string]any{"title": "Ferien", "items": []string{"Zoo"}})
	refusal(t, saveDraft(w, sid, admin, map[string]any{"kind": "pictures", "items": []string{"Zoo"}}), 400, "fields_wrong_kind")
	if view := viewOf(t, w, admin, sid); view["kind"] != "yes_no" || !slices.Equal(textsOf(view), []string{"Zoo"}) {
		t.Errorf("draft changed: %v", view)
	}
}

func TestDraftInvisibleToOthers(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "Geheim", "items": []string{"Zoo"}})
	for _, who := range []string{"Lena", "Tim"} {
		mustStatus(t, w.View(who, sid), 404, nil)
		mustStatus(t, saveDraft(w, sid, who, map[string]any{"title": "x"}), 404, nil)
		mustStatus(t, sendDraft(w, sid, who, "Lena"), 404, nil)
		mustStatus(t, w.Call(who, http.MethodGet, "/api/surveys/"+sid+"/results", nil), 404, nil)
		mustStatus(t, w.Call(who, http.MethodPut, "/api/surveys/"+sid+"/answers", map[string]any{"round": 1, "answers": []any{}}), 404, nil)
		mustStatus(t, w.Call(who, http.MethodDelete, "/api/surveys/"+sid, nil), 404, nil)
	}
	// Nothing they tried changed it
	if view := viewOf(t, w, admin, sid); view["title"] != "Geheim" || view["draft"] != true {
		t.Errorf("draft changed: %v", view)
	}
}

func TestDraftNotOnAnyonesStartPage(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "", "items": []string{"Zoo", "Kino"}})
	sent := w.Create(apitest.Survey{})
	home := w.Home(admin)
	drafts := list(home["drafts"])
	if len(drafts) != 1 || drafts[0]["id"] != sid || drafts[0]["title"] != "" || drafts[0]["kind"] != "yes_no" || drafts[0]["size"] != 2.0 {
		t.Errorf("drafts %v", drafts)
	}
	if mine := list(home["mine"]); len(mine) != 1 || mine[0]["id"] != sent {
		t.Errorf("mine %v", mine)
	}
	for _, who := range []string{"Lena", "Tim"} {
		h := w.Home(who)
		if d := h["drafts"].([]any); len(d) != 0 {
			t.Errorf("%s sees drafts %v", who, d)
		}
		for _, s := range list(h["to_answer"]) {
			if s["id"] == sid {
				t.Errorf("%s is asked to answer the draft", who)
			}
		}
	}
}

func TestDraftsNewestFirst(t *testing.T) {
	w := apitest.NewFamily(t)
	first := newDraft(t, w, map[string]any{"title": "Eins"})
	second := newDraft(t, w, map[string]any{"title": "Zwei"})
	var got []any
	for _, d := range list(w.Home(admin)["drafts"]) {
		got = append(got, d["id"])
	}
	if !slices.Equal(got, []any{second, first}) {
		t.Errorf("drafts %v, want %v", got, []string{second, first})
	}
}

func TestSendChecksEverythingAndKeepsTheDraft(t *testing.T) {
	w := apitest.NewFamily(t)
	yesNo := newDraft(t, w, map[string]any{"title": "", "items": []string{"Zoo"}})
	before := viewOf(t, w, admin, yesNo)
	refusal(t, sendDraft(w, yesNo, admin, "Lena"), 400, "title_empty")
	refusal(t, sendDraft(w, newDraft(t, w, map[string]any{"title": "Ferien"}), admin, "Lena"), 400, "items_missing")
	mustStatus(t, saveDraft(w, yesNo, admin, map[string]any{"title": "Ausflug", "items": []string{"Zoo"}}), 200, nil)
	refusal(t, sendDraft(w, yesNo, admin), 400, "participants_missing")
	after := viewOf(t, w, admin, yesNo)
	if after["draft"] != true || len(after["participants"].([]any)) != 0 || !slices.Equal(textsOf(after), textsOf(before)) {
		t.Errorf("a refused send changed the draft: %v", after)
	}
}

func TestSendOpensRoundOne(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "Ausflug", "items": []string{"Zoo", "Kino"}})
	r := sendDraft(w, sid, admin, "Lena")
	mustStatus(t, r, 200, nil)
	view := r.JSON()
	if view["draft"] != false || view["round"].(map[string]any)["opened_at"] == nil {
		t.Errorf("sent view %v", view)
	}
	people := list(view["participants"])
	if len(people) != 1 || people[0]["person"].(map[string]any)["name"] != "Lena" {
		t.Errorf("participants %v", people)
	}
	if to := list(w.Home("Lena")["to_answer"]); len(to) != 1 || to[0]["id"] != sid {
		t.Errorf("Lena's to_answer %v", to)
	}
	mustStatus(t, w.Answer("Lena", sid, "yes"), 200, nil)
	// The draft is a survey now, off the author's drafts
	if d := w.Home(admin)["drafts"].([]any); len(d) != 0 {
		t.Errorf("drafts after sending: %v", d)
	}
}

func TestSendTrimsTheTextsAndRefusesUnknownPeople(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "  Ausflug ", "items": []string{" Zoo "}})
	r := w.Call(admin, http.MethodPost, "/api/drafts/"+sid+"/send", map[string]any{"participants": []int64{9999}})
	refusal(t, r, 400, "unknown_person")
	view := viewOf(t, w, admin, sid)
	if view["draft"] != true {
		t.Errorf("a refused send opened the round: %v", view)
	}
	mustStatus(t, sendDraft(w, sid, admin, "Lena"), 200, nil)
	if view := viewOf(t, w, admin, sid); view["title"] != "Ausflug" || !slices.Equal(textsOf(view), []string{"Zoo"}) {
		t.Errorf("sent %v", view)
	}
}

func TestOpenRoundActionsRefuseADraft(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "Ausflug", "items": []string{"Zoo"}})
	path := "/api/surveys/" + sid
	refusal(t, w.Call(admin, http.MethodPost, path+"/round/close", nil), 409, "not_sent_yet")
	refusal(t, w.Call(admin, http.MethodPatch, path+"/round", map[string]any{"title": "Neu"}), 409, "not_sent_yet")
	again := map[string]any{
		"title": "Ausflug", "items": []map[string]any{{"item_id": nil, "text": "Zoo"}}, "participants": []int64{w.ID["Lena"]},
	}
	refusal(t, w.Call(admin, http.MethodPost, path+"/rounds", again), 409, "not_sent_yet")
	refusal(t, w.Call(admin, http.MethodPut, path+"/answers", map[string]any{"round": 1, "answers": []any{}}), 409, "not_sent_yet")
	refusal(t, w.Call(admin, http.MethodGet, path+"/results", nil), 409, "not_sent_yet")
}

func TestDraftRoutesRefuseASentSurvey(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	refusal(t, saveDraft(w, sid, admin, map[string]any{"title": "Neu"}), 409, "already_sent")
	refusal(t, sendDraft(w, sid, admin, "Lena"), 409, "already_sent")
}

func TestSavingAfterSendingFromAnotherTab(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "Ausflug", "items": []string{"Zoo"}})
	mustStatus(t, sendDraft(w, sid, admin, "Lena"), 200, nil)
	refusal(t, saveDraft(w, sid, admin, map[string]any{"title": "Anders", "items": []string{"Kino"}}), 409, "already_sent")
	if view := viewOf(t, w, admin, sid); view["title"] != "Ausflug" || !slices.Equal(textsOf(view), []string{"Zoo"}) {
		t.Errorf("view %v", view)
	}
}

func TestTheAuthorDeletesADraft(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "Ausflug", "items": []string{"Zoo"}})
	mustStatus(t, w.Call(admin, http.MethodDelete, "/api/surveys/"+sid, nil), 204, nil)
	mustStatus(t, w.View(admin, sid), 404, nil)
	if n := count(t, w, "items"); n != 0 {
		t.Errorf("%d items left", n)
	}
}

// count is the number of rows in a table (no request may be running).
func count(t *testing.T, w *apitest.World, table string) int {
	t.Helper()
	var n int
	if err := w.DB.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
