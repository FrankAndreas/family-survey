# Survey backend in Go — design

Date: 2026-12-14. Status: draft for review.

> **Outcome (2026-12-15):** Go replaced Python after a short trial on the NAS: it starts in about 5 seconds instead of
> 25 and feels clearly faster. Andreas decided without the planned memory measurement and the full trial week. The
> Python backend, its tests and the trial tools are deleted (last commit with them: `211d153`); `backend-go/` is now
> `backend/`. The migration runner comes with the first schema change (`0006`).

## Why

The NAS (1.75 GB RAM) runs ~25 containers and keeps ~1.9 GB in swap, so an app that wasn't used for a while is read
back from disk first (0.3–1.8 s per call). The ten family backends are Python (FastAPI); a warmed-up survey backend
uses ~100 MB (measured locally, 80 MB of it its own heap). Go services of this size typically need 10–20 MB.

This is a **real test**: the survey backend is rewritten in Go, measured on the NAS against the Python one, and — if
it holds up — **replaces** it (Andreas chose "A. Go replaces it"). The result decides whether other family apps follow.

## Goals

- A Go backend that is a drop-in replacement: same API (paths, JSON, status codes, error codes, headers), same
  SQLite file, same behaviour, so the frontend and the browser tests work unchanged.
- Measured memory, before and after, on the NAS.
- After a trial week: Python backend and its tests deleted; Go owns the backend.

## Non-goals

- No new features and no behaviour changes during the rewrite (feature freeze on the backend until it's switched).
- No change to the frontend beyond what the regenerated API types require (ideally none).
- Other family apps stay Python. A reusable Go hub client for them is later work; here it lives in this repo.
- No speed work: the CPU is idle; only memory counts.

## Anti-goals (a failure even if it "works")

- Two sources of truth for the limits or the import schema again (the JSON-import design's rule stays).
- A database the Python backend can no longer open during the trial week (switching back must stay one line).
- Weaker privacy or safety: visibility rules, picture access, the link fetcher's home-network block, CSRF,
  Cloudflare checks must be at least as strict as today.

## Approaches considered

1. **Huma (on Go's standard `net/http` router) + sqlc + libvips** — *chosen.* Huma generates `openapi.json` and the
   request validation from Go types, like FastAPI; sqlc makes typed functions from plain SQL; libvips (via govips)
   does HEIC/WebP/resizing like Pillow. Keeps the generated API description and the single source for limits.
2. Standard library only, hand-written — fewest dependencies, but `openapi.json` and the validation would be kept by
   hand next to each other: the drift the earlier designs ruled out.
3. Gin + GORM — popular and quick, but the ORM hides SQL on a schema Alembic owns, and the API description would
   come from comments.

## Layout

- `backend-go/` next to `backend/` in this repo: `cmd/survey` (main), `internal/…` packages (config, hub client,
  auth, db + sqlc queries, migrations, surveys, visibility, pictures, linkfetch, api). Own `Dockerfile`, image
  `ghcr.io/frankandreas/family-survey-backend-go` during the trial.
- `docker-compose.yml`: the backend service's image is the switch (Python image or Go image); same port 8000, same
  volume, same environment variables. *My call:* the compose healthcheck runs `python3` today, which the Go image
  hasn't; the Go binary answers `survey healthcheck` (exit 0 when `/health` answers). Switching is therefore a small,
  documented edit of the backend service — image and healthcheck lines — shown in README_DOCKER both ways; the
  Python image stays untouched.

## The contract (must match today's Python backend)

- **Routes:** all 25 (12 surveys + `/api/survey-schema`, 8 pictures, 3 people incl. `/api/config`, `/health`), same
  paths, methods, query parameters, multipart fields, status codes.
- **JSON:** same field names, `null` vs missing as today, same date format (ISO 8601 as FastAPI writes it).
- **Errors:** `{"detail": "<code>"}` or `{"detail": {"code": …, <params>}}` as `errors.detail` builds them. Request
  validation answers 422 with a `detail` list whose `msg` carries `Value error, <code>` where Pydantic does today
  (frontend `api.ts` parses that). Validation messages never echo the sent values. *My call:* only the status
  code and those `Value error, <code>` messages must match; Pydantic's generic entries (missing field, too long,
  wrong type) may look like Huma's own, and the contract check compares 422 answers by status and code only.
  Inputs Pydantic coerces that the frontend sends (numbers as numbers, `pictures=delete`, the only value; absent means keep) must be accepted the
  same; exotic coercions (`"5"` for an int) needn't.
- **Headers:** `X-Hub-Renew`, `WWW-Authenticate: Bearer` on 401, picture caching headers, CORS when `CORS_ORIGINS`
  is set (exposing `X-Hub-Renew`).
- **`openapi.json`:** generated by Huma; schema component names equal today's (`SurveyIn`, `ConfigOut`, …) so the
  frontend's `Schemas[...]` names still resolve. `npm run check-types` and `tsc` must pass; a regenerated
  `apiSchema.ts` may differ cosmetically.
- **`/api/survey-schema`:** the same JSON Schema (incl. `x-min-entries`, `$id` v1, descriptions), built from the Go
  limits constants — one place for limits, as in `limits.py`.
- **Environment:** `DATABASE_URL`, `DATA_DIR`, `DEFAULT_LANGUAGE`, `TZ`, `CORS_ORIGINS`, `HUB_URL`,
  `HUB_PUBLIC_URL`, `HUB_APP_KEY`, plus whatever Cloudflare settings the Python reads today.

## Behaviour to carry over exactly

- **Login (auth.py + family-hub-client):** bearer or `hub_session` cookie; outside via Cloudflare headers;
  CSRF header `X-Requested-With: survey` on changes with the cookie; session answers cached 60 s per login (keyed by
  hash, never the token), "no access" and outside "no login" not cached, grace of 1 h for confirmed logins when the
  hub is down, at most N remembered; forced people refresh for unknown people / changed role or look; routine people
  refresh in the background (PR #13), back-off 10 s.
- **People (hub_people.py):** rows by `hub_id`, rename-swap handling, hide/unhide, unique names.
- **Surveys:** every rule in `surveys.py` (rounds, drafts, sections, rewording "please check", picture pairs,
  send-again row identity, delete with optional picture removal, races guarded in SQL as today).
- **Visibility:** exactly `visibility.py`; "not found" for anything not visible.
- **Pictures:** decode JPEG/PNG/WebP/GIF(first frame)/HEIC, ≤ 89 MP, ≤ 15 MB upload, strip metadata, max 1600 px,
  WebP output, thumbnails, dedupe by content hash, categories (case-insensitive, first spelling wins), usage.
  *My call:* the hash stays over the processed WebP, as today. libvips won't produce Pillow's bytes, so a picture
  stored under Python and uploaded again after the switch is stored once more instead of matched — a one-off
  duplicate in "Meine Bilder", accepted. Tests and the contract check compare pictures by format and size (± 1 px),
  never by bytes or hash.
- **Link fetch:** public addresses only (every redirect re-checked, the same blocked ranges as today), 10 s total
  incl. name lookup, ≤ 3 redirects, size cap, generic User-Agent, images only.

## Database

- Same SQLite file and schema as Alembic head `0005`. Stored formats are kept: datetimes as SQLAlchemy writes them
  (`YYYY-MM-DD HH:MM:SS.ffffff`, UTC, naive), `UserRole` by name, `SurveyKind`/`AnswerValue` by value, ids as uuid
  strings, pictures as blobs.
- **Trial week:** Go creates the schema on an empty database (identical to Alembic's, `alembic_version` = `0005`)
  and refuses to start on any other version. No schema changes until Python is removed.
- **After Python is removed:** Go owns migrations: numbered SQL files embedded in the binary, continuing at `0006`,
  recorded in the same `alembic_version` table (no history break).
- Foreign keys on, SQLite's default rollback journal as today (no WAL: it would change the file and add files the
  Python backend never made); one writer connection, so the "guarded in SQL" race checks behave as today.

## Memory settings

- libvips started with concurrency 1 and its operation cache off/small; `GOMEMLIMIT` set in compose (e.g. 64 MiB)
  as a soft cap; no other tuning unless measurement says so.

## Tests

- Go unit and API tests replace `tests/*.py` case by case: every Python test gets a Go counterpart (a mapping list
  in the plan), including the "who sees what" table, races, link-fetch address cases and picture samples. A Go fake
  hub replaces `family_hub_client.fake`.
- The 14 Playwright browser tests run against the Go backend (the e2e config starts either backend by a variable),
  in CI as well. Until Python is removed, CI runs them against both.
- A contract check during the trial: the same scripted API session run against both backends, responses compared
  (ignoring ids and times).

## Measuring

- On the NAS, before switching: the Python backend's `VmRSS + VmSwap` (from `/proc/<pid>/status`, so swap doesn't
  hide memory) after a day of normal use; after switching, the same for Go after a day. Plus `docker stats`.
- Locally: both warmed up with the same scripted session, `VmRSS` compared.
- Success: Go at most a quarter of Python's total (`VmRSS + VmSwap`), with all tests green and a week without
  complaints. Otherwise switch back and record why.

## Rollout

1. Go backend built and passing everything in CI; images published; Python untouched.
2. Measure Python on the NAS; switch the image; measure Go; trial week.
3. Success: delete `backend/`, `tests/`, Python CI and image; Go image takes the plain name
   `family-survey-backend`; README and docs updated. Failure: switch back, write down the findings.

## Left to the builder

- Go module layout inside `internal/`, test helper shapes, logging library (standard `log/slog`).
- SQLite driver (my call: `mattn/go-sqlite3`, since cgo is needed for libvips anyway).
- How Huma's error type is replaced to produce the contract's error shape.
