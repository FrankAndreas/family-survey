package api_test

// The survey API: home, answering, results (port of tests/test_api.py), plus the datetimes as FastAPI writes them and
// the close/submit race. Invented people.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
)

var noon = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

func statusOf(w *apitest.World, who, sid string) any {
	for _, s := range w.Home(who)["to_answer"].([]any) {
		if s.(map[string]any)["id"] == sid {
			return s.(map[string]any)["status"]
		}
	}
	return nil
}

// rewordAPI changes the texts of renames through PATCH /round, every entry sent (test_api.reword).
func rewordAPI(t *testing.T, w *apitest.World, sid string, renames map[string]string) {
	t.Helper()
	body := []map[string]any{}
	for _, i := range w.Items(admin, sid) {
		text := i["text"].(string)
		if to, ok := renames[text]; ok {
			text = to
		}
		body = append(body, map[string]any{"item_id": i["item_id"], "text": text})
	}
	if r := w.Call(admin, http.MethodPatch, "/api/surveys/"+sid+"/round", map[string]any{"items": body}); r.Status != 200 {
		t.Fatalf("reword: %d %s", r.Status, r.Body)
	}
}

func mustStatus(t *testing.T, r *apitest.Response, status int, detail any) {
	t.Helper()
	if r.Status != status || (detail != nil && r.Detail() != detail) {
		t.Fatalf("answer %d %s, want %d %v", r.Status, r.Body, status, detail)
	}
}

func results(t *testing.T, w *apitest.World, sid string) []map[string]any {
	t.Helper()
	var out struct {
		Rounds []map[string]any `json:"rounds"`
	}
	r := w.Call(admin, http.MethodGet, "/api/surveys/"+sid+"/results", nil)
	mustStatus(t, r, 200, nil)
	r.Decode(&out)
	return out.Rounds
}

func list(v any) []map[string]any {
	out := []map[string]any{}
	for _, x := range v.([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func byName(people []map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, p := range people {
		out[p["person"].(map[string]any)["name"].(string)] = p
	}
	return out
}

func valuesOf(m any) []any {
	out := []any{}
	for _, v := range m.(map[string]any) {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func TestHomeStatuses(t *testing.T) {
	w := apitest.NewFamily(t)
	w.SetNow(noon)
	sid := w.Create(apitest.Survey{})
	if s := statusOf(w, "Lena", sid); s != "new" {
		t.Errorf("status %v", s)
	}
	mustStatus(t, w.Answer("Lena", sid, "yes"), 200, nil)
	if s := statusOf(w, "Lena", sid); s != "submitted" {
		t.Errorf("status %v", s)
	}
	w.SetNow(time.Date(2026, 10, 30, 12, 5, 0, 0, time.UTC))
	rewordAPI(t, w, sid, map[string]string{"Zoo": "Tierpark"})
	if s := statusOf(w, "Lena", sid); s != "check" {
		t.Errorf("status %v", s)
	}
	entry := list(w.Home("Lena")["to_answer"])[0]
	if entry["author"].(map[string]any)["name"] != "Admin" || entry["round"] != 1.0 {
		t.Errorf("entry %v", entry)
	}
}

func TestMineCounts(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{Participants: []string{"Lena", "Tim"}})
	w.Answer("Lena", sid, "yes")
	want := map[string]any{"id": sid, "title": "Ausflug", "round": 1.0, "open": true, "submitted": 1.0, "total": 2.0}
	if got := list(w.Home(admin)["mine"])[0]; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("mine %v, want %v", got, want)
	}
	w.RemoveFromHub("Tim")
	if mine := list(w.Home(admin)["mine"])[0]; mine["submitted"] != 1.0 || mine["total"] != 1.0 {
		t.Errorf("mine %v", mine)
	}
	// One who answered and then lost access still counts
	w.RemoveFromHub("Lena")
	if mine := list(w.Home(admin)["mine"])[0]; mine["submitted"] != 1.0 || mine["total"] != 1.0 {
		t.Errorf("mine %v", mine)
	}
}

func TestMineOrdersOpenFirst(t *testing.T) {
	w := apitest.NewFamily(t)
	w.SetNow(noon)
	old := w.Create(apitest.Survey{Title: "Alt"})
	w.Call(admin, http.MethodPost, "/api/surveys/"+old+"/round/close", nil)
	w.SetNow(time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC))
	a := w.Create(apitest.Survey{Title: "A"})
	w.SetNow(time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC))
	b := w.Create(apitest.Survey{Title: "B"})
	var ids []string
	for _, s := range list(w.Home(admin)["mine"]) {
		ids = append(ids, s["id"].(string))
	}
	if !slices.Equal(ids, []string{b, a, old}) {
		t.Errorf("mine %v, want %v", ids, []string{b, a, old})
	}
}

// Ties (one frozen moment) keep the order the surveys were made in, as Python's stable sort does
func TestHomeKeepsTiesInTheOrderMade(t *testing.T) {
	w := apitest.NewFamily(t)
	w.SetNow(noon)
	first := w.Create(apitest.Survey{Title: "Eins"})
	second := w.Create(apitest.Survey{Title: "Zwei"})
	home := w.Home("Lena")
	var ids []string
	for _, s := range list(home["to_answer"]) {
		ids = append(ids, s["id"].(string))
	}
	if !slices.Equal(ids, []string{first, second}) {
		t.Errorf("to_answer %v, want %v", ids, []string{first, second})
	}
}

func TestParticipantLostAccessAfterSubmitting(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{Participants: []string{"Lena", "Mia"}})
	w.Answer("Lena", sid, "maybe")
	w.RemoveFromHub("Lena")
	answers := list(results(t, w, sid)[0]["answers"])
	for _, a := range answers {
		if a["person"].(map[string]any)["name"] != "Lena" || a["value"] != "maybe" {
			t.Errorf("answer %v", a)
		}
	}
	if len(answers) != 2 {
		t.Errorf("%d answers", len(answers))
	}
	people := byName(list(w.View(admin, sid).JSON()["participants"]))
	if people["Lena"]["active"] != false || people["Lena"]["submitted"] != true {
		t.Errorf("Lena %v", people["Lena"])
	}
	if people["Mia"]["active"] != true || people["Mia"]["submitted"] != false {
		t.Errorf("Mia %v", people["Mia"])
	}
}

func TestSubmitAfterCloseIs409(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	body := w.AnswersBody("Lena", sid, "yes", nil)
	w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/round/close", nil)
	mustStatus(t, w.Call("Lena", http.MethodPut, "/api/surveys/"+sid+"/answers", body), 409, "round_closed")
	if a := results(t, w, sid)[0]["answers"].([]any); len(a) != 0 {
		t.Errorf("answers %v", a)
	}
}

func TestAuthorParticipantSubmitAfterCloseIs409(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{Participants: []string{admin}})
	body := w.AnswersBody(admin, sid, "yes", nil)
	w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/round/close", nil)
	mustStatus(t, w.Call(admin, http.MethodPut, "/api/surveys/"+sid+"/answers", body), 409, "round_closed")
}

func TestSubmitAfterDeleteOrRemovalIs404(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{Participants: []string{"Lena", "Mia"}})
	body := w.AnswersBody("Lena", sid, "yes", nil)
	w.Call(admin, http.MethodPatch, "/api/surveys/"+sid+"/round", map[string]any{"remove": []int64{w.ID["Lena"]}})
	mustStatus(t, w.Call("Lena", http.MethodPut, "/api/surveys/"+sid+"/answers", body), 404, nil)
	mustStatus(t, w.Call(admin, http.MethodDelete, "/api/surveys/"+sid, nil), 204, nil)
	mustStatus(t, w.Call("Mia", http.MethodPut, "/api/surveys/"+sid+"/answers", body), 404, nil)
	mustStatus(t, w.View(admin, sid), 404, nil)
}

func TestBadAnswerValueIs422AndIncompleteIs409(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	bad := w.AnswersBody("Lena", sid, "vielleicht", nil)
	mustStatus(t, w.Call("Lena", http.MethodPut, "/api/surveys/"+sid+"/answers", bad), 422, nil)
	short := w.AnswersBody("Lena", sid, "no", w.Items("Lena", sid)[:1])
	mustStatus(t, w.Call("Lena", http.MethodPut, "/api/surveys/"+sid+"/answers", short), 409, "answers_incomplete")
}

// The handler's own check: the same entry twice is not a complete set
func TestTheSameEntryTwiceIsIncomplete(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	items := w.Items("Lena", sid)
	twice := w.AnswersBody("Lena", sid, "no", []map[string]any{items[0], items[0], items[1]})
	mustStatus(t, w.Call("Lena", http.MethodPut, "/api/surveys/"+sid+"/answers", twice), 409, "answers_incomplete")
}

func TestMyAnswersAndOldWordingInView(t *testing.T) {
	w := apitest.NewFamily(t)
	w.SetNow(noon)
	sid := w.Create(apitest.Survey{})
	w.Answer("Lena", sid, "no")
	view := w.View("Lena", sid).JSON()
	if v := valuesOf(view["my_answers"]); !slices.Equal(v, []any{"no"}) || view["my_submitted_at"] == nil {
		t.Errorf("view %v", view)
	}
	w.SetNow(time.Date(2026, 10, 30, 12, 5, 0, 0, time.UTC))
	rewordAPI(t, w, sid, map[string]string{"Zoo": "Tierpark"})
	items := map[string]map[string]any{}
	for _, i := range w.Items("Lena", sid) {
		items[i["text"].(string)] = i
	}
	if items["Tierpark"]["previous_text"] != "Zoo" || items["Tierpark"]["changed_since_my_submit"] != true {
		t.Errorf("Tierpark %v", items["Tierpark"])
	}
	if items["Strand"]["changed_since_my_submit"] != false {
		t.Errorf("Strand %v", items["Strand"])
	}
	old := map[any]bool{}
	for _, a := range list(results(t, w, sid)[0]["answers"]) {
		old[a["old_wording"]] = true
	}
	if !old[true] || !old[false] || len(old) != 2 {
		t.Errorf("old_wording %v", old)
	}
	if p := list(w.View(admin, sid).JSON()["participants"])[0]; p["needs_check"] != true {
		t.Errorf("participant %v", p)
	}
}

func TestDefaultParticipantsForTheAuthor(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{Participants: []string{"Lena", "Mia"}})
	w.RemoveFromHub("Mia")
	view := w.View(admin, sid).JSON()
	if fmt.Sprint(view["default_participants"]) != fmt.Sprint([]any{float64(w.ID["Lena"])}) {
		t.Errorf("default_participants %v", view["default_participants"])
	}
	var names []string
	for _, p := range list(view["participants"]) {
		names = append(names, p["person"].(map[string]any)["name"].(string))
	}
	if !slices.Equal(names, []string{"Lena", "Mia"}) {
		t.Errorf("participants %v", names)
	}
}

func TestChangesNeedTheCSRFHeaderWithCookie(t *testing.T) {
	w := apitest.NewFamily(t)
	body := map[string]any{"title": "X", "items": []string{"a"}, "participants": []int64{w.ID["Lena"]}}
	mustStatus(t, w.Do(http.MethodPost, "/api/surveys", body, apitest.Cookie(admin, false)), 403, "csrf")
	mustStatus(t, w.Do(http.MethodPost, "/api/surveys", body, apitest.Cookie(admin, true)), 201, nil)
}

func TestOutsideLoginWorks(t *testing.T) {
	w := apitest.NewFamily(t)
	mustStatus(t, w.Get("/api/home", apitest.Outside(admin)), 200, nil)
}

func TestCreateValidation(t *testing.T) {
	w := apitest.NewFamily(t)
	r := w.Call(admin, http.MethodPost, "/api/surveys", map[string]any{"title": " ", "items": []string{"a"}, "participants": []int64{w.ID["Lena"]}})
	mustStatus(t, r, 400, "title_empty")
}

// A refusal with values answers {"detail": {"code", <values>}}
func TestCreateRefusalCarriesTheLimit(t *testing.T) {
	w := apitest.NewFamily(t)
	long := fmt.Sprintf("%0121d", 0)
	r := w.Call(admin, http.MethodPost, "/api/surveys", map[string]any{"title": long, "items": []string{"a"}, "participants": []int64{w.ID["Lena"]}})
	if r.Status != 400 || fmt.Sprint(r.Detail()) != fmt.Sprint(map[string]any{"code": "title_too_long", "max": 120.0}) {
		t.Errorf("%d %s", r.Status, r.Body)
	}
}

func TestResultsCompareRounds(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	w.Answer("Lena", sid, "yes")
	w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/round/close", nil)
	ids := map[string]any{}
	for _, i := range w.Items(admin, sid) {
		ids[i["text"].(string)] = i["item_id"]
	}
	r := w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/rounds", map[string]any{
		"title": "Ausflug",
		"items": []map[string]any{
			{"item_id": ids["Strand"], "text": "Strand"}, {"item_id": ids["Zoo"], "text": "Tierpark"}, {"item_id": nil, "text": "Kino"},
		},
		"participants": []int64{w.ID["Lena"]},
	})
	mustStatus(t, r, 200, nil)
	rounds := results(t, w, sid)
	if len(rounds) != 2 || rounds[0]["number"] != 1.0 || rounds[1]["number"] != 2.0 {
		t.Fatalf("rounds %v", rounds)
	}
	textIDs := func(round map[string]any) map[string]any {
		out := map[string]any{}
		for _, i := range list(round["items"]) {
			out[i["text"].(string)] = i["item_id"]
		}
		return out
	}
	first, second := textIDs(rounds[0]), textIDs(rounds[1])
	if first["Zoo"] == nil || first["Zoo"] != second["Tierpark"] {
		t.Errorf("first %v, second %v", first, second)
	}
	if _, ok := first["Kino"]; ok || second["Kino"] == nil {
		t.Errorf("first %v, second %v", first, second)
	}
	if rounds[0]["submitted"] != 1.0 || rounds[0]["total"] != 1.0 || rounds[1]["submitted"] != 0.0 || rounds[1]["total"] != 1.0 {
		t.Errorf("counts %v / %v", rounds[0], rounds[1])
	}
}

// Results order answers by the person's name key, then by the entry's place, as Python sorts them
func TestResultsOrderAnswersByNameThenPlace(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{Participants: []string{"Tim", "Lena", "Mia"}, Items: []string{"Strand", "Zoo", "Kino"}})
	for _, who := range []string{"Tim", "Mia", "Lena"} {
		mustStatus(t, w.Answer(who, sid, "yes"), 200, nil)
	}
	texts := map[any]string{}
	for _, i := range w.Items(admin, sid) {
		texts[i["item_id"]] = i["text"].(string)
	}
	var got []string
	for _, a := range list(results(t, w, sid)[0]["answers"]) {
		got = append(got, a["person"].(map[string]any)["name"].(string)+":"+texts[a["item_id"]])
	}
	want := []string{"Lena:Strand", "Lena:Zoo", "Lena:Kino", "Mia:Strand", "Mia:Zoo", "Mia:Kino", "Tim:Strand", "Tim:Zoo", "Tim:Kino"}
	if !slices.Equal(got, want) {
		t.Errorf("answers %v", got)
	}
}

func TestStaleSubmitAfterRewordIs409AndStoresNothing(t *testing.T) {
	w := apitest.NewFamily(t)
	w.SetNow(noon)
	sid := w.Create(apitest.Survey{})
	w.Answer("Lena", sid, "no")
	stale := w.AnswersBody("Lena", sid, "yes", nil)
	w.SetNow(time.Date(2026, 10, 30, 12, 5, 0, 0, time.UTC))
	rewordAPI(t, w, sid, map[string]string{"Zoo": "Tierpark"})
	before := w.View("Lena", sid).JSON()
	mustStatus(t, w.Call("Lena", http.MethodPut, "/api/surveys/"+sid+"/answers", stale), 409, "survey_changed")
	after := w.View("Lena", sid).JSON()
	if fmt.Sprint(after["my_answers"]) != fmt.Sprint(before["my_answers"]) || !slices.Equal(valuesOf(after["my_answers"]), []any{"no"}) {
		t.Errorf("my_answers %v, before %v", after["my_answers"], before["my_answers"])
	}
	if after["my_submitted_at"] != before["my_submitted_at"] {
		t.Errorf("my_submitted_at %v, before %v", after["my_submitted_at"], before["my_submitted_at"])
	}
	if lena := byName(list(w.View(admin, sid).JSON()["participants"]))["Lena"]; lena["needs_check"] != true {
		t.Errorf("Lena %v", lena)
	}
	// The page reloaded and sends what it now shows
	mustStatus(t, w.Call("Lena", http.MethodPut, "/api/surveys/"+sid+"/answers", w.AnswersBody("Lena", sid, "yes", nil)), 200, nil)
}

func TestSubmitFromAnOldRoundIs409(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	old := w.AnswersBody("Lena", sid, "yes", nil)
	w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/round/close", nil)
	items := []map[string]any{}
	for _, i := range w.Items(admin, sid) {
		items = append(items, map[string]any{"item_id": i["item_id"], "text": i["text"]})
	}
	r := w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/rounds", map[string]any{"title": "Ausflug", "items": items, "participants": []int64{w.ID["Lena"]}})
	mustStatus(t, r, 200, nil)
	mustStatus(t, w.Call("Lena", http.MethodPut, "/api/surveys/"+sid+"/answers", old), 409, "survey_changed")
	if v := w.View("Lena", sid).JSON(); v["my_answers"] != nil {
		t.Errorf("my_answers %v", v["my_answers"])
	}
}

func TestCurrentSubmitIs200(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	r := w.Call("Lena", http.MethodPut, "/api/surveys/"+sid+"/answers", w.AnswersBody("Lena", sid, "maybe", nil))
	mustStatus(t, r, 200, nil)
	if v := valuesOf(r.JSON()["my_answers"]); !slices.Equal(v, []any{"maybe"}) {
		t.Errorf("my_answers %v", v)
	}
}

// Datetimes as FastAPI writes them: naive ISO 8601, the microseconds only when there are some
func TestRoundTimesAreWrittenAsFastAPIWritesThem(t *testing.T) {
	w := apitest.NewFamily(t)
	w.SetNow(noon)
	sid := w.Create(apitest.Survey{})
	w.SetNow(time.Date(2026, 10, 30, 12, 5, 0, 123456000, time.UTC))
	r := w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/round/close", nil)
	mustStatus(t, r, 200, nil)
	round := r.JSON()["round"].(map[string]any)
	if round["opened_at"] != "2026-10-30T12:00:00" || round["closed_at"] != "2026-10-30T12:05:00.123456" {
		t.Errorf("opened_at %v, closed_at %v", round["opened_at"], round["closed_at"])
	}
	first := results(t, w, sid)[0]
	if first["opened_at"] != "2026-10-30T12:00:00" || first["closed_at"] != "2026-10-30T12:05:00.123456" {
		t.Errorf("results: opened_at %v, closed_at %v", first["opened_at"], first["closed_at"])
	}
}

// The author's view of a yes/no survey: my_answers null until they answer, no pictures of its own
func TestTheAuthorsViewOfAYesNoSurvey(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	v := w.View(admin, sid).JSON()
	if v["my_answers"] != nil || v["my_submitted_at"] != nil || v["only_here_pictures"] != 0.0 || v["question"] != nil ||
		v["kind"] != "yes_no" || v["draft"] != false {
		t.Errorf("view %v", v)
	}
	if s := v["round"].(map[string]any)["sections"]; fmt.Sprint(s) != "[]" {
		t.Errorf("sections %v", s)
	}
	if v := w.View("Lena", sid).JSON(); v["only_here_pictures"] != nil {
		t.Errorf("only_here_pictures for a participant: %v", v["only_here_pictures"])
	}
}

func TestDeleteTakesOnlyPicturesDelete(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	mustStatus(t, w.Call(admin, http.MethodDelete, "/api/surveys/"+sid+"?pictures=keep", nil), 422, nil)
	mustStatus(t, w.Call(admin, http.MethodDelete, "/api/surveys/"+sid+"?pictures=delete", nil), 204, nil)
	mustStatus(t, w.View(admin, sid), 404, "not_found")
}

// Review focus 2: a close and a submit at the same moment leave one outcome. Either the answers came first (stored,
// round closed) or the close did (409 round_closed, nothing stored); never answers in a round closed before them.
func TestCloseWhileSubmittingKeepsOneOutcome(t *testing.T) {
	for n := range 10 {
		w := apitest.NewFamily(t)
		sid := w.Create(apitest.Survey{})
		body := w.AnswersBody("Lena", sid, "yes", nil)
		// Sent with DoRaw: it never stops the test, which a goroutine may not do
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		var submit, closing *apitest.Response
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			submit = w.DoRaw(http.MethodPut, "/api/surveys/"+sid+"/answers", string(raw), w.H["Lena"])
		}()
		go func() {
			defer wg.Done()
			<-start
			closing = w.Do(http.MethodPost, "/api/surveys/"+sid+"/round/close", nil, w.H[admin])
		}()
		close(start)
		wg.Wait()
		mustStatus(t, closing, 200, nil)
		first := results(t, w, sid)[0]
		answers := first["answers"].([]any)
		switch submit.Status {
		case 200:
			if len(answers) != 2 || first["submitted"] != 1.0 {
				t.Errorf("run %d: submit stored %v", n, first)
			}
		case 409:
			if submit.Detail() != "round_closed" || len(answers) != 0 || first["submitted"] != 0.0 {
				t.Errorf("run %d: refused submit left %v (%s)", n, first, submit.Body)
			}
		default:
			t.Errorf("run %d: submit %d %s", n, submit.Status, submit.Body)
		}
		if first["closed_at"] == nil {
			t.Errorf("run %d: round still open", n)
		}
	}
}
