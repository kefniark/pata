"""C ABI conformance and native timing. Pass the pinned Refine packet directory for timing."""
from pathlib import Path
import ctypes as c
import hashlib
import json
import struct
import sys
import time

P, U = c.c_void_p, c.c_size_t
lib = c.CDLL("./pool.so")


def bind(name, res, *args):
    f = getattr(lib, name)
    f.restype = res
    f.argtypes = args
    return f


context = bind('pata_context_size', U)
group_size = bind('pata_group_size', U, P, U)
pixels = bind('pata_pixels', U, P, U)
start = bind('pata_open', U, P, P, U, P, U)
plane = bind('pata_plane', P, P, U)
step = bind('pata_next', c.c_bool, P)
pool_step = bind('pool_next', c.c_bool, P, U)
init = bind('pool_init', None, U)
close = bind('pool_close', None)
ctx = c.create_string_buffer(context())


def verify(b, expected, workers):
    w, h = struct.unpack_from('<HH', b, 8)
    area = w * h
    assert group_size(b, 16) == group_size(b, len(b)) == len(b)
    assert not group_size(b, 15)
    for offset, value in [(0, 0), (4, 2), (6, 0), (7, 32), (8, 1), (10, 1)]:
        header = bytearray(b[:16])
        header[offset] = value
        assert not group_size(bytes(header), 16)
    assert not group_size(b[:12] + bytes(4), 16)
    assert not group_size(b[:12] + b'\xff'*4, 16)
    size = pixels(b, len(b))
    assert size and not pixels(b, len(b) - 1)
    out = c.create_string_buffer(size)
    assert not start(ctx, b, len(b), out, size - 1)
    bands = start(ctx, b, len(b), out, size)
    assert bands
    digest = hashlib.sha256()
    for _ in range(b[7]):
        assert (step(ctx) if workers == 1 else pool_step(ctx, bands))
        for j, n in enumerate([area, area//4, area//4, area if b[6] & 128 else 0]):
            p = plane(ctx, j)
            assert bool(p) == bool(n)
            if p:
                digest.update(c.string_at(p, n))
    assert digest.hexdigest() == expected
    assert not step(ctx)
    if len(b) < 65536:
        # Preserve a plausible outer size so the inner parser sees truncation.
        for cut in (98, len(b) - 1):
            if cut >= len(b):
                continue
            partial = b[:12] + struct.pack('<I', cut) + b[16:cut]
            if start(ctx, partial, len(partial), out, size):
                assert not all(step(ctx) for _ in range(b[7]))
    return out


def measure(b, out, workers):
    samples = []
    for _ in range(6):
        s = time.perf_counter_ns()
        bands = start(ctx, b, len(b), out, len(out))
        assert bands
        for _ in range(30):
            assert (step(ctx) if workers == 1 else pool_step(ctx, bands))
            t = time.perf_counter_ns()
            samples.append(t - s)
            s = t
    return samples


def main(n):
    for line in Path('cases.txt').read_text().splitlines():
        key, digest = line.split()
        verify(Path('cases', key + '.pata').read_bytes(), digest, n)
    print(n, 'workers passed 31 group lengths', flush=True)
    if len(sys.argv) == 1:
        return
    manifest = json.loads(Path("manifest.json").read_text())
    timing = {}
    for key in sorted(manifest):
        b = Path(sys.argv[1], key + '.pata').read_bytes()
        sha, digest, _ = manifest[key]
        assert hashlib.sha256(b).hexdigest() == sha and b[7] == 30
        out = verify(b, digest, n)
        timing[key] = measure(b, out, n)
    Path(f'native{n}.json').write_text(json.dumps(timing) + '\n')


if __name__ == '__main__':
    if not __debug__:
        raise SystemExit("Assertions required")
    for n in (1, 2, 4):
        if n > 1:
            init(n)
        try:
            main(n)
        finally:
            if n > 1:
                close()
