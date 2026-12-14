// Package surveys holds the survey rules (port of backend/app/surveys.py): rounds, answers, rewording, send again.
// Who may see what is decided by the caller (package visibility). Picture surveys join in
// later: the functions keep surveys.py's shape so their branches fit in where Python has them.
package surveys

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/db"
	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/ids"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
)

// SurveyKind is how a survey is answered (stored by value).
type SurveyKind string

const (
	YesNo    SurveyKind = "yes_no"
	Pictures SurveyKind = "pictures"
)

// AnswerValue is one answer (stored by value).
type AnswerValue string

const (
	Yes   AnswerValue = "yes"
	Maybe AnswerValue = "maybe"
	No    AnswerValue = "no"
	// Picture surveys: the first or the second picture of a pair
	A AnswerValue = "a"
	B AnswerValue = "b"
)

// values are the answers each kind of survey takes.
var values = map[SurveyKind][]AnswerValue{YesNo: {Yes, Maybe, No}, Pictures: {A, B}}

// errPicturesLater: the picture survey rules are not ported yet.
var errPicturesLater = errors.New("surveys: picture surveys are not supported yet")

// The refusals, as errors.py names them: the status is only how an API request answers.

func refused(code string, params map[string]any) error {
	return apierr.New(http.StatusBadRequest, code, params)
}
func conflict(code string) error { return apierr.New(http.StatusConflict, code, nil) }
func notFound() error            { return apierr.New(http.StatusNotFound, "not_found", nil) }
func unprocessable(code string) error {
	return apierr.New(http.StatusUnprocessableEntity, code, nil)
}

// limit is the value a "too long" or "too many" text needs.
func limit(n int) map[string]any { return map[string]any{"max": n} }

// ItemText is an entry's wording; ItemID nil: a new entry, otherwise the entry of this survey whose wording it is.
type ItemText struct {
	ItemID *int64
	Text   string
}

// PairLabels are a picture pair's new labels (edit_open_round's labels).
type PairLabels struct {
	ItemID         int64
	LabelA, LabelB string
}

// Pair is a pair of a picture survey: two of the author's pictures (ids) with the labels shown under them. ItemID
// nil: a new pair, otherwise the pair of this survey it continues (send again).
type Pair struct {
	ItemID             *int64
	PictureA, PictureB *string
	LabelA, LabelB     string
}

// Options are what create_survey and send_again take by keyword: the kind ("" is yes/no, send again keeps the
// survey's), a picture survey's question and pairs, and the headings over the entries (or pairs).
type Options struct {
	Kind     SurveyKind
	Question *string
	Pairs    []Pair
	Sections []Section
}

// pyStrip is Python's str.strip(): Go's unicode.IsSpace lacks the separators U+001C..U+001F that Python strips.
func pyStrip(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f })
}

var fold = cases.Fold()

// cleanTitle trims and checks a title (_clean's title part). Limits count code points, as the frontend does.
func cleanTitle(title string) (string, error) {
	title = pyStrip(title)
	if title == "" {
		return "", refused("title_empty", nil)
	}
	if utf8.RuneCountInString(title) > limits.MaxTitle {
		return "", refused("title_too_long", limit(limits.MaxTitle))
	}
	return title, nil
}

// foldedSet is the texts as Python's casefold sees them: two that fold alike are one.
func foldedSet(texts []string) map[string]bool {
	seen := map[string]bool{}
	for _, t := range texts {
		seen[fold.String(t)] = true
	}
	return seen
}

// cleanTexts trims and checks entry texts (_clean's texts part).
func cleanTexts(texts []string) ([]string, error) {
	out := make([]string, 0, len(texts))
	for _, t := range texts {
		out = append(out, pyStrip(t))
	}
	if len(out) == 0 {
		return nil, refused("items_missing", nil)
	}
	if len(out) > limits.MaxItems {
		return nil, refused("too_many_items", limit(limits.MaxItems))
	}
	for _, t := range out {
		if t == "" {
			return nil, refused("item_empty", nil)
		}
		if utf8.RuneCountInString(t) > limits.MaxItem {
			return nil, refused("item_too_long", limit(limits.MaxItem))
		}
	}
	if len(foldedSet(out)) != len(out) {
		return nil, refused("items_duplicate", nil)
	}
	return out, nil
}

// clean is _clean with both parts: the one place that trims and checks titles and entry texts (create, edit and send
// again).
func clean(title string, texts []string) (string, []string, error) {
	title, err := cleanTitle(title)
	if err != nil {
		return "", nil, err
	}
	texts, err = cleanTexts(texts)
	return title, texts, err
}

// onlyOwnKind: a survey takes the fields of its own kind only, items for yes/no, question and pairs (or labels) for
// pictures. The other kind's, sent along, would be lost without a word. hasItems, hasPairs: given and not empty.
func onlyOwnKind(kind SurveyKind, hasItems bool, question *string, hasPairs bool) error {
	if kind == Pictures && hasItems || kind == YesNo && (question != nil || hasPairs) {
		return refused("fields_wrong_kind", nil)
	}
	return nil
}

// people are the active users for these ids, in the order given, without repeats.
func people(ctx context.Context, d *DB, userIDs []int64) ([]q.User, error) {
	var out []q.User
	seen := map[int64]bool{}
	for _, id := range userIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		u, err := d.UserByID(ctx, id)
		if errors.Is(err, sql.ErrNoRows) || err == nil && !u.IsActive {
			return nil, refused("unknown_person", nil)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

func checkedPeople(ctx context.Context, d *DB, userIDs []int64) ([]q.User, error) {
	if len(userIDs) == 0 {
		return nil, refused("participants_missing", nil)
	}
	return people(ctx, d, userIDs)
}

// openRound is the current round while it is open. Checked on what the request read, then held in the database: a
// close committed since then refuses here too, and the write holds SQLite's lock until commit.
func openRound(ctx context.Context, d *DB, s *Survey) (*Round, error) {
	rnd := s.CurrentRound()
	if !rnd.OpenedAt.Valid {
		return nil, conflict("not_sent_yet")
	}
	if rnd.ClosedAt.Valid {
		return nil, conflict("round_closed")
	}
	held, err := d.HoldOpenRound(ctx, rnd.ID)
	if err != nil {
		return nil, err
	}
	if held != 1 {
		return nil, conflict("round_closed")
	}
	return rnd, nil
}

func (d *DB) newItem(ctx context.Context, surveyID string) (int64, error) {
	return d.InsertItem(ctx, surveyID)
}

func (d *DB) addEntry(ctx context.Context, roundID, itemID int64, position int, text string) error {
	return d.InsertRoundItem(ctx, q.InsertRoundItemParams{RoundID: roundID, ItemID: itemID, Position: int64(position), Text: text})
}

func (d *DB) addParticipants(ctx context.Context, roundID int64, users []q.User) error {
	for _, u := range users {
		if err := d.InsertParticipant(ctx, q.InsertParticipantParams{RoundID: roundID, UserID: u.ID}); err != nil {
			return err
		}
	}
	return nil
}

// checkedContent is what a survey must have to be sent (create, and sending a draft), cleaned: title and items.
func checkedContent(kind SurveyKind, title string, items []string, question *string, pairs []Pair) (string, []string, error) {
	if err := onlyOwnKind(kind, len(items) > 0, question, len(pairs) > 0); err != nil {
		return "", nil, err
	}
	if kind == Pictures {
		return "", nil, errPicturesLater
	}
	return clean(title, items)
}

// Create makes a survey and opens round 1 for the participants (create_survey): items for a yes/no survey.
func Create(ctx context.Context, d *DB, author q.User, title string, items []string, participantIDs []int64, opts Options) (*Survey, error) {
	kind := opts.Kind
	if kind == "" {
		kind = YesNo
	}
	if items == nil {
		items = []string{}
	}
	title, items, err := checkedContent(kind, title, items, opts.Question, opts.Pairs)
	if err != nil {
		return nil, err
	}
	sections, err := cleanSections(opts.Sections, len(items), true)
	if err != nil {
		return nil, err
	}
	users, err := checkedPeople(ctx, d, participantIDs)
	if err != nil {
		return nil, err
	}
	now := d.utcnow()
	id := ids.New()
	if err := d.InsertSurvey(ctx, q.InsertSurveyParams{
		ID: id, AuthorID: author.ID, Title: title, Kind: string(kind), CreatedAt: now,
	}); err != nil {
		return nil, err
	}
	roundID, err := d.InsertRound(ctx, q.InsertRoundParams{SurveyID: id, Number: 1, OpenedAt: nullTime(now)})
	if err != nil {
		return nil, err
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
	if err := d.addParticipants(ctx, roundID, users); err != nil {
		return nil, err
	}
	return reloaded(ctx, d, id)
}

// Edit is what edit_open_round changes; nil: unchanged. Items: a yes/no survey's wording, every entry once.
// Question and Labels belong to picture surveys.
type Edit struct {
	Title    *string
	Items    []ItemText
	Add      []int64
	Remove   []int64
	Question *string
	Labels   []PairLabels
	// Sections are renames of the open round's sections
	Sections []SectionTitle
}

// EditOpenRound changes the open round: title, wording (those who answered are asked to check), participants.
func EditOpenRound(ctx context.Context, d *DB, s *Survey, e Edit) (*Round, error) {
	rnd, err := openRound(ctx, d, s)
	if err != nil {
		return nil, err
	}
	var newTitles []SectionTitle
	if e.Sections != nil {
		// Only renames: which sections there are changes with the next round, as which entries there are
		if newTitles, err = renames(rnd, e.Sections); err != nil {
			return nil, err
		}
	}
	isPictures := SurveyKind(s.Kind) == Pictures
	if isPictures {
		return nil, errPicturesLater
	}
	if err := onlyOwnKind(SurveyKind(s.Kind), false, e.Question, len(e.Labels) > 0); err != nil {
		return nil, err
	}
	var title string
	if e.Title != nil {
		if title, err = cleanTitle(*e.Title); err != nil {
			return nil, err
		}
	}
	var texts []string
	if e.Items != nil {
		given := make([]string, 0, len(e.Items))
		for _, i := range e.Items {
			given = append(given, i.Text)
		}
		if texts, err = cleanTexts(given); err != nil {
			return nil, err
		}
	}
	if e.Title != nil {
		if err := d.SetSurveyTitle(ctx, q.SetSurveyTitleParams{Title: title, ID: s.ID}); err != nil {
			return nil, err
		}
	}
	// A heading is not asked: renaming it asks nobody to check their answers again
	for _, t := range newTitles {
		if err := d.RenameSection(ctx, q.RenameSectionParams{Title: t.Title, RoundID: rnd.ID, Position: t.Position}); err != nil {
			return nil, err
		}
	}
	if e.Items != nil {
		// Answers hang on the entries: which ones are asked can only change with the next round
		byID := map[int64]q.RoundItem{}
		for _, ri := range rnd.Items {
			byID[ri.ItemID] = ri
		}
		given := map[int64]bool{}
		for _, i := range e.Items {
			if i.ItemID == nil {
				given[0] = true // never an item's id: a new entry, which is no entry of the round
				continue
			}
			given[*i.ItemID] = true
		}
		same := len(e.Items) == len(byID) && len(given) == len(byID)
		for id := range given {
			if _, ok := byID[id]; !ok {
				same = false
			}
		}
		if !same {
			return nil, conflict("items_fixed_while_open")
		}
		now := d.utcnow()
		for n, i := range e.Items {
			ri := byID[*i.ItemID]
			if texts[n] != ri.Text {
				// Remember the wording before and when, so those who answered it can be asked again
				if err := d.RewordRoundItem(ctx, q.RewordRoundItemParams{
					Text: texts[n], PreviousText: sql.NullString{String: ri.Text, Valid: true}, ChangedAt: nullTime(now),
					RoundID: rnd.ID, ItemID: ri.ItemID,
				}); err != nil {
					return nil, err
				}
			}
		}
	}
	present := map[int64]bool{}
	for _, p := range rnd.Participants {
		present[p.UserID] = true
	}
	added, err := people(ctx, d, e.Add)
	if err != nil {
		return nil, err
	}
	for _, u := range added {
		if !present[u.ID] {
			if err := d.InsertParticipant(ctx, q.InsertParticipantParams{RoundID: rnd.ID, UserID: u.ID}); err != nil {
				return nil, err
			}
			present[u.ID] = true
		}
	}
	submitted := map[int64]bool{}
	for _, sub := range rnd.Submissions {
		submitted[sub.UserID] = true
	}
	for _, id := range e.Remove {
		if submitted[id] {
			return nil, conflict("participant_has_submitted")
		}
		if present[id] {
			if err := d.DeleteParticipant(ctx, q.DeleteParticipantParams{RoundID: rnd.ID, UserID: id}); err != nil {
				return nil, err
			}
			delete(present, id)
		}
	}
	if len(present) == 0 {
		return nil, refused("participants_missing", nil)
	}
	return currentRound(ctx, d, s.ID)
}

func currentRound(ctx context.Context, d *DB, id string) (*Round, error) {
	s, err := reloaded(ctx, d, id)
	if err != nil {
		return nil, err
	}
	return s.CurrentRound(), nil
}

// Close closes the open round (close_round). The write itself is guarded: only an open round is closed.
func Close(ctx context.Context, d *DB, s *Survey) (*Round, error) {
	rnd := s.CurrentRound()
	if !rnd.OpenedAt.Valid {
		return nil, conflict("not_sent_yet")
	}
	if rnd.ClosedAt.Valid {
		return nil, conflict("round_closed")
	}
	closed, err := d.CloseOpenRound(ctx, q.CloseOpenRoundParams{ClosedAt: nullTime(d.utcnow()), ID: rnd.ID})
	if err != nil {
		return nil, err
	}
	if closed != 1 {
		return nil, conflict("round_closed")
	}
	return currentRound(ctx, d, s.ID)
}

// SendAgain opens the next round after a closed one (send_again): items for a yes/no survey. An entry with an item
// id continues that entry (its row in the comparison); one without starts a new entry.
func SendAgain(ctx context.Context, d *DB, s *Survey, title string, items []ItemText, participantIDs []int64, opts Options) (*Round, error) {
	last := s.CurrentRound()
	if s.IsDraft() {
		return nil, conflict("not_sent_yet")
	}
	if !last.ClosedAt.Valid {
		return nil, conflict("round_open")
	}
	kind := SurveyKind(s.Kind)
	if err := onlyOwnKind(kind, len(items) > 0, opts.Question, len(opts.Pairs) > 0); err != nil {
		return nil, err
	}
	if kind == Pictures {
		return nil, errPicturesLater
	}
	given := make([]string, 0, len(items))
	for _, i := range items {
		given = append(given, i.Text)
	}
	title, texts, err := clean(title, given)
	if err != nil {
		return nil, err
	}
	sections, err := cleanSections(opts.Sections, len(items), true)
	if err != nil {
		return nil, err
	}
	if len(participantIDs) == 0 {
		return nil, refused("participants_missing", nil)
	}
	users, err := people(ctx, d, participantIDs)
	if err != nil {
		return nil, err
	}
	known, err := d.ItemIDsOf(ctx, s.ID)
	if err != nil {
		return nil, err
	}
	var kept []int64
	for _, i := range items {
		if i.ItemID != nil {
			if !slices.Contains(known, *i.ItemID) {
				return nil, refused("unknown_item", nil)
			}
			kept = append(kept, *i.ItemID)
		}
	}
	if len(slices.Compact(slices.Sorted(slices.Values(kept)))) != len(kept) {
		return nil, refused("items_duplicate", nil)
	}
	if err := d.SetSurveyTitle(ctx, q.SetSurveyTitleParams{Title: title, ID: s.ID}); err != nil {
		return nil, err
	}
	roundID, err := d.InsertRound(ctx, q.InsertRoundParams{SurveyID: s.ID, Number: last.Number + 1, OpenedAt: nullTime(d.utcnow())})
	if err != nil {
		return nil, err
	}
	for position, i := range items {
		var itemID int64
		if i.ItemID != nil {
			itemID = *i.ItemID
		} else if itemID, err = d.newItem(ctx, s.ID); err != nil {
			return nil, err
		}
		if err := d.addEntry(ctx, roundID, itemID, position, texts[position]); err != nil {
			return nil, err
		}
	}
	if err := addSections(ctx, d, roundID, sections); err != nil {
		return nil, err
	}
	if err := d.addParticipants(ctx, roundID, users); err != nil {
		return nil, err
	}
	return currentRound(ctx, d, s.ID)
}

// Seen is what the person's page showed: the round, and each entry's changed_at. A submit from a page that is out
// of date is refused, so an answer is never stored against wording the person did not see. nil: not checked.
type Seen struct {
	Round     *int64
	ChangedAt map[int64]*time.Time
}

// Submit stores the person's answers to every entry of the open round, replacing earlier ones (submit).
func Submit(ctx context.Context, d *DB, s *Survey, person q.User, answers map[int64]AnswerValue, seen Seen) (q.Submission, error) {
	rnd, err := openRound(ctx, d, s)
	if err != nil {
		return q.Submission{}, err
	}
	// A second guard: who may see the survey is decided by the caller
	if !slices.ContainsFunc(rnd.Participants, func(p Participant) bool { return p.UserID == person.ID }) {
		return q.Submission{}, notFound()
	}
	if seen.Round != nil && *seen.Round != rnd.Number {
		return q.Submission{}, conflict("survey_changed")
	}
	if seen.ChangedAt != nil {
		current := map[int64]db.NullTime{}
		for _, ri := range rnd.Items {
			current[ri.ItemID] = ri.ChangedAt
		}
		for itemID, at := range seen.ChangedAt {
			// Entries the page doesn't know are left to the completeness check below
			now, ok := current[itemID]
			if ok && !sameMoment(at, now) {
				return q.Submission{}, conflict("survey_changed")
			}
		}
	}
	for _, v := range answers {
		if !slices.Contains(values[SurveyKind(s.Kind)], v) {
			// a/b on a yes/no survey or yes/maybe/no on a picture survey
			return q.Submission{}, unprocessable("answer_wrong_kind")
		}
	}
	complete := len(answers) == len(rnd.Items)
	for _, ri := range rnd.Items {
		if _, ok := answers[ri.ItemID]; !ok {
			complete = false
		}
	}
	if !complete {
		return q.Submission{}, conflict("answers_incomplete")
	}
	if err := d.DeleteAnswersOf(ctx, q.DeleteAnswersOfParams{RoundID: rnd.ID, UserID: person.ID}); err != nil {
		return q.Submission{}, err
	}
	// In the order of the round's entries (Python: the order sent); the stored rows are the same
	for _, ri := range rnd.Items {
		if err := d.InsertAnswer(ctx, q.InsertAnswerParams{
			RoundID: rnd.ID, ItemID: ri.ItemID, UserID: person.ID, Value: string(answers[ri.ItemID]),
		}); err != nil {
			return q.Submission{}, err
		}
	}
	sub := q.Submission{RoundID: rnd.ID, UserID: person.ID, SubmittedAt: d.utcnow()}
	err = d.SetSubmission(ctx, q.SetSubmissionParams{RoundID: sub.RoundID, UserID: sub.UserID, SubmittedAt: sub.SubmittedAt})
	return sub, err
}

// sameMoment compares the changed_at a page sent (any zone, or none) with the stored one, to the microsecond.
func sameMoment(sent *time.Time, stored db.NullTime) bool {
	if sent == nil || !stored.Valid {
		return sent == nil && !stored.Valid
	}
	return sent.UTC().Truncate(time.Microsecond).Equal(stored.V.Time)
}

func submittedAt(rnd *Round, userID int64) (db.Time, bool) {
	for _, sub := range rnd.Submissions {
		if sub.UserID == userID {
			return sub.SubmittedAt, true
		}
	}
	return db.Time{}, false
}

// NeedsCheck: they answered, and an entry was reworded after that.
func NeedsCheck(rnd *Round, userID int64) bool {
	at, ok := submittedAt(rnd, userID)
	return ok && slices.ContainsFunc(rnd.Items, func(ri q.RoundItem) bool {
		return ri.ChangedAt.Valid && ri.ChangedAt.V.After(at.Time)
	})
}

// OldWording: they answered the entry before it was reworded.
func OldWording(rnd *Round, userID, itemID int64) bool {
	at, ok := submittedAt(rnd, userID)
	return ok && slices.ContainsFunc(rnd.Items, func(ri q.RoundItem) bool {
		return ri.ItemID == itemID && ri.ChangedAt.Valid && ri.ChangedAt.V.After(at.Time)
	})
}

// picturesOf are the pictures the survey's pairs use, in any round.
func picturesOf(ctx context.Context, d *DB, surveyID string) (map[string]bool, error) {
	rows, err := d.PicturesOfSurvey(ctx, surveyID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, r := range rows {
		for _, p := range []sql.NullString{r.PictureAID, r.PictureBID} {
			if p.Valid {
				out[p.String] = true
			}
		}
	}
	return out, nil
}

// OnlyHerePictures is how many of the survey's pictures no other survey uses (in any round): those Delete would
// remove.
func OnlyHerePictures(ctx context.Context, d *DB, s *Survey) (int, error) {
	mine, err := picturesOf(ctx, d, s.ID)
	if err != nil || len(mine) == 0 {
		return 0, err
	}
	rows, err := d.PicturesOfOtherSurveys(ctx, s.ID)
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		for _, p := range []sql.NullString{r.PictureAID, r.PictureBID} {
			delete(mine, p.String)
		}
	}
	return len(mine), nil
}

// Delete removes the survey with its rounds; withPictures: also its pictures that no other survey uses, in the same
// transaction. Without it every picture stays in the collection.
func Delete(ctx context.Context, d *DB, s *Survey, withPictures bool) error {
	former := map[string]bool{}
	if withPictures {
		var err error
		if former, err = picturesOf(ctx, d, s.ID); err != nil {
			return err
		}
	}
	// The rounds, entries and answers go with it (ON DELETE CASCADE)
	if err := d.DeleteSurvey(ctx, s.ID); err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(former)) {
		uses, err := d.PictureUses(ctx, sql.NullString{String: id, Valid: true})
		if err != nil {
			return err
		}
		if uses == 0 {
			if err := d.DeletePicture(ctx, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// DefaultParticipants is who was asked last time, as far as the hub still lists them (for the send-again form).
func DefaultParticipants(s *Survey) []q.User {
	var out []q.User
	for _, p := range s.CurrentRound().Participants { // by user id
		if p.User.IsActive {
			out = append(out, p.User)
		}
	}
	return out
}
