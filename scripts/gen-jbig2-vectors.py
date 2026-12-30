#!/usr/bin/env python3
"""Write tests/stdlib/jbig2_vectors.fern: JBIG2 data for the tests of
std/jbig2, and the page that each sequence of segments gives.

Run:  python3 scripts/gen-jbig2-vectors.py

The script needs Pillow and pypdfium2. The file in the repository is
from Pillow 13.0.0 and pypdfium2 5.14.0, which has PDFium 156.0.8076.0.

The script has an encoder for each part of the format that the module
reads. An encoder starts from the pixels of a page, so the script knows
the page that the data must give. A case has the size of the page and
the CRC-32 of its rows. A row has one bit for each pixel, and a 1 bit
is a black pixel.

PDFium is a second decoder. The script puts the data of a case in a PDF
file as an image with the `JBIG2Decode` filter. The pixels that PDFium
gives for the image must be the pixels of the page. A case with a file
header has no such check, because a PDF file holds the segments only.
PDFium does not read an MMR region with an unknown length, and it reads
one page only, so those two cases have no such check. PDFium gives no
number to a symbol of no width, so that case has no such check. For a
refinement region, PDFium takes the whole page as the reference, so the
case with a region of a part of the page has no such check.

The script has patterns and a grid of their numbers for a halftone
region. PDFium gives the same pixels for each of those cases.

A case of data that is not valid has the error of the module, and no
page. The encoder makes such data from a list of symbols that is longer
than the list of the dictionary.
"""
import base64
import io
import os
import random
import struct
import zlib

from PIL import Image

OUT = os.path.join(os.path.dirname(__file__), '..', 'tests', 'stdlib', 'jbig2_vectors.fern')

QE = [
    (0x5601, 1, 1, 1), (0x3401, 2, 6, 0), (0x1801, 3, 9, 0), (0x0AC1, 4, 12, 0), (0x0521, 5, 29, 0), (0x0221, 38, 33, 0),
    (0x5601, 7, 6, 1), (0x5401, 8, 14, 0), (0x4801, 9, 14, 0), (0x3801, 10, 14, 0), (0x3001, 11, 17, 0), (0x2401, 12, 18, 0),
    (0x1C01, 13, 20, 0), (0x1601, 29, 21, 0), (0x5601, 15, 14, 1), (0x5401, 16, 14, 0), (0x5101, 17, 15, 0), (0x4801, 18, 16, 0),
    (0x3801, 19, 17, 0), (0x3401, 20, 18, 0), (0x3001, 21, 19, 0), (0x2801, 22, 19, 0), (0x2401, 23, 20, 0), (0x2201, 24, 21, 0),
    (0x1C01, 25, 22, 0), (0x1801, 26, 23, 0), (0x1601, 27, 24, 0), (0x1401, 28, 25, 0), (0x1201, 29, 26, 0), (0x1101, 30, 27, 0),
    (0x0AC1, 31, 28, 0), (0x09C1, 32, 29, 0), (0x08A1, 33, 30, 0), (0x0521, 34, 31, 0), (0x0441, 35, 32, 0), (0x02A1, 36, 33, 0),
    (0x0221, 37, 34, 0), (0x0141, 38, 35, 0), (0x0111, 39, 36, 0), (0x0085, 40, 37, 0), (0x0049, 41, 38, 0), (0x0025, 42, 39, 0),
    (0x0015, 43, 40, 0), (0x0009, 44, 41, 0), (0x0005, 45, 42, 0), (0x0001, 45, 43, 0), (0x5601, 46, 46, 0),
]


class Encoder:
    """The arithmetic encoder of JBIG2. A context is a list [state, mps]."""

    def __init__(self):
        self.a = 0x8000
        self.c = 0
        self.ct = 12
        self.out = bytearray()
        self.b = None

    def byteout(self):
        if self.b == 0xff:
            self.out.append(self.b)
            self.b = self.c >> 20
            self.c &= 0xfffff
            self.ct = 7
            return
        if self.c >= 0x8000000:
            self.b += 1
            if self.b == 0xff:
                self.c &= 0x7ffffff
                self.out.append(self.b)
                self.b = self.c >> 20
                self.c &= 0xfffff
                self.ct = 7
                return
        if self.b is not None:
            self.out.append(self.b)
        self.b = self.c >> 19 & 0xff
        self.c &= 0x7ffff
        self.ct = 8

    def renorm(self):
        while True:
            self.a <<= 1
            self.c <<= 1
            self.ct -= 1
            if self.ct == 0:
                self.byteout()
            if self.a & 0x8000:
                break

    def encode(self, cx, d):
        qe, nmps, nlps, switch = QE[cx[0]]
        self.a -= qe
        if d == cx[1]:
            if self.a & 0x8000:
                self.c += qe
                return
            if self.a < qe:
                self.a = qe
            else:
                self.c += qe
            cx[0] = nmps
        else:
            if self.a < qe:
                self.c += qe
            else:
                self.a = qe
            if switch:
                cx[1] = 1 - cx[1]
            cx[0] = nlps
        self.renorm()

    def flush(self):
        temp = self.c + self.a
        self.c |= 0xffff
        if self.c >= temp:
            self.c -= 0x8000
        self.c <<= self.ct
        self.byteout()
        self.c <<= self.ct
        self.byteout()
        if self.b != 0xff:
            self.out.append(self.b)
        return bytes(self.out) + b'\xff\xac'


def contexts(n):
    return [[0, 0] for _ in range(n)]


NOMINAL = {0: [(3, -1), (-3, -1), (2, -2), (-2, -2)], 1: [(3, -1)], 2: [(2, -1)], 3: [(2, -1)]}
LTP = {0: 0x9b25, 1: 0x0795, 2: 0x00e5, 3: 0x0195}


def places(template, at):
    """The pixels of the context of a template, from the bit 0 up."""
    if template == 0:
        return [(-1, 0), (-2, 0), (-3, 0), (-4, 0), at[0], (2, -1), (1, -1), (0, -1), (-1, -1), (-2, -1), at[1], at[2], (1, -2), (0, -2), (-1, -2), at[3]]
    if template == 1:
        return [(-1, 0), (-2, 0), (-3, 0), at[0], (2, -1), (1, -1), (0, -1), (-1, -1), (-2, -1), (2, -2), (1, -2), (0, -2), (-1, -2)]
    if template == 2:
        return [(-1, 0), (-2, 0), at[0], (1, -1), (0, -1), (-1, -1), (-2, -1), (1, -2), (0, -2), (-1, -2)]
    return [(-1, 0), (-2, 0), (-3, 0), (-4, 0), at[0], (1, -1), (0, -1), (-1, -1), (-2, -1), (-3, -1)]


def generic(enc, cx, rows, template, at=None, typical=False, skip=None):
    """Encode the rows of a page as a generic region. The code has no
    bit for a pixel with a 1 in `skip`, and such a pixel is 0."""
    at = at or NOMINAL[template]
    around = places(template, at)
    width = len(rows[0])

    def pixel(x, y):
        return rows[y][x] if 0 <= y < len(rows) and 0 <= x < width else 0

    ltp = 0
    for y, row in enumerate(rows):
        if typical:
            same = 1 if y > 0 and row == rows[y - 1] else (1 if y == 0 and not any(row) else 0)
            enc.encode(cx[LTP[template]], same ^ ltp)
            ltp = same
            if same:
                continue
        for x in range(width):
            if skip is not None and skip[y][x]:
                assert row[x] == 0
                continue
            context = 0
            for bit, (dx, dy) in enumerate(around):
                context |= pixel(x + dx, y + dy) << bit
            enc.encode(cx[context], row[x])


SAME = {0: 0x10, 1: 0x08}
USUAL = [(-1, -1), (-1, -1)]


def refine(enc, cx, rows, ref, dx, dy, template, at=None, typical=False):
    """Encode `rows` as a refinement of the bitmap `ref`. The pixel
    (x, y) of `rows` is on the pixel (x - dx, y - dy) of `ref`."""
    at = at or USUAL
    width = len(rows[0]) if rows else 0

    def cur(x, y):
        return rows[y][x] if 0 <= y < len(rows) and 0 <= x < width else 0

    def old(x, y):
        return ref[y][x] if 0 <= y < len(ref) and 0 <= x < len(ref[0]) else 0

    def uniform(x, y):
        block = {old(x - dx + i, y - dy + j) for j in (-1, 0, 1) for i in (-1, 0, 1)}
        return block.pop() if len(block) == 1 else None

    ltp = 0
    for y, row in enumerate(rows):
        if typical:
            same = 1 if all(uniform(x, y) in (None, row[x]) for x in range(width)) else 0
            enc.encode(cx[SAME[template]], same ^ ltp)
            ltp = same
        for x in range(width):
            if ltp and uniform(x, y) is not None:
                continue
            rx, ry = x - dx, y - dy
            if template == 0:
                around = [old(rx + 1, ry + 1), old(rx, ry + 1), old(rx - 1, ry + 1), old(rx + 1, ry), old(rx, ry), old(rx - 1, ry),
                          old(rx + 1, ry - 1), old(rx, ry - 1), old(rx + at[1][0], ry + at[1][1]),
                          cur(x + 1, y - 1), cur(x, y - 1), cur(x - 1, y), cur(x + at[0][0], y + at[0][1])]
            else:
                around = [old(rx + 1, ry + 1), old(rx, ry + 1), old(rx + 1, ry), old(rx, ry), old(rx - 1, ry), old(rx, ry - 1),
                          cur(x + 1, y - 1), cur(x, y - 1), cur(x - 1, y - 1), cur(x - 1, y)]
            enc.encode(cx[sum(v << k for k, v in enumerate(around))], row[x])


def segment(number, kind, page, data, refers=(), length=None):
    assert len(refers) <= 4 and number < 256
    head = struct.pack('>IB', number, kind) + bytes([len(refers) << 5]) + bytes(refers) + bytes([page])
    return head + struct.pack('>I', len(data) if length is None else length) + data


def region(width, height, x=0, y=0, op=0):
    return struct.pack('>IIIIB', width, height, x, y, op)


def page_info(width, height, flags=0, striping=0):
    return struct.pack('>IIIIBH', width, height, 0, 0, flags, striping)


def generic_segment(number, page, rows, template=0, at=None, typical=False, x=0, y=0, op=0, kind=38):
    at = at or NOMINAL[template]
    enc = Encoder()
    generic(enc, contexts(1 << 16), rows, template, at, typical)
    flags = template << 1 | (8 if typical else 0)
    ats = b''.join(struct.pack('bb', dx, dy) for dx, dy in at)
    return segment(number, kind, page, region(len(rows[0]), len(rows), x, y, op) + bytes([flags]) + ats + enc.flush())


def refinement_segment(number, page, rows, ref, template=0, at=None, typical=False, x=0, y=0, op=4, kind=42):
    """A refinement region segment that changes the pixels `ref` of its
    place on the page to `rows`."""
    enc = Encoder()
    refine(enc, contexts(1 << 13), rows, ref, 0, 0, template, at, typical)
    ats = b''.join(struct.pack('bb', dx, dy) for dx, dy in at or USUAL) if template == 0 else b''
    flags = template | (2 if typical else 0)
    return segment(number, kind, page, region(len(rows[0]), len(rows), x, y, op) + bytes([flags]) + ats + enc.flush())


def integer(enc, cx, value):
    """Encode an integer with the 512 contexts `cx`. None is the value
    "out of band"."""
    prev = 1

    def bit(b):
        nonlocal prev
        enc.encode(cx[prev], b)
        prev = (prev << 1 | b) if prev < 256 else ((prev << 1 | b) & 511) | 256

    sign, size = (1, 0) if value is None else ((1, -value) if value < 0 else (0, value))
    bit(sign)
    ranges = (((0,), 2, 0), ((1, 0), 4, 4), ((1, 1, 0), 6, 20), ((1, 1, 1, 0), 8, 84), ((1, 1, 1, 1, 0), 12, 340), ((1, 1, 1, 1, 1), 32, 4436))
    for prefix, count, offset in ranges:
        if size < offset + (1 << count) or count == 32:
            for b in prefix:
                bit(b)
            for k in range(count - 1, -1, -1):
                bit(size - offset >> k & 1)
            return


def identifier(enc, cx, value, length):
    prev = 1
    for k in range(length - 1, -1, -1):
        b = value >> k & 1
        enc.encode(cx[prev], b)
        prev = prev << 1 | b


def id_length(count):
    n = 0
    while 1 << n < count:
        n += 1
    return n


def symbol_dictionary(number, symbols, template=0, exported=None, at=None, refers=(), inputs=0):
    """A symbol dictionary segment with the bitmaps `symbols`, which are
    in the order of their heights. `inputs` is the count of the symbols
    of the dictionaries that the segment refers to. `exported` has a 1
    for each input symbol and each new symbol that the segment
    exports."""
    at = at or NOMINAL[template]
    enc = Encoder()
    pixels, heights, widths, runs = contexts(1 << 16), contexts(512), contexts(512), contexts(512)
    height = 0
    k = 0
    while k < len(symbols):
        h = len(symbols[k])
        integer(enc, heights, h - height)
        height = h
        width = 0
        while k < len(symbols) and len(symbols[k]) == h:
            w = len(symbols[k][0])
            integer(enc, widths, w - width)
            width = w
            if w > 0:
                generic(enc, pixels, symbols[k], template, at)
            k += 1
        integer(enc, widths, None)
    flags = exported if exported is not None else [0] * inputs + [1] * len(symbols)
    run, current = 0, 0
    for f in flags:
        if f != current:
            integer(enc, runs, run)
            run, current = 0, f
        run += 1
    integer(enc, runs, run)
    head = struct.pack('>H', template << 10) + b''.join(struct.pack('bb', dx, dy) for dx, dy in at)
    head += struct.pack('>II', sum(flags), len(symbols))
    return segment(number, 0, 0, head + enc.flush(), refers=refers)


class TextContexts:
    """The contexts of a text region for `count` symbols."""

    def __init__(self, count):
        self.strip, self.first, self.next, self.row = (contexts(512) for _ in range(4))
        self.refined, self.dw, self.dh, self.dx, self.dy = (contexts(512) for _ in range(5))
        self.length = id_length(count)
        self.ids = contexts(1 << self.length)
        self.pixels = contexts(1 << 13)


def text_code(enc, cx, instances, symbols, strips=1, transposed=False, offset=0, start=0, refinement=None):
    """Encode the instances of a text region. An instance is (s, t, id):
    `t` is the coordinate across the strips, and `s` is the coordinate
    along the strip. The instances are in the order of their strips.
    The first strip is at -`start` strips.

    `refinement` is (template, at) for a region with refinement. An
    instance of such a region can be (s, t, id, bitmap, dx, dy): it
    paints `bitmap`, which is the symbol after a refinement, and the
    place of the symbol moves by `dx` and `dy`."""
    integer(enc, cx.strip, start)
    strip_t, first_s = -start * strips, 0
    k = 0
    while k < len(instances):
        t = instances[k][1] // strips * strips
        integer(enc, cx.strip, (t - strip_t) // strips)
        strip_t = t
        cur_s = None
        while k < len(instances) and instances[k][1] // strips * strips == t:
            s, ti, sym = instances[k][:3]
            if cur_s is None:
                integer(enc, cx.first, s - first_s)
                first_s = s
            else:
                integer(enc, cx.next, s - cur_s - offset)
            if strips > 1:
                integer(enc, cx.row, ti - t)
            identifier(enc, cx.ids, sym, cx.length)
            bitmap = symbols[sym]
            if refinement is not None:
                integer(enc, cx.refined, 1 if len(instances[k]) > 3 else 0)
            if len(instances[k]) > 3:
                bitmap, dx, dy = instances[k][3:]
                dw = len(bitmap[0]) - len(symbols[sym][0])
                dh = len(bitmap) - len(symbols[sym])
                for group, value in ((cx.dw, dw), (cx.dh, dh), (cx.dx, dx), (cx.dy, dy)):
                    integer(enc, group, value)
                refine(enc, cx.pixels, bitmap, symbols[sym], dw // 2 + dx, dh // 2 + dy, refinement[0], refinement[1])
            cur_s = s + (len(bitmap) if transposed else len(bitmap[0])) - 1
            k += 1
        integer(enc, cx.next, None)


def text_segment(number, page, width, height, instances, symbols, refers, strips=1, corner=1, transposed=False, op=0,
                 fill=0, offset=0, start=0, x=0, y=0, region_op=0, kind=6, refinement=None):
    """A text region segment with the instances of `text_code`."""
    enc = Encoder()
    text_code(enc, TextContexts(len(symbols)), instances, symbols, strips, transposed, offset, start, refinement)
    flags = {1: 0, 2: 1, 4: 2, 8: 3}[strips] << 2 | corner << 4 | (64 if transposed else 0) | op << 7 | fill << 9 | (offset & 31) << 10
    ats = b''
    if refinement is not None:
        flags |= 2 | refinement[0] << 15
        if refinement[0] == 0:
            ats = b''.join(struct.pack('bb', dx, dy) for dx, dy in refinement[1] or USUAL)
    head = region(width, height, x, y, region_op) + struct.pack('>H', flags) + ats + struct.pack('>I', len(instances))
    return segment(number, kind, page, head + enc.flush(), refers=refers)


def refined_dictionary(number, inputs, made, refers, template=0, at=None, exported=None):
    """A symbol dictionary segment that makes each new symbol from the
    symbols before it. `inputs` has the bitmaps of the dictionaries
    that the segment refers to. An entry of `made` is (id, dx, dy,
    bitmap) for a refinement of one symbol, or (instances, bitmap) for
    the instances of `text_code` on a region of the size of `bitmap`.
    The entries are in the order of the heights of their bitmaps."""
    enc = Encoder()
    heights, widths, runs, counts = (contexts(512) for _ in range(4))
    cx = TextContexts(len(inputs) + len(made))
    symbols = list(inputs)
    height = 0
    k = 0
    while k < len(made):
        h = len(made[k][-1])
        integer(enc, heights, h - height)
        height = h
        width = 0
        while k < len(made) and len(made[k][-1]) == h:
            bitmap = made[k][-1]
            integer(enc, widths, len(bitmap[0]) - width)
            width = len(bitmap[0])
            if len(made[k]) == 4:
                sym, dx, dy = made[k][:3]
                integer(enc, counts, 1)
                identifier(enc, cx.ids, sym, cx.length)
                integer(enc, cx.dx, dx)
                integer(enc, cx.dy, dy)
                refine(enc, cx.pixels, bitmap, symbols[sym], dx, dy, template, at)
            else:
                integer(enc, counts, len(made[k][0]))
                text_code(enc, cx, made[k][0], symbols, refinement=(template, at))
            symbols.append(bitmap)
            k += 1
        integer(enc, widths, None)
    flags = exported if exported is not None else [0] * len(inputs) + [1] * len(made)
    run, current = 0, 0
    for f in flags:
        if f != current:
            integer(enc, runs, run)
            run, current = 0, f
        run += 1
    integer(enc, runs, run)
    head = struct.pack('>H', 2 | template << 12) + b''.join(struct.pack('bb', dx, dy) for dx, dy in NOMINAL[0])
    if template == 0:
        head += b''.join(struct.pack('bb', dx, dy) for dx, dy in at or USUAL)
    head += struct.pack('>II', sum(flags), len(made))
    return segment(number, 0, 0, head + enc.flush(), refers=refers)


def text_rows(width, height, instances, symbols, corner=1, transposed=False, op=0, fill=0):
    """The pixels of a text region."""
    rows = [[fill] * width for _ in range(height)]
    for instance in instances:
        s, t, sym = instance[:3]
        bitmap = instance[3] if len(instance) > 3 else symbols[sym]
        w, h = len(bitmap[0]), len(bitmap)
        if transposed:
            x, y = (t if corner in (0, 1) else t - w + 1), s
        else:
            x, y = s, (t if corner in (1, 3) else t - h + 1)
        for j, line in enumerate(bitmap):
            for i, d in enumerate(line):
                if 0 <= y + j < height and 0 <= x + i < width:
                    o = rows[y + j][x + i]
                    rows[y + j][x + i] = [o | d, o & d, o ^ d, 1 - (o ^ d)][op]
    return rows


def glyphs(sizes, seed):
    """A bitmap for each size, in the order of the heights."""
    r = random.Random(seed)
    return [[[1 if r.random() < 0.6 else 0 for _ in range(w)] for _ in range(h)] for w, h in sorted(sizes, key=lambda size: size[1])]


def lines_of(symbols, tops, count, seed, along=lambda bitmap: len(bitmap[0]), drift=1):
    """`count` instances on each line of `tops`, with a space after each
    one. `drift` is the count of the rows that an instance can be below
    the top of its line."""
    r = random.Random(seed)
    out = []
    for top in tops:
        s = 3
        for _ in range(count):
            sym = r.randrange(len(symbols))
            out.append((s, top + r.randrange(drift), sym))
            s += along(symbols[sym]) + r.randrange(1, 4)
    return out


def pdf(stream, width, height, global_segments=None):
    """A PDF file of one page with one image of the JBIG2 data `stream`."""
    objects = []

    def add(body):
        objects.append(body)
        return len(objects)

    parms = b''
    if global_segments is not None:
        g = add(b'<< /Length %d >>\nstream\n' % len(global_segments) + global_segments + b'\nendstream')
        parms = b' /DecodeParms << /JBIG2Globals %d 0 R >>' % g
    image = add(b'<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 1 /Filter /JBIG2Decode%s /Length %d >>\nstream\n' % (width, height, parms, len(stream)) + stream + b'\nendstream')
    content = b'q %d 0 0 %d 0 0 cm /Im Do Q' % (width, height)
    contents = add(b'<< /Length %d >>\nstream\n' % len(content) + content + b'\nendstream')
    n = len(objects)
    page = add(b'<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %d %d] /Contents %d 0 R /Resources << /XObject << /Im %d 0 R >> >> >>' % (n + 2, width, height, contents, image))
    pages = add(b'<< /Type /Pages /Kids [%d 0 R] /Count 1 >>' % page)
    catalog = add(b'<< /Type /Catalog /Pages %d 0 R >>' % pages)
    out = bytearray(b'%PDF-1.7\n')
    offsets = []
    for k, body in enumerate(objects):
        offsets.append(len(out))
        out += b'%d 0 obj\n' % (k + 1) + body + b'\nendobj\n'
    xref = len(out)
    out += b'xref\n0 %d\n0000000000 65535 f \n' % (len(objects) + 1)
    for o in offsets:
        out += b'%010d 00000 n \n' % o
    out += b'trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n' % (len(objects) + 1, catalog, xref)
    return bytes(out)


def pdfium_rows(stream, width, height, global_segments=None):
    """The pixels that PDFium gives for the data: 1 is black."""
    import pypdfium2 as pdfium

    doc = pdfium.PdfDocument(pdf(stream, width, height, global_segments))
    page = doc[0]
    image = [o for o in page.get_objects() if o.type == 3][0]
    bitmap = image.get_bitmap(render=False).to_pil().convert('L')
    assert bitmap.size == (width, height), bitmap.size
    data = bitmap.tobytes()
    return [[1 if data[y * width + x] < 128 else 0 for x in range(width)] for y in range(height)]


def mmr(rows):
    """The rows in the two-dimensional code of Group 4, from Pillow."""
    image = Image.new('1', (len(rows[0]), len(rows)))
    image.putdata([255 if v else 0 for row in rows for v in row])
    buf = io.BytesIO()
    image.save(buf, format='TIFF', compression='group4')
    tags = Image.open(io.BytesIO(buf.getvalue())).tag_v2
    return buf.getvalue()[tags[273][0]:tags[273][0] + tags[279][0]]


def mmr_segment(number, page, rows, x=0, y=0, op=0):
    return segment(number, 38, page, region(len(rows[0]), len(rows), x, y, op) + bytes([1]) + mmr(rows))


def open_segment(number, page, rows, with_mmr):
    """A generic region with an unknown length: the count of the rows is
    after the bytes that end the code."""
    if with_mmr:
        code = bytes([1]) + mmr(rows) + b'\0\0'
    else:
        enc = Encoder()
        generic(enc, contexts(1 << 16), rows, 0)
        code = bytes([0]) + b''.join(struct.pack('bb', dx, dy) for dx, dy in NOMINAL[0]) + enc.flush()
    return segment(number, 38, page, region(len(rows[0]), len(rows)) + code + struct.pack('>I', len(rows)), length=0xffffffff)


def pattern_dictionary(number, patterns, template=0, with_mmr=False):
    """A pattern dictionary segment with the bitmaps `patterns`, which
    have one size. The code is one generic region with the patterns
    from left to right."""
    width, height = len(patterns[0][0]), len(patterns[0])
    rows = [[v for p in patterns for v in p[y]] for y in range(height)]
    if with_mmr:
        code = mmr(rows)
    else:
        enc = Encoder()
        generic(enc, contexts(1 << 16), rows, template, [(-width, 0)] + NOMINAL[template][1:])
        code = enc.flush()
    flags = (1 if with_mmr else 0) | template << 1
    return segment(number, 16, 0, bytes([flags, width, height]) + struct.pack('>I', len(patterns) - 1) + code)


def cell(grid, m, n):
    """The column and the row of the pattern of the row `m` and the
    column `n` of a grid. `grid` is (x, y, dx, dy): the place of the
    first pattern and the vector between two patterns of a row, in
    units of 1/256 of a pixel."""
    x, y, dx, dy = grid
    return (x + m * dy + n * dx) >> 8, (y + m * dx - n * dy) >> 8


def outside(width, height, pattern, grid, m, n):
    """The pattern of a place of the grid has no pixel in the region."""
    x, y = cell(grid, m, n)
    return x + len(pattern[0]) <= 0 or x >= width or y + len(pattern) <= 0 or y >= height


def halftone_segment(number, page, width, height, values, patterns, refers, grid, template=0, with_mmr=False, skip=False,
                     op=0, fill=0, x=0, y=0, region_op=0, kind=22):
    """A halftone region segment. `values` has the number of a pattern
    for each place of the grid. With `skip`, the code has no bits for a
    place whose pattern has no pixel in the region."""
    count = max(1, id_length(len(patterns)))
    mask = None
    if skip:
        mask = [[1 if outside(width, height, patterns[0], grid, m, n) else 0 for n in range(len(row))] for m, row in enumerate(values)]
        values = [[0 if hidden else v for v, hidden in zip(row, hides)] for row, hides in zip(values, mask)]
    planes = [[[(v ^ v >> 1) >> j & 1 for v in row] for row in values] for j in reversed(range(count))]
    if with_mmr:
        code = b''.join(mmr(plane) for plane in planes)
    else:
        enc = Encoder()
        cx = contexts(1 << 16)
        for plane in planes:
            generic(enc, cx, plane, template, skip=mask)
        code = enc.flush()
    flags = (1 if with_mmr else 0) | template << 1 | (8 if skip else 0) | op << 4 | fill << 7
    head = region(width, height, x, y, region_op) + bytes([flags]) + struct.pack('>IIiiHH', len(values[0]), len(values), *grid)
    return segment(number, kind, page, head + code, refers=refers)


def halftone_rows(width, height, values, patterns, grid, op=0, fill=0):
    """The pixels of a halftone region. A number above the last pattern
    gives the last pattern."""
    out = [[fill] * width for _ in range(height)]
    for m, row in enumerate(values):
        for n, v in enumerate(row):
            x, y = cell(grid, m, n)
            for j, line in enumerate(patterns[min(v, len(patterns) - 1)]):
                for i, d in enumerate(line):
                    if 0 <= y + j < height and 0 <= x + i < width:
                        o = out[y + j][x + i]
                        out[y + j][x + i] = [o | d, o & d, o ^ d, 1 - (o ^ d), d][op]
    return out


def screens(width, height, count, seed):
    """`count` patterns of one size. Each pattern has more black pixels
    than the pattern before it."""
    r = random.Random(seed)
    order = list(range(width * height))
    r.shuffle(order)
    out = []
    for k in range(count):
        most = k * width * height // max(1, count - 1)
        out.append([[1 if order[y * width + x] < most else 0 for x in range(width)] for y in range(height)])
    return out


def shades(width, height, count, seed):
    """A grid of numbers below `count`: a slope with some noise."""
    r = random.Random(seed)
    return [[min(count - 1, max(0, (m + n) * count // (width + height) + r.randrange(-1, 2))) for n in range(width)] for m in range(height)]


def noise(width, height, seed):
    r = random.Random(seed)
    return [[1 if (x * y) % 7 < 2 or r.random() < 0.1 else 0 for x in range(width)] for y in range(height)]


def text(width, height, seed):
    """Rows that look like lines of text: short dark runs in some rows."""
    r = random.Random(seed)
    rows = [[0] * width for _ in range(height)]
    for top in range(4, height - 10, 14):
        x = 6
        while x < width - 12:
            w, h = r.randrange(3, 9), r.randrange(5, 10)
            for y in range(top + 10 - h, top + 10):
                for k in range(x, x + w):
                    rows[y][k] = 1 if r.random() < 0.8 else 0
            x += w + r.randrange(2, 6)
    return rows


def painted(page, rows, x, y, op):
    for j, row in enumerate(rows):
        for i, d in enumerate(row):
            if y + j < len(page) and x + i < len(page[0]):
                o = page[y + j][x + i]
                page[y + j][x + i] = [o | d, o & d, o ^ d, 1 - (o ^ d), d][op]
    return page


def whole(rows, body, flags=0):
    """The segments of a page of the size of `rows` with the regions `body`."""
    return segment(0, 48, 1, page_info(len(rows[0]), len(rows), flags)) + body + segment(250, 49, 1, b'')


def cases():
    out = []

    def add(name, data, rows, checked=True):
        if checked:
            try:
                got = pdfium_rows(data, len(rows[0]), len(rows))
            except Exception as e:
                raise SystemExit('%s: PDFium gives no image: %s' % (name, e))
            assert got == rows, name
        out.append((name, data, rows))

    rows = noise(37, 23, 5)
    rows[5] = rows[4][:]
    rows[6] = rows[4][:]
    for template in range(4):
        add('the template %d' % template, whole(rows, generic_segment(1, 1, rows, template)), rows)
        add('the template %d with typical prediction' % template, whole(rows, generic_segment(1, 1, rows, template, typical=True)), rows)
    for template, at in ((0, [(-6, 0), (5, -1), (-4, -3), (7, -2)]), (1, [(-7, -2)]), (2, [(4, -1)]), (3, [(-9, 0)])):
        add('the template %d with adaptive pixels in other places' % template, whole(rows, generic_segment(1, 1, rows, template, at=at, typical=True)), rows)
    white = [[0] * 20 for _ in range(6)]
    add('white rows with typical prediction', whole(white, generic_segment(1, 1, white, 0, typical=True)), white)
    for width, height in ((1, 1), (8, 3), (9, 3), (16, 2), (17, 5)):
        small = noise(width, height, width)
        add('a page of %d by %d pixels' % (width, height), whole(small, generic_segment(1, 1, small, 1)), small)
    lines = text(200, 90, 2)
    add('rows that look like text', whole(lines, generic_segment(1, 1, lines, 0, typical=True)), lines)
    add('MMR data', whole(rows, mmr_segment(1, 1, rows)), rows)
    add('MMR data of rows that look like text', whole(lines, mmr_segment(1, 1, lines)), lines)
    under = [[1 if (x + y) % 3 == 0 else 0 for x in range(40)] for y in range(30)]
    patch = [[1 if (x * y) % 5 < 2 else 0 for x in range(20)] for y in range(10)]
    for op, name in enumerate(('OR', 'AND', 'XOR', 'XNOR', 'REPLACE')):
        page = painted([row[:] for row in under], patch, 5, 7, op)
        add('a region with the operator %s' % name, whole(under, generic_segment(1, 1, under) + generic_segment(2, 1, patch, x=5, y=7, op=op), 0x40), page)
    page = painted([[1] * 40 for _ in range(30)], patch, 5, 7, 2)
    add('a page with black pixels at the start', whole(under, generic_segment(2, 1, patch, x=5, y=7, op=2), 0x44), page)
    page = painted([[0] * 40 for _ in range(30)], patch, 30, 25, 0)
    add('a region that is partly off the page', whole(under, generic_segment(2, 1, patch, x=30, y=25), 0x40), page)
    page = painted([row[:] for row in under], patch, 13, 3, 2)
    add('an MMR region at a column that is not a multiple of 8', whole(under, generic_segment(1, 1, under) + mmr_segment(2, 1, patch, x=13, y=3, op=2), 0x40), page)
    stripes = segment(0, 48, 1, struct.pack('>IIIIBH', 37, 0xffffffff, 0, 0, 0, 0x8000 | 12))
    stripes += generic_segment(1, 1, rows[:10]) + segment(2, 50, 1, struct.pack('>I', 9))
    stripes += generic_segment(3, 1, rows[10:], y=10) + segment(4, 50, 1, struct.pack('>I', 22)) + segment(5, 49, 1, b'')
    add('stripes of a page with an unknown height', stripes, rows)
    add('a region with an unknown length', whole(rows, open_segment(1, 1, rows, False)), rows)
    add('an MMR region with an unknown length', whole(rows, open_segment(1, 1, rows, True)), rows, False)
    region_segment = generic_segment(7, 1, rows)
    wide = region_segment[:4] + bytes([region_segment[4] | 0x40, region_segment[5]]) + b'\0\0\0\1' + region_segment[7:]
    ignored = segment(3, 62, 1, struct.pack('>I', 0x20000000) + b'note\0\0') + segment(4, 52, 1, struct.pack('>I', 0))
    add('a page field of 4 bytes, and segments that the module ignores', whole(rows, ignored + wide), rows)
    no_end = segment(0, 48, 1, page_info(37, 23)) + generic_segment(1, 1, rows)
    add('no end of the page', no_end, rows)
    parts = [(0, 48, page_info(37, 23)), (1, 38, generic_segment(1, 1, rows)[11:]), (2, 49, b''), (3, 51, b'')]
    name = b'\x97JB2\r\n\x1a\n'
    add('a file in the sequential organization', name + b'\1\0\0\0\1' + b''.join(segment(n, k, 1 if k != 51 else 0, d) for n, k, d in parts), rows, False)
    add('a file with an unknown count of pages', name + b'\3' + b''.join(segment(n, k, 1 if k != 51 else 0, d) for n, k, d in parts), rows, False)
    heads = b''.join(segment(n, k, 1 if k != 51 else 0, b'', length=len(d)) for n, k, d in parts)
    add('a file in the random-access organization', name + b'\0\0\0\0\1' + heads + b''.join(d for _, _, d in parts), rows, False)
    second = segment(5, 48, 2, page_info(8, 8)) + generic_segment(6, 2, noise(8, 8, 3)) + segment(7, 49, 2, b'')
    add('two pages', whole(rows, generic_segment(1, 1, rows)) + second, rows, False)
    return out + text_cases() + refined_cases() + halftone_cases()


def text_cases():
    out = []
    width, height = 64, 44
    blank = [[0] * width for _ in range(height)]

    def add(name, body, rows, checked=True, flags=0):
        data = whole(blank, body, flags)
        if checked:
            try:
                got = pdfium_rows(data, width, height)
            except Exception as e:
                raise SystemExit('%s: PDFium gives no image: %s' % (name, e))
            assert got == rows, name
        out.append((name, data, rows))

    symbols = glyphs([(5, 7), (6, 7), (4, 9), (8, 9), (3, 5)], 4)
    words = lines_of(symbols, (2, 14, 27), 6, 4)
    plain = text_rows(width, height, words, symbols)
    add('a text region', symbol_dictionary(1, symbols) + text_segment(2, 1, width, height, words, symbols, (1,)), plain)
    add('a text region of the lossless type', symbol_dictionary(1, symbols) + text_segment(2, 1, width, height, words, symbols, (1,), kind=7), plain)
    for template, at in ((1, None), (2, None), (3, None), (0, [(-6, 0), (5, -1), (-4, -3), (7, -2)]), (1, [(-7, -2)]), (3, [(-9, 0)])):
        name = 'symbols with the template %d' % template + (' and adaptive pixels in other places' if at else '')
        add(name, symbol_dictionary(1, symbols, template, at=at) + text_segment(2, 1, width, height, words, symbols, (1,)), plain)
    corners = ('bottom left', 'top left', 'bottom right', 'top right')
    for transposed in (False, True):
        along = (lambda bitmap: len(bitmap)) if transposed else (lambda bitmap: len(bitmap[0]))
        for corner, corner_name in enumerate(corners):
            placed = lines_of(symbols, (12, 26, 40), 4, corner, along)
            rows = text_rows(width, height, placed, symbols, corner, transposed)
            name = 'a text region with the corner at the %s' % corner_name + (', transposed' if transposed else '')
            add(name, symbol_dictionary(1, symbols) + text_segment(2, 1, width, height, placed, symbols, (1,), corner=corner, transposed=transposed), rows)
    for strips in (2, 4, 8):
        placed = sorted(lines_of(symbols, (0, 16, 32), 6, strips, drift=strips), key=lambda i: i[1] // strips)
        rows = text_rows(width, height, placed, symbols)
        add('a text region with strips of %d rows' % strips, symbol_dictionary(1, symbols) + text_segment(2, 1, width, height, placed, symbols, (1,), strips=strips), rows)
    close = [(s - 2 * k, t, sym) for k, (s, t, sym) in enumerate(lines_of(symbols, (3,), 9, 9))]
    for op, op_name in enumerate(('OR', 'AND', 'XOR', 'XNOR')):
        for fill in (0, 1):
            rows = text_rows(width, height, close, symbols, op=op, fill=fill)
            name = 'a text region with the operator %s and the pixel %d at the start' % (op_name, fill)
            add(name, symbol_dictionary(1, symbols) + text_segment(2, 1, width, height, close, symbols, (1,), op=op, fill=fill), rows)
    for offset in (3, -2):
        add('a text region with the offset %d' % offset, symbol_dictionary(1, symbols) + text_segment(2, 1, width, height, words, symbols, (1,), offset=offset), plain)
    add('a text region whose first strip is not at the row 0', symbol_dictionary(1, symbols) + text_segment(2, 1, width, height, words, symbols, (1,), start=5), plain)
    edge = [(-3, -2, 3), (60, 10, 3), (20, 40, 2), (61, 41, 1), (-9, 20, 0), (30, -30, 0)]
    rows = text_rows(width, height, edge, symbols)
    add('symbols that are partly off the text region', symbol_dictionary(1, symbols) + text_segment(2, 1, width, height, edge, symbols, (1,)), rows)
    small = text_rows(40, 30, [i for i in words if i[1] < 20], symbols)
    for op, op_name in ((0, 'OR'), (2, 'XOR'), (4, 'REPLACE')):
        under = [[1 if (x + y) % 3 == 0 else 0 for x in range(width)] for y in range(height)]
        page = painted([row[:] for row in under], small, 13, 9, op)
        body = generic_segment(1, 1, under) + symbol_dictionary(2, symbols)
        body += text_segment(3, 1, 40, 30, [i for i in words if i[1] < 20], symbols, (2,), x=13, y=9, region_op=op)
        add('a text region on the page with the operator %s' % op_name, body, page, flags=0x40)
    more = glyphs([(7, 6), (2, 11), (9, 8)], 6)
    both = symbols + more
    mixed = lines_of(both, (2, 15, 29), 5, 7)
    rows = text_rows(width, height, mixed, both)
    add('a text region with two dictionaries', symbol_dictionary(1, symbols) + symbol_dictionary(2, more) + text_segment(3, 1, width, height, mixed, both, (1, 2)), rows)
    kept = [1, 0, 1, 1, 0, 0, 1, 1]
    subset = [bitmap for bitmap, keep in zip(both, kept) if keep]
    mixed = lines_of(subset, (2, 15, 29), 5, 8)
    rows = text_rows(width, height, mixed, subset)
    body = symbol_dictionary(1, symbols) + symbol_dictionary(2, more, exported=kept, refers=(1,), inputs=len(symbols))
    add('a dictionary that exports symbols of a different dictionary', body + text_segment(3, 1, width, height, mixed, subset, (2,)), rows)
    one = glyphs([(6, 8)], 2)
    single = [(4, 5, 0), (20, 9, 0), (40, 30, 0)]
    add('a dictionary of one symbol', symbol_dictionary(1, one) + text_segment(2, 1, width, height, single, one, (1,)), text_rows(width, height, single, one))
    add('a text region with no instances', symbol_dictionary(1, symbols) + text_segment(2, 1, width, height, [], symbols, (1,)), blank)
    thin = [[[] for _ in range(7)]] + glyphs([(5, 7), (6, 7)], 3)
    spaced = [(3, 4, 1), (12, 4, 0), (15, 4, 2), (30, 20, 0), (33, 20, 1)]
    add('a symbol of no width', symbol_dictionary(1, thin) + text_segment(2, 1, width, height, spaced, thin, (1,)), text_rows(width, height, spaced, thin), False)
    return out


def changed(bitmap, seed, dw=0, dh=0):
    """`bitmap` with some pixels flipped, `dw` more columns and `dh`
    more rows. The pixels move by half of each difference."""
    r = random.Random(seed)
    out = []
    for y in range(len(bitmap) + dh):
        row = []
        for x in range(len(bitmap[0]) + dw):
            rx, ry = x - dw // 2, y - dh // 2
            v = bitmap[ry][rx] if 0 <= ry < len(bitmap) and 0 <= rx < len(bitmap[0]) else 0
            row.append(v ^ (1 if r.random() < 0.12 else 0))
        out.append(row)
    return out


def refined_cases():
    out = []

    def add(name, data, rows, checked=True):
        if checked:
            try:
                got = pdfium_rows(data, len(rows[0]), len(rows))
            except Exception as e:
                raise SystemExit('%s: PDFium gives no image: %s' % (name, e))
            assert got == rows, name
        out.append((name, data, rows))

    base = text(96, 60, 3)
    target = changed(base, 11)
    for y in (20, 21, 22, 40):
        target[y] = base[y][:]
    xor = [[a ^ b for a, b in zip(u, v)] for u, v in zip(base, target)]
    under = generic_segment(1, 1, base)
    for template in (0, 1):
        for typical in (False, True):
            name = 'a refinement region with the template %d' % template + (' and typical prediction' if typical else '')
            add(name, whole(base, under + refinement_segment(2, 1, target, base, template, typical=typical), 0x40), target)
    places = [(-3, -1), (2, 1)]
    add('a refinement region with adaptive pixels in other places', whole(base, under + refinement_segment(2, 1, target, base, at=places, typical=True), 0x40), target)
    add('a refinement region of the lossless type', whole(base, under + refinement_segment(2, 1, target, base, kind=43), 0x40), target)
    add('a refinement region with the operator XOR', whole(base, under + refinement_segment(2, 1, target, base, op=2), 0x40), xor)
    # PDFium takes the whole page as the reference, at the place of the
    # region. Only a region of the whole page gives the same pixels.
    part = [row[9:41] for row in base[14:34]]
    patch = changed(part, 12)
    page = painted([row[:] for row in base], patch, 9, 14, 4)
    add('a refinement region of a part of the page', whole(base, under + refinement_segment(2, 1, patch, part, 1, typical=True, x=9, y=14), 0x40), page, False)

    width, height = 64, 44
    blank = [[0] * width for _ in range(height)]
    symbols = glyphs([(5, 7), (6, 7), (4, 9), (8, 9), (3, 5)], 4)
    dictionary = symbol_dictionary(1, symbols)
    sizes = ((0, 0), (1, 0), (-1, 2), (2, -1), (-3, -2), (3, 3))
    moves = ((0, 0), (1, 0), (0, -1), (-1, 1))

    def refined(instances, along=lambda bitmap: len(bitmap[0])):
        """Each second instance with a refinement of its symbol. The
        instances after it in its line move with its new size."""
        made = []
        shift, line = 0, None
        for k, (s, t, sym) in enumerate(instances):
            if t // 8 != line:
                shift, line = 0, t // 8
            if k % 2 == 0:
                bitmap = changed(symbols[sym], 30 + k, *sizes[k // 2 % len(sizes)])
                made.append((s + shift, t, sym, bitmap) + moves[k // 2 % len(moves)])
                shift += along(bitmap) - along(symbols[sym])
            else:
                made.append((s + shift, t, sym))
        return made

    words = refined(lines_of(symbols, (2, 14, 27), 5, 4, drift=1))
    rows = text_rows(width, height, words, symbols)
    for template, at in ((0, None), (1, None), (0, [(-2, -1), (1, 1)])):
        name = 'a text region with refinement and the template %d' % template + (' and adaptive pixels in other places' if at else '')
        add(name, whole(blank, dictionary + text_segment(2, 1, width, height, words, symbols, (1,), refinement=(template, at))), rows)
    plain = lines_of(symbols, (2, 14, 27), 5, 4)
    add('a text region with refinement that refines no instance',
        whole(blank, dictionary + text_segment(2, 1, width, height, plain, symbols, (1,), refinement=(0, None))), text_rows(width, height, plain, symbols))
    tall = refined(lines_of(symbols, (12, 26, 40), 3, 2, lambda bitmap: len(bitmap)), lambda bitmap: len(bitmap))
    rows = text_rows(width, height, tall, symbols, 2, True)
    add('a transposed text region with refinement and the corner at the bottom right',
        whole(blank, dictionary + text_segment(2, 1, width, height, tall, symbols, (1,), corner=2, transposed=True, refinement=(1, None))), rows)
    loose = sorted(refined(lines_of(symbols, (0, 16, 32), 4, 4, drift=4)), key=lambda i: i[1] // 4)
    rows = text_rows(width, height, loose, symbols)
    add('a text region with refinement and strips of 4 rows',
        whole(blank, dictionary + text_segment(2, 1, width, height, loose, symbols, (1,), strips=4, refinement=(0, None))), rows)

    for template, at in ((0, None), (1, None), (0, [(-2, -1), (1, 1)])):
        made = []
        both = list(symbols)

        def make(entry):
            made.append(entry)
            both.append(entry[-1])

        make((4, 0, 0, changed(symbols[4], 50)))
        make((0, 0, 0, changed(symbols[0], 51)))
        make((1, 1, -1, changed(symbols[1], 52, 2, 0)))
        make((6, 0, 1, changed(both[6], 53, -1, 0)))
        pair = [(0, 0, 2), (5, 1, 7, changed(both[7], 54, 0, 1), 0, 0), (12, 0, 0)]
        make((pair, text_rows(18, 9, pair, both)))
        triple = [(1, 0, 5), (2, 3, 4), (9, 2, 9, changed(both[9], 55, -2, -1), 1, 0)]
        make((triple, text_rows(24, 10, triple, both)))
        make((9, -2, 0, changed(both[9], 56, 3, 1)))
        kept = [0, 1, 0, 0, 1] + [1] * len(made)
        subset = [bitmap for bitmap, keep in zip(both, kept) if keep]
        placed = [(2, 2, 2), (10, 3, 3), (20, 2, 4), (30, 2, 5), (2, 14, 6), (22, 15, 7), (2, 28, 8), (40, 30, 0), (48, 29, 1)]
        body = dictionary + refined_dictionary(2, symbols, made, (1,), template, at, kept)
        name = 'a dictionary with refinement and the template %d' % template + (' and adaptive pixels in other places' if at else '')
        add(name, whole(blank, body + text_segment(3, 1, width, height, placed, subset, (2,))), text_rows(width, height, placed, subset))

    # The encoder has seven symbols, and the dictionary has five. The
    # number of a symbol has three bits for each count.
    more = symbols + symbols[:2]
    bad = 'jbig2: the data of a segment is not valid'
    out.append(('a text region with refinement and the number of a symbol that it does not have',
                whole(blank, dictionary + text_segment(2, 1, width, height, [(2, 2, 1), (12, 2, 6)], more, (1,), refinement=(0, None))), bad))
    one = refined_dictionary(2, more, [(6, 0, 0, changed(symbols[0], 60))], (1,))
    out.append(('a dictionary with refinement and the number of a symbol that it does not have',
                whole(blank, dictionary + one + text_segment(3, 1, width, height, [(2, 2, 0)], more[:1], (2,))), bad))
    none = refined_dictionary(2, symbols, [([], changed(symbols[0], 61))], (1,))
    out.append(('a dictionary with refinement and a symbol of no instances',
                whole(blank, dictionary + none + text_segment(3, 1, width, height, [(2, 2, 0)], symbols[:1], (2,))), bad))
    return out


def halftone_cases():
    out = []

    def add(name, data, rows, checked=True):
        if checked:
            try:
                got = pdfium_rows(data, len(rows[0]), len(rows))
            except Exception as e:
                raise SystemExit('%s: PDFium gives no image: %s' % (name, e))
            assert got == rows, name
        out.append((name, data, rows))

    width, height = 72, 52
    blank = [[0] * width for _ in range(height)]
    square = (0, 0, 4 << 8, 0)
    patterns = screens(4, 4, 16, 7)
    values = shades(18, 13, 16, 8)
    rows = halftone_rows(width, height, values, patterns, square)
    for template in range(4):
        body = pattern_dictionary(1, patterns, template) + halftone_segment(2, 1, width, height, values, patterns, (1,), square, template)
        add('a halftone region with the template %d' % template, whole(blank, body), rows)
    body = pattern_dictionary(1, patterns, with_mmr=True) + halftone_segment(2, 1, width, height, values, patterns, (1,), square)
    add('a pattern dictionary with MMR data', whole(blank, body), rows)
    body = pattern_dictionary(1, patterns) + halftone_segment(2, 1, width, height, values, patterns, (1,), square, with_mmr=True)
    add('a halftone region with MMR data', whole(blank, body), rows)
    add('a halftone region of the lossless type',
        whole(blank, pattern_dictionary(1, patterns) + halftone_segment(2, 1, width, height, values, patterns, (1,), square, kind=23)), rows)

    # A grid at an angle. Some of its patterns have no pixel in the
    # region.
    slope = (-3 << 8, 9 << 8, 1200, 500)
    wide = screens(5, 5, 9, 9)
    tilted = shades(17, 15, 9, 10)
    rows = halftone_rows(width, height, tilted, wide, slope)
    for skip in (False, True):
        name = 'a halftone region with a grid at an angle' + (' and no code for the hidden patterns' if skip else '')
        body = pattern_dictionary(1, wide, 1) + halftone_segment(2, 1, width, height, tilted, wide, (1,), slope, 1, skip=skip)
        add(name, whole(blank, body), rows)
    body = pattern_dictionary(1, wide) + halftone_segment(2, 1, width, height, tilted, wide, (1,), slope, with_mmr=True, skip=True)
    add('a halftone region with MMR data and a grid at an angle', whole(blank, body), rows)

    # The operators of the patterns, on white pixels and on black pixels.
    for op, fill, name in ((2, 1, 'XOR on black pixels'), (1, 1, 'AND on black pixels'), (3, 0, 'XNOR'), (4, 1, 'REPLACE on black pixels')):
        rows = halftone_rows(width, height, tilted, wide, slope, op, fill)
        body = pattern_dictionary(1, wide) + halftone_segment(2, 1, width, height, tilted, wide, (1,), slope, op=op, fill=fill)
        add('a halftone region with the operator ' + name, whole(blank, body), rows)

    # The count of the patterns: one, two, and five. A number of three
    # bits can be above the last of five patterns.
    for count, size in ((1, (3, 3)), (2, (6, 2)), (5, (9, 7))):
        some = screens(size[0], size[1], count, 11 + count) if count > 1 else [[[1, 0, 1], [0, 1, 0], [1, 0, 1]]]
        grid = (2 << 8, 1 << 8, size[0] << 8, 0)
        numbers = shades(8, 7, count, 12 + count)
        rows = halftone_rows(width, height, numbers, some, grid)
        body = pattern_dictionary(1, some, 2) + halftone_segment(2, 1, width, height, numbers, some, (1,), grid, 3)
        add('a halftone region with %d pattern%s' % (count, '' if count == 1 else 's'), whole(blank, body), rows)
    numbers = [[(m * 3 + n) % 8 for n in range(8)] for m in range(7)]
    body = pattern_dictionary(1, some) + halftone_segment(2, 1, width, height, numbers, some, (1,), grid)
    add('a halftone region with a number above the last pattern', whole(blank, body), halftone_rows(width, height, numbers, some, grid))

    # A region of a part of the page, on the pixels of a generic region.
    under = text(width, height, 14)
    part = halftone_rows(40, 28, values, patterns, square)
    page = painted([row[:] for row in under], part, 21, 13, 2)
    body = generic_segment(1, 1, under) + pattern_dictionary(2, patterns) + halftone_segment(3, 1, 40, 28, values, patterns, (2,), square, x=21, y=13, region_op=2)
    add('a halftone region of a part of the page', whole(under, body, 0x40), page)
    return out


def packed(rows):
    out = bytearray()
    for row in rows:
        for at in range(0, len(row), 8):
            byte = 0
            for k, v in enumerate(row[at:at + 8]):
                byte |= v << 7 - k
            out.append(byte)
    return bytes(out)


def main():
    lines = ['// Generated by scripts/gen-jbig2-vectors.py -- do not edit by hand.',
             '// JBIG2 data for the tests of std/jbig2, in base64. `want` has the size',
             '// of the page and the CRC-32 of its rows, or the error of the module.',
             '',
             'pub struct Case { name: string, data: string, want: string }',
             '',
             'pub function cases(): Case[] {',
             '  return [']
    for name, data, rows in cases():
        want = rows if isinstance(rows, str) else '%dx%d %d' % (len(rows[0]), len(rows), zlib.crc32(packed(rows)))
        lines.append('    Case { name: "%s", data: "%s", want: "%s" },' % (name, base64.b64encode(data).decode(), want))
    lines += ['  ];', '}', '']
    with open(OUT, 'w') as f:
        f.write('\n'.join(lines))


if __name__ == '__main__':
    main()
