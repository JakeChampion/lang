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
number to a symbol of no width, so that case has no such check.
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


def generic(enc, cx, rows, template, at=None, typical=False):
    """Encode the rows of a page as a generic region."""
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
            context = 0
            for bit, (dx, dy) in enumerate(around):
                context |= pixel(x + dx, y + dy) << bit
            enc.encode(cx[context], row[x])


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


def text_segment(number, page, width, height, instances, symbols, refers, strips=1, corner=1, transposed=False, op=0,
                 fill=0, offset=0, start=0, x=0, y=0, region_op=0, kind=6):
    """A text region segment. An instance is (s, t, id): `t` is the
    coordinate across the strips, and `s` is the coordinate along the
    strip. The instances are in the order of their strips. The first
    strip is at -`start` strips."""
    enc = Encoder()
    strip, first, next_s, row = contexts(512), contexts(512), contexts(512), contexts(512)
    length = id_length(len(symbols))
    ids = contexts(1 << length)
    integer(enc, strip, start)
    strip_t, first_s = -start * strips, 0
    k = 0
    while k < len(instances):
        t = instances[k][1] // strips * strips
        integer(enc, strip, (t - strip_t) // strips)
        strip_t = t
        cur_s = None
        while k < len(instances) and instances[k][1] // strips * strips == t:
            s, ti, sym = instances[k]
            if cur_s is None:
                integer(enc, first, s - first_s)
                first_s = s
            else:
                integer(enc, next_s, s - cur_s - offset)
            if strips > 1:
                integer(enc, row, ti - t)
            identifier(enc, ids, sym, length)
            cur_s = s + (len(symbols[sym]) if transposed else len(symbols[sym][0])) - 1
            k += 1
        integer(enc, next_s, None)
    flags = {1: 0, 2: 1, 4: 2, 8: 3}[strips] << 2 | corner << 4 | (64 if transposed else 0) | op << 7 | fill << 9 | (offset & 31) << 10
    head = region(width, height, x, y, region_op) + struct.pack('>HI', flags, len(instances))
    return segment(number, kind, page, head + enc.flush(), refers=refers)


def text_rows(width, height, instances, symbols, corner=1, transposed=False, op=0, fill=0):
    """The pixels of a text region."""
    rows = [[fill] * width for _ in range(height)]
    for s, t, sym in instances:
        bitmap = symbols[sym]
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
    return out + text_cases()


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
             '// of the page and the CRC-32 of its rows.',
             '',
             'pub struct Case { name: string, data: string, want: string }',
             '',
             'pub function cases(): Case[] {',
             '  return [']
    for name, data, rows in cases():
        want = '%dx%d %d' % (len(rows[0]), len(rows), zlib.crc32(packed(rows)))
        lines.append('    Case { name: "%s", data: "%s", want: "%s" },' % (name, base64.b64encode(data).decode(), want))
    lines += ['  ];', '}', '']
    with open(OUT, 'w') as f:
        f.write('\n'.join(lines))


if __name__ == '__main__':
    main()
