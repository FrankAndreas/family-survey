package api

import "testing"

// The label a file's name gives, as pictures_api._label_from answers (the table is Python's output).
func TestLabelFromIsPythons(t *testing.T) {
	for _, c := range [][2]string{
		{"IMG_0001.HEIC", "IMG_0001"},
		{"strand.jpg", "strand"},
		{"a.b.c", "a.b"},
		{".bashrc", ".bashrc"},
		{"foo.", "foo"},
		{"..", ".."},
		{".", ""},
		{"", ""},
		{"C:foo.jpg", "foo"},
		{`C:\Users\x\Ferien.png`, "Ferien"},
		{"dir/x.png", "x"},
		{"a/b/", "b"},
		{"a/./b.jpg", "b"},
		{"a/.", "a"},
		{`\\server\share\pic.jpg`, "pic"},
		{`\\server\share`, ""},
		{"//server/share/y.gif", "y"},
		{"é:x.png", "x"},
		{"  Berge  .jpg", "Berge"},
		{"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx.jpg", "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"},
		{"äääääääääääääääääääääääääääääääääääääääääääää.png", "ääääääääääääääääääääääääääääääääääääääää"},
		{"   .jpg", ""},
		{"image.png", "image"},
		{"...a", "...a"},
		{"a..", "a."},
	} {
		if got := labelFrom(c[0]); got != c[1] {
			t.Errorf("labelFrom(%q) = %q, Python %q", c[0], got, c[1])
		}
	}
}
