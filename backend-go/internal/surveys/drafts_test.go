package surveys_test

// The rules of drafts and sections that the HTTP tests cannot reach: a request that read the draft before another
// tab sent it (the send/save race of tests/test_drafts.py), and the order the checks run in.

import (
	"slices"
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/surveys"
)

// draftOf saves a yes/no draft as Admin, committed, and returns it as a request would read it.
func (f *family) draftOf(title string, items ...string) *surveys.Survey {
	f.t.Helper()
	d := f.begin()
	s, err := surveys.SaveDraft(ctx, d, f.p["Admin"], nil, surveys.DraftContent{Title: title, Items: items})
	if err != nil {
		f.t.Fatal(err)
	}
	if err := d.Commit(); err != nil {
		f.t.Fatal(err)
	}
	return f.load(s.ID)
}

// sentFromAnotherTab sends the draft with Lena as a request of its own, which commits.
func (f *family) sentFromAnotherTab(s *surveys.Survey) {
	f.t.Helper()
	err := f.do(func(d *surveys.DB) error {
		fresh, err := surveys.Load(ctx, d, s.ID)
		if err != nil {
			return err
		}
		_, err = surveys.SendDraft(ctx, d, fresh, f.ids("Lena"))
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

func TestSaveRacingASendIsRefused(t *testing.T) {
	f := newFamily(t)
	stale := f.draftOf("Ausflug", "Zoo")
	if !stale.IsDraft() {
		t.Fatal("the draft reads as sent")
	}
	f.sentFromAnotherTab(stale)
	err := f.do(func(d *surveys.DB) error {
		_, err := surveys.SaveDraft(ctx, d, f.p["Admin"], stale, surveys.DraftContent{Title: "Anders", Items: []string{"Kino"}})
		return err
	})
	refused(t, err, 409, "already_sent")
	got := f.load(stale.ID)
	if got.Title != "Ausflug" || !slices.Equal(texts(got.CurrentRound()), []string{"Zoo"}) {
		t.Errorf("the refused save changed the survey: %q %v", got.Title, texts(got.CurrentRound()))
	}
}

func TestTwoSendsRacingRefuseTheSecond(t *testing.T) {
	f := newFamily(t)
	stale := f.draftOf("Ausflug", "Zoo")
	f.sentFromAnotherTab(stale)
	err := f.do(func(d *surveys.DB) error {
		_, err := surveys.SendDraft(ctx, d, stale, f.ids("Tim"))
		return err
	})
	refused(t, err, 409, "already_sent")
	got := f.load(stale.ID)
	if n := len(got.CurrentRound().Participants); n != 1 || got.CurrentRound().Participants[0].UserID != f.p["Lena"].ID {
		t.Errorf("participants after the refused send: %v", got.CurrentRound().Participants)
	}
}

func TestARefusedSaveLeavesTheDraftAsItWas(t *testing.T) {
	f := newFamily(t)
	draft := f.draftOf("Ausflug", "Zoo")
	// A late refusal (the sections, checked after the entries are cut down to the kept ones) rolls everything back
	err := f.do(func(d *surveys.DB) error {
		_, err := surveys.SaveDraft(ctx, d, f.p["Admin"], draft, surveys.DraftContent{
			Title: "Anders", Items: []string{"Kino", ""}, Sections: []surveys.Section{{Title: " ", Start: 0}},
		})
		return err
	})
	refused(t, err, 400, "section_title_missing")
	got := f.load(draft.ID)
	if got.Title != "Ausflug" || !slices.Equal(texts(got.CurrentRound()), []string{"Zoo"}) {
		t.Errorf("the draft changed: %q %v", got.Title, texts(got.CurrentRound()))
	}
}

func TestSendAgainChecksSectionsAfterTheOpenCheck(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	err := f.do(func(d *surveys.DB) error {
		_, err := surveys.SendAgain(ctx, d, s, "Ausflug", []surveys.ItemText{newEntry("Zoo")}, f.ids("Lena"),
			surveys.Options{Sections: []surveys.Section{{Title: "A", Start: 5}}})
		return err
	})
	refused(t, err, 409, "round_open")
}

func TestEditRenamesAreCheckedAfterTheOpenCheck(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	if err := f.do(func(d *surveys.DB) error { _, err := surveys.Close(ctx, d, s); return err }); err != nil {
		t.Fatal(err)
	}
	closed := f.load(s.ID)
	err := f.do(func(d *surveys.DB) error {
		_, err := surveys.EditOpenRound(ctx, d, closed, surveys.Edit{Sections: []surveys.SectionTitle{{Position: 0, Title: "Neu"}}})
		return err
	})
	refused(t, err, 409, "round_closed")
}
