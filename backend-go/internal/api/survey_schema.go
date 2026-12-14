package api

// The import format as JSON Schema (port of schemas.SurveyImport and surveys_api.survey_schema): the page reads its
// limits from here, and copies it for the family chat's AI. It is built from the limits, so it can't disagree with
// them. The descriptions are for that AI reader, so they are English; the survey's own texts stay in the family's
// language. Every field of SurveyIn is here too (survey_schema_test.go), participants as names instead of the app's
// ids; picture surveys can't be imported (an AI can't hand over pictures).

import (
	"context"
	"fmt"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/frankandreas/family-survey/backend-go/internal/limits"
)

const surveySchemaID = "family-survey/survey-import/v1"

func nonBlankText(max int) map[string]any {
	return map[string]any{"type": "string", "minLength": 1, "maxLength": max}
}

func surveyImportSchema() map[string]any {
	return map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id":     surveySchemaID,
		"title":   "Family survey import",
		"type":    "object",
		"description": "One family survey. Answer with exactly one JSON object matching this schema and nothing else. " +
			"Each item is one option or question that every participant answers with yes, maybe or no. " +
			"Write the texts in the language of the conversation. Items must differ from each other " +
			"(ignoring upper and lower case) and must not be blank. When the items fall into topics, put them " +
			"into sections (a heading each); items without a topic go into the top-level items. There must be " +
			"at least one item in all.",
		"additionalProperties": false,
		// Entries counted over items and sections together (no JSON Schema keyword says that): for the page
		"x-min-entries": limits.MinItems,
		"required":      []string{"title"},
		"properties": map[string]any{
			"title": merged(nonBlankText(limits.MaxTitle), map[string]any{
				"title": "Title", "description": "Short title of the survey.",
			}),
			"items": map[string]any{
				"title": "Items", "type": "array", "default": []any{}, "maxItems": limits.MaxItems,
				"items": nonBlankText(limits.MaxItem),
				"description": "The options or questions without a topic, one per entry, each answered yes / maybe / no. " +
					"Shown before the sections. " +
					fmt.Sprintf("Together with the sections' items at most %d.", limits.MaxItems),
			},
			"sections": map[string]any{
				"title": "Sections", "type": "array", "default": []any{}, "maxItems": limits.MaxSections,
				"items": map[string]any{"$ref": "#/$defs/ImportSection"},
				"description": "Topics, each a heading with its own items, in the order they should be shown. " +
					"Optional.",
			},
			"participants": map[string]any{
				"title": "Participants", "type": "array", "default": []any{}, "items": map[string]any{"type": "string"},
				"description": "First names of the family members who should answer. Optional; leave empty if unknown.",
			},
		},
		"$defs": map[string]any{
			"ImportSection": map[string]any{
				"title": "ImportSection", "type": "object", "additionalProperties": false,
				"required": []string{"title", "items"},
				"properties": map[string]any{
					"title": merged(nonBlankText(limits.MaxSectionTitle), map[string]any{
						"title": "Title", "description": "The topic's heading.",
					}),
					"items": map[string]any{
						"title": "Items", "type": "array", "minItems": 1, "maxItems": limits.MaxItems,
						"items":       nonBlankText(limits.MaxItem),
						"description": "The options or questions under this heading.",
					},
				},
			},
		},
	}
}

func merged(a, b map[string]any) map[string]any {
	for k, v := range b {
		a[k] = v
	}
	return a
}

type surveySchemaOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         map[string]any
}

func (s *server) registerSurveySchema() {
	loggedIn(s, huma.Operation{
		OperationID: "survey_schema", Method: http.MethodGet, Path: "/api/survey-schema", Tags: []string{"surveys"},
		Summary: "Survey Schema",
		Description: "The import format as JSON Schema, generated from the import model: nobody writes it by hand, so " +
			"it can't disagree with the limits. The page reads its limits from here, and copies it for the family " +
			"chat's AI.",
	}, func(context.Context, *struct{}) (*surveySchemaOutput, error) {
		return &surveySchemaOutput{CacheControl: "private, max-age=3600", Body: surveyImportSchema()}, nil
	})
}
