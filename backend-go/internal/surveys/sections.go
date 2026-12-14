package surveys

import (
	"context"
	"slices"
	"unicode/utf8"

	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
	"github.com/frankandreas/family-survey/backend-go/internal/pytext"
)

// Section is a heading between entries: it starts at entry Start (an index into that round's entries) and runs up to
// the next section's start.
type Section struct {
	Title string
	Start int
}

// SectionTitle is a rename of one of the open round's sections, known by its position.
type SectionTitle struct {
	Position int64
	Title    string
}

// cleanSections trims and checks headings over `length` entries (_clean_sections). filled: every section has an entry
// (what is sent); a draft may hold empty ones.
func cleanSections(sections []Section, length int, filled bool) ([]Section, error) {
	out := make([]Section, 0, len(sections))
	for _, s := range sections {
		out = append(out, Section{pytext.Strip(s.Title), s.Start})
	}
	if len(out) > limits.MaxSections {
		return nil, refused("too_many_sections", limit(limits.MaxSections))
	}
	for _, s := range out {
		if s.Title == "" {
			return nil, refused("section_title_missing", nil)
		}
		if utf8.RuneCountInString(s.Title) > limits.MaxSectionTitle {
			return nil, refused("section_title_too_long", limit(limits.MaxSectionTitle))
		}
	}
	if err := checkStarts(out, length); err != nil {
		return nil, err
	}
	if filled {
		for n, s := range out {
			end := length
			if n+1 < len(out) {
				end = out[n+1].Start
			}
			if s.Start == end {
				return nil, refused("section_empty", map[string]any{"title": s.Title})
			}
		}
	}
	return out, nil
}

// checkStarts: every start is inside 0..length, and they do not go backwards.
func checkStarts(sections []Section, length int) error {
	starts := make([]int, 0, len(sections))
	for _, s := range sections {
		if s.Start < 0 || s.Start > length {
			return refused("section_bad_start", nil)
		}
		starts = append(starts, s.Start)
	}
	if !slices.IsSorted(starts) {
		return refused("section_bad_start", nil)
	}
	return nil
}

// keptStarts: a draft drops the form's empty rows, and each heading moves with the entries it had (its start counts
// the kept entries before it). Starts outside the rows are refused first, as for any survey (_kept_starts).
func keptStarts(sections []Section, kept []bool) ([]Section, error) {
	if err := checkStarts(sections, len(kept)); err != nil {
		return nil, err
	}
	out := make([]Section, 0, len(sections))
	for _, s := range sections {
		n := 0
		for _, k := range kept[:s.Start] {
			if k {
				n++
			}
		}
		out = append(out, Section{s.Title, n})
	}
	return out, nil
}

func storedSections(rnd *Round) []Section {
	out := make([]Section, 0, len(rnd.Sections))
	for _, s := range rnd.Sections {
		out = append(out, Section{s.Title, int(s.Start)})
	}
	return out
}

// addSections writes the round's headings, by position.
func addSections(ctx context.Context, d *DB, roundID int64, sections []Section) error {
	for position, s := range sections {
		if err := d.InsertSection(ctx, q.InsertSectionParams{
			RoundID: roundID, Position: int64(position), Title: s.Title, Start: int64(s.Start),
		}); err != nil {
			return err
		}
	}
	return nil
}

// renames checks the renames of an open round's sections (edit_open_round's section_titles). Which sections there are
// changes with the next round, as which entries there are: only existing positions, each once.
func renames(rnd *Round, titles []SectionTitle) ([]SectionTitle, error) {
	positions := map[int64]bool{}
	for _, s := range rnd.Sections {
		positions[s.Position] = true
	}
	seen := map[int64]bool{}
	for _, t := range titles {
		if seen[t.Position] || !positions[t.Position] {
			return nil, conflict("sections_fixed_while_open")
		}
		seen[t.Position] = true
	}
	given := make([]Section, 0, len(titles))
	for _, t := range titles {
		given = append(given, Section{Title: t.Title})
	}
	cleaned, err := cleanSections(given, 0, false)
	if err != nil {
		return nil, err
	}
	out := make([]SectionTitle, 0, len(titles))
	for n, t := range titles {
		out = append(out, SectionTitle{t.Position, cleaned[n].Title})
	}
	return out, nil
}
