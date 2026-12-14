package surveys

import (
	"context"
	"unicode/utf8"

	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/ids"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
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

// draftContent is a draft's content, cleaned (_draft_content): only the limits apply, what is missing is checked when
// sending. Blank entries are the form's empty rows: dropped.
func draftContent(kind SurveyKind, title string, items []string, question *string, pairs []Pair) (string, []string, error) {
	if err := onlyOwnKind(kind, len(items) > 0, question, len(pairs) > 0); err != nil {
		return "", nil, err
	}
	title = pyStrip(title)
	if utf8.RuneCountInString(title) > limits.MaxTitle {
		return "", nil, refused("title_too_long", limit(limits.MaxTitle))
	}
	if kind == Pictures {
		return "", nil, errPicturesLater
	}
	texts := []string{}
	for _, t := range items {
		if t = pyStrip(t); t != "" {
			texts = append(texts, t)
		}
	}
	if len(texts) > limits.MaxItems {
		return "", nil, refused("too_many_items", limit(limits.MaxItems))
	}
	for _, t := range texts {
		if utf8.RuneCountInString(t) > limits.MaxItem {
			return "", nil, refused("item_too_long", limit(limits.MaxItem))
		}
	}
	if len(foldedSet(texts)) != len(texts) {
		return "", nil, refused("items_duplicate", nil)
	}
	return title, texts, nil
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
			kept = append(kept, pyStrip(t) != "")
		}
	}
	sections, err := keptStarts(in.Sections, kept)
	if err != nil {
		return nil, err
	}
	title, items, err := draftContent(kind, in.Title, in.Items, in.Question, in.Pairs)
	if err != nil {
		return nil, err
	}
	if sections, err = cleanSections(sections, len(items), false); err != nil {
		return nil, err
	}
	var id string
	var roundID int64
	if s == nil {
		id = ids.New()
		if err := d.InsertSurvey(ctx, q.InsertSurveyParams{
			ID: id, AuthorID: author.ID, Title: title, Kind: string(kind), CreatedAt: d.utcnow(),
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
		if err := d.SetSurveyDraft(ctx, q.SetSurveyDraftParams{Title: title, Kind: string(kind), ID: id}); err != nil {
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
	for position, text := range items {
		itemID, err := d.newItem(ctx, id)
		if err != nil {
			return nil, err
		}
		if err := d.addEntry(ctx, roundID, itemID, position, text); err != nil {
			return nil, err
		}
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
	entries := make([]string, 0, len(rnd.Items))
	for _, ri := range rnd.Items {
		entries = append(entries, ri.Text)
	}
	var question *string
	if s.Question.Valid {
		question = &s.Question.String
	}
	title, items, err := checkedContent(kind, s.Title, entries, question, nil)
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
	if err := d.SetSurveySent(ctx, q.SetSurveySentParams{Title: title, Question: s.Question, CreatedAt: now, ID: s.ID}); err != nil {
		return nil, err
	}
	for n, ri := range rnd.Items {
		if err := d.SetRoundItemText(ctx, q.SetRoundItemTextParams{Text: items[n], RoundID: rnd.ID, ItemID: ri.ItemID}); err != nil {
			return nil, err
		}
	}
	if err := d.addParticipants(ctx, rnd.ID, users); err != nil {
		return nil, err
	}
	return reloaded(ctx, d, s.ID)
}

// blank: no picture given, or one that is only white space.
func blank(id *string) bool { return id == nil || pyStrip(*id) == "" }
