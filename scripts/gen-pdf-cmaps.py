#!/usr/bin/env python3
"""Write internal/stdlib/std/pdf/cmap/tables.fern: the predefined character
maps of PDF and the characters of the identifiers of four collections.

Usage: gen-pdf-cmaps.py [--sums] CMAPS MAPPINGS

CMAPS is a checkout of github.com/adobe-type-tools/cmap-resources, and
MAPPINGS is a checkout of github.com/adobe-type-tools/mapping-resources-pdf.
`--sums` prints the rows of tests/stdlib/pdf_cmap_test.fern.

A map is a list of ranges. A range gives the codes from `low` to `high` the
identifiers from `cid`. A map that is almost the same as another one has only
the ranges that differ, and an identifier of 0 removes a code of the other
map. The data of a map is three lists of LEB128 numbers, one after the other:
the lengths less 1, the low codes and the identifiers. A code and an identifier
are the difference from the end of the range before it. The lists are in the compressed format
DEFLATE, and then in base64.
"""

import base64
import os
import re
import sys
import zlib

COLLECTIONS = [
    ("GB1", "Adobe-GB1-6", "UniGB-UTF16-H"),
    ("CNS1", "Adobe-CNS1-7", "UniCNS-UTF16-H"),
    ("Japan1", "Adobe-Japan1-7", "UniJIS-UTF16-H"),
    ("Korea1", "Adobe-Korea1-2", "UniKS-UTF16-H"),
]

# The predefined CMaps of ISO 32000-2, table 116, with the maps that they
# name. A map with no parent in its file can have one here.
NAMES = {
    "GB1": "UniGB-UTF16-H UniGB-UTF16-V UniGB-UCS2-H UniGB-UCS2-V GBK2K-H GBK2K-V GBK-EUC-H GBK-EUC-V GBKp-EUC-H GBKp-EUC-V GB-EUC-H GB-EUC-V GBpc-EUC-H GBpc-EUC-V",
    "CNS1": "UniCNS-UTF16-H UniCNS-UTF16-V UniCNS-UCS2-H UniCNS-UCS2-V B5pc-H B5pc-V HKscs-B5-H HKscs-B5-V ETen-B5-H ETen-B5-V ETenms-B5-H ETenms-B5-V CNS-EUC-H CNS-EUC-V",
    "Japan1": "UniJIS-UTF16-H UniJIS-UTF16-V UniJIS2004-UTF16-H UniJIS2004-UTF16-V UniJIS-UCS2-H UniJIS-UCS2-V UniJIS-UCS2-HW-H UniJIS-UCS2-HW-V 83pv-RKSJ-H 90ms-RKSJ-H 90ms-RKSJ-V 90msp-RKSJ-H 90msp-RKSJ-V 90pv-RKSJ-H Add-RKSJ-H Add-RKSJ-V Ext-RKSJ-H Ext-RKSJ-V EUC-H EUC-V H V",
    "Korea1": "UniKS-UTF16-H UniKS-UTF16-V UniKS-UCS2-H UniKS-UCS2-V KSC-EUC-H KSC-EUC-V KSCms-UHC-H KSCms-UHC-V KSCms-UHC-HW-H KSCms-UHC-HW-V KSCpc-EUC-H",
}
PARENTS = {
    "UniGB-UCS2-H": "UniGB-UTF16-H", "UniCNS-UCS2-H": "UniCNS-UTF16-H",
    "UniJIS-UCS2-H": "UniJIS-UTF16-H", "UniKS-UCS2-H": "UniKS-UTF16-H",
    "GBK-EUC-H": "GBK2K-H", "GBKp-EUC-H": "GBK-EUC-H", "GBpc-EUC-H": "GB-EUC-H",
    "UniJIS2004-UTF16-H": "UniJIS-UTF16-H", "90msp-RKSJ-H": "90ms-RKSJ-H", "CNS-EUC-V": "CNS-EUC-H",
    "KSCms-UHC-HW-H": "KSCms-UHC-H",
}

# The number of the first text of more than one character.
MANY = 0x110000
UNKNOWN = "\ufffd"


def body(path):
    with open(path, encoding="latin-1") as f:
        return "".join(line for line in f if not line.startswith("%"))


def blocks(text, kind):
    return "\n".join(re.findall("begin" + kind + r"\b(.*?)end" + kind + r"\b", text, re.S))


class Maps:
    """The maps of one directory of cmap-resources."""

    def __init__(self, folder):
        self.folder = folder
        self.known = {}

    def get(self, name):
        """The codes of a map with their identifiers, its spaces, its parent
        and its writing mode. A code is its number of bytes and its value."""
        if name in self.known:
            return self.known[name]
        text = body(os.path.join(self.folder, name))
        use = re.search(r"/(\S+) usecmap", text)
        parent = use[1] if use else None
        codes, spaces = {}, []
        if parent:
            codes, spaces = dict(self.get(parent)[0]), self.get(parent)[1]
        own = [(a, b) for a, b in re.findall(r"<(\w+)>\s*<(\w+)>", blocks(text, "codespacerange"))]
        for a, b, cid in re.findall(r"<(\w+)>\s*<(\w+)>\s*(\d+)", blocks(text, "notdefrange")):
            for k in range(int(a, 16), int(b, 16) + 1):
                codes.setdefault((len(a) // 2, k), int(cid))
        for a, b, cid in re.findall(r"<(\w+)>\s*<(\w+)>\s*(\d+)", blocks(text, "cidrange")):
            for k in range(int(a, 16), int(b, 16) + 1):
                codes[len(a) // 2, k] = int(cid) + k - int(a, 16)
        for a, cid in re.findall(r"<(\w+)>\s*(\d+)", blocks(text, "cidchar")):
            codes[len(a) // 2, int(a, 16)] = int(cid)
        upright = re.search(r"/WMode (\d)", text)[1]
        self.known[name] = (codes, own or spaces, parent, upright)
        return self.known[name]


def number(n):
    out = b""
    while n > 127:
        out += bytes([n & 127 | 128])
        n >>= 7
    return out + bytes([n])


def signed(n):
    return number(2 * n if n >= 0 else -2 * n - 1)


def packed(values):
    """The data of the keys `values`, a key being a length and a code."""
    ranges = []
    for (size, code), cid in sorted(values.items()):
        if ranges:
            last = ranges[-1]
            if last[0] == size and last[2] + 1 == code and last[3] + code - last[1] == cid:
                last[2] = code
                continue
        ranges.append([size, code, code, cid])
    lows, spans, cids = b"", b"", b""
    sizes = [str(sum(r[0] == n for r in ranges)) for n in range(1, 5)]
    at, to, before = 0, 0, 0
    for size, low, high, cid in ranges:
        if size != before:
            at, before = 0, size
        lows += number(low - at)
        spans += number(high - low)
        cids += signed(cid - to)
        at, to = high + 1, cid + high - low + 1
    return ",".join(sizes), coded(spans + lows + cids)


def coded(data):
    squeeze = zlib.compressobj(9, zlib.DEFLATED, -15, 9)
    return base64.b64encode(squeeze.compress(data) + squeeze.flush()).decode()


def difference(codes, parent):
    out = {k: cid for k, cid in codes.items() if parent.get(k) != cid}
    for k in parent:
        if k not in codes:
            out[k] = 0
    return out


def text_of(digits):
    """The characters of UTF-16 digits, with no variation selector."""
    text = bytes.fromhex(digits).decode("utf-16-be")
    return "".join(c for c in text if not (0xFE00 <= ord(c) <= 0xFE0F or 0xE0100 <= ord(c) <= 0xE01EF))


def texts_of(path):
    """The text of each identifier in a file of mapping-resources-pdf."""
    text = body(path)
    out = {}
    for a, to in re.findall(r"<(\w+)>\s*<(\w+)>", blocks(text, "bfchar")):
        out[int(a, 16)] = text_of(to)
    for a, b, to in re.findall(r"<(\w+)>\s*<(\w+)>\s*<(\w+)>", blocks(text, "bfrange")):
        for k in range(int(a, 16), int(b, 16) + 1):
            out[k] = text_of("%0*x" % (len(to), int(to, 16) + k - int(a, 16)))
    return {cid: t for cid, t in out.items() if t != UNKNOWN}


def point_of(size, code):
    if size == 2:
        return code
    return 0x10000 + ((code >> 16) - 0xD800 << 10) + (code & 0xFFFF) - 0xDC00


def points_of(unicode_map):
    """The first character of each identifier of a UTF-16 map."""
    out = {}
    for (size, code), cid in sorted(unicode_map.items()):
        point = point_of(size, code)
        if cid > 0 and point > 0:
            out.setdefault(cid, point)
    return out


def probes():
    """The codes that the test asks each map for."""
    for k in range(256):
        yield 1, k
    for k in range(1772):
        yield 2, 37 * k
    for k in range(256):
        yield 4, 0xD840DC00 + (k % 42 << 16) + 37 * k % 1024
        yield 4, 0x8EA1A1A1 + (k % 3 << 16) + (31 * k % 94 << 8) + 97 * k % 94
        yield 4, 0x81308130 + (k % 4 << 24) + (k % 10 << 16) + (37 * k % 126 << 8) + 7 * k % 10


def digest(values):
    total = 0
    for v in values:
        total = (31 * total + v) % 1000000007
    return total


def write_sums(rows):
    for row in rows:
        print("    " + row + ",")


def quoted(s):
    return '"' + s + '"'


def main():
    args = [a for a in sys.argv[1:] if a != "--sums"]
    sums = "--sums" in sys.argv
    if len(args) != 2:
        sys.exit(__doc__)
    maps, collections, checks = [], [], []
    for name, folder, unicode_name in COLLECTIONS:
        source = Maps(os.path.join(args[0], folder, "CMap"))
        for key in NAMES[name].split():
            codes, spaces, parent, upright = source.get(key)
            parent = PARENTS.get(key, parent)
            shown = difference(codes, source.get(parent)[0]) if parent else codes
            ranges = ",".join(a + "-" + b for a, b in spaces)
            maps.append(" ".join([key, parent or "-", upright, name, ranges, *packed(shown)]))
            checks.append(f'("{key}", {digest(codes.get(c, 0) for c in probes())}i64)')
        texts = texts_of(os.path.join(args[1], "pdf2unicode", "Adobe-" + name + "-UCS2"))
        # The space of a one-byte code is an en space in the source, because
        # its glyph has half the width of an ideograph.
        for key in NAMES[name].split():
            cid = source.get(key)[0].get((1, 0x20))
            if texts.get(cid) == "\u2002":
                texts[cid] = " "
        points, many = {}, []
        for cid, text in sorted(texts.items()):
            if len(text) == 1:
                points[2, cid] = ord(text)
            else:
                points[2, cid] = MANY + len(many)
                many.append(text)
        first = {(2, cid): p for cid, p in points_of(source.get(unicode_name)[0]).items()}
        sizes, data = packed(difference(points, first))
        words = coded("\n".join(many).encode())
        collections.append(" ".join([name, unicode_name, sizes, data, words]))
        checks.append(f'("{name}", {digest(sum(map(ord, texts.get(cid, UNKNOWN))) for cid in range(0, 65536, 7))}i64)')
    if sums:
        write_sums(checks)
        return
    with open(os.path.join(args[0], "LICENSE.md"), encoding="utf-8") as f:
        notice = f.read().strip()
    root = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
    with open(os.path.join(root, "internal/stdlib/std/pdf/cmap/tables.fern"), "w") as out:
        out.write("// The predefined character maps of PDF, and the characters of four\n"
                  "// character collections, for std/pdf/cmap.\n"
                  "// scripts/gen-pdf-cmaps.py writes this file. Do not edit it.\n"
                  "//\n"
                  "// The tables come from cmap-resources and mapping-resources-pdf, under\n"
                  "// this notice:\n//\n")
        for line in notice.split("\n"):
            out.write(("// " + line).rstrip() + "\n")
        out.write("\n// Each row is a map: its name, the map that it changes or `-`, its\n"
                  "// writing mode, its collection, its code ranges, its count of ranges for\n"
                  "// each length of a code, and its data.\n"
                  "pub const MAPS: string[] = [\n")
        out.write("".join("  " + quoted(m) + ",\n" for m in maps))
        out.write("];\n\n// Each row is a collection: its name, its UTF-16 map, the counts and the\n"
                  "// data of the identifiers whose character that map does not give, and the\n"
                  "// texts of more than one character.\n"
                  "pub const COLLECTIONS: string[] = [\n")
        out.write("".join("  " + quoted(c) + ",\n" for c in collections))
        out.write("];\n")


if __name__ == "__main__":
    main()
