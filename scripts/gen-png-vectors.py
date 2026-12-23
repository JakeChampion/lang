#!/usr/bin/env python3
"""Write tests/stdlib/png_vectors.fern: PNG files in base64 for the decoder
of std/png, and the pixels that each one holds.

Run:  python3 scripts/gen-png-vectors.py

It needs no package: zlib of Python compresses the rows.

- images():  each color type, bit depths from 1 to 16, each row filter, a
             tRNS chunk, and image data in two IDAT chunks.
- errors():  files that are not valid, each with the name of its error.
- small():   an image of 2 by 2 pixels, for the limit on the pixels.
"""

import base64
import random
import struct
import zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "tests" / "stdlib" / "png_vectors.fern"
SIGNATURE = b"\x89PNG\r\n\x1a\n"


def chunk(kind: bytes, data: bytes) -> bytes:
    return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))


def header(width, height, depth, color, interlace=0) -> bytes:
    return chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, depth, color, 0, 0, interlace))


def paeth(a, b, c):
    p = a + b - c
    pa, pb, pc = abs(p - a), abs(p - b), abs(p - c)
    return a if pa <= pb and pa <= pc else (b if pb <= pc else c)


def png(width, height, depth, color, rows, extra=b"", split=False) -> bytes:
    """A PNG file with the samples `rows`. The row y has the filter y % 5."""
    per = {0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[color]
    step = max(1, per * depth // 8)
    raw = b""
    prev = bytes(len(rows[0]))
    for y, row in enumerate(rows):
        kind = y % 5
        out = bytearray()
        for i, v in enumerate(row):
            a = row[i - step] if i >= step else 0
            b = prev[i]
            c = prev[i - step] if i >= step else 0
            out.append((v - [0, a, b, (a + b) // 2, paeth(a, b, c)][kind]) & 255)
        raw += bytes([kind]) + bytes(out)
        prev = row
    z = zlib.compress(raw)
    idat = chunk(b"IDAT", z) if not split else chunk(b"IDAT", z[:5]) + chunk(b"IDAT", z[5:])
    return SIGNATURE + header(width, height, depth, color) + extra + chunk(b"tEXt", b"k\0v") + idat + chunk(b"IEND", b"")


def packed(values, depth) -> bytes:
    """A row of samples of `depth` bits, with zeros to the end of a byte."""
    bits = 0
    for v in values:
        bits = bits << depth | v
    size = (len(values) * depth + 7) // 8
    return (bits << (8 * size - len(values) * depth)).to_bytes(size, "big")


def images():
    rnd = random.Random(7)

    def some(n):
        return bytes(rnd.randrange(256) for _ in range(n))

    out = []
    w, h = 7, 6
    rows = [some(w * 4) for _ in range(h)]
    out.append(("rgba8", png(w, h, 8, 6, rows, split=True), w, h, [v for r in rows for v in r]))

    rows = [some(w * 3) for _ in range(h)]
    rows[0] = bytes([1, 2, 3]) + rows[0][3:]
    want = []
    for r in rows:
        for x in range(w):
            px = r[3 * x:3 * x + 3]
            want += list(px) + [0 if px == bytes([1, 2, 3]) else 255]
    out.append(("rgb8", png(w, h, 8, 2, rows, extra=chunk(b"tRNS", bytes([0, 1, 0, 2, 0, 3]))), w, h, want))

    palette = bytes([10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120])
    alpha = bytes([0, 128])
    index = [[rnd.randrange(4) for _ in range(5)] for _ in range(3)]
    want = []
    for r in index:
        for v in r:
            want += list(palette[3 * v:3 * v + 3]) + [alpha[v] if v < 2 else 255]
    extra = chunk(b"PLTE", palette) + chunk(b"tRNS", alpha)
    out.append(("pal2", png(5, 3, 2, 3, [packed(r, 2) for r in index], extra=extra), 5, 3, want))

    gray = [[rnd.randrange(2) for _ in range(9)] for _ in range(2)]
    want = [c for r in gray for v in r for c in (v * 255, v * 255, v * 255, 255)]
    out.append(("gray1", png(9, 2, 1, 0, [packed(r, 1) for r in gray]), 9, 2, want))

    values = [[rnd.randrange(65536) for _ in range(3)] for _ in range(2)]
    values[1][1] = 0x1234
    rows = [b"".join(struct.pack(">H", v) for v in r) for r in values]
    want = [c for r in values for v in r for c in (v >> 8, v >> 8, v >> 8, 0 if v == 0x1234 else 255)]
    out.append(("gray16", png(3, 2, 16, 0, rows, extra=chunk(b"tRNS", bytes([0x12, 0x34]))), 3, 2, want))

    rows = [some(8) for _ in range(3)]
    want = [c for r in rows for x in range(4) for c in (r[2 * x], r[2 * x], r[2 * x], r[2 * x + 1])]
    out.append(("graya8", png(4, 3, 8, 4, rows), 4, 3, want))

    rows = [some(16) for _ in range(2)]
    out.append(("rgba16", png(2, 2, 16, 6, rows), 2, 2, [r[2 * i] for r in rows for i in range(8)]))
    return out


def small() -> bytes:
    return png(2, 2, 8, 6, [bytes(range(8)), bytes(range(8, 16))])


def errors():
    good = small()
    bad_checksum = bytearray(good)
    bad_checksum[20] ^= 1
    end = chunk(b"IEND", b"")

    def rows(data):
        return chunk(b"IDAT", zlib.compress(bytes(data)))

    return [
        ("BadChecksum", bytes(bad_checksum)),
        ("Interlaced", SIGNATURE + header(2, 2, 8, 6, interlace=1) + end),
        ("BadHeader", SIGNATURE + header(2, 2, 3, 6) + end),
        ("Truncated", SIGNATURE + header(2, 2, 8, 6) + end),
        ("Truncated", good[:40]),
        ("NotPng", b"GIF89a.."),
        ("BadData", SIGNATURE + header(1, 1, 8, 0) + rows([9, 0]) + end),
        ("BadData", SIGNATURE + header(2, 2, 8, 0) + rows([0, 0, 0]) + end),
        ("BadData", SIGNATURE + header(1, 1, 8, 3) + chunk(b"PLTE", bytes([1, 2, 3])) + rows([0, 5]) + end),
    ]


def b64(data: bytes) -> str:
    return base64.b64encode(data).decode()


def main() -> None:
    text = "// Generated by scripts/gen-png-vectors.py -- do not edit by hand.\n"
    text += "\n// Each image: its name, the file, and its size and its RGBA bytes.\n"
    text += "pub function images(): (string, string, string)[] {\n  return [\n"
    for name, data, w, h, want in images():
        text += f'    ("{name}", "{b64(data)}", "{w}x{h}:{",".join(map(str, want))}"),\n'
    text += "  ];\n}\n\n// Each file that is not valid: the name of its error, and the file.\n"
    text += "pub function errors(): (string, string)[] {\n  return [\n"
    for name, data in errors():
        text += f'    ("{name}", "{b64(data)}"),\n'
    text += f'  ];\n}}\n\npub function small(): string {{\n  return "{b64(small())}";\n}}\n'
    OUT.write_text(text)


if __name__ == "__main__":
    main()
