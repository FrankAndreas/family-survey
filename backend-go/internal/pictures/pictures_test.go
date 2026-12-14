package pictures_test

// Turning an upload into a stored picture (the processing cases of tests/test_pictures.py), with the samples
// tests/picture_samples.py builds, written once into testdata/ by make_samples.py. Outputs are compared by format and
// size (± 1 px), never by bytes or hashes: libvips does not write Pillow's bytes.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/image/bmp"
	"golang.org/x/image/webp"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/db"
	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
	"github.com/frankandreas/family-survey/backend-go/internal/pictures"
)

func TestMain(m *testing.M) {
	if err := pictures.Start(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func sample(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// chunks are the RIFF chunks of a WebP file: "VP8 "/"VP8L"/"VP8X", and "EXIF", "XMP ", "ICCP" for metadata.
func chunks(t *testing.T, data []byte) []string {
	t.Helper()
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		t.Fatalf("not a WebP file: % x", data[:min(len(data), 12)])
	}
	var out []string
	for rest := data[12:]; len(rest) >= 8; {
		size := int(binary.LittleEndian.Uint32(rest[4:8]))
		out = append(out, string(rest[:4]))
		rest = rest[min(len(rest), 8+size+size%2):]
	}
	return out
}

// webpSize is the size of a WebP file, which must be one (a single frame, no metadata).
func webpSize(t *testing.T, data []byte) (int, int) {
	t.Helper()
	for _, c := range chunks(t, data) {
		if c == "EXIF" || c == "XMP " || c == "ICCP" || c == "ANIM" {
			t.Errorf("the WebP holds a %q chunk", c)
		}
	}
	cfg, err := webp.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("not a readable WebP: %v", err)
	}
	return cfg.Width, cfg.Height
}

// near: a and b differ by at most a pixel (Pillow and libvips round sizes their own way).
func near(a, b int) bool { return a-b <= 1 && b-a <= 1 }

func refusal(t *testing.T, err error, status int, detail any) {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) || e.Status != status || !reflect.DeepEqual(e.Detail, detail) {
		t.Fatalf("err = %v, want %d %v", err, status, detail)
	}
}

func processed(t *testing.T, data []byte) pictures.Processed {
	t.Helper()
	p, err := pictures.Process(context.Background(), data)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	return p
}

func TestUploadIsStoredWebPShrunkUprightWithoutMetadata(t *testing.T) {
	p := processed(t, sample(t, "jpeg_3000x1000_orientation6_gps.jpg"))
	w, h := webpSize(t, p.Content)
	if max(w, h) > limits.PictureEdge {
		t.Errorf("%dx%d is larger than %d", w, h, limits.PictureEdge)
	}
	// Orientation 6: turned a quarter, so the wide photo stands upright (Pillow: 533x1600)
	if h <= w || !near(w, 533) || h != 1600 {
		t.Errorf("content %dx%d, want 533x1600 upright", w, h)
	}
	if p.Width != w || p.Height != h {
		t.Errorf("Processed says %dx%d, the WebP is %dx%d", p.Width, p.Height, w, h)
	}
	tw, th := webpSize(t, p.Thumb)
	if max(tw, th) > limits.ThumbEdge || th <= tw || !near(tw, 133) {
		t.Errorf("thumb %dx%d, want 133x400 upright", tw, th)
	}
}

func TestSizesAreKeptOrShrunkAsPillowDoes(t *testing.T) {
	for _, c := range []struct {
		name                 string
		w, h, thumbW, thumbH int
	}{
		{"jpeg.jpg", 300, 200, 300, 200},
		{"png.png", 300, 200, 300, 200},
		{"jpeg_800x600.jpg", 800, 600, 400, 300},
		{"jpeg_2000x1500.jpg", 1600, 1200, 400, 300},
	} {
		p := processed(t, sample(t, c.name))
		w, h := webpSize(t, p.Content)
		tw, th := webpSize(t, p.Thumb)
		if !near(w, c.w) || !near(h, c.h) || !near(tw, c.thumbW) || !near(th, c.thumbH) {
			t.Errorf("%s: %dx%d, thumb %dx%d; Pillow %dx%d, %dx%d", c.name, w, h, tw, th, c.w, c.h, c.thumbW, c.thumbH)
		}
	}
}

func TestHeicIsAccepted(t *testing.T) {
	p := processed(t, sample(t, "heic.heic"))
	if w, h := webpSize(t, p.Content); !near(w, 300) || !near(h, 200) {
		t.Errorf("HEIC stored as %dx%d", w, h)
	}
}

func TestWebPIsAccepted(t *testing.T) {
	stored := processed(t, sample(t, "png.png"))
	if w, h := webpSize(t, processed(t, stored.Content).Content); w != 300 || h != 200 {
		t.Errorf("WebP stored as %dx%d", w, h)
	}
}

func TestGifKeepsItsFirstFrame(t *testing.T) {
	p := processed(t, sample(t, "gif_two_frames.gif"))
	webpSize(t, p.Content) // one frame: no ANIM chunk
	img, err := webp.Decode(bytes.NewReader(p.Content))
	if err != nil {
		t.Fatal(err)
	}
	r, _, b, _ := img.At(img.Bounds().Dx()/2, img.Bounds().Dy()/2).RGBA()
	if r>>8 <= 200 || b>>8 >= 60 {
		t.Errorf("middle pixel r=%d b=%d, want the red first frame", r>>8, b>>8)
	}
}

func TestTheSamePictureProcessesToTheSameHash(t *testing.T) {
	data := sample(t, "jpeg.jpg")
	first, second := processed(t, data), processed(t, data)
	if first.SHA256 != second.SHA256 || len(first.SHA256) != 64 {
		t.Errorf("hashes %q and %q", first.SHA256, second.SHA256)
	}
	if other := processed(t, sample(t, "png.png")); other.SHA256 == first.SHA256 {
		t.Error("two pictures with one hash")
	}
}

func unreadable(t *testing.T, data []byte) {
	t.Helper()
	_, err := pictures.Process(context.Background(), data)
	refusal(t, err, 422, "picture_unreadable")
}

func TestNotAnImageIsRefused(t *testing.T) {
	unreadable(t, []byte("<!doctype html><html><body>no picture</body></html>"))
	unreadable(t, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"></svg>`))
	unreadable(t, nil)
}

func TestFormatsPillowIsNotAskedForAreRefused(t *testing.T) {
	// Pillow opens a BMP, but pictures.py only asks for JPEG, PNG, WebP, GIF and HEIF
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 30, 20))
	img.Set(1, 1, color.RGBA{200, 60, 40, 255})
	if err := bmp.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	unreadable(t, buf.Bytes())
	// AVIF: libheif opens it as it opens HEIC
	unreadable(t, sample(t, "avif.avif"))
}

func TestTruncatedJpegIsRefused(t *testing.T) {
	data := sample(t, "jpeg_800x600.jpg")
	unreadable(t, data[:len(data)/2])
}

// Only truncation fails: a warning Pillow ignores (stray bytes before a JPEG marker) is no reason to refuse.
func TestAJpegWithStrayBytesIsAccepted(t *testing.T) {
	if w, h := webpSize(t, processed(t, sample(t, "jpeg_stray_bytes.jpg")).Content); w != 300 || h != 200 {
		t.Errorf("stored %dx%d", w, h)
	}
}

func TestDecompressionBombIsRefused(t *testing.T) {
	data := sample(t, "png_bomb.png")
	if len(data) >= limits.MaxUploadBytes {
		t.Fatalf("the bomb is %d bytes", len(data))
	}
	unreadable(t, data)
}

func TestPictureJustOverThePixelLimitIsRefused(t *testing.T) {
	// 9460 × 9460: just over Pillow's MAX_IMAGE_PIXELS, which pictures.py refuses
	unreadable(t, sample(t, "png_just_over_the_pixel_limit.png"))
}

// Parity exception (parity-exceptions.txt): Pillow trips over this JPEG's EXIF (a rational stored as text) while
// turning it, and pictures.py answers whatever fails there as unreadable. libvips reads it, so Go stores it upright.
// What matters is the same: no server error.
func TestPictureWithDamagedExifIsStoredUpright(t *testing.T) {
	p := processed(t, sample(t, "jpeg_broken_exif.jpg"))
	if w, h := webpSize(t, p.Content); w != 20 || h != 30 {
		t.Errorf("stored %dx%d, want 20x30 (turned by orientation 6)", w, h)
	}
}

func TestTooBigIsRefused(t *testing.T) {
	_, err := pictures.Process(context.Background(), make([]byte, limits.MaxUploadBytes+1))
	refusal(t, err, 413, map[string]any{"code": "picture_too_big", "max": limits.MaxUploadBytes})
}

func TestCleanLabel(t *testing.T) {
	for raw, want := range map[string]string{" Berge ": "Berge", "": "", strings.Repeat("ä", limits.MaxLabel): strings.Repeat("ä", limits.MaxLabel)} {
		if got, err := pictures.CleanLabel(raw); err != nil || got != want {
			t.Errorf("CleanLabel(%q) = %q, %v", raw, got, err)
		}
	}
	_, err := pictures.CleanLabel(strings.Repeat("x", limits.MaxLabel+1))
	refusal(t, err, 400, map[string]any{"code": "label_too_long", "max": limits.MaxLabel})
}

// The same picture stored by two requests at once: both looked and found nothing, and the second insert meets the
// first one's row. It answers the stored picture (test_same_picture_added_at_the_same_time_returns_the_one_stored_first).
func TestASecondInsertOfTheSamePictureAnswersTheOneStoredFirst(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open("sqlite:///" + filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.Setup(conn); err != nil {
		t.Fatal(err)
	}
	qs := q.New(conn)
	if err := qs.InsertUser(ctx, q.InsertUserParams{HubID: 1, Name: "Admin", NameKey: "admin", Role: "PARENT"}); err != nil {
		t.Fatal(err)
	}
	owner, err := qs.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	p := processed(t, sample(t, "jpeg.jpg"))
	first, err := pictures.Store(ctx, qs, owner, p, "strand", db.Time{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := pictures.InsertOrStored(ctx, qs, owner, p, "anderer", db.Time{})
	if err != nil {
		t.Fatalf("the second insert: %v", err)
	}
	if second.ID != first.ID || second.Label != "strand" {
		t.Errorf("second %s %q, want the first %s %q", second.ID, second.Label, first.ID, first.Label)
	}
	var n int
	if err := conn.QueryRow("SELECT count(*) FROM pictures").Scan(&n); err != nil || n != 1 {
		t.Errorf("%d pictures (%v)", n, err)
	}
}

// counted is a connection that counts the statements sent through it.
type counted struct {
	q.DBTX
	n int
}

func (c *counted) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	c.n++
	return c.DBTX.ExecContext(ctx, query, args...)
}

func (c *counted) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	c.n++
	return c.DBTX.QueryContext(ctx, query, args...)
}

func (c *counted) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	c.n++
	return c.DBTX.QueryRowContext(ctx, query, args...)
}

// Listing asks the database as often for 8 pictures, each in a survey, as for 2: the uses are counted in one query
// (test_listing_asks_the_database_the_same_number_of_times_for_many_pictures).
func TestListingAsksTheDatabaseTheSameNumberOfTimesForManyPictures(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open("sqlite:///" + filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.Setup(conn); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO users (id, hub_id, name, name_key, role, is_active, created_at) VALUES (1, 1, 'Admin', 'admin', 'PARENT', 1, '2026-10-30 12:00:00.000000')")
	add := func(n int) {
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
		sid := fmt.Sprintf("10000000-0000-4000-8000-%012d", n)
		exec("INSERT INTO pictures (id, owner_id, created_at, sha256, content, thumb, width, height) VALUES (?, 1, '2026-10-30 12:00:00.000000', ?, x'00', x'00', 1, 1)", id, id)
		exec("INSERT INTO surveys (id, author_id, title, kind, question, created_at) VALUES (?, 1, 'Bilder', 'pictures', '?', '2026-10-30 12:00:00.000000')", sid)
		exec("INSERT INTO items (id, survey_id) VALUES (?, ?)", n, sid)
		exec("INSERT INTO rounds (id, survey_id, number, opened_at) VALUES (?, ?, 1, '2026-10-30 12:00:00.000000')", n, sid)
		exec("INSERT INTO round_items (round_id, item_id, position, text, picture_a_id) VALUES (?, ?, 0, '', ?)", n, n, id)
	}
	statements := func() int {
		c := &counted{DBTX: conn}
		found, err := pictures.List(ctx, q.New(c), 1, nil, "")
		if err != nil || len(found) == 0 {
			t.Fatalf("%v %v", found, err)
		}
		for _, p := range found {
			if p.Uses != 1 {
				t.Errorf("%s used %d times", p.ID, p.Uses)
			}
		}
		return c.n
	}
	for n := range 2 {
		add(n + 1)
	}
	few := statements()
	for n := 2; n < 8; n++ {
		add(n + 1)
	}
	if many := statements(); many != few {
		t.Errorf("%d statements for 8 pictures, %d for 2", many, few)
	}
}

// One picture is decoded at a time: its copies and decode (in C, outside GOMEMLIMIT) are what bounds an upload's
// memory, and the NAS has little.
func TestOnePictureIsProcessedAtATime(t *testing.T) {
	var inside, most atomic.Int32
	defer pictures.WhileProcessing(func() {
		n := inside.Add(1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		time.Sleep(5 * time.Millisecond)
		inside.Add(-1)
	})()
	data := sample(t, "jpeg.jpg")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := pictures.Process(context.Background(), data); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if most.Load() != 1 {
		t.Fatalf("%d pictures processed at once", most.Load())
	}
}

// A request that gives up while waiting for the slot leaves the queue at once.
func TestACancelledWaiterLeavesTheQueue(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	defer pictures.WhileProcessing(func() {
		entered <- struct{}{}
		<-release
	})()
	data := sample(t, "jpeg.jpg")
	done := make(chan error, 1)
	go func() {
		_, err := pictures.Process(context.Background(), data)
		done <- err
	}()
	<-entered
	ctx, cancel := context.WithCancel(context.Background())
	waited := make(chan error, 1)
	go func() {
		_, err := pictures.Process(ctx, data)
		waited <- err
	}()
	cancel()
	select {
	case err := <-waited:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the cancelled waiter: %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the cancelled waiter still waits")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// After every picture, read or refused, the C memory libvips freed goes back to the system (malloc_trim), while the
// slot is still held so no other picture is being decoded meanwhile.
func TestFreedMemoryIsGivenBackAfterEachPicture(t *testing.T) {
	var calls, outside int
	defer pictures.AfterProcessing(func(held bool) {
		calls++
		if !held {
			outside++
		}
	})()
	if _, err := pictures.Process(context.Background(), sample(t, "jpeg.jpg")); err != nil {
		t.Fatal(err)
	}
	if _, err := pictures.Process(context.Background(), []byte("not a picture")); err == nil {
		t.Fatal("not a picture was read")
	}
	if calls != 2 || outside != 0 {
		t.Errorf("%d calls, %d outside the slot", calls, outside)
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

// Memory is the project's purpose: finding a picture again (the same upload twice, an edit, a delete) never reads its
// two WebP blobs.
func TestFindingAPictureAgainLoadsNoBlobs(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open("sqlite:///" + filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.Setup(conn); err != nil {
		t.Fatal(err)
	}
	qs := q.New(conn)
	if err := qs.InsertUser(ctx, q.InsertUserParams{HubID: 1, Name: "Admin", NameKey: "admin", Role: "PARENT"}); err != nil {
		t.Fatal(err)
	}
	owner, err := qs.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	p := processed(t, sample(t, "jpeg.jpg"))
	first, err := pictures.Store(ctx, qs, owner, p, "strand", db.Time{})
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorded{DBTX: conn}
	again, err := pictures.Store(ctx, q.New(rec), owner, p, "other", db.Time{})
	if err != nil || again.ID != first.ID {
		t.Fatalf("the same upload again: %v, %v", again.ID, err)
	}
	own, err := pictures.Own(ctx, q.New(rec), first.ID, owner)
	if err != nil || own.ID != first.ID {
		t.Fatalf("own: %v, %v", own.ID, err)
	}
	if len(rec.sql) != 2 {
		t.Fatalf("%d statements: %v", len(rec.sql), rec.sql)
	}
	for _, statement := range rec.sql {
		if strings.Contains(statement, "content") || strings.Contains(statement, "thumb") {
			t.Errorf("a statement reads the blobs: %s", statement)
		}
	}
}
