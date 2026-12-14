package api_test

// Picture surveys: pairs, a/b answers, a pair's identity across rounds, deleting with pictures (port of
// tests/test_picture_surveys.py). Invented people, generated pictures.

import (
	"net/http"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
)

func pairs(given ...[]string) []map[string]any {
	out := []map[string]any{}
	for _, p := range given {
		out = append(out, apitest.Pair(p[0], p[1], p[2:]...))
	}
	return out
}

// pictureBody is test_picture_surveys.body: a picture survey for Lena unless said otherwise.
func pictureBody(w *apitest.World, ps []map[string]any, question string) map[string]any {
	return map[string]any{
		"title": "Ferien", "kind": "pictures", "question": question, "pairs": ps, "participants": []int64{w.ID["Lena"]},
	}
}

func createPictureSurvey(w *apitest.World, body map[string]any) *apitest.Response {
	return w.Call(admin, http.MethodPost, "/api/surveys", body)
}

// answerPairs answers the round's pairs in order with values, as `who`'s page would.
func answerPairs(t *testing.T, w *apitest.World, who, sid string, values ...string) *apitest.Response {
	t.Helper()
	var view struct {
		Round struct {
			Number int              `json:"number"`
			Items  []map[string]any `json:"items"`
		} `json:"round"`
	}
	w.View(who, sid).Decode(&view)
	answers := []map[string]any{}
	for n, v := range values {
		i := view.Round.Items[n]
		answers = append(answers, map[string]any{"item_id": i["item_id"], "value": v, "changed_at": i["changed_at"]})
	}
	return w.Call(who, http.MethodPut, "/api/surveys/"+sid+"/answers", map[string]any{"round": view.Round.Number, "answers": answers})
}

// againPair is a pair of send again: (item_id or nil, picture_a, picture_b, label_a, label_b).
type againPair struct {
	item         any
	a, b, la, lb string
}

func again(w *apitest.World, sid, question string, ps []againPair, participants ...string) *apitest.Response {
	if participants == nil {
		participants = []string{"Lena"}
	}
	body := []map[string]any{}
	for _, p := range ps {
		body = append(body, map[string]any{"item_id": p.item, "picture_a": p.a, "picture_b": p.b, "label_a": p.la, "label_b": p.lb})
	}
	people := []int64{}
	for _, n := range participants {
		people = append(people, w.ID[n])
	}
	return w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/rounds", map[string]any{
		"title": "Ferien", "question": question, "pairs": body, "participants": people,
	})
}

func surveyCount(t *testing.T, w *apitest.World) int { return count(t, w, "surveys") }

func pairOf(i map[string]any) []any {
	return []any{i["picture_a"], i["picture_b"], i["label_a"], i["label_b"]}
}

// Creating

func TestCreateAPictureSurvey(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(4)
	r := createPictureSurvey(w, pictureBody(w, pairs([]string{p[0], p[1], " Strand ", "Berge"}, []string{p[2], p[3]}), "  Welches gefällt dir?  "))
	mustStatus(t, r, 201, nil)
	sid := r.JSON()["id"].(string)
	view := w.View(admin, sid).JSON()
	if view["kind"] != "pictures" || view["question"] != "Welches gefällt dir?" {
		t.Errorf("%v %v", view["kind"], view["question"])
	}
	items := w.Items(admin, sid)
	if got := pairOf(items[0]); !reflect.DeepEqual(got, []any{p[0], p[1], "Strand", "Berge"}) || items[0]["text"] != "Strand / Berge" {
		t.Errorf("first %v", items[0])
	}
	if got := pairOf(items[1]); !reflect.DeepEqual(got, []any{p[2], p[3], "", ""}) || items[1]["text"] != "" {
		t.Errorf("second %v", items[1])
	}
	// The participant sees the same pairs
	lena := w.Items("Lena", sid)
	if lena[0]["picture_a"] != p[0] || lena[1]["picture_a"] != p[2] {
		t.Errorf("Lena sees %v", lena)
	}
}

func TestAYesNoSurveyHasNoPictureFields(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	view := w.View(admin, sid).JSON()
	if view["kind"] != "yes_no" || view["question"] != nil || view["only_here_pictures"] != 0.0 {
		t.Errorf("%v %v %v", view["kind"], view["question"], view["only_here_pictures"])
	}
	nothing := []any{nil, nil, nil, nil}
	if got := pairOf(w.Items(admin, sid)[0]); !reflect.DeepEqual(got, nothing) {
		t.Errorf("item %v", got)
	}
	if got := pairOf(list(results(t, w, sid)[0]["items"])[0]); !reflect.DeepEqual(got, nothing) {
		t.Errorf("result %v", got)
	}
}

func TestQuestionEmpty(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	refusal(t, createPictureSurvey(w, pictureBody(w, pairs(p), "   ")), 400, "question_empty")
	if n := surveyCount(t, w); n != 0 {
		t.Errorf("%d surveys", n)
	}
}

func TestQuestionTooLong(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	r := createPictureSurvey(w, pictureBody(w, pairs(p), strings.Repeat("x", limits.MaxQuestion+1)))
	if d := refusal(t, r, 400, "question_too_long"); d.(map[string]any)["max"] != float64(limits.MaxQuestion) {
		t.Errorf("%v", d)
	}
	if n := surveyCount(t, w); n != 0 {
		t.Errorf("%d surveys", n)
	}
	// At the limit is fine
	mustStatus(t, createPictureSurvey(w, pictureBody(w, pairs(p), strings.Repeat("x", limits.MaxQuestion))), 201, nil)
}

func TestPairsMissing(t *testing.T) {
	w := apitest.NewFamily(t)
	refusal(t, createPictureSurvey(w, pictureBody(w, pairs(), "Welches?")), 400, "pairs_missing")
	if n := surveyCount(t, w); n != 0 {
		t.Errorf("%d surveys", n)
	}
}

func TestTooManyPairs(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(limits.MaxPairs + 2)
	var ps [][]string
	for i := 1; i < limits.MaxPairs+2; i++ {
		ps = append(ps, []string{p[0], p[i]})
	}
	if len(ps) != 21 {
		t.Fatalf("%d pairs", len(ps))
	}
	d := refusal(t, createPictureSurvey(w, pictureBody(w, pairs(ps...), "Welches?")), 400, "too_many_pairs")
	if d.(map[string]any)["max"] != float64(limits.MaxPairs) {
		t.Errorf("%v", d)
	}
	if n := surveyCount(t, w); n != 0 {
		t.Errorf("%d surveys", n)
	}
	mustStatus(t, createPictureSurvey(w, pictureBody(w, pairs(ps[:limits.MaxPairs]...), "Welches?")), 201, nil)
}

func TestPairIncomplete(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(1)
	refusal(t, createPictureSurvey(w, pictureBody(w, pairs([]string{p[0], ""}), "Welches?")), 400, "pair_incomplete")
	refusal(t, createPictureSurvey(w, pictureBody(w, pairs([]string{"  ", p[0]}), "Welches?")), 400, "pair_incomplete")
	if n := surveyCount(t, w); n != 0 {
		t.Errorf("%d surveys", n)
	}
}

func TestPairSamePicture(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(1)
	refusal(t, createPictureSurvey(w, pictureBody(w, pairs([]string{p[0], p[0]}), "Welches?")), 400, "pair_same_picture")
	// The same picture spelled in upper case is still the same picture
	refusal(t, createPictureSurvey(w, pictureBody(w, pairs([]string{p[0], strings.ToUpper(p[0])}), "Welches?")), 400, "pair_same_picture")
	if n := surveyCount(t, w); n != 0 {
		t.Errorf("%d surveys", n)
	}
}

func TestPairsDuplicate(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	r := createPictureSurvey(w, pictureBody(w, pairs([]string{p[0], p[1], "x", "y"}, []string{p[1], p[0], "y", "x"}), "Welches?"))
	refusal(t, r, 400, "pairs_duplicate")
	if n := surveyCount(t, w); n != 0 {
		t.Errorf("%d surveys", n)
	}
}

func TestPairLabelTooLong(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	refusal(t, createPictureSurvey(w, pictureBody(w, pairs([]string{p[0], p[1], strings.Repeat("x", limits.MaxLabel+1), ""}), "Welches?")), 400, "label_too_long")
	if n := surveyCount(t, w); n != 0 {
		t.Errorf("%d surveys", n)
	}
	mustStatus(t, createPictureSurvey(w, pictureBody(w, pairs([]string{p[0], p[1], "", strings.Repeat("x", limits.MaxLabel)}), "Welches?")), 201, nil)
}

func TestUnknownPicture(t *testing.T) {
	for _, whose := range []string{"someone_else", "random", "malformed"} {
		t.Run(whose, func(t *testing.T) {
			w := apitest.NewFamily(t)
			mine := w.Picture(admin, apitest.Red)
			other := map[string]func() string{
				"someone_else": func() string { return w.Picture("Lena", rgb(1, 2, 3)) },
				"random":       func() string { return "0b6e7f6c-3c1e-4a0e-9a59-5d2b8f0c1a2b" },
				"malformed":    func() string { return "not-an-id" },
			}[whose]()
			refusal(t, createPictureSurvey(w, pictureBody(w, pairs([]string{mine, other}), "Welches?")), 400, "unknown_picture")
			if n, m := surveyCount(t, w), count(t, w, "round_items"); n != 0 || m != 0 {
				t.Errorf("%d surveys, %d round items", n, m)
			}
		})
	}
}

func TestTheSameLabelsOnDifferentPairsAreFine(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(4)
	r := createPictureSurvey(w, pictureBody(w, pairs([]string{p[0], p[1], "A", "B"}, []string{p[2], p[3], "A", "B"}), "Welches?"))
	mustStatus(t, r, 201, nil)
	if got := textsOf(w.View(admin, r.JSON()["id"].(string)).JSON()); !slices.Equal(got, []string{"A / B", "A / B"}) {
		t.Errorf("%v", got)
	}
}

// Answering

func TestAnswersAAndB(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(4)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1]}, []string{p[2], p[3]})})
	r := answerPairs(t, w, "Lena", sid, "a", "b")
	mustStatus(t, r, 200, nil)
	got := []string{}
	for _, v := range r.JSON()["my_answers"].(map[string]any) {
		got = append(got, v.(string))
	}
	sort.Strings(got)
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("%v", got)
	}
}

func TestYesNoAnswersAreRefusedOnAPictureSurvey(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs(p)})
	refusal(t, answerPairs(t, w, "Lena", sid, "yes"), 422, "answer_wrong_kind")
	if a := w.View("Lena", sid).JSON()["my_answers"]; a != nil {
		t.Errorf("%v", a)
	}
}

func TestPictureAnswersAreRefusedOnAYesNoSurvey(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	for _, v := range []string{"a", "b"} {
		refusal(t, w.Answer("Lena", sid, v), 422, "answer_wrong_kind")
	}
	if a := w.View("Lena", sid).JSON()["my_answers"]; a != nil {
		t.Errorf("%v", a)
	}
	mustStatus(t, w.Answer("Lena", sid, "maybe"), 200, nil)
}

func TestSubmitNeedsEveryPair(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(4)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1]}, []string{p[2], p[3]})})
	refusal(t, answerPairs(t, w, "Lena", sid, "a"), 409, "answers_incomplete")
}

// Editing the open round

// labelsBody is every pair's labels, with changes as {position: [label_a, label_b]}.
func labelsBody(items []map[string]any, changes map[int][2]string) []map[string]any {
	out := []map[string]any{}
	for n, i := range items {
		la, lb := i["label_a"], i["label_b"]
		if c, ok := changes[n]; ok {
			la, lb = c[0], c[1]
		}
		out = append(out, map[string]any{"item_id": i["item_id"], "label_a": la, "label_b": lb})
	}
	return out
}

func editRound(w *apitest.World, sid string, body map[string]any) *apitest.Response {
	return w.Call(admin, http.MethodPatch, "/api/surveys/"+sid+"/round", body)
}

func roundItems(r *apitest.Response) []map[string]any {
	return list(r.JSON()["round"].(map[string]any)["items"])
}

func firstParticipant(r *apitest.Response) map[string]any {
	return list(r.JSON()["participants"])[0]
}

func TestALabelChangeWhileOpenAsksAgain(t *testing.T) {
	w := apitest.NewFamily(t)
	w.SetNow(noon)
	p := w.Pictures(4)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1], "Strand", "Berge"}, []string{p[2], p[3], "Pizza", "Pasta"})})
	mustStatus(t, answerPairs(t, w, "Lena", sid, "a", "b"), 200, nil)
	w.SetNow(time.Date(2026, 10, 30, 12, 5, 0, 0, time.UTC))
	r := editRound(w, sid, map[string]any{"labels": labelsBody(w.Items(admin, sid), map[int][2]string{0: {"Meer", "Berge"}})})
	mustStatus(t, r, 200, nil)
	items := roundItems(r)
	if items[0]["label_a"] != "Meer" || items[0]["text"] != "Meer / Berge" || items[0]["previous_text"] != "Strand / Berge" || items[0]["changed_at"] == nil {
		t.Errorf("first %v", items[0])
	}
	if items[1]["changed_at"] != nil || items[1]["previous_text"] != nil {
		t.Errorf("second %v", items[1])
	}
	if firstParticipant(r)["needs_check"] != true {
		t.Error("Lena is not asked to check")
	}
	if w.Items("Lena", sid)[0]["changed_since_my_submit"] != true {
		t.Error("not marked for Lena")
	}
	if s := statusOf(w, "Lena", sid); s != "check" {
		t.Errorf("status %v", s)
	}
}

func TestUnchangedLabelsDoNotAskAgain(t *testing.T) {
	w := apitest.NewFamily(t)
	w.SetNow(noon)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1], "Strand", "Berge"})})
	answerPairs(t, w, "Lena", sid, "a")
	w.SetNow(time.Date(2026, 10, 30, 12, 5, 0, 0, time.UTC))
	r := editRound(w, sid, map[string]any{"labels": labelsBody(w.Items(admin, sid), nil)})
	mustStatus(t, r, 200, nil)
	if roundItems(r)[0]["changed_at"] != nil || firstParticipant(r)["needs_check"] != false {
		t.Errorf("%s", r.Body)
	}
}

func TestAQuestionChangeDoesNotAskAgain(t *testing.T) {
	w := apitest.NewFamily(t)
	w.SetNow(noon)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1], "Strand", "Berge"})})
	answerPairs(t, w, "Lena", sid, "a")
	w.SetNow(time.Date(2026, 10, 30, 12, 5, 0, 0, time.UTC))
	r := editRound(w, sid, map[string]any{"question": " Was lieber? "})
	mustStatus(t, r, 200, nil)
	if r.JSON()["question"] != "Was lieber?" || roundItems(r)[0]["changed_at"] != nil || firstParticipant(r)["needs_check"] != false {
		t.Errorf("%s", r.Body)
	}
	refusal(t, editRound(w, sid, map[string]any{"question": ""}), 400, "question_empty")
}

func TestPicturesCannotChangeWhileOpen(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(4)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1]}, []string{p[2], p[3]})})
	current := labelsBody(w.Items(admin, sid), nil)
	// A pair that isn't the round's (added) or one given twice: the pairs are fixed while the round is open
	extra := append(slices.Clone(current), map[string]any{"item_id": 99999, "label_a": "", "label_b": ""})
	refusal(t, editRound(w, sid, map[string]any{"labels": extra}), 409, "pictures_fixed_while_open")
	refusal(t, editRound(w, sid, map[string]any{"labels": []any{current[0], current[0]}}), 409, "pictures_fixed_while_open")
	// The yes/no way of changing entries doesn't touch pairs either
	first := current[0]["item_id"]
	refusal(t, editRound(w, sid, map[string]any{"items": []any{map[string]any{"item_id": first, "text": "x"}}}), 409, "pictures_fixed_while_open")
	if items := w.Items(admin, sid); items[0]["picture_a"] != p[0] || items[1]["picture_a"] != p[2] {
		t.Errorf("%v", items)
	}
}

func TestOneLabelChangesWhileOpenWithoutTheOtherPairs(t *testing.T) {
	w := apitest.NewFamily(t)
	w.SetNow(noon)
	p := w.Pictures(4)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1], "Strand", "Berge"}, []string{p[2], p[3], "Pizza", "Pasta"})})
	mustStatus(t, answerPairs(t, w, "Lena", sid, "a", "b"), 200, nil)
	w.SetNow(time.Date(2026, 10, 30, 12, 5, 0, 0, time.UTC))
	second := w.Items(admin, sid)[1]["item_id"]
	r := editRound(w, sid, map[string]any{"labels": []any{map[string]any{"item_id": second, "label_a": "Pizza", "label_b": "Risotto"}}})
	mustStatus(t, r, 200, nil)
	items := roundItems(r)
	if items[0]["text"] != "Strand / Berge" || items[0]["changed_at"] != nil || items[0]["previous_text"] != nil {
		t.Errorf("first %v", items[0])
	}
	if items[1]["text"] != "Pizza / Risotto" || items[1]["previous_text"] != "Pizza / Pasta" || items[1]["changed_at"] == nil {
		t.Errorf("second %v", items[1])
	}
	if items[0]["picture_a"] != p[0] || items[1]["picture_a"] != p[2] {
		t.Errorf("%v", items)
	}
}

func TestALabelTooLongWhileOpen(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs(p)})
	body := labelsBody(w.Items(admin, sid), map[int][2]string{0: {strings.Repeat("x", limits.MaxLabel+1), ""}})
	refusal(t, editRound(w, sid, map[string]any{"labels": body}), 400, "label_too_long")
}

// An edit wrong in several ways answers the first that Python checks: title, then question, then labels
// (surveys.edit_open_round).
func TestAnOpenPictureRoundIsCheckedInPythonsOrder(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs(p)})
	longTitle := strings.Repeat("t", limits.MaxTitle+1)
	longQuestion := strings.Repeat("q", limits.MaxQuestion+1)
	longLabels := labelsBody(w.Items(admin, sid), map[int][2]string{0: {strings.Repeat("x", limits.MaxLabel+1), ""}})
	refusal(t, editRound(w, sid, map[string]any{"title": longTitle, "question": longQuestion, "labels": longLabels}),
		400, "title_too_long")
	refusal(t, editRound(w, sid, map[string]any{"title": "", "question": longQuestion}), 400, "title_empty")
	refusal(t, editRound(w, sid, map[string]any{"question": longQuestion, "labels": longLabels}), 400, "question_too_long")
	refusal(t, editRound(w, sid, map[string]any{"question": " ", "labels": longLabels}), 400, "question_empty")
}

// Send again: a pair's identity

func itemIDsOf(items []map[string]any) []any {
	out := []any{}
	for _, i := range items {
		out = append(out, i["item_id"])
	}
	return out
}

func answerValues(round map[string]any) []any {
	out := []any{}
	for _, a := range list(round["answers"]) {
		out = append(out, a["value"])
	}
	return out
}

func TestSendAgainKeepsTheItemWhenThePicturesStayAndTheLabelsChange(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1], "Strand", "Berge"})})
	answerPairs(t, w, "Lena", sid, "a")
	closeRound(t, w, sid)
	item := w.Items(admin, sid)[0]["item_id"]
	r := again(w, sid, "Neu?", []againPair{{item, p[0], p[1], "Meer", "Alpen"}})
	mustStatus(t, r, 200, nil)
	if n := roundItems(r)[0]; n["item_id"] != item || n["text"] != "Meer / Alpen" || n["changed_at"] != nil {
		t.Errorf("%v", n)
	}
	if r.JSON()["question"] != "Neu?" {
		t.Errorf("question %v", r.JSON()["question"])
	}
	rounds := results(t, w, sid)
	one, two := list(rounds[0]["items"]), list(rounds[1]["items"])
	if one[0]["label_a"] != "Strand" || two[0]["label_a"] != "Meer" {
		t.Errorf("%v %v", one, two)
	}
	if !reflect.DeepEqual(itemIDsOf(one), []any{item}) || !reflect.DeepEqual(itemIDsOf(two), []any{item}) {
		t.Errorf("%v %v", one, two)
	}
}

func TestSendAgainMakesANewItemWhenAPictureChanges(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(3)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1], "Strand", "Berge"})})
	answerPairs(t, w, "Lena", sid, "a")
	closeRound(t, w, sid)
	old := w.Items(admin, sid)[0]["item_id"]
	r := again(w, sid, "Welches?", []againPair{{old, p[0], p[2], "Strand", "See"}})
	mustStatus(t, r, 200, nil)
	if roundItems(r)[0]["item_id"] == old {
		t.Error("the same item")
	}
	rounds := results(t, w, sid)
	one, two := list(rounds[0]["items"]), list(rounds[1]["items"])
	if !reflect.DeepEqual(itemIDsOf(one), []any{old}) || two[0]["item_id"] == old {
		t.Errorf("%v %v", one, two)
	}
	if two[0]["picture_a"] != p[0] || two[0]["picture_b"] != p[2] {
		t.Errorf("%v", two[0])
	}
	if !reflect.DeepEqual(answerValues(rounds[0]), []any{"a"}) {
		t.Errorf("%v", rounds[0]["answers"])
	}
}

func TestSendAgainSwappingAAndBMakesANewItem(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1], "Strand", "Berge"})})
	answerPairs(t, w, "Lena", sid, "a")
	closeRound(t, w, sid)
	old := w.Items(admin, sid)[0]["item_id"]
	r := again(w, sid, "Welches?", []againPair{{old, p[1], p[0], "Berge", "Strand"}})
	mustStatus(t, r, 200, nil)
	if roundItems(r)[0]["item_id"] == old {
		t.Error("the same item")
	}
	// Round 1's answer stays as given, not flipped
	if got := answerValues(results(t, w, sid)[0]); !reflect.DeepEqual(got, []any{"a"}) {
		t.Errorf("%v", got)
	}
}

func TestSendAgainIdentityFollowsTheLastRoundWithThePair(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(4)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1]}, []string{p[2], p[3]})})
	closeRound(t, w, sid)
	items := w.Items(admin, sid)
	first, second := items[0]["item_id"], items[1]["item_id"]
	// Round 2 leaves the second pair out; round 3 brings it back unchanged
	mustStatus(t, again(w, sid, "Welches?", []againPair{{first, p[0], p[1], "", ""}}), 200, nil)
	closeRound(t, w, sid)
	r := again(w, sid, "Welches?", []againPair{{first, p[0], p[1], "", ""}, {second, p[2], p[3], "", ""}})
	mustStatus(t, r, 200, nil)
	if got := itemIDsOf(roundItems(r)); !reflect.DeepEqual(got, []any{first, second}) {
		t.Errorf("%v", got)
	}
}

func TestSendAgainChecksPairsLikeCreate(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs(p)})
	closeRound(t, w, sid)
	item := w.Items(admin, sid)[0]["item_id"]
	stranger := w.Picture("Lena", rgb(5, 5, 5))
	refusal(t, again(w, sid, "Welches?", []againPair{{item, p[0], stranger, "", ""}}), 400, "unknown_picture")
	refusal(t, again(w, sid, " ", []againPair{{item, p[0], p[1], "", ""}}), 400, "question_empty")
	refusal(t, again(w, sid, "Welches?", nil), 400, "pairs_missing")
	refusal(t, again(w, sid, "Welches?", []againPair{{12345, p[0], p[1], "", ""}}), 400, "unknown_item")
	refusal(t, again(w, sid, "Welches?", []againPair{{item, p[0], p[1], "", ""}, {item, p[1], p[0], "", ""}}), 400, "pairs_duplicate")
	if n := count(t, w, "rounds"); n != 1 {
		t.Errorf("%d rounds", n)
	}
}

// Deleting

func deleteSurvey(w *apitest.World, sid, query string) *apitest.Response {
	return w.Call(admin, http.MethodDelete, "/api/surveys/"+sid+query, nil)
}

func pictureIDs(t *testing.T, w *apitest.World) []string {
	t.Helper()
	rows, err := w.DB.Query("SELECT id FROM pictures")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

func TestDeleteKeepsThePicturesByDefault(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs(p)})
	mustStatus(t, deleteSurvey(w, sid, ""), 204, nil)
	if n, m := count(t, w, "pictures"), surveyCount(t, w); n != 2 || m != 0 {
		t.Errorf("%d pictures, %d surveys", n, m)
	}
}

func TestDeleteWithPicturesRemovesOnlyTheUnshared(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(3)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1]}, []string{p[0], p[2]})})
	// The other survey uses p[2] in its closed first round only
	other := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[2], p[1]}), Title: "Andere"})
	closeRound(t, w, other)
	otherItem := w.Items(admin, other)[0]["item_id"]
	q := w.Pictures(5)[3:]
	mustStatus(t, again(w, other, "Welches?", []againPair{{nil, q[0], q[1], "", ""}}), 200, nil)
	// The other survey also shares p[1]
	if n := w.View(admin, sid).JSON()["only_here_pictures"]; n != 1.0 {
		t.Errorf("only here %v", n)
	}
	mustStatus(t, deleteSurvey(w, sid, "?pictures=delete"), 204, nil)
	left := pictureIDs(t, w)
	if slices.Contains(left, p[0]) {
		t.Error("p[0] left")
	}
	for _, id := range []string{p[1], p[2], q[0], q[1]} {
		if !slices.Contains(left, id) {
			t.Errorf("%s gone", id)
		}
	}
	first := list(results(t, w, other)[0]["items"])[0]
	if first["item_id"] != otherItem || first["picture_a"] != p[2] || first["picture_b"] != p[1] {
		t.Errorf("%v", first)
	}
	mustStatus(t, w.Call(admin, http.MethodGet, "/api/pictures/"+p[2], nil), 200, nil)
}

func TestDeleteWithAnotherPicturesValueIsRefused(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs(p)})
	mustStatus(t, deleteSurvey(w, sid, "?pictures=keep"), 422, nil)
	if n := surveyCount(t, w); n != 1 {
		t.Errorf("%d surveys", n)
	}
}

func TestDeleteAYesNoSurveyWithThePicturesFlag(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	mustStatus(t, deleteSurvey(w, sid, "?pictures=delete"), 204, nil)
	if n := surveyCount(t, w); n != 0 {
		t.Errorf("%d surveys", n)
	}
}

func TestOnlyHerePicturesCount(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(4)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1]}, []string{p[2], p[3]})})
	onlyHere := func(who string) any { return w.View(who, sid).JSON()["only_here_pictures"] }
	if n := onlyHere(admin); n != 4.0 {
		t.Errorf("%v", n)
	}
	w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[3], p[0]}), Title: "Andere"})
	if n := onlyHere(admin); n != 2.0 {
		t.Errorf("%v", n)
	}
	if n := onlyHere("Lena"); n != nil {
		t.Errorf("Lena: %v", n)
	}
	// Pictures of earlier rounds count too
	closeRound(t, w, sid)
	item := w.Items(admin, sid)[0]["item_id"]
	mustStatus(t, again(w, sid, "Welches?", []againPair{{item, p[0], p[1], "", ""}}), 200, nil)
	if n := onlyHere(admin); n != 2.0 {
		t.Errorf("%v", n)
	}
}

// Fields of the other kind

func TestCreateRefusesTheOtherKindsFields(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	withItems := pictureBody(w, pairs(p), "Welches?")
	withItems["items"] = []string{"Strand"}
	refusal(t, createPictureSurvey(w, withItems), 400, "fields_wrong_kind")
	yesNo := func(extra string, v any) map[string]any {
		return map[string]any{"title": "Ausflug", "items": []string{"Zoo"}, "participants": []int64{w.ID["Lena"]}, extra: v}
	}
	refusal(t, createPictureSurvey(w, yesNo("question", "?")), 400, "fields_wrong_kind")
	refusal(t, createPictureSurvey(w, yesNo("pairs", pairs(p))), 400, "fields_wrong_kind")
	if n := surveyCount(t, w); n != 0 {
		t.Errorf("%d surveys", n)
	}
}

func TestSendAgainRefusesTheOtherKindsFields(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs(p)})
	closeRound(t, w, sid)
	item := w.Items(admin, sid)[0]["item_id"]
	r := w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/rounds", map[string]any{
		"title": "Ferien", "question": "?", "items": []any{map[string]any{"item_id": nil, "text": "Zoo"}},
		"pairs":        []any{map[string]any{"item_id": item, "picture_a": p[0], "picture_b": p[1], "label_a": "", "label_b": ""}},
		"participants": []int64{w.ID["Lena"]},
	})
	refusal(t, r, 400, "fields_wrong_kind")
	yes := w.Create(apitest.Survey{})
	closeRound(t, w, yes)
	entries := []any{}
	for _, i := range w.Items(admin, yes) {
		entries = append(entries, map[string]any{"item_id": i["item_id"], "text": i["text"]})
	}
	r = w.Call(admin, http.MethodPost, "/api/surveys/"+yes+"/rounds", map[string]any{
		"title": "Ausflug", "items": entries, "question": "?", "participants": []int64{w.ID["Lena"]},
	})
	refusal(t, r, 400, "fields_wrong_kind")
}

func TestEditingAYesNoRoundRefusesPictureFields(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := w.Create(apitest.Survey{})
	first := w.Items(admin, sid)[0]["item_id"]
	refusal(t, editRound(w, sid, map[string]any{"question": "?"}), 400, "fields_wrong_kind")
	refusal(t, editRound(w, sid, map[string]any{"labels": []any{map[string]any{"item_id": first, "label_a": "a", "label_b": "b"}}}), 400, "fields_wrong_kind")
}

func TestALabelChangeWithTheSameSummaryStillAsksAgain(t *testing.T) {
	// ("a / b", "c") and ("a", "b / c") read the same as one line: the labels changed all the same
	w := apitest.NewFamily(t)
	w.SetNow(noon)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1], "a / b", "c"})})
	mustStatus(t, answerPairs(t, w, "Lena", sid, "a"), 200, nil)
	w.SetNow(time.Date(2026, 10, 30, 12, 5, 0, 0, time.UTC))
	r := editRound(w, sid, map[string]any{"labels": labelsBody(w.Items(admin, sid), map[int][2]string{0: {"a", "b / c"}})})
	mustStatus(t, r, 200, nil)
	first := roundItems(r)[0]
	if first["label_a"] != "a" || first["label_b"] != "b / c" || first["changed_at"] == nil || firstParticipant(r)["needs_check"] != true {
		t.Errorf("%s", r.Body)
	}
}

// Deleting and seeing, more cases

func TestDeleteWithPicturesKeepsOneAnotherOpenRoundShows(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(3)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1]})})
	other := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[1], p[2]}), Title: "Andere", Participants: []string{"Tim"}})
	mustStatus(t, deleteSurvey(w, sid, "?pictures=delete"), 204, nil)
	left := pictureIDs(t, w)
	if slices.Contains(left, p[0]) || !slices.Contains(left, p[1]) || !slices.Contains(left, p[2]) {
		t.Errorf("left %v", left)
	}
	mustStatus(t, w.Call("Tim", http.MethodGet, "/api/pictures/"+p[1], nil), 200, nil)
	if items := w.Items("Tim", other); items[0]["picture_a"] != p[1] {
		t.Errorf("%v", items)
	}
}

func TestAPictureOnlyInAnEarlierRoundIsGoneForAParticipantOfBoth(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(4)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1]})})
	mustStatus(t, w.Call("Lena", http.MethodGet, "/api/pictures/"+p[0], nil), 200, nil)
	closeRound(t, w, sid)
	mustStatus(t, again(w, sid, "Welches?", []againPair{{nil, p[2], p[3], "", ""}}), 200, nil)
	mustStatus(t, w.Call("Lena", http.MethodGet, "/api/pictures/"+p[0], nil), 404, "not_found")
	mustStatus(t, w.Call("Lena", http.MethodGet, "/api/pictures/"+p[2], nil), 200, nil)
	mustStatus(t, w.Call(admin, http.MethodGet, "/api/pictures/"+p[0], nil), 200, nil)
}
