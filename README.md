# family-survey

The family's surveys ("Umfragen"), a sibling of the other family apps (same stack, look and login). Anyone can ask the
family a question with yes / maybe / no answers: where do we go on holiday, which day suits for the barbecue? German by
default, English per person.

Status: skeleton (copied from family-inventory: hub login, themes, person colours, CI, Docker, deployment scripts); the
surveys themselves come next.

## Features

- **One login for the family** through the family hub (FrankAndreas/family-hub), with parent and child roles, the
  person's language, theme and colour.
- Surveys with yes / maybe / no answers, see the design in
  [`docs/superpowers/specs/`](docs/superpowers/specs/2026-12-13-family-survey-design.md).

## Running it

Two Docker containers (FastAPI backend with SQLite in `data/`, nginx with the React frontend) on port 8092.
Installation on a Synology NAS, HTTPS at home, outside access and automatic updates:
[`README_DOCKER.md`](README_DOCKER.md).

Background: the design in [`docs/superpowers/specs/`](docs/superpowers/specs/) and the implementation plan in
[`docs/superpowers/plans/`](docs/superpowers/plans/).

## Development

```bash
python3 -m venv venv
venv/bin/pip install -r backend/requirements.txt -r tests/requirements.txt
scripts/dev-backend.sh                      # API on :8000, database in backend/data; logins from a family hub on :8086
cd frontend && npm install && npm run dev   # app on :5173, /api forwarded to :8000
git config core.hooksPath .githooks         # pre-commit: frontend type-check and lint when frontend files change
```

## Tests

```bash
venv/bin/pytest                                      # backend
cd frontend && npm test && npm run lint && npm run build
cd e2e && E2E_PYTHON=../venv/bin/python npm test     # browser tests, see e2e/README.md
```

Visible texts live in `frontend/src/locales/{de,en}.ts`; `npm run lint` fails on text written directly in components.

The frontend's types for the backend's requests and answers are generated from its API (`frontend/src/apiSchema.ts`,
from the snapshot `frontend/openapi.json`). After changing a schema or a route, run `scripts/api-types.sh`; until
then a backend test and `npm run lint` fail.

## License

MIT, see [`LICENSE`](LICENSE).
