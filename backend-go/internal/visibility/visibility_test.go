package visibility_test

// Who sees a picture (pictures.py visible): its owner always, a participant of an open round that uses it, nobody
// else. The picture routes' own tests come with them; this holds the rule against rows written directly.

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
	"github.com/frankandreas/family-survey/backend-go/internal/auth"
	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/surveys"
	"github.com/frankandreas/family-survey/backend-go/internal/visibility"
)

var ctx = context.Background()

const (
	shown   = "0b9c3c1e-6d1a-4c55-9a43-6f1f2a3b4c5d"
	other   = "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f"
	private = "2d3e4f5a-6b7c-4d8e-9fa0-1b2c3d4e5f60"
)

func addPicture(t *testing.T, w *apitest.World, id string, owner int64) {
	t.Helper()
	if _, err := w.DB.Exec(`INSERT INTO pictures (id, owner_id, created_at, sha256, content, thumb, width, height)
		VALUES (?, ?, '2026-10-30 12:00:00.000000', ?, x'00', x'00', 1, 1)`, id, owner, id); err != nil {
		t.Fatal(err)
	}
}

func viewer(t *testing.T, w *apitest.World, name string) auth.Viewer {
	t.Helper()
	u, err := q.New(w.DB).UserByID(ctx, w.ID[name])
	if err != nil {
		t.Fatal(err)
	}
	return auth.Viewer{User: u}
}

func sees(t *testing.T, w *apitest.World, name, picture string) bool {
	t.Helper()
	v := viewer(t, w, name)
	d, err := surveys.Begin(ctx, w.DB, w.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Rollback()
	p, err := visibility.CanSeePicture(ctx, d, picture, v)
	if err == nil {
		if p.ID != picture {
			t.Fatalf("picture %s for %s", p.ID, picture)
		}
		return true
	}
	if e, ok := err.(*apierr.Error); !ok || e.Status != http.StatusNotFound || e.Error() != "not_found" {
		t.Fatalf("%s, %s: %v", name, picture, err)
	}
	return false
}

func TestCanSeePicture(t *testing.T) {
	w := apitest.NewFamily(t)
	for _, id := range []string{shown, other, private} {
		addPicture(t, w, id, w.ID[apitest.Admin])
	}
	sid := w.Create(apitest.Survey{})
	if _, err := w.DB.Exec(`INSERT INTO items (survey_id) VALUES (?)`, sid); err != nil {
		t.Fatal(err)
	}
	if _, err := w.DB.Exec(`INSERT INTO round_items (round_id, item_id, position, text, picture_a_id, picture_b_id)
		SELECT r.id, (SELECT max(id) FROM items), 9, 'pair', ?, ? FROM rounds r WHERE r.survey_id = ?`, shown, other, sid); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		who, picture string
		want         bool
	}{
		{apitest.Admin, shown, true}, {apitest.Admin, private, true},
		{"Lena", shown, true}, {"Lena", other, true}, {"Lena", private, false},
		{"Tim", shown, false},
		{"Lena", "not-a-uuid", false}, {"Lena", "3e4f5a6b-7c8d-4e9f-a0b1-2c3d4e5f6071", false},
	} {
		if got := sees(t, w, c.who, c.picture); got != c.want {
			t.Errorf("%s sees %s: %v, want %v", c.who, c.picture, got, c.want)
		}
	}
	w.Call(apitest.Admin, http.MethodPost, "/api/surveys/"+sid+"/round/close", nil)
	if sees(t, w, "Lena", shown) || !sees(t, w, apitest.Admin, shown) {
		t.Error("a closed round still shows the picture to its participant, or hides it from its owner")
	}
}

// A thumbnail request must not hold the full picture: seeing a picture reads no blobs at all (the route fetches the
// one it serves).
func TestCanSeePictureLoadsNoBlobs(t *testing.T) {
	w := apitest.NewFamily(t)
	addPicture(t, w, shown, w.ID[apitest.Admin])
	// Not inside a transaction: it holds the database's one connection, and the recorder goes through it
	rec := &recorded{DBTX: w.DB}
	d := &surveys.DB{Queries: q.New(rec)}
	if _, err := visibility.CanSeePicture(ctx, d, shown, viewer(t, w, apitest.Admin)); err != nil {
		t.Fatal(err)
	}
	if len(rec.sql) == 0 {
		t.Fatal("no statement recorded")
	}
	for _, statement := range rec.sql {
		if strings.Contains(statement, "content") || strings.Contains(statement, "thumb") {
			t.Errorf("a statement reads the blobs: %s", statement)
		}
	}
}

// recorded is a connection that keeps the statements sent through it.
type recorded struct {
	q.DBTX
	sql []string
}

func (r *recorded) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	r.sql = append(r.sql, query)
	return r.DBTX.ExecContext(ctx, query, args...)
}

func (r *recorded) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	r.sql = append(r.sql, query)
	return r.DBTX.QueryContext(ctx, query, args...)
}

func (r *recorded) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	r.sql = append(r.sql, query)
	return r.DBTX.QueryRowContext(ctx, query, args...)
}
