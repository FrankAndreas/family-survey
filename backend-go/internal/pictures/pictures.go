// Package pictures is the picture collection (port of backend/app/pictures.py): turning an upload into a stored
// picture, and the rules about labels, categories and uses. Who may see a picture's bytes is package visibility's
// (CanSeePicture). Like the survey rules, the functions write but never commit: the route owns the transaction.
package pictures

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/db"
	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/ids"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
	"github.com/frankandreas/family-survey/backend-go/internal/pytext"
)

// CleanLabel is a picture's label (or a pair's) trimmed and checked (clean_label).
func CleanLabel(raw string) (string, error) {
	label := pytext.Strip(raw)
	if pytext.Len(label) > limits.MaxLabel {
		return "", apierr.New(http.StatusBadRequest, "label_too_long", map[string]any{"max": limits.MaxLabel})
	}
	return label, nil
}

// Meta is a picture as the rules see it: everything but its two WebP blobs, which a request that doesn't serve them
// must not hold in memory.
type Meta = q.PictureByIDRow

// Store puts the processed picture into the owner's collection with its label (already cleaned); the same picture
// added again is the one already there, with its label and category (add).
func Store(ctx context.Context, qs *q.Queries, owner q.User, p Processed, label string, now db.Time) (Meta, error) {
	existing, err := qs.PictureByOwnerHash(ctx, q.PictureByOwnerHashParams{OwnerID: owner.ID, Sha256: p.SHA256})
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return Meta(existing), err
	}
	return insertOrStored(ctx, qs, owner, p, label, now)
}

// insertOrStored inserts the picture; when the same picture was stored by another request since Store looked (two
// uploads at once), the unique key keeps that one and it is the answer.
func insertOrStored(ctx context.Context, qs *q.Queries, owner q.User, p Processed, label string, now db.Time) (Meta, error) {
	picture := Meta{
		ID: ids.New(), OwnerID: owner.ID, Label: label, CreatedAt: now, Sha256: p.SHA256,
		Width: int64(p.Width), Height: int64(p.Height),
	}
	inserted, err := qs.InsertPicture(ctx, q.InsertPictureParams{
		ID: picture.ID, OwnerID: picture.OwnerID, Label: picture.Label, CreatedAt: picture.CreatedAt,
		Sha256: picture.Sha256, Content: p.Content, Thumb: p.Thumb, Width: picture.Width, Height: picture.Height,
	})
	if err != nil || inserted == 1 {
		return picture, err
	}
	stored, err := qs.PictureByOwnerHash(ctx, q.PictureByOwnerHashParams{OwnerID: owner.ID, Sha256: p.SHA256})
	return Meta(stored), err
}

// NormaliseCategory is the category trimmed; one of the owner's existing categories when it matches regardless of
// case (the first spelling used wins); "" for none. The picture being edited is left out of the lookup, so a category
// only it holds takes the new spelling (normalise_category).
func NormaliseCategory(ctx context.Context, qs *q.Queries, owner q.User, raw, pictureID string) (string, error) {
	category := pytext.Strip(raw)
	if pytext.Len(category) > limits.MaxCategory {
		return "", apierr.New(http.StatusBadRequest, "category_too_long", map[string]any{"max": limits.MaxCategory})
	}
	if category == "" {
		return "", nil
	}
	existing, err := qs.OtherCategories(ctx, q.OtherCategoriesParams{OwnerID: owner.ID, ID: pictureID})
	if err != nil {
		return "", err
	}
	key := pytext.Casefold(category)
	for _, c := range existing {
		if pytext.Casefold(c) == key {
			return c, nil
		}
	}
	return category, nil
}

// Uses is how many surveys use the picture, in any round.
func Uses(ctx context.Context, qs *q.Queries, pictureID string) (int, error) {
	n, err := qs.PictureUses(ctx, sql.NullString{String: pictureID, Valid: true})
	return int(n), err
}

// Listed is a picture of a list, with its uses.
type Listed struct {
	q.PicturesOfRow
	Uses int
}

// List is the owner's pictures, newest first (pictures_api.py list_pictures). category (nil: any) only that one, ""
// for those without; query (when not empty) the label contains it, regardless of case. The uses are counted in one
// query for all of them.
func List(ctx context.Context, qs *q.Queries, ownerID int64, category *string, query string) ([]Listed, error) {
	var only any
	if category != nil {
		only = pytext.Strip(*category)
	}
	rows, err := qs.PicturesOf(ctx, q.PicturesOfParams{OwnerID: ownerID, Category: only})
	if err != nil {
		return nil, err
	}
	uses, err := qs.PictureUsesOf(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, u := range uses {
		counts[u.PictureID.String] = int(u.Uses)
	}
	key := pytext.Casefold(pytext.Strip(query))
	out := []Listed{}
	for _, row := range rows {
		if query != "" && !strings.Contains(pytext.Casefold(row.Label), key) {
			continue
		}
		out = append(out, Listed{PicturesOfRow: row, Uses: counts[row.ID]})
	}
	return out, nil
}

// Own is one of the owner's pictures; anyone else's does not exist (404).
func Own(ctx context.Context, qs *q.Queries, pictureID string, owner q.User) (Meta, error) {
	id, err := ids.Parse(pictureID)
	if err != nil {
		return Meta{}, err
	}
	picture, err := qs.PictureByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && picture.OwnerID != owner.ID {
		return Meta{}, apierr.New(http.StatusNotFound, "not_found", nil)
	}
	return picture, err
}
