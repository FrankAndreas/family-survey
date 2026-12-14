package surveys_test

// The survey rules (port of tests/test_surveys.py). Invented people.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/surveys"
)

var ctx = context.Background()

// noon is the now fixture's default moment.
var noon = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

const yes, no = surveys.Yes, surveys.No

// family is the people fixture: Admin, Lena, Tim and Mia, logged in once, with their rows.
type family struct {
	t *testing.T
	w *apitest.World
	p map[string]q.User
}

func newFamily(t *testing.T) *family {
	t.Helper()
	w := apitest.NewFamily(t)
	f := &family{t: t, w: w, p: map[string]q.User{}}
	for name, id := range w.ID {
		u, err := q.New(w.DB).UserByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		f.p[name] = u
	}
	return f
}

// begin is a transaction on the app's clock. Only one is open at a time (one connection): commit or roll back
// before the next, and before any request.
func (f *family) begin() *surveys.DB {
	f.t.Helper()
	d, err := surveys.Begin(ctx, f.w.DB, f.w.Now)
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = d.Rollback() })
	return d
}

func (f *family) ids(names ...string) []int64 {
	out := []int64{}
	for _, n := range names {
		out = append(out, f.p[n].ID)
	}
	return out
}

// make is test_surveys.make: Admin asks Lena and Tim about Zoo and Kino in "Ausflug", committed.
func (f *family) make(items []string, who ...string) *surveys.Survey {
	f.t.Helper()
	if items == nil {
		items = []string{"Zoo", "Kino"}
	}
	if who == nil {
		who = []string{"Lena", "Tim"}
	}
	d := f.begin()
	s, err := surveys.Create(ctx, d, f.p["Admin"], "Ausflug", items, f.ids(who...), surveys.Options{})
	if err != nil {
		f.t.Fatal(err)
	}
	if err := d.Commit(); err != nil {
		f.t.Fatal(err)
	}
	return f.load(s.ID)
}

// load reads the survey as it is now, in a transaction of its own.
func (f *family) load(id string) *surveys.Survey {
	f.t.Helper()
	d := f.begin()
	defer d.Rollback()
	s, err := surveys.Load(ctx, d, id)
	if err != nil || s == nil {
		f.t.Fatalf("load %s: %v %v", id, s, err)
	}
	return s
}

// do runs change in a transaction and commits it unless it fails.
func (f *family) do(change func(d *surveys.DB) error) error {
	f.t.Helper()
	d := f.begin()
	if err := change(d); err != nil {
		_ = d.Rollback()
		return err
	}
	if err := d.Commit(); err != nil {
		f.t.Fatal(err)
	}
	return nil
}

func itemID(s *surveys.Survey, text string) int64 {
	for _, ri := range s.CurrentRound().Items {
		if ri.Text == text {
			return ri.ItemID
		}
	}
	panic("no entry " + text)
}

func answersFor(s *surveys.Survey, value surveys.AnswerValue) map[int64]surveys.AnswerValue {
	out := map[int64]surveys.AnswerValue{}
	for _, ri := range s.CurrentRound().Items {
		out[ri.ItemID] = value
	}
	return out
}

func texts(r *surveys.Round) []string {
	out := []string{}
	for _, ri := range r.Items {
		out = append(out, ri.Text)
	}
	return out
}

func entry(id int64, text string) surveys.ItemText { return surveys.ItemText{ItemID: &id, Text: text} }

func newEntry(text string) surveys.ItemText { return surveys.ItemText{Text: text} }

// refused checks that err is the refusal `code` with status `status`.
func refused(t *testing.T, err error, status int, code string) {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want the refusal %d %s", err, status, code)
	}
	if e.Status != status || e.Error() != code {
		t.Fatalf("refusal = %d %s, want %d %s", e.Status, e.Error(), status, code)
	}
}

func count(t *testing.T, w *apitest.World, table string) int {
	t.Helper()
	var n int
	if err := w.DB.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateOpensRoundOne(t *testing.T) {
	f := newFamily(t)
	d := f.begin()
	s, err := surveys.Create(ctx, d, f.p["Admin"], "Ausflug", []string{"Zoo", "Kino"}, f.ids("Admin", "Lena"), surveys.Options{})
	if err != nil {
		t.Fatal(err)
	}
	r := s.CurrentRound()
	if r.Number != 1 || r.ClosedAt.Valid {
		t.Errorf("round %d closed %v", r.Number, r.ClosedAt)
	}
	if got := texts(r); !slices.Equal(got, []string{"Zoo", "Kino"}) {
		t.Errorf("items %v", got)
	}
	var who []int64
	for _, p := range r.Participants {
		who = append(who, p.UserID)
	}
	slices.Sort(who)
	if want := f.ids("Admin", "Lena"); !slices.Equal(who, want) {
		t.Errorf("participants %v, want %v", who, want)
	}
}

func TestTextsAreTrimmedAndChecked(t *testing.T) {
	many := []string{}
	for n := range 31 {
		many = append(many, fmt.Sprintf("i%d", n))
	}
	cases := []struct {
		title string
		items []string
		who   []string
		code  string
	}{
		{"  ", []string{"Zoo"}, []string{"Lena"}, "title_empty"},
		{strings.Repeat("x", 121), []string{"Zoo"}, []string{"Lena"}, "title_too_long"},
		{"T", []string{}, []string{"Lena"}, "items_missing"},
		{"T", []string{"Zoo", " "}, []string{"Lena"}, "item_empty"},
		{"T", []string{strings.Repeat("x", 201)}, []string{"Lena"}, "item_too_long"},
		{"T", many, []string{"Lena"}, "too_many_items"},
		{"T", []string{"Zoo", " zoo "}, []string{"Lena"}, "items_duplicate"},
		{"T", []string{"Zoo"}, []string{}, "participants_missing"},
		{"T", []string{"Zoo"}, []string{"9999"}, "unknown_person"},
		{"T", []string{"Zoo"}, []string{"Mia-gone"}, "unknown_person"},
	}
	f := newFamily(t)
	for _, c := range cases {
		t.Run(c.code+"/"+strings.Join(c.who, ","), func(t *testing.T) {
			d := f.begin()
			defer d.Rollback()
			if err := d.HideUser(ctx, f.p["Mia"].ID); err != nil {
				t.Fatal(err)
			}
			ids := []int64{}
			for _, w := range c.who {
				switch w {
				case "9999":
					ids = append(ids, 9999)
				case "Mia-gone":
					ids = append(ids, f.p["Mia"].ID)
				default:
					ids = append(ids, f.p[w].ID)
				}
			}
			_, err := surveys.Create(ctx, d, f.p["Admin"], c.title, c.items, ids, surveys.Options{})
			refused(t, err, 400, c.code)
		})
	}
}

func TestLimitsPassAndTrim(t *testing.T) {
	f := newFamily(t)
	d := f.begin()
	s, err := surveys.Create(ctx, d, f.p["Admin"], strings.Repeat("ä", 120), []string{"  Zoo  "}, f.ids("Lena"), surveys.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != strings.Repeat("ä", 120) || s.CurrentRound().Items[0].Text != "Zoo" {
		t.Errorf("title %q, item %q", s.Title, s.CurrentRound().Items[0].Text)
	}
}

func TestSubmitNeedsEveryItem(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	zoo := itemID(s, "Zoo")
	extra := answersFor(s, yes)
	extra[99999] = yes
	for _, bad := range []map[int64]surveys.AnswerValue{{zoo: yes}, extra} {
		err := f.do(func(d *surveys.DB) error {
			_, err := surveys.Submit(ctx, d, s, f.p["Lena"], bad, surveys.Seen{})
			return err
		})
		refused(t, err, 409, "answers_incomplete")
	}
}

func TestSubmitReplacesEarlierAnswers(t *testing.T) {
	f := newFamily(t)
	f.w.SetNow(noon)
	s := f.make([]string{"Zoo"})
	zoo := itemID(s, "Zoo")
	if err := f.do(func(d *surveys.DB) error {
		_, err := surveys.Submit(ctx, d, s, f.p["Lena"], map[int64]surveys.AnswerValue{zoo: yes}, surveys.Seen{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f.w.SetNow(time.Date(2026, 10, 30, 13, 0, 0, 0, time.UTC))
	if err := f.do(func(d *surveys.DB) error {
		_, err := surveys.Submit(ctx, d, s, f.p["Lena"], map[int64]surveys.AnswerValue{zoo: no}, surveys.Seen{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	r := f.load(s.ID).CurrentRound()
	if len(r.Answers) != 1 || r.Answers[0].Value != string(no) {
		t.Errorf("answers %+v", r.Answers)
	}
	if len(r.Submissions) != 1 || !r.Submissions[0].SubmittedAt.Equal(time.Date(2026, 10, 30, 13, 0, 0, 0, time.UTC)) {
		t.Errorf("submissions %+v", r.Submissions)
	}
}

func TestDoubleSubmitIsHarmless(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	for range 2 {
		if err := f.do(func(d *surveys.DB) error {
			_, err := surveys.Submit(ctx, d, s, f.p["Lena"], answersFor(s, yes), surveys.Seen{})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	if n, a := count(t, f.w, "submissions"), count(t, f.w, "answers"); n != 1 || a != 2 {
		t.Errorf("%d submissions, %d answers", n, a)
	}
}

func TestOnlyParticipantsSubmit(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	err := f.do(func(d *surveys.DB) error {
		_, err := surveys.Submit(ctx, d, s, f.p["Mia"], answersFor(s, yes), surveys.Seen{})
		return err
	})
	refused(t, err, 404, "not_found")
}

func TestClosedRoundRefusesEverything(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	if err := f.do(func(d *surveys.DB) error { _, err := surveys.Close(ctx, d, s); return err }); err != nil {
		t.Fatal(err)
	}
	// As Python's session sees it after the close, and as a request that read the survey before the close does
	for name, s := range map[string]*surveys.Survey{"reloaded": f.load(s.ID), "read before the close": s} {
		calls := map[string]func(d *surveys.DB) error{
			"submit": func(d *surveys.DB) error {
				_, err := surveys.Submit(ctx, d, s, f.p["Lena"], answersFor(s, yes), surveys.Seen{})
				return err
			},
			"edit": func(d *surveys.DB) error {
				title := "Neu"
				_, err := surveys.EditOpenRound(ctx, d, s, surveys.Edit{Title: &title})
				return err
			},
			"close": func(d *surveys.DB) error { _, err := surveys.Close(ctx, d, s); return err },
		}
		for call, change := range calls {
			t.Run(name+"/"+call, func(t *testing.T) { refused(t, f.do(change), 409, "round_closed") })
		}
	}
	if count(t, f.w, "answers") != 0 || f.load(s.ID).Title != "Ausflug" {
		t.Error("a refused change was stored")
	}
}

func TestSendAgainNeedsAClosedRound(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	err := f.do(func(d *surveys.DB) error {
		_, err := surveys.SendAgain(ctx, d, s, "T", []surveys.ItemText{newEntry("A")}, f.ids("Lena"), surveys.Options{})
		return err
	})
	refused(t, err, 409, "round_open")
}

func TestSendAgainCarriesItems(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	zoo, kino := itemID(s, "Zoo"), itemID(s, "Kino")
	if err := f.do(func(d *surveys.DB) error { _, err := surveys.Close(ctx, d, s); return err }); err != nil {
		t.Fatal(err)
	}
	s = f.load(s.ID)
	var r2 *surveys.Round
	if err := f.do(func(d *surveys.DB) (err error) {
		r2, err = surveys.SendAgain(ctx, d, s, "Nochmal", []surveys.ItemText{entry(zoo, "Zoo"), newEntry("Kino")}, f.ids("Tim"), surveys.Options{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s = f.load(s.ID)
	if r2.Number != 2 || s.CurrentRound().ID != r2.ID {
		t.Errorf("round %d (id %d), current %d", r2.Number, r2.ID, s.CurrentRound().ID)
	}
	if r2.Items[0].ItemID != zoo || r2.Items[1].ItemID == kino {
		t.Errorf("items %+v", r2.Items)
	}
	if n := count(t, f.w, "items"); n != 3 {
		t.Errorf("%d items", n)
	}
	if got := texts(s.Rounds[0]); !slices.Equal(got, []string{"Zoo", "Kino"}) {
		t.Errorf("round 1: %v", got)
	}
}

func TestSendAgainRewordingKeepsRoundOneText(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	zoo := itemID(s, "Zoo")
	if err := f.do(func(d *surveys.DB) error { _, err := surveys.Close(ctx, d, s); return err }); err != nil {
		t.Fatal(err)
	}
	s = f.load(s.ID)
	if err := f.do(func(d *surveys.DB) error {
		_, err := surveys.SendAgain(ctx, d, s, "T", []surveys.ItemText{entry(zoo, "Tierpark")}, f.ids("Lena"), surveys.Options{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s = f.load(s.ID)
	if !slices.Contains(texts(s.Rounds[0]), "Zoo") || !slices.Contains(texts(s.Rounds[1]), "Tierpark") {
		t.Errorf("round 1 %v, round 2 %v", texts(s.Rounds[0]), texts(s.Rounds[1]))
	}
}

func TestSendAgainUnknownItemID(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	other := f.make([]string{"Park"})
	if err := f.do(func(d *surveys.DB) error { _, err := surveys.Close(ctx, d, s); return err }); err != nil {
		t.Fatal(err)
	}
	s = f.load(s.ID)
	err := f.do(func(d *surveys.DB) error {
		_, err := surveys.SendAgain(ctx, d, s, "T", []surveys.ItemText{entry(itemID(other, "Park"), "Park")}, f.ids("Lena"), surveys.Options{})
		return err
	})
	refused(t, err, 400, "unknown_item")
}

func TestDefaultParticipantsSkipInactive(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	if err := f.do(func(d *surveys.DB) error { return d.HideUser(ctx, f.p["Tim"].ID) }); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, u := range surveys.DefaultParticipants(f.load(s.ID)) {
		names = append(names, u.Name)
	}
	if !slices.Equal(names, []string{"Lena"}) {
		t.Errorf("default participants %v", names)
	}
}

func TestEditOpenRoundCannotChangeWhichItems(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	zoo, kino := itemID(s, "Zoo"), itemID(s, "Kino")
	for _, items := range [][]surveys.ItemText{
		{entry(zoo, "Zoo")},
		{entry(zoo, "Zoo"), newEntry("Neu")},
		{entry(zoo, "Zoo"), entry(999, "X")},
	} {
		err := f.do(func(d *surveys.DB) error {
			_, err := surveys.EditOpenRound(ctx, d, s, surveys.Edit{Items: items})
			return err
		})
		refused(t, err, 409, "items_fixed_while_open")
	}
	if err := f.do(func(d *surveys.DB) error {
		_, err := surveys.EditOpenRound(ctx, d, s, surveys.Edit{Items: []surveys.ItemText{entry(kino, "Kino"), entry(zoo, "Zoo")}})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := texts(f.load(s.ID).CurrentRound()); !slices.Equal(got, []string{"Zoo", "Kino"}) {
		t.Errorf("items %v", got)
	}
}

func TestRemoveParticipantWhoSubmitted(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	if err := f.do(func(d *surveys.DB) error {
		_, err := surveys.Submit(ctx, d, s, f.p["Lena"], answersFor(s, yes), surveys.Seen{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s = f.load(s.ID)
	err := f.do(func(d *surveys.DB) error {
		_, err := surveys.EditOpenRound(ctx, d, s, surveys.Edit{Remove: f.ids("Lena")})
		return err
	})
	refused(t, err, 409, "participant_has_submitted")
	var r *surveys.Round
	if err := f.do(func(d *surveys.DB) (err error) {
		r, err = surveys.EditOpenRound(ctx, d, s, surveys.Edit{Remove: f.ids("Tim")})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var who []int64
	for _, p := range r.Participants {
		who = append(who, p.UserID)
	}
	if !slices.Equal(who, f.ids("Lena")) {
		t.Errorf("participants %v", who)
	}
}

func TestAddParticipantWhileOpen(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	var r *surveys.Round
	if err := f.do(func(d *surveys.DB) (err error) {
		r, err = surveys.EditOpenRound(ctx, d, s, surveys.Edit{Add: f.ids("Mia")})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(r.Participants, func(p surveys.Participant) bool { return p.UserID == f.p["Mia"].ID }) {
		t.Errorf("participants %+v", r.Participants)
	}
}

// Review focus: a close that lands between reading the survey and submitting leaves one outcome, never answers in a
// closed round. The submit read the survey (open) before the close committed; its write is guarded in SQL.
func TestASubmitReadBeforeACloseIsRefused(t *testing.T) {
	f := newFamily(t)
	s := f.make(nil)
	stale := f.load(s.ID)
	closed := make(chan error)
	go func() {
		closed <- f.do(func(d *surveys.DB) error { _, err := surveys.Close(ctx, d, s); return err })
	}()
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	err := f.do(func(d *surveys.DB) error {
		_, err := surveys.Submit(ctx, d, stale, f.p["Lena"], answersFor(stale, yes), surveys.Seen{})
		return err
	})
	refused(t, err, 409, "round_closed")
	if n := count(t, f.w, "answers") + count(t, f.w, "submissions"); n != 0 {
		t.Errorf("%d answers and submissions stored in a closed round", n)
	}
}
