"""Generate Zig constants from the existing Go decoder's canonical tables."""
from pathlib import Path
import re
import sys

root = Path(sys.argv[1])
source = (root / 'tables.go').read_text()
with open('tables.zig', 'w') as f:
    for name, t in [('initial', 'u16'), ('scanBand', 'u8'), ('zigzag', 'u8')]:
        body = re.search(r'var ' + name + r' [^{]+\{([^}]+)\}', source)[1]
        print('pub const ' + name + ' = [_]' + t + '{' + body + '};', file=f)
Path('bank.bin').write_bytes((root / 'decoders/bank.bin').read_bytes())
