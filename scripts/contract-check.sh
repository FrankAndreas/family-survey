#!/usr/bin/env bash
# The contract check of the Go backend trial: starts a family hub (from a family-hub checkout, as the browser tests
# do), the Python backend and the Go backend (its runtime image, on the host network) on fresh databases, runs the
# same API session against both (scripts/contract_session.py) and compares the answers. Then prints the memory each
# backend uses after the session (scripts/measure-memory.sh).
#   scripts/contract-check.sh
# PYTHON: the Python with the backend's packages (default venv/bin/python); HUB_DIR: a family-hub checkout (default:
# next to this repo); HUB_PYTHON: the Python with the hub's packages (default: HUB_DIR/venv/bin/python);
# GO_IMAGE: an image of backend-go to use instead of building one; DUMP: a folder for both runs' normalised answers.
# Ports 8132 (hub), 8102 (Python) and 8103 (Go) must be free.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
python="$(realpath -s "${PYTHON:-$root/venv/bin/python}")"
hub_dir="$(realpath -s "${HUB_DIR:-$root/../family-hub}")"
hub_python="$(realpath -s "${HUB_PYTHON:-$hub_dir/venv/bin/python}")"
hub=http://localhost:8132
py=http://localhost:8102
go=http://localhost:8103
container=survey-contract-backend-go
image="${GO_IMAGE:-family-survey-backend-go:contract}"

tmp="$(mktemp -d)"
pids=()
cleanup() {
    docker rm -f "$container" >/dev/null 2>&1 || true
    for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
    wait 2>/dev/null || true
    rm -rf "$tmp"
}
trap cleanup EXIT

wait_for() {
    local url="$1" n
    for n in $(seq 1 120); do
        if curl -fsS -o /dev/null "$url" 2>/dev/null; then return 0; fi
        sleep 0.5
    done
    echo "$url did not answer; logs in $tmp" >&2
    tail -n 30 "$tmp"/*.log >&2 || true
    return 1
}

if [ -z "${GO_IMAGE:-}" ]; then
    docker build -q -t "$image" "$root/backend-go" >/dev/null
fi
docker rm -f "$container" >/dev/null 2>&1 || true
mkdir -p "$tmp/hub" "$tmp/python" "$tmp/go"

# The hub as in e2e/playwright.config.ts: Admin PIN 1111, mails to a file, plain http cookies
(cd "$hub_dir/backend" && DATABASE_URL="sqlite:///$tmp/hub/hub.db" DATA_DIR="$tmp/hub" INITIAL_ADMIN_PIN=1111 \
    DEFAULT_LANGUAGE=en COOKIE_INSECURE=1 RESEND_API_KEY=test MAIL_FROM=hub@example.org HUB_PUBLIC_URL="$hub" \
    MAIL_OUTBOX="$tmp/hub/outbox.jsonl" exec "$hub_python" -m uvicorn app.main:app --port 8132 >"$tmp/hub.log" 2>&1) &
pids+=($!)

backend_env() {
    local data="$1"
    printf '%s\n' "DATABASE_URL=sqlite:///$data/survey.db" "DATA_DIR=$data" "HUB_URL=$hub" "HUB_PUBLIC_URL=$hub" \
        HUB_APP_KEY=survey DEFAULT_LANGUAGE=en
}

backend_env "$tmp/python" >"$tmp/python.env"
(cd "$root/backend" && set -a && . "$tmp/python.env" && set +a \
    && exec "$python" -m uvicorn app.main:app --port 8102 >"$tmp/python.log" 2>&1) &
python_pid=$!
pids+=("$python_pid")

backend_env "$tmp/go" >"$tmp/go.env"
echo GOMEMLIMIT=64MiB >>"$tmp/go.env"   # as compose sets it
docker run -d --rm --name "$container" --network host --user "$(id -u):$(id -g)" -v "$tmp/go:$tmp/go" \
    --env-file "$tmp/go.env" "$image" serve --port 8103 >/dev/null

wait_for "$hub/health"
wait_for "$py/health"
wait_for "$go/health"

status=0
"$python" -I "$root/scripts/contract_session.py" --hub "$hub" ${DUMP:+--dump "$DUMP"} python="$py" go="$go" || status=$?

echo
echo "Memory after the session:"
"$root/scripts/measure-memory.sh" "$python_pid"
"$root/scripts/measure-memory.sh" "$container"
exit "$status"
