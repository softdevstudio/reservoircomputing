#!/usr/bin/env bash
# Builds the browser demos into dist/demos: plain static files that work from any
# folder on any web server.
set -euo pipefail
cd "$(dirname "$0")/.."
out=dist/demos
rm -rf "$out"
mkdir -p "$out"
GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w" -o "$out/reservoir.wasm" ./cmd/wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
chmod 644 "$out"/*
go run ./scripts/builddemos "$out"
size=$(wc -c < "$out/reservoir.wasm")
[ "$size" -lt 5000000 ] || { echo "::error::reservoir.wasm is $size bytes, over the 5 MB limit"; exit 1; }
if grep -nE '(src|href)="https?://' "$out"/*.html | grep -v 'href="https://github.com/softdevstudio/'; then
  echo "::error::a demo page points to an outside address"; exit 1
fi
echo "built $out ($size bytes of WebAssembly)"
