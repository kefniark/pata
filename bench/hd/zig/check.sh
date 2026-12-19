#!/bin/sh
# Linux conformance harness. An optional absolute packet directory enables timing.
set -eu
src=$(CDPATH="" cd -- "$(dirname -- "$0")" && pwd)
root=$(cd "$src/../../.." && pwd)
out="$root/bench/runs/zig"
cd "$root"
GOEXPERIMENT=simd CGO_ENABLED=0 go run "$src/fixtures.go" "$out/cases" > "$out/cases.txt"
cd "$out"
cp "$src"/manifest.json "$src"/worker.js "$out/"
cc -Wall -Werror -std=c11 -O2 -pthread -fPIC -shared -I. "$src/pool.c" libpata.a -o pool.so
python3 "$src/native.py" "$@"
if [ -n "${CHROMIUM:-}" ]; then
    "${NODE:-node}" "$src/web.cjs" "$@"
    "${NODE:-node}" "$src/player.cjs"
fi
