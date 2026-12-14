package api_test

// The picture collection through HTTP: upload, processing, categories, privacy of the bytes (port of
// tests/test_pictures.py). The processing itself is tested in package pictures; here the same samples go through the
// route. Invented people, generated pictures.

import (
	"bytes"
	"database/sql"
	"fmt"
	"image/color"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/image/webp"

	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
	"github.com/frankandreas/family-survey/backend-go/internal/ids"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
)

func sample(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "pictures", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// jpegOf is picture_samples.jpeg(color=c): 300 × 200 in one colour.
func jpegOf(c color.RGBA) []byte { return apitest.JPEG(300, 200, c) }

func rgb(r, g, b int) color.RGBA { return color.RGBA{uint8(r), uint8(g), uint8(b), 255} }

// added uploads and returns the picture as the API answers it (201).
func added(t *testing.T, w *apitest.World, who, name string, data []byte, fields map[string]string) map[string]any {
	t.Helper()
	if data == nil {
		data = jpegOf(apitest.Red)
	}
	r := w.Upload(who, name, data, fields)
	mustStatus(t, r, 201, nil)
	return r.JSON()
}

type storedPicture struct {
	Content, Thumb []byte
	Width, Height  int
}

// stored is the picture's row; ok false when there is none.
func stored(t *testing.T, w *apitest.World, id string) (storedPicture, bool) {
	t.Helper()
	var p storedPicture
	err := w.DB.QueryRow("SELECT content, thumb, width, height FROM pictures WHERE id = ?", id).Scan(&p.Content, &p.Thumb, &p.Width, &p.Height)
	if err == sql.ErrNoRows {
		return p, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return p, true
}

func webpSize(t *testing.T, data []byte) (int, int) {
	t.Helper()
	cfg, err := webp.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("not a WebP: %v", err)
	}
	return cfg.Width, cfg.Height
}

func patchPicture(w *apitest.World, pid, who string, body map[string]any) *apitest.Response {
	return w.Call(who, http.MethodPatch, "/api/pictures/"+pid, body)
}

func listed(t *testing.T, w *apitest.World, who string, params url.Values) []map[string]any {
	t.Helper()
	r := w.Call(who, http.MethodGet, "/api/pictures?"+params.Encode(), nil)
	mustStatus(t, r, 200, nil)
	return r.List()
}

func labelsOf(pictures []map[string]any) []string {
	out := []string{}
	for _, p := range pictures {
		out = append(out, p["label"].(string))
	}
	return out
}

// inSurvey is a picture survey whose open (or closed) round uses the picture, written straight into the database
// (test_pictures.in_survey); it returns the round's id.
func inSurvey(t *testing.T, w *apitest.World, pid string, closed bool, participants ...string) int64 {
	t.Helper()
	if participants == nil {
		participants = []string{"Lena"}
	}
	sid := ids.New()
	now := "2026-10-30 12:00:00.000000"
	var closedAt any
	if closed {
		closedAt = now
	}
	exec := func(query string, args ...any) sql.Result {
		r, err := w.DB.Exec(query, args...)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	exec("INSERT INTO surveys (id, author_id, title, kind, question, created_at) VALUES (?, ?, 'Bilder', 'pictures', '?', ?)", sid, w.ID[admin], now)
	item, _ := exec("INSERT INTO items (survey_id) VALUES (?)", sid).LastInsertId()
	rnd, _ := exec("INSERT INTO rounds (survey_id, number, opened_at, closed_at) VALUES (?, 1, ?, ?)", sid, now, closedAt).LastInsertId()
	exec("INSERT INTO round_items (round_id, item_id, position, text, picture_a_id) VALUES (?, ?, 1, '', ?)", rnd, item, pid)
	for _, n := range participants {
		exec("INSERT INTO round_participants (round_id, user_id) VALUES (?, ?)", rnd, w.ID[n])
	}
	return rnd
}

func pictureStatus(w *apitest.World, who, pid string, thumb bool) int {
	path := "/api/pictures/" + pid
	if thumb {
		path += "?size=thumb"
	}
	r := w.Call(who, http.MethodGet, path, nil)
	if r.Status == 404 && r.Detail() != "not_found" {
		return -1
	}
	return r.Status
}

// Processing

func TestUploadStoresWebPShrunkUprightWithoutMetadata(t *testing.T) {
	w := apitest.NewFamily(t)
	out := added(t, w, admin, "bild.jpg", sample(t, "jpeg_3000x1000_orientation6_gps.jpg"), nil)
	p, _ := stored(t, w, out["id"].(string))
	width, height := webpSize(t, p.Content)
	if max(width, height) > limits.PictureEdge || height <= width {
		t.Errorf("stored %dx%d", width, height)
	}
	if out["width"] != float64(width) || out["height"] != float64(height) || p.Width != width || p.Height != height {
		t.Errorf("answered %vx%v, stored %dx%d, the WebP is %dx%d", out["width"], out["height"], p.Width, p.Height, width, height)
	}
	for _, chunk := range []string{"EXIF", "XMP ", "ICCP"} {
		if bytes.Contains(p.Content, []byte(chunk)) {
			t.Errorf("the WebP holds %q", chunk)
		}
	}
	if tw, th := webpSize(t, p.Thumb); max(tw, th) > limits.ThumbEdge || th <= tw {
		t.Errorf("thumb %dx%d", tw, th)
	}
}

func TestHeicIsAccepted(t *testing.T) {
	w := apitest.NewFamily(t)
	out := added(t, w, admin, "IMG_0001.HEIC", sample(t, "heic.heic"), nil)
	p, _ := stored(t, w, out["id"].(string))
	webpSize(t, p.Content)
	if out["label"] != "IMG_0001" {
		t.Errorf("label %v", out["label"])
	}
}

func TestGifKeepsFirstFrame(t *testing.T) {
	w := apitest.NewFamily(t)
	out := added(t, w, admin, "anim.gif", sample(t, "gif_two_frames.gif"), nil)
	p, _ := stored(t, w, out["id"].(string))
	img, err := webp.Decode(bytes.NewReader(p.Content))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(p.Content, []byte("ANIM")) {
		t.Error("stored animated")
	}
	r, _, b, _ := img.At(img.Bounds().Dx()/2, img.Bounds().Dy()/2).RGBA()
	if r>>8 <= 200 || b>>8 >= 60 {
		t.Errorf("middle r=%d b=%d", r>>8, b>>8)
	}
}

func TestSamePictureTwiceReturnsTheSameRecord(t *testing.T) {
	w := apitest.NewFamily(t)
	data := jpegOf(apitest.Red)
	first := added(t, w, admin, "strand.jpg", data, nil)
	second := added(t, w, admin, "anderer.jpg", data, nil)
	if second["id"] != first["id"] || second["label"] != "strand" {
		t.Errorf("second %v, first %v", second, first)
	}
	if n := count(t, w, "pictures"); n != 1 {
		t.Errorf("%d pictures", n)
	}
}

func TestSamePictureOfTwoPeopleIsTwoRecords(t *testing.T) {
	w := apitest.NewFamily(t)
	data := jpegOf(apitest.Red)
	if added(t, w, admin, "bild.jpg", data, nil)["id"] == added(t, w, "Lena", "bild.jpg", data, nil)["id"] {
		t.Error("one record for two people")
	}
}

func TestUnreadableUploadsAreRefused(t *testing.T) {
	w := apitest.NewFamily(t)
	truncated := sample(t, "jpeg_800x600.jpg")
	for _, c := range []struct {
		name string
		data []byte
	}{
		{"not an image", []byte("<!doctype html><html><body>no picture</body></html>")},
		{"truncated", truncated[:len(truncated)/2]},
		{"decompression bomb", sample(t, "png_bomb.png")},
		{"just over the pixel limit", sample(t, "png_just_over_the_pixel_limit.png")},
	} {
		if r := w.Upload(admin, "bild.jpg", c.data, nil); r.Status != 422 || r.Detail() != "picture_unreadable" {
			t.Errorf("%s: %d %s", c.name, r.Status, r.Body)
		}
	}
	if n := count(t, w, "pictures"); n != 0 {
		t.Errorf("%d pictures", n)
	}
}

// Parity exception (parity-exceptions.txt): Python refuses this JPEG because Pillow trips over its EXIF; libvips reads
// it. Either way no server error.
func TestPictureWithDamagedExifIsNoServerError(t *testing.T) {
	w := apitest.NewFamily(t)
	out := added(t, w, admin, "bild.jpg", sample(t, "jpeg_broken_exif.jpg"), nil)
	if out["width"] != 20.0 || out["height"] != 30.0 {
		t.Errorf("stored %vx%v", out["width"], out["height"])
	}
}

func TestTooBigIsRefused(t *testing.T) {
	w := apitest.NewFamily(t)
	r := w.Upload(admin, "bild.jpg", make([]byte, limits.MaxUploadBytes+1), nil)
	want := map[string]any{"code": "picture_too_big", "max": float64(limits.MaxUploadBytes)}
	if r.Status != 413 || !reflect.DeepEqual(r.Detail(), want) {
		t.Errorf("%d %s", r.Status, r.Body)
	}
	if n := count(t, w, "pictures"); n != 0 {
		t.Errorf("%d pictures", n)
	}
}

func TestFileNameBecomesTheLabel(t *testing.T) {
	w := apitest.NewFamily(t)
	if l := added(t, w, admin, "strand.jpg", nil, nil)["label"]; l != "strand" {
		t.Errorf("label %v", l)
	}
	long := strings.Repeat("x", 60) + ".jpg"
	if l := added(t, w, admin, long, sample(t, "png.png"), nil)["label"]; l != strings.Repeat("x", limits.MaxLabel) {
		t.Errorf("label %v", l)
	}
}

func TestGivenLabelWinsOverTheFileName(t *testing.T) {
	w := apitest.NewFamily(t)
	if l := added(t, w, admin, "IMG_0001.jpg", nil, map[string]string{"label": " Berge "})["label"]; l != "Berge" {
		t.Errorf("label %v", l)
	}
}

// A pasted picture: its file name ("image.png") is no label.
func TestEmptyLabelStaysEmpty(t *testing.T) {
	w := apitest.NewFamily(t)
	if l := added(t, w, admin, "image.png", nil, map[string]string{"label": ""})["label"]; l != "" {
		t.Errorf("label %v", l)
	}
}

func TestGivenLabelTooLong(t *testing.T) {
	w := apitest.NewFamily(t)
	r := w.Upload(admin, "bild.jpg", jpegOf(apitest.Red), map[string]string{"label": strings.Repeat("x", limits.MaxLabel+1)})
	if r.Status != 400 || !reflect.DeepEqual(r.Detail(), map[string]any{"code": "label_too_long", "max": float64(limits.MaxLabel)}) {
		t.Errorf("%d %s", r.Status, r.Body)
	}
}

// A label that is too long is refused before the picture is looked at (pictures.add: the label first).
func TestTheLabelIsCheckedBeforeThePicture(t *testing.T) {
	w := apitest.NewFamily(t)
	r := w.Upload(admin, "bild.jpg", []byte("no picture"), map[string]string{"label": strings.Repeat("x", limits.MaxLabel+1)})
	refusal(t, r, 400, "label_too_long")
}

func TestAnUploadWithoutAFileIs422(t *testing.T) {
	w := apitest.NewFamily(t)
	r := w.Call(admin, http.MethodPost, "/api/pictures", map[string]any{"file": "x"})
	if r.Status != 422 {
		t.Errorf("%d %s", r.Status, r.Body)
	}
}

// Categories and labels

func TestCategoryJoinsExistingSpelling(t *testing.T) {
	w := apitest.NewFamily(t)
	a := added(t, w, admin, "bild.jpg", jpegOf(rgb(1, 2, 3)), nil)["id"].(string)
	b := added(t, w, admin, "bild.jpg", jpegOf(rgb(200, 200, 3)), nil)["id"].(string)
	if c := patchPicture(w, a, admin, map[string]any{"category": "Ferien"}).JSON()["category"]; c != "Ferien" {
		t.Errorf("a: %v", c)
	}
	if c := patchPicture(w, b, admin, map[string]any{"category": " ferien "}).JSON()["category"]; c != "Ferien" {
		t.Errorf("b: %v", c)
	}
	// Another person's spelling is theirs
	c := added(t, w, "Lena", "bild.jpg", nil, nil)["id"].(string)
	if got := patchPicture(w, c, "Lena", map[string]any{"category": "FERIEN"}).JSON()["category"]; got != "FERIEN" {
		t.Errorf("Lena's: %v", got)
	}
}

func TestRecasingTheOnlyPictureOfACategoryTakesTheNewSpelling(t *testing.T) {
	w := apitest.NewFamily(t)
	a := added(t, w, admin, "bild.jpg", jpegOf(rgb(1, 2, 3)), nil)["id"].(string)
	patchPicture(w, a, admin, map[string]any{"category": "ferien"})
	if c := patchPicture(w, a, admin, map[string]any{"category": "Ferien"}).JSON()["category"]; c != "Ferien" {
		t.Errorf("category %v", c)
	}
}

func TestRecasingOneOfTwoPicturesKeepsTheFirstSpelling(t *testing.T) {
	w := apitest.NewFamily(t)
	a := added(t, w, admin, "bild.jpg", jpegOf(rgb(1, 2, 3)), nil)["id"].(string)
	b := added(t, w, admin, "bild.jpg", jpegOf(rgb(200, 200, 3)), nil)["id"].(string)
	patchPicture(w, a, admin, map[string]any{"category": "ferien"})
	patchPicture(w, b, admin, map[string]any{"category": "ferien"})
	if c := patchPicture(w, b, admin, map[string]any{"category": "Ferien"}).JSON()["category"]; c != "ferien" {
		t.Errorf("category %v", c)
	}
}

func TestCategoryTooLong(t *testing.T) {
	w := apitest.NewFamily(t)
	pid := added(t, w, admin, "bild.jpg", nil, nil)["id"].(string)
	r := patchPicture(w, pid, admin, map[string]any{"category": strings.Repeat("x", limits.MaxCategory+1)})
	if r.Status != 400 || !reflect.DeepEqual(r.Detail(), map[string]any{"code": "category_too_long", "max": float64(limits.MaxCategory)}) {
		t.Errorf("%d %s", r.Status, r.Body)
	}
	mustStatus(t, patchPicture(w, pid, admin, map[string]any{"category": strings.Repeat("x", limits.MaxCategory)}), 200, nil)
}

func TestPatchLabelAndEmptyCategory(t *testing.T) {
	w := apitest.NewFamily(t)
	pid := added(t, w, admin, "bild.jpg", nil, nil)["id"].(string)
	patchPicture(w, pid, admin, map[string]any{"category": "Ferien"})
	out := patchPicture(w, pid, admin, map[string]any{"label": " Strand "}).JSON()
	if out["label"] != "Strand" || out["category"] != "Ferien" {
		t.Errorf("%v", out)
	}
	if c := patchPicture(w, pid, admin, map[string]any{"category": "  "}).JSON()["category"]; c != "" {
		t.Errorf("category %v", c)
	}
	refusal(t, patchPicture(w, pid, admin, map[string]any{"label": strings.Repeat("x", limits.MaxLabel+1)}), 400, "label_too_long")
	// null: unchanged
	if out := patchPicture(w, pid, admin, map[string]any{"label": nil, "category": nil}).JSON(); out["label"] != "Strand" || out["category"] != "" {
		t.Errorf("%v", out)
	}
}

func TestListFiltersByCategoryAndLabelSearchNewestFirst(t *testing.T) {
	w := apitest.NewFamily(t)
	var ids []string
	entries := [][2]string{{"Strand", "Ferien"}, {"Berge", "Ferien"}, {"Strandbar", ""}, {"Zoo", "Tiere"}}
	for n, e := range entries {
		w.SetNow(time.Date(2026, 10, 30, 12, n, 0, 0, time.UTC))
		pid := added(t, w, admin, e[0]+".jpg", jpegOf(rgb(n*50, 10, 10)), nil)["id"].(string)
		if e[1] != "" {
			patchPicture(w, pid, admin, map[string]any{"category": e[1]})
		}
		ids = append(ids, pid)
	}
	all := listed(t, w, admin, nil)
	got := []string{}
	for _, p := range all {
		got = append(got, p["id"].(string))
	}
	want := slices.Clone(ids)
	slices.Reverse(want)
	if !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
	for _, c := range []struct {
		params url.Values
		want   []string
	}{
		{url.Values{"category": {"Ferien"}}, []string{"Berge", "Strand"}},
		{url.Values{"category": {""}}, []string{"Strandbar"}},
		{url.Values{"q": {"STRAND"}}, []string{"Strandbar", "Strand"}},
		{url.Values{"q": {"strand"}, "category": {"Ferien"}}, []string{"Strand"}},
		// FastAPI takes the last of repeated values
		{url.Values{"category": {"Tiere", "Ferien"}}, []string{"Berge", "Strand"}},
		{url.Values{"category": {" Ferien "}}, []string{"Berge", "Strand"}},
		{url.Values{"q": {""}}, []string{"Zoo", "Strandbar", "Berge", "Strand"}},
	} {
		if got := labelsOf(listed(t, w, admin, c.params)); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.params, got, c.want)
		}
	}
	first := all[len(all)-1]
	keys := slices.Sorted(func(yield func(string) bool) {
		for k := range first {
			if !yield(k) {
				return
			}
		}
	})
	if !slices.Equal(keys, []string{"category", "height", "id", "label", "uses", "width"}) || first["uses"] != 0.0 {
		t.Errorf("%v", first)
	}
}

func TestCategoriesWithCounts(t *testing.T) {
	w := apitest.NewFamily(t)
	for n, c := range []string{"Ferien", "tiere", "Ferien", "", ""} {
		pid := added(t, w, admin, "bild.jpg", jpegOf(rgb(n*40, 0, 0)), nil)["id"].(string)
		if c != "" {
			patchPicture(w, pid, admin, map[string]any{"category": c})
		}
	}
	r := w.Call(admin, http.MethodGet, "/api/pictures/categories", nil)
	mustStatus(t, r, 200, nil)
	want := map[string]any{
		"categories":    []any{map[string]any{"name": "Ferien", "count": 2.0}, map[string]any{"name": "tiere", "count": 1.0}},
		"uncategorised": 2.0,
	}
	if got := r.JSON(); !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
	if got := w.Call("Lena", http.MethodGet, "/api/pictures/categories", nil).JSON(); !reflect.DeepEqual(got, map[string]any{"categories": []any{}, "uncategorised": 0.0}) {
		t.Errorf("Lena's: %v", got)
	}
}

func TestUsageCountsBytes(t *testing.T) {
	w := apitest.NewFamily(t)
	if got := w.Call(admin, http.MethodGet, "/api/pictures/usage", nil).JSON(); !reflect.DeepEqual(got, map[string]any{"count": 0.0, "bytes": 0.0}) {
		t.Errorf("%v", got)
	}
	expected := 0
	for n := range 2 {
		p, _ := stored(t, w, added(t, w, admin, "bild.jpg", jpegOf(rgb(n*90, 0, 0)), nil)["id"].(string))
		expected += len(p.Content) + len(p.Thumb)
	}
	added(t, w, "Lena", "bild.jpg", nil, nil)
	want := map[string]any{"count": 2.0, "bytes": float64(expected)}
	if got := w.Call(admin, http.MethodGet, "/api/pictures/usage", nil).JSON(); !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// Who sees what

func TestCollectionIsPrivate(t *testing.T) {
	w := apitest.NewFamily(t)
	pid := added(t, w, admin, "bild.jpg", nil, nil)["id"].(string)
	if l := listed(t, w, "Lena", nil); len(l) != 0 {
		t.Errorf("Lena lists %v", l)
	}
	mustStatus(t, w.Call("Lena", http.MethodGet, "/api/pictures/"+pid, nil), 404, "not_found")
	mustStatus(t, w.Call("Lena", http.MethodGet, "/api/pictures/"+pid+"?size=thumb", nil), 404, "not_found")
	mustStatus(t, patchPicture(w, pid, "Lena", map[string]any{"label": "meins"}), 404, "not_found")
	mustStatus(t, w.Call("Lena", http.MethodDelete, "/api/pictures/"+pid, nil), 404, "not_found")
	if l := listed(t, w, admin, nil)[0]["label"]; l != "bild" {
		t.Errorf("label %v", l)
	}
}

// Review focus 1: a stranger finds none of another's pictures, through every picture route.
func TestAStrangerFindsNoneOfAnothersPictures(t *testing.T) {
	w := apitest.NewFamily(t)
	data := jpegOf(apitest.Red)
	pid := added(t, w, admin, "bild.jpg", data, nil)["id"].(string)
	patchPicture(w, pid, admin, map[string]any{"category": "Ferien"})
	w.CreatePictures(apitest.PictureSurvey{Pairs: []map[string]any{apitest.Pair(pid, w.Picture(admin, rgb(1, 99, 7)))}})
	t.Run("GET /api/pictures/{id}", func(t *testing.T) {
		mustStatus(t, w.Call("Tim", http.MethodGet, "/api/pictures/"+pid, nil), 404, "not_found")
	})
	t.Run("GET /api/pictures/{id}?size=thumb", func(t *testing.T) {
		mustStatus(t, w.Call("Tim", http.MethodGet, "/api/pictures/"+pid+"?size=thumb", nil), 404, "not_found")
	})
	t.Run("PATCH /api/pictures/{id}", func(t *testing.T) {
		mustStatus(t, patchPicture(w, pid, "Tim", map[string]any{"label": "x"}), 404, "not_found")
	})
	t.Run("DELETE /api/pictures/{id}", func(t *testing.T) {
		mustStatus(t, w.Call("Tim", http.MethodDelete, "/api/pictures/"+pid, nil), 404, "not_found")
	})
	t.Run("GET /api/pictures", func(t *testing.T) {
		if l := listed(t, w, "Tim", nil); len(l) != 0 {
			t.Errorf("%v", l)
		}
		if l := listed(t, w, "Tim", url.Values{"category": {"Ferien"}}); len(l) != 0 {
			t.Errorf("%v", l)
		}
	})
	t.Run("GET /api/pictures/categories", func(t *testing.T) {
		if got := w.Call("Tim", http.MethodGet, "/api/pictures/categories", nil).JSON(); !reflect.DeepEqual(got, map[string]any{"categories": []any{}, "uncategorised": 0.0}) {
			t.Errorf("%v", got)
		}
	})
	t.Run("GET /api/pictures/usage", func(t *testing.T) {
		if got := w.Call("Tim", http.MethodGet, "/api/pictures/usage", nil).JSON(); !reflect.DeepEqual(got, map[string]any{"count": 0.0, "bytes": 0.0}) {
			t.Errorf("%v", got)
		}
	})
	t.Run("POST /api/pictures", func(t *testing.T) {
		// The same bytes are a picture of their own, not a way to Admin's
		if id := added(t, w, "Tim", "bild.jpg", data, nil)["id"]; id == pid {
			t.Error("Tim's upload answered Admin's picture")
		}
	})
	// And nothing changed
	if l := listed(t, w, admin, nil); len(l) != 2 || l[1]["label"] != "bild" || l[1]["category"] != "Ferien" {
		t.Errorf("%v", l)
	}
}

func TestOddIdsAreNotFound(t *testing.T) {
	for _, bad := range []string{"nope", "00000000-0000-0000-0000-000000000000", "{%s}"} {
		t.Run(bad, func(t *testing.T) {
			w := apitest.NewFamily(t)
			pid := added(t, w, admin, "bild.jpg", nil, nil)["id"].(string)
			path := bad
			if strings.Contains(bad, "%s") {
				path = fmt.Sprintf(bad, pid)
			}
			mustStatus(t, w.Call(admin, http.MethodGet, "/api/pictures/"+url.PathEscape(path), nil), 404, "not_found")
			mustStatus(t, w.Call(admin, http.MethodGet, "/api/pictures/"+strings.ToUpper(pid), nil), 200, nil)
		})
	}
}

func TestParticipantOfTheOpenRoundSeesItsPictures(t *testing.T) {
	w := apitest.NewFamily(t)
	pid := added(t, w, admin, "bild.jpg", nil, nil)["id"].(string)
	rnd := inSurvey(t, w, pid, false)
	mustStatus(t, w.Call("Lena", http.MethodGet, "/api/pictures/"+pid, nil), 200, nil)
	mustStatus(t, w.Call("Lena", http.MethodGet, "/api/pictures/"+pid+"?size=thumb", nil), 200, nil)
	// Never asked
	mustStatus(t, w.Call("Tim", http.MethodGet, "/api/pictures/"+pid, nil), 404, "not_found")
	// Seeing it is not owning it
	mustStatus(t, patchPicture(w, pid, "Lena", map[string]any{"label": "x"}), 404, "not_found")
	if l := listed(t, w, "Lena", nil); len(l) != 0 {
		t.Errorf("Lena lists %v", l)
	}
	// Closed: gone for the participant, still there for the owner
	if _, err := w.DB.Exec("UPDATE rounds SET closed_at = '2026-10-30 12:30:00.000000' WHERE id = ?", rnd); err != nil {
		t.Fatal(err)
	}
	mustStatus(t, w.Call("Lena", http.MethodGet, "/api/pictures/"+pid, nil), 404, "not_found")
	mustStatus(t, w.Call(admin, http.MethodGet, "/api/pictures/"+pid, nil), 200, nil)
}

func TestParticipantOfAClosedRoundDoesNotSeeIt(t *testing.T) {
	w := apitest.NewFamily(t)
	pid := added(t, w, admin, "bild.jpg", nil, nil)["id"].(string)
	inSurvey(t, w, pid, true)
	mustStatus(t, w.Call("Lena", http.MethodGet, "/api/pictures/"+pid, nil), 404, "not_found")
}

func TestDeleteUnusedPicture(t *testing.T) {
	w := apitest.NewFamily(t)
	pid := added(t, w, admin, "bild.jpg", nil, nil)["id"].(string)
	r := w.Call(admin, http.MethodDelete, "/api/pictures/"+pid, nil)
	if r.Status != 204 || len(r.Body) != 0 {
		t.Errorf("%d %q", r.Status, r.Body)
	}
	if _, ok := stored(t, w, pid); ok {
		t.Error("still stored")
	}
	mustStatus(t, w.Call(admin, http.MethodGet, "/api/pictures/"+pid, nil), 404, "not_found")
}

func TestUsedPictureCountsItsSurveysAndCannotBeDeleted(t *testing.T) {
	w := apitest.NewFamily(t)
	pid := added(t, w, admin, "bild.jpg", nil, nil)["id"].(string)
	inSurvey(t, w, pid, false)
	inSurvey(t, w, pid, true)
	if u := listed(t, w, admin, nil)[0]["uses"]; u != 2.0 {
		t.Errorf("uses %v", u)
	}
	mustStatus(t, w.Call(admin, http.MethodDelete, "/api/pictures/"+pid, nil), 409, "picture_in_use")
	if _, ok := stored(t, w, pid); !ok {
		t.Error("deleted")
	}
}

func TestPictureBytesOwnerGetsThemWithHeaders(t *testing.T) {
	w := apitest.NewFamily(t)
	pid := added(t, w, admin, "bild.jpg", nil, nil)["id"].(string)
	r := w.Call(admin, http.MethodGet, "/api/pictures/"+pid, nil)
	mustStatus(t, r, 200, nil)
	if r.Header.Get("Content-Type") != "image/webp" || r.Header.Get("Cache-Control") != "private, max-age=86400" {
		t.Errorf("headers %v", r.Header)
	}
	if p, _ := stored(t, w, pid); !bytes.Equal(r.Body, p.Content) {
		t.Error("not the stored bytes")
	}
}

func TestThumbSize(t *testing.T) {
	w := apitest.NewFamily(t)
	pid := added(t, w, admin, "bild.jpg", sample(t, "jpeg_2000x1500.jpg"), nil)["id"].(string)
	r := w.Call(admin, http.MethodGet, "/api/pictures/"+pid+"?size=thumb", nil)
	mustStatus(t, r, 200, nil)
	if r.Header.Get("Content-Type") != "image/webp" || r.Header.Get("Cache-Control") != "private, max-age=86400" {
		t.Errorf("headers %v", r.Header)
	}
	if p, _ := stored(t, w, pid); !bytes.Equal(r.Body, p.Thumb) {
		t.Error("not the stored thumbnail")
	}
	if tw, th := webpSize(t, r.Body); !near(tw, limits.ThumbEdge) || !near(th, 300) {
		t.Errorf("thumb %dx%d", tw, th)
	}
	for _, size := range []string{"huge", ""} {
		if r := w.Call(admin, http.MethodGet, "/api/pictures/"+pid+"?size="+size, nil); r.Status != 422 {
			t.Errorf("size=%q: %d %s", size, r.Status, r.Body)
		}
	}
	// FastAPI takes the last of repeated values
	mustStatus(t, w.Call(admin, http.MethodGet, "/api/pictures/"+pid+"?size=huge&size=thumb", nil), 200, nil)
	mustStatus(t, w.Call(admin, http.MethodGet, "/api/pictures/"+pid+"?size=thumb&size=huge", nil), 422, nil)
}

func near(a, b int) bool { return a-b <= 1 && b-a <= 1 }

func TestConfigHasPictureLimitsFromLimitsPy(t *testing.T) {
	w := apitest.New(t)
	want := map[string]any{
		"max_question": float64(limits.MaxQuestion), "max_label": float64(limits.MaxLabel),
		"max_category": float64(limits.MaxCategory), "max_pairs": float64(limits.MaxPairs),
		"max_upload_bytes": float64(limits.MaxUploadBytes),
	}
	if got := w.Get("/api/config").JSON()["picture_limits"]; !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
}

// Two uploads of the same picture at once give one record, and both answer it (review focus 2; the insert itself is
// tested in package pictures).
func TestSamePictureAddedAtTheSameTimeReturnsTheOneStoredFirst(t *testing.T) {
	w := apitest.NewFamily(t)
	data := jpegOf(apitest.Red)
	var wg sync.WaitGroup
	answers := make([]*apitest.Response, 2)
	for n := range answers {
		wg.Go(func() { answers[n] = w.Upload(admin, "strand.jpg", data, nil) })
	}
	wg.Wait()
	for _, r := range answers {
		if r.Status != 201 {
			t.Fatalf("%d %s", r.Status, r.Body)
		}
	}
	if answers[0].JSON()["id"] != answers[1].JSON()["id"] {
		t.Error("two ids")
	}
	if n := count(t, w, "pictures"); n != 1 {
		t.Errorf("%d pictures", n)
	}
}
