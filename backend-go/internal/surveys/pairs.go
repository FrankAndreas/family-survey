package surveys

// A picture survey's question and pairs (the picture parts of surveys.py).

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/ids"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
	"github.com/frankandreas/family-survey/backend-go/internal/pictures"
	"github.com/frankandreas/family-survey/backend-go/internal/pytext"
)

// cleanQuestion trims and checks a picture survey's question (_clean_question).
func cleanQuestion(question string) (string, error) {
	question = pytext.Strip(question)
	if question == "" {
		return "", refused("question_empty", nil)
	}
	if pytext.Len(question) > limits.MaxQuestion {
		return "", refused("question_too_long", limit(limits.MaxQuestion))
	}
	return question, nil
}

// ownPicture is the id of one of the author's pictures as the database holds it; anyone else's, a missing or a
// malformed id is unknown (_own_picture).
func ownPicture(ctx context.Context, d *DB, author q.User, raw string) (string, error) {
	id, err := ids.Parse(raw)
	if err != nil {
		return "", refused("unknown_picture", nil)
	}
	owner, err := d.PictureOwner(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && owner != author.ID {
		return "", refused("unknown_picture", nil)
	}
	return id, err
}

// cleanPairs is the one place that trims and checks a picture survey's question and pairs (create and send again),
// beside clean (_clean_pairs). Labels may repeat across pairs; the same two pictures may not, in either order.
func cleanPairs(ctx context.Context, d *DB, author q.User, question *string, pairs []Pair) (string, []Pair, error) {
	asked := ""
	if question != nil {
		asked = *question
	}
	asked, err := cleanQuestion(asked)
	if err != nil {
		return "", nil, err
	}
	if len(pairs) == 0 {
		return "", nil, refused("pairs_missing", nil)
	}
	if len(pairs) > limits.MaxPairs {
		return "", nil, refused("too_many_pairs", limit(limits.MaxPairs))
	}
	out := make([]Pair, 0, len(pairs))
	seen := map[[2]string]bool{}
	for _, p := range pairs {
		if blank(p.PictureA) || blank(p.PictureB) {
			return "", nil, refused("pair_incomplete", nil)
		}
		labelA, err := pictures.CleanLabel(p.LabelA)
		if err != nil {
			return "", nil, err
		}
		labelB, err := pictures.CleanLabel(p.LabelB)
		if err != nil {
			return "", nil, err
		}
		a, err := ownPicture(ctx, d, author, *p.PictureA)
		if err != nil {
			return "", nil, err
		}
		b, err := ownPicture(ctx, d, author, *p.PictureB)
		if err != nil {
			return "", nil, err
		}
		if a == b {
			return "", nil, refused("pair_same_picture", nil)
		}
		key := [2]string{min(a, b), max(a, b)}
		if seen[key] {
			return "", nil, refused("pairs_duplicate", nil)
		}
		seen[key] = true
		out = append(out, Pair{ItemID: p.ItemID, PictureA: &a, PictureB: &b, LabelA: labelA, LabelB: labelB})
	}
	return asked, out, nil
}

// draftPairs are a draft's pairs, cleaned (the pictures part of _draft_content): pairs without any picture are the
// form's empty rows, dropped; the pictures given must be the author's own; what is missing is checked when sending.
func draftPairs(ctx context.Context, d *DB, author q.User, pairs []Pair) ([]Pair, error) {
	var kept []Pair
	for _, p := range pairs {
		if !blank(p.PictureA) || !blank(p.PictureB) {
			kept = append(kept, p)
		}
	}
	if len(kept) > limits.MaxPairs {
		return nil, refused("too_many_pairs", limit(limits.MaxPairs))
	}
	out := make([]Pair, 0, len(kept))
	for _, p := range kept {
		side := func(id *string) (*string, error) {
			if blank(id) {
				return nil, nil
			}
			own, err := ownPicture(ctx, d, author, *id)
			return &own, err
		}
		a, err := side(p.PictureA)
		if err != nil {
			return nil, err
		}
		b, err := side(p.PictureB)
		if err != nil {
			return nil, err
		}
		labelA, err := pictures.CleanLabel(p.LabelA)
		if err != nil {
			return nil, err
		}
		labelB, err := pictures.CleanLabel(p.LabelB)
		if err != nil {
			return nil, err
		}
		out = append(out, Pair{PictureA: a, PictureB: b, LabelA: labelA, LabelB: labelB})
	}
	return out, nil
}

// Summary is a pair's text for lists and the "please check" mark: "Strand / Berge", "" when it has no labels (the
// page shows those by position).
func Summary(labelA, labelB string) string {
	if labelA == "" && labelB == "" {
		return ""
	}
	return labelA + " / " + labelB
}

func someString(s *string) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}

// addPair is the pair as an entry of the round (_pair_item).
func (d *DB) addPair(ctx context.Context, roundID, itemID int64, position int, p Pair) error {
	return d.InsertRoundItem(ctx, q.InsertRoundItemParams{
		RoundID: roundID, ItemID: itemID, Position: int64(position), Text: Summary(p.LabelA, p.LabelB),
		PictureAID: someString(p.PictureA), PictureBID: someString(p.PictureB),
		LabelA: sql.NullString{String: p.LabelA, Valid: true}, LabelB: sql.NullString{String: p.LabelB, Valid: true},
	})
}

// storedPairs are the round's pairs as stored (send_draft's), labels "" where there are none.
func storedPairs(rnd *Round) []Pair {
	out := make([]Pair, 0, len(rnd.Items))
	for _, ri := range rnd.Items {
		itemID := ri.ItemID
		out = append(out, Pair{
			ItemID: &itemID, PictureA: nullable(ri.PictureAID), PictureB: nullable(ri.PictureBID),
			LabelA: ri.LabelA.String, LabelB: ri.LabelB.String,
		})
	}
	return out
}

func nullable(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

// lastPictures is each pair's two pictures (A, B) in the last round it was in (_last_pictures).
func lastPictures(s *Survey) map[int64][2]sql.NullString {
	out := map[int64][2]sql.NullString{}
	for _, rnd := range s.Rounds {
		for _, ri := range rnd.Items {
			out[ri.ItemID] = [2]sql.NullString{ri.PictureAID, ri.PictureBID}
		}
	}
	return out
}

// samePictures: the pair shows the pictures it showed last time, A and B in place.
func samePictures(before [2]sql.NullString, p Pair) bool {
	return before[0] == someString(p.PictureA) && before[1] == someString(p.PictureB)
}

// checkedLabels are the new labels of an open round's pairs, cleaned, by item id: only the pairs whose labels change
// need be given, but each must be one of the round's pairs, once.
func checkedLabels(rnd *Round, given []PairLabels) (map[int64][2]string, error) {
	labels := map[int64][2]string{}
	for _, l := range given {
		a, err := pictures.CleanLabel(l.LabelA)
		if err != nil {
			return nil, err
		}
		b, err := pictures.CleanLabel(l.LabelB)
		if err != nil {
			return nil, err
		}
		labels[l.ItemID] = [2]string{a, b}
	}
	if len(labels) != len(given) {
		return nil, conflict("pictures_fixed_while_open")
	}
	for id := range labels {
		if !slices.ContainsFunc(rnd.Items, func(ri q.RoundItem) bool { return ri.ItemID == id }) {
			return nil, conflict("pictures_fixed_while_open")
		}
	}
	return labels, nil
}

// relabel gives the pairs their new labels. As for rewording, those who answered are asked to check: the labels, not
// the summary line, decide, as ("a / b", "c") and ("a", "b / c") read alike but are not the same.
func relabel(ctx context.Context, d *DB, rnd *Round, labels map[int64][2]string) error {
	now := d.utcnow()
	for _, ri := range rnd.Items {
		changed, ok := labels[ri.ItemID]
		if !ok || changed == [2]string{ri.LabelA.String, ri.LabelB.String} {
			continue
		}
		if err := d.RelabelRoundItem(ctx, q.RelabelRoundItemParams{
			Text: Summary(changed[0], changed[1]), PreviousText: sql.NullString{String: ri.Text, Valid: true},
			ChangedAt: nullTime(now), LabelA: sql.NullString{String: changed[0], Valid: true},
			LabelB: sql.NullString{String: changed[1], Valid: true}, RoundID: rnd.ID, ItemID: ri.ItemID,
		}); err != nil {
			return err
		}
	}
	return nil
}
