# Picture Surveys Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A second survey kind, "Bilder vergleichen": pairs of pictures, each participant picks the better one, with a private, categorised picture collection per person.

**Architecture:** One survey model with `kind`; pairs are items whose round entry points to two `Picture` rows (WebP BLOBs in SQLite, owned by a person, deduplicated by SHA-256). Picture bytes are served only after a visibility check. Links are fetched by the backend with public-address pinning. The frontend adds a kind choice, picture slots, a picker, a pair answer view, result cells and a "Meine Bilder" page.

**Tech Stack:** FastAPI, SQLAlchemy 2.1, Alembic (batch mode on SQLite), Pillow + pillow-heif, httpx (link fetch); React 19, Vite, Tailwind, i18next, vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-13-picture-surveys-design.md` (extends `docs/superpowers/specs/2026-12-13-family-survey-design.md`)

## Global Constraints

- Limits only in `backend/app/limits.py`: `MAX_QUESTION = 120`, `MAX_LABEL = 40`, `MAX_CATEGORY = 30`, `MAX_PAIRS = 20`, `MAX_UPLOAD_BYTES = 15 * 1024 * 1024`, `PICTURE_EDGE = 1600`, `THUMB_EDGE = 400`. The frontend reads the picture limits from `GET /api/config` (`picture_limits`), never its own copy. The existing stray-limit scan must keep passing (extend its pattern only if a new limit number would otherwise slip through).
- Kinds: `yes_no` | `pictures`. Answer values: `yes` | `maybe` | `no` for `yes_no`, `a` | `b` for `pictures`; any other value for the kind is 422 `answer_wrong_kind`.
- Default question: DE "Welches gefällt dir besser?", EN "Which one do you like better?" (prefilled in the form in the author's language; stored as typed).
- Stored pictures: WebP, quality 82, long side ≤ `PICTURE_EDGE`, thumbnail long side ≤ `THUMB_EDGE`, EXIF orientation applied, no metadata kept. `Image.MAX_IMAGE_PIXELS` stays at Pillow's default (decompression-bomb guard), and a `DecompressionBombError` maps to `picture_unreadable`.
- Picture ids are random UUID4 strings, checked like survey ids (`visibility._find` rules).
- Picture bytes: `GET /api/pictures/{id}[?size=thumb]`, `Content-Type: image/webp`, `Cache-Control: private, max-age=86400`; anything not visible → 404.
- Link fetch: http/https, ports 80/443, every resolved address public (refuse loopback, private, link-local, CGNAT 100.64/10, multicast, reserved, unspecified, IPv6 ::1, fc00::/7, fe80::/10, and IPv4-mapped forms of those), connect to the checked address with the original Host header and `sni_hostname`, ≤ 3 redirects each re-checked, 10 s total, stop past `MAX_UPLOAD_BYTES`, `User-Agent: family-survey`. Error codes: `link_not_allowed`, `link_failed`, `link_too_big`, `picture_unreadable`.
- Error codes (new): `question_empty`, `question_too_long`, `pairs_missing`, `too_many_pairs`, `pair_incomplete`, `pair_same_picture`, `pairs_duplicate`, `label_too_long`, `category_too_long`, `unknown_picture`, `picture_in_use`, `picture_unreadable`, `picture_too_big`, `answer_wrong_kind`, `pictures_fixed_while_open`, plus the link codes. Each has DE and EN text.
- Delete: `DELETE /api/surveys/{id}?pictures=delete` deletes, in the same transaction, the survey's pictures used by no other survey; without the parameter all pictures stay. `SurveyView.only_here_pictures` (author only, else null) is the count shown in the confirmation.
- Texts only via `t()`; test data with words in `*.test-helper.ts`; colours from the theme (check-texts / check-colors lint).
- Commits end with the session trailers; PR title with a conventional prefix.

## Review Focus

1. **A redirect or DNS answer into the home network** (e.g. a public URL that 302s to `http://192.168.1.1/`, or a host resolving to both a public and a private address): refused with `link_not_allowed`, never connected.
2. **A participant of a closed round, or someone never asked, requesting a picture id they learned** (from an old page or a guessed id): 404, the same as a missing picture; the owner always gets it.
3. **Creating or sending a survey with someone else's picture id**: `unknown_picture`, nothing stored.
4. **Deleting a survey with `pictures=delete` when one of its pictures is also used by another survey (open or closed, any round)**: that picture stays, the others go, and the other survey still shows it.
5. **A huge or malicious upload** (a 20000×20000 PNG under 15 MB, a truncated JPEG, an HTML page named .jpg, an animated GIF): refused with `picture_unreadable` or stored as its first frame; never a 500.

---

### Task 1: Pictures in the backend — model, migration, processing, collection API

**Files:**
- Modify: `backend/app/limits.py`, `backend/app/models.py`, `backend/app/schemas.py`, `backend/app/main.py`, `backend/app/users_api.py` (config), `frontend/nginx.conf`
- Create: `backend/app/migrations/versions/0002_pictures.py`, `backend/app/pictures.py`, `backend/app/pictures_api.py`
- Test: `tests/test_pictures.py`, `tests/test_migrations.py` (extend), `tests/picture_samples.py` (helpers that build sample images in memory with Pillow)

**Interfaces:**
- Produces:
  - `models.Picture(id: str uuid4, owner_id → users.id, label: str(MAX_LABEL) default "", category: str(MAX_CATEGORY) default "", created_at, sha256: str(64), content: LargeBinary, thumb: LargeBinary, width: int, height: int)`; unique `(owner_id, sha256)`.
  - `models.SurveyKind` enum (`yes_no`, `pictures`); `Survey.kind` (not null, server default `yes_no`), `Survey.question: str(MAX_QUESTION) | None`.
  - `RoundItem.picture_a_id`, `picture_b_id` (FK pictures.id, nullable, `ondelete=RESTRICT`), `label_a`, `label_b` (str(MAX_LABEL), nullable).
  - `AnswerValue` gains `A = "a"`, `B = "b"`.
  - `pictures.process(data: bytes) -> Processed(content: bytes, thumb: bytes, width: int, height: int, sha256: str)`; raises `Refused("picture_unreadable")` or `Refused("picture_too_big", max=MAX_UPLOAD_BYTES)`.
  - `pictures.add(db, owner: User, data: bytes, label: str = "") -> Picture` (returns the existing picture on same owner + sha256).
  - `pictures.normalise_category(db, owner: User, raw: str) -> str` (trim; matches an existing category of the owner case-insensitively and returns its spelling; refuses over `MAX_CATEGORY`).
  - `pictures.uses(db, picture: Picture) -> int` (distinct surveys whose round items reference it).
  - `pictures.visible(db, picture_id: str, viewer: Viewer) -> Picture` (owner, or participant of the **open** current round of a survey whose current round references it; else `NotFound`).
  - Routes: `POST /api/pictures` (multipart `file`, optional form `label`), `GET /api/pictures?category=&q=` → `list[PictureOut]`, `GET /api/pictures/categories` → `list[CategoryOut{name, count}]` plus uncategorised count, `GET /api/pictures/usage` → `{count, bytes}`, `PATCH /api/pictures/{id}` `{label?, category?}`, `DELETE /api/pictures/{id}`, `GET /api/pictures/{id}[?size=thumb]`.
  - `PictureOut{id, label, category, width, height, uses}`.
  - `ConfigOut.picture_limits: PictureLimits{max_question, max_label, max_category, max_pairs, max_upload_bytes}` from `limits.py`.

- [ ] **Step 1: Write the failing tests** in `tests/test_pictures.py`:
  - `test_upload_stores_webp_shrunk_upright_without_metadata`: a 3000×1000 JPEG with EXIF orientation 6 and GPS → response 201; stored `content` opens as WebP, size (≤1600 long side, rotated so height > width), no `exif` in `Image.open(...).info`; thumb long side ≤ 400.
  - `test_heic_is_accepted` (skip if `pillow_heif` cannot encode in the test env), `test_gif_keeps_first_frame`.
  - `test_same_picture_twice_returns_the_same_record`: two uploads of identical bytes → same id; label of the first kept.
  - `test_not_an_image_is_refused` (HTML bytes → 422 `picture_unreadable`), `test_truncated_jpeg_is_refused`, `test_decompression_bomb_is_refused` (PNG 20000×20000 single colour → 422), `test_too_big_is_refused` (> `MAX_UPLOAD_BYTES` → 413 `picture_too_big`).
  - `test_file_name_becomes_the_label` (`strand.jpg` → "strand"; a 60-char name cut to `MAX_LABEL`).
  - `test_category_joins_existing_spelling` ("Ferien" then " ferien " → "Ferien"), `test_category_too_long`.
  - `test_list_filters_by_category_and_label_search_newest_first`, `test_categories_with_counts`, `test_usage_counts_bytes`.
  - `test_collection_is_private`: Lena lists → none of Admin's; Lena GET/PATCH/DELETE Admin's picture → 404.
  - `test_delete_unused_picture`, `test_picture_bytes_owner_gets_them_with_headers` (content type, cache header), `test_thumb_size`.
  - `test_config_has_picture_limits_from_limits_py`.
  - In `tests/test_migrations.py`: `test_0002_keeps_existing_surveys_as_yes_no` — upgrade a database with a 0001 survey and answers to head; survey kind `yes_no`, answers intact.

- [ ] **Step 2: Run to verify they fail**
  Run: `venv/bin/pytest tests/test_pictures.py tests/test_migrations.py -q`
  Expected: errors (no `app.pictures`, no route) / migration test fails.

- [ ] **Step 3: Implement** the model changes, migration `0002_pictures` (Alembic `batch_alter_table` for `surveys`, `round_items`, `answers`; the answer enum gains `a`, `b`), `pictures.py` and `pictures_api.py` (router registered in `main.py`), `picture_limits` in config. Upload reads at most `MAX_UPLOAD_BYTES + 1` bytes from the stream. `frontend/nginx.conf`: `client_max_body_size 16m;` in `location /api/`.

- [ ] **Step 4: Run the tests** — `venv/bin/pytest -q` → all pass (existing 109 plus the new ones); `scripts/api-types.sh` regenerated.

- [ ] **Step 5: Commit** `feat: picture collection — upload, WebP processing, categories, private bytes`

### Task 2: Fetching a picture from a link

**Files:**
- Create: `backend/app/linkfetch.py`; Test: `tests/test_linkfetch.py`
- Modify: `backend/app/pictures_api.py` (route), `backend/requirements.txt` (`httpx==0.29.*`, pinned like the others)

**Interfaces:**
- Consumes: `pictures.add` (Task 1).
- Produces:
  - `linkfetch.fetch(url: str, *, resolve: Callable[[str, int], list[str]] = system_resolve, transport: httpx.BaseTransport | None = None) -> bytes`; raises `Refused("link_not_allowed" | "link_failed" | "link_too_big")`.
  - `linkfetch.is_public(address: str) -> bool`.
  - Route `POST /api/pictures/from-link` `{url}` → `PictureOut` (201).

- [ ] **Step 1: Write the failing tests** (a fake resolver and an `httpx.MockTransport`; no real network):
  - `test_is_public` parametrised: `8.8.8.8` True; `127.0.0.1`, `10.1.2.3`, `172.16.0.1`, `192.168.1.1`, `169.254.1.1`, `100.64.0.1`, `224.0.0.1`, `0.0.0.0`, `::1`, `fc00::1`, `fe80::1`, `::ffff:192.168.1.1` False.
  - `test_refuses_scheme_and_port` (`ftp://…`, `http://example.org:8080/x.jpg` → `link_not_allowed`).
  - `test_refuses_host_with_any_private_address` (resolver returns `[public, 192.168.1.5]` → `link_not_allowed`, transport never called).
  - `test_connects_to_the_checked_address_with_host_and_sni`: the transport sees request URL host = the resolved IP, `Host` header = original host, `request.extensions["sni_hostname"]` = original host (https).
  - `test_redirect_into_private_is_refused`, `test_more_than_three_redirects_fail`.
  - `test_stops_past_the_size_limit` (streamed body > limit → `link_too_big`), `test_timeout_is_link_failed`, `test_http_error_is_link_failed`.
  - `test_route_stores_fetched_picture` and `test_route_html_page_is_picture_unreadable` (via dependency override of the fetcher).

- [ ] **Step 2: Run** `venv/bin/pytest tests/test_linkfetch.py -q` → FAIL (no module).
- [ ] **Step 3: Implement** with httpx: manual redirect loop (`follow_redirects=False`), per hop: parse, check scheme/port, resolve, check every address, request `scheme://<ip>:<port><path>` with `Host` and `extensions={"sni_hostname": host}`, stream with a byte counter, overall deadline 10 s.
- [ ] **Step 4: Run** `venv/bin/pytest -q` → all pass.
- [ ] **Step 5: Commit** `feat: add a picture from a link, fetched only from public addresses`

### Task 3: Picture surveys in the rules and API

**Files:**
- Modify: `backend/app/surveys.py`, `backend/app/schemas.py`, `backend/app/surveys_api.py`, `backend/app/visibility.py` (only if needed)
- Test: `tests/test_picture_surveys.py`, `tests/test_visibility.py` (picture rows)

**Interfaces:**
- Consumes: `Picture`, `pictures.visible`, `pictures.uses` (Task 1).
- Produces:
  - `surveys.Pair(item_id: int | None, picture_a: str, picture_b: str, label_a: str, label_b: str)` dataclass.
  - `create_survey(db, author, title, items, participant_ids, *, kind="yes_no", question=None, pairs=None)`; `edit_open_round(..., question=None, labels: dict[int, tuple[str, str]] | None = None)`; `send_again(..., question=None, pairs=None)`.
  - Schemas: `SurveyIn` + `kind: SurveyKind = "yes_no"`, `question: str | None = None`, `pairs: list[PairIn] = []`; `PairIn{picture_a, picture_b, label_a = "", label_b = ""}`; `RoundEditIn` + `question`, `labels: list[PairLabelsIn{item_id, label_a, label_b}] | None`; `AgainIn` + `question`, `pairs: list[AgainPairIn{item_id | None, picture_a, picture_b, label_a, label_b}]`.
  - `SurveyView` + `kind`, `question`, `only_here_pictures: int | None`; `RoundItemOut` + `picture_a`, `picture_b`, `label_a`, `label_b` (null for yes/no); `ResultItem` + the same four.
  - `DELETE /api/surveys/{id}?pictures=delete`.

- [ ] **Step 1: Write the failing tests** in `tests/test_picture_surveys.py`:
  - `test_create_picture_survey` (kind, question trimmed, pairs in order, summary text "Strand / Berge", empty text when both labels empty).
  - Refusals, one test each: `question_empty`, `question_too_long`, `pairs_missing`, `too_many_pairs` (21), `pair_same_picture`, `pairs_duplicate` (same two pictures reversed), `label_too_long`, `unknown_picture` (another person's id and a random id — nothing stored).
  - `test_same_labels_on_different_pairs_are_fine`.
  - `test_yes_no_answers_refused_on_picture_survey` and the reverse → 422 `answer_wrong_kind`; `test_submit_needs_every_pair`.
  - `test_label_change_while_open_asks_again` (changed_at set, previous_text = old summary, needs_check true for a submitter); `test_question_change_does_not_ask_again`; `test_pictures_cannot_change_while_open` (`pictures_fixed_while_open`).
  - `test_send_again_keeps_item_when_pictures_unchanged_and_labels_change`; `test_send_again_new_item_when_a_picture_changes` (results: old item only in round 1, new item from round 2).
  - `test_send_again_swapping_a_and_b_makes_a_new_item` (spec allows refusing or remove + add; ruling: a swap counts as a picture change, so a new item — no answer flipping).
  - `test_delete_keeps_pictures_by_default`; `test_delete_with_pictures_removes_only_unshared` (one picture also in another survey's closed round stays and that survey's results still list it); `test_only_here_pictures_count` (author only; null for a participant).
  - In `tests/test_visibility.py`: picture bytes — owner 200; participant of the open round 200; same participant after close 404; someone never asked 404; a participant of survey X requesting a picture only in the author's collection 404; a picture from round 1 not used in the open round 2 → 404 for a round-2 participant.

- [ ] **Step 2: Run** `venv/bin/pytest tests/test_picture_surveys.py tests/test_visibility.py -q` → FAIL.
- [ ] **Step 3: Implement**: a `_clean_pairs(db, author, question, pairs)` beside `_clean`; branch on `survey.kind` in create/edit/send-again/submit; build views/results with picture fields; delete with optional picture removal in the same transaction (delete survey, flush, then delete each former picture whose `uses` is 0).
- [ ] **Step 4: Run** `venv/bin/pytest -q` → all pass; regenerate API types.
- [ ] **Step 5: Commit** `feat: picture surveys — pairs, a/b answers, identity across rounds, delete with pictures`

### Task 4: Frontend — creating a picture survey

**Files:**
- Create: `frontend/src/pictures.ts` (API calls), `frontend/src/components/PictureSlot.tsx`, `frontend/src/components/PicturePicker.tsx`, `frontend/src/components/PairListEditor.tsx`, tests beside each, `frontend/src/pictures.test-helper.ts`
- Modify: `frontend/src/surveyForm.ts` (kind, question, pairs in `FormState`, `validate` with picture limits, `toBody`), `frontend/src/pages/SurveyForm.tsx`, `frontend/src/users.ts` or config loader (picture limits), locales

**Interfaces:**
- Consumes: Task 1–3 routes and schemas (via regenerated `apiSchema.ts`).
- Produces:
  - `pictures.ts`: `uploadPicture(file: File | Blob, label?: string): Promise<PictureOut>`, `pictureFromLink(url: string)`, `listPictures(filter: {category?: string; q?: string})`, `pictureCategories()`, `patchPicture(id, {label?, category?})`, `deletePicture(id)`, `pictureUsage()`, `pictureUrl(id: string, size?: 'thumb'): string`.
  - `FormState` + `kind: 'yes_no' | 'pictures'`, `question: string`, `pairs: FormPair[]` with `FormPair{key, itemId: number | null, a: SlotValue | null, b: SlotValue | null}`, `SlotValue{pictureId, label, category}`.
  - `PictureSlot` props: `{value: SlotValue | null; onChange; limits: PictureLimits; side: 'A' | 'B'; pairNumber: number}`.

- [ ] **Step 1: Write the failing tests**:
  - `surveyForm.test.ts`: `validate` for pictures — question empty/too long, pairs missing, too many, a slot empty → `pair_incomplete`, same picture twice, duplicate pair reversed, label too long; `toBody('new')` sends `kind`, `question`, `pairs` with labels trimmed.
  - `PictureSlot.test.tsx`: choosing a file uploads and shows the picture with its label; a pasted image (a `paste` event with an image item) uploads; a link uploads via `pictureFromLink` and shows its error text on `link_not_allowed`; "Aus meinen Bildern" opens the picker; typing a category saves it to the picture (`patchPicture`); typing a label when the picture had none patches the picture's label too, otherwise only the slot.
  - `PicturePicker.test.tsx`: chips with counts filter, search filters by label, tapping a picture returns it.
  - `SurveyForm.test.tsx`: the kind choice shows in new mode only; choosing "Bilder vergleichen" shows the question prefilled with the default and one empty pair; "JSON importieren" hidden for pictures; saving sends the picture body.
- [ ] **Step 2: Run** `cd frontend && npx vitest run <the files>` → FAIL.
- [ ] **Step 3: Implement.** Slots show thumbnails via `pictureUrl(id, 'thumb')` (same-origin, allowed by the CSP). Limits come from config.
- [ ] **Step 4: Run** `npm test && npm run lint && npm run build` → pass.
- [ ] **Step 5: Commit** `feat: create picture surveys — slots (file, paste, link, collection), pairs, kind choice`

### Task 5: Frontend — answering, results, deleting

**Files:**
- Create: `frontend/src/components/PairChoice.tsx` (+ test), `frontend/src/components/DeleteSurveyDialog.tsx` (+ test) if the current delete confirmation is a `window.confirm`
- Modify: `frontend/src/pages/Answer.tsx`, `frontend/src/pages/Results.tsx`, `frontend/src/components/ComparisonTable.tsx`, `frontend/src/comparison.ts`, `frontend/src/pages/SurveyForm.tsx` (edit/again for pairs), locales

**Interfaces:**
- Produces: `PairChoice` props `{item: RoundItemOut; value: 'a' | 'b' | undefined; onChange; number: number}`; `comparison.ts` cell for pairs `{a: number; b: number; names: {a: PersonOut[]; b: PersonOut[]}}`.

- [ ] **Step 1: Write the failing tests**:
  - `PairChoice.test.tsx`: a radio group named "Paar 1: Strand oder Berge"; buttons named by label or "Bild A"/"Bild B"; clicking selects (aria-checked), clicking the selected one keeps it; arrow keys move the choice; the magnifier opens a full-screen view that Escape closes.
  - `Answer.test.tsx`: a picture survey shows the question and pairs; Submit disabled until every pair is chosen; sends `a`/`b`; a pair with changed labels shows "Geändert, vorher: «Strand / Berge»".
  - `comparison.test.ts` / `Results.test.tsx`: a pair row shows two thumbnails with labels; cells "3 : 1" with the larger side bold; a pair replaced in round 2 ends its row after round 1.
  - Edit and send-again forms for pictures: labels editable while open, slots locked while open with the hint; in send-again, a slot can be replaced.
  - Delete: the confirmation shows "Auch die Bilder löschen, die nur diese Umfrage verwendet (2)" unticked when `only_here_pictures > 0`, hidden at 0; ticking sends `?pictures=delete`.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4:** `npm test && npm run lint && npm run build` → pass.
- [ ] **Step 5: Commit** `feat: answer and compare picture surveys; delete with or without pictures`

### Task 6: "Meine Bilder", browser tests, docs

**Files:**
- Create: `frontend/src/pages/MyPictures.tsx` (+ test), `e2e/tests/pictures.spec.ts`, `e2e/fixtures/` two small JPEGs (generated, no third-party images)
- Modify: `frontend/src/App.tsx` (route `/pictures`), `frontend/src/pages/Home.tsx` (link), `e2e/playwright.config.ts` (desktop + phone match), `e2e/tests/axe.spec.ts` (answer page of a picture survey), `README.md`, `README_DOCKER.md` (backup before update, upload limit in the DSM proxy, outbound access check)

- [ ] **Step 1: Write the failing tests**:
  - `MyPictures.test.tsx`: usage line ("42 Bilder, 9 MB" from `pictureUsage`), chips and search, editing label and category saves, a used picture shows "in 2 Umfragen" and no delete, an unused one deletes after confirmation.
  - `e2e/tests/pictures.spec.ts`: the author creates a picture survey from two uploaded fixtures plus one picture picked from the collection (uploaded earlier in the test), sets a category, starts it; another person answers by tapping; the author sees "1 : 0"; a person not asked gets 404 for a picture URL from the page (via `request`).
  - Axe on the picture answer page in two themes; the phone layout check includes the picture answer page.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.**
- [ ] **Step 4: Run** `venv/bin/pytest -q`, `cd frontend && npm test && npm run lint && npm run build`, `cd e2e && npx playwright test` → all pass.
- [ ] **Step 5: Commit** `feat: Meine Bilder page; browser tests and docs for picture surveys`
