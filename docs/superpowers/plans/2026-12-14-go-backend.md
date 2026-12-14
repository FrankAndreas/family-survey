# Survey backend in Go — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Go backend in `backend-go/` that replaces the Python one byte-for-byte at the API, on the same SQLite file, with every Python test ported and the browser tests green against it.

**Architecture:** Huma v2 on `net/http` (`humago` adapter) generates `openapi.json` and validation from Go types; sqlc generates typed query functions from plain SQL over `mattn/go-sqlite3`; govips (libvips) processes pictures. The Python backend stays untouched and remains the reference: every behaviour question is answered by reading `backend/app/` and `tests/`.

**Tech Stack:** Go (current stable, ≥ 1.26), Huma v2, sqlc, mattn/go-sqlite3, govips v2 (libvips ≥ 8.15 with HEIF), `log/slog`, standard `testing` + `net/http/httptest`.

**Spec:** `docs/superpowers/specs/2026-12-14-go-backend-design.md`

## Global Constraints

- The Python backend (`backend/`, `tests/`, its Dockerfile and image) is not changed by any task. It is the reference implementation: when this plan and the Python code disagree on behaviour, the Python code wins (spec: "drop-in replacement").
- No new features, no behaviour changes, no schema changes (spec: feature freeze; schema = Alembic head `0005`).
- Error body: `{"detail": "<code>"}` or `{"detail": {"code": "<code>", <params>}}` exactly as `backend/app/errors.py:detail` builds it. 422 from request validation: `{"detail": [ {"type", "loc", "msg"} … ]}`, never echoing sent values; where Pydantic emits `Value error, <code>` the Go `msg` contains exactly `Value error, <code>`.
- Limits live once, in `backend-go/internal/limits` (mirroring `backend/app/limits.py` values); the import schema, validation and column lengths read them from there.
- Datetimes stored as `YYYY-MM-DD HH:MM:SS.ffffff` (naive UTC); `UserRole` stored by name (`PARENT`/`CHILD`), `SurveyKind` and `AnswerValue` by value; ids are uuid4 strings; JSON datetimes formatted as FastAPI does (ISO 8601, naive, microseconds only when non-zero — check `backend/app/schemas.py` output in a Python test run).
- SQLite: foreign keys on, default rollback journal (no WAL), one connection for writes.
- Environment variables: exactly those the Python reads (`DATABASE_URL`, `DATA_DIR`, `DEFAULT_LANGUAGE`, `TZ`, `CORS_ORIGINS`, `HUB_URL`, `HUB_PUBLIC_URL`, `HUB_APP_KEY`), same defaults.
- Hub client constants from `family_hub_client`: `CACHE_SECONDS=60`, `GRACE_SECONDS=3600`, `TIMEOUT_SECONDS=5`, `MAX_REMEMBERED` as in the client; cache keyed by sha256 of `"<home|outside>:<token>"`, never the token.
- Logs never contain tokens, cookies, Cloudflare assertions or picture bytes.
- libvips: `ConcurrencyLevel 1`, operation cache off (`MaxCacheSize 0`, `MaxCacheMem 0`); compose sets `GOMEMLIMIT=64MiB`.
- All Go work runs in the dev container (`scripts/go-dev.sh <command>`): nothing is installed on the host.
- Commit messages conventional (`feat(go): …`, `test(go): …`, `ci: …`), with the session trailers.

## Review Focus

1. **Visibility through a different query shape** — a participant of round 1 only, a draft author's other people, a picture used by a survey the viewer can't see: the Go answer must be "not found" exactly where Python's is. Task 6 ports `tests/test_visibility.py` table-wise and adds one test per picture route with a stranger.
2. **Race guards that relied on SQLAlchemy's flush order** — send-draft vs save-draft, close vs submit, duplicate picture upload: Go must keep the conditional `UPDATE … WHERE` guards, not read-then-write. Tasks 6–8 port the race tests with two goroutines.
3. **Null vs missing vs empty in JSON** — `previous_text`, `changed_at`, `question`, `sections: []`: a Go `omitempty` or a nil slice rendered `null` breaks the frontend silently. Task 5's type comparison and Task 10's contract check both cover it.
4. **Hub down or slow** — grace answers, no `renew` during grace, background people refresh logging instead of failing: Task 3 and 4 port the client and login tests including the slow-transport test from PR #13.
5. **Link fetch DNS rebinding and redirects to private ranges** — Task 9 ports all 31 link tests and adds a dial-time address check test (connect to the address that was checked, not a second lookup).

---

### Task 1: Dev container, module skeleton, `/health`, CI job

**Files:**
- Create: `scripts/go-dev.sh`, `backend-go/dev.Dockerfile`, `backend-go/go.mod`, `backend-go/cmd/survey/main.go`, `backend-go/internal/config/config.go`, `backend-go/internal/api/api.go`, `backend-go/internal/api/health_test.go`, `backend-go/Dockerfile`, `backend-go/.dockerignore`
- Modify: `.github/workflows/pr-checks.yml` (job "Go backend tests"), `.github/workflows/ci-cd.yml` (same job on main), `.github/dependabot.yml` (gomod + docker for `backend-go`)

**Interfaces:**
- Produces: `config.Env(name, def string) string` (stripped, read per call), `config.DataDir()`, `config.DefaultLanguage()`, `config.TZ()`; `api.New(deps api.Deps) http.Handler` with `Deps{DB *sql.DB, Hub *hub.Client, Now func() time.Time}` (fields added by later tasks); `main` subcommands `serve` (default), `healthcheck`, `openapi`.

- [ ] **Step 1:** `scripts/go-dev.sh` builds `backend-go/dev.Dockerfile` (official `golang` image + `libvips-dev` + `sqlc` pinned) once, then runs its arguments in `backend-go/` with the repo mounted and named volumes for the Go module and build caches, as the host user. Expected: `scripts/go-dev.sh go version` prints the Go version.
- [ ] **Step 2: failing test** `TestHealth`: `GET /health` → 200, body `{"status":"ok"}` (port of `tests/test_health.py`). Run `scripts/go-dev.sh go test ./...` → FAIL (no `api.New`).
- [ ] **Step 3:** implement `api.New` with Huma (`humago` adapter on `http.ServeMux`), title "Family Survey API", version "0.1.0"; `/health` registered. `main serve` listens on `:8000`; `main healthcheck` GETs `http://localhost:8000/health`, exit 0/1.
- [ ] **Step 4:** run → PASS. `go vet ./...` clean.
- [ ] **Step 5:** `backend-go/Dockerfile`: multi-stage, build with cgo against libvips, runtime image Debian slim with `libvips` runtime only, non-root user like the Python image, `HEALTHCHECK` none (compose decides). Expected: `docker build backend-go` succeeds; `docker run` answers `/health`.
- [ ] **Step 6:** CI job runs `go vet` and `go test ./...` in the same dev image. Commit `feat(go): skeleton with health check and CI job`.

### Task 2: Database — schema, version check, sqlc, stored formats

**Files:**
- Create: `backend-go/internal/db/schema_0005.sql`, `backend-go/internal/db/db.go`, `backend-go/internal/db/queries/*.sql`, `backend-go/sqlc.yaml`, `backend-go/internal/db/db_test.go`, `scripts/dump-schema.sh`
- Test: `backend-go/internal/db/db_test.go`

**Interfaces:**
- Produces: `db.Open(url string) (*sql.DB, error)` (folder created, `foreign_keys=ON`, writes serialised), `db.Setup(*sql.DB) error` (empty → create schema + `alembic_version='0005'`; `0005` → ok; anything else → error naming the version), `db.Time` (scan/value in the stored format), sqlc package `db/q` with `q.New(dbtx)`.

- [ ] **Step 1:** `scripts/dump-schema.sh` creates a database with the Python backend's Alembic (`venv/bin/python`) and writes the normalised `sqlite_master` (sorted, whitespace-collapsed) to `backend-go/internal/db/schema_0005.sql`. That file is the reference, committed.
- [ ] **Step 2: failing tests:** `TestSetupCreatesTheAlembicSchema` (Go-created schema, normalised the same way, equals `schema_0005.sql`); `TestSetupAcceptsVersion0005`; `TestSetupRefusesOtherVersions` (`0004`, `0006`: error contains the version); `TestTimeRoundTripsPythonsFormat` (`2026-12-14 10:16:47.123456` and without fraction); ports of `tests/test_models.py` (3) and the parts of `tests/test_migrations.py` that concern head `0005` (the rest are Alembic history and are listed as Python-only in the parity list, Task 10).
- [ ] **Step 3:** implement; queries written as the features need them (later tasks add query files).
- [ ] **Step 4:** run → PASS. Commit `feat(go): database setup on the Alembic 0005 schema`.

### Task 3: Hub client and fake hub

**Files:**
- Create: `backend-go/internal/hub/client.go`, `backend-go/internal/hub/fakehub/fakehub.go`, `backend-go/internal/hub/client_test.go`

**Interfaces:**
- Produces: `hub.Login{Token string; OutsideIP *string; Assertion string}`, `hub.Session{Person *Person; Access bool; Renew bool}`, `hub.Person{ID int; Name, Role, Language, Theme, Color string}`, `hub.ErrUnavailable`, `hub.Client{Transport}` with `Session(Login) (Session, error)`, `FetchPeople(Login) ([]Person, error)`, `Forget(*Login)`, `HubURL()`, `PublicURL()`, `AppKey()`; `fakehub.New(client)` with `Add(name, role)`, `GiveAccess`, `RemoveAccess`, `Rename`, `SetRole`, `SetLanguage`, `SetTheme`, `Token(name)`, `CloudflareToken(name)`, `Renewing` set — same behaviour as `family_hub_client/fake.py`.

- [ ] **Step 1: failing tests:** one Go test per behaviour in the Python client's docstrings and in family-hub's client tests (`~/work/family-hub/client/tests`): cache 60 s per login; "no access" not cached; outside "no login" not cached; made-up home token cached; grace 1 h on `ErrUnavailable` for confirmed logins with `Renew=false`; others get `ErrUnavailable`; `MaxRemembered` bound; key never contains the token; 5 s timeout.
- [ ] **Step 2:** implement with an injectable clock and transport. Run → PASS. Commit `feat(go): family hub client and fake hub`.

### Task 4: Login, people, `/api/me`, `/api/users`, `/api/config`

**Files:**
- Create: `backend-go/internal/auth/auth.go`, `backend-go/internal/people/people.go`, `backend-go/internal/api/users.go`, tests `backend-go/internal/api/hub_login_test.go`, `outside_login_test.go`, `backend-go/internal/apitest/apitest.go` (test helpers: `World` like `tests/api_setup.py`, `Bearer`, `AddPerson`, `RemoveFromHub`)

**Interfaces:**
- Consumes: Task 2 `db`, Task 3 `hub`.
- Produces: `auth.Viewer{User; Outside bool}`, `auth.Resolve(r *http.Request, db) (Viewer, error)` returning the contract errors (401 + `WWW-Authenticate`, 403 `csrf`, 403 `no_access`, 503 `hub_unavailable`) and setting `X-Hub-Renew`; `people.Refresh(ctx, db, login, force bool) (bool, error)`, `people.RefreshSoon(login)`, `people.WaitForRunning(d)`, `people.InBackground` (tests set false); `apitest.New(t) *World`.

- [ ] **Step 1: failing tests:** ports of all 31 tests in `tests/test_hub_login.py` and 5 in `tests/test_outside_login.py`, same names in Go form (`test_a_new_persons_requests_at_the_same_moment` → `TestANewPersonsRequestsAtTheSameMoment`), same assertions (status, `detail`, headers, people rows).
- [ ] **Step 1b: failing test** `TestCorsOnlyWhenConfigured`: without `CORS_ORIGINS` no CORS headers; with it, the listed origins allowed and `X-Hub-Renew` exposed (`main.py`).
- [ ] **Step 2:** implement by reading `auth.py`, `hub_people.py`, `users_api.py`. Run → PASS. Commit `feat(go): hub login, people and the user routes`.

### Task 5: Error contract, limits, `/api/survey-schema`, OpenAPI parity

**Files:**
- Create: `backend-go/internal/apierr/apierr.go`, `backend-go/internal/limits/limits.go`, `backend-go/internal/api/schemas.go` (all request/response types, named as in `backend/app/schemas.py`), `backend-go/internal/api/survey_schema.go`, tests `survey_schema_test.go`, `apierr_test.go`; `scripts/compare-api-types.sh`

**Interfaces:**
- Produces: `apierr.New(status int, code string, params map[string]any) error`; Huma's `huma.NewError` replaced so validation becomes the 422 contract shape; `limits.*` constants; every schema type used by Tasks 6–8; `main openapi` prints the document.

- [ ] **Step 1: failing tests:** ports of the 8 tests in `tests/test_survey_schema.py` (schema limits equal `limits`, every `SurveyIn` field in `SurveyImport`, `x-min-entries`, `$id`); `TestValidationAnswersTheContractShape` (missing field → 422 list, no `input`/value in body); `TestCustomCodesReadAsPydanticValueErrors` (`msg` = `Value error, <code>`).
- [ ] **Step 2:** `scripts/compare-api-types.sh`: generates `apiSchema.ts` from Go's `openapi` output into a temp file with the frontend's `openapi-typescript`, strips comments from both it and `frontend/src/apiSchema.ts`, and diffs them. Expected after the step: empty diff (nullable `T | null`, optional `?`, enums, arrays identical). Every difference is fixed in Go types/tags, never in the frontend.
- [ ] **Step 3:** run tests and the script → PASS / empty diff. Commit `feat(go): error contract, limits, import schema and API types`.

### Task 6: Surveys — create, view, answer, close, send again, rewording, delete, home, results, visibility

**Files:**
- Create: `backend-go/internal/surveys/*.go` (rules, mirroring `surveys.py`), `backend-go/internal/visibility/visibility.go`, `backend-go/internal/api/surveys.go`, tests `surveys_test.go`, `api_test.go`, `rewording_test.go`, `visibility_test.go`

**Interfaces:**
- Consumes: Tasks 2, 4, 5.
- Produces: `surveys.Create`, `View`, `Submit`, `Close`, `SendAgain`, `EditOpenRound`, `Delete`, `Home`, `Results` (names and arguments mirroring `surveys.py`); `visibility.CanSee(viewer, survey)`, `CanSeePicture(...)`.

- [ ] **Step 1: failing tests:** ports of `tests/test_api.py` (17), `tests/test_surveys.py` (16), `tests/test_rewording.py` (6), `tests/test_visibility.py` (13); plus `TestCloseWhileSubmittingKeepsOneOutcome` with two goroutines (Review Focus 2).
- [ ] **Step 2:** implement yes/no surveys (pictures in Task 8, drafts and sections in Task 7). Run → PASS. Commit `feat(go): surveys, rounds, answers and results`.

### Task 7: Drafts and sections

**Files:**
- Modify: `backend-go/internal/surveys/*.go`, `backend-go/internal/api/surveys.go`
- Test: `drafts_test.go`, `sections_test.go`

- [ ] **Step 1: failing tests:** ports of `tests/test_drafts.py` (17) and `tests/test_sections.py` (15), incl. the send/save race and "a draft is not found for anyone else".
- [ ] **Step 2:** implement. Run → PASS. Commit `feat(go): drafts and sections`.

### Task 8: Pictures and picture surveys

**Files:**
- Create: `backend-go/internal/pictures/*.go`, `backend-go/internal/api/pictures.go`, `backend-go/internal/pictures/testdata/` (the samples `tests/picture_samples.py` generates, written once as files by a small script), tests `pictures_test.go`, `picture_surveys_test.go`

**Interfaces:**
- Produces: `pictures.Process(data []byte) (Processed, error)` (format check, ≤ 89 MP, first GIF frame, HEIC, strip metadata, ≤ 1600 px, WebP, thumbnail), `pictures.Store(...)` with dedupe on the processed hash.

- [ ] **Step 1: failing tests:** ports of `tests/test_pictures.py` (34) and `tests/test_picture_surveys.py` (38); comparisons by format and size ± 1 px, never bytes or hashes (spec). Plus one test per picture route with a stranger → 404 (Review Focus 1).
- [ ] **Step 2:** implement with govips started per the Global Constraints. Run → PASS. Commit `feat(go): pictures and picture surveys`.

### Task 9: Link fetch

**Files:**
- Create: `backend-go/internal/linkfetch/linkfetch.go`, test `linkfetch_test.go`

- [ ] **Step 1: failing tests:** ports of all 31 tests in `tests/test_linkfetch.py` (same address table), plus `TestDialsTheCheckedAddress` (a resolver answering public then private must not reach the private one — Review Focus 5).
- [ ] **Step 2:** implement with a custom `net.Dialer.Control` that checks the address actually dialled, 10 s total deadline including lookup, ≤ 3 redirects each re-checked. Run → PASS. Commit `feat(go): picture links from the web`.

### Task 10: Parity, browser tests, contract check, switch, measurement

**Files:**
- Create: `scripts/test-parity.sh` + `backend-go/parity-exceptions.txt`, `scripts/contract-check.sh` (+ a scripted API session), `scripts/measure-memory.sh`
- Modify: `e2e/playwright.config.ts` (`E2E_BACKEND=go` starts `backend-go` via `scripts/go-dev.sh go run ./cmd/survey` or a built binary), CI (browser tests against Go too; Go image build + push as `family-survey-backend-go` on main), `docker-compose.yml` comment block, `README_DOCKER.md` (switch both ways, measuring), `README.md` (one line)

- [ ] **Step 1:** `scripts/test-parity.sh` lists every `def test_` in `tests/*.py` and fails unless each has a Go `Test…` of the converted name or a line in `parity-exceptions.txt` with a reason (Alembic history only). Expected: passes.
- [ ] **Step 2:** browser tests: all 14 pass with `E2E_BACKEND=go`, locally and in CI; CI runs them against both backends.
- [ ] **Step 3:** `scripts/contract-check.sh` runs the same scripted session (create, draft, sections, pictures, answers, results, errors) against both backends on fresh databases and compares responses ignoring ids, times, hashes and picture bytes; 422 compared by status and code. Expected: no differences.
- [ ] **Step 4:** `scripts/measure-memory.sh <pid|container>` prints `VmRSS`, `VmSwap` and their sum from `/proc/<pid>/status`; run locally against both after the scripted session and write the numbers into the PR.
- [ ] **Step 5:** commit `ci: Go backend in the browser tests, image and switch`; push; PR.

---

## After this plan (not tasks: Andreas on the NAS, with the README steps)

Measure Python, switch, measure Go, trial week; then a follow-up plan deletes the Python backend and moves migrations to Go (spec "Rollout" 2–3).

## Task dependencies

1 → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9 → 10 (strictly in order; 8 and 9 touch different packages but 8's picture-from-link route needs 9's package — Task 8 registers the route with a call into `linkfetch.Fetch`, which Task 9 fills in; until then the route's tests are in Task 9).
