#!/usr/bin/env bash
# Records the benchmarks, the tests and the machine to test/results. Every
# number on reservoircomputing.com comes from these files: re-run after any
# change that could move one, commit, then update the site.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p test/results
{
  echo "date: $(date -u +%Y-%m-%d)"
  echo "version: $(tr -d '[:space:]' < VERSION)"
  go version
  echo "os: $(uname -sm)"
} > test/results/environment.txt
go run ./scripts/results -json > test/results/results.json
go run ./scripts/results -from test/results/results.json > test/results/results.md
go test -count=1 -v ./... 2>&1 | grep -E '^(---|ok|FAIL|    )' > test/results/tests.txt
scripts/test-wasm.sh > test/results/wasm-tests.txt
if python3 -c 'import reservoirpy' 2>/dev/null; then
  python3 -W ignore test/crosscheck/crosscheck.py > test/results/crosscheck.txt
else
  echo "reservoirpy isn't installed; crosscheck.txt left as it was" >&2
fi
echo "recorded to test/results"
