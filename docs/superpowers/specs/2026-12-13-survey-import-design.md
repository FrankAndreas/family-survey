# Survey import from JSON, with a downloadable schema (2026-12-13)

Worked out with Andreas in chat on 2026-12-13. Points marked **(my call)** were settled by Claude; the rest Andreas
decided.

## Why

The family plans in the family chat (Open WebUI). After a discussion ("vacation: what are our options?") someone
asks the AI to turn the result into a survey. The AI needs to know the exact format, and the survey app needs to
take the AI's answer in without retyping. Andreas wants **one source of truth** for the format, so the schema can't
fall behind as the survey evolves.

## Goals

- **"Copy for the AI"** copies a short instruction plus the JSON Schema to the clipboard, ready to paste into the
  chat. **"Download schema"** saves the same schema as `survey-import.schema.json`.
- **"Import JSON"** on "Neue Umfrage": paste the AI's answer (or pick a `.json` file) and the normal form is filled.
  Nothing is saved until the person presses Save, as usual.
- Pasted text is taken leniently: surrounding prose and the chat's code fences (```json … ```) are ignored. The
  first JSON object in the text is used **(my call: chats rarely answer with bare JSON)**.
- One survey per file: `title`, `items` (texts), optional `participants` as **names**. Known names are ticked
  (case-insensitive, trimmed). Unknown names don't stop the import: they're listed in a hint ("Nicht gefunden:
  Oma"). Errors (missing title, too many items, …) show in plain words, and the text stays in the box.
- Single source of truth: the format and its limits are defined once, in the backend. Everything else is generated
  from them.

## Non-goals

- Export of an existing survey as JSON; importing several surveys from one file; importing into "send again" or edit.
- Talking to the chat directly (no API between the apps). Copy and paste is the bridge.
- Accepting participant ids, rounds, answers or authors in the file.

## Anti-goals

- A schema that disagrees with what Save accepts.
- An import that saves anything by itself, or that silently drops content (an item over the limit is an error, not
  cut short).

## Approaches considered

1. **All in the frontend** (static schema file, parsing and checks in the page). The smallest, but the limits would
   live in three places (backend, form, schema file). Rejected by Andreas: no single source of truth.
2. **Backend defines the format and generates the schema; the page reads and checks with it (chosen).** One model
   and one constants file in the backend; the form and the import take their limits from the served schema.
3. **Backend does the whole import** (`POST /api/surveys/import`). All logic on the server, but the most code and a
   round trip for something nothing is saved by. Not needed for a single source of truth.

## Design

### Backend: the single source

- `backend/app/limits.py`: `MAX_TITLE = 120`, `MAX_ITEM = 200`, `MAX_ITEMS = 30`, `MIN_ITEMS = 1`. `surveys.py` imports
  them instead of defining its own.
- `schemas.SurveyImport` (Pydantic): `title: str` (`max_length=MAX_TITLE`, `min_length=1`), `items: list[str]`
  (`min_length=MIN_ITEMS`, `max_length=MAX_ITEMS`, each `max_length=MAX_ITEM`, `min_length=1`),
  `participants: list[str] = []`. Field descriptions are written for an AI reader, in English **(my call: models
  follow English schema text best; the survey content itself stays in the family's language)**: e.g. "One
  yes/maybe/no question or option per entry, in the language of the conversation".
- `GET /api/survey-schema` (behind the hub login like every route): `SurveyImport.model_json_schema()` plus
  `"$schema": "https://json-schema.org/draft/2020-12/schema"`, `"$id": "family-survey/survey-import/v1"`, a
  `"title"` and a `"description"` that tells the AI to answer with one JSON object only. Cached by the browser for
  an hour **(my call)**.
- Duplicate items (case-insensitive) and whitespace-only texts can't be stated in JSON Schema precisely. The schema
  description mentions them; the page checks them as the form does today.

### Guards (so it stays current)

- Test: every field `SurveyIn` accepts is in `SurveyImport`, except `participants` (ids there, names here). A new
  survey field fails CI until the import has it too.
- Test: the served schema's `maxLength` / `maxItems` / `minItems` equal the `limits.py` constants, and `surveys._clean`
  refuses exactly one past each limit.
- The model is part of the API description, so CI's existing `check-types` step fails while `frontend/openapi.json`
  is out of date.

### Frontend

- `surveySchema.ts`: loads `/api/survey-schema` once per page load and exposes `limits()` (`maxTitle`, `maxItem`,
  `maxItems`, `minItems`, read from the schema) and the raw schema text.
- `surveyForm.ts` drops its own `MAX_*` constants; `validate()` takes the limits from `surveySchema.ts`. The form
  waits for the schema before it checks limits (a short loading state if it isn't there yet).
- `surveyImport.ts` (pure): `extractJson(text) -> unknown` (strips code fences and prose, takes the first balanced
  `{…}`), `toFormState(data, people, limits) -> { state, unknownNames, errors }`, using the same error codes as the
  form (`title_empty`, `item_too_long`, …) plus `import_not_json` and `import_bad_shape`.
- On "Neue Umfrage": a secondary button **"JSON importieren"** opens a dialog (the existing `Modal`) with a text area,
  a file picker, **"Für die KI kopieren"** and **"Schema herunterladen"**. "Übernehmen" fills the form and closes the
  dialog. Unknown names show as a hint above the people picker.
- The copied instruction (both languages, in the person's language): "Erstelle aus unserem Gespräch eine Umfrage als
  JSON nach diesem Schema. Antworte nur mit dem JSON." followed by the schema.

### Tests

- Backend: the two guard tests above; the route needs a login (401 without) and returns the `$id` and limits.
- Frontend (vitest): `extractJson` with a fenced block, prose around it, bare JSON, no JSON; `toFormState` with known,
  unknown and differently-cased names, over-long items, too many items, duplicates; the dialog fills the form and
  shows unknown names; the form's limits come from the schema (a schema with `maxItems: 3` makes a 4th item an
  error).
- e2e: paste a fenced JSON answer, the form is filled, Save creates the survey.

## Left to the builder

- Exact dialog layout and wording within the family look.
- Whether the copy button falls back to selecting the text when the clipboard API is unavailable (it should not
  fail silently).
