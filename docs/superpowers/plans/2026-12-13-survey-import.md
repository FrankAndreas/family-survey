# Survey import Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Import a new survey from JSON (pasted chat answer or file), with the JSON Schema served by the backend as the
single source of truth for the format and its limits.

**Architecture:** The backend defines the limits (`limits.py`) and an import model (`SurveyImport`), and serves its
generated JSON Schema at `GET /api/survey-schema`. The frontend loads that schema once. The form and the import read
their limits from it. Import is pure functions plus a dialog on "Neue Umfrage" that fills the existing form.

**Tech Stack:** FastAPI, Pydantic v2, pytest; React 19, vitest + Testing Library (jsdom opt-in per file), Playwright.

**Spec:** `docs/superpowers/specs/2026-12-13-survey-import-design.md`

## Global Constraints

- Limits live only in `backend/app/limits.py`: `MAX_TITLE = 120`, `MAX_ITEM = 200`, `MAX_ITEMS = 30`, `MIN_ITEMS = 1`.
  No other file in the backend or frontend may hard-code them.
- Schema `$id` is exactly `family-survey/survey-import/v1`; `$schema` is `https://json-schema.org/draft/2020-12/schema`.
- Download filename: `survey-import.schema.json`.
- Error codes reuse the form's (`title_empty`, `title_too_long`, `items_missing`, `item_empty`, `item_too_long`,
  `too_many_items`, `items_duplicate`), plus `import_not_json` and `import_bad_shape`.
- Limits count code points (`len()` in Python, `[...text].length` in TS).
- German first, English per person. Every text goes in both locales. Swiss spelling, no ß.
- Colours only through theme roles. Test people: Admin, Lena, Tim, Mia.
- Nothing is saved by the import. Only Save creates the survey.
- CSRF header `X-Requested-With: survey` (unchanged). PR titles use conventional prefixes.

## Review Focus

1. **A chat answer with two JSON blocks, or `{` inside prose before the JSON:** `extractJson` takes the first
   *parseable* balanced object, skipping a candidate that fails to parse. Test in Task 2.
2. **An item over the limit:** the import shows `item_too_long` and keeps the text. It never truncates. Test in Task 2.
3. **The schema hasn't loaded yet, or failed to load, when the person presses Save:** Save is disabled while it
   loads. If loading failed, an error with a retry is shown, never a form that skips its limit checks. Test in Task 2.
4. **Names with different case or spaces ("  lena "), and two people with the same name in different case:** matched
   case-insensitively after trimming, and each name ticks one person. Test in Task 2.
5. **The clipboard API is unavailable (http at home, older Safari):** copying falls back to showing the text selected
   in a read-only box, with a hint to copy by hand. It never fails silently. Test in Task 3.

---

### Task 1: Backend: limits, import model, schema route, guards

**Files:**
- Create: `backend/app/limits.py`, `tests/test_survey_schema.py`
- Modify: `backend/app/surveys.py` (import the constants from `limits`, delete its own), `backend/app/models.py` (`String(MAX_TITLE)`, `String(MAX_ITEM)` for `Survey.title`, `RoundItem.text`, `RoundItem.previous_text`; the migration file keeps its literals, as migrations are frozen history), `backend/app/schemas.py`
  (`SurveyImport`), `backend/app/surveys_api.py` (route), `frontend/openapi.json` + `frontend/src/apiSchema.ts` (via
  `scripts/api-types.sh`)

**Interfaces:**
- Produces: `GET /api/survey-schema` → a JSON object with `$schema`, `$id`, `title`, `description`,
  `type: "object"`, `properties.title` (`minLength: 1`, `maxLength: 120`), `properties.items` (`minItems: 1`,
  `maxItems: 30`, `items.maxLength: 200`, `items.minLength: 1`), `properties.participants` (array of strings, not
  required), `required: ["title", "items"]`, `additionalProperties: false`. Response header
  `Cache-Control: private, max-age=3600`.
- `schemas.SurveyImport` with `model_config = ConfigDict(extra="forbid")`. Field descriptions are written in English
  for an AI reader. The top-level description says to answer with one JSON object only, that items are yes/maybe/no
  options in the conversation's language, and that items must differ and not be blank.

- [ ] **Step 1: Write the failing tests** in `tests/test_survey_schema.py`:
  - `test_schema_needs_login`: no headers → 401.
  - `test_schema_has_id_and_limits`: with `login(client)` → 200, `$id == "family-survey/survey-import/v1"`, and the
    numbers above equal `limits.MAX_TITLE`, `MAX_ITEM`, `MAX_ITEMS`, `MIN_ITEMS` (compare against the constants, not
    literals).
  - `test_schema_is_cached_an_hour`: the `Cache-Control` header is `private, max-age=3600`.
  - `test_import_covers_every_create_field`: `set(SurveyIn.model_fields) - {"participants"} <=
    set(SurveyImport.model_fields)`, and `"participants" in SurveyImport.model_fields`.
  - `test_rules_refuse_one_past_each_limit`: `surveys._clean("x" * limits.MAX_TITLE, ["a"])` passes; `+1` raises
    `title_too_long`; the same for an item at `MAX_ITEM` / `+1` and for `MAX_ITEMS` / `+1` items.
  - `test_no_other_copies_of_the_limits`: a text scan of `backend/app/*.py` (not `migrations/`), except `limits.py`,
    for the regex `\b(120|200|30)\b` → none. `test_migrations` still passes, because the column lengths are the same.
- [ ] **Step 2:** Run `venv/bin/pytest tests/test_survey_schema.py -v`. Expected: FAIL (no `limits` module, no route).
- [ ] **Step 3:** Implement `limits.py`, switch `surveys.py` to it, add `SurveyImport` and the route. The route
  builds `SurveyImport.model_json_schema()` and adds `$schema`, `$id`, `title` ("Family survey import") and
  `description`.
- [ ] **Step 4:** Run `venv/bin/pytest` (whole suite). Expected: PASS. Then run `scripts/api-types.sh` and
  `cd frontend && npm run lint`. Expected: clean.
- [ ] **Step 5: Commit** `feat: survey import schema served from one source of limits`.

### Task 2: Frontend: limits from the schema, import logic

**Files:**
- Create: `frontend/src/surveySchema.ts`, `frontend/src/surveyImport.ts`, tests `surveySchema.test.ts`,
  `surveyImport.test.ts`
- Modify: `frontend/src/surveyForm.ts` (drop `MAX_*`; `validate(state, limits)`), `surveyForm.test.ts`,
  `pages/SurveyForm.tsx` (load the limits; Save disabled while they load; error + retry if loading fails)

**Interfaces:**
- `surveySchema.ts`:
  - `type Limits = { maxTitle: number; maxItem: number; maxItems: number; minItems: number }`
  - `loadSchema(): Promise<{ schema: object; text: string; limits: Limits }>`: fetches `/api/survey-schema` through
    the `api` instance once per page load (memoised promise; a failed load is forgotten so a retry can fetch again).
  - `limitsOf(schema: object): Limits` reads `properties.title.maxLength`, `properties.items.items.maxLength`,
    `properties.items.maxItems` and `properties.items.minItems`. It throws if any is missing, so a broken schema is
    noticed and never yields `undefined` limits.
- `surveyForm.ts`: `validate(state: FormState, limits: Limits): FormError[]`. No other signature changes.
- `surveyImport.ts`:
  - `extractJson(text: string): unknown | undefined`: strips ``` fences, scans for balanced `{…}` candidates (string-
    and escape-aware), returns the first that `JSON.parse`s.
  - `type ImportResult = { state: FormState | null; unknownNames: string[]; errors: FormError[] }`
  - `toFormState(text: string, people: PersonOut[], limits: Limits): ImportResult`. `import_not_json` when there's no
    object; `import_bad_shape` when `title` isn't a string, `items` isn't an array of strings, or `participants` isn't
    an array of strings. Otherwise it builds a `new`-mode `FormState` (fresh item keys, `itemId: null`), runs
    `validate` and returns its errors with the state. Names are matched with trimmed, `toLocaleLowerCase()`
    comparison, first match only, each person at most once. Unmatched names go in `unknownNames` (as written,
    trimmed).

- [ ] **Step 1: Write the failing tests:**
  - `surveySchema.test.ts`: `limitsOf` reads all four from a sample schema; it throws on a schema missing
    `maxItems`; `loadSchema` fetches once for two calls, and fetches again after a failed first call.
  - `surveyForm.test.ts`: existing limit tests pass `limits` (120/200/30/1), and a new case with `maxItems: 3` makes
    a 4th item `too_many_items`.
  - `surveyImport.test.ts`:
    - `extractJson` on a fenced block, on prose before and after, on bare JSON, on text with a stray `{` before the
      real JSON (Review Focus 1), on two objects (first wins), and on no JSON (`undefined`);
    - `toFormState` with known names, "  lena " matching Lena, an unknown "Oma" in `unknownNames`, an item over
      `maxItem` giving `item_too_long` with the text kept (Review Focus 2), 31 items giving `too_many_items`, a
      duplicate giving `items_duplicate`, `items` as a string giving `import_bad_shape`, and plain prose giving
      `import_not_json`.
  - `pages/SurveyForm.test.tsx`: Save is disabled while `loadSchema` is pending; a rejected `loadSchema` shows an
    error and a retry button that loads again (Review Focus 3).
- [ ] **Step 2:** Run `cd frontend && npm test`. Expected: FAIL.
- [ ] **Step 3:** Implement. `SurveyForm.tsx` gets the limits from `loadSchema()` and passes them to `validate`.
- [ ] **Step 4:** Run `npm test && npm run lint`. Expected: PASS. `grep -rn "120\|200" frontend/src --include=*.ts
  --include=*.tsx | grep -v test | grep -v apiSchema` shows no limit literals.
- [ ] **Step 5: Commit** `feat: form limits come from the served schema; import parsing`.

### Task 3: Frontend: import dialog, copy and download, browser test

**Files:**
- Create: `frontend/src/components/ImportDialog.tsx`, `frontend/src/components/ImportDialog.test.tsx`
- Modify: `pages/SurveyForm.tsx` (button "JSON importieren" in `new` mode only; unknown-names hint above the people
  picker), `locales/de.ts`, `locales/en.ts`, `e2e/tests/survey.spec.ts` (or a new `import.spec.ts` added to the
  desktop project's `testMatch`)

**Interfaces:**
- `<ImportDialog open onClose people limits schemaText onImport(result: ImportResult) />`: uses `components/Modal`.
  It contains a text area, a file input (`accept="application/json,.json"`, read with `file.text()` into the text
  area), "Übernehmen" (runs `toFormState`; errors show inline and the dialog stays open with the text kept; on success
  it calls `onImport` and closes), "Für die KI kopieren" and "Schema herunterladen".
- Copy text (person's language) is the instruction line followed by a blank line and `schemaText` (pretty-printed).
  DE: "Erstelle aus unserem Gespräch eine Umfrage als JSON nach diesem Schema. Antworte nur mit dem JSON." EN: "Turn
  our conversation into a survey as JSON following this schema. Answer with the JSON only."
- Download: a `Blob` of the pretty-printed schema, `type: application/json`, filename `survey-import.schema.json`,
  through a temporary object URL.

- [ ] **Step 1: Write the failing tests** (`ImportDialog.test.tsx`, jsdom):
  - Pasting a fenced JSON answer and pressing "Übernehmen" calls `onImport` with the state and `unknownNames`.
  - Bad input shows `import_not_json` text, keeps the text and doesn't call `onImport`.
  - A chosen file fills the text area.
  - "Für die KI kopieren" calls `navigator.clipboard.writeText` with the instruction plus the schema. With
    `navigator.clipboard` undefined, a read-only box with the selected text and a "copy by hand" hint appears
    (Review Focus 5).
  - "Schema herunterladen" creates a Blob URL and clicks a link with `download="survey-import.schema.json"`.
  - In `SurveyForm.test.tsx`: the button exists in `new` mode only; after import the form shows the title, items and
    ticked people, and the hint lists "Oma".
- [ ] **Step 2:** Run `cd frontend && npm test`. Expected: FAIL.
- [ ] **Step 3:** Implement the dialog, the button, the hint and the texts.
- [ ] **Step 4:** Run `npm test && npm run lint && npm run build`. Expected: PASS.
- [ ] **Step 5: Write the e2e test:** the author opens "Neue Umfrage" → "JSON importieren", pastes
  ```` ```json\n{"title":"Ferien","items":["Meer","Berge"],"participants":["<lena's generated name>","Oma"]}\n``` ````
  → the form shows "Ferien", both items and Lena ticked, and the hint names Oma → Save → the results page shows the
  survey. Run `cd e2e && E2E_PYTHON=../venv/bin/python HUB_PYTHON=$HOME/work/family-hub/venv/bin/python npx playwright
  test`. Expected: all pass.
- [ ] **Step 6:** README: one line under Features about importing from the family chat via the schema.
- [ ] **Step 7: Commit** `feat: import a survey from JSON (chat answer or file), copy and download the schema`.
