# Survey Sections Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Headings ("Abschnitte") between a survey's entries or pairs, with an "Alle: Ja · Vielleicht · Nein" shortcut per section on the yes/no answer page.

**Architecture:** A new `round_sections` table (migration 0005) holds each round's headings as `(position, title, start)`, `start` being the index of the section's first entry in that round's entry order. The API carries `sections: [{title, start}]` beside `items` / `pairs` on every input that has them and returns `sections: [{position, title, start}]` on round views and results. The form keeps sections as start markers over its item/pair list; pure helpers in a new `frontend/src/sections.ts` do the moves.

**Tech Stack:** FastAPI, SQLAlchemy 2, Alembic (SQLite), pytest; React 19, TypeScript, vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-14-survey-sections-design.md`

## Global Constraints

- Limits live in `backend/app/limits.py` only: `MAX_SECTIONS = 10`, `MAX_SECTION_TITLE = 60`. The page reads them from the served import schema like the other survey limits; `tests/test_survey_schema.py`'s no-copies scan must stay green.
- Section title: stripped, not blank, at most 60 characters; two sections may share a title.
- 30 entries / 20 pairs stay totals across all sections.
- Error codes (Refused, 422): `too_many_sections` (max), `section_title_missing`, `section_title_too_long` (max), `section_bad_start`; Refused `section_empty` with `title` when starting (create, send draft, send again) with an empty section. Drafts accept empty sections.
- Renaming a section never sets `changed_at` on any entry. Adding/removing/moving sections on an open round: Conflict `sections_fixed_while_open`.
- Shortcut only for `kind == "yes_no"`; it overwrites picks in its section, sends nothing, counts as unsaved change.
- A survey without sections behaves exactly as today: every existing test passes unchanged.
- German and English texts; no new text in `.tsx` test files outside helpers (check-texts).
- Migration 0005 only creates the table; 0001–0004 are not touched. Downgrade drops it.

## Review Focus

1. A draft with blank entries between sections: dropping blanks must shift later section starts so each entry stays under its heading — tested in Task 1 (`test_draft_blank_entries_keep_their_sections`).
2. Moving an entry up across a heading in the form must move it into the section above, not swap it with an entry of another section — tested in Task 2 (`moveItem across heading`).
3. Removing an entry that is a section's only entry in a draft leaves an empty section (allowed), and starting then names it — Task 1 `test_send_draft_refuses_empty_section`, Task 2 `validate flags section_empty`.
4. "Send again" after entries were removed: the last round's section starts must be remapped to the new entry list in the form, never point past its end — Task 2 (`initialState again maps sections`).
5. Results for an entry dropped in the latest round: it must appear under the heading it had last, never vanish — Task 3 (`groups rows by latest section`).

---

### Task 1: Backend — table, rules, API, import schema

**Files:**
- Modify: `backend/app/limits.py`, `backend/app/models.py`, `backend/app/database_setup.py` (HEAD "0005"), `backend/app/schemas.py`, `backend/app/surveys.py`, `backend/app/surveys_api.py`
- Create: `backend/app/migrations/versions/0005_sections.py`
- Test: `tests/test_sections.py`, `tests/test_migrations.py`, `tests/test_survey_schema.py`; regenerate `frontend/openapi.json` + `frontend/src/api.ts` with `scripts/api-types.sh`

**Interfaces:**
- Produces:
  - Model `RoundSection(round_id FK rounds CASCADE, position, title String(MAX_SECTION_TITLE), start)`, PK (round_id, position); `Round.sections` relationship ordered by position, cascade delete-orphan.
  - `surveys.Section = dataclass(title: str, start: int)`.
  - `create_survey(..., sections: list[Section] | None = None)`, `save_draft(..., sections=...)`, `send_again(..., sections=...)`, `edit_open_round(..., section_titles: Sequence[tuple[int, str]] | None = None)` (position, title).
  - Schemas: `SectionIn{title: str, start: int}`, `SectionOut{position: int, title: str, start: int}`, `SectionTitleIn{position: int, title: str}`; `sections: list[SectionIn] = []` on `SurveyIn`, `DraftIn`, `AgainIn`; `sections: list[SectionTitleIn] | None = None` on `RoundEditIn`; `sections: list[SectionOut]` on `RoundView` and `RoundResult`.
  - `SurveyImport.sections: list[{title, items: list[str]}] = []` (descriptions in English, tell the AI to group topics).
  - (Design said `{id,...}` on output; ruling: sections are identified by `position` within the round — PK is (round_id, position), no separate id.)

- [ ] **Step 1: Write the failing tests** in `tests/test_sections.py` (use `tests/helpers.py` patterns):
  - `test_create_with_sections_returns_them`: create yes/no with items ["Hotel","Camping","Kochen"], sections [("Unterkunft",0),("Essen",2)] → GET survey `round.sections == [{position:0,title:"Unterkunft",start:0},{position:1,title:"Essen",start:2}]`.
  - `test_no_sections_is_empty_list`.
  - `test_sections_for_pictures`.
  - `test_section_limits`: 11 sections → 422 `too_many_sections`; title "  " → `section_title_missing`; 61 chars → `section_title_too_long`; starts not ascending, negative or > len → `section_bad_start`.
  - `test_create_refuses_empty_section`: sections [("A",0),("B",0)] → `section_empty`, title "A"; also last section with start == len.
  - `test_draft_keeps_empty_section` and `test_send_draft_refuses_empty_section`.
  - `test_draft_blank_entries_keep_their_sections`: draft items ["a","","b","c"], sections [("X",0),("Y",2)] → stored items a,b,c, sections starts (0,1).
  - `test_send_again_with_new_sections`; `test_send_again_refuses_empty_section`.
  - `test_rename_section_open_round_does_not_ask_again`: submit, rename → no entry `changed_at`, submitter's status not "check".
  - `test_open_round_rename_needs_existing_positions`: unknown position → 409 `sections_fixed_while_open`.
  - `test_results_carry_sections_per_round`.
  - In `test_migrations.py`: 0005 upgrade creates `round_sections`, downgrade removes it.
  - In `test_survey_schema.py`: schema has `sections` with `maxItems == MAX_SECTIONS` and title `maxLength == MAX_SECTION_TITLE`; import fields guard updated.
- [ ] **Step 2: Run** `venv/bin/pytest tests/test_sections.py -q` → Expected: FAIL (no sections).
- [ ] **Step 3: Implement**: `_clean_sections(sections, length, *, filled: bool) -> list[Section]` in `surveys.py` (strip, limits, start order `0 <= s1 <= s2 ... <= length`, and when `filled`, each section non-empty, Refused `section_empty` with the first empty one's title). Drafts: remap starts across dropped blanks (new start = count of kept entries before the old start). Write sections in create, save_draft (replace), send_draft (check filled against stored), send_again; rename in edit_open_round. Views and results fill `sections`. Import model + `toFormState` field list (backend side only here).
- [ ] **Step 4: Run** `venv/bin/pytest -q` → Expected: all pass; `scripts/api-types.sh` then `git diff --stat frontend/` shows openapi.json/api.ts changed.
- [ ] **Step 5: Commit** `feat(sections): sections stored per round, in the API and the import schema`.

### Task 2: Frontend — form and import

**Files:**
- Create: `frontend/src/sections.ts`, `frontend/src/sections.test.ts`, `frontend/src/components/SectionHeading.tsx`
- Modify: `frontend/src/surveyForm.ts` (+ test), `frontend/src/surveyImport.ts` (+ test), `frontend/src/components/ItemListEditor.tsx`, `frontend/src/components/PairListEditor.tsx`, `frontend/src/pages/SurveyForm.tsx`, `frontend/src/locales/{de,en}.ts`, limits reading from the schema (where `maxItems` comes from)

**Interfaces:**
- Consumes: Task 1 schemas.
- Produces: `FormSection = {key: string; position: number | null; title: string; start: number}`; `FormState.sections: FormSection[]`; in `sections.ts`: `addSection(sections, length)`, `renameSection`, `removeSection`, `moveSection(sections, key, by)` (swap with neighbour heading's span keeps entries in place: moves the heading's start to the neighbouring boundary), `moveItem(items, sections, index, by)` → `{items, sections}` (at a heading boundary, shift the heading's start instead of swapping entries), `onItemAdded/onItemRemoved(sections, index)`, `groups(sections, length)` → `{section: FormSection | null, from, to}[]`. `Limits` gains `maxSections`, `maxSectionTitle`. New `FormError`s `too_many_sections`, `section_title_missing`, `section_title_too_long`, `section_empty`.

- [ ] **Step 1: Write failing tests** in `sections.test.ts`: `moveItem across heading` (items [a,b|c], move c up → section start 1→2, order unchanged); `moveItem within section swaps`; `removeSection keeps entries`; `onItemRemoved shifts later starts`; `groups with leading unsectioned entries`. In `surveyForm.test.ts`: `validate flags section_empty`, `validateDraft allows empty section`, `toBody new/again/draft carries sections`, `toBody edit sends renamed sections only`, `initialState again maps sections`. In `surveyImport.test.ts`: `imports sections after plain items`, `sections count toward maxItems`.
- [ ] **Step 2: Run** `cd frontend && npx vitest run src/sections.test.ts src/surveyForm.test.ts src/surveyImport.test.ts` → Expected: FAIL.
- [ ] **Step 3: Implement** helpers, state, validation, bodies, import; editors render a heading row (`SectionHeading`: title input, ↑ ↓ ✕) at each section start and "+ Abschnitt" next to "+ Punkt hinzufügen". Open round (`fixed`): heading titles editable, move/remove/add disabled.
- [ ] **Step 4: Run** `npm test && npm run lint && npx tsc -b` → Expected: all pass.
- [ ] **Step 5: Commit** `feat(sections): headings in the survey form and the JSON import`.

### Task 3: Answer page, results, browser test, docs

**Files:**
- Modify: `frontend/src/pages/Answer.tsx` (+ test), `frontend/src/components/ComparisonTable.tsx` (+ test), `frontend/src/locales/{de,en}.ts`, `e2e/playwright.config.ts` (testMatch), `README.md`
- Create: `e2e/tests/sections.spec.ts`

**Interfaces:**
- Consumes: `groups()` from Task 2, `RoundView.sections`, `RoundResult.sections`.

- [ ] **Step 1: Write failing tests**: Answer — `shows headings between entries`, `shortcut sets every entry of its section` (and not others), `shortcut marks unsaved`, `no shortcut for pictures`, `no shortcut before first heading`. ComparisonTable — `groups rows by latest section` (entry dropped in the latest round stays under the heading it had last), `no headings without sections`.
- [ ] **Step 2: Run** `npx vitest run src/pages/Answer.test.tsx src/components/ComparisonTable.test.tsx` → Expected: FAIL.
- [ ] **Step 3: Implement**: headings as `<h3>` between groups; shortcut row "Alle: Ja · Vielleicht · Nein" as a button group labelled with the section title for screen readers.
- [ ] **Step 4: Browser test** `sections.spec.ts`: author creates a survey with two sections, participant uses "Alle: Nein" on one and submits, author closes and sees the headings in results. Add `sections` to the desktop testMatch. README: a line on sections and the import's `sections`. Run `npm test`, `npx playwright test` (via the repo's e2e command) → Expected: pass.
- [ ] **Step 5: Commit** `feat(sections): headings and the all-same shortcut on the answer page, headings in results`.
