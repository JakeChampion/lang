#!/usr/bin/env python3
"""Write tests/stdlib/bitmap_vectors.fern: test fonts for the color bitmaps
of std/truetype, in base64.

Run:  python3 scripts/gen-bitmap-font-vectors.py

It needs no package. Each font has 1000 units to the em, no outlines, and
the letters "A" to "G" as the glyphs 1 to 7.

- strikes():  two strikes. The strike of 8 pixels to the em has an image of
              4 by 4 pixels for each letter, with its left edge 1 pixel
              right of the pen and its top edge 6 pixels above the
              baseline. Each index format from 1 to 4 and each image format
              has a letter. "G" has the image format 5, which is not a PNG
              file. The strike of 16 pixels to the em has "A" alone, in the
              index format 5, as an image of 8 by 8 pixels.
- broken():   strikes() with a byte of the PNG file of "A" changed in the
              strike of 8 pixels.
- sbix():     the same two sizes in an sbix table. The strike of 8 pixels
              has "A" and "B" as PNG files, "C" as a copy of "A", "D" with
              the type "jpg " and "E" with no data. The strike of 16
              pixels has "A" alone.
- boxed():    sbix() with an outline for "A" and for "G": a box that starts
              125 units right of the pen and 250 units below the baseline.
              The cloud U+2601 is the glyph of "A", and the space is the
              glyph of "G", which has no image.
"""

import base64
import struct
import zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "tests" / "stdlib" / "bitmap_vectors.fern"

RED = (255, 0, 0, 255)
BLUE = (0, 0, 255, 255)
GREEN = (0, 255, 0, 255)
HALF_GREEN = (0, 255, 0, 128)
WHITE = (255, 255, 255, 255)
CLEAR = (0, 0, 0, 0)


def chunk(kind: bytes, data: bytes) -> bytes:
    return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))


def png(width: int, height: int, pixel) -> bytes:
    rows = b"".join(b"\0" + b"".join(bytes(pixel(x, y)) for x in range(width)) for y in range(height))
    head = struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", head) + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b"")


def small(width: int, height: int, left: int, top: int, advance: int) -> bytes:
    return struct.pack(">BBbbB", height, width, left, top, advance)


def big(width: int, height: int, left: int, top: int, advance: int) -> bytes:
    return small(width, height, left, top, advance) + bytes(3)


# The image of each letter in the strike of 8 pixels to the em.
IMAGES = {
    1: png(4, 4, lambda x, y: RED),
    2: png(4, 4, lambda x, y: BLUE),
    3: png(4, 4, lambda x, y: RED if x % 2 == 0 else BLUE),
    4: png(4, 4, lambda x, y: HALF_GREEN),
    5: png(4, 4, lambda x, y: WHITE if y < 2 else CLEAR),
    6: png(4, 4, lambda x, y: GREEN),
}
LARGE_A = png(8, 8, lambda x, y: WHITE)


def strike_8(data: bytearray, broken: bool):
    """The index subtables of the strike of 8 pixels, as (first, last,
    bytes). The images go to `data`, the CBDT table."""
    out = []

    def placed(image: bytes) -> int:
        at = len(data)
        data.extend(image)
        return at

    # "A" and "B": index format 1, image format 17.
    start = len(data)
    offsets = []
    for g in (1, 2):
        image = IMAGES[g]
        if broken and g == 1:
            image = image[:40] + bytes([image[40] ^ 1]) + image[41:]
        offsets.append(placed(small(4, 4, 1, 6, 8) + struct.pack(">I", len(image)) + image) - start)
    offsets.append(len(data) - start)
    out.append((1, 2, struct.pack(">HHI", 1, 17, start) + struct.pack(">3I", *offsets)))

    # "C": index format 3, image format 18.
    start = len(data)
    placed(big(4, 4, 1, 6, 8) + struct.pack(">I", len(IMAGES[3])) + IMAGES[3])
    out.append((3, 3, struct.pack(">HHI", 3, 18, start) + struct.pack(">2H", 0, len(data) - start)))

    # "D" and "E": index format 2, image format 19. Each image has the
    # same number of bytes.
    start = len(data)
    size = 4 + max(len(IMAGES[4]), len(IMAGES[5]))
    for g in (4, 5):
        record = struct.pack(">I", len(IMAGES[g])) + IMAGES[g]
        placed(record + bytes(size - len(record)))
    out.append((4, 5, struct.pack(">HHI", 2, 19, start) + struct.pack(">I", size) + big(4, 4, 1, 6, 8)))

    # "F": index format 4, image format 17.
    start = len(data)
    placed(small(4, 4, 1, 6, 8) + struct.pack(">I", len(IMAGES[6])) + IMAGES[6])
    out.append((6, 6, struct.pack(">HHI", 4, 17, start) + struct.pack(">I", 1) + struct.pack(">4H", 6, 0, 0, len(data) - start)))

    # "G": image format 5, which has no PNG file.
    start = len(data)
    placed(bytes(2))
    out.append((7, 7, struct.pack(">HHI", 1, 5, start) + struct.pack(">2I", 0, 2)))
    return out


def strike_16(data: bytearray):
    start = len(data)
    data.extend(struct.pack(">I", len(LARGE_A)) + LARGE_A)
    size = len(data) - start
    return [(1, 1, struct.pack(">HHI", 5, 19, start) + struct.pack(">I", size) + big(8, 8, 2, 12, 16) + struct.pack(">I", 1) + struct.pack(">2H", 1, 0))]


def bitmap_tables(broken: bool):
    data = bytearray(struct.pack(">HH", 3, 0))
    strikes = [(8, strike_8(data, broken)), (16, strike_16(data))]
    arrays = []
    for _, subtables in strikes:
        array = b""
        body = b""
        for first, last, subtable in subtables:
            array += struct.pack(">HHI", first, last, 8 * len(subtables) + len(body))
            body += subtable
        arrays.append(array + body)
    cblc = struct.pack(">HHI", 3, 0, len(strikes))
    at = len(cblc) + 48 * len(strikes)
    for (ppem, subtables), array in zip(strikes, arrays):
        cblc += struct.pack(">IIII", at, len(array), len(subtables), 0) + bytes(24)
        cblc += struct.pack(">HHBBBB", subtables[0][0], subtables[-1][1], ppem, ppem, 32, 1)
        at += len(array)
    return cblc + b"".join(arrays), bytes(data)


def sbix_table(glyphs: int) -> bytes:
    def strike(ppem: int, images: dict) -> bytes:
        offsets = []
        body = b""
        for g in range(glyphs):
            offsets.append(4 + 4 * (glyphs + 1) + len(body))
            body += images.get(g, b"")
        offsets.append(4 + 4 * (glyphs + 1) + len(body))
        return struct.pack(">HH", ppem, 72) + struct.pack(f">{glyphs + 1}I", *offsets) + body

    # The bottom left corner of each image is 1 pixel right of the pen and
    # 2 pixels above the baseline, at 8 pixels to the em.
    small_strike = strike(8, {
        1: struct.pack(">hh", 1, 2) + b"png " + IMAGES[1],
        2: struct.pack(">hh", 1, 2) + b"png " + IMAGES[2],
        3: struct.pack(">hh", 0, 0) + b"dupe" + struct.pack(">H", 1),
        4: struct.pack(">hh", 1, 2) + b"jpg " + bytes(12),
    })
    large_strike = strike(16, {1: struct.pack(">hh", 2, 4) + b"png " + LARGE_A})
    head = struct.pack(">HHI", 1, 1, 2) + struct.pack(">II", 16, 16 + len(small_strike))
    return head + small_strike + large_strike


BOX = struct.pack(">hhhhh", 1, 125, -250, 625, 1000) + struct.pack(">HH", 3, 0) + bytes([1] * 4) + struct.pack(">8h", 125, 0, 500, 0, -250, 1250, 0, -1250)


def box_tables(glyphs: int):
    """The loca and the glyf tables with BOX as the glyphs 1 and 7."""
    glyf = b""
    loca = []
    for g in range(glyphs):
        loca.append(len(glyf) // 2)
        glyf += BOX if g in (1, 7) else b""
    loca.append(len(glyf) // 2)
    return struct.pack(f">{glyphs + 1}H", *loca), glyf


def character_map(segments) -> bytes:
    """A character map of format 4. Each segment is (first, last, glyph)."""
    ends = [last for _, last, _ in segments] + [0xFFFF]
    starts = [first for first, _, _ in segments] + [0xFFFF]
    deltas = [(glyph - first) & 0xFFFF for first, _, glyph in segments] + [1]
    n = len(ends)
    sub = struct.pack(f">{n}HH{n}H{n}H{n}H", *ends, 0, *starts, *deltas, *[0] * n)
    search = 2 << (n.bit_length() - 1)
    sub = struct.pack(">HHHHHHH", 4, 14 + len(sub), 0, 2 * n, search, n.bit_length() - 1, 2 * n - search) + sub
    return struct.pack(">HHHHI", 0, 1, 3, 1, 12) + sub


def font(broken: bool, sbix: bool = False, boxed: bool = False) -> bytes:
    glyphs = 8
    head = struct.pack(">IIIIHHQQhhhhHHhhh", 0x10000, 0, 0, 0x5F0F3CF5, 0, 1000, 0, 0, 0, 0, 1000, 1000, 0, 8, 2, 0, 0)
    hhea = struct.pack(">IhhhHhhhhhhhhhhhH", 0x10000, 800, -200, 0, 1000, 0, 0, 1000, 1, 0, 0, 0, 0, 0, 0, 0, glyphs)
    maxp = struct.pack(">IH", 0x5000, glyphs)
    hmtx = struct.pack(">HH", 1000, 0) * glyphs
    letters = (0x41, 0x47, 1)
    cmap = character_map([(0x20, 0x20, 7), letters, (0x2601, 0x2601, 1)] if boxed else [letters])
    cblc, cbdt = bitmap_tables(broken)
    tables = {b"cmap": cmap, b"head": head, b"hhea": hhea, b"hmtx": hmtx, b"maxp": maxp}
    if sbix:
        tables[b"sbix"] = sbix_table(glyphs)
        if boxed:
            tables[b"loca"], tables[b"glyf"] = box_tables(glyphs)
            tables[b"hmtx"] = struct.pack(">Hh", 1000, 125) * glyphs
    else:
        tables[b"CBDT"] = cbdt
        tables[b"CBLC"] = cblc
    out = struct.pack(">IHHHH", 0x10000, len(tables), 64, 2, 16 * len(tables) - 64)
    at = len(out) + 16 * len(tables)
    body = b""
    for tag in sorted(tables):
        table = tables[tag]
        out += tag + struct.pack(">III", 0, at + len(body), len(table))
        body += table + bytes(-len(table) % 4)
    return out + body


def main() -> None:
    text = "// Generated by scripts/gen-bitmap-font-vectors.py -- do not edit by hand.\n"
    for name, broken, sbix, boxed in (("strikes", False, False, False), ("broken", True, False, False), ("sbix", False, True, False), ("boxed", False, True, True)):
        data = base64.b64encode(font(broken, sbix, boxed)).decode()
        text += f'\npub function {name}(): string {{\n  return "{data}";\n}}\n'
    OUT.write_text(text)


if __name__ == "__main__":
    main()
