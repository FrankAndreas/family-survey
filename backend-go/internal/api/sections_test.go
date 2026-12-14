package api_test

// Sections: headings between a round's entries, stored per round (port of tests/test_sections.py). Invented people.
// The cases over pictures (sections for pictures, drafts with picture pairs) come with the picture routes.

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
)

type sect struct {
	Title string
	Start int
}

func sec(pairs ...sect) []map[string]any {
	out := []map[string]any{}
	for _, p := range pairs {
		out = append(out, map[string]any{"title": p.Title, "start": p.Start})
	}
	return out
}

var (
	hotelItems    = []string{"Hotel", "Camping", "Kochen"}
	hotelSections = []sect{{"Unterkunft", 0}, {"Essen", 2}}
)

// createWith is POST /api/surveys "Ferien" with the items and sections, asking `people`.
func createWith(w *apitest.World, items []string, sections []sect, people ...string) *apitest.Response {
	ids := []int64{}
	for _, n := range people {
		ids = append(ids, w.ID[n])
	}
	return w.Call(admin, http.MethodPost, "/api/surveys", map[string]any{
		"title": "Ferien", "items": items, "sections": sec(sections...), "participants": ids,
	})
}

func createdWith(t *testing.T, w *apitest.World, items []string, sections []sect) string {
	t.Helper()
	r := createWith(w, items, sections, "Lena")
	mustStatus(t, r, 201, nil)
	return r.JSON()["id"].(string)
}

func sectionsOf(view map[string]any) []sect {
	out := []sect{}
	for _, s := range list(view["round"].(map[string]any)["sections"]) {
		out = append(out, sect{s["title"].(string), int(s["start"].(float64))})
	}
	return out
}

func TestCreateWithSectionsReturnsThem(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := createdWith(t, w, hotelItems, hotelSections)
	view := viewOf(t, w, admin, sid)
	got := list(view["round"].(map[string]any)["sections"])
	want := []map[string]any{
		{"position": 0.0, "title": "Unterkunft", "start": 0.0},
		{"position": 1.0, "title": "Essen", "start": 2.0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sections %v, want %v", got, want)
	}
	// A participant sees the headings too
	if got := sectionsOf(viewOf(t, w, "Lena", sid)); !slices.Equal(got, hotelSections) {
		t.Errorf("Lena sees %v", got)
	}
}

func TestNoSectionsIsAnEmptyList(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	if got, ok := viewOf(t, w, admin, sid)["round"].(map[string]any)["sections"].([]any); !ok || len(got) != 0 {
		t.Errorf("sections = %v, want []", got)
	}
}

func TestSectionTitlesAreTrimmedAndMayRepeat(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := createdWith(t, w, hotelItems, []sect{{"  Essen ", 0}, {"Essen", 1}})
	if got := sectionsOf(viewOf(t, w, admin, sid)); !slices.Equal(got, []sect{{"Essen", 0}, {"Essen", 1}}) {
		t.Errorf("sections %v", got)
	}
}

func TestSectionLimits(t *testing.T) {
	w := apitest.NewFamily(t)
	items, tooMany := []string{}, []sect{}
	for n := range limits.MaxSections + 1 {
		items = append(items, "Punkt "+string(rune('A'+n)))
		tooMany = append(tooMany, sect{"S" + string(rune('A'+n)), n})
	}
	detail := refusal(t, createWith(w, items, tooMany, "Lena"), 400, "too_many_sections")
	if detail.(map[string]any)["max"] != float64(limits.MaxSections) {
		t.Errorf("detail %v", detail)
	}
	refusal(t, createWith(w, hotelItems, []sect{{"  ", 0}}, "Lena"), 400, "section_title_missing")
	detail = refusal(t, createWith(w, hotelItems, []sect{{strings.Repeat("x", limits.MaxSectionTitle+1), 0}}, "Lena"), 400, "section_title_too_long")
	if detail.(map[string]any)["max"] != float64(limits.MaxSectionTitle) {
		t.Errorf("detail %v", detail)
	}
	mustStatus(t, createWith(w, hotelItems, []sect{{strings.Repeat("x", limits.MaxSectionTitle), 0}}, "Lena"), 201, nil)
	for _, bad := range [][]sect{{{"A", 2}, {"B", 1}}, {{"A", -1}}, {{"A", 4}}} {
		refusal(t, createWith(w, hotelItems, bad, "Lena"), 400, "section_bad_start")
	}
}

func TestCreateRefusesAnEmptySection(t *testing.T) {
	w := apitest.NewFamily(t)
	detail := refusal(t, createWith(w, hotelItems, []sect{{"Leer", 0}, {"Voll", 0}}, "Lena"), 400, "section_empty")
	if detail.(map[string]any)["title"] != "Leer" {
		t.Errorf("detail %v", detail)
	}
	// The last section starting at the end has no entries either
	detail = refusal(t, createWith(w, hotelItems, []sect{{"A", 0}, {"Ende", 3}}, "Lena"), 400, "section_empty")
	if detail.(map[string]any)["title"] != "Ende" {
		t.Errorf("detail %v", detail)
	}
	if n := count(t, w, "round_sections"); n != 0 {
		t.Errorf("%d sections stored by refused creates", n)
	}
}

func TestDraftKeepsAnEmptySection(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "Ferien", "items": []string{"Hotel"}, "sections": sec(sect{"Unterkunft", 0}, sect{"Essen", 1})})
	if got := sectionsOf(viewOf(t, w, admin, sid)); !slices.Equal(got, []sect{{"Unterkunft", 0}, {"Essen", 1}}) {
		t.Errorf("sections %v", got)
	}
}

func TestSendDraftRefusesAnEmptySection(t *testing.T) {
	w := apitest.NewFamily(t)
	two := sec(sect{"Unterkunft", 0}, sect{"Essen", 1})
	sid := newDraft(t, w, map[string]any{"title": "Ferien", "items": []string{"Hotel"}, "sections": two})
	detail := refusal(t, sendDraft(w, sid, admin, "Lena"), 400, "section_empty")
	if detail.(map[string]any)["title"] != "Essen" {
		t.Errorf("detail %v", detail)
	}
	if viewOf(t, w, admin, sid)["draft"] != true {
		t.Error("a refused send opened the round")
	}
	// Filled, it goes
	mustStatus(t, saveDraft(w, sid, admin, map[string]any{"title": "Ferien", "items": []string{"Hotel", "Kochen"}, "sections": two}), 200, nil)
	r := sendDraft(w, sid, admin, "Lena")
	mustStatus(t, r, 200, nil)
	if got := sectionsOf(r.JSON()); !slices.Equal(got, []sect{{"Unterkunft", 0}, {"Essen", 1}}) {
		t.Errorf("sent sections %v", got)
	}
}

func TestDraftBlankEntriesKeepTheirSections(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "Ferien", "items": []string{"a", "", "b", "c"}, "sections": sec(sect{"X", 0}, sect{"Y", 2})})
	view := viewOf(t, w, admin, sid)
	if got := textsOf(view); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("texts %v", got)
	}
	// Y started at "b": the blank row before it is gone, so it starts at 1
	if got := sectionsOf(view); !slices.Equal(got, []sect{{"X", 0}, {"Y", 1}}) {
		t.Errorf("sections %v", got)
	}
}

func TestDraftSectionsStartInsideTheRows(t *testing.T) {
	w := apitest.NewFamily(t)
	// Starts are checked against the rows sent (blank ones included), before the blanks are dropped
	post := func(items []string, sections []sect) *apitest.Response {
		return w.Call(admin, http.MethodPost, "/api/drafts", map[string]any{"title": "x", "items": items, "sections": sec(sections...)})
	}
	refusal(t, post([]string{"a", ""}, []sect{{"X", 3}}), 400, "section_bad_start")
	refusal(t, post([]string{"a", "b"}, []sect{{"X", 1}, {"Y", 0}}), 400, "section_bad_start")
	refusal(t, post([]string{"a"}, []sect{{" ", 0}}), 400, "section_title_missing")
	mustStatus(t, post([]string{"a", ""}, []sect{{"X", 2}}), 201, nil)
}

func TestSavingADraftReplacesItsSections(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "Ferien", "items": []string{"a", "b"}, "sections": sec(sect{"X", 0}, sect{"Y", 1})})
	// The new rows reuse the keys (round, position) of the old ones
	r := saveDraft(w, sid, admin, map[string]any{"title": "Ferien", "items": []string{"a", "b"}, "sections": sec(sect{"Z", 1})})
	mustStatus(t, r, 200, nil)
	if got := sectionsOf(r.JSON()); !slices.Equal(got, []sect{{"Z", 1}}) {
		t.Errorf("sections %v", got)
	}
	r = saveDraft(w, sid, admin, map[string]any{"title": "Ferien", "items": []string{"a", "b"}})
	mustStatus(t, r, 200, nil)
	if got := sectionsOf(r.JSON()); len(got) != 0 {
		t.Errorf("sections %v, want none", got)
	}
}

func againWith(w *apitest.World, sid string, items []map[string]any, sections []sect) *apitest.Response {
	return w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/rounds", map[string]any{
		"title": "Ferien", "items": items, "sections": sec(sections...), "participants": []int64{w.ID["Lena"]},
	})
}

func closeRound(t *testing.T, w *apitest.World, sid string) {
	t.Helper()
	mustStatus(t, w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/round/close", nil), 200, nil)
}

func itemIDs(w *apitest.World, sid string) []any {
	var out []any
	for _, i := range w.Items(admin, sid) {
		out = append(out, i["item_id"])
	}
	return out
}

func TestSendAgainWithNewSections(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := createdWith(t, w, hotelItems, hotelSections)
	closeRound(t, w, sid)
	ids := itemIDs(w, sid)
	r := againWith(w, sid, []map[string]any{
		{"item_id": ids[0], "text": "Hotel"}, {"item_id": ids[2], "text": "Kochen"}, {"item_id": nil, "text": "Klettern"},
	}, []sect{{"Alles", 0}, {"Abenteuer", 2}})
	mustStatus(t, r, 200, nil)
	if got := sectionsOf(r.JSON()); !slices.Equal(got, []sect{{"Alles", 0}, {"Abenteuer", 2}}) {
		t.Errorf("sections %v", got)
	}
	// The first round keeps the headings it was shown with
	rounds := results(t, w, sid)
	for n, want := range [][]sect{hotelSections, {{"Alles", 0}, {"Abenteuer", 2}}} {
		var got []sect
		for _, s := range list(rounds[n]["sections"]) {
			got = append(got, sect{s["title"].(string), int(s["start"].(float64))})
		}
		if !slices.Equal(got, want) {
			t.Errorf("round %d sections %v, want %v", n+1, got, want)
		}
	}
}

func TestSendAgainRefusesAnEmptySection(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := createdWith(t, w, hotelItems, hotelSections)
	closeRound(t, w, sid)
	ids := itemIDs(w, sid)
	r := againWith(w, sid, []map[string]any{{"item_id": ids[0], "text": "Hotel"}}, []sect{{"A", 0}, {"Leer", 1}})
	detail := refusal(t, r, 400, "section_empty")
	if detail.(map[string]any)["title"] != "Leer" {
		t.Errorf("detail %v", detail)
	}
}

func TestSectionsOnAnOpenRoundSendAgainAreRefusedAsOpen(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := createdWith(t, w, hotelItems, hotelSections)
	ids := itemIDs(w, sid)
	r := againWith(w, sid, []map[string]any{{"item_id": ids[0], "text": "Hotel"}}, []sect{{"A", 0}})
	refusal(t, r, 409, "round_open")
}

func TestOnlyTheAuthorSendsSections(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := createdWith(t, w, hotelItems, hotelSections)
	rename := map[string]any{"sections": []map[string]any{{"position": 0, "title": "Neu"}}}
	for _, who := range []string{"Lena", "Tim"} {
		mustStatus(t, w.Call(who, http.MethodPatch, "/api/surveys/"+sid+"/round", rename), 404, nil)
		r := w.Call(who, http.MethodPost, "/api/surveys/"+sid+"/rounds", map[string]any{
			"title": "x", "items": []map[string]any{{"item_id": nil, "text": "a"}}, "sections": sec(sect{"A", 0}),
			"participants": []int64{w.ID["Lena"]},
		})
		mustStatus(t, r, 404, nil)
	}
	if got := sectionsOf(viewOf(t, w, admin, sid)); !slices.Equal(got, hotelSections) {
		t.Errorf("sections %v", got)
	}
}

func TestRenameSectionOnAnOpenRoundDoesNotAskAgain(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := createdWith(t, w, hotelItems, hotelSections)
	mustStatus(t, w.Answer("Lena", sid, "yes"), 200, nil)
	r := w.Call(admin, http.MethodPatch, "/api/surveys/"+sid+"/round", map[string]any{
		"sections": []map[string]any{{"position": 1, "title": "Kulinarik"}},
	})
	mustStatus(t, r, 200, nil)
	if got := sectionsOf(r.JSON()); !slices.Equal(got, []sect{{"Unterkunft", 0}, {"Kulinarik", 2}}) {
		t.Errorf("sections %v", got)
	}
	for _, i := range list(r.JSON()["round"].(map[string]any)["items"]) {
		if i["changed_at"] != nil {
			t.Errorf("an entry was marked reworded: %v", i)
		}
	}
	if got := statusOf(w, "Lena", sid); got != "submitted" {
		t.Errorf("Lena's status %v, want submitted", got)
	}
}

func TestOpenRoundRenameRefusesUnknownOrBad(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := createdWith(t, w, hotelItems, hotelSections)
	patch := func(sections ...map[string]any) *apitest.Response {
		return w.Call(admin, http.MethodPatch, "/api/surveys/"+sid+"/round", map[string]any{"sections": sections})
	}
	refusal(t, patch(map[string]any{"position": 2, "title": "Neu"}), 409, "sections_fixed_while_open")
	refusal(t, patch(map[string]any{"position": 0, "title": " "}), 400, "section_title_missing")
	refusal(t, patch(map[string]any{"position": 0, "title": "A"}, map[string]any{"position": 0, "title": "B"}), 409, "sections_fixed_while_open")
	if got := sectionsOf(viewOf(t, w, admin, sid)); !slices.Equal(got, hotelSections) {
		t.Errorf("a refused rename changed the sections: %v", got)
	}
	// An empty list renames nothing, and is no refusal
	mustStatus(t, patch(), 200, nil)
}

func TestRenameTrimsTheTitleAndSitsAfterTheOpenCheck(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := createdWith(t, w, hotelItems, hotelSections)
	r := w.Call(admin, http.MethodPatch, "/api/surveys/"+sid+"/round", map[string]any{
		"sections": []map[string]any{{"position": 0, "title": "  Schlafen "}},
	})
	mustStatus(t, r, 200, nil)
	if got := sectionsOf(r.JSON()); !slices.Equal(got, []sect{{"Schlafen", 0}, {"Essen", 2}}) {
		t.Errorf("sections %v", got)
	}
	closeRound(t, w, sid)
	refusal(t, w.Call(admin, http.MethodPatch, "/api/surveys/"+sid+"/round", map[string]any{
		"sections": []map[string]any{{"position": 0, "title": "Zu spaet"}},
	}), 409, "round_closed")
}

func TestDeleteSurveyWithSections(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := createdWith(t, w, hotelItems, hotelSections)
	mustStatus(t, w.Call(admin, http.MethodDelete, "/api/surveys/"+sid, nil), 204, nil)
	if n := count(t, w, "round_sections"); n != 0 {
		t.Errorf("%d sections left", n)
	}
}
