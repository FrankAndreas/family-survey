package api

// The API's request and response types (port of backend/app/schemas.py), under the names the Python API gives them in
// its OpenAPI document: the frontend's types (src/apiSchema.ts) are generated from it, and scripts/compare-api-types.sh
// holds the Go document against them.
//
// How a Pydantic field reads here:
//   - `X`:                       a required field: `json:"x"`
//   - `X | None` (no default):   required and nullable: `json:"x" nullable:"true"` on a pointer, slice or map
//   - `X | None = None`:         optional and nullable: `json:"x,omitempty" nullable:"true"`
//   - `x: X = default`:          optional, with the default in the document: `json:"x,omitempty" default:"…"`, or for
//     an empty string (a tag can't say it) through withDefaults
//
// Response fields are never omitempty: what Python always sends (even null) Go always sends. A nil list is sent as [] unless
// its field is `nullable:"true"` (emptyLists in api.go), so a route needn't remember it.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
)

// Enums with a component of their own in the document (the others are written out in the field, `enum:"…"`).

type UserRole string
type AnswerValue string
type SurveyKind string

func (UserRole) Schema(r huma.Registry) *huma.Schema {
	return enumSchema(r, "UserRole", "PARENT", "CHILD")
}
func (AnswerValue) Schema(r huma.Registry) *huma.Schema {
	return enumSchema(r, "AnswerValue", "yes", "maybe", "no", "a", "b")
}
func (SurveyKind) Schema(r huma.Registry) *huma.Schema {
	return enumSchema(r, "SurveyKind", "yes_no", "pictures")
}

func enumSchema(r huma.Registry, name string, values ...string) *huma.Schema {
	if _, ok := r.Map()[name]; !ok {
		enum := make([]any, len(values))
		for i, v := range values {
			enum[i] = v
		}
		r.Map()[name] = &huma.Schema{Type: "string", Enum: enum}
	}
	return &huma.Schema{Ref: "#/components/schemas/" + name}
}

// Time is a datetime as FastAPI writes it: naive UTC, ISO 8601, the microseconds only when there are some. It reads
// the same, and any time zone offset.
type Time struct{ time.Time }

const (
	timeLayout   = "2006-01-02T15:04:05"
	timeMicroLay = "2006-01-02T15:04:05.000000"
)

func (t Time) MarshalJSON() ([]byte, error) {
	utc := t.UTC()
	layout := timeLayout
	if utc.Nanosecond()/1000 != 0 {
		layout = timeMicroLay
	}
	return json.Marshal(utc.Truncate(time.Microsecond).Format(layout))
}

func (t *Time) UnmarshalJSON(raw []byte) error {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return err
	}
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", time.RFC3339Nano, "2006-01-02"} {
		if parsed, err := time.Parse(layout, text); err == nil {
			t.Time = parsed.UTC()
			return nil
		}
	}
	return fmt.Errorf("not a datetime: %q", text)
}

// Schema: a string. Without `format: date-time`, which Huma would check as RFC 3339 and so refuse a naive time (the
// only thing the pages send back); the frontend's types don't carry the format.
func (Time) Schema(huma.Registry) *huma.Schema { return &huma.Schema{Type: "string"} }

// withDefaults gives the named properties the default Python gives them: they are optional, and the document says
// the default.
func withDefaults(s *huma.Schema, defaults map[string]any) *huma.Schema {
	for name, value := range defaults {
		s.Properties[name].Default = value
		required := s.Required[:0:0]
		for _, r := range s.Required {
			if r != name {
				required = append(required, r)
			}
		}
		s.Required = required
	}
	return s
}

// Users

type PictureLimits struct {
	MaxQuestion    int `json:"max_question"`
	MaxLabel       int `json:"max_label"`
	MaxCategory    int `json:"max_category"`
	MaxPairs       int `json:"max_pairs"`
	MaxUploadBytes int `json:"max_upload_bytes"`
}

type ConfigOut struct {
	HubPublicURL    string        `json:"hub_public_url"`
	LogoutURL       string        `json:"logout_url"`
	DefaultLanguage string        `json:"default_language" enum:"de,en"`
	PictureLimits   PictureLimits `json:"picture_limits"`
}

type MeOut struct {
	ID   int64    `json:"id"`
	Name string   `json:"name"`
	Role UserRole `json:"role"`
	// The language the person sees: their own choice in the hub, or the default language
	Language string `json:"language" enum:"de,en"`
	// The person's look from the family hub (family-hub-theme); the page shows the default for one it doesn't know
	Theme string `json:"theme"`
	// The person's colour from the hub (#rrggbb), null: none chosen
	Color *string `json:"color" nullable:"true"`
	// Through the Cloudflare tunnel; the page can hide things for it
	Outside bool `json:"outside"`
}

// PersonOut is what anyone may know of a person: never e-mail, role, theme or language (those are only in MeOut,
// for oneself).
type PersonOut struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// The person's colour from the hub (#rrggbb), null: none chosen
	Color *string `json:"color" nullable:"true"`
}

// Surveys

type ToAnswer struct {
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	Author PersonOut `json:"author"`
	Round  int       `json:"round"`
	// new: not answered yet; submitted: answered; check: answered, then an entry was reworded
	Status string `json:"status" enum:"new,submitted,check"`
}

type Mine struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Round     int    `json:"round"`
	Open      bool   `json:"open"`
	Submitted int    `json:"submitted"`
	Total     int    `json:"total"`
}

type DraftRow struct {
	ID string `json:"id"`
	// "" while it has none (the page shows "Untitled")
	Title string     `json:"title"`
	Kind  SurveyKind `json:"kind"`
	// How many entries or pairs it has so far
	Size int `json:"size"`
}

type HomeOut struct {
	ToAnswer []ToAnswer `json:"to_answer"`
	Mine     []Mine     `json:"mine"`
	// The viewer's own drafts, newest first
	Drafts []DraftRow `json:"drafts"`
}

type SectionOut struct {
	// Known by its place among the round's sections (renames name it so)
	Position int    `json:"position"`
	Title    string `json:"title"`
	// The position of its first entry in the round's entries
	Start int `json:"start"`
}

type SectionIn struct {
	Title string `json:"title"`
	// Index into the request's own items (or pairs) of the section's first entry
	Start int `json:"start"`
}

type SectionTitleIn struct {
	Position int    `json:"position"`
	Title    string `json:"title"`
}

type RoundItemOut struct {
	ItemID int64 `json:"item_id"`
	// A pair's text: its labels "A / B", "" when it has none
	Text         string  `json:"text"`
	ChangedAt    *Time   `json:"changed_at" nullable:"true"`
	PreviousText *string `json:"previous_text" nullable:"true"`
	// Picture surveys: the pair's pictures (ids) and labels; null for yes/no entries
	PictureA *string `json:"picture_a" nullable:"true"`
	PictureB *string `json:"picture_b" nullable:"true"`
	LabelA   *string `json:"label_a" nullable:"true"`
	LabelB   *string `json:"label_b" nullable:"true"`
	// Only meaningful for the viewer as participant: the entry was reworded after they answered
	ChangedSinceMySubmit bool `json:"changed_since_my_submit"`
}

type RoundView struct {
	Number int `json:"number"`
	// null: a draft, not sent yet
	OpenedAt *Time          `json:"opened_at" nullable:"true"`
	ClosedAt *Time          `json:"closed_at" nullable:"true"`
	Items    []RoundItemOut `json:"items"`
	Sections []SectionOut   `json:"sections"`
}

type ParticipantOut struct {
	Person PersonOut `json:"person"`
	// false: the hub no longer lists them
	Active     bool `json:"active"`
	Submitted  bool `json:"submitted"`
	NeedsCheck bool `json:"needs_check"`
}

type SurveyView struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Kind  SurveyKind `json:"kind"`
	// Picture surveys only
	Question      *string   `json:"question" nullable:"true"`
	Author        PersonOut `json:"author"`
	IsAuthor      bool      `json:"is_author"`
	IsParticipant bool      `json:"is_participant"`
	// Not sent yet: only its author ever sees it
	Draft       bool                  `json:"draft"`
	Round       RoundView             `json:"round"`
	MyAnswers   map[int64]AnswerValue `json:"my_answers" nullable:"true"`
	MySubmitted *Time                 `json:"my_submitted_at" nullable:"true"`
	// Author only: null for everyone else
	Participants        []ParticipantOut `json:"participants" nullable:"true"`
	DefaultParticipants []int64          `json:"default_participants" nullable:"true"`
	// Author only (null for everyone else): how many of the survey's pictures no other survey uses
	OnlyHerePictures *int `json:"only_here_pictures" nullable:"true"`
}

type PairIn struct {
	// Ids of pictures in the author's collection
	PictureA string `json:"picture_a"`
	PictureB string `json:"picture_b"`
	LabelA   string `json:"label_a,omitempty"`
	LabelB   string `json:"label_b,omitempty"`
}

func (PairIn) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	return withDefaults(s, map[string]any{"label_a": "", "label_b": ""})
}

type DraftPairIn struct {
	// Ids of pictures in the author's collection; a draft's pair may lack one for now
	PictureA *string `json:"picture_a,omitempty" nullable:"true"`
	PictureB *string `json:"picture_b,omitempty" nullable:"true"`
	LabelA   string  `json:"label_a,omitempty"`
	LabelB   string  `json:"label_b,omitempty"`
}

func (DraftPairIn) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	return withDefaults(s, map[string]any{"label_a": "", "label_b": ""})
}

// DraftIn is a draft's whole content as the form has it; only the limits are checked until it is sent.
type DraftIn struct {
	Title    string        `json:"title,omitempty"`
	Kind     SurveyKind    `json:"kind,omitempty" default:"yes_no"`
	Items    []string      `json:"items,omitempty" default:"[]"`
	Question *string       `json:"question,omitempty" nullable:"true"`
	Pairs    []DraftPairIn `json:"pairs,omitempty" default:"[]"`
	Sections []SectionIn   `json:"sections,omitempty" default:"[]"`
}

func (DraftIn) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	return withDefaults(s, map[string]any{"title": ""})
}

type SendIn struct {
	Participants []int64 `json:"participants"`
}

type SurveyIn struct {
	Title string     `json:"title"`
	Kind  SurveyKind `json:"kind,omitempty" default:"yes_no"`
	// yes_no: the entries
	Items []string `json:"items,omitempty" default:"[]"`
	// pictures: the question and the pairs
	Question *string  `json:"question,omitempty" nullable:"true"`
	Pairs    []PairIn `json:"pairs,omitempty" default:"[]"`
	// Headings between the items (or pairs)
	Sections     []SectionIn `json:"sections,omitempty" default:"[]"`
	Participants []int64     `json:"participants"`
}

type CreatedOut struct {
	ID string `json:"id"`
}

type ItemTextIn struct {
	ItemID int64  `json:"item_id"`
	Text   string `json:"text"`
}

type PairLabelsIn struct {
	ItemID int64  `json:"item_id"`
	LabelA string `json:"label_a"`
	LabelB string `json:"label_b"`
}

type RoundEditIn struct {
	Title *string `json:"title,omitempty" nullable:"true"`
	// yes_no: every entry's wording
	Items []ItemTextIn `json:"items,omitempty" nullable:"true"`
	// pictures: the question; labels of the pairs to change, each one of the open round's (pictures can't change)
	Question *string        `json:"question,omitempty" nullable:"true"`
	Labels   []PairLabelsIn `json:"labels,omitempty" nullable:"true"`
	// Renames of the open round's sections (which sections there are changes with the next round only)
	Sections []SectionTitleIn `json:"sections,omitempty" nullable:"true"`
	Add      []int64          `json:"add,omitempty" default:"[]"`
	Remove   []int64          `json:"remove,omitempty" default:"[]"`
}

type AgainItemIn struct {
	// null: a new entry
	ItemID *int64 `json:"item_id" nullable:"true"`
	Text   string `json:"text"`
}

type AgainPairIn struct {
	// null: a new pair. A pair whose pictures changed (or swapped sides) becomes a new one anyway
	ItemID   *int64 `json:"item_id" nullable:"true"`
	PictureA string `json:"picture_a"`
	PictureB string `json:"picture_b"`
	LabelA   string `json:"label_a,omitempty"`
	LabelB   string `json:"label_b,omitempty"`
}

func (AgainPairIn) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	return withDefaults(s, map[string]any{"label_a": "", "label_b": ""})
}

type AgainIn struct {
	Title string `json:"title"`
	// yes_no
	Items []AgainItemIn `json:"items,omitempty" default:"[]"`
	// pictures
	Question     *string       `json:"question,omitempty" nullable:"true"`
	Pairs        []AgainPairIn `json:"pairs,omitempty" default:"[]"`
	Sections     []SectionIn   `json:"sections,omitempty" default:"[]"`
	Participants []int64       `json:"participants"`
}

type AnswerIn struct {
	ItemID int64 `json:"item_id"`
	// The enum, so a wrong value is a 422 and never reaches the rules
	Value AnswerValue `json:"value"`
	// The entry's changed_at as the page showed it: a reworded entry means the person has not seen the new wording
	ChangedAt *Time `json:"changed_at" nullable:"true"`
}

type AnswersIn struct {
	// The round the page showed
	Round   int        `json:"round"`
	Answers []AnswerIn `json:"answers"`
}

type ResultItem struct {
	ItemID int64  `json:"item_id"`
	Text   string `json:"text"`
	// Picture surveys, as shown in this round; null for yes/no entries
	PictureA *string `json:"picture_a" nullable:"true"`
	PictureB *string `json:"picture_b" nullable:"true"`
	LabelA   *string `json:"label_a" nullable:"true"`
	LabelB   *string `json:"label_b" nullable:"true"`
}

type ResultAnswer struct {
	Person PersonOut   `json:"person"`
	ItemID int64       `json:"item_id"`
	Value  AnswerValue `json:"value"`
	// They answered before the entry was reworded
	OldWording bool `json:"old_wording"`
}

type RoundResult struct {
	Number    int            `json:"number"`
	OpenedAt  Time           `json:"opened_at"`
	ClosedAt  *Time          `json:"closed_at" nullable:"true"`
	Submitted int            `json:"submitted"`
	Total     int            `json:"total"`
	Items     []ResultItem   `json:"items"`
	Sections  []SectionOut   `json:"sections"`
	Answers   []ResultAnswer `json:"answers"`
}

type ResultsOut struct {
	Rounds []RoundResult `json:"rounds"`
}

// Pictures

type PictureOut struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// "": no category
	Category string `json:"category"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	// How many of the owner's surveys use it (in any round): one in use can't be deleted
	Uses int `json:"uses"`
}

type PictureEditIn struct {
	// null: unchanged
	Label *string `json:"label,omitempty" nullable:"true"`
	// null: unchanged; "": no category
	Category *string `json:"category,omitempty" nullable:"true"`
}

type PictureFromLinkIn struct {
	URL string `json:"url" maxLength:"2048"`
}

type CategoryOut struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type CategoriesOut struct {
	// Alphabetical, regardless of case
	Categories []CategoryOut `json:"categories"`
	// Pictures without a category
	Uncategorised int `json:"uncategorised"`
}

type PictureUsageOut struct {
	Count int `json:"count"`
	// Stored pictures and thumbnails together
	Bytes int `json:"bytes"`
}

// Body_upload_api_pictures_post is the form of POST /api/pictures (named as FastAPI names it). Only the document
// uses it: the route reads the multipart form itself.
//
//nolint:revive,staticcheck // the name is the document's
type Body_upload_api_pictures_post struct {
	File string `json:"file" format:"binary"`
	// Without it, the file's name is the label
	Label *string `json:"label,omitempty" nullable:"true"`
}

// documented lists every type the document describes. The routes bring their own in; this brings in the ones whose
// routes are not here yet, so the whole API's types can be held against the frontend's.
var documented = []reflect.Type{
	reflect.TypeFor[ConfigOut](), reflect.TypeFor[MeOut](), reflect.TypeFor[PersonOut](),
	reflect.TypeFor[HomeOut](), reflect.TypeFor[SurveyView](), reflect.TypeFor[SurveyIn](),
	reflect.TypeFor[DraftIn](), reflect.TypeFor[SendIn](), reflect.TypeFor[CreatedOut](),
	reflect.TypeFor[RoundEditIn](), reflect.TypeFor[AgainIn](), reflect.TypeFor[AnswersIn](),
	reflect.TypeFor[ResultsOut](), reflect.TypeFor[PictureOut](), reflect.TypeFor[PictureEditIn](),
	reflect.TypeFor[PictureFromLinkIn](), reflect.TypeFor[CategoriesOut](), reflect.TypeFor[PictureUsageOut](),
	reflect.TypeFor[Body_upload_api_pictures_post](), reflect.TypeFor[apierr.Error](),
}

func registerSchemas(r huma.Registry) {
	for _, t := range documented {
		r.Schema(t, true, "")
	}
}
