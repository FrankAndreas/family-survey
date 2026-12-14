#!/usr/bin/env bash
# Checks that every Python backend test has a Go counterpart: for each `def test_foo_bar` in tests/*.py a Go
# `func TestFooBar` somewhere in backend-go (letter case aside, for Go's initialisms: TestMalformedIDIs404), or a
# line in backend-go/parity-exceptions.txt saying why not (`tests/<file>.py::<test>  <reason>`). Parametrised tests
# count once (one def); an exception for a test that no longer exists fails too.
# With a family-hub checkout (HUB_DIR, default: next to this repo) the hub client's tests in its
# tests/test_client.py are checked the same way, as `family-hub:tests/test_client.py::<test>`.
#   scripts/test-parity.sh
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
exceptions="$root/backend-go/parity-exceptions.txt"
hub_dir="${HUB_DIR:-$root/../family-hub}"

# test_foo_bar -> TestFooBar
go_name() {
    local name="${1#test_}" out="Test" part
    IFS=_ read -ra parts <<<"$name"
    for part in "${parts[@]}"; do
        out+="${part^}"
    done
    printf '%s\n' "$out"
}

go_tests="$(grep -rhoE '^func Test[A-Za-z0-9_]+\(t \*testing\.T\)' "$root/backend-go" --include='*_test.go' \
    | sed -E 's/^func (Test[A-Za-z0-9_]+).*/\1/' | sort -u)"

# Exceptions: the id before the first whitespace; a line without a reason is an error
excepted="$(grep -vE '^\s*(#|$)' "$exceptions" | awk '{ print $1 }')"
if grep -vE '^\s*(#|$)' "$exceptions" | awk 'NF < 2 { bad = 1 } END { exit !bad }'; then
    echo "parity-exceptions.txt: every line needs a reason after the test" >&2
    exit 1
fi

missing=0
checked=0

check_file() {
    local file="$1" prefix="$2" test id
    while read -r test; do
        checked=$((checked + 1))
        id="$prefix::$test"
        if grep -qxF "$id" <<<"$excepted"; then
            continue
        fi
        if ! grep -qixF "$(go_name "$test")" <<<"$go_tests"; then
            echo "missing: $id (no Go $(go_name "$test"), no exception)"
            missing=$((missing + 1))
        fi
    done < <(grep -oE '^(async )?def test_[A-Za-z0-9_]+' "$file" | sed -E 's/^(async )?def //' | sort -u)
}

for file in "$root"/tests/test_*.py; do
    check_file "$file" "tests/$(basename "$file")"
done

if [ -f "$hub_dir/tests/test_client.py" ]; then
    check_file "$hub_dir/tests/test_client.py" "family-hub:tests/test_client.py"
else
    echo "note: no family-hub checkout at $hub_dir, the hub client's tests are not checked"
fi

# An exception for a test that no longer exists is stale
while read -r id; do
    file="${id%%::*}" test="${id##*::}"
    case "$file" in
        family-hub:*) path="$hub_dir/${file#family-hub:}"; [ -f "$path" ] || continue ;;
        *) path="$root/$file" ;;
    esac
    if ! grep -qE "^(async )?def $test\b" "$path" 2>/dev/null; then
        echo "stale exception: $id (no such Python test)"
        missing=$((missing + 1))
    fi
done <<<"$excepted"

if [ "$missing" -gt 0 ]; then
    echo "$missing problem(s); $checked Python tests checked" >&2
    exit 1
fi
echo "parity ok: $checked Python tests, each with a Go test or an exception"
