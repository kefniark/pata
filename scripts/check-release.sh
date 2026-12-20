#!/bin/sh
# Smoke-test the actual archives on the Linux x64 release runner.
set -eu
(cd dist && sha256sum --check SHA256SUMS)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
for package in cli-linux-x64 c dotnet web; do
    mkdir "$work/$package"
    tar -xzf "dist/pata-$package.tar.gz" -C "$work/$package"
done

cmp LICENSE dist/pata.wasm.LICENSE.txt
cmp LICENSE "$work/cli-linux-x64/LICENSE"
cmp bench/runs/zig/PAKU-LICENSE "$work/cli-linux-x64/PAKU-LICENSE"
cmp "$(go env GOROOT)/LICENSE" "$work/cli-linux-x64/GO-LICENSE"

clip=site/assets/flight.pata
"$work/cli-linux-x64/pata" decode "$clip" --audio -o "$work/music.s16le"
test "$(wc -c < "$work/music.s16le")" -eq 1920000

# Link the same program with both system compilers, without Zig.
cat > "$work/check.c" <<'EOF'
#include <movie.h>
#include <pata.h>
#include <stdio.h>
int main(void) {
    uint8_t header[16];
    return fread(header, 1, sizeof header, stdin) != sizeof header ||
           patm_index_size(header, sizeof header) != 144 || !pata_context_size();
}
EOF
for compiler in cc c++; do
    "$compiler" -I"$work/c/include" "$work/check.c" "$work/c/lib/linux-x64/libpata.a" -o "$work/check"
    "$work/check" < "$clip"
done

# Run the conformance suite against just the distributed managed and native files.
tests=decoders/csharp/tests/bin/Release
cp "$tests"/net*/Tests.dll "$tests"/net*/Tests.runtimeconfig.json "$work/dotnet/"
cp "$work/dotnet/runtimes/linux-x64/native/libpata_native.so" "$work/dotnet/"
dotnet "$work/dotnet/Tests.dll"

cmp dist/pata.wasm "$work/web/pata.wasm"
printf '%s\n' '{"type":"module"}' > "$work/web/package.json"
for module in movie file player decode decoder band; do
    node --check "$work/web/$module.js"
done
cp "$clip" "$work/web/"
cd "$work/web"
node --input-type=module <<'JS'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { decoder } from './decoder.js'
import { Index, stream } from './file.js'
import { Movie } from './movie.js'

assert.equal(typeof Movie.open, 'function')
globalThis.fetch = async url => new Response(readFileSync(url), {
  headers: { 'Content-Type': 'application/wasm' },
})
await WebAssembly.compile(readFileSync('shared.wasm'))
const data = Uint8Array.from(readFileSync('flight.pata')).buffer
const read = await stream(data, 0)
const index = await Index.open(read, data)
assert.ok(index.hasAudio)
const d = await decoder(1)
const { video } = await index.segment(read, 0, d)
d.open(video.length)
d.next()
assert.equal(d.plane(3, 640 * 400).length, 640 * 400)
d.close()
JS
