# Survey drafts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Authors can save a new survey unfinished as a draft ("Entwurf"), visible only to them, and send it later.

**Architecture:** A draft is a survey whose only round (number 1) has `opened_at IS NULL` and no participants. Visibility
already goes by participants and author, so nobody else can reach a draft or its pictures. New rules `save_draft` /
`send_draft`; every rule that acts on an open round refuses a draft. The survey form gets a draft mode and two buttons.

**Tech Stack:** FastAPI, SQLAlchemy 2.1, Alembic (SQLite); React 19, react-router, i18next, vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-13-survey-drafts-design.md`

## Global Constraints

- A draft never has participants; `send_draft` is the only way participants get into round 1 of a draft.
- Saving a draft checks only limits: title ≤ MAX_TITLE (may be empty), item ≤ MAX_ITEM, ≤ MAX_ITEMS items, item texts
  unique (case-insensitive, blank ones ignored), question ≤ MAX_QUESTION, ≤ MAX_PAIRS pairs, labels ≤ MAX_LABEL, pictures
  must be the author's own. Limits only from `backend/app/limits.py` (frontend: from the served schema / config).
- Sending checks exactly what `create_survey` checks today, plus ≥ 1 participant; a failed send changes nothing.
- On a draft, close / edit round / send again / submit / results → 409 `not_sent_yet`. Draft routes on a sent survey →
  409 `already_sent`. Non-authors get 404 for everything about a draft.
- Texts German and English, no visible words in `.tsx` outside the locales (check-texts).
- Database head becomes `0004` (`database_setup.HEAD` and `tests/test_migrations.py`).

## Review Focus

1. **Two tabs:** the draft sent from one tab, then saved from the other → `already_sent`, the sent survey unchanged.
2. **Sending an unfinished draft** (no title, blank item, pair with one picture) → the specific error, draft unchanged
   (re-read it after the failed send).
3. **Switching kind in a draft** (yes/no with items → pictures) → old items gone, no orphan `items` rows.
4. **A picture only in a draft** → "Meine Bilder" shows it used once and refuses deleting it; deleting the draft with
   the box ticked removes it.
5. **The author's "Meine Umfragen" list and sort** never include drafts (their `opened_at` is NULL and would break the
   sort).

---

### Task 1: Drafts in the backend

**Files:**
- Create: `backend/app/migrations/versions/0004_drafts.py` (`rounds.opened_at` nullable, batch mode)
- Modify: `backend/app/models.py` (`Round.opened_at` nullable, comment: NULL = draft), `backend/app/database_setup.py`
  (`HEAD = "0004"`), `backend/app/surveys.py`, `backend/app/surveys_api.py`, `backend/app/schemas.py`,
  `frontend/openapi.json` + generated types (`scripts/api-types.sh`)
- Test: `tests/test_drafts.py` (new), `tests/test_migrations.py`, `tests/test_visibility.py`

**Interfaces:**
- Produces (rules, `surveys.py`):
  - `is_draft(survey: Survey) -> bool` (round 1 with `opened_at is None`)
  - `save_draft(db, author: User, survey: Survey | None, *, kind: str, title: str, items: list[str], question: str | None, pairs: list[Pair]) -> Survey`
    — `survey=None` creates; otherwise replaces title/kind/question and all round items (delete old `Item` rows).
    `Pair.picture_a/_b` may be None in a draft.
  - `send_draft(db, survey: Survey, participant_ids: list[int]) -> Survey` — runs the same cleaning/checks as
    `create_survey` (share them: extract `_checked_content(db, author, kind, title, items, question, pairs)` used by both),
    adds participants, sets `opened_at = created_at = now`.
  - `_open_round` raises `Conflict("not_sent_yet")` for a draft; `send_again` and `submit` therefore refuse too
    (send_again checks `is_draft` before its `round_open` check).
- Produces (API):
  - `POST /api/drafts` body `DraftIn` {title: str = "", kind, items: list[str] = [], question: str|None, pairs: list[DraftPairIn]} → 201 `CreatedOut`
  - `PUT /api/drafts/{id}` body `DraftIn` → `SurveyView`; 404 for non-authors (`visibility.load_as_author`), 409 `already_sent`
  - `POST /api/drafts/{id}/send` body {participants: list[int]} → `SurveyView`
  - `DraftPairIn`: like `PairIn` but `picture_a`/`picture_b` optional
  - `SurveyView.draft: bool`; `RoundView.opened_at: datetime | None`
  - `HomeOut.drafts: list[DraftRow]` {id, title, kind, size (items or pairs count)}, newest `created_at` first;
    `mine` and `to_answer` exclude drafts
  - `GET /api/surveys/{id}/results` → 409 `not_sent_yet` for a draft; `DELETE /api/surveys/{id}` works for drafts as is

- [ ] **Step 1: Write the failing tests** in `tests/test_drafts.py` (use the helpers in `tests/helpers.py` /
  `api_setup.py` as `test_api.py` does):
  - `test_save_unfinished_draft`: POST /api/drafts with title "" and items ["Zoo", ""]→ 201; GET shows `draft: true`, no participants, the items.
  - `test_draft_limits_still_apply`: a 31-item draft → 400 `too_many_items`; duplicate items → 400 `items_duplicate`; another person's picture → refused as in create.
  - `test_draft_pair_with_one_picture`: a picture draft with one pair having only picture_a saves.
  - `test_draft_invisible_to_others`: another person gets 404 on GET survey, PUT draft, send, results, answers, and on the draft's picture file.
  - `test_draft_not_on_anyones_start_page`: the draft is in the author's `drafts`, not in `mine` nor anyone's `to_answer`.
  - `test_send_checks_everything_and_keeps_draft`: send with title "" → 400 `title_empty`; with no participants → 400 `participants_missing`; a pair missing a picture → `pair_incomplete`; after each the draft is unchanged and still `draft: true`.
  - `test_send_opens_round_one`: send with a participant → `draft: false`, opened_at set, the survey on the participant's start page.
  - `test_open_round_actions_refuse_draft`: close, PATCH round, POST rounds (send again), PUT answers, GET results → 409 `not_sent_yet`.
  - `test_draft_routes_refuse_sent_survey`: PUT draft and send on a sent survey → 409 `already_sent`.
  - `test_switch_kind_in_draft`: yes/no draft with 2 items saved as pictures → no `items` rows left from before (count `Item` for the survey).
  - `test_picture_in_draft_counts_as_used`: picture list shows uses 1; DELETE picture refused; delete the draft with pictures → picture gone.
  - `tests/test_migrations.py`: head 0004; a database at 0003 with an open and a closed survey upgrades with both unchanged.

- [ ] **Step 2: Run and see them fail**
  Run: `venv/bin/pytest tests/test_drafts.py tests/test_migrations.py -q`
  Expected: FAIL (404 for /api/drafts, head 0003).

- [ ] **Step 3: Implement** migration, model, rules, schemas, routes as in Interfaces. In `home`, skip drafts in both
  loops before touching `opened_at`. Add `not_sent_yet` / `already_sent` to `errors`' known codes if they are listed.

- [ ] **Step 4: Run the whole backend suite**
  Run: `venv/bin/pytest -q`
  Expected: all pass.

- [ ] **Step 5: Regenerate API types and commit**
  Run: `scripts/api-types.sh` then `cd frontend && npm run check-types`
  ```bash
  git add backend tests frontend/openapi.json frontend/src/apiSchema.ts
  git commit -m "feat(drafts): save surveys as drafts and send them later (backend)"
  ```

### Task 2: Drafts in the pages

**Files:**
- Modify: `frontend/src/surveyForm.ts` (`Mode` gains `'draft'`; `validateDraft`; `toDraftBody`), `frontend/src/pages/SurveyForm.tsx`,
  `frontend/src/pages/Home.tsx`, `frontend/src/App.tsx` (route `s/:id/draft`), `frontend/src/surveys.ts` survey calls
  (`createDraft`, `saveDraft`, `sendDraft`), `frontend/src/locales/de.ts`, `en.ts`
- Test: `frontend/src/surveyForm.test.ts`, `frontend/src/pages/SurveyForm.test.tsx`, `frontend/src/pages/Home.test.tsx`

**Interfaces:**
- Consumes: Task 1's routes and `SurveyView.draft`, `HomeOut.drafts`.
- Produces: `validateDraft(state: FormState, limits: Limits, picture?: PictureLimits): FormError[]` — only
  `title_too_long`, `item_too_long`, `too_many_items`, `items_duplicate` (blank ones ignored), `question_too_long`,
  `too_many_pairs`, `label_too_long`, `category_too_long`. `toDraftBody(state): DraftIn` (incomplete pairs keep null pictures).

Behaviour:
- `/new` and `/s/:id/draft`: buttons **"Entwurf speichern"** and **"Senden"**. The people picker is hidden until
  "Senden" is pressed once; then it shows, and pressing "Senden" again runs `validate` (the full check) and sends. In
  `/new`, "Senden" with people chosen first saves the draft then sends it (two calls) — **or** creates directly with
  `POST /api/surveys`; use the direct create for `/new` (one call, today's path) and `sendDraft` for an existing draft.
- "Entwurf speichern" on `/new` creates the draft and replaces the URL with `/s/:id/draft`; on a draft it saves in place
  and shows "Gespeichert." for 3 s. The unsaved-changes guard is cleared after a save.
- A draft opened at `/s/:id/draft` that is already sent → redirect to `/s/:id/results`; `/s/:id/edit` or `/again` on a
  draft → redirect to `/s/:id/draft`.
- Draft form shows "Löschen" (existing `DeleteSurveyDialog`); after deleting → home.
- Kind switch stays available in draft mode.
- Home: section **"Entwürfe"** (`aria-labelledby="drafts"`) above "Für dich offen", only when there are drafts; rows
  "title or Ohne Titel", "Entwurf · N Punkte" / "Entwurf · Bilder", linking to `/s/:id/draft`. The empty-state check
  counts drafts too.
- Texts (de / en): `form.saveDraft` "Entwurf speichern" / "Save draft", `form.send` "Senden" / "Send",
  `form.draftTitle` "Entwurf" / "Draft", `form.saved` "Gespeichert." / "Saved.", `form.choosePeopleToSend`
  "Wähle, wer die Umfrage bekommt." / "Choose who gets the survey.", `home.drafts` "Entwürfe" / "Drafts",
  `home.untitled` "Ohne Titel" / "Untitled", `home.draftItems` "Entwurf · {{count}} Punkte" / "Draft · {{count}} items"
  (plural forms), `home.draftPictures` "Entwurf · Bilder" / "Draft · pictures", `errors.not_sent_yet`, `errors.already_sent`.

- [ ] **Step 1: Write the failing tests**
  - surveyForm.test: `validateDraft` passes an empty state; flags a 31st item, duplicates, an over-long title; ignores blank items and missing people; `toDraftBody` keeps a pair with one picture as `picture_b: null`.
  - SurveyForm.test: on `/new` the people picker is not shown; "Entwurf speichern" with a blank title calls `createDraft` and lands on `/s/d1/draft`; "Senden" shows the picker, and with nobody ticked shows the participants error without calling anything; on `/s/d1/draft`, "Senden" with a person calls `sendDraft('d1', [id])` and goes to the results page; a sent survey at `/s/s1/draft` redirects to results; leaving after a save doesn't ask.
  - Home.test: drafts section with "Ohne Titel" and "Entwurf · 2 Punkte", linking to `/s/d1/draft`; no section without drafts; empty state not shown when only drafts exist.
- [ ] **Step 2: Run and see them fail**
  Run: `cd frontend && npx vitest run src/surveyForm.test.ts src/pages/SurveyForm.test.tsx src/pages/Home.test.tsx`
  Expected: FAIL.
- [ ] **Step 3: Implement** as above.
- [ ] **Step 4: Run all frontend checks**
  Run: `cd frontend && npx vitest run && npm run lint && npm run check-types && npx tsc -b`
  Expected: all pass.
- [ ] **Step 5: Commit**
  ```bash
  git add frontend
  git commit -m "feat(drafts): save drafts and send them from the form; drafts on the start page"
  ```

### Task 3: Browser test and docs

**Files:**
- Create: `e2e/tests/drafts.spec.ts`
- Modify: `README.md` (feature list: drafts), `README_DOCKER.md` ("Updating to drafts": migration 0004 only relaxes a
  column; the usual backup is enough)

- [ ] **Step 1: Write the browser test** `drafts.spec.ts`: the author starts a yes/no survey with a title and one item,
  saves it as a draft, goes home, sees it under "Entwürfe"; a second person's start page doesn't show it and the
  draft's URL shows "not found"; the author reopens it, adds an item, presses "Senden", ticks the second person, sends;
  the second person answers it. Include the axe check the other specs use.
- [ ] **Step 2: Run it**
  Run: `cd e2e && E2E_PYTHON=../venv/bin/python HUB_PYTHON=../../family-hub/venv/bin/python npx playwright test`
  Expected: all pass.
- [ ] **Step 3: Docs and commit**
  ```bash
  git add e2e README.md README_DOCKER.md
  git commit -m "test(drafts): browser test; docs"
  ```
