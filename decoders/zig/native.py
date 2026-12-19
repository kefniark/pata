"""Build the combined Pata and Paku shared library for .NET or any C ABI client."""
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import tempfile

src = Path(__file__).resolve().parent
root = src.parents[1]
systems = {
    'linux': ('linux', 'libpata_native.so'),
    'osx': ('macos', 'libpata_native.dylib'),
    'win': ('windows-gnu', 'pata_native.dll'),
}
arches = {'x64': 'x86_64', 'arm64': 'aarch64'}


def host():
    system = {'Linux': 'linux', 'Darwin': 'osx', 'Windows': 'win'}.get(platform.system())
    arch = {'x86_64': 'x64', 'amd64': 'x64', 'aarch64': 'arm64', 'arm64': 'arm64'}.get(platform.machine().lower())
    return f'{system}-{arch}'


def build(work, rid):
    system, _, arch = rid.partition('-')
    if system not in systems or arch not in arches:
        raise SystemExit(f'Unsupported target {rid}. Use linux, osx or win with -x64 or -arm64.')
    os_name, name = systems[system]
    out = root / 'bench/runs/native' / rid
    out.mkdir(parents=True, exist_ok=True)
    subprocess.run(['zig', 'build-lib', 'native.zig', '--name', 'pata_native', '-dynamic', '-O', 'ReleaseFast',
                    '-fllvm', '-fstrip', '-target', f'{arches[arch]}-{os_name}', '-mcpu=baseline',
                    f'-femit-bin={name}'], check=True, cwd=work)
    shutil.copyfile(work / name, out / name)
    shutil.copyfile(root / 'LICENSE', out / 'PATA-LICENSE.txt')
    shutil.copyfile(paku / 'LICENSE', out / 'PAKU-LICENSE.txt')
    print(out / name)


subprocess.run(['go', 'mod', 'download', 'github.com/kefniark/paku'], check=True, cwd=root)
paku = Path(subprocess.check_output(['go', 'list', '-m', '-f', '{{.Dir}}', 'github.com/kefniark/paku'],
                                    text=True, cwd=root).strip())
with tempfile.TemporaryDirectory() as temp:
    work = Path(temp)
    for path in [*src.glob('*.zig'), paku / 'decoders/zig/paku.zig']:
        shutil.copyfile(path, work / path.name)
    subprocess.run([sys.executable, src / 'gen.py', root], cwd=work, check=True)
    for rid in sys.argv[1:] or [host()]:
        build(work, rid)
