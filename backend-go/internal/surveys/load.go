package surveys

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/frankandreas/family-survey/backend-go/internal/db"
	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
)

// DB is one request's transaction, as Python's Session is: the queries on it and the clock. The functions write but
// never commit: the route owns the transaction, so a refusal leaves nothing behind. The database has one connection,
// so nothing else may use it while a DB is open.
type DB struct {
	*q.Queries
	tx  *sql.Tx
	now func() time.Time
}

// Begin starts a transaction; now is the clock (nil: the real one).
func Begin(ctx context.Context, conn *sql.DB, now func() time.Time) (*DB, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("surveys: %w", err)
	}
	if now == nil {
		now = time.Now
	}
	return &DB{Queries: q.New(tx), tx: tx, now: now}, nil
}

func (d *DB) Commit() error   { return d.tx.Commit() }
func (d *DB) Rollback() error { return d.tx.Rollback() }

// utcnow is the current moment as the database holds it: naive UTC, to the microsecond (timeutil.utcnow).
func (d *DB) utcnow() db.Time { return db.Time{Time: d.now().UTC().Truncate(time.Microsecond)} }

// UTCNow is the transaction's clock for rules outside this package (the picture collection's).
func (d *DB) UTCNow() db.Time { return d.utcnow() }

func nullTime(t db.Time) db.NullTime { return db.NullTime{V: t, Valid: true} }

// Survey is a survey with everything a rule or a view reads: its rounds (by number) and the people they name.
type Survey struct {
	q.Survey
	Author q.User
	Rounds []*Round
	users  map[int64]q.User
}

// Round is one round with its entries (by position), participants (by user id), submissions, answers and sections.
type Round struct {
	q.Round
	Items        []q.RoundItem
	Participants []Participant
	Submissions  []q.Submission
	Answers      []q.Answer
	Sections     []q.RoundSection
}

// Participant is one asked in a round, with their row (active or not).
type Participant struct {
	UserID int64
	User   q.User
}

// User is the row of a person the survey names (its author, a participant or one who submitted).
func (s *Survey) User(id int64) q.User { return s.users[id] }

// CurrentRound is the last round (current_round).
func (s *Survey) CurrentRound() *Round { return s.Rounds[len(s.Rounds)-1] }

// IsDraft: not sent yet, its only round has no opening date (and no participants).
func (s *Survey) IsDraft() bool { return !s.Rounds[0].OpenedAt.Valid }

// Load reads the survey with the id as the database holds it; nil when there is none.
func Load(ctx context.Context, d *DB, id string) (*Survey, error) {
	row, err := d.SurveyByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return load(ctx, d, row)
}

// All reads every survey, in the order the database keeps them (Python's db.query(Survey) without ORDER BY).
func All(ctx context.Context, d *DB) ([]*Survey, error) {
	rows, err := d.AllSurveys(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*Survey, 0, len(rows))
	for _, row := range rows {
		s, err := load(ctx, d, row)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func load(ctx context.Context, d *DB, row q.Survey) (*Survey, error) {
	s := &Survey{Survey: row, users: map[int64]q.User{}}
	if err := s.addUser(ctx, d, row.AuthorID); err != nil {
		return nil, err
	}
	s.Author = s.users[row.AuthorID]
	rounds, err := d.RoundsOf(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	if len(rounds) == 0 {
		return nil, fmt.Errorf("surveys: survey %s has no round", row.ID)
	}
	for _, r := range rounds {
		rnd := &Round{Round: r}
		if rnd.Items, err = d.RoundItemsOf(ctx, r.ID); err != nil {
			return nil, err
		}
		participants, err := d.ParticipantsOf(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		for _, p := range participants {
			if err := s.addUser(ctx, d, p.UserID); err != nil {
				return nil, err
			}
			rnd.Participants = append(rnd.Participants, Participant{UserID: p.UserID, User: s.users[p.UserID]})
		}
		if rnd.Submissions, err = d.SubmissionsOf(ctx, r.ID); err != nil {
			return nil, err
		}
		for _, sub := range rnd.Submissions {
			if err := s.addUser(ctx, d, sub.UserID); err != nil {
				return nil, err
			}
		}
		if rnd.Answers, err = d.AnswersOf(ctx, r.ID); err != nil {
			return nil, err
		}
		if rnd.Sections, err = d.SectionsOf(ctx, r.ID); err != nil {
			return nil, err
		}
		s.Rounds = append(s.Rounds, rnd)
	}
	return s, nil
}

func (s *Survey) addUser(ctx context.Context, d *DB, id int64) error {
	if _, ok := s.users[id]; ok {
		return nil
	}
	u, err := d.UserByID(ctx, id)
	if err != nil {
		return fmt.Errorf("surveys: user %d: %w", id, err)
	}
	s.users[id] = u
	return nil
}

// reloaded is the survey as the transaction now holds it, after a change.
func reloaded(ctx context.Context, d *DB, id string) (*Survey, error) {
	s, err := Load(ctx, d, id)
	if err == nil && s == nil {
		err = fmt.Errorf("surveys: survey %s is gone", id)
	}
	return s, err
}
