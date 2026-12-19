#!/bin/sh
# Run from anywhere in a Pata checkout. No generated files in the source tree.
set -eu
src=$(CDPATH="" cd -- "$(dirname -- "$0")" && pwd)
root=$(cd "$src/../.." && pwd)
out="$root/bench/runs/zig"
mkdir -p "$out"
cp "$src"/*.zig "$src"/pata.h "$src"/web/*.js "$out/"
cd "$out"
python3 "$src/gen.py" "$root"
zig build-lib pata.zig -O ReleaseFast -fllvm -fPIC -fstrip -femit-bin=libpata.a
zig build-lib pata.zig -O ReleaseFast -fllvm -dynamic -fstrip -femit-bin=libpata.so
zig build-exe pata.zig -target wasm32-freestanding -mcpu=baseline+simd128+bulk_memory \
    -O ReleaseFast -fno-entry -rdynamic --export=__heap_base -fstrip -femit-bin=pata.wasm
zig build-exe pata.zig -target wasm32-freestanding -mcpu=baseline+simd128+bulk_memory+atomics \
    -O ReleaseFast -fno-entry -rdynamic --export=__heap_base --export=__stack_pointer \
    --import-memory --shared-memory --max-memory=67108864 -fstrip -femit-bin=shared.wasm

# Build the file reader and optional soundtrack decoder alongside video.
sh "$src/build-movie.sh"
