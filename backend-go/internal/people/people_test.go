package people

import "testing"

// name_key is name.strip().casefold() in Python: full case folding, so "Strauß" and "STRAUSS" are one name
func TestNameKeyIsPythonsCasefold(t *testing.T) {
	for name, want := range map[string]string{
		" Lena ":   "lena",
		"Strauß":   "strauss",
		"STRAUSS":  "strauss",
		"Ångström": "ångström",
	} {
		if got := nameKey(name); got != want {
			t.Errorf("nameKey(%q) = %q, want %q", name, got, want)
		}
	}
}
