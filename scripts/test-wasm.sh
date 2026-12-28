#!/usr/bin/env bash
# Runs the engine's tests as WebAssembly under Node. Go passes the environment
# to the program and refuses a large one, so it is trimmed first.
set -euo pipefail
cd "$(dirname "$0")/.."
env -i PATH="$PATH:$(go env GOROOT)/lib/wasm" HOME="$HOME" GOFLAGS="${GOFLAGS:-}" GOCACHE="$(go env GOCACHE)" \
  GOOS=js GOARCH=wasm go test -count=1 -short ./reservoir ./signals ./tank
