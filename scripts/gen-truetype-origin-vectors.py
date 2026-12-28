#!/usr/bin/env python3
"""Write tests/stdlib/truetype_origin_vectors.fern. The file has fonts
whose glyphs have a left side bearing that is not the left side of their
box. It also has the box of each outline as HarfBuzz draws it.

Run:  python3 scripts/gen-truetype-origin-vectors.py

The script needs fontTools and uharfbuzz. The file in the repository is
from fontTools 4.46.0 and uharfbuzz 0.57.0.

The origin of a TrueType glyph is the left side of its box less its left
side bearing. A rasterizer moves the outline so that the origin is at
x = 0. Each font here has 1000 units to the em and these glyphs:

- "A" is a square from x = 100 with a left side bearing of 0.
- "B" is a triangle from x = 100 with a left side bearing of 130.
- The part of "C" is "A". The glyph "C" uses its own metrics.
- The part of "D" is "A", with the flag that gives "D" the metrics of
  "A".
- "E" is a square from x = 100 with a left side bearing of 100.
- The part of "F" is "D", with the metrics of "D".
- The parts of "G" are "A" with the metrics of "A", and then "E".

`moved` is a font with one design. `varied` has a weight axis from 400 to
900. Its heavy design has different left side bearings, so the origin of
a glyph moves with the weight.
"""
import base64
import io
import os

import uharfbuzz as hb
from fontTools.designspaceLib import AxisDescriptor, DesignSpaceDocument, SourceDescriptor
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.recordingPen import RecordingPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib.tables._g_l_y_f import USE_MY_METRICS
from fontTools.varLib import build

OUT = os.path.join(os.path.dirname(__file__), '..', 'tests', 'stdlib', 'truetype_origin_vectors.fern')
ORDER = ['.notdef', 'A', 'B', 'C', 'D', 'E', 'F', 'G']
# The weights of the test. The origin of each glyph is at a whole number
# of units at each of them.
WEIGHTS = [400, 650, 900]


def polygon(points):
    pen = TTGlyphPen(None)
    pen.moveTo(points[0])
    for point in points[1:]:
        pen.lineTo(point)
    pen.closePath()
    return pen.glyph()


def parts(items):
    """A composite glyph. An item is the name of a part, its offset in x,
    and whether the glyph takes the metrics of the part."""
    pen = TTGlyphPen(ORDER)
    for name, dx, _ in items:
        pen.addComponent(name, (1, 0, 0, 1, dx, 0))
    out = pen.glyph()
    for part, (_, _, metrics) in zip(out.components, items):
        if metrics:
            part.flags |= USE_MY_METRICS
    return out


def design(grow):
    """One design. `grow` is 0 for the usual weight and 1 for the heavy
    weight, which has wider shapes and different left side bearings."""
    wide = 100 * grow
    shapes = {
        '.notdef': TTGlyphPen(None).glyph(),
        'A': polygon([(100, 0), (100, 500), (600 + wide, 500), (600 + wide, 0)]),
        'B': polygon([(100, 0), (400, 700), (700 + wide, 0)]),
        'C': parts([('A', 200 + wide, False)]),
        'D': parts([('A', 200 + wide, True)]),
        'E': polygon([(100, 100), (100, 400), (400 + wide, 400), (400 + wide, 100)]),
        'F': parts([('D', 50, True)]),
        'G': parts([('A', 0, True), ('E', 700 + wide, False)]),
    }
    metrics = {
        '.notdef': (500, 0),
        'A': (700 + wide, 40 * grow),
        'B': (800 + wide, 130 - 60 * grow),
        'C': (900 + wide, 50 + 50 * grow),
        'D': (900 + wide, 300 + wide),
        'E': (500 + wide, 100),
        'F': (950 + wide, 350 + wide),
        'G': (1300 + 2 * wide, 100),
    }
    builder = FontBuilder(1000, isTTF=True)
    builder.setupGlyphOrder(ORDER)
    builder.setupCharacterMap({65 + k: name for k, name in enumerate(ORDER[1:])})
    builder.setupGlyf(shapes)
    builder.setupHorizontalMetrics(metrics)
    builder.setupHorizontalHeader(ascent=800, descent=-200)
    builder.setupNameTable({'familyName': 'Fern Origin', 'styleName': 'Regular'})
    builder.setupOS2()
    builder.setupPost()
    return builder.font


def saved(font):
    font['head'].created = 0
    font['head'].modified = 0
    font.recalcTimestamp = False
    data = io.BytesIO()
    font.save(data)
    return data.getvalue()


def varied():
    doc = DesignSpaceDocument()
    axis = AxisDescriptor()
    axis.name = 'Weight'
    axis.tag = 'wght'
    axis.minimum, axis.default, axis.maximum = 400, 400, 900
    doc.addAxis(axis)
    for weight, grow in [(400, 0), (900, 1)]:
        source = SourceDescriptor()
        source.font = design(grow)
        source.location = {'Weight': weight}
        doc.addSource(source)
    font, _, _ = build(doc)
    return saved(font)


def box_of(font, glyph):
    """The box of the points of the outline of `glyph` as HarfBuzz draws
    it. Each outline here has only lines."""
    pen = RecordingPen()
    font.draw_glyph_with_pen(glyph, pen)
    points = [p for verb, args in pen.value for p in args]
    assert all(verb in ('moveTo', 'lineTo', 'closePath') for verb, _ in pen.value)
    for x, y in points:
        assert float(x).is_integer() and float(y).is_integer(), (glyph, x, y)
    xs = [int(x) for x, _ in points]
    ys = [int(y) for _, y in points]
    return [min(xs), min(ys), max(xs), max(ys)]


def cases(name, data, weights):
    """A line for each glyph at each weight: the box of its outline, and
    its extents, from HarfBuzz."""
    out = []
    font = hb.Font(hb.Face(data))
    for weight in weights:
        if weight is not None:
            font.set_variations({'wght': weight})
        for glyph, letter in enumerate(ORDER):
            if glyph == 0:
                continue
            extents = font.get_glyph_extents(glyph)
            box = box_of(font, glyph)
            numbers = box + [extents.x_bearing, extents.y_bearing, extents.width, extents.height]
            out.append('    Case { font: "%s", weight: %d, glyph: %d, box: [%s], extents: [%s] },  // %s' % (
                name, weight or 0, glyph, ', '.join(str(n) for n in box),
                ', '.join(str(n) for n in numbers[4:]), letter))
    return out


def check(moved, heavy):
    """Refuse fonts that do not test what the test names."""
    font = hb.Font(hb.Face(moved))
    # "D" has the origin of "A", not the origin of its own metrics.
    assert box_of(font, ORDER.index('D'))[0] == 200, box_of(font, ORDER.index('D'))
    assert box_of(font, ORDER.index('C'))[0] == 50
    font = hb.Font(hb.Face(heavy))
    font.set_variations({'wght': 900})
    # The origin of "A" moves with the weight.
    assert box_of(font, ORDER.index('A'))[0] == 40, box_of(font, ORDER.index('A'))


def main():
    moved = saved(design(0))
    heavy = varied()
    check(moved, heavy)
    lines = [
        '// Generated by scripts/gen-truetype-origin-vectors.py -- do not edit by hand.',
        '// Fonts whose glyphs have a left side bearing that is not the left side',
        '// of their box, in base64, and the box of each outline from HarfBuzz.',
        '',
        '// A glyph of a font at a weight, or at 0 for a font with one design.',
        '// `box` has the least x, the least y, the largest x and the largest y of',
        '// the outline. `extents` has the x bearing, the y bearing, the width and',
        '// the height.',
        'pub struct Case { font: string, weight: i32, glyph: i32, box: i32[], extents: i32[] }',
        '',
        'pub function moved(): string {',
        '  return "%s";' % base64.b64encode(moved).decode('ascii'),
        '}',
        '',
        'pub function varied(): string {',
        '  return "%s";' % base64.b64encode(heavy).decode('ascii'),
        '}',
        '',
        'pub function cases(): Case[] {',
        '  return [',
    ]
    lines += cases('moved', moved, [None])
    lines += cases('varied', heavy, WEIGHTS)
    lines += ['  ];', '}']
    with open(OUT, 'w') as out:
        out.write('\n'.join(lines) + '\n')


if __name__ == '__main__':
    main()
