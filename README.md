# family-survey

The family's surveys ("Umfragen"), a sibling of the other family apps (same stack, look and login). Anyone can ask the
family a question with yes / maybe / no answers: where do we go on holiday, which day suits for the barbecue? German by
default, English per person.

## Features

- **One login for the family** through the family hub (FrankAndreas/family-hub), with parent and child roles, the
  person's language, theme and colour. No PINs of its own.
- **Ask a question**: a title, a few items and the people who answer. Everyone answers every item with yes, maybe or
  no, and can change their answers until the author closes the round.
- **Rounds**: close a round, then send the survey again (items can be added, dropped or reworded, other people can
  join). Rewording an item while a round is open asks those who already answered to check it again.
- **Results** for the author: who has answered, and a comparison table (items as rows, rounds as columns, counts of
  yes · maybe · no, names on tap). Others see only their own answers; a survey is invisible to people it wasn't asked of.
- **Import from the family chat**: "Copy for the AI" puts instructions and the JSON Schema (served at
  `/api/survey-schema`, generated from the backend's limits) on the clipboard; paste the AI's answer into "Import
  JSON" and the new survey's form is filled to check and save. The schema can also be downloaded.
- **Picture surveys**: compare pairs of pictures ("which do you like better?", up to 20 pairs): pictures come from a
  file, the clipboard, a link or the person's own collection; everyone taps the one they prefer, and the results show
  a count per pair. "My pictures" (link on the start page) holds the collection with labels, categories and search.
- **Drafts**: "Save draft" keeps an unfinished survey for later, seen only by its author (listed under "Drafts" on the
  start page); the people are chosen when it is started.
- **Sections**: headings between the items or pairs (up to 10, e.g. "Unterkunft", "Essen" for a holiday), each
  round keeping its own; in a yes/no survey "All: Yes · Maybe · No" answers a whole section at once (each item can
  still change before Submit). The results show the same headings. The import schema has `sections` too.
- Phone first: big buttons, the comparison table scrolls sideways with the item column fixed, three themes, German and English per person.

The design is in [`docs/superpowers/specs/`](docs/superpowers/specs/2026-12-13-family-survey-design.md).

## Running it

Two Docker containers (Go backend with SQLite in `data/`, nginx with the React frontend) on port 8092.
Installation on a Synology NAS, HTTPS at home, outside access and automatic updates:
[`README_DOCKER.md`](README_DOCKER.md).

Background: the design in [`docs/superpowers/specs/`](docs/superpowers/specs/) and the implementation plan in
[`docs/superpowers/plans/`](docs/superpowers/plans/).

## Development

```bash
scripts/dev-backend.sh                      # API on :8000, database in backend/data; logins from a family hub on :8086
cd frontend && npm install && npm run dev   # app on :5173, /api forwarded to :8000
git config core.hooksPath .githooks         # pre-commit: frontend type-check and lint when frontend files change
```

The backend is written in Go (Huma for the API, sqlc for the queries in `backend/internal/db/queries`, libvips for the
pictures). Go and libvips aren't needed on the machine: `scripts/go-dev.sh <command>` runs a command in a dev container,
e.g. `scripts/go-dev.sh sqlc generate` after changing a query.

## Tests

```bash
scripts/go-dev.sh go test ./...                      # backend
cd frontend && npm test && npm run lint && npm run build
cd e2e && npm test                                              # browser tests, see e2e/README.md
```

The browser tests start a real family hub (its Docker image, `HUB_IMAGE`, default `ghcr.io/frankandreas/family-hub/backend:latest`; `docker pull` it for a newer hub), the backend and the frontend on
ports of their own and go through a survey in two rounds (in two themes), who may see what, the phone layout and
accessibility (axe).

Visible texts live in `frontend/src/locales/{de,en}.ts`; `npm run lint` fails on text written directly in components.

The frontend's types for the backend's requests and answers are generated from its API (`frontend/src/apiSchema.ts`,
from the snapshot `frontend/openapi.json`). After changing a schema or a route, run `scripts/api-types.sh`; until
then a backend test and `npm run lint` fail.

## License

MIT, see [`LICENSE`](LICENSE).
