#!/usr/bin/env bash
# Runs a command in the Go dev container, in backend/ (nothing is installed on the host).
#   scripts/go-dev.sh go test ./...
#   scripts/go-dev.sh sqlc generate
# The image is built from backend/dev.Dockerfile on first use (Docker's cache makes later builds instant);
# the Go module and build caches live in a named volume. The command runs as the host user, so files it
# writes in the repo are yours.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
image=family-survey-go-dev

docker build -q -t "$image" -f "$root/backend/dev.Dockerfile" "$root/backend" >/dev/null

tty=()
if [ -t 0 ] && [ -t 1 ]; then tty=(-t); fi

exec docker run --rm -i "${tty[@]}" \
    --user "$(id -u):$(id -g)" \
    -v "$root":/src \
    -v family-survey-go-cache:/go-cache \
    -w /src/backend \
    -e HOME=/go-cache/home \
    -e GOMODCACHE=/go-cache/mod \
    -e GOCACHE=/go-cache/build \
    -e GOFLAGS=-buildvcs=false \
    ${GO_DEV_ARGS:-} \
    "$image" "$@"
