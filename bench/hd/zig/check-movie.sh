#!/bin/sh
# Run after build.sh. All fixtures stay under bench/runs.
set -eu
src=$(CDPATH="" cd -- "$(dirname -- "$0")" && pwd)
cd "$src/../../.."
out="$PWD/bench/runs/zig"
GOEXPERIMENT=simd CGO_ENABLED=0 go build -o "$out/pata" ./cmd/pata
cd "$out"
cc -O2 -Wall -Werror -std=c11 -I. "$src/movie.c" libpatm.a libpata.a -o check-movie
python3 "$src/movie.py"
if [ -n "${CHROMIUM:-}" ]; then
    "${NODE:-node}" "$src/movie.cjs" cue.pata
fi
