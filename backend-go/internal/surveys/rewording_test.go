package surveys_test

// Rewording an open round's entries: who answered is asked to check (port of tests/test_rewording.py). Invented
// people.

import (
	"testing"
	"time"

	"github.com/frankandreas/family-survey/backend-go/internal/surveys"
)

// rewordSetup is test_rewording's setup: at noon Admin asks Lena and Tim about Strand and Zoo. ids: text → item id.
func rewordSetup(t *testing.T) (*family, *surveys.Survey, map[string]int64) {
	f := newFamily(t)
	f.w.SetNow(noon)
	d := f.begin()
	s, err := surveys.Create(ctx, d, f.p["Admin"], "Ausflug", []string{"Strand", "Zoo"}, f.ids("Lena", "Tim"), surveys.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Commit(); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, ri := range s.CurrentRound().Items {
		ids[ri.Text] = ri.ItemID
	}
	return f, s, ids
}

// reword sends every entry of ids (text → item id, in the round's order), with the texts given in renames changed.
func reword(t *testing.T, f *family, s *surveys.Survey, ids map[string]int64, order []string, renames map[string]string) {
	t.Helper()
	items := []surveys.ItemText{}
	for _, text := range order {
		if to, ok := renames[text]; ok {
			items = append(items, entry(ids[text], to))
		} else {
			items = append(items, entry(ids[text], text))
		}
	}
	s = f.load(s.ID)
	if err := f.do(func(d *surveys.DB) error {
		_, err := surveys.EditOpenRound(ctx, d, s, surveys.Edit{Items: items})
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func submitAll(t *testing.T, f *family, s *surveys.Survey, who string) {
	t.Helper()
	s = f.load(s.ID)
	if err := f.do(func(d *surveys.DB) error {
		_, err := surveys.Submit(ctx, d, s, f.p[who], answersFor(s, yes), surveys.Seen{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

var at1205 = time.Date(2026, 10, 30, 12, 5, 0, 0, time.UTC)

func TestRewordingAfterSubmitAsksAgain(t *testing.T) {
	f, s, ids := rewordSetup(t)
	submitAll(t, f, s, "Lena")
	f.w.SetNow(at1205)
	reword(t, f, s, ids, []string{"Strand", "Zoo"}, map[string]string{"Strand": "Berge"})
	r := f.load(s.ID).CurrentRound()
	ri := r.Items[0]
	if ri.Text != "Berge" || ri.PreviousText.String != "Strand" || !ri.ChangedAt.V.Equal(at1205) {
		t.Errorf("entry %+v", ri)
	}
	lena := f.p["Lena"].ID
	if !surveys.NeedsCheck(r, lena) {
		t.Error("Lena is not asked to check")
	}
	if !surveys.OldWording(r, lena, ids["Strand"]) || surveys.OldWording(r, lena, ids["Zoo"]) {
		t.Error("old wording marks the wrong entries")
	}
	if len(r.Answers) != 2 {
		t.Errorf("%d answers", len(r.Answers))
	}
}

func TestResubmitClearsTheMark(t *testing.T) {
	f, s, ids := rewordSetup(t)
	submitAll(t, f, s, "Lena")
	f.w.SetNow(at1205)
	reword(t, f, s, ids, []string{"Strand", "Zoo"}, map[string]string{"Strand": "Berge"})
	f.w.SetNow(time.Date(2026, 10, 30, 12, 10, 0, 0, time.UTC))
	submitAll(t, f, s, "Lena")
	if surveys.NeedsCheck(f.load(s.ID).CurrentRound(), f.p["Lena"].ID) {
		t.Error("still asked to check")
	}
}

func TestRewordingBeforeAnySubmitMarksNobody(t *testing.T) {
	f, s, ids := rewordSetup(t)
	f.w.SetNow(at1205)
	reword(t, f, s, ids, []string{"Strand", "Zoo"}, map[string]string{"Strand": "Berge"})
	if surveys.NeedsCheck(f.load(s.ID).CurrentRound(), f.p["Tim"].ID) {
		t.Error("Tim is asked to check")
	}
}

func TestSameTextIsNoRewording(t *testing.T) {
	f, s, ids := rewordSetup(t)
	submitAll(t, f, s, "Lena")
	f.w.SetNow(at1205)
	reword(t, f, s, ids, []string{"Strand", "Zoo"}, map[string]string{"Strand": "Strand "})
	r := f.load(s.ID).CurrentRound()
	if r.Items[0].ChangedAt.Valid || surveys.NeedsCheck(r, f.p["Lena"].ID) {
		t.Errorf("entry %+v counts as reworded", r.Items[0])
	}
}

func TestTitleChangeAsksNobody(t *testing.T) {
	f, s, _ := rewordSetup(t)
	submitAll(t, f, s, "Lena")
	f.w.SetNow(at1205)
	title := "Neuer Titel"
	s = f.load(s.ID)
	if err := f.do(func(d *surveys.DB) error {
		_, err := surveys.EditOpenRound(ctx, d, s, surveys.Edit{Title: &title})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s = f.load(s.ID)
	if s.Title != "Neuer Titel" {
		t.Errorf("title %q", s.Title)
	}
	for _, ri := range s.CurrentRound().Items {
		if ri.ChangedAt.Valid {
			t.Errorf("entry %q counts as reworded", ri.Text)
		}
	}
	if surveys.NeedsCheck(s.CurrentRound(), f.p["Lena"].ID) {
		t.Error("Lena is asked to check")
	}
}

func TestTwoRewordingsKeepTheLatestPreviousText(t *testing.T) {
	f, s, ids := rewordSetup(t)
	reword(t, f, s, ids, []string{"Strand", "Zoo"}, map[string]string{"Strand": "Meer"})
	reword(t, f, s, map[string]int64{"Meer": ids["Strand"], "Zoo": ids["Zoo"]}, []string{"Meer", "Zoo"}, map[string]string{"Meer": "Berge"})
	ri := f.load(s.ID).CurrentRound().Items[0]
	if ri.Text != "Berge" || ri.PreviousText.String != "Meer" {
		t.Errorf("entry %+v", ri)
	}
}
