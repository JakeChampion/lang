#!/usr/bin/env python3
"""Write the tables of std/pdf/text.

Usage: scripts/gen-pdf-text-tables.py

The script replaces the tables in internal/stdlib/std/pdf/text.fern.md: the
code points of five encodings, and the glyph names with their code points.
The tables are between the comment lines `// The code point of each code of
StandardEncoding` and `// The order of the bytes`.

The data comes from the Python package reportlab 5.2.0: the encodings of
ISO 32000-1 Annex D, and the Adobe Glyph List 2.0 (licenses/adobe-glyph-list).
The names of the glyphs of ZapfDingbats are not in that list. Their code
points come from the Python package pypdf 7.4.2.

MacRomanEncoding has no character for some codes from 128. The table has
the character of Mac OS Roman for those codes. The code 109 of the font
Symbol is the Greek letter mu, and the glyph list gives the micro sign.
"""
from pathlib import Path

from pypdf._codecs import zapfding
from reportlab.pdfbase import _fontdata, _glyphlist

listed = _glyphlist._glyphname2unicode
encodings = _fontdata.encodings
RANGES = [(0x20, 0x24f), (0x2b0, 0x2ff), (0x370, 0x4ff), (0x2000, 0x23ff), (0x25a0, 0x266f), (0xfb00, 0xfb06)]
TABLES = [('STANDARD', 'StandardEncoding', 'StandardEncoding'), ('WIN', 'WinAnsiEncoding', 'WinAnsiEncoding'),
          ('MAC', 'MacRomanEncoding', 'MacRomanEncoding'), ('SYMBOL', 'SymbolEncoding', 'the encoding of the font Symbol'),
          ('DINGBATS', 'ZapfDingbatsEncoding', 'the encoding of the font ZapfDingbats')]

names = {name: point for name, point in listed.items() if any(low <= point <= high for low, high in RANGES)}
dingbats = {}
for code, name in enumerate(encodings['ZapfDingbatsEncoding']):
    if name and name not in listed:
        dingbats[name] = ord(zapfding._zapfding_encoding[code])
names.update(dingbats)


def point(table, code):
    name = encodings[table][code]
    if name is None:
        return 0
    return names.setdefault(name, dingbats.get(name) or listed[name])


lines = []
for constant, table, title in TABLES:
    points = [point(table, code) for code in range(256)]
    if constant == 'MAC':
        points = [p or (ord(bytes([code]).decode('mac_roman')) if code >= 128 else 0) for code, p in enumerate(points)]
    if constant == 'SYMBOL':
        points[109] = 0x3bc
    lines += [f'// The code point of each code of {title}. 0 is a code with no character.',
              f'const {constant}: i32[] = [' + ', '.join(f'0x{p:04x}' if p else '0' for p in points) + '];', '']
order = sorted(names)
lines += ['// The glyph names that the module knows, in the order of their bytes.',
          'const NAMES: string[] = [' + ', '.join(f'"{name}"' for name in order) + '];', '',
          '// The code point of each name of `NAMES`.',
          'const POINTS: i32[] = [' + ', '.join(f'0x{names[name]:04x}' for name in order) + '];', '', '']

path = Path(__file__).resolve().parent.parent / 'internal/stdlib/std/pdf/text.fern.md'
text = path.read_text()
start = text.index('// The code point of each code of StandardEncoding')
end = text.index('// The order of the bytes')
path.write_text(text[:start] + '\n'.join(lines) + text[end:])
