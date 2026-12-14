package surveys

import (
	"context"

	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/ids"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
	"github.com/frankandreas/family-survey/backend-go/internal/pytext"
)

// A draft is a survey saved unfinished: round 1 without an opening date and without participants. Only its author
// sees it (package visibility), and the open-round rules refuse it (not_sent_yet).

// DraftContent is a draft's whole content as the form has it. Sections may hold empty ones for now; their starts index
// the rows given, blank ones included.
type DraftContent struct {
	Kind     SurveyKind
	Title    string
	Items    []string
	Question *string
	Pairs    []Pair
	Sections []Section
}

// stillDraft holds the draft's round in the database while it is unsent (_still_draft): another tab may have sent it
// since this request read it. The write also holds SQLite's lock until commit, so the rest of the change can't
// interleave.
func stillDraft(ctx context.Context, d *DB, rnd *Round) error {
	held, err := d.HoldDraftRound(ctx, rnd.ID)
	if err != nil {
		return err
	}
	if held != 1 {
		return conflict("already_sent")
	}
	return nil
}

// draftContent is a draft's content, cleaned (_draft_content): only the limits apply (and pictures must be the
// author's own), what is missing is checked when sending. Blank entries and pairs without any picture are the form's
// empty rows: dropped. A picture draft's question is "" rather than none, as Python stores it.
func draftContent(ctx context.Context, d *DB, author q.User, kind SurveyKind, title string, items []string, question *string, pairs []Pair) (content, error) {
	if err := onlyOwnKind(kind, len(items) > 0, question, len(pairs) > 0); err != nil {
		return content{}, err
	}
	title = pytext.Strip(title)
	if pytext.Len(title) > limits.MaxTitle {
		return content{}, refused("title_too_long", limit(limits.MaxTitle))
	}
	if kind == Pictures {
		asked := ""
		if question != nil {
			asked = pytext.Strip(*question)
		}
		if pytext.Len(asked) > limits.MaxQuestion {
			return content{}, refused("question_too_long", limit(limits.MaxQuestion))
		}
		pairs, err := draftPairs(ctx, d, author, pairs)
		return content{title: title, question: &asked, pairs: pairs}, err
	}
	texts := []string{}
	for _, t := range items {
		if t = pytext.Strip(t); t != "" {
			texts = append(texts, t)
		}
	}
	if len(texts) > limits.MaxItems {
		return content{}, refused("too_many_items", limit(limits.MaxItems))
	}
	for _, t := range texts {
		if pytext.Len(t) > limits.MaxItem {
			return content{}, refused("item_too_long", limit(limits.MaxItem))
		}
	}
	if len(foldedSet(texts)) != len(texts) {
		return content{}, refused("items_duplicate", nil)
	}
	return content{title: title, items: texts}, nil
}

// SaveDraft makes a new draft (s nil), or replaces the draft's whole content: its kind may change too (save_draft). A
// sent survey is refused.
func SaveDraft(ctx context.Context, d *DB, author q.User, s *Survey, in DraftContent) (*Survey, error) {
	kind := in.Kind
	if kind == "" {
		kind = YesNo
	}
	if s != nil && !s.IsDraft() {
		return nil, conflict("already_sent")
	}
	var kept []bool
	if kind == Pictures {
		for _, p := range in.Pairs {
			kept = append(kept, !blank(p.PictureA) || !blank(p.PictureB))
		}
	} else {
		for _, t := range in.Items {
			kept = append(kept, pytext.Strip(t) != "")
		}
	}
	sections, err := keptStarts(in.Sections, kept)
	if err != nil {
		return nil, err
	}
	c, err := draftContent(ctx, d, author, kind, in.Title, in.Items, in.Question, in.Pairs)
	if err != nil {
		return nil, err
	}
	if sections, err = cleanSections(sections, c.size(), false); err != nil {
		return nil, err
	}
	var id string
	var roundID int64
	if s == nil {
		id = ids.New()
		if err := d.InsertSurvey(ctx, q.InsertSurveyParams{
			ID: id, AuthorID: author.ID, Title: c.title, Kind: string(kind), Question: someString(c.question),
			CreatedAt: d.utcnow(),
		}); err != nil {
			return nil, err
		}
		if roundID, err = d.InsertRound(ctx, q.InsertRoundParams{SurveyID: id, Number: 1}); err != nil {
			return nil, err
		}
	} else {
		id, roundID = s.ID, s.Rounds[0].ID
		if err := stillDraft(ctx, d, s.Rounds[0]); err != nil {
			return nil, err
		}
		if err := d.SetSurveyDraft(ctx, q.SetSurveyDraftParams{
			Title: c.title, Kind: string(kind), Question: someString(c.question), ID: id,
		}); err != nil {
			return nil, err
		}
		// No answers can hang on a draft's entries: they start afresh. The sections go too: the new ones reuse their
		// keys (round, position)
		if err := d.DeleteRoundItemsOf(ctx, roundID); err != nil {
			return nil, err
		}
		if err := d.DeleteItemsOf(ctx, id); err != nil {
			return nil, err
		}
		if err := d.DeleteSectionsOf(ctx, roundID); err != nil {
			return nil, err
		}
	}
	if err := d.addContent(ctx, id, roundID, c); err != nil {
		return nil, err
	}
	if err := addSections(ctx, d, roundID, sections); err != nil {
		return nil, err
	}
	return reloaded(ctx, d, id)
}

// SendDraft opens round 1 of the draft for the people, once it is checked as Create checks (send_draft). A refusal
// changes nothing.
func SendDraft(ctx context.Context, d *DB, s *Survey, participantIDs []int64) (*Survey, error) {
	if !s.IsDraft() {
		return nil, conflict("already_sent")
	}
	rnd := s.Rounds[0]
	kind := SurveyKind(s.Kind)
	var entries []string
	var question *string
	var pairs []Pair
	if kind == Pictures {
		question, pairs = nullable(s.Question), storedPairs(rnd)
	} else {
		// A yes/no survey has no question: one left in its row is none sent along
		entries = []string{}
		for _, ri := range rnd.Items {
			entries = append(entries, ri.Text)
		}
	}
	c, err := checkedContent(ctx, d, s.Author, kind, s.Title, entries, question, pairs)
	if err != nil {
		return nil, err
	}
	if _, err := cleanSections(storedSections(rnd), len(rnd.Items), true); err != nil {
		return nil, err
	}
	users, err := checkedPeople(ctx, d, participantIDs)
	if err != nil {
		return nil, err
	}
	now := d.utcnow()
	opened, err := d.OpenDraftRound(ctx, q.OpenDraftRoundParams{OpenedAt: nullTime(now), ID: rnd.ID})
	if err != nil {
		return nil, err
	}
	if opened != 1 {
		return nil, conflict("already_sent")
	}
	if err := d.SetSurveySent(ctx, q.SetSurveySentParams{
		Title: c.title, Question: someString(c.question), CreatedAt: now, ID: s.ID,
	}); err != nil {
		return nil, err
	}
	for n, text := range c.items {
		if err := d.SetRoundItemText(ctx, q.SetRoundItemTextParams{Text: text, RoundID: rnd.ID, ItemID: rnd.Items[n].ItemID}); err != nil {
			return nil, err
		}
	}
	if err := d.addParticipants(ctx, rnd.ID, users); err != nil {
		return nil, err
	}
	return reloaded(ctx, d, s.ID)
}

// blank: no picture given, or one that is only white space.
func blank(id *string) bool { return id == nil || pytext.Strip(*id) == "" }
