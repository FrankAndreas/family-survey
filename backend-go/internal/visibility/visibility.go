// Package visibility decides who sees which survey (port of backend/app/visibility.py), and which picture (pictures.py
// visible). The one place that decides: the author sees everything, a participant sees the current round while it is
// open, and for anyone else the survey does not exist (404, never 403, so a survey's existence stays secret).
package visibility

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/auth"
	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/ids"
	"github.com/frankandreas/family-survey/backend-go/internal/pictures"
	"github.com/frankandreas/family-survey/backend-go/internal/surveys"
)

// Access is a survey the viewer may see, and as whom.
type Access struct {
	Survey        *surveys.Survey
	IsAuthor      bool
	IsParticipant bool
}

func notFound() error { return apierr.New(http.StatusNotFound, "not_found", nil) }

func find(ctx context.Context, d *surveys.DB, surveyID string) (*surveys.Survey, error) {
	id, err := ids.Parse(surveyID)
	if err != nil {
		return nil, err
	}
	s, err := surveys.Load(ctx, d, id)
	if err == nil && s == nil {
		err = notFound()
	}
	return s, err
}

// CanSee is the rule: the author sees the survey; a participant of the current round while it is open; a
// participant of a closed current round is told it is closed (409 round_closed); anyone else gets not found.
func CanSee(viewer auth.Viewer, s *surveys.Survey) (Access, error) {
	isAuthor := s.AuthorID == viewer.ID
	rnd := s.CurrentRound()
	isParticipant := slices.ContainsFunc(rnd.Participants, func(p surveys.Participant) bool { return p.UserID == viewer.ID })
	if !isAuthor && isParticipant && rnd.ClosedAt.Valid {
		// Their link says the survey is closed rather than pretending it doesn't exist
		return Access{}, apierr.New(http.StatusConflict, "round_closed", nil)
	}
	if !isAuthor && !isParticipant {
		return Access{}, notFound()
	}
	return Access{Survey: s, IsAuthor: isAuthor, IsParticipant: isParticipant}, nil
}

// LoadFor is the survey for whoever may see it (load_for).
func LoadFor(ctx context.Context, d *surveys.DB, surveyID string, viewer auth.Viewer) (Access, error) {
	s, err := find(ctx, d, surveyID)
	if err != nil {
		return Access{}, err
	}
	return CanSee(viewer, s)
}

// LoadAsAuthor is the survey for its author only; for anyone else it does not exist (load_as_author).
func LoadAsAuthor(ctx context.Context, d *surveys.DB, surveyID string, viewer auth.Viewer) (*surveys.Survey, error) {
	s, err := find(ctx, d, surveyID)
	if err != nil {
		return nil, err
	}
	if s.AuthorID != viewer.ID {
		return nil, notFound()
	}
	return s, nil
}

// CanSeePicture is the picture, for its owner, or for a participant of an open round that uses it (only one round
// of a survey is ever open, and it is the current one). For anyone else it does not exist (404, as a missing one).
func CanSeePicture(ctx context.Context, d *surveys.DB, pictureID string, viewer auth.Viewer) (pictures.Meta, error) {
	id, err := ids.Parse(pictureID)
	if err != nil {
		return pictures.Meta{}, err
	}
	picture, err := d.PictureByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return pictures.Meta{}, notFound()
	}
	if err != nil {
		return pictures.Meta{}, err
	}
	if picture.OwnerID == viewer.ID {
		return picture, nil
	}
	asked, err := d.PictureAskedOf(ctx, q.PictureAskedOfParams{
		PictureID: sql.NullString{String: id, Valid: true}, UserID: viewer.ID,
	})
	if err != nil {
		return pictures.Meta{}, err
	}
	if len(asked) == 0 {
		return pictures.Meta{}, notFound()
	}
	return picture, nil
}
