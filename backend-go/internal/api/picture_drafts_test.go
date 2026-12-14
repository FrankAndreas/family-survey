package api_test

// The picture cases of tests/test_drafts.py, tests/test_sections.py and tests/test_visibility.py, which needed the
// picture routes, and the DELETE ?pictures= query read as FastAPI reads it. Invented people, generated pictures.

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
)

// draftPair is test_drafts.pair: b and the labels may be missing (nil picture).
func draftPair(a, b any, labels ...string) map[string]any {
	labels = append(labels, "", "")
	return map[string]any{"picture_a": a, "picture_b": b, "label_a": labels[0], "label_b": labels[1]}
}

// Drafts

func TestDraftLimitsStillApplyToPictures(t *testing.T) {
	w := apitest.NewFamily(t)
	others := w.Picture("Lena", apitest.Red)
	post := func(body map[string]any) *apitest.Response {
		return w.Call(admin, http.MethodPost, "/api/drafts", body)
	}
	refusal(t, post(map[string]any{"kind": "pictures", "pairs": []any{draftPair(others, nil)}}), 400, "unknown_picture")
	mine := w.Picture(admin, apitest.Red)
	refusal(t, post(map[string]any{"kind": "pictures", "question": strings.Repeat("x", limits.MaxQuestion+1)}), 400, "question_too_long")
	refusal(t, post(map[string]any{"kind": "pictures", "pairs": []any{draftPair(mine, nil, strings.Repeat("x", limits.MaxLabel+1))}}), 400, "label_too_long")
	many := []any{}
	for range limits.MaxPairs + 1 {
		many = append(many, draftPair(mine, nil))
	}
	refusal(t, post(map[string]any{"kind": "pictures", "pairs": many}), 400, "too_many_pairs")
	if n := count(t, w, "surveys"); n != 0 {
		t.Errorf("%d surveys", n)
	}
}

func TestDraftPairWithOnePicture(t *testing.T) {
	w := apitest.NewFamily(t)
	a := w.Picture(admin, apitest.Red)
	sid := newDraft(t, w, map[string]any{"kind": "pictures", "question": "", "pairs": []any{draftPair(a, nil, "Strand")}})
	item := w.Items(admin, sid)[0]
	if item["picture_a"] != a || item["picture_b"] != nil || item["label_a"] != "Strand" {
		t.Errorf("%v", item)
	}
	if q := viewOf(t, w, admin, sid)["question"]; q != "" {
		t.Errorf("question %v, want \"\" as Python stores it", q)
	}
}

func TestPictureDraftInvisibleToOthers(t *testing.T) {
	w := apitest.NewFamily(t)
	a := w.Picture(admin, apitest.Red)
	sid := newDraft(t, w, map[string]any{"title": "Geheim", "kind": "pictures", "question": "Welches?", "pairs": []any{draftPair(a, nil)}})
	for _, who := range []string{"Lena", "Tim"} {
		mustStatus(t, w.View(who, sid), 404, nil)
		mustStatus(t, saveDraft(w, sid, who, map[string]any{"title": "x"}), 404, nil)
		mustStatus(t, sendDraft(w, sid, who, "Lena"), 404, nil)
		mustStatus(t, w.Call(who, http.MethodGet, "/api/surveys/"+sid+"/results", nil), 404, nil)
		mustStatus(t, w.Call(who, http.MethodDelete, "/api/surveys/"+sid, nil), 404, nil)
		mustStatus(t, w.Call(who, http.MethodGet, "/api/pictures/"+a, nil), 404, "not_found")
	}
}

func TestSendChecksAPictureDraftAndKeepsIt(t *testing.T) {
	w := apitest.NewFamily(t)
	a := w.Picture(admin, apitest.Red)
	sid := newDraft(t, w, map[string]any{"title": "Ferien", "kind": "pictures", "question": "Welches?", "pairs": []any{draftPair(a, nil)}})
	refusal(t, sendDraft(w, sid, admin, "Lena"), 400, "pair_incomplete")
	if v := viewOf(t, w, admin, sid); v["draft"] != true {
		t.Errorf("%v", v)
	}
	// And the other checks of create, in create's order
	b := w.Picture(admin, rgb(1, 99, 7))
	empty := newDraft(t, w, map[string]any{"title": "Ferien", "kind": "pictures", "pairs": []any{draftPair(a, b)}})
	refusal(t, sendDraft(w, empty, admin, "Lena"), 400, "question_empty")
	none := newDraft(t, w, map[string]any{"title": "Ferien", "kind": "pictures", "question": "Welches?"})
	refusal(t, sendDraft(w, none, admin, "Lena"), 400, "pairs_missing")
	untitled := newDraft(t, w, map[string]any{"kind": "pictures", "question": "Welches?", "pairs": []any{draftPair(a, b)}})
	refusal(t, sendDraft(w, untitled, admin, "Lena"), 400, "title_empty")
	same := newDraft(t, w, map[string]any{"title": "Ferien", "kind": "pictures", "question": "Welches?", "pairs": []any{draftPair(a, a)}})
	refusal(t, sendDraft(w, same, admin, "Lena"), 400, "pair_same_picture")
}

func TestSendAPictureDraft(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	sid := newDraft(t, w, map[string]any{
		"title": "Ferien", "kind": "pictures", "question": " Welches? ", "pairs": []any{draftPair(p[0], p[1], "Strand", "Berge")},
	})
	r := sendDraft(w, sid, admin, "Lena")
	mustStatus(t, r, 200, nil)
	if r.JSON()["question"] != "Welches?" || !slices.Equal(textsOf(r.JSON()), []string{"Strand / Berge"}) {
		t.Errorf("%s", r.Body)
	}
	mustStatus(t, w.Call("Lena", http.MethodGet, "/api/pictures/"+p[1], nil), 200, nil)
}

func TestSwitchKindInADraft(t *testing.T) {
	w := apitest.NewFamily(t)
	a := w.Picture(admin, apitest.Red)
	sid := newDraft(t, w, map[string]any{"title": "Ferien", "items": []string{"Zoo", "Kino"}})
	r := saveDraft(w, sid, admin, map[string]any{"title": "Ferien", "kind": "pictures", "question": "Welches?", "pairs": []any{draftPair(a, nil)}})
	mustStatus(t, r, 200, nil)
	if r.JSON()["kind"] != "pictures" || r.JSON()["question"] != "Welches?" {
		t.Errorf("%s", r.Body)
	}
	if n := count(t, w, "items"); n != 1 {
		t.Errorf("%d items", n)
	}
	// And back: a yes/no draft has no question
	r = saveDraft(w, sid, admin, map[string]any{"title": "Ferien", "items": []string{"Zoo"}})
	mustStatus(t, r, 200, nil)
	if r.JSON()["kind"] != "yes_no" || r.JSON()["question"] != nil || roundItems(r)[0]["picture_a"] != nil {
		t.Errorf("%s", r.Body)
	}
}

func TestAPictureInADraftCountsAsUsed(t *testing.T) {
	w := apitest.NewFamily(t)
	a := w.Picture(admin, apitest.Red)
	sid := newDraft(t, w, map[string]any{"kind": "pictures", "pairs": []any{draftPair(a, nil)}})
	for _, p := range listed(t, w, admin, nil) {
		if p["id"] == a && p["uses"] != 1.0 {
			t.Errorf("uses %v", p["uses"])
		}
	}
	mustStatus(t, w.Call(admin, http.MethodDelete, "/api/pictures/"+a, nil), 409, "picture_in_use")
	mustStatus(t, w.Call(admin, http.MethodDelete, "/api/surveys/"+sid+"?pictures=delete", nil), 204, nil)
	mustStatus(t, w.Call(admin, http.MethodGet, "/api/pictures/"+a, nil), 404, "not_found")
}

// SendDraft reads a yes/no draft's question as none, as send_draft does: a question left in its row is no picture
// field sent along.
func TestAYesNoDraftWithAQuestionInItsRowIsSent(t *testing.T) {
	w := apitest.NewFamily(t)
	sid := newDraft(t, w, map[string]any{"title": "Ausflug", "items": []string{"Zoo"}})
	if _, err := w.DB.Exec("UPDATE surveys SET question = 'Welches?' WHERE id = ?", sid); err != nil {
		t.Fatal(err)
	}
	r := sendDraft(w, sid, admin, "Lena")
	mustStatus(t, r, 200, nil)
	if r.JSON()["question"] != nil {
		t.Errorf("question %v", r.JSON()["question"])
	}
}

// Sections

func TestSectionsForPictures(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(4)
	r := w.Call(admin, http.MethodPost, "/api/surveys", map[string]any{
		"title": "Ferien", "kind": "pictures", "question": "Was lieber?",
		"pairs":    []any{apitest.Pair(p[0], p[1]), apitest.Pair(p[2], p[3])},
		"sections": sec(sect{"Ort", 0}, sect{"Essen", 1}), "participants": []int64{w.ID["Lena"]},
	})
	mustStatus(t, r, 201, nil)
	if got := sectionsOf(viewOf(t, w, admin, r.JSON()["id"].(string))); !reflect.DeepEqual(got, []sect{{"Ort", 0}, {"Essen", 1}}) {
		t.Errorf("%v", got)
	}
	// Over the pairs, not over items a picture survey doesn't have
	r = w.Call(admin, http.MethodPost, "/api/surveys", map[string]any{
		"title": "Ferien", "kind": "pictures", "question": "Was lieber?", "pairs": []any{apitest.Pair(p[0], p[1])},
		"sections": sec(sect{"Ort", 0}, sect{"Essen", 1}), "participants": []int64{w.ID["Lena"]},
	})
	refusal(t, r, 400, "section_empty")
}

func TestDraftPairsWithoutPicturesKeepTheirSections(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	empty := draftPair(nil, nil)
	sid := newDraft(t, w, map[string]any{
		"title": "Ferien", "kind": "pictures", "pairs": []any{empty, apitest.Pair(p[0], p[1]), empty},
		"sections": sec(sect{"X", 0}, sect{"Y", 2}),
	})
	if got := sectionsOf(viewOf(t, w, admin, sid)); !reflect.DeepEqual(got, []sect{{"X", 0}, {"Y", 1}}) {
		t.Errorf("%v", got)
	}
}

func TestSendAgainWithSectionsOverPairs(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(4)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1]})})
	closeRound(t, w, sid)
	r := w.Call(admin, http.MethodPost, "/api/surveys/"+sid+"/rounds", map[string]any{
		"title": "Ferien", "question": "Welches?",
		"pairs": []any{
			map[string]any{"item_id": nil, "picture_a": p[0], "picture_b": p[1]},
			map[string]any{"item_id": nil, "picture_a": p[2], "picture_b": p[3]},
		},
		"sections": sec(sect{"Ort", 0}, sect{"Essen", 1}), "participants": []int64{w.ID["Lena"]},
	})
	mustStatus(t, r, 200, nil)
	if got := sectionsOf(r.JSON()); !reflect.DeepEqual(got, []sect{{"Ort", 0}, {"Essen", 1}}) {
		t.Errorf("%v", got)
	}
}

// Visibility: picture bytes for the owner always, for a participant only while the round that uses the picture is
// open, for anyone else 404

func bothStatus(w *apitest.World, who, pid string) [2]int {
	return [2]int{pictureStatus(w, who, pid, false), pictureStatus(w, who, pid, true)}
}

func TestPictureOwnerAlwaysSeesIt(t *testing.T) {
	w := apitest.NewFamily(t)
	pid := w.Picture(admin, apitest.Red)
	if s := pictureStatus(w, admin, pid, false); s != 200 {
		t.Errorf("%d", s)
	}
	other := w.Picture(admin, rgb(1, 99, 7))
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{pid, other})})
	closeRound(t, w, sid)
	if s := bothStatus(w, admin, pid); s != [2]int{200, 200} {
		t.Errorf("%v", s)
	}
}

func TestPictureParticipantSeesItOnlyWhileOpen(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs(p)})
	if a, b := pictureStatus(w, "Lena", p[0], false), pictureStatus(w, "Lena", p[1], true); a != 200 || b != 200 {
		t.Errorf("%d %d", a, b)
	}
	closeRound(t, w, sid)
	if a, b := pictureStatus(w, "Lena", p[0], false), pictureStatus(w, "Lena", p[1], true); a != 404 || b != 404 {
		t.Errorf("%d %d", a, b)
	}
}

func TestPictureNeverAskedGets404(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(2)
	w.CreatePictures(apitest.PictureSurvey{Pairs: pairs(p)})
	if s := bothStatus(w, "Tim", p[0]); s != [2]int{404, 404} {
		t.Errorf("%v", s)
	}
}

func TestPictureOnlyInTheAuthorsCollectionIs404ForAParticipant(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(3)
	w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{p[0], p[1]})})
	if s := bothStatus(w, "Lena", p[2]); s != [2]int{404, 404} {
		t.Errorf("%v", s)
	}
}

func TestPictureOfAnEarlierRoundIs404InTheNext(t *testing.T) {
	w := apitest.NewFamily(t)
	p := w.Pictures(3)
	a, b, c := p[0], p[1], p[2]
	sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs([]string{a, b}), Participants: []string{"Lena", "Tim"}})
	closeRound(t, w, sid)
	item := w.Items(admin, sid)[0]["item_id"]
	mustStatus(t, again(w, sid, "Welches?", []againPair{{item, a, c, "", ""}}, "Tim"), 200, nil)
	if x, y := pictureStatus(w, "Tim", a, false), pictureStatus(w, "Tim", c, false); x != 200 || y != 200 {
		t.Errorf("%d %d", x, y)
	}
	if s := pictureStatus(w, "Tim", b, false); s != 404 {
		t.Errorf("%d", s)
	}
	// Lena is not in round 2: nothing at all
	if x, y := pictureStatus(w, "Lena", a, false), pictureStatus(w, "Lena", c, false); x != 404 || y != 404 {
		t.Errorf("%d %d", x, y)
	}
}

// DELETE /api/surveys/{id}?pictures= as FastAPI reads it: the last of repeated values, and an empty one is a value
// (that isn't "delete")

func TestDeleteReadsThePicturesQueryAsFastAPIDoes(t *testing.T) {
	for _, c := range []struct {
		query  string
		status int
		gone   bool
	}{
		{"?pictures=", 422, false},
		{"?pictures", 422, false},
		{"?pictures=delete&pictures=keep", 422, false},
		{"?pictures=delete&pictures=", 422, false},
		{"?pictures=keep&pictures=delete", 204, true},
		{"?pictures=&pictures=delete", 204, true},
		{"?other=1", 204, false},
	} {
		t.Run(c.query, func(t *testing.T) {
			w := apitest.NewFamily(t)
			p := w.Pictures(2)
			sid := w.CreatePictures(apitest.PictureSurvey{Pairs: pairs(p)})
			r := deleteSurvey(w, sid, c.query)
			if r.Status != c.status {
				t.Fatalf("%d %s", r.Status, r.Body)
			}
			if r.Status == 422 {
				detail := list(r.Detail())
				if len(detail) != 1 || !reflect.DeepEqual(detail[0]["loc"], []any{"query", "pictures"}) || strings.Contains(string(r.Body), "keep") {
					t.Errorf("%s", r.Body)
				}
				if n := count(t, w, "surveys"); n != 1 {
					t.Errorf("%d surveys", n)
				}
			}
			if left := count(t, w, "pictures"); (left == 0) != c.gone {
				t.Errorf("%d pictures left", left)
			}
		})
	}
}
