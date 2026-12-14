package api_test

// The import format has one source: the limits and the import schema built from them. These tests keep everything else
// in step (port of tests/test_survey_schema.py; its two tests of surveys._clean come with the rules).

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/api"
	"github.com/frankandreas/family-survey/backend-go/internal/apitest"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
)

func get(m map[string]any, keys ...string) any {
	var v any = m
	for _, k := range keys {
		v = v.(map[string]any)[k]
	}
	return v
}

func TestSchemaNeedsLogin(t *testing.T) {
	w := apitest.New(t)
	if got := w.Get("/api/survey-schema").Status; got != 401 {
		t.Fatalf("status = %d", got)
	}
}

func TestSchemaHasIdAndLimits(t *testing.T) {
	w := apitest.NewFamily(t)
	answer := w.Get("/api/survey-schema", w.H[apitest.Admin])
	if answer.Status != 200 {
		t.Fatalf("status = %d: %s", answer.Status, answer.Body)
	}
	schema := answer.JSON()
	eq := func(what string, got any, want int) {
		t.Helper()
		if got != float64(want) {
			t.Errorf("%s = %v, want %d", what, got, want)
		}
	}
	if schema["$id"] != "family-survey/survey-import/v1" {
		t.Errorf("$id = %v", schema["$id"])
	}
	if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Errorf("$schema = %v", schema["$schema"])
	}
	eq("title maxLength", get(schema, "properties", "title", "maxLength"), limits.MaxTitle)
	eq("title minLength", get(schema, "properties", "title", "minLength"), 1)
	eq("items maxItems", get(schema, "properties", "items", "maxItems"), limits.MaxItems)
	// Entries may all sit in sections, so plain items may be empty; one entry in all is checked on import
	if _, has := get(schema, "properties", "items").(map[string]any)["minItems"]; has {
		t.Error("items has minItems")
	}
	eq("item maxLength", get(schema, "properties", "items", "items", "maxLength"), limits.MaxItem)
	eq("item minLength", get(schema, "properties", "items", "items", "minLength"), 1)
	if got := get(schema, "properties", "participants", "items", "type"); got != "string" {
		t.Errorf("participants items type = %v", got)
	}
	eq("x-min-entries", schema["x-min-entries"], limits.MinItems)
	if got := schema["required"]; !reflect.DeepEqual(got, []any{"title"}) {
		t.Errorf("required = %v", got)
	}
	ref := get(schema, "properties", "sections", "items", "$ref").(string)
	section := get(schema, "$defs", ref[strings.LastIndex(ref, "/")+1:]).(map[string]any)
	eq("sections maxItems", get(schema, "properties", "sections", "maxItems"), limits.MaxSections)
	eq("section title maxLength", get(section, "properties", "title", "maxLength"), limits.MaxSectionTitle)
	eq("section title minLength", get(section, "properties", "title", "minLength"), 1)
	eq("section item maxLength", get(section, "properties", "items", "items", "maxLength"), limits.MaxItem)
	eq("section items minItems", get(section, "properties", "items", "minItems"), 1)
	if section["additionalProperties"] != false || schema["additionalProperties"] != false {
		t.Error("additionalProperties is not false")
	}
}

func TestSchemaIsCachedAnHour(t *testing.T) {
	w := apitest.NewFamily(t)
	answer := w.Get("/api/survey-schema", w.H[apitest.Admin])
	if got := answer.Header.Get("Cache-Control"); got != "private, max-age=3600" {
		t.Fatalf("Cache-Control = %q", got)
	}
}

// Everything the AI reads is what the Python API serves, word for word (the file is its answer for the same limits).
func TestSchemaIsWhatThePythonServes(t *testing.T) {
	w := apitest.NewFamily(t)
	raw, err := os.ReadFile("testdata/survey-schema.python.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if got := w.Get("/api/survey-schema", w.H[apitest.Admin]).JSON(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the schema differs from the Python one:\n got %v\nwant %v", got, want)
	}
}

// Picture surveys can't be imported (an AI can't hand over pictures): their fields stay out of the import
var pictureFields = map[string]bool{"kind": true, "question": true, "pairs": true}

func TestImportCoversEveryCreateField(t *testing.T) {
	// A new survey field must be importable too: fails here until the import schema has it
	w := apitest.NewFamily(t)
	props := get(w.Get("/api/survey-schema", w.H[apitest.Admin]).JSON(), "properties").(map[string]any)
	typ := reflect.TypeFor[api.SurveyIn]()
	for i := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name == "participants" || pictureFields[name] {
			continue
		}
		if _, ok := props[name]; !ok {
			t.Errorf("SurveyIn.%s is not in the import schema", name)
		}
	}
	if _, ok := props["participants"]; !ok {
		t.Error("participants is not in the import schema")
	}
}

// Where a limit would be copied: a length or count in a struct tag, a comparison. Not any 200 or 30 (a status code, a
// number of seconds). The generated code and the schema's SQL are the database's, which keeps the lengths its
// migrations gave it. MAX_PAIRS (20) only in a tag or a comparison.
var limitCopy = regexp.MustCompile(`((?:min|max)(?:Length|Items):"|[<>]=?\s*)(120|200|30|40|60|1600|400)\b|((?:min|max)(?:Length|Items):"|[<>]=?\s*)20\b`)

func TestTheLimitScanFindsCopiesAndNothingElse(t *testing.T) {
	copies := []string{`maxLength:"120"`, `maxItems:"30"`, `if len(items) > 30 {`, `n >= 30`, `maxLength:"40"`,
		`maxLength:"60"`, `w <= 400`, `if len(pairs) > 20 {`, `edge > 1600`, `maxItems:"20"`, `x < 200`}
	for _, copy := range copies {
		if !limitCopy.MatchString(copy) {
			t.Errorf("not found: %s", copy)
		}
	}
	for _, other := range []string{`StatusOK = 200`, `time.Duration(30) * time.Second`, `return 120`, `maxLength:"1200"`,
		`status == 400`, `maxLength:"2048"`, `x >= 2000`, `n > 200_000`} {
		if limitCopy.MatchString(other) {
			t.Errorf("found: %s", other)
		}
	}
}

func TestNoOtherCopiesOfTheLimits(t *testing.T) {
	var found []string
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("..", path)
		switch {
		case d.IsDir() && (rel == "db" || rel == "limits"):
			// db: the schema's lengths and the generated queries; limits: the one place
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go"):
			return nil
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for n, line := range strings.Split(string(text), "\n") {
			if limitCopy.MatchString(line) {
				found = append(found, rel+":"+strconv.Itoa(n+1)+": "+strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("copies of the limits:\n%s", strings.Join(found, "\n"))
	}
}
