package surveys

// The limits as the rules apply them (port of test_rules_refuse_one_past_each_limit and test_rules_accept_each_limit
// of tests/test_survey_schema.py).

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
)

func entries(n int) []string {
	out := []string{}
	for i := range n {
		out = append(out, fmt.Sprintf("i%d", i))
	}
	return out
}

func TestRulesRefuseOnePastEachLimit(t *testing.T) {
	for _, c := range []struct {
		title string
		items []string
		code  string
	}{
		{strings.Repeat("x", limits.MaxTitle+1), []string{"a"}, "title_too_long"},
		{"t", []string{strings.Repeat("x", limits.MaxItem+1)}, "item_too_long"},
		{"t", entries(limits.MaxItems + 1), "too_many_items"},
	} {
		_, _, err := clean(c.title, c.items)
		var e *apierr.Error
		if !errors.As(err, &e) || e.Error() != c.code {
			t.Errorf("%s: %v", c.code, err)
		}
	}
}

func TestRulesAcceptEachLimit(t *testing.T) {
	if _, _, err := clean(strings.Repeat("x", limits.MaxTitle), []string{strings.Repeat("x", limits.MaxItem)}); err != nil {
		t.Error(err)
	}
	if _, _, err := clean("t", entries(limits.MaxItems)); err != nil {
		t.Error(err)
	}
}

// Python's str.strip() also takes the information separators U+001C..U+001F, which Go's unicode.IsSpace does not.
func TestTrimmingIsPythons(t *testing.T) {
	got, err := cleanTitle("\x1c\u00a0 Ausflug \u3000\x1f")
	if err != nil || got != "Ausflug" {
		t.Errorf("got %q, %v", got, err)
	}
}
