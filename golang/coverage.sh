#!/usr/bin/env bash
# Runs the Go tests with the race detector and fails when any package's statement coverage is below the floor.
#
# The floor is the Java line floor (90%), per package, never the repository's blended number: a merged figure would
# let a well-tested package carry an untested one past it, which is why the Java build gates each module on its own.
# Raise it as coverage improves; never lower it to pass a build.
#
# Packages that are only wiring have no statements worth gating and are listed in EXCLUDE: the manual sim connector
# entrypoint, which is a few lines handing os.Args and os.Stdout to a function that is tested.
#
# Usage: ./coverage.sh [floor]      (run from golang/; the floor defaults to 90; RACE= runs without -race)
set -euo pipefail

cd "$(dirname "$0")"

FLOOR="${1:-${COVERAGE_FLOOR:-90}}"
EXCLUDE='/cmd/'

# RACE=-race forces the race detector and RACE= drops it. Left unset, it is on where there is a C toolchain, which the
# race detector needs; without one (a plain Windows workstation) the run says so and goes without. ./gate.sh sets
# RACE=-race, so a missing toolchain fails there instead of dropping the detector.
if [ -z "${RACE+x}" ]; then
  cc="$(go env CC)"
  if go env CGO_ENABLED | grep -q 1 && command -v "${cc%% *}" >/dev/null 2>&1; then
    RACE=-race
  else
    echo "coverage.sh: no C toolchain, running WITHOUT the race detector (./gate.sh runs with it)" >&2
    RACE=
  fi
fi

case "$RACE" in
  "" | -race) ;;
  *) echo "coverage.sh: RACE must be empty or -race, got: $RACE" >&2; exit 2 ;;
esac

PROFILE="$(mktemp)"
trap 'rm -f "$PROFILE" "$PROFILE.out"' EXIT

# One go test run, one line per package. The percentages go test prints are the same instrumentation -coverprofile
# writes, and the gate is per package, so they are what is read; the profile is kept for tooling that wants it.
# shellcheck disable=SC2086 # $RACE is a flag or nothing
go test -count=1 $RACE -cover -coverprofile="$PROFILE.out" ./... | tee "$PROFILE"

status=0
checked=0
while read -r line; do
  case "$line" in
    ok*coverage:*) ;;
    *) continue ;;
  esac
  pkg="$(awk '{print $2}' <<<"$line")"
  pct="$(sed -E 's/.*coverage: ([0-9.]+)% of statements.*/\1/' <<<"$line")"
  if grep -Eq "$EXCLUDE" <<<"$pkg"; then
    continue
  fi
  checked=$((checked + 1))
  if awk -v got="$pct" -v floor="$FLOOR" 'BEGIN { exit !(got + 0 < floor + 0) }'; then
    echo "FAIL: $pkg covers ${pct}% of statements, below the ${FLOOR}% floor" >&2
    status=1
  fi
done <"$PROFILE"

if grep -Eq '^(FAIL|---|panic)' "$PROFILE"; then
  echo "FAIL: tests failed" >&2
  status=1
fi
if [ "$checked" -eq 0 ]; then
  # A gate that matches nothing passes vacuously, which is exactly the trap the Java build once fell into.
  echo "FAIL: no package reported coverage; the gate checked nothing" >&2
  status=1
fi

if [ "$status" -eq 0 ]; then
  echo "All coverage checks have been met: $checked packages at or above ${FLOOR}%."
fi
exit "$status"
