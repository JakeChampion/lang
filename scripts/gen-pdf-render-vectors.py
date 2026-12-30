#!/usr/bin/env python3
"""Write tests/stdlib/pdf_render_vectors.fern: pages of PDF files and the
colours of their pixels, for the tests of std/pdf/render.

Run:  python3 scripts/gen-pdf-render-vectors.py

The script needs pypdfium2. It writes one PDF file for each case, and
PDFium draws the page at one pixel for each unit. The file in the
repository is from pypdfium2 5.14.0 with PDFium 156.0.8076.0.

PDFium and std/pdf/render do not give the same level to each pixel. They
do not make the same lines from a curve. PDFium also covers more of a
pixel than the area of a stroke at a sharp corner. Thus each case has a
`slack`, which is the largest difference that the test permits for one
level of one pixel. The slack of a case is the difference of
std/pdf/render at the time of writing, and a few levels more. The test
also permits a mean difference of one level at most.

The cases with text have a font program that the script makes with
fontTools. The file in the repository is from fontTools 4.46.0. PDFium
draws small text from a bitmap of each glyph. It puts each bitmap at a
whole pixel, and it makes the sides of a glyph less sharp. Thus PDFium
draws each case with text at four times its size. A pixel of the vector
is the mean of 16 pixels of PDFium.

Some content is not in a case, because PDFium does not draw it as the
PDF standard tells:

- A line of a width below one pixel. PDFium makes such a line thicker.
- A path of one rectangle with a side between two pixels. PDFium moves
  such a side to the nearest pixel.
- A CMYK colour. PDFium does not use the conversion of the standard.
- A fill after `cs` with no `sc`. PDFium does not give the colour its
  first value in the new space.
- A dash that ends near a corner, where PDFium leaves a hole.
- A function of type 0 with two or more inputs and samples that are not
  on a plane. PDFium does not use each corner of a cell of the table.
  The table of the `DeviceN` case has its samples on a plane.
- A shading with a sharp change of colour, and a side of a shading
  between two circles. PDFium and std/pdf/render do not have the colour
  of a shading at the same place in a pixel.
- A shading with a box and a background. PDFium paints the background
  only in the box.
- A pattern of tiles with a scale or a turn that is not a quarter of a
  turn. PDFium gives a cell a whole number of pixels, and it moves each
  cell to a whole pixel. Two cases have steps that are not whole pixels.
  PDFium draws them at 16 times their size, and a pixel of the vector is
  the mean of 256 pixels of PDFium.
- A pattern of tiles in a paint with an alpha, when its cell also has an
  alpha. PDFium does not use the alpha of the paint there.
- Text of a Type 3 font with a pattern as its colour. PDFium paints such
  text gray.
- A glyph of a Type 3 font with an alpha from an `ExtGState`. PDFium
  does not use that alpha.
- A glyph of a Type 3 font with two fills that have a side between two
  pixels. PDFium paints the glyph as one bitmap.
- An annotation of the kind `Widget`. PDFium draws a field of a form
  only for a caller that has a form environment.
- An annotation with no appearance stream. PDFium makes an appearance
  for some kinds, and std/pdf/render paints none.
- The sides of a mesh. PDFium paints a pixel when a triangle covers a
  part of it, and std/pdf/render paints a pixel when its middle is in
  the triangle. Each case with a mesh has a clip in the mesh.
- A patch with a function, and a patch with a fast change of colour.
  The levels of PDFium differ by 10 from the colour at the middle of a
  pixel, also at 64 times the size.

The cases with a Type 3 font are also at four times their size. The
stencil of a glyph has its samples with no filter. PDFium did not read
an inline image with the `AHx` filter in a glyph.

tests/stdlib/pdf_render_test.fern and
tests/stdlib/pdf_render_text_test.fern have tests of those parts.

A case has the keys of its page, the keys of its resources and its
content. `extra` has the objects after the content, and the first of
them is object 5. A case of optional content also has keys of the
catalog. `rgb` has two hexadecimal digits for the red, the green and
the blue of each pixel, row after row. The test and this script make
the same objects from a case.

PDFium and the two modules read optional content differently in four
conditions, and the cases have no such file. PDFium gives a group the
`ViewState` of its `Usage` when the configuration has no `AS` array.
It does not use the policy of a membership dictionary with one group.
It hides the content of an expression that it cannot read. It paints
an annotation whose optional content is off.

PDFium also paints two files with a blend mode differently, and the
cases have no such file. It gives the mode `Normal` to an array of
blend modes. In a transparency group that is not isolated, it gives a
blend mode the colour of the pixels below the group.

PDFium paints two files with a soft mask differently, and the cases
have no such file. For a form that is not a transparency group, it
applies the mask to each object of the form and then to the form. For
a pattern of tiles, it also applies the mask to the content of a cell.

PDFium paints three files with a `Lab` space differently, and the
cases have no such file. It does not use the white point of the space.
It does not hold a number of a colour in the range of the space. For
an image with no `Decode` array, it reads a* and b* from -128 to 127.
Thus each `Lab` space of the cases has the white point of sRGB and
that range, and each colour is a colour that sRGB has.
"""
import importlib.util
import io
import os
import tempfile

import pypdfium2
from fontTools.cffLib import cffStandardStrings
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.t2CharStringPen import T2CharStringPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib.tables._c_m_a_p import CmapSubtable

BOX = '/MediaBox [0 0 32 32]'
CIRCLE = '16 4 m 22.6 4 28 9.4 28 16 c 28 22.6 22.6 28 16 28 c 9.4 28 4 22.6 4 16 c 4 9.4 9.4 4 16 4 c'


def form(keys, content):
    """The object of a form with the keys `keys` and the content `content`."""
    return '<< /Type /XObject /Subtype /Form %s /Length %d >>\nstream\n%s\nendstream' % (keys, len(content), content)


def calculator(keys, text):
    """The object of a function of type 4 with the program `text`."""
    return '<< /FunctionType 4 %s /Length %d >>\nstream\n%s\nendstream' % (keys, len(text), text)


def sampled(keys, digits):
    """The object of a function of type 0. `digits` has two hexadecimal
    digits for each byte of the samples."""
    return ('<< /FunctionType 0 %s /Filter /ASCIIHexDecode /Length %d >>\nstream\n%s>\nendstream'
            % (keys, len(digits) + 1, digits))


# Four bars with the tints 0, 0.25, 0.5 and 1 of the space S1, and a line
# with the tint 0.75.
BARS = ('/S1 cs 0 scn 0 0 8 32 re f 0.25 scn 8 0 8 32 re f 0.5 sc 16 0 8 32 re f 1 scn 24 0 8 16 re f '
        '/S1 CS 0.75 SCN 4 w 2 24 m 30 24 l S')
# The red for the tints to 0.5, and the black for the tints after it.
TO_RED = '<< /FunctionType 2 /Domain [0 1] /C0 [1 1 1] /C1 [1 0 0] /N 1 >>'
TO_BLACK = '<< /FunctionType 2 /Domain [0 1] /C0 [1 0 0] /C1 [0 0 0] /N 2 >>'

ORDER = ['.notdef', 'space', 'A', 'B', 'C', 'D']
ADVANCES = {'.notdef': 500, 'space': 300, 'A': 650, 'B': 650, 'C': 500, 'D': 500}
# The left side of the outline of each glyph.
LEFT = {'.notdef': 0, 'space': 0, 'A': 0, 'B': 0, 'C': 50, 'D': 3000}


def rectangle(left, bottom, right, top):
    pen = TTGlyphPen(None)
    pen.moveTo((left, bottom))
    pen.lineTo((left, top))
    pen.lineTo((right, top))
    pen.lineTo((right, bottom))
    pen.closePath()
    return pen.glyph()


def glyphs():
    """The glyphs of the test fonts: a triangle with a hole, a shape with
    two curves, a rectangle, and a rectangle that is three ems from its
    origin."""
    out = {}
    for name in ('.notdef', 'space'):
        out[name] = TTGlyphPen(None).glyph()
    pen = TTGlyphPen(None)
    for points in ([(0, 0), (300, 700), (600, 0)], [(200, 150), (400, 150), (300, 400)]):
        pen.moveTo(points[0])
        pen.lineTo(points[1])
        pen.lineTo(points[2])
        pen.closePath()
    out['A'] = pen.glyph()
    pen = TTGlyphPen(None)
    pen.moveTo((0, 0))
    pen.lineTo((0, 700))
    pen.lineTo((300, 700))
    pen.qCurveTo((600, 700), (600, 350))
    pen.qCurveTo((600, 0), (300, 0))
    pen.closePath()
    out['B'] = pen.glyph()
    out['C'] = rectangle(50, 0, 450, 500)
    out['D'] = rectangle(3000, 0, 3400, 500)
    return out


def subtable(form, platform, encoding, codes):
    table = CmapSubtable.newSubtable(form)
    table.platformID = platform
    table.platEncID = encoding
    table.language = 0
    table.cmap = codes
    return table


def program(subtables, order=ORDER, shapes=None, metrics=None):
    """A font program with 1000 units to the em and the character maps
    `subtables`."""
    builder = FontBuilder(1000, isTTF=True)
    builder.setupGlyphOrder(order)
    builder.setupCharacterMap({})
    builder.setupGlyf(shapes or glyphs())
    builder.setupHorizontalMetrics(metrics or {name: (ADVANCES[name], LEFT[name]) for name in ORDER})
    builder.setupHorizontalHeader(ascent=800, descent=-200)
    builder.setupPost()
    font = builder.font
    font['head'].created = 0
    font['head'].modified = 0
    font.recalcTimestamp = False
    if subtables:
        font['cmap'].tables = subtables
    else:
        del font['cmap']
    data = io.BytesIO()
    font.save(data)
    return data.getvalue()


LETTERS = {32: 'space', 65: 'A', 66: 'B', 67: 'C', 68: 'D'}
UNICODE = program([subtable(4, 3, 1, LETTERS)])
SYMBOL = program([subtable(4, 3, 0, {0xF000 + code: name for code, name in LETTERS.items()})])
MAC = program([subtable(0, 1, 0, LETTERS)])
BARE = program([])
# A font program whose left side bearings are not the left sides of its
# outlines. A rasterizer moves "C" 50 units to the left and "B" 100 units
# to the right.
MOVED = program([subtable(4, 3, 1, LETTERS)],
                metrics={name: (ADVANCES[name], {'C': 0, 'B': 100}.get(name, LEFT[name])) for name in ORDER})
# Font programs whose maps have no code for the rectangle. The `post`
# table of each has the name of each glyph. The rectangle has the name
# "C" in `POSTED`, and the name "fern.c" in `POSTED_OWN` and in
# `POSTED_SYMBOL`.
SHORT = {32: 'space', 65: 'A', 66: 'B'}
OWN_ORDER = ['fern.c' if name == 'C' else name for name in ORDER]
OWN_SHAPES = dict(zip(OWN_ORDER, [glyphs()[name] for name in ORDER]))
OWN_METRICS = dict(zip(OWN_ORDER, [(ADVANCES[name], LEFT[name]) for name in ORDER]))
POSTED = program([subtable(4, 3, 1, SHORT)])
POSTED_OWN = program([subtable(4, 3, 1, SHORT)], OWN_ORDER, OWN_SHAPES, OWN_METRICS)
POSTED_SYMBOL = program([subtable(4, 3, 0, {0xF000 + code: name for code, name in SHORT.items()})],
                        OWN_ORDER, OWN_SHAPES, OWN_METRICS)
WIDTHS = ' '.join(str(ADVANCES[LETTERS[code]]) if code in LETTERS else '0' for code in range(32, 69))
# A font program with 80 glyphs after the glyph 0. The glyph `k` is a
# rectangle that is 500 units high and `50 * (k % 8 + 1)` units wide. The
# last glyph is a square of 4 ems.
MANY_ORDER = ['.notdef'] + ['g%d' % k for k in range(1, 81)]
MANY_SHAPES = {name: rectangle(0, 0, 50 * (k % 8 + 1), 500) if k else TTGlyphPen(None).glyph()
               for k, name in enumerate(MANY_ORDER)}
MANY_SHAPES['g80'] = rectangle(-2000, -2000, 2000, 2000)
MANY = program([], MANY_ORDER, MANY_SHAPES,
               {name: (500, -2000 if name == 'g80' else 0) for name in MANY_ORDER})


def font_file(data):
    """The object of the font program `data`, as hexadecimal digits."""
    digits = data.hex().upper() + '>'
    return '<< /Length %d /Length1 %d /Filter /ASCIIHexDecode >>\nstream\n%s\nendstream' % (len(digits), len(data), digits)


def descriptor(flags, number):
    """A font descriptor with the flags `flags`, whose font program is the
    object `number`."""
    return ('<< /Type /FontDescriptor /FontName /Test /Flags %d /FontBBox [0 0 600 700] /ItalicAngle 0 /Ascent 800 '
            '/Descent -200 /CapHeight 700 /StemV 80 /FontFile2 %d 0 R >>' % (flags, number))


def simple(keys, flags, data):
    """The objects 5 to 7 of a simple font with the keys `keys`."""
    font = '<< /Type /Font /Subtype /TrueType /BaseFont /Test /FirstChar 32 /LastChar 68 /Widths [%s] %s /FontDescriptor 6 0 R >>'
    return [font % (WIDTHS, keys), descriptor(flags, 7), font_file(data)]


def composite(encoding, keys, data, more):
    """The objects 5 to 8 of a composite font with the encoding
    `encoding`. `keys` has more keys of the font below it, and `more` has
    the objects from 9."""
    font = '<< /Type /Font /Subtype /Type0 /BaseFont /Test /Encoding /%s /DescendantFonts [6 0 R] >>' % encoding
    below = ('<< /Type /Font /Subtype /CIDFontType2 /BaseFont /Test /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) '
             '/Supplement 0 >> /DW 500 /W [1 [300 650 650 500]] %s /FontDescriptor 7 0 R >>' % keys)
    return [font, below, descriptor(4, 8), font_file(data)] + more


F1 = '/Font << /F1 5 0 R >>'
WIN = simple('/Encoding /WinAnsiEncoding', 32, UNICODE)


def script(name):
    """The module of the script `name` of this directory, which writes a
    font program byte by byte."""
    path = os.path.join(os.path.dirname(os.path.abspath(__file__)), name + '.py')
    spec = importlib.util.spec_from_file_location(name.replace('-', '_'), path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


CFF = script('gen-cff-program-vectors')
CFF_NAMES = [b'fern.one', b'fern.two']
# The glyphs of a CFF font program: "A" is a square, "B" is a triangle,
# "fern.one" is a tall bar and "fern.two" is a flat bar. The encoding of
# the program gives them the codes of "A", "B", "C" and "D".
CFF_IDS = [cffStandardStrings.index('A'), cffStandardStrings.index('B'), 391, 392]
CFF_CODED = CFF.program(CFF_NAMES, CFF.SHAPES, ids=CFF_IDS, codes=[65, 66, 67, 68])
# The same program with 2000 units to the em.
CFF_LARGE = CFF.program(CFF_NAMES, CFF.SHAPES, scale='5E-4', ids=CFF_IDS, form=1, codes=[65, 66, 67, 68], code_form=1)
# A CID-keyed program with 2000 units to the em. Its glyphs have the
# character identifiers 5, 9, 10 and 300.
CFF_CID = CFF.program([b'Adobe', b'Identity'], CFF.SHAPES, scale='0.0005', ids=[5, 9, 10, 300], form=2, cid=True)


def opentype():
    """A font program with tables and CFF outlines. It has the glyphs of
    `CFF_CODED` and a Unicode map for "A" and "B"."""
    order = ['.notdef', 'A', 'B', 'fern.one', 'fern.two']
    strings = {}
    for name, shape in zip(order, [[]] + CFF.SHAPES):
        pen = T2CharStringPen(500, None)
        if shape:
            pen.moveTo(shape[0])
            for point in shape[1:]:
                pen.lineTo(point)
            pen.closePath()
        strings[name] = pen.getCharString()
    builder = FontBuilder(1000, isTTF=False)
    builder.setupGlyphOrder(order)
    builder.setupCharacterMap({65: 'A', 66: 'B'})
    builder.setupCFF('FernProgram', {}, strings, {})
    builder.setupHorizontalMetrics({name: (500, 0) for name in order})
    builder.setupHorizontalHeader(ascent=800, descent=-200)
    builder.setupPost()
    font = builder.font
    font['head'].created = 0
    font['head'].modified = 0
    font.recalcTimestamp = False
    data = io.BytesIO()
    font.save(data)
    return data.getvalue()


CFF_TABLES = opentype()


def cff_file(data, subtype):
    """The object of the CFF font program `data`, as hexadecimal digits."""
    digits = data.hex().upper() + '>'
    return '<< /Length %d /Subtype /%s /Filter /ASCIIHexDecode >>\nstream\n%s\nendstream' % (len(digits), subtype, digits)


def type1(keys, flags, data, subtype='Type1C'):
    """The objects 5 to 7 of a Type 1 font with the keys `keys`. Its font
    program is a `FontFile3` stream with the subtype `subtype`."""
    font = '<< /Type /Font /Subtype /Type1 /BaseFont /Test /FirstChar 32 /LastChar 68 /Widths [%s] %s /FontDescriptor 6 0 R >>'
    return [font % (WIDTHS, keys), descriptor(flags, 7).replace('/FontFile2', '/FontFile3'), cff_file(data, subtype)]


def cid_keyed(data, widths, subtype='CIDFontType0C'):
    """The objects 5 to 8 of a composite font with CFF outlines and the
    `W` array `widths`. Its font program is a `FontFile3` stream with the
    subtype `subtype`."""
    font = '<< /Type /Font /Subtype /Type0 /BaseFont /Test /Encoding /Identity-H /DescendantFonts [6 0 R] >>'
    below = ('<< /Type /Font /Subtype /CIDFontType0 /BaseFont /Test /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) '
             '/Supplement 0 >> /DW 500 /W [%s] /FontDescriptor 7 0 R >>' % widths)
    return [font, below, descriptor(4, 8).replace('/FontFile2', '/FontFile3'), cff_file(data, subtype)]

T1 = script('gen-type1-vectors')
T1_NAMES = ['A', 'B', 'fern.one', 'fern.two']


def charstring(points, width):
    """The text of a Type 1 charstring of one contour of lines."""
    out = '0 %d hsbw %d %d rmoveto' % (width, points[0][0], points[0][1])
    for (ax, ay), (bx, by) in zip(points, points[1:]):
        out += ' %d %d rlineto' % (bx - ax, by - ay)
    return out + ' closepath endchar'


def plain_program(**form):
    """The three parts of a Type 1 font program with the glyphs of the CFF
    font programs. The encoding of the program gives them the codes of
    "A", "B", "C" and "D", unless `form` asks for the Standard encoding."""
    glyphs = {'.notdef': '0 500 hsbw endchar'}
    for name, shape in zip(T1_NAMES, CFF.SHAPES):
        glyphs[name] = charstring(shape, 650 if name in 'AB' else 500)
    return T1.program(subrs=[], glyphs=glyphs, codes=dict(zip([65, 66, 67, 68], T1_NAMES)), **form)


def plain_file(parts):
    """The object of the Type 1 font program `parts`, as hexadecimal
    digits."""
    digits = b''.join(parts).hex().upper() + '>'
    lengths = ' '.join('/Length%d %d' % (k + 1, len(part)) for k, part in enumerate(parts))
    return '<< /Length %d %s /Filter /ASCIIHexDecode >>\nstream\n%s\nendstream' % (len(digits), lengths, digits)


def plain(keys, flags, parts):
    """The objects 5 to 7 of a Type 1 font with the keys `keys`. Its font
    program is a `FontFile` stream."""
    font = '<< /Type /Font /Subtype /Type1 /BaseFont /Test /FirstChar 32 /LastChar 68 /Widths [%s] %s /FontDescriptor 6 0 R >>'
    return [font % (WIDTHS, keys), descriptor(flags, 7).replace('/FontFile2', '/FontFile'), plain_file(parts)]


# Each case: its name, the keys of its page, the keys of its resources,
# its content, its objects after the content, and its slack.
# The appearance of an annotation: a red half, a blue half and a line.
FLAG_CONTENT = '1 0 0 rg 0 0 6 8 re f 0 0 1 rg 6 0 6 8 re f 0 g 1 w 2 2 m 10 6 l S'
FLAG = form('/BBox [0 0 12 8]', FLAG_CONTENT)

CASES = [
    ('fills', BOX, '', '1 0 0 rg 4 4 12 10 re f 0 0.5 0 rg 16.5 6 m 28 9.25 l 20 27.5 l f', [], 5),
    ('the even-odd rule', BOX, '', '0 0 1 rg 4 4 24 24 re 10.5 10.5 11 11 re f* 0.5 g 13 13 m 19 13 l 19 19 l 13 19 l f', [], 5),
    ('a fill of curves', BOX, '', '0.4 g ' + CIRCLE + ' f', [], 10),
    ('a stroke', BOX, '', '3 w 1 J 1 j 0 0 1 RG 5 6 m 26 9 l 9 25 l S', [], 22),
    ('a stroke with dashes in a transform', BOX, '', 'q 1 0 0.3 1 0 0 cm 2 w [4 2] 1 d 4 6 m 20 6 l S 3 w 8 12 m 8 27 l S Q', [], 5),
    ('a fill and a stroke', BOX, '', '0.9 0.8 0.1 rg 0.1 0.1 0.6 RG 2 w 1 j 6 6 m 26 8 l 16 26 l b', [], 32),
    ('a clip', BOX, '', '10 4 m 28 16 l 10 28 l h W n 1 0 0 rg 0 0 32 32 re f 0 g 4 w 0 16 m 32 16 l S', [], 5),
    ('a clip in a saved state', BOX, '',
     'q 4 4 24 24 re 12 12 8 8 re W* n 0 0.6 0.6 rg 0 0 32 32 re f Q 0.5 g 0 0 8 8 re f', [], 4),
    ('two clips', BOX, '', CIRCLE + ' W n 0 0 m 20.5 0 l 11.5 32 l 0 32 l h W n 0.8 0.2 0.2 rg 0 0 32 32 re f', [], 12),
    ('the alpha of a graphics state', BOX, '/ExtGState << /GS1 << /ca 0.5 /CA 0.25 >> >>',
     '1 0 0 rg 4 4 16 16 re f /GS1 gs 0 0 1 rg 12 12 16 16 re f 4 w 0 G 2 30 m 30 2 l S', [], 5),
    ('colour spaces', BOX, '',
     '0.25 g 2 2 10 10 re f /DeviceRGB cs 0.2 0.4 0.8 sc 14 14 12 12 re f /DeviceGray CS 0.3 SC 3 w 4 20 m 12 28 l S '
     '0.7 G 20 4 m 28 4 l S /DeviceGray cs 0.6 sc 16 6 4 4 re f', [], 5),
    ('an indexed colour space', BOX, '/ColorSpace << /CS0 [/Indexed /DeviceRGB 2 <FF000000FF000000FF>] >>',
     '/CS0 cs 0 sc 2 2 8 28 re f 1 sc 12 2 8 28 re f 2 scn 22 2 8 28 re f', [], 4),
    ('a Separation space with a program', BOX, '/ColorSpace << /S1 [/Separation /Spot /DeviceRGB 5 0 R] >>', BARS,
     [calculator('/Domain [0 1] /Range [0 1 0 1 0 1]', '{ dup 0.5 mul exch dup 1 exch sub exch 0.25 mul }')], 4),
    ('a Separation space with a function of type 2 and a gray space', BOX,
     '/ColorSpace << /S1 [/Separation /Black /DeviceGray << /FunctionType 2 /Domain [0 1] /C0 [1] /C1 [0.1] /N 1.5 >>] >>',
     BARS, [], 4),
    ('a Separation space with a function of type 3', BOX, '/ColorSpace << /S1 [/Separation /All /DeviceRGB 5 0 R] >>',
     BARS, ['<< /FunctionType 3 /Domain [0 1] /Functions [6 0 R 7 0 R] /Bounds [0.5] /Encode [0 1 0 1] >>',
            TO_RED, TO_BLACK], 4),
    ('a DeviceN space with a table', BOX, '/ColorSpace << /S1 [/DeviceN [/First /Second] /DeviceRGB 5 0 R] >>',
     '/S1 cs 0 0 scn 0 0 8 16 re f 1 0 scn 8 0 8 16 re f 0 1 scn 16 0 8 16 re f 1 1 scn 24 0 8 16 re f '
     '0.5 0.5 scn 0 16 16 16 re f 0.25 0.75 scn 16 16 16 16 re f /S1 CS 0.8 0.1 SCN 2 w 0 16 m 32 16 l S',
     [sampled('/Domain [0 1 0 1] /Range [0 1 0 1 0 1] /Size [2 2] /BitsPerSample 8', 'ffffff00ff80ff00bf000040')], 4),
    ('a DeviceN space with three inks and a program', BOX,
     '/ColorSpace << /S1 [/DeviceN [/First /Second /Third] /DeviceRGB 5 0 R] >>',
     '/S1 cs 0.2 0.5 0.9 scn 0 0 16 32 re f 1 0 0.3 scn 16 0 16 16 re f 0 1 1 scn 16 16 16 16 re f',
     [calculator('/Domain [0 1 0 1 0 1] /Range [0 1 0 1 0 1]', '{ exch 3 -1 roll 2 index 0.5 gt { 0.5 mul } if }')], 4),
    ('an indexed colour space of Separation colours', BOX,
     '/ColorSpace << /S1 [/Indexed [/Separation /Spot /DeviceRGB 5 0 R] 2 <0080FF>] >>',
     '/S1 cs 0 sc 2 2 8 28 re f 1 sc 12 2 8 28 re f 2 scn 22 2 8 28 re f',
     [calculator('/Domain [0 1] /Range [0 1 0 1 0 1]', '{ dup 0.5 mul exch dup 1 exch sub exch 0.25 mul }')], 4),
    ('a Separation space with the ink None', BOX,
     '/ColorSpace << /S0 [/Separation /None /DeviceRGB 5 0 R] /S1 [/Separation /Spot /DeviceRGB 5 0 R] >>',
     '1 0 0 rg 0 0 32 32 re f /S0 cs 0.5 scn 4 4 24 24 re f /S0 CS 1 SCN 4 w 0 16 m 32 16 l S /S1 cs 1 scn 12 12 8 8 re f',
     [calculator('/Domain [0 1] /Range [0 1 0 1 0 1]', '{ pop 0 0 1 }')], 4),
    ('a form', BOX, '/XObject << /Fm0 5 0 R >>', 'q 2 0 0 1 4 4 cm /Fm0 Do Q q 0 1 -1 0 30 14 cm /Fm0 Do Q',
     [form('/BBox [0 0 10 10]', '0 0.5 1 rg -5 -5 30 12 re f 1 0.5 0 rg 5 5 m 20 5 l 5 20 l f')], 4),
    ('a form with a matrix and resources', BOX, '/XObject << /Fm0 5 0 R >> /ExtGState << /GS1 << /LW 5 >> >>',
     '/GS1 gs /Fm0 Do 0 0 m 32 32 l S',
     [form('/BBox [0 0 16 16] /Matrix [1 0 0 1 8 8] /Resources << /ExtGState << /GS1 << /LW 1 /LC 2 >> >> >>',
           'q q q Q Q Q Q Q 0 0.6 0 RG /GS1 gs 3 3 m 13 3 l 13 13 l S')], 37),
    ('the pen of a graphics state', BOX, '/ExtGState << /GS2 << /LW 4 /LC 2 /LJ 2 /D [[6 3] 0] >> >>',
     '/GS2 gs 6 6 m 26 6 l 26 26 l S', [], 4),
    ('curves with one control point', BOX, '', '2 w 4 4 m 10 20 20 20 v 28 28 30 10 y S', [], 26),
    ('a page with a rotation', '/MediaBox [0 0 32 24] /Rotate 90', '',
     '1 0 0 rg 2 2 12 6 re f 0 0 1 rg 20 12 8 10 re f', [], 4),
    ('a page with a rotation the other way', '/MediaBox [0 0 32 24] /Rotate 270', '',
     '1 0 0 rg 2 2 12 6 re f 0 0 1 rg 20 12 8 10 re f', [], 4),
    ('a page that is upside down', '/MediaBox [0 0 32 24] /Rotate 180', '',
     '1 0 0 rg 2 2 12 6 re f 0 0 1 rg 20 12 8 10 re f', [], 4),
    ('a crop box', '/MediaBox [0 0 32 32] /CropBox [4 8 28 30]', '',
     '0 0.5 0 rg 0 0 16 16 re f 0.5 0 0.5 rg 16.5 16.5 m 36 16.5 l 36 36 l 20.5 36 l f', [], 6),
    ('an annotation', BOX + ' /Annots [5 0 R]', '', '0.9 g 0 0 32 32 re f',
     ['<< /Type /Annot /Subtype /Stamp /Rect [4 6 28 22] /AP << /N 6 0 R >> >>', FLAG], 4),
    ('an annotation with a matrix', BOX + ' /Annots [5 0 R]', '', '0.9 g 0 0 32 32 re f',
     ['<< /Type /Annot /Subtype /Stamp /Rect [8 4 16 28] /AP << /N 6 0 R >> >>',
      form('/BBox [0 0 12 8] /Matrix [0 1 -1 0 3 5]', FLAG_CONTENT)], 5),
    ('an annotation with a turn', BOX + ' /Annots [5 0 R]', '', '0.9 g 0 0 32 32 re f',
     ['<< /Type /Annot /Subtype /Stamp /Rect [2 2 30 30] /AP << /N 6 0 R >> >>',
      form('/BBox [0 0 12 8] /Matrix [0.866 0.5 -0.5 0.866 0 0]', FLAG_CONTENT)], 7),
    ('the state of an annotation', BOX + ' /Annots [5 0 R 6 0 R]', '', '0.9 g 0 0 32 32 re f',
     ['<< /Type /Annot /Subtype /Stamp /Rect [2 2 14 10] /AS /Off /AP << /N << /On 7 0 R /Off 8 0 R >> >> >>',
      '<< /Type /Annot /Subtype /Stamp /Rect [16 16 28 24] /AS /On /AP << /N << /On 7 0 R /Off 8 0 R >> >> >>',
      FLAG, form('/BBox [0 0 12 8]', '0 0.5 0 rg 0 0 12 8 re f')], 5),
    ('the flags of an annotation', BOX + ' /Annots [5 0 R 6 0 R 7 0 R 8 0 R]', '', '0.9 g 0 0 32 32 re f',
     ['<< /Type /Annot /Subtype /Stamp /Rect [2 2 14 10] /F 2 /AP << /N 9 0 R >> >>',
      '<< /Type /Annot /Subtype /Stamp /Rect [16 2 28 10] /F 32 /AP << /N 9 0 R >> >>',
      '<< /Type /Annot /Subtype /Stamp /Rect [2 16 14 24] /F 4 /AP << /N 9 0 R >> >>',
      '<< /Type /Annot /Subtype /Popup /Rect [16 16 28 24] /AP << /N 9 0 R >> >>', FLAG], 5),
    ('annotations after content that leaves a state', BOX + ' /Annots [5 0 R 6 0 R]', '',
     '0.9 g 0 0 32 32 re f q 0 0 8 8 re W n 0 0 1 rg 3 w',
     ['<< /Type /Annot /Subtype /Stamp /Rect [4 4 28 20] /AP << /N 7 0 R >> >>',
      '<< /Type /Annot /Subtype /Stamp /Rect [10 12 22 28] /AP << /N 8 0 R >> >>',
      form('/BBox [0 0 12 8]', '0 0 12 8 re f'), form('/BBox [0 0 6 8]', '1 0 0 rg 0 0 6 8 re f 0 0 m 6 8 l S')], 6),
]

# The cases with text. PDFium draws each of them at `FINE` pixels for each
# unit. A pixel of the vector is the mean of a square of those pixels.
# The colours of the shadings: two colours, three colours, and a tint for
# a `Separation` space. Each colour changes by half of its range at most,
# because PDFium has only 256 colours for a shading.
WARM = '<< /FunctionType 2 /Domain [0 1] /C0 [1 0.5 0.25] /C1 [0.5 0.75 0.75] /N 1 >>'
STOPS = ('<< /FunctionType 3 /Domain [0 1] /Bounds [0.5] /Encode [0 1 0 1] /Functions ['
         '<< /FunctionType 2 /Domain [0 1] /C0 [1 1 1] /C1 [1 0.5 0.5] /N 1 >> '
         '<< /FunctionType 2 /Domain [0 1] /C0 [1 0.5 0.5] /C1 [0.5 0.5 1] /N 1 >>] >>')
TINT = '<< /FunctionType 2 /Domain [0 1] /C0 [1 1 1] /C1 [0.5 0.75 0.5] /N 1 >>'
LEVEL = '<< /FunctionType 2 /Domain [0 1] /C0 [%s] /C1 [%s] /N 1 >>'


def shading(kind, keys, function=WARM, space='/DeviceRGB'):
    """The dictionary of a shading of the type `kind`."""
    return '<< /ShadingType %d /ColorSpace %s %s /Function %s >>' % (kind, space, keys, function)


# PDFium has the colour of a shading at a corner of each pixel, and
# std/pdf/render has the colour at the middle. Thus PDFium draws each of
# these cases at 16 times its size. A shading with no colour past an end
# has that end at a place where the two programs paint the same pixels.
SHADE_FINE = 16
SHADE_CASES = [
    ('an axial shading', BOX, '/Shading << /Sh1 %s >>' % shading(2, '/Coords [0 0 32 0] /Extend [true true]'),
     '/Sh1 sh', [], 4),
    ('an axial shading in a transform and a clip', BOX,
     '/Shading << /Sh1 %s >>' % shading(2, '/Coords [4 4 20 12] /Extend [true true]', STOPS),
     'q 4 4 m 28 6 l 16 28 l h W n 1 0.2 -0.2 1 3 -2 cm /Sh1 sh Q', [], 7),
    ('an axial shading with no colour past its ends', BOX,
     '/Shading << /Sh1 %s >>' % shading(2, '/Coords [8 0 23.9 0]'),
     '0.5 g 0 0 32 32 re f /Sh1 sh', [], 5),
    ('an axial shading with a domain, one function for each number, and a box', BOX,
     '/Shading << /Sh1 %s >>' % shading(2, '/Coords [0 2 0 30] /Domain [1 3] /Extend [true true] /BBox [4 4 28 20]',
                                        '[%s %s %s]' % (LEVEL.replace('[0 1]', '[1 3]') % ('1', '0.5'),
                                                        LEVEL.replace('[0 1]', '[1 3]') % ('0.25', '0.75'),
                                                        LEVEL.replace('[0 1]', '[1 3]') % ('0.5', '1'))),
     '/Sh1 sh', [], 4),
    ('a radial shading', BOX,
     '/Shading << /Sh1 %s >>' % shading(3, '/Coords [16 16 0 16 16 14] /Extend [false true]', STOPS),
     '/Sh1 sh', [], 8),
    ('a radial shading with one circle in the other circle', BOX,
     '/Shading << /Sh1 %s >>' % shading(3, '/Coords [12 14 3 16 16 15] /Extend [true true]'),
     '/Sh1 sh', [], 5),
    ('a radial shading in a Separation space with the alpha of the fill', BOX,
     '/ExtGState << /GS1 << /ca 0.5 >> >> /Shading << /Sh1 %s >>'
     % shading(3, '/Coords [16 16 20 16 16 2] /Extend [true true]', '<< /FunctionType 2 /Domain [0 1] /N 1 >>',
               '[/Separation /Spot /DeviceRGB %s]' % TINT),
     '0 0 1 rg 0 0 16 32 re f /GS1 gs /Sh1 sh', [], 4),
    ('a shading of a function of a point', BOX,
     '/Shading << /Sh1 %s >>' % shading(1, '/Domain [0 1 0 2] /Matrix [32 0 0 16 0 0]', '5 0 R'),
     '/Sh1 sh', [calculator('/Domain [0 1 0 2] /Range [0 1 0 1 0 1]', '{ 2 copy mul 0.25 mul exch 0.25 mul 0.5 add exch 3 -1 roll 0.5 mul 3 1 roll }')], 4),
    ('a pattern with a shading as a fill and as a stroke', BOX,
     '/Pattern << /P1 << /PatternType 2 /Shading %s /Matrix [0.5 0 0 0.5 4 2] >> >>'
     % shading(2, '/Coords [0 0 48 48] /Extend [true true]', STOPS),
     'q 2 0 0 2 -8 -8 cm /Pattern cs /P1 scn 6 6 8 8 re f Q /Pattern CS /P1 SCN 4 w 2 28 m 30 28 l S '
     '0 0 1 rg 20 20 4 4 re f', [], 5),
    ('a pattern with a shading and a background', BOX,
     '/Pattern << /P1 << /PatternType 2 /Shading %s >> >>'
     % shading(2, '/Coords [8 0 23.9 0] /Background [0 0.5 0]'),
     '/Pattern cs /P1 scn 0 4 32 24 re f', [], 5),
    ('a pattern with a shading in a form', BOX, '/XObject << /Fm0 5 0 R >>',
     'q 0.5 0 0 0.5 0 0 cm /Fm0 Do Q q 0.5 0 0 0.5 16 16 cm /Fm0 Do Q',
     [form('/BBox [0 0 32 32] /Resources << /Pattern << /P1 << /PatternType 2 /Shading %s >> >> >>'
           % shading(3, '/Coords [16 16 0 16 16 16] /Extend [true true]'),
           '/Pattern cs /P1 scn 0 0 32 32 re f')], 5),
]

def tiles(keys, content):
    """The object of a pattern of tiles with the keys `keys` and the content
    `content`."""
    return '<< /PatternType 1 /TilingType 1 %s /Length %d >>\nstream\n%s\nendstream' % (keys, len(content), content)

# Two squares, red and blue, in a cell of 8 by 8.
CHECK = '1 0 0 rg 0 0 4 4 re f 0 0 1 rg 4 4 4 4 re f'
# A triangle in a cell of 8 by 8.
WEDGE = '1 1 m 7 2 l 3 7 l f'
ALL = '0 0 32 32 re f'

TILE_CASES = [
    ('tiles with their own colours', BOX, '/Pattern << /P1 5 0 R >>', '/Pattern cs /P1 scn ' + ALL,
     [tiles('/PaintType 1 /BBox [0 0 8 8] /XStep 8 /YStep 8', CHECK)], 2),
    ('tiles with a space between them and a matrix', BOX, '/Pattern << /P1 5 0 R >>',
     '0.9 0.9 0.5 rg ' + ALL + ' /Pattern cs /P1 scn 2 2 28 28 re f',
     [tiles('/PaintType 1 /BBox [0 0 4 4] /XStep 8 /YStep 6 /Matrix [1 0 0 1 3 2]', CHECK + ' 0 0.5 0 rg 1 1 m 3 1 l 2 3 l f')], 3),
    ('tiles with the colour of the paint', BOX,
     '/Pattern << /P1 5 0 R >> /ColorSpace << /Cs1 [/Pattern /DeviceRGB] >>',
     '/Cs1 cs 0.2 0.6 0.4 /P1 scn ' + ALL + ' 0.8 0.2 0.2 /P1 scn 8 8 16 16 re f',
     [tiles('/PaintType 2 /BBox [0 0 8 8] /XStep 8 /YStep 8', '0 0 1 rg ' + WEDGE)], 4),
    ('tiles with a larger matrix in a stroke', BOX, '/Pattern << /P1 5 0 R >>',
     '/Pattern CS /P1 SCN 6 w 5 5 22 22 re S',
     [tiles('/PaintType 1 /BBox [0 0 8 8] /XStep 8 /YStep 8 /Matrix [2 0 0 2 0 0]', CHECK + ' 0 0.6 0 rg ' + WEDGE)], 3),
    ('tiles with a quarter of a turn', BOX, '/Pattern << /P1 5 0 R >>', '/Pattern cs /P1 scn ' + ALL,
     [tiles('/PaintType 1 /BBox [0 0 8 6] /XStep 8 /YStep 6 /Matrix [0 1 -1 0 30 1]', CHECK + ' 0 0.6 0 rg 5 1 m 7 1 l 6 3 l f')], 3),
    ('tiles on a page with a quarter of a turn', BOX + ' /Rotate 90', '/Pattern << /P1 5 0 R >>', '/Pattern cs /P1 scn ' + ALL,
     [tiles('/PaintType 1 /BBox [0 0 8 6] /XStep 8 /YStep 6 /Matrix [1 0 0 -1 2 31]', CHECK + ' 0 0.6 0 rg 5 1 m 7 1 l 6 3 l f')], 3),
    ('tiles in a paint with an alpha', BOX, '/Pattern << /P1 5 0 R >> /ExtGState << /GS1 << /ca 0.5 >> >>',
     '0 0.6 0 rg 0 0 32 16 re f /GS1 gs /Pattern cs /P1 scn ' + ALL,
     [tiles('/PaintType 1 /BBox [0 0 8 8] /XStep 8 /YStep 8', CHECK)], 3),
    ('tiles with an alpha in the cell', BOX, '/Pattern << /P1 5 0 R >>',
     '0 0.6 0 rg 0 0 32 16 re f /Pattern cs /P1 scn ' + ALL,
     [tiles('/PaintType 1 /BBox [0 0 8 8] /XStep 8 /YStep 8 /Resources << /ExtGState << /GS2 << /ca 0.25 >> >> >>',
            CHECK + ' /GS2 gs 0 g 0 4 4 4 re f 1 0 0 rg 2 2 4 4 re f')], 4),
    ('tiles with a box that is larger than the steps', BOX, '/Pattern << /P1 5 0 R >>', '/Pattern cs /P1 scn ' + ALL,
     [tiles('/PaintType 1 /BBox [0 0 12 12] /XStep 8 /YStep 8', '1 0 0 rg 0 0 6 6 re f 0 0 1 rg 7 7 4 4 re f')], 2),
    ('tiles with a cell that is larger than the page', BOX, '/Pattern << /P1 5 0 R >>', '/Pattern cs /P1 scn ' + ALL,
     [tiles('/PaintType 1 /BBox [0 0 48 48] /XStep 48 /YStep 48 /Matrix [1 0 0 1 -8 -8]', '1 0 0 rg 10 10 m 40 14 l 20 40 l f 0 0 1 rg 0 0 12 48 re f')], 3),
    ('tiles in a form and in a transform', BOX, '/XObject << /F1 5 0 R >>', 'q 1 0 0 1 3 5 cm /F1 Do Q',
     [form('/BBox [0 0 24 24] /Resources << /Pattern << /P1 6 0 R >> >>', '/Pattern cs /P1 scn 0 0 24 24 re f'),
      tiles('/PaintType 1 /BBox [0 0 8 8] /XStep 8 /YStep 8', CHECK)], 2),
    ('tiles with tiles in a cell', BOX, '/Pattern << /P1 5 0 R >>', '/Pattern cs /P1 scn ' + ALL,
     [tiles('/PaintType 1 /BBox [0 0 16 16] /XStep 16 /YStep 16 /Resources << /Pattern << /P2 6 0 R >> >>',
            '0.9 g 0 0 16 16 re f /Pattern cs /P2 scn 2 2 12 12 re f'),
      tiles('/PaintType 1 /BBox [0 0 4 4] /XStep 4 /YStep 4', '1 0 0 rg 0 0 2 2 re f')], 2),
]

# PDFium draws these cases at 16 times their size.
FINE_TILE_CASES = [
    ('tiles with steps of 5.5 and 4.5 pixels', BOX, '/Pattern << /P1 5 0 R >>', '/Pattern cs /P1 scn ' + ALL,
     [tiles('/PaintType 1 /BBox [0 0 5.5 4.5] /XStep 5.5 /YStep 4.5',
            '0.2 0.4 0.8 rg 0 0 5.5 4.5 re f 1 0.8 0 rg 1 1 m 4.5 1.5 l 2 3.5 l f')], 3),
    ('tiles with steps of 2.5 pixels and a different colour at each side', BOX, '/Pattern << /P1 5 0 R >>',
     '/Pattern cs /P1 scn ' + ALL,
     [tiles('/PaintType 1 /BBox [0 0 2.5 2.5] /XStep 2.5 /YStep 2.5',
            '0 0 1 rg 0 0 1 2.5 re f 0 1 0 rg 1.5 0 1 2.5 re f 1 0 0 rg 0 2 2.5 0.5 re f')], 3),
    ('tiles with a quarter of a turn and steps of 3.5 and 2.5 pixels', BOX,
     '/Pattern << /P1 5 0 R >> /ColorSpace << /Cs1 [/Pattern /DeviceRGB] >>',
     '0.9 0.9 0.5 rg ' + ALL + ' /Cs1 cs 0.2 0.3 0.7 /P1 scn ' + ALL,
     [tiles('/PaintType 2 /BBox [0 0 7 5] /XStep 7 /YStep 5 /Matrix [0 0.5 -0.5 0 31 1]', '1 1 m 6 1.5 l 2 4 l f')], 3),
]

FINE = 4
TEXT_CASES = [
    ('text of a font with a Unicode map', BOX, F1, 'BT /F1 20 Tf 2 8 Td 0 0 0.8 rg (ACB) Tj ET', WIN, 11),
    ('text of a symbol font', BOX, F1, 'BT /F1 20 Tf 2 8 Td (CA) Tj 0.5 g (B) Tj ET', simple('', 4, SYMBOL), 7),
    ('text of a font with a Macintosh map', BOX, F1, 'BT /F1 20 Tf 2 8 Td (BC) Tj ET',
     simple('/Encoding /MacRomanEncoding', 32, MAC), 11),
    ('text of a font with a Macintosh map and no encoding', BOX, F1, 'BT /F1 20 Tf 2 8 Td (CB) Tj ET',
     simple('', 4, MAC), 11),
    ('text of a composite font', BOX, F1, 'BT /F1 20 Tf 2 8 Td <00040002> Tj ET',
     composite('Identity-H', '/CIDToGIDMap /Identity', BARE, []), 5),
    ('text of a composite font with a map of glyphs', BOX, F1, 'BT /F1 20 Tf 2 8 Td <00020001> Tj ET',
     composite('Identity-H', '/CIDToGIDMap 9 0 R', BARE,
               ['<< /Length 13 /Filter /ASCIIHexDecode >>\nstream\n000000040003>\nendstream']), 11),
    ('the text state', BOX, F1,
     'BT /F1 10 Tf 12 TL 2 20 Td 1 Tc (CC) Tj 0 Tc 50 Tz (C) Tj T* 100 Tz 4 Tw (C C) Tj 3 Ts (C) Tj ET', WIN, 7),
    ('text with numbers between its strings', BOX, F1,
     'BT /F1 10 Tf 2 20 Td [(C) -500 (C) 200 (C)] TJ 0 -9 TD (C) Tj T* (C) \' 2 0 (C) " ET', WIN, 6),
    ('text in a matrix', BOX, F1, 'BT /F1 12 Tf 0.8 0.6 -0.6 0.8 12 4 Tm (AB) Tj ET', WIN, 13),
    ('the text render modes', BOX, F1,
     'BT /F1 14 Tf 0 0.6 0 rg 0.8 0 0 RG 1 w 1 Tr 2 18 Td (A) Tj 2 Tr (C) Tj 3 Tr (C) Tj 0 Tr (C) Tj '
     '7 Tr 2 -16 Td (B) Tj ET 0 0 1 rg 0 0 32 8 re f', WIN, 29),
    ('text in a saved state and in a form', BOX, F1 + ' /XObject << /Fm0 8 0 R >>',
     'BT /F1 10 Tf 2 20 Td q /F1 20 Tf Q (C) Tj ET /Fm0 Do',
     WIN + [form('/BBox [0 0 32 32] /Resources << /Font << /F2 5 0 R >> >>', 'BT /F2 16 Tf 14 4 Td (B) Tj ET')], 13),
    ('text of a vertical font', BOX, F1, 'BT /F1 10 Tf 16 30 Td <00040002> Tj ET',
     composite('Identity-V', '/CIDToGIDMap /Identity', BARE, []), 22),
    ('text of a vertical font with a `DW2` array', BOX, F1, 'BT /F1 10 Tf 16 30 Td <00040002> Tj ET',
     composite('Identity-V', '/CIDToGIDMap /Identity /DW2 [600 -1400]', BARE, []), 22),
    ('text of a vertical font with a `W2` array', BOX, F1, 'BT /F1 10 Tf 16 30 Td <000400020004> Tj ET',
     composite('Identity-V', '/CIDToGIDMap /Identity /W2 [4 [-700 -400 900] 2 2 -1300 900 500]', BARE, []), 22),
    ('text of a font with left side bearings that move its glyphs', BOX, F1, 'BT /F1 20 Tf 2 8 Td (CB) Tj ET',
     simple('/Encoding /WinAnsiEncoding', 32, MOVED), 11),
    ('text of a font with a character in its `post` table only', BOX, F1, 'BT /F1 20 Tf 2 8 Td (CB) Tj ET',
     simple('/Encoding /WinAnsiEncoding', 32, POSTED), 11),
    ('text of a font with a name of its encoding in its `post` table only', BOX, F1, 'BT /F1 20 Tf 2 8 Td (DB) Tj ET',
     simple('/Encoding << /BaseEncoding /WinAnsiEncoding /Differences [68 /fern.c] >>', 32, POSTED_OWN), 11),
    ('text of a symbol font with a name of its encoding in its `post` table only', BOX, F1,
     'BT /F1 20 Tf 2 8 Td (DB) Tj ET', simple('/Encoding << /Differences [68 /fern.c] >>', 4, POSTED_SYMBOL), 11),
]
# The cases with text of a CFF font program. PDFium moves the sides of
# such a glyph to whole pixels. It also adds one row of pixels to a thin
# bar of a program that does not have 1000 units to the em. Thus it draws
# each of these cases at `CFF_FINE` pixels for each side of a pixel. The
# sizes put the upright sides of the glyphs on half pixels.
CFF_FINE = 32
CFF_CASES = [
    ('text of a font with a CFF program and no encoding', BOX, F1, 'BT /F1 10 Tf 2 8 Td (ADB) Tj ET',
     type1('', 4, CFF_CODED), 11),
    ('text of a font with a CFF program and a base encoding', BOX, F1, 'BT /F1 10 Tf 2 8 Td (BA) Tj ET',
     type1('/Encoding /WinAnsiEncoding', 32, CFF_CODED), 11),
    ('text of a font with a CFF program and differences', BOX, F1, 'BT /F1 10 Tf 2 8 Td (ABC) Tj ET',
     type1('/Encoding << /Type /Encoding /Differences [65 /fern.two /A] >>', 4, CFF_CODED), 11),
    ('text of a font with a CFF program of 2000 units to the em', BOX, F1, 'BT /F1 20 Tf 2 8 Td (AD) Tj ET',
     type1('', 4, CFF_LARGE), 11),
    ('text of a composite font with a CFF program', BOX, F1, 'BT /F1 20 Tf 2 8 Td <00050009012c> Tj ET',
     cid_keyed(CFF_CID, '5 [650] 9 [650 500] 300 [500]'), 11),
    ('text of a composite font with a CFF program that has glyph names', BOX, F1, 'BT /F1 10 Tf 2 8 Td <000200010004> Tj ET',
     cid_keyed(CFF_CODED, '1 [650 650]'), 11),
    ('text of a font with tables and CFF outlines', BOX, F1, 'BT /F1 10 Tf 2 8 Td (BCA) Tj ET',
     type1('/Encoding << /Type /Encoding /BaseEncoding /WinAnsiEncoding /Differences [67 /fern.one] >>', 32, CFF_TABLES,
           'OpenType'), 11),
    ('text of a composite font with tables and CFF outlines', BOX, F1, 'BT /F1 10 Tf 2 8 Td <000100030002> Tj ET',
     cid_keyed(CFF_TABLES, '1 [650 650]', 'OpenType'), 11),
]


# The cases with text of a Type 1 font program. PDFium draws them as it
# draws the cases with a CFF font program.
T1_CASES = [
    ('text of a font with a Type 1 program and no encoding', BOX, F1, 'BT /F1 10 Tf 2 8 Td (ADB) Tj ET',
     plain('', 4, plain_program()), 11),
    ('text of a font with a Type 1 program and a base encoding', BOX, F1, 'BT /F1 10 Tf 2 8 Td (BA) Tj ET',
     plain('/Encoding /WinAnsiEncoding', 32, plain_program()), 11),
    ('text of a font with a Type 1 program and differences', BOX, F1, 'BT /F1 10 Tf 2 8 Td (ABC) Tj ET',
     plain('/Encoding << /Type /Encoding /Differences [65 /fern.two /A] >>', 4, plain_program()), 11),
    ('text of a font with a Type 1 program of 2000 units to the em', BOX, F1, 'BT /F1 20 Tf 2 8 Td (AD) Tj ET',
     plain('', 4, plain_program(scale='0.0005')), 11),
    ('text of a font with a Type 1 program in hexadecimal digits', BOX, F1, 'BT /F1 10 Tf 2 8 Td (BCA) Tj ET',
     plain('', 4, plain_program(standard=True, hexed=True)), 11),
]


def procedure(content):
    """The object of the content stream of a glyph of a Type 3 font."""
    return '<< /Length %d >>\nstream\n%s\nendstream' % (len(content), content)


def type3(names, widths, procedures, keys='/FontMatrix [0.001 0 0 0.001 0 0] /Resources << >>'):
    """The objects of a Type 3 font. The glyphs have the names `names`
    for the codes from 65, and their content streams are the objects
    from 6."""
    numbers = ' '.join('/%s %d 0 R' % (name, 6 + k) for k, name in enumerate(names))
    font = ('<< /Type /Font /Subtype /Type3 /FontBBox [0 0 1000 1000] /CharProcs << %s >> '
            '/Encoding << /Type /Encoding /Differences [65 %s] >> /FirstChar 65 /LastChar %d /Widths [%s] %s >>'
            % (numbers, ' '.join('/' + name for name in names), 64 + len(names), ' '.join(str(w) for w in widths), keys))
    return [font] + [procedure(content) for content in procedures]


# The glyphs of the cases with a Type 3 font: a square, a triangle, and a
# stencil of 8 by 8 samples. Each byte of the samples is a character.
SQUARE = '1000 0 0 0 750 750 d1 0 0 750 750 re f'
WEDGE3 = '800 0 0 0 800 800 d1 0 0 m 800 0 l 400 800 l f'
BITS = 'BI /IM true /W 8 /H 8 /BPC 1 %s ID <~fBBf~< EI'
SHAPES = type3(['sq', 'tri'], [1000, 800], [SQUARE, WEDGE3])

# The cases with text of a Type 3 font. PDFium draws a glyph of such a
# font from a bitmap, as it draws small text.
T3_CASES = [
    ('text of a Type 3 font with paths', BOX, F1, '0 0 0.8 rg BT /F1 8 Tf 1 4 Td (ABA) Tj ET', SHAPES, 22),
    ('text of a Type 3 font with colours in its glyphs', BOX, F1, '0 0.6 0 rg BT /F1 8 Tf 1 4 Td (ABC) Tj ET',
     type3(['sq', 'tri', 'own'], [1000, 800, 1000],
           ['1000 0 0 0 750 750 d1 1 0 0 rg 0 0 750 750 re f', '800 0 0 0 800 800 d1 0.5 g 0 0 m 800 0 l 400 800 l f',
            '1000 0 d0 1 0 0 rg 0 0 750 500 re f 0 0 1 rg 0 500 750 250 re f']), 27),
    ('text of a Type 3 font with a text state', BOX, F1,
     '0 0 0.8 rg BT /F1 6 Tf 150 Tz 1 Tc 2 Ts 1 12 Td (AA) Tj 0 -9 Td [(A) -500 (B)] TJ ET', SHAPES, 5),
    ('turned text of a Type 3 font and text with the mode 3', BOX, F1,
     '0 0 0.8 rg BT /F1 8 Tf 0.8 0.6 -0.6 0.8 6 1 Tm (AB) Tj 3 Tr 1 0 0 1 1 22 Tm (A) Tj 0 Tr (B) Tj ET', SHAPES, 5),
    ('text of a Type 3 font with stencils', BOX, F1, '0.8 0 0 rg BT /F1 8 Tf 2 4 Td (AB) Tj /F1 16 Tf 2 -1 Td (A) Tj ET',
     type3(['ring', 'hole'], [1000, 1000],
           ['1000 0 0 0 1000 1000 d1 q 1000 0 0 1000 0 0 cm ' + BITS % '/D [1 0]' + ' Q',
            '1000 0 0 0 1000 1000 d1 1000 0 0 1000 0 0 cm ' + BITS % '']), 3),
    ('text of a Type 3 font with a form in a glyph and no resources', BOX,
     F1 + ' /XObject << /Fm1 8 0 R >>', '0 0 0.8 rg BT /F1 8 Tf 1 4 Td (ABA) Tj ET',
     type3(['sq', 'box'], [1000, 1000], [SQUARE, '1000 0 d0 /Fm1 Do'], '/FontMatrix [0.001 0 0 0.001 0 0]')
     + [form('/BBox [0 0 800 800]', '0.9 0.5 0 rg 100 100 600 600 re f')], 5),
    ('text of a Type 3 font with two fills in a glyph', BOX, F1, '0 0 0.8 rg BT /F1 8 Tf 1 4 Td (ABA) Tj ET',
     type3(['two', 'ring'], [1000, 1000],
           ['1000 0 0 0 900 900 d1 0 0 300 900 re f 1 0 0 rg 500 0 300 900 re f',
            '1000 0 0 0 900 900 d1 0 0 900 900 re 300 300 300 300 re f*']), 3),
    ('text of a Type 3 font with a matrix of 0.01 and a stroke mode', BOX, F1,
     '0 0 0.8 rg 1 0 0 RG BT /F1 8 Tf 1 Tr 1 4 Td (AB) Tj ET',
     type3(['sq', 'tri'], [100, 80], ['100 0 0 0 75 75 d1 0 0 75 75 re f', '80 0 0 0 80 80 d1 0 0 m 80 0 l 40 80 l f'],
           '/FontMatrix [0.01 0 0 0.01 0 0]'), 3),
    ('text of a Type 3 font with a stroke in a glyph', BOX, F1, '0 0 0.8 rg 1 0 0 RG BT /F1 8 Tf 1 4 Td (ABC) Tj ET',
     type3(['line', 'tri', 'own'], [1000, 800, 1000],
           ['1000 0 0 0 750 750 d1 250 w 125 125 m 625 625 l S', WEDGE3, '1000 0 d0 250 w 125 125 m 625 625 l S']), 5),
    ('text of a Type 3 font with a clip in a glyph', BOX, F1, '0 0 0.8 rg BT /F1 8 Tf 1 4 Td (AB) Tj ET',
     type3(['clip', 'tri'], [1000, 800], ['1000 0 0 0 750 750 d1 0 0 500 750 re W n 0 0 750 500 re f', WEDGE3]), 3),
    ('text of a Type 3 font in a glyph of the font', BOX, F1, '0 0 0.8 rg BT /F1 8 Tf 1 4 Td (AB) Tj ET',
     type3(['self', 'tri'], [1000, 800], ['1000 0 0 0 750 750 d1 0 0 500 500 re f BT /F1 500 Tf (AB) Tj ET', WEDGE3],
           '/FontMatrix [0.001 0 0 0.001 0 0] /Resources << /Font << /F1 5 0 R >> >>'), 3),
    ('text of a Type 3 font with an alpha', BOX, F1 + ' /ExtGState << /Half << /ca 0.5 >> >>',
     '0 0 0.8 rg /Half gs BT /F1 8 Tf 1 4 Td (AB) Tj ET', SHAPES, 5),
    ('text of a Type 3 font with a clip mode', BOX, F1,
     '0 0 0.8 rg BT /F1 8 Tf 7 Tr 1 4 Td (AB) Tj ET 1 0 0 rg 0 0 32 8 re f', SHAPES, 3),
]


# Two groups of optional content after `count` other objects: the first
# is off and the second is on. `LAYERS` has the keys of the catalog, and
# `NAMED` has the resources that name the groups `Off` and `On`.
def layers(count):
    return '/OCProperties << /OCGs [%d 0 R %d 0 R] /D << /OFF [%d 0 R] >> >>' % (5 + count, 6 + count, 5 + count)


def named(count):
    return '/Properties << /Off %d 0 R /On %d 0 R >>' % (5 + count, 6 + count)


GROUPS = ['<< /Type /OCG /Name (off) >>', '<< /Type /OCG /Name (on) >>']
GRAY_PAGE = '0.9 g 0 0 32 32 re f '
SQUARES = ['2 2 12 12 re f', '18 2 12 12 re f', '2 18 12 12 re f', '18 18 12 12 re f']
MEMBERS = ['<< /Type /OCMD /OCGs [5 0 R 6 0 R] /P /AllOn >>', '<< /Type /OCMD /OCGs [5 0 R 6 0 R] >>',
           '<< /Type /OCMD /OCGs [5 0 R 6 0 R] /P /AllOff >>', '<< /Type /OCMD /OCGs [5 0 R 6 0 R] /P /AnyOff >>']
EXPRESSIONS = ['<< /Type /OCMD /VE [/Not 5 0 R] >>', '<< /Type /OCMD /VE [/And 6 0 R [/Not 6 0 R]] >>',
               '<< /Type /OCMD /OCGs 5 0 R /VE [/Or 5 0 R 6 0 R] >>', '<< /Type /OCMD /VE [/And 6 0 R 5 0 R] >>']
FOUR = ' '.join('/OC /M%d BDC %s EMC' % (k, square) for k, square in enumerate(SQUARES))
FOUR_NAMES = '/Properties << /M0 7 0 R /M1 8 0 R /M2 9 0 R /M3 10 0 R >>'
LAYER_CASES = [
    ('optional content', BOX, named(0),
     GRAY_PAGE + '/OC /Off BDC 1 0 0 rg 2 2 12 12 re f EMC /OC /On BDC 0 0 1 rg 18 2 12 12 re f EMC '
     '0 0.5 0 rg 2 18 12 12 re f /OC /None BDC 18 18 12 12 re f EMC', GROUPS, 3, layers(0)),
    ('the state after optional content', BOX, named(0),
     GRAY_PAGE + '/OC /Off BDC 0 0 1 rg 4 w 1 0 0 1 4 4 cm 0 0 20 20 re W n /Span BMC 0 0 32 32 re f EMC '
     '2 2 m 30 30 l S EMC 0 0 16 30 re f 1 0 0 RG 0 10 m 30 10 l S', GROUPS, 5, layers(0)),
    ('optional content in optional content', BOX, named(0),
     GRAY_PAGE + '0 0 1 rg /OC /On BDC 2 2 12 12 re f /OC /Off BDC 18 2 12 12 re f /OC /On BDC 2 18 12 12 re f '
     'EMC 4 20 8 8 re f EMC 18 18 12 12 re f EMC', GROUPS, 3, layers(0)),
    ('membership dictionaries with a policy', BOX, FOUR_NAMES, GRAY_PAGE + '0 0 1 rg ' + FOUR, GROUPS + MEMBERS, 3,
     layers(0)),
    ('membership dictionaries with an expression', BOX, FOUR_NAMES, GRAY_PAGE + '0 0 1 rg ' + FOUR,
     GROUPS + EXPRESSIONS, 3, layers(0)),
    ('objects with optional content', BOX, '/XObject << /F0 7 0 R /F1 8 0 R /I0 9 0 R /I1 10 0 R >>',
     GRAY_PAGE + 'q 1 0 0 1 2 2 cm /F0 Do Q q 1 0 0 1 18 2 cm /F1 Do Q q 12 0 0 12 2 18 cm /I0 Do Q '
     'q 12 0 0 12 18 18 cm /I1 Do Q',
     GROUPS + [form('/BBox [0 0 12 12] /OC 5 0 R', '1 0 0 rg 0 0 12 12 re f'),
               form('/BBox [0 0 12 12] /OC 6 0 R', '0 0 1 rg 0 0 12 12 re f')]
     + ['<< /Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 '
        '/OC %d 0 R /Length 1 >>\nstream\n@\nendstream' % group for group in (5, 6)], 3, layers(0)),
]
# The text of these cases is at four times its size.
LAYER_TEXT_CASES = [
    ('text in optional content', BOX, F1 + ' ' + named(len(WIN)),
     'BT /F1 10 Tf 2 20 Td (A) Tj /OC /Off BDC (B) Tj 0 -12 Td 0 0.6 0 rg EMC (C) Tj /OC /On BDC (A) Tj EMC ET',
     WIN + GROUPS, 13, layers(len(WIN))),
    ('text with a clip mode in optional content', BOX, F1 + ' ' + named(len(WIN)),
     'BT /F1 28 Tf 7 Tr 2 4 Td /OC /Off BDC (A) Tj EMC ET 0 0 1 rg 0 0 32 14 re f', WIN + GROUPS, 13,
     layers(len(WIN))),
]


MODES = ['Normal', 'Multiply', 'Screen', 'Overlay', 'Darken', 'Lighten', 'ColorDodge', 'ColorBurn', 'HardLight',
         'SoftLight', 'Difference', 'Exclusion', 'Hue', 'Saturation', 'Color', 'Luminosity']


def states(*bodies):
    """The resources with the graphics states `bodies`, with the names `G0`,
    `G1` and so on."""
    return '/ExtGState << %s >>' % ' '.join('/G%d << %s >>' % pair for pair in enumerate(bodies))


def quarter(k, ox, oy):
    """A square with the graphics state `k` in a quarter of the page. The
    square goes over two colours and over a part of the page with no
    paint."""
    return ('q 0.2 0.6 0.4 rg %d %d 6 16 re f 0.9 0.8 0.1 rg %d %d 5 16 re f /G%d gs 0.8 0.3 0.5 rg %d %d 14 12 re f Q'
            % (ox, oy, ox + 6, oy, k, ox + 1, oy + 2))


QUARTERS = ' '.join(quarter(k, 16 * (k % 2), 16 * (k // 2)) for k in range(4))
STRIPES = '0.2 0.6 0.4 rg 0 0 12 32 re f 0.9 0.8 0.1 rg 12 0 10 32 re f '
TWO_SQUARES = '1 0 0 rg 2 4 8 16 re f 0 0 1 rg 6 12 8 16 re f'
GROUP = form('/BBox [0 0 16 32] /Group << /S /Transparency >>', TWO_SQUARES)
NO_GROUP = form('/BBox [0 0 16 32]', TWO_SQUARES)
SIDE_BY_SIDE = GRAY_PAGE + '/G0 gs /F0 Do 1 0 0 1 16 0 cm /F1 Do'
FOUR_PIXELS = ('<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceRGB /BitsPerComponent 8 '
               '/Filter /ASCIIHexDecode /Length 25 >>\nstream\nFF0000 00FF00 0000FF 808080>\nendstream')
BLEND_CASES = [
    ('the blend modes %s, %s, %s and %s' % tuple(MODES[at:at + 4]), BOX,
     states(*('/BM /%s' % mode for mode in MODES[at:at + 4])), QUARTERS, [], 3)
    for at in range(0, 16, 4)
] + [
    ('a blend mode with an alpha', BOX, states('/BM /Multiply /ca 0.5', '/BM /Screen /CA 0.5'),
     STRIPES + '/G0 gs 0.8 0.3 0.5 rg 2 18 28 12 re f /G1 gs 0 0 1 RG 5 w 3 3 m 16 14 l 29 3 l S', [], 6),
    ('a blend mode in a saved state', BOX, states('/BM /Difference'),
     STRIPES + 'q /G0 gs 0.8 0.3 0.5 rg 2 18 28 12 re f Q 0.8 0.3 0.5 rg 2 2 28 12 re f', [], 3),
    ('an image with a blend mode', BOX, states('/BM /Multiply') + ' /XObject << /I0 5 0 R >>',
     STRIPES + '/G0 gs q 24 0 0 24 4 4 cm /I0 Do Q', [FOUR_PIXELS], 3),
    ('tiles with a blend mode', BOX, states('/BM /Multiply') + ' /Pattern << /P1 5 0 R >>',
     STRIPES + '/G0 gs /Pattern cs /P1 scn 2 2 28 28 re f',
     [tiles('/PaintType 1 /BBox [0 0 8 8] /XStep 8 /YStep 8', CHECK)], 3),
    ('a transparency group and a form with an alpha', BOX, states('/ca 0.5') + ' /XObject << /F0 5 0 R /F1 6 0 R >>',
     SIDE_BY_SIDE, [GROUP, NO_GROUP], 3),
    ('a transparency group and a form with a blend mode', BOX,
     states('/BM /Multiply') + ' /XObject << /F0 5 0 R /F1 6 0 R >>', SIDE_BY_SIDE, [GROUP, NO_GROUP], 3),
    ('a transparency group in an isolated transparency group', BOX, states('/ca 0.5') + ' /XObject << /F0 5 0 R >>',
     GRAY_PAGE + '/G0 gs /F0 Do',
     [form('/BBox [0 0 32 32] /Group << /S /Transparency /I true >> /Resources << %s /XObject << /F1 6 0 R >> >>'
           % states('/BM /Multiply /ca 0.5'), '0 0.6 0 rg 4 4 24 24 re f /G0 gs /F1 Do'),
      form('/BBox [0 0 32 32] /Group << /S /Transparency >>', '1 0 0 rg 0 12 32 8 re f 0 0 1 rg 12 0 8 32 re f')], 3),
]
# The text of this case is at four times its size.
BLEND_TEXT_CASES = [
    ('text with a blend mode', BOX, F1 + ' ' + states('/BM /Multiply'),
     STRIPES + '/G0 gs 0.8 0.3 0.5 rg BT /F1 24 Tf 2 6 Td (AB) Tj ET', WIN, 13),
]


def soft(kind, number=5, more=''):
    """The keys of a graphics state with a soft mask of the kind `kind`.
    The group of the mask is the object `number`."""
    return '/SMask << /Type /Mask /S /%s /G %d 0 R %s >>' % (kind, number, more)


GRAY_GROUP = '/BBox [0 0 32 32] /Group << /S /Transparency /CS /DeviceGray >>'
HALVES = '/Resources << %s >>' % states('/ca 0.5', '/ca 1')
# Three bars of grays, and a part of the page above them with no paint.
BARS = form(GRAY_GROUP, '0.25 g 0 0 12 24 re f 0.6 g 12 0 10 24 re f 1 g 22 0 10 24 re f')
# A bar with an alpha and a bar with none.
ALPHAS = form(GRAY_GROUP + ' ' + HALVES, '/G0 gs 0 g 0 0 12 24 re f /G1 gs 12 0 10 24 re f')
INVERSE = '/TR << /FunctionType 2 /Domain [0 1] /C0 [1] /C1 [0] /N 1 >>'
RED_PAGE = '1 0 0 rg 0 0 32 32 re f'
SOFT_CASES = [
    ('a soft mask of the luminosity', BOX, states(soft('Luminosity')), GRAY_PAGE + '/G0 gs ' + RED_PAGE, [BARS], 3),
    ('a soft mask of the alpha', BOX, states(soft('Alpha')), GRAY_PAGE + '/G0 gs ' + RED_PAGE, [ALPHAS], 3),
    ('a soft mask of the luminosity whose group has an alpha', BOX, states(soft('Luminosity')),
     GRAY_PAGE + '/G0 gs ' + RED_PAGE,
     [form(GRAY_GROUP + ' ' + HALVES, '/G0 gs 1 g 0 0 16 24 re f /G1 gs 16 0 16 12 re f')], 3),
    ('a soft mask with a backdrop colour', BOX, states(soft('Luminosity', 5, '/BC [0.5]')),
     GRAY_PAGE + '/G0 gs ' + RED_PAGE, [BARS], 3),
    ('a soft mask of colours with a backdrop colour', BOX, states(soft('Luminosity', 5, '/BC [0 0 1]')),
     GRAY_PAGE + '/G0 gs 0 g 0 0 32 32 re f',
     [form('/BBox [0 0 32 32] /Group << /S /Transparency /CS /DeviceRGB >>',
           '1 0 0 rg 0 0 10 24 re f 0 1 0 rg 10 0 10 24 re f 1 1 0 rg 20 0 6 24 re f')], 3),
    ('soft masks with a transfer function', BOX,
     states(soft('Luminosity', 5, INVERSE), soft('Alpha', 6, INVERSE), soft('Luminosity', 5, '/TR /Identity')),
     GRAY_PAGE + '/G0 gs 1 0 0 rg 0 0 32 10 re f /G1 gs 0 0 1 rg 0 10 32 10 re f /G2 gs 0 0.6 0 rg 0 20 32 12 re f',
     [BARS, ALPHAS], 3),
    ('no soft mask after the name None and after Q', BOX, states(soft('Luminosity'), '/SMask /None'),
     GRAY_PAGE + 'q /G0 gs 1 0 0 rg 0 0 32 10 re f Q 0 0.6 0 rg 0 10 32 6 re f '
     '/G0 gs 0 0 1 rg 0 16 32 8 re f /G1 gs 0 24 32 8 re f', [BARS], 3),
    ('a soft mask with a matrix before it', BOX, states(soft('Luminosity')),
     GRAY_PAGE + '0.5 0 0 0.5 8 8 cm /G0 gs 1 0 0 rg 0 0 64 64 re f', [BARS], 3),
    ('a soft mask with a matrix after it', BOX, states(soft('Luminosity')),
     GRAY_PAGE + '/G0 gs 0.5 0 0 0.5 8 8 cm 1 0 0 rg 0 0 64 64 re f', [BARS], 3),
    ('a soft mask whose group has a matrix', BOX, states(soft('Luminosity')), GRAY_PAGE + '/G0 gs ' + RED_PAGE,
     [form(GRAY_GROUP + ' /Matrix [0.5 0 0 0.5 8 8]', '0.25 g 0 0 12 24 re f 1 g 12 0 20 24 re f')], 3),
    ('a clip before a soft mask and after it', BOX, states(soft('Luminosity'), '/SMask /None'),
     GRAY_PAGE + '2 2 m 30 4 l 16 30 l h W n /G0 gs 1 0 0 rg 0 0 32 32 re f 0 0 16 16 re W n '
     '0 0 1 rg 0 0 32 32 re f /G1 gs 0 0.6 0 rg 0 0 32 8 re f',
     [form(GRAY_GROUP, '1 g 0 0 m 32 0 l 0 32 l h f 0.5 g 32 0 m 32 32 l 0 32 l h f')], 3),
    ('a transparency group and a clip with a soft mask', BOX, states(soft('Luminosity')) + ' /XObject << /F0 6 0 R >>',
     GRAY_PAGE + '2 2 m 30 4 l 16 30 l h W n /G0 gs /F0 Do',
     [form(GRAY_GROUP, '0.5 g 0 0 32 32 re f'),
      form('/BBox [0 0 32 32] /Group << /S /Transparency >>', '1 0 0 rg 4 4 16 16 re f 0 0 1 rg 12 12 16 16 re f')], 3),
    ('a soft mask with a blend mode and with an alpha', BOX,
     states(soft('Luminosity') + ' /BM /Multiply', soft('Luminosity') + ' /BM /Normal /ca 0.5'),
     STRIPES + '/G0 gs 0.8 0.3 0.5 rg 0 0 32 16 re f /G1 gs 0 16 32 16 re f', [BARS], 3),
    ('a stroke with a soft mask whose group has a slope', BOX, states(soft('Alpha')),
     GRAY_PAGE + '/G0 gs 1 0 0 RG 6 w 2 2 m 30 30 l S 0 0 1 rg 20 2 10 10 re f',
     [form(GRAY_GROUP, '0 g 2 2 m 30 6 l 30 30 l 12 30 l h f')], 3),
    ('a soft mask after a soft mask', BOX, states(soft('Luminosity'), soft('Luminosity', 6)),
     GRAY_PAGE + '/G0 gs 1 0 0 rg 0 0 32 32 re f /G1 gs 0 0 1 rg 0 0 32 32 re f',
     [BARS, form(GRAY_GROUP, '1 g 0 16 32 16 re f')], 3),
    ('a soft mask in the group of a soft mask', BOX, states(soft('Luminosity')), GRAY_PAGE + '/G0 gs ' + RED_PAGE,
     [form(GRAY_GROUP + ' /Resources << %s >>' % states(soft('Luminosity', 6)), '/G0 gs 1 g 0 0 32 32 re f'), BARS],
     3),
    ('a soft mask whose group is in itself', BOX, states(soft('Luminosity')), GRAY_PAGE + '/G0 gs ' + RED_PAGE,
     [form(GRAY_GROUP + ' /Resources << %s >>' % states(soft('Luminosity')), '/G0 gs 1 g 0 0 32 32 re f')], 3),
    ('a soft mask with no group', BOX, states('/SMask << /S /Luminosity >>', soft('Luminosity')),
     GRAY_PAGE + '/G0 gs 1 0 0 rg 0 0 32 16 re f /G1 gs 0 16 32 16 re f', ['<< /A 1 >>'], 3),
    ('an image with a soft mask', BOX, states(soft('Luminosity', 6)) + ' /XObject << /I0 5 0 R >>',
     GRAY_PAGE + '/G0 gs q 32 0 0 32 0 0 cm /I0 Do Q',
     [FOUR_PIXELS, form(GRAY_GROUP, '0.3 g 0 0 32 12 re f 1 g 0 12 20 12 re f')], 3),
]
# The text of this case is at four times its size.
SOFT_TEXT_CASES = [
    ('text with a soft mask', BOX, F1 + ' ' + states(soft('Luminosity', 5 + len(WIN))),
     GRAY_PAGE + '/G0 gs 0.8 0 0 rg BT /F1 24 Tf 2 6 Td (AB) Tj ET', WIN + [BARS], 13),
]



LAB = '[/Lab << /WhitePoint [0.9505 1 1.089] /Range [-128 127 -128 127] >>]'
LAB_COLOURS = [(50, 0, 0), (60, 40, -30), (75, -20, 60), (25, 10, -40), (90, 0, 0), (40, 30, 20), (70, -30, -10),
               (100, 0, 0)]
LAB_FILLS = ' '.join('%d %d %d sc %d 0 4 20 re f' % (c + (4 * k,)) for k, c in enumerate(LAB_COLOURS))
LAB_STROKES = ' '.join('%d %d %d SC %d 20 m %d 32 l S' % (c + (4 + 8 * k, 4 + 8 * k))
                       for k, c in enumerate(LAB_COLOURS[1:5]))
TO_BROWN = '<< /FunctionType 2 /Domain [0 1] /C0 [100 0 0] /C1 [40 30 20] /N 1 >>'
LAB_IMAGE = ('<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace %s /BitsPerComponent 8 %s'
             '/Filter /ASCIIHexDecode /Length 28 >>\nstream\n808080 99A862 C06CB2 FF8080>\nendstream')
LAB_CASES = [
    ('fills and strokes in a Lab space', BOX, '/ColorSpace << /L %s >>' % LAB,
     '/L cs %s /L CS 8 w %s' % (LAB_FILLS, LAB_STROKES), [], 6),
    ('a Lab space below a table and below an ink', BOX,
     '/ColorSpace << /I [/Indexed %s 3 <808080 99A862 C06CB2 404040>] /S [/Separation /Spot %s 5 0 R] >>' % (LAB, LAB),
     '/I cs %s /S cs %s' % (' '.join('%d sc %d 0 8 16 re f' % (k, 8 * k) for k in range(4)),
                           ' '.join('%s scn %d 16 8 16 re f' % (t, 8 * k) for k, t in enumerate(['0', '0.25', '0.5', '1']))),
     [TO_BROWN], 5),
    ('images in a Lab space', BOX, '/XObject << /I0 5 0 R /I1 6 0 R >>',
     'q 32 0 0 16 0 0 cm /I0 Do Q q 32 0 0 16 0 16 cm /I1 Do Q',
     [LAB_IMAGE % (LAB, ''), LAB_IMAGE % (LAB, '/Decode [100 0 -50 50 -50 50] ')], 4),
]
LAB_SHADE_CASES = [
    ('an axial shading in a Lab space', BOX,
     '/Shading << /Sh1 %s >>' % shading(2, '/Coords [0 0 32 0] /Extend [true true]',
                                        '<< /FunctionType 2 /Domain [0 1] /C0 [30 20 -30] /C1 [90 -10 40] /N 1 >>', LAB),
     '/Sh1 sh', [], 5),
]


class Bits:
    """The data of a mesh: numbers of some bits each."""

    def __init__(self):
        self.value = 0
        self.count = 0

    def put(self, number, bits):
        self.value = (self.value << bits) | (number & ((1 << bits) - 1))
        self.count += bits

    def align(self):
        self.put(0, -self.count % 8)

    def digits(self):
        self.align()
        return self.value.to_bytes(self.count // 8, 'big').hex().upper()


def part(x, least, most, bits):
    """The number of `bits` bits for the value `x` from `least` to `most`."""
    return round((x - least) / (most - least) * ((1 << bits) - 1))


def corners(items, flag=8, place=16, level=8):
    """The data of the corners of a mesh of type 4 or 5. An item has a
    flag, x, y and the numbers of a colour. A coordinate is from 0 to 32."""
    data = Bits()
    for mark, x, y, colour in items:
        data.put(mark, flag)
        data.put(part(x, 0, 32, place), place)
        data.put(part(y, 0, 32, place), place)
        for number in colour:
            data.put(part(number, 0, 1, level), level)
        data.align()
    return data.digits()


def patches(items):
    """The data of the patches of a mesh of type 6 or 7. An item has a
    flag, its points and the colours of its corners."""
    data = Bits()
    for mark, points, colours in items:
        data.put(mark, 8)
        for x, y in points:
            data.put(part(x, 0, 32, 16), 16)
            data.put(part(y, 0, 32, 16), 16)
        for colour in colours:
            for number in colour:
                data.put(part(number, 0, 1, 8), 8)
        data.align()
    return data.digits()


def mesh(kind, keys, data, space='/DeviceRGB', parts=3, flag=8, place=16, level=8):
    """The object of a mesh of the type `kind` with the data `data`."""
    flags = '/BitsPerFlag %d ' % flag if flag else ''
    return ('<< /ShadingType %d /ColorSpace %s /BitsPerCoordinate %d /BitsPerComponent %d %s'
            '/Decode [0 32 0 32%s] %s/Filter /ASCIIHexDecode /Length %d >>\nstream\n%s>\nendstream'
            % (kind, space, place, level, flags, ' 0 1' * parts, keys, len(data) + 1, data))


RED, GREEN, BLUE, WHITE, YELLOW = (1, 0, 0), (0, 1, 0), (0, 0, 1), (1, 1, 1), (1, 1, 0)
MESH = '/Shading << /Sh1 5 0 R >>'
GROUND = '0.8 g 0 0 32 32 re f '
FAN = [(0, 2, 2, RED), (0, 16, 16, WHITE), (0, 30, 2, GREEN), (1, 30, 30, BLUE), (2, 2, 30, YELLOW), (2, 2, 2, RED)]
ALONG = [(0, 2, 2, (0,)), (0, 30, 2, (0.5,)), (0, 16, 30, (1,))]
LATTICE = [(0, 2, 2, RED), (0, 16, 4, GREEN), (0, 30, 2, BLUE),
           (0, 4, 16, YELLOW), (0, 16, 14, WHITE), (0, 28, 16, RED),
           (0, 2, 30, BLUE), (0, 16, 28, GREEN), (0, 30, 30, YELLOW)]
CURVED = [(4, 6), (2, 12), (8, 20), (4, 28), (12, 24), (20, 31), (28, 28), (31, 20), (24, 12), (28, 4), (20, 8), (12, 1)]
TWIST = [(8, 8), (14, 24), (26, 22), (22, 6)]
LEFT = [(2, 4), (2, 12), (2, 20), (2, 28), (6, 28), (10, 30), (14, 28), (16, 20), (12, 12), (14, 4), (10, 2), (6, 4)]
RIGHT = [(18, 6), (24, 2), (30, 4), (28, 12), (30, 20), (30, 28), (24, 30), (18, 26)]
FOUR = [RED, GREEN, BLUE, YELLOW]

# PDFium paints a pixel when a triangle of a mesh covers a part of it.
# std/pdf/render paints a pixel when its middle is in the triangle. Thus
# each of these cases has a clip in the mesh. PDFium draws each case at
# 16 times its size, as it does for the other shadings.
MESH_CASES = [
    ('a mesh of triangles', BOX, MESH, GROUND + 'q 10 6 12 8 re W n /Sh1 sh Q',
     [mesh(4, '', corners([(0, 2, 2, RED), (0, 30, 4, GREEN), (0, 16, 30, BLUE)]))], 4),
    ('a mesh of triangles with flags', BOX, MESH, GROUND + 'q 5 5 22 22 re W n /Sh1 sh Q',
     [mesh(4, '', corners(FAN))], 7),
    ('a mesh of triangles with a function in a transform and a clip', BOX, MESH,
     GROUND + 'q 12 8 m 22 9 l 16 20 l h W n 1 0.2 -0.2 1 3 -2 cm /Sh1 sh Q',
     [mesh(4, '/Function %s ' % STOPS, corners(ALONG), parts=1)], 5),
    ('a mesh of triangles with 12 bits for a number, in a gray space', BOX, MESH,
     GROUND + 'q 10 4 12 8 re W n /Sh1 sh Q',
     [mesh(4, '', corners(ALONG, flag=2, place=12, level=12), space='/DeviceGray', parts=1, flag=2, place=12, level=12)], 4),
    ('a mesh that is a lattice', BOX, MESH, GROUND + 'q 5 5 22 22 re W n /Sh1 sh Q',
     [mesh(5, '/VerticesPerRow 3 ', corners(LATTICE, flag=0), flag=0)], 10),
    ('a mesh with a patch of 12 points', BOX, MESH, GROUND + 'q 8 8 16 16 re W n /Sh1 sh Q',
     [mesh(6, '', patches([(0, CURVED, FOUR)]))], 6),
    ('a mesh with two patches that have a common side', BOX, MESH, GROUND + 'q 4 7 23 18 re W n /Sh1 sh Q',
     [mesh(6, '', patches([(0, LEFT, FOUR), (2, RIGHT, [WHITE, RED])]))], 7),
    ('a mesh with a patch of 16 points', BOX, MESH, GROUND + 'q 8 8 16 16 re W n /Sh1 sh Q',
     [mesh(7, '', patches([(0, CURVED + TWIST, FOUR)]))], 6),
    ('a pattern with a mesh as a fill and as a stroke', BOX,
     '/Pattern << /P1 << /PatternType 2 /Shading 5 0 R /Matrix [0.5 0 0 0.5 8 8] >> >>',
     GROUND + '/Pattern cs /P1 scn 12 12 4 8 re f /Pattern CS /P1 SCN 2 w 18 13 m 18 19 l S',
     [mesh(6, '', patches([(0, CURVED, FOUR)]))], 7),
]


def objects(case):
    """The objects of the file of a case, from object 1."""
    _, page, resources, content, extra, _ = case[:6]
    return ['<< /Type /Catalog /Pages 2 0 R %s>>' % ''.join(key + ' ' for key in case[6:]),
            '<< /Type /Pages /Kids [3 0 R] /Count 1 >>',
            '<< /Type /Page /Parent 2 0 R %s /Contents 4 0 R /Resources << %s >> >>' % (page, resources),
            '<< /Length %d >>\nstream\n%s\nendstream' % (len(content), content)] + extra


def document(case):
    """The PDF file of a case."""
    out = bytearray(b'%PDF-1.4\n')
    offsets = []
    bodies = objects(case)
    for number, body in enumerate(bodies, 1):
        offsets.append(len(out))
        out += b'%d 0 obj\n' % number + body.encode() + b'\nendobj\n'
    start = len(out)
    out += b'xref\n0 %d\n0000000000 65535 f \n' % (len(bodies) + 1)
    for offset in offsets:
        out += b'%010d 00000 n \n' % offset
    out += b'trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n' % (len(bodies) + 1, start)
    return bytes(out)


def picture(path, fine):
    """The width, the height and the pixels of the first page of a file.
    PDFium draws `fine` pixels for each side of a pixel of the result."""
    pdf = pypdfium2.PdfDocument(path)
    bitmap = pdf[0].render(scale=fine, rev_byteorder=True)
    width, height, channels = bitmap.width // fine, bitmap.height // fine, bitmap.n_channels
    if channels < 3:
        raise SystemExit('the page has no colour pixels')
    rgb = bytearray()
    for y in range(height):
        for x in range(width):
            for part in range(3):
                total = 0
                for v in range(fine):
                    for u in range(fine):
                        total += bitmap.buffer[(y * fine + v) * bitmap.stride + (x * fine + u) * channels + part]
                rgb.append((2 * total + fine * fine) // (2 * fine * fine))
    pdf.close()
    return width, height, rgb.hex()


def fine_of(case):
    """The count of the pixels of PDFium for each side of a pixel of a
    case."""
    if case in SHADE_CASES + FINE_TILE_CASES + LAB_SHADE_CASES + MESH_CASES:
        return SHADE_FINE
    if case in TEXT_CASES + T3_CASES + LAYER_TEXT_CASES + BLEND_TEXT_CASES + SOFT_TEXT_CASES:
        return FINE
    return CFF_FINE if case in CFF_CASES + T1_CASES else 1


def quoted(text):
    return '"' + text.replace('\\', '\\\\').replace('"', '\\"').replace('\n', '\\n') + '"'


def main():
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    lines = ['// Generated by scripts/gen-pdf-render-vectors.py -- do not edit by hand.',
             '// Pages of PDF files and the colours of their pixels. The script tells',
             '// the form of a case.', '',
             'pub struct Case { name: string, catalog: string, page: string, resources: string, content: string, '
             'extra: string[], slack: i32, width: i32, height: i32, rgb: string }', '',
             'pub function cases(): Case[] {', '  return [']
    with tempfile.TemporaryDirectory() as tmp:
        for case in (CASES + SHADE_CASES + TILE_CASES + FINE_TILE_CASES + TEXT_CASES + CFF_CASES + T1_CASES + T3_CASES
                     + LAYER_CASES + LAYER_TEXT_CASES + BLEND_CASES + BLEND_TEXT_CASES + SOFT_CASES
                     + SOFT_TEXT_CASES + LAB_CASES + LAB_SHADE_CASES + MESH_CASES):
            path = os.path.join(tmp, 'page.pdf')
            with open(path, 'wb') as out:
                out.write(document(case))
            width, height, rgb = picture(path, fine_of(case))
            name, page, resources, content, extra, slack = case[:6]
            lines.append('    Case { name: %s, catalog: %s, page: %s, resources: %s, content: %s, extra: [%s], '
                         'slack: %d, width: %d, height: %d, rgb: %s },'
                         % (quoted(name), quoted(''.join(case[6:])), quoted(page), quoted(resources), quoted(content),
                            ', '.join(quoted(body) for body in extra), slack, width, height, quoted(rgb)))
    lines += ['  ];', '}', '',
              '// The objects of a composite font with 80 glyphs after the glyph 0. The',
              '// glyph `k` is a rectangle that is 500 units high and `50 * (k % 8 + 1)`',
              '// units wide. The last glyph is a square of 4 ems.',
              'pub function many(): string[] {',
              '  return [%s];' % ', '.join(quoted(body) for body in composite('Identity-H', '', MANY, [])),
              '}', '']
    with open(os.path.join(root, 'tests', 'stdlib', 'pdf_render_vectors.fern'), 'w') as out:
        out.write('\n'.join(lines))


if __name__ == '__main__':
    main()
