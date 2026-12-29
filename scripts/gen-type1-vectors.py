#!/usr/bin/env python3
"""Write tests/stdlib/type1_vectors.fern: Type 1 font programs for the
tests of std/type1, and what fontTools reads from each.

Run:  python3 scripts/gen-type1-vectors.py

The script needs fontTools. The file in the repository is from fontTools
4.46.0.

The script writes each program itself, so that the programs use each
operator of a charstring and each form of a program. fontTools then reads
each program, and the script refuses a program that fontTools reads in a
different way.

- `plain` has an encrypted part of bytes and an encoding of entries.
- `hex` has an encrypted part of hexadecimal digits and the Standard
  encoding. Its words for the bytes of a charstring are `-|`, `|-` and `|`.
- `short` has charstrings with no first bytes that are not data.
- `pfb` has the segment headers of the PFB format.
- `wide` has a font matrix of 0.0005, thus it has 2000 units to the em.
- `apart` has its `CharStrings` dictionary after the private dictionary,
  and the word `dup` is before that dictionary. Some fonts have this form.

The `hostile` program has charstrings that a correct program does not
have. fontTools does not read them, and their outlines are from the
contracts of std/type1.

fontTools does not use the numbers of `sbw`. The glyph F has that
operator, and its width and its outline are from the Type 1 format.
"""
import base64
import os
import struct
import tempfile

from fontTools import t1Lib
from fontTools.misc import eexec
from fontTools.pens.recordingPen import RecordingPen

OUT = os.path.join(os.path.dirname(__file__), '..', 'tests', 'stdlib', 'type1_vectors.fern')

OPS = {'hstem': 1, 'vstem': 3, 'vmoveto': 4, 'rlineto': 5, 'hlineto': 6, 'vlineto': 7, 'rrcurveto': 8,
       'closepath': 9, 'callsubr': 10, 'return': 11, 'hsbw': 13, 'endchar': 14, 'rmoveto': 21, 'hmoveto': 22,
       'vhcurveto': 30, 'hvcurveto': 31, 'dotsection': (12, 0), 'vstem3': (12, 1), 'hstem3': (12, 2),
       'seac': (12, 6), 'sbw': (12, 7), 'div': (12, 12), 'callothersubr': (12, 16), 'pop': (12, 17),
       'setcurrentpoint': (12, 33)}

# The subroutines that each program with a flex has, and then:
# 4: a line up and a line to the right.
# 5: subroutine 4, then a line down.
# 6: hints only, for a change of the hints.
SUBRS = [
    '3 0 callothersubr pop pop setcurrentpoint return',
    '0 1 callothersubr return',
    '0 2 callothersubr return',
    'return',
    '300 vlineto 200 hlineto return',
    '4 callsubr -300 vlineto return',
    '0 20 hstem 100 30 vstem return',
]

FLEX = ('1 callsubr 150 5 rmoveto 2 callsubr 20 0 rmoveto 2 callsubr 40 -5 rmoveto 2 callsubr 90 0 rmoveto '
        '2 callsubr 90 0 rmoveto 2 callsubr 40 5 rmoveto 2 callsubr 20 0 rmoveto 2 callsubr 50 550 400 0 callsubr')

# `.notdef` is not the first charstring, and the module gives it glyph 0.
GLYPHS = {
    'space': '0 250 hsbw endchar',
    '.notdef': '0 500 hsbw endchar',
    # Lines. closepath does not move the current point.
    'A': ('50 600 hsbw 0 hmoveto 700 vlineto 500 hlineto -700 vlineto closepath '
          '-400 100 rmoveto 300 hlineto 0 500 rlineto -300 0 rlineto closepath endchar'),
    # Each operator of a curve.
    'B': ('80 650 hsbw 0 20 hstem 300 vmoveto 0 150 100 250 250 0 rrcurveto 150 100 -100 -150 hvcurveto '
          '-150 -100 -100 -150 vhcurveto -100 0 -150 50 0 100 rrcurveto closepath endchar'),
    # A subroutine that calls a subroutine, and each hint operator.
    'C': ('100 400 hsbw 0 50 hstem 0 60 vstem dotsection 0 10 100 10 200 10 hstem3 '
          '0 10 100 10 200 10 vstem3 0 hmoveto 5 callsubr closepath endchar'),
    'D': '0 700 hsbw 100 hmoveto 400 vlineto ' + FLEX + ' -400 vlineto closepath endchar',
    # A change of the hints, a division, and a number of each length.
    'E': ('120 800 hsbw 6 1 3 callothersubr pop callsubr 108 -108 rmoveto 1131 hlineto 3000 4 div vlineto '
          '-1131 hlineto 70000! 100 div 4 div -925 rlineto -1132 107 rlineto closepath endchar'),
    # A left side bearing with two parts.
    'F': '30 40 500 0 sbw 200 0 rlineto 0 200 rlineto -200 0 rlineto closepath endchar',
    'a': '40 480 hsbw 0 hmoveto 400 vlineto 400 hlineto -400 vlineto closepath endchar',
    'acute': '90 300 hsbw 500 vmoveto 100 200 rlineto 60 -30 rlineto -90 -170 rlineto closepath endchar',
    # The glyph a with the glyph acute above it.
    'aacute': '60 480 hsbw 90 130 60 97 194 seac',
}

# What fontTools reads for the glyph F, and what the Type 1 format gives.
SBW = ('F 0 M 0 0 L 200 0 L 200 200 L 0 200 Z', 'F 500 M 30 40 L 230 40 L 230 240 L 30 240 Z')

CODES = {32: 'space', 65: 'A', 66: 'B', 67: 'C', 68: 'D', 69: 'E', 70: 'F', 97: 'a', 180: 'acute',
         200: 'A', 225: 'aacute', 250: 'missing'}

# Subroutine 4 calls itself. The subroutines from 5 call the next one 4
# times, and the last one draws a line.
HOSTILE_SUBRS = SUBRS[:4] + ['20 vlineto 4 callsubr return'] + [
    ' '.join(['%d callsubr' % (k + 1)] * 4) + ' return' for k in range(5, 14)] + ['1 hlineto return']

BOX = '0 hmoveto 400 vlineto 400 hlineto -400 vlineto closepath endchar'

# Each glyph, and its width and its outline from the contracts of the
# module. An outline of None has many lines.
HOSTILE = {
    '.notdef': ('0 500 hsbw endchar', 500, ''),
    # A subroutine that calls itself stops at the depth of 10.
    'self': ('10 300 hsbw 4 callsubr 50 hlineto endchar', 300,
             'M 10 0 ' + ' '.join('L 10 %d' % (20 * k) for k in range(1, 11)) + ' L 60 200'),
    # More operators than the limit.
    'many': ('0 600 hsbw 5 callsubr endchar', 600, None),
    # More numbers than the stack holds.
    'tall': ('0 700 hsbw ' + '1 ' * 60 + 'rlineto endchar', 700, ''),
    'a': ('40 480 hsbw ' + BOX, 480, 'M 40 0 L 40 400 L 440 400 L 440 0 Z'),
    'AE': ('0 500 hsbw 0 0 0 65 97 seac', 500, 'M 40 0 L 40 400 L 440 400 L 440 0 Z'),
    # A part that has parts of its own draws nothing.
    'nest': ('25 480 hsbw 40 100 50 225 97 seac', 480, 'M 125 50 L 125 450 L 525 450 L 525 50 Z'),
    # A subroutine that the program does not have, a division by 0, an
    # other subroutine that the module does not know, a number that no
    # other subroutine gave back, the end of a flex with no flex, a
    # closepath with no open part, and a line with no move before it.
    'odd': ('0 400 hsbw 999 callsubr 100 0 div hlineto 30 40 2 99 callothersubr pop pop rlineto pop vlineto '
            '5 3 0 callothersubr pop pop setcurrentpoint 10 vlineto closepath closepath 7 hlineto endchar', 400,
            'M 0 0 L 0 0 L 30 40 L 30 40 L 0 10 Z M 0 10 L 7 10'),
    # A flex with 2 points only.
    'cut': ('0 300 hsbw 0 hmoveto 1 callsubr 10 0 rmoveto 2 callsubr 10 0 rmoveto 2 callsubr '
            '50 20 0 0 callsubr 30 vlineto endchar', 300, 'M 0 0 L 20 30'),
}


def number(word):
    """A number of a charstring. The text 'N!' gives the form of five
    bytes."""
    if word.endswith('!'):
        return b'\xff' + struct.pack('>i', int(word[:-1]))
    n = int(word)
    if -107 <= n <= 107:
        return bytes([n + 139])
    if 108 <= n <= 1131:
        return bytes([247 + ((n - 108) >> 8), (n - 108) & 255])
    if -1131 <= n <= -108:
        return bytes([251 + ((-n - 108) >> 8), (-n - 108) & 255])
    return b'\xff' + struct.pack('>i', n)


def charstring(text):
    out = b''
    for word in text.split():
        op = OPS.get(word)
        if op is None:
            out += number(word)
        else:
            out += bytes(op) if isinstance(op, tuple) else bytes([op])
    return out


def private(subrs, glyphs, len_iv, words, apart):
    """The text of the private dictionary and of the charstrings. `words`
    has the words before the bytes of a charstring, after a charstring and
    after a subroutine. `apart` puts the charstrings after the private
    dictionary."""
    before, after, put = words

    def coded(text):
        return eexec.encrypt(bytes(len_iv) + charstring(text), 4330)[0]
    procedures = [(before, b'string currentfile exch readstring pop'), (after, b'noaccess def'), (put, b'noaccess put')]
    if apart:
        # The charstrings are not in the private dictionary, thus the
        # three procedures are in `userdict`.
        out = b''.join(b'userdict /%s {%s} executeonly put\n' % pair for pair in procedures)
        out += b'dup /Private 8 dict dup begin\n'
    else:
        out = b'dup /Private 8 dict dup begin\n'
        out += b''.join(b'/%s {%s} executeonly def\n' % pair for pair in procedures)
    out += b'/BlueValues [] def\n/MinFeature {16 16} def\n/password 5839 def\n'
    if len_iv != 4:
        out += b'/lenIV %d def\n' % len_iv
    out += b'/Subrs %d array\n' % len(subrs)
    for k, text in enumerate(subrs):
        data = coded(text)
        out += b'dup %d %d %s ' % (k, len(data), before) + data + b' %s\n' % put
    start = b'end noaccess put\ndup' if apart else b'2 index'
    out += b'%s\n%s /CharStrings %d dict dup begin\n' % (after, start, len(glyphs))
    for name, text in glyphs.items():
        data = coded(text)
        out += b'/%s %d %s ' % (name.encode(), len(data), before) + data + b' %s\n' % after
    out += b'end\nreadonly put\n' if apart else b'end\nend\nreadonly put\nnoaccess put\n'
    return out + b'dup /FontName get exch definefont pop\nmark currentfile closefile\n'


def program(subrs=SUBRS, glyphs=GLYPHS, len_iv=4, standard=False, hexed=False, scale='0.001',
            words=(b'RD', b'ND', b'NP'), codes=CODES, apart=False):
    """The three parts of a Type 1 font program: the text, the encrypted
    part and the end. `codes` has the name of the glyph of each code, for
    a program that does not have the Standard encoding."""
    head = b'%!PS-AdobeFont-1.0: FernType1 001.000\n% /Encoding StandardEncoding def\n12 dict begin\n'
    head += b'/FontInfo 2 dict dup begin\n/FullName (Fern \\(Type 1\\)) readonly def\n'
    head += b'/Notice (No /Encoding StandardEncoding def (here)) readonly def\nend readonly def\n'
    head += b'/FontName /FernType1 def\n/PaintType 0 def\n/FontType 1 def\n'
    head += b'/FontMatrix [%s 0 0 %s 0 0] readonly def\n' % (scale.encode(), scale.encode())
    if standard:
        head += b'/Encoding StandardEncoding def\n'
    else:
        head += b'/Encoding 256 array\n0 1 255 {1 index exch /.notdef put} for\n'
        for code, name in codes.items():
            head += b'dup %d /%s put\n' % (code, name.encode())
        head += b'readonly def\n'
    head += b'/FontBBox {0 -200 1400 900} readonly def\ncurrentdict end\ncurrentfile eexec\n'
    body = eexec.encrypt(b'Fern' + private(subrs, glyphs, len_iv, words, apart), 55665)[0]
    if hexed:
        text = body.hex().upper().encode()
        body = b'\n'.join(text[k:k + 64] for k in range(0, len(text), 64))
    return head, body, b'\n' + (b'0' * 64 + b'\n') * 8 + b'cleartomark\n'


def pfb(head, body, tail):
    """The three parts with the segment headers of the PFB format."""
    def part(kind, data):
        return bytes([128, kind]) + struct.pack('<I', len(data)) + data
    return part(1, head) + part(2, body) + part(1, tail) + bytes([128, 3])


def whole(n):
    assert n == int(n), n
    return '%d' % n


def outline(glyphs, name, dx=0, dy=0):
    """The outline of a glyph as text. A glyph of two parts has the
    outline of each part at the place that fontTools gives."""
    pen = RecordingPen()
    glyphs[name].draw(pen)
    out = []
    for verb, points in pen.value:
        if verb == 'addComponent':
            part, matrix = points
            assert matrix[:4] == (1, 0, 0, 1), matrix
            out.append(outline(glyphs, part, matrix[4], matrix[5]))
        elif verb == 'closePath':
            out.append('Z')
        elif verb != 'endPath':
            letter = {'moveTo': 'M', 'lineTo': 'L', 'curveTo': 'C'}[verb]
            out.append(' '.join([letter] + [whole(x + dx) + ' ' + whole(y + dy) for x, y in points]))
    return ' '.join(part for part in out if part)


def read(data, suffix):
    """What fontTools reads from the program `data`: the units to the em,
    the name of the glyph of each code, and the width and the outline of
    each glyph."""
    with tempfile.NamedTemporaryFile(suffix=suffix, delete=False) as f:
        f.write(data)
    try:
        font = t1Lib.T1Font(f.name)
        glyphs = font.getGlyphSet()
        drawn = {}
        for name in glyphs.keys():
            # fontTools knows the width of a glyph after it draws the glyph.
            shape = outline(glyphs, name)
            drawn[name] = ('%s %s %s' % (name, whole(glyphs[name].width), shape)).strip()
        return round(1 / font['FontMatrix'][0]), list(font['Encoding']), drawn
    finally:
        os.unlink(f.name)


def quoted(text):
    return '"' + text + '"'


def main():
    names = ['.notdef'] + [name for name in GLYPHS if name != '.notdef']
    programs = [
        ('plain', b''.join(program()), '.pfa'),
        ('hex', b''.join(program(standard=True, hexed=True, words=(b'-|', b'|-', b'|'))), '.pfa'),
        ('short', b''.join(program(len_iv=0)), '.pfa'),
        ('pfb', pfb(*program()), '.pfb'),
        ('wide', b''.join(program(scale='0.0005')), '.pfa'),
        ('apart', b''.join(program(apart=True)), '.pfa'),
    ]
    lines = [
        '// Generated by scripts/gen-type1-vectors.py -- do not edit by hand.',
        '// Type 1 font programs for the tests of std/type1, in base64, and what',
        '// fontTools reads from each.',
        '',
        '// `codes` has each code of the encoding with its glyph.',
        'pub struct Case { name: string, data: string, units: i32, codes: string }',
        '',
        'pub function cases(): Case[] {',
        '  return [',
    ]
    first = None
    for name, data, suffix in programs:
        units, encoding, drawn = read(data, suffix)
        assert set(drawn) == set(names), (name, sorted(drawn))
        assert drawn['F'] == SBW[0], drawn['F']
        drawn['F'] = SBW[1]
        drawn = [drawn[glyph] for glyph in names]
        first = first or drawn
        assert drawn == first, name
        codes = ['%d:%d' % (code, names.index(glyph)) for code, glyph in enumerate(encoding)
                 if glyph != '.notdef' and glyph in names]
        lines.append('    Case { name: "%s", data: "%s", units: %d, codes: "%s" },' % (
            name, base64.b64encode(data).decode('ascii'), units, ' '.join(codes)))
    lines += ['  ];', '}', '', '// The name of each glyph of each program.', 'pub function names(): string[] {',
              '  return [%s];' % ', '.join(quoted(name) for name in names), '}', '',
              '// The name, the width and the outline of each glyph of each program.',
              'pub function outlines(): string[] {', '  return [']
    lines += ['    %s,' % quoted(text) for text in first]
    hostile = b''.join(program(subrs=HOSTILE_SUBRS, glyphs={name: text for name, (text, _, _) in HOSTILE.items()}))
    lines += ['  ];', '}', '', '// A program with charstrings that a correct program does not have.',
              'pub function hostile(): string {', '  return %s;' % quoted(base64.b64encode(hostile).decode('ascii')),
              '}', '', '// The name, the width and the outline of each glyph of that program. A',
              '// glyph with many lines has "many" for its outline.',
              'pub function hostile_outlines(): string[] {', '  return [']
    lines += ['    %s,' % quoted(('%s %d %s' % (name, width, 'many' if drawn is None else drawn)).strip())
              for name, (_, width, drawn) in HOSTILE.items()]
    lines += ['  ];', '}']
    with open(OUT, 'w') as out:
        out.write('\n'.join(lines) + '\n')


if __name__ == '__main__':
    main()
