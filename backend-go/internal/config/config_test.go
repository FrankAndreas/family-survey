package config_test

import (
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/config"
)

// Like backend/app/config.py's env: (os.getenv(name) or default).strip()
func TestEnvEmptyMeansDefaultStripped(t *testing.T) {
	for _, c := range []struct{ value, want string }{
		{"", "fallback"},
		{"  set  ", "set"},
		{"\tset\n", "set"},
		// Not empty, so not the default: stripped to nothing, as in Python
		{"   ", ""},
	} {
		t.Setenv("SURVEY_TEST_ENV", c.value)
		if got := config.Env("SURVEY_TEST_ENV", "fallback"); got != c.want {
			t.Errorf("Env with %q = %q, want %q", c.value, got, c.want)
		}
	}
	if got := config.Env("SURVEY_TEST_UNSET", " fallback "); got != "fallback" {
		t.Errorf("unset: %q, want the stripped default", got)
	}
}

func TestDefaultLanguageIsGermanUnlessEnglish(t *testing.T) {
	for _, c := range []struct{ value, want string }{
		{"", "de"},
		{"en", "en"},
		{" EN ", "en"},
		{"En", "en"},
		{"de", "de"},
		{"fr", "de"},
		{"english", "de"},
	} {
		t.Setenv("DEFAULT_LANGUAGE", c.value)
		if got := config.DefaultLanguage(); got != c.want {
			t.Errorf("DEFAULT_LANGUAGE=%q: %q, want %q", c.value, got, c.want)
		}
	}
}
