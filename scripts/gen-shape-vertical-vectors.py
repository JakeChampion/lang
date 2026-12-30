#!/usr/bin/env python3
"""Write tests/stdlib/shape_vertical_vectors.fern: fonts with metrics and
forms for vertical lines, and the glyphs that HarfBuzz gives for a list of
texts from the top to the bottom, for the tests of std/shape.

Run:  python3 scripts/gen-shape-vertical-vectors.py

It needs fontTools and uharfbuzz. The script makes each font. Its glyphs are
rectangles. The fonts have different tables for the metrics: `vmtx`, `VORG`,
`VVAR`, `gvar` or none of them. Some have no feature `vert`, so that the
vertical forms of Unicode apply.

Each case is the text, and for each glyph its number, its cluster, its
advance and its two offsets. HarfBuzz moves the pen up for a positive
advance, so the script changes the sign of each advance.
"""

import base64
import io
import random
import sys
import unicodedata
from pathlib import Path

import uharfbuzz as hb
from fontTools.feaLib.builder import addOpenTypeFeaturesFromString
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.t2CharStringPen import T2CharStringPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import newTable
from fontTools.ttLib.tables import otTables as ot
from fontTools.ttLib.tables.TupleVariation import TupleVariation
from fontTools.varLib import builder

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "tests" / "stdlib" / "shape_vertical_vectors.fern"

CHARS = {
    "space": 0x20, "A": 0x41, "acutecomb": 0x301, "comma": 0x3001, "a": 0x3042, "small": 0x3041,
    "long": 0x30FC, "open": 0x300C, "day": 0x65E5, "dash": 0x2014, "parenv": 0xFE35, "paren": 0xFF08,
}
# The box of the ink of each glyph, or None.
BOXES = {
    "space": None, "A": (50, 0, 450, 700), "acutecomb": (-300, 750, -200, 900), "comma": (50, -80, 250, 120),
    "a": (100, -50, 900, 800), "small": (200, -50, 800, 500), "long": (80, 300, 920, 400),
    "open": (600, 200, 950, 850), "day": (150, -70, 850, 820), "dash": (0, 300, 1000, 360),
    "parenv": (100, 0, 900, 300), "paren": (650, -100, 950, 850), "comma.v": (650, 560, 850, 760),
    "open.v": (150, -90, 800, 250), "long.v": (450, -60, 550, 780),
}
ADVANCES = {"space": 500, "A": 500, "acutecomb": 0}

VERT = "feature vert { sub comma by comma.v; sub open by open.v; sub long by long.v; } vert;"
MARK = """markClass acutecomb <anchor -250 740> @TOP;
feature mark {
  pos base A <anchor 260 720> mark @TOP;
  pos base day <anchor 510 840> mark @TOP;
} mark;
table GDEF { GlyphClassDef [A day a comma comma.v], , [acutecomb], ; } GDEF;"""
PLACE = "feature mark { pos day <10 -20 30 -40>; } mark;"
# These two features have no effect in a vertical line.
HORIZONTAL = "feature liga { sub a by small; } liga; feature kern { pos day day -300; } kern;"
# The feature `vert` of a different script.
OTHER = """feature vert { script hani; language dflt; sub comma by comma.v; } vert;
feature ccmp { script kana; language dflt; sub a by small; } ccmp;"""

TEXTS = [
    "日あ", "「あ」、", "ーぁ", "A日A", "日—（", "日\u0301", "A\u0301", "あ\u0301日", "か", "あ\u200d日",
    "あ\u2003日", "日\u2007A", "あ\u202f", "\u0301日", "",
]
ALPHABET = "Aあぁー「、日—（ \u0301\u200d\u3000か"


def outline(box, advance: int, cff: bool):
    pen = T2CharStringPen(advance, None) if cff else TTGlyphPen(None)
    if box:
        x0, y0, x1, y1 = box
        pen.moveTo((x0, y0))
        for point in [(x0, y1), (x1, y1), (x1, y0)]:
            pen.lineTo(point)
        pen.closePath()
    return pen.getCharString() if cff else pen.glyph()


def with_vvar(font, order) -> None:
    """Give `font` a VVAR table that changes each advance and each origin."""
    region = builder.buildVarRegionList([{"wght": (0, 1, 1)}], ["wght"])
    data = builder.buildVarData([0], [[7 * k] for k in range(len(order))], optimize=False)
    table = ot.VVAR()
    table.Version = 0x10000
    table.VarStore = builder.buildVarStore(region, [data])
    table.AdvHeightMap = table.TsbMap = table.BsbMap = None
    table.VOrgMap = builder.buildVarIdxMap([len(order) - 1 - k for k in range(len(order))], order)
    font["VVAR"] = newTable("VVAR")
    font["VVAR"].table = table


def font(cff=False, vmtx=True, vorg=None, features="", var="", forms=True) -> bytes:
    order = [".notdef"] + [g for g in BOXES if forms or g != "parenv"]
    fb = FontBuilder(1000, isTTF=not cff)
    fb.setupGlyphOrder(order)
    fb.setupCharacterMap({c: g for g, c in CHARS.items() if g in order})
    glyphs = {g: outline(BOXES.get(g), ADVANCES.get(g, 1000), cff) for g in order}
    if cff:
        fb.setupCFF("FernVertical", {}, glyphs, {})
    else:
        fb.setupGlyf(glyphs)
    fb.setupHorizontalMetrics({g: (ADVANCES.get(g, 1000), (BOXES.get(g) or (0,))[0]) for g in order})
    fb.setupHorizontalHeader(ascent=880, descent=-120)
    if vmtx:
        tops = {g: 880 - BOXES[g][3] if BOXES.get(g) else 0 for g in order}
        fb.setupVerticalMetrics({g: (900 if g == "small" else 1000, tops[g]) for g in order})
        fb.setupVerticalHeader(ascent=500, descent=-500)
    if vorg:
        fb.setupVerticalOrigins(vorg, defaultVerticalOrigin=870)
    fb.setupNameTable({"familyName": "Fern Vertical", "styleName": "Regular"})
    fb.setupOS2()
    fb.setupPost(keepGlyphNames=False)
    if var:
        fb.setupFvar([("wght", 100, 100, 900, "Weight")], [])
        moves = {}
        for g in order:
            points = [(0, 0), (0, 60), (40, 60), (40, 0)] if BOXES.get(g) else []
            moves[g] = [TupleVariation({"wght": (0, 1, 1)}, points + [(0, 0), (80, 0), (0, 90), (0, -30)])]
        fb.setupGvar(moves)
    if features:
        addOpenTypeFeaturesFromString(fb.font, features)
    if var == "vvar":
        with_vvar(fb.font, order)
    fb.font["head"].created = fb.font["head"].modified = 0
    fb.font.recalcTimestamp = False
    out = io.BytesIO()
    fb.save(out)
    return out.getvalue()


# Each font: its name, the script of its texts, and its options.
FONTS = [
    ("vmtx", "kana", dict(features=VERT)),
    ("bare", "kana", dict(vmtx=False)),
    ("no_forms", "hani", dict(vmtx=False, forms=False)),
    ("cff", "kana", dict(cff=True, vmtx=False, features=VERT)),
    ("vorg", "kana", dict(cff=True, vorg={"a": 820, "day": 900, "open.v": 610}, features=VERT + HORIZONTAL)),
    ("mark", "kana", dict(features=VERT + MARK)),
    ("place", "kana", dict(features=PLACE + HORIZONTAL)),
    ("other", "kana", dict(features=OTHER)),
    ("hangul", "hang", dict(features=VERT)),
    ("gvar", "kana", dict(var="gvar", features=VERT)),
    ("vvar", "kana", dict(var="vvar", vorg={"a": 820, "day": 900}, features=VERT)),
]
SCRIPTS = {"kana": "Hira", "hani": "Hani", "hang": "Hang"}
WEIGHT = 580


def shaped(data: bytes, text: str, script: str, var: bool) -> str:
    f = hb.Font(hb.Face(data))
    if var:
        f.set_variations({"wght": WEIGHT})
    buf = hb.Buffer()
    buf.add_str(text)
    buf.direction, buf.script, buf.language = "ttb", SCRIPTS[script], "und"
    buf.cluster_level = hb.BufferClusterLevel.MONOTONE_GRAPHEMES
    hb.shape(f, buf)
    glyphs = zip(buf.glyph_infos, buf.glyph_positions or [])
    return " ".join("%d:%d:%d:%d:%d" % (i.codepoint, i.cluster, -p.y_advance, p.x_offset, p.y_offset) for i, p in glyphs)


def literal(text: str) -> str:
    """`text` with an escape for each control, format or wide space."""
    return "".join("\\u{%04X}" % ord(c) if c != " " and unicodedata.category(c) in ("Cf", "Zs") else c for c in text)


def main() -> None:
    if len(sys.argv) != 1:
        sys.exit(__doc__)
    parts = [
        "// Generated by scripts/gen-shape-vertical-vectors.py -- do not edit by hand.",
        "",
        "// The fonts: a name, a script, the place on the axis of the weight or 0, and",
        "// the data.",
        "pub function fonts(): string[][] {",
        "  return [",
    ]
    cases = []
    for name, script, options in FONTS:
        rng = random.Random(name)
        texts = TEXTS + ["".join(rng.choice(ALPHABET) for _ in range(rng.randint(2, 7))) for _ in range(20)]
        data, var = font(**options), "var" in options
        parts.append('    ["%s", "%s", "%d", "%s"],' % (name, script, WEIGHT if var else 0, base64.b64encode(data).decode()))
        cases.append("\\n".join(literal(t) + "\\t" + shaped(data, t, script, var) for t in texts))
    parts += [
        "  ];",
        "}",
        "",
        "// For each font, its cases: a text, and each glyph of HarfBuzz with its",
        "// cluster, its advance and its offsets.",
        "pub function cases(): string[] {",
        "  return [",
    ]
    parts += ['    "%s",' % c for c in cases] + ["  ];", "}", ""]
    OUT.write_text("\n".join(parts))


if __name__ == "__main__":
    main()
