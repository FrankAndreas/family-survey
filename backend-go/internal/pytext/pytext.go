// Package pytext has Python's string operations the rules rely on, so trimming, case and length come out as the
// Python backend's: the survey and the picture rules both use them.
package pytext

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
)

// Strip is Python's str.strip(): Go's unicode.IsSpace lacks the separators U+001C..U+001F that Python strips.
func Strip(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f })
}

// Casefold is Python's str.casefold(). A cases.Caser keeps state, so each call has its own.
func Casefold(s string) string { return cases.Fold().String(s) }

// Len is Python's len() of a str: code points, as the limits count them.
func Len(s string) int { return utf8.RuneCountInString(s) }

// Cut is s[:n] of a Python str: the first n code points.
func Cut(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}
