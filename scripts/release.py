"""Package Pata downloads after the Go tests and browser build, via mise run release."""

import gzip
import hashlib
import os
from pathlib import Path
from subprocess import check_output, run
import sys
import tarfile
from tempfile import TemporaryDirectory

ZIG = Path("bench/runs/zig")
DIST = Path("dist")
# Download name, Go OS, Zig OS, .NET runtime prefix and shared library.
SYSTEMS = [
    ("linux", "linux", "linux-gnu", "linux", "libpata_native.so"),
    ("macos", "darwin", "macos", "osx", "libpata_native.dylib"),
    ("windows", "windows", "windows-msvc", "win", "pata_native.dll"),
]
ARCHES = [("x64", "amd64", "x86_64"), ("arm64", "arm64", "aarch64")]


def archive(output, files):
    """Preserve executable bits without storing local timestamps or ownership."""
    licenses = {"LICENSE": Path("LICENSE"), "PAKU-LICENSE": ZIG / "PAKU-LICENSE"}
    with gzip.GzipFile(output, "wb", mtime=0) as stream, tarfile.open(fileobj=stream, mode="w") as tar:
        for name, path in {**licenses, **files}.items():
            entry = tarfile.TarInfo(name)
            entry.size = path.stat().st_size
            if name in ("pata", "pata.exe"):
                entry.mode = 0o755
            with path.open("rb") as src:
                tar.addfile(entry, src)


def build(work):
    go_license = Path(check_output(["go", "env", "GOROOT"], text=True).strip()) / "LICENSE"
    native = {f"include/{name}": ZIG / name for name in ("pata.h", "movie.h")}
    dotnet = {"Pata.dll": Path("decoders/csharp/bin/Release/netstandard2.1/Pata.dll")}
    runtimes = []
    for system, goos, zig_os, runtime, shared in SYSTEMS:
        for arch, goarch, zig_arch in ARCHES:
            target = f"{system}-{arch}"
            print(f"Building {target}", flush=True)
            binary = "pata.exe" if system == "windows" else "pata"
            run(
                ["go", "build", "-trimpath", "-ldflags=-s -w", "-o", work / binary, "./cmd/pata"],
                env=dict(os.environ, GOOS=goos, GOARCH=goarch, CGO_ENABLED="0"),
                check=True,
            )
            archive(work / f"pata-cli-{target}.tar.gz", {binary: work / binary, "GO-LICENSE": go_license})

            # Both headers link against one library, including Paku audio.
            lib = "pata.lib" if system == "windows" else "libpata.a"
            output = work / target / lib
            output.parent.mkdir()
            run(
                ["zig", "build-obj", "native.zig", "-O", "ReleaseFast", "-fllvm", "-fstrip", "-fPIC",
                 "-target", f"{zig_arch}-{zig_os}", "-mcpu=baseline", f"-femit-bin={output.parent}/pata.o"],
                cwd=ZIG,
                check=True,
            )
            fmt = {"linux": "gnu", "macos": "darwin", "windows": "coff"}[system]
            run(["zig", "ar", f"--format={fmt}", "rcs", lib, "pata.o"], cwd=output.parent, check=True)
            native[f"lib/{target}/{lib}"] = output
            rid = f"{runtime}-{arch}"
            runtimes.append(rid)
            dotnet[f"runtimes/{rid}/native/{shared}"] = Path("bench/runs/native") / rid / shared

    archive(work / "pata-c.tar.gz", native)
    run([sys.executable, "decoders/zig/native.py", *runtimes], check=True)
    run(["dotnet", "run", "--project", "decoders/csharp/tests", "-c", "Release"], check=True)
    archive(work / "pata-dotnet.tar.gz", dotnet)

    web = {p.name: p for p in sorted(Path("decoders/zig/web").glob("*.js"))}
    for name in ("pata.wasm", "shared.wasm", "movie.wasm"):
        web[name] = ZIG / name
    archive(work / "pata-web.tar.gz", web)

    notice = work / "pata.wasm.LICENSE.txt"
    notice.write_bytes(Path("LICENSE").read_bytes())
    DIST.mkdir(exist_ok=True)
    hashes = []
    for asset in sorted(work.glob("*.tar.gz")) + [ZIG / "pata.wasm", notice]:
        data = asset.read_bytes()
        (DIST / asset.name).write_bytes(data)
        hashes.append(f"{hashlib.sha256(data).hexdigest()}  {asset.name}\n")
    (DIST / "SHA256SUMS").write_text("".join(hashes), encoding="ascii", newline="\n")


if __name__ == "__main__":
    with TemporaryDirectory() as directory:
        build(Path(directory).resolve())
