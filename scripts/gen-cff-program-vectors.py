#!/usr/bin/env python3
"""Write tests/stdlib/cff_program_vectors.fern: CFF font programs for the
tests of `parse_cff` of std/truetype, and what fontTools reads from each.

Run:  python3 scripts/gen-cff-program-vectors.py

The script needs fontTools. The file in the repository is from fontTools
4.46.0.

A CFF font program is the data of a `CFF ` table with no other table. A
PDF file holds such a program for a Type 1C font or for a CID font. The
script writes each program byte by byte, so that the programs use each
format of a charset and of an encoding. fontTools then reads each program,
and the script refuses a program that fontTools reads in a different way.

- `list` has a charset of format 0 and an encoding of format 0.
- `ranges` has a charset of format 1 and an encoding of format 1 with a
  supplement. Its font matrix is 5E-4, thus it has 2000 units to the em.
- `wide` has a charset of format 2 and the Standard encoding.
- `adobe` has the ISOAdobe charset and the Standard encoding.
- `expert` has the Expert charset and the Expert encoding.
- `cid` is a CID-keyed program. Its glyphs have the character identifiers
  5, 9, 10 and 300, and its font dict has a font matrix of 0.0005.
"""
import base64
import io
import os
import struct

from fontTools.cffLib import CFFFontSet, cffStandardStrings
from fontTools.pens.boundsPen import BoundsPen

OUT = os.path.join(os.path.dirname(__file__), '..', 'tests', 'stdlib', 'cff_program_vectors.fern')
# The outlines of the glyphs after glyph 0, in the order of the glyphs.
SHAPES = [
    [(100, 0), (100, 500), (600, 500), (600, 0)],
    [(100, 0), (400, 700), (700, 0)],
    [(50, 0), (50, 700), (150, 700), (150, 0)],
    [(0, 300), (0, 400), (500, 400), (500, 300)],
]


def index(items):
    """An INDEX with offsets of four bytes."""
    if not items:
        return b'\0\0'
    out = struct.pack('>HB', len(items), 4)
    at = 1
    for item in items:
        out += struct.pack('>I', at)
        at += len(item)
    return out + struct.pack('>I', at) + b''.join(items)


def whole(n):
    """A whole number of a DICT in five bytes, so that each DICT has the
    same length for each offset."""
    return b'\x1d' + struct.pack('>i', n)


def real(text):
    """A real number of a DICT from its text, as nibbles."""
    nibbles = []
    k = 0
    while k < len(text):
        if text[k:k + 2] == 'E-':
            nibbles.append(12)
            k += 2
            continue
        nibbles.append({'.': 10, 'E': 11, '-': 14}.get(text[k]) or int(text[k]))
        k += 1
    nibbles.append(15)
    if len(nibbles) % 2:
        nibbles.append(15)
    return b'\x1e' + bytes(16 * a + b for a, b in zip(nibbles[0::2], nibbles[1::2]))


def matrix(text):
    """The font matrix operator, with the scale `text`."""
    return real(text) + whole(0) + whole(0) + real(text) + whole(0) + whole(0) + b'\x0c\x07'


def charstring(points):
    """A Type 2 charstring of one contour of lines."""
    def number(n):
        return b'\x1c' + struct.pack('>h', n)
    if not points:
        return b'\x0e'
    out = number(points[0][0]) + number(points[0][1]) + b'\x15'
    for (ax, ay), (bx, by) in zip(points, points[1:]):
        out += number(bx - ax) + number(by - ay)
    return out + b'\x05\x0e'


def charset(form, ids):
    """A charset of the format `form` for the identifiers `ids` of the
    glyphs after glyph 0."""
    if form == 0:
        return b'\0' + b''.join(struct.pack('>H', n) for n in ids)
    runs = []
    for n in ids:
        if runs and runs[-1][0] + runs[-1][1] + 1 == n:
            runs[-1][1] += 1
        else:
            runs.append([n, 0])
    return bytes([form]) + b''.join(struct.pack('>HB' if form == 1 else '>HH', first, more) for first, more in runs)


def encoding(form, codes, more):
    """An encoding of the format `form`. `codes` has the code of each
    glyph after glyph 0. `more` has pairs of a code and a string
    identifier, for the supplement."""
    if form == 0:
        out = bytes([0, len(codes)]) + bytes(codes)
    else:
        runs = []
        for code in codes:
            if runs and runs[-1][0] + runs[-1][1] + 1 == code:
                runs[-1][1] += 1
            else:
                runs.append([code, 0])
        out = bytes([1, len(runs)]) + b''.join(bytes(run) for run in runs)
    if more:
        out = bytes([out[0] | 128]) + out[1:] + bytes([len(more)])
        out += b''.join(struct.pack('>BH', code, sid) for code, sid in more)
    return out


def program(strings, shapes, scale='', ids=None, form=0, codes=None, code_form=0, more=(), usual=0, cid=False):
    """A CFF font program. `usual` is 0, 1 or 2 for the charset and the
    encoding that a reader knows, when the program has no `ids` and no
    `codes`."""
    private = whole(500) + b'\x14'
    glyphs = [charstring([])] + [charstring(shape) for shape in shapes]
    parts = {'charset': charset(form, ids) if ids else b'',
             'encoding': encoding(code_form, codes, more) if codes else b'',
             'select': bytes([0] + [0] * len(glyphs)) if cid else b'',
             'chars': index(glyphs), 'private': private}

    def top(at):
        out = b''
        if cid:
            out += whole(391) + whole(392) + whole(0) + b'\x0c\x1e' + whole(301) + b'\x0c\x22'
            out += whole(at['dicts']) + b'\x0c\x24' + whole(at['select']) + b'\x0c\x25'
        elif scale:
            out += matrix(scale)
        out += whole(at['charset'] if ids else usual) + b'\x0f'
        if not cid:
            out += whole(at['encoding'] if codes else usual) + b'\x10'
            out += whole(len(private)) + whole(at['private']) + b'\x12'
        return out + whole(at['chars']) + b'\x11'

    def dicts(at):
        if not cid:
            return b''
        return index([(matrix(scale) if scale else b'') + whole(len(private)) + whole(at['private']) + b'\x12'])

    order = ['charset', 'encoding', 'select', 'dicts', 'chars', 'private']
    at = {name: 0 for name in order}
    for _ in range(2):
        head = b'\x01\x00\x04\x04' + index([b'FernProgram']) + index([top(at)]) + index(strings) + index([])
        parts['dicts'] = dicts(at)
        place = len(head)
        for name in order:
            at[name] = place
            place += len(parts[name])
    return head + b''.join(parts[name] for name in order)


def read(data):
    """What fontTools reads from the program `data`: the names of its
    glyphs, the glyph of each code, and the box of glyph 1."""
    fonts = CFFFontSet()
    fonts.decompile(io.BytesIO(data), None)
    top = fonts[0]
    names = list(top.charset)
    codes = []
    if not hasattr(top, 'ROS') and isinstance(top.Encoding, list):
        codes = ['%d:%d' % (code, names.index(name)) for code, name in enumerate(top.Encoding)
                 if name != '.notdef' and name in names]
    pen = BoundsPen(None)
    top.CharStrings[names[1]].draw(pen)
    return names, codes, [int(n) for n in pen.bounds]


def standard(names):
    """The glyph of each code in the Standard encoding."""
    from fontTools.encodings.StandardEncoding import StandardEncoding
    return ['%d:%d' % (code, names.index(name)) for code, name in enumerate(StandardEncoding)
            if name != '.notdef' and name in names]


def main():
    custom = [b'fern.one', b'fern.two']
    a, b = cffStandardStrings.index('A'), cffStandardStrings.index('B')
    ranges = dict(scale='5E-4', ids=[a, b, 391, 392], form=1, codes=[65, 66, 48, 49], code_form=1)
    fonts = [
        ('list', program(custom, SHAPES, ids=[a, b, 391, 392], codes=[65, 66, 1, 200]), 1000, None),
        ('ranges', program(custom, SHAPES, more=[(97, a), (250, 392)], **ranges), 2000, ['97:1', '250:4']),
        ('wide', program(custom, SHAPES, ids=[a, b, 391, 392], form=2), 1000, 'standard'),
        ('adobe', program([], SHAPES[:3]), 1000, 'standard'),
        ('expert', program([], SHAPES[:3], usual=1), 1000, 'none'),
        ('cid', program([b'Adobe', b'Identity'], SHAPES, scale='0.0005', ids=[5, 9, 10, 300], form=2, cid=True),
         2000, 'none'),
    ]
    lines = [
        '// Generated by scripts/gen-cff-program-vectors.py -- do not edit by hand.',
        '// CFF font programs for the tests of `parse_cff` of std/truetype, in',
        '// base64, and what fontTools reads from each.',
        '',
        '// `names` has the name of each glyph, and `codes` has each code of the',
        '// encoding with its glyph. `box` has the least x, the least y, the largest',
        '// x and the largest y of glyph 1.',
        'pub struct Case { name: string, data: string, cid: boolean, units: i32, names: string, codes: string, box: i32[] }',
        '',
        'pub function cases(): Case[] {',
        '  return [',
    ]
    for name, data, units, note in fonts:
        # fontTools does not read the supplement of an encoding, so it
        # reads the same program with no supplement.
        names, codes, box = read(program(custom, SHAPES, **ranges) if name == 'ranges' else data)
        if note == 'standard':
            codes = standard(names)
        elif note == 'none':
            codes = []
        elif note:
            codes = sorted(codes + note, key=lambda pair: int(pair.split(':')[0]))
        lines.append('    Case { name: "%s", data: "%s", cid: %s, units: %d, names: "%s", codes: "%s", box: [%s] },' % (
            name, base64.b64encode(data).decode('ascii'), 'true' if name == 'cid' else 'false', units,
            ' '.join(names), ' '.join(codes), ', '.join(str(n) for n in box)))
    lines += ['  ];', '}']
    with open(OUT, 'w') as out:
        out.write('\n'.join(lines) + '\n')


if __name__ == '__main__':
    main()
