#!/bin/sh
# Indexed file support and Paku audio. Called from build.sh.
set -eu
src=$(CDPATH="" cd -- "$(dirname -- "$0")" && pwd)
cd "$src/../.."
out="$PWD/bench/runs/zig"
mkdir -p "$out"
go mod download github.com/kefniark/paku
paku=$(go list -m -f '{{.Dir}}' github.com/kefniark/paku)
cp -f "$paku/decoders/zig/paku.zig" "$src/movie.zig" "$src/movie.h" "$src/web/movie.js" "$src/web/file.js" "$out/"
cp -f "$paku/LICENSE" "$out/PAKU-LICENSE"
cd "$out"
zig build-lib movie.zig -O ReleaseFast -fllvm -fPIC -fstrip -femit-bin=libpatm.a
zig build-exe movie.zig -target wasm32-freestanding -O ReleaseSmall -fno-entry -rdynamic --export=__heap_base -fstrip -femit-bin=movie.wasm
