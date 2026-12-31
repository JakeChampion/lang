#!/usr/bin/env python3
"""Write tests/stdlib/jxl_vectors.fern: JPEG XL files for the tests of
the decoder of std/jxl, and some pixels that each file must give.

Run:  python3 scripts/gen-jxl-vectors.py

The script needs `cjxl` and `djxl` of libjxl on the PATH, and Pillow for
the JPEG files. The file in the repository is from libjxl 0.7.0.

`cjxl` makes most of the files from a picture of the function `level`. It
has no option for splines, for the ways to mix layers and patches, for
spot colors or for a turn. The class `File` writes those files bit by
bit. Its frames are lossless.

The pixels of a case are from `djxl`. A case has the pixels at `PLACES`
places, not all of them, to keep the file small. `most` is the largest
difference that the test permits. It is 1 for most files, because two
correct decoders can round a sample in different directions.

`djxl` does not change the colors of a picture to sRGB. For a picture with
other colors, the function `to_srgb` does that. It has the rule of
std/jxl/color for a picture with a high range of brightness.
"""
import base64
import heapq
import os
import struct
import subprocess
import tempfile

from PIL import Image

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'tests', 'stdlib', 'jxl_vectors.fern')
PLACES = 96


class Bits:
    """A list of bits, with the first bit in the lowest place of a byte."""

    def __init__(self):
        self.list = []

    def bits(self, v, n):
        self.list += [v >> i & 1 for i in range(n)]

    def choice(self, v, offsets, counts):
        for k in range(4):
            if offsets[k] <= v < offsets[k] + (1 << counts[k]):
                self.bits(k, 2)
                self.bits(v - offsets[k], counts[k])
                return
        raise ValueError(v)

    def long(self, v):
        """A number that is usually zero."""
        self.choice(v, [0, 1, 17, 0], [0, 4, 8, 0])

    def half(self, v):
        self.bits(struct.unpack('<H', struct.pack('<e', v))[0], 16)

    def bytes(self):
        self.list += [0] * (-len(self.list) % 8)
        return bytes(sum(self.list[i + k] << k for k in range(8)) for i in range(0, len(self.list), 8))


def lengths(counts, most):
    """The lengths of a prefix code of up to `most` bits."""
    while True:
        heap = [(n, k, [k]) for k, n in enumerate(counts) if n]
        size = [0] * len(counts)
        heapq.heapify(heap)
        while len(heap) > 1:
            a, b = heapq.heappop(heap), heapq.heappop(heap)
            for k in a[2] + b[2]:
                size[k] += 1
            heapq.heappush(heap, (a[0] + b[0], a[1], a[2] + b[2]))
        if max(size) <= most:
            return size
        counts = [(n + 1) // 2 if n else 0 for n in counts]


def codes(size):
    """The code of each symbol, with its first bit in the lowest place."""
    out, code = {}, 0
    for n in range(1, 16):
        for k, s in enumerate(size):
            if s == n:
                out[k] = (int(format(code, '0%db' % n)[::-1], 2), n)
                code += 1
        code <<= 1
    return out


class Numbers:
    """A stream of numbers with one prefix code for all the contexts."""

    def __init__(self, contexts):
        self.contexts = contexts
        self.list = []

    def put(self, *values):
        self.list += values

    def put_signed(self, *values):
        self.list += [2 * v if v >= 0 else -2 * v - 1 for v in values]

    def write_code(self, w):
        w.bits(0, 1)                       # no copies
        if self.contexts > 1:
            w.bits(1, 1)
            w.bits(0, 2)
        w.bits(1, 1)                       # a prefix code
        w.bits(15, 4)                      # a token is a number
        most = max(self.list)
        if most == 0:
            w.bits(0, 1)
            self.table = {0: (0, 0)}
            return
        w.bits(1, 1)
        n = most.bit_length() - 1
        w.bits(n, 4)
        w.bits(most - (1 << n), n)
        counts = [self.list.count(k) for k in range(most + 1)]
        if sum(1 for n in counts if n) == 1:
            counts[0] = 1                  # a code has two symbols or more
        size = lengths(counts, 15)
        self.table = codes(size)
        self.write_lengths(w, size)

    def write_lengths(self, w, size):
        tokens, i = [], 0
        while i < len(size):
            run = 0
            while i + run < len(size) and size[i + run] == 0 and run < 10:
                run += 1
            if run >= 3:
                tokens.append((17, run - 3))
                i += run
                if i < len(size) and size[i] == 0:
                    tokens.append((0, 0))  # two runs in sequence have a different meaning
                    i += 1
            else:
                tokens.append((size[i], 0))
                i += 1
        counts = [sum(1 for t in tokens if t[0] == k) for k in range(18)]
        small = lengths(counts, 5)
        one = sum(1 for n in counts if n) == 1
        w.bits(0, 2)
        left = 32
        for k in [1, 2, 3, 4, 0, 5, 17, 6, 16, 7, 8, 9, 10, 11, 12, 13, 14, 15]:
            n = 1 if one and counts[k] else small[k]
            w.bits(*[(0, 2), (7, 4), (3, 3), (2, 2), (1, 2), (15, 4)][n])
            left -= 32 >> n if n else 0
            if left == 0:
                break
        table = codes(small)
        for t, extra in tokens:
            if not one:
                w.bits(*table[t])
            if t == 17:
                w.bits(extra, 3)

    def write(self, w):
        for v in self.list:
            w.bits(*self.table[v])


def stream(w, numbers):
    numbers.write_code(w)
    numbers.write(w)


class File:
    """A file with lossless frames. An extra channel is a tuple: ('alpha',),
    ('premultiplied',), ('depth',) or ('spot', color)."""

    def __init__(self, w, h, xyb=False, extras=(), turn=1):
        self.extras, self.xyb = extras, xyb
        b = Bits()
        b.bits(0xAFF, 16)
        b.bits(1, 1)
        b.bits(h // 8 - 1, 5)
        b.bits(0, 3)
        b.bits(w // 8 - 1, 5)
        b.bits(0, 1)
        b.bits(1 if turn > 1 else 0, 1)
        if turn > 1:
            b.bits(turn - 1, 3)
            b.bits(0, 3)                   # no other size, preview or animation
        b.bits(0, 3)                       # integers of 8 bits
        b.bits(1, 1)
        b.choice(len(extras), [0, 1, 2, 1], [0, 0, 4, 12])
        for e in extras:
            self.extra(b, e)
        b.bits(1 if xyb else 0, 1)
        b.bits(1, 1)                       # sRGB
        if turn > 1:
            b.bits(1, 1)                   # the usual brightness
        b.long(0)
        b.bits(1, 1)
        self.data = b.bytes()

    def extra(self, b, e):
        if e[0] == 'alpha':
            b.bits(1, 1)
            return
        b.bits(0, 1)
        b.choice({'premultiplied': 0, 'depth': 1, 'spot': 2}[e[0]], [0, 1, 2, 18], [0, 0, 4, 6])
        b.bits(0, 7)                       # 8 bits, all samples, no name
        if e[0] == 'premultiplied':
            b.bits(1, 1)
        if e[0] == 'spot':
            for v in e[1]:
                b.half(v)

    def frame(self, planes, hidden=False, over=None, place=None, blends=None, last=True, slot=0, up=0):
        """Add a frame. `over` is a tuple of the flag and the stream of the
        splines or the patches. A blend is a tuple: the mode, the plane of
        the alpha, the limit, and the frame below. `up` is the binary logarithm
        of the enlargement."""
        n = len(self.extras)
        b = Bits()
        b.bits(0, 1)
        b.bits(2 if hidden else 0, 2)
        b.bits(1, 1)                       # integers
        b.long(over[0] if over else 0)
        if not self.xyb:
            b.bits(0, 1)
        for _ in range(n + 1):
            b.bits(up, 2)
        b.bits(1, 2)
        if not hidden:
            b.bits(0, 2)                   # one pass
        b.bits(1 if place else 0, 1)
        if place:
            x, y, w, h = place
            sides = [w, h] if hidden else [2 * v if v >= 0 else -2 * v - 1 for v in (x, y)] + [w, h]
            for v in sides:
                b.choice(v, [0, 256, 2304, 18688], [8, 11, 14, 30])
        if hidden:
            b.bits(slot, 2)
            b.bits(1, 1)
        else:
            self.blends(b, blends or [(0, 0, 0, 0)] * (n + 1), place)
            b.bits(1 if last else 0, 1)
            if not last:
                b.bits(slot, 2)
                if not place and not blends:
                    b.bits(0, 1)
        b.bits(0, 2)                       # no name
        b.bits(0, 6)                       # no filters
        b.bits(0, 2)
        body = self.section(planes, over)
        b.bits(0, 1)
        b.bytes()
        b.choice(len(body), [0, 1024, 17408, 4211712], [10, 14, 22, 30])
        self.data += b.bytes() + body

    def blends(self, b, blends, place):
        for mode, alpha, clamp, below in blends:
            b.choice(mode, [0, 1, 2, 3], [0, 0, 0, 2])
            mixed = self.extras and mode in (2, 3)
            if mixed:
                b.choice(alpha, [0, 1, 2, 3], [0, 0, 0, 3])
            if mixed or mode == 4:
                b.bits(clamp, 1)
            if mode != 0 or place:
                b.bits(below, 2)

    def section(self, planes, over):
        b = Bits()
        if over:
            stream(b, over[1])
        b.bits(3, 2)                       # the usual numbers, and a tree
        tree = Numbers(6)
        tree.put(0, 1, 0, 0, 0)            # each sample is relative to the one before it
        stream(b, tree)
        samples = Numbers(1)
        for p in planes:
            for y, row in enumerate(p):
                for x, v in enumerate(row):
                    samples.put_signed(v - (row[x - 1] if x else p[y - 1][0] if y else 0))
        samples.write_code(b)
        b.bits(3, 4)
        samples.write(b)
        return b.bytes()


def splines(lines, fine=0):
    """The stream of splines. A line is a tuple: the points, the numbers of
    the three colors, and the numbers of the width."""
    s = Numbers(6)
    s.put(len(lines) - 1)
    s.put(*lines[0][0][0])
    for a, b in zip(lines, lines[1:]):
        s.put_signed(b[0][0][0] - a[0][0][0], b[0][0][1] - a[0][0][1])
    s.put_signed(fine)
    for points, colors, width in lines:
        s.put(len(points) - 1)
        dx = dy = 0
        for a, b in zip(points, points[1:]):
            s.put_signed(b[0] - a[0] - dx, b[1] - a[1] - dy)
            dx, dy = b[0] - a[0], b[1] - a[1]
        for c in colors + [width]:
            s.put_signed(*c + [0] * (32 - len(c)))
    return (16, s)


def patches(slot, rect, places, modes, extras):
    """The stream of one patch: the part `rect` of the frame `slot`. A mode is
    a tuple: the mode, the plane of the alpha, and the limit."""
    s = Numbers(10)
    x, y, w, h = rect
    s.put(1, slot, x, y, w - 1, h - 1, len(places) - 1)
    old = None
    for p in places:
        if old:
            s.put_signed(p[0] - old[0], p[1] - old[1])
        else:
            s.put(*p)
        old = p
        for mode, alpha, clamp in modes:
            s.put(mode)
            if mode >= 4 and extras > 1:
                s.put(alpha)
            if mode >= 3:
                s.put(clamp)
    return (2, s)


def level(x, y, k):
    """The sample of the picture at the column x and the row y of the plane k."""
    if (x // 24 + y // 16) % 5 == 4:
        return (x * 7 + y * 13 + k * 31 + (x * y >> 2)) * 2654435761 >> 7 & 255
    if (x // 24 + y // 16) % 5 == 1:
        return 230 if (x + 2 * y) % 24 < 9 else 40 + 30 * k
    return (x * (3 - k) + y * (1 + k) + 60 * k) % 300 * 255 // 300


def picture(w, h, k=0):
    return [[[level(x, y, k + c) for x in range(w)] for y in range(h)] for c in range(3)]


def smooth(w, h, k=0):
    f = [lambda x, y: x * 4 + y, lambda x, y: 250 - x - y * 4, lambda x, y: 90 + 2 * x]
    return [[[max(0, min(255, f[(c + k) % 3](x, y))) for x in range(w)] for y in range(h)] for c in range(3)]


def alpha(w, h, k=0):
    f = [lambda x, y: min(255, x * 8), lambda x, y: 255 * ((x + y) // 8 % 2), lambda x, y: 200 - y * 6]
    return [[f[k % 3](x, y) for x in range(w)] for y in range(h)]


def own_files():
    lines = [
        ([(6, 8), (20, 13), (33, 38), (14, 42), (52, 44)], [[4, -3, 2], [60, 20, -10, 5], [30, -20]], [4, 2, -1, 1]),
        ([(46, 6), (50, 20)], [[0], [-20, 9], [0]], [3]),
        ([(26, 26), (40, -14), (66, 26), (40, 58), (27, 27)], [[-8], [50], [20, 3]], [3]),
        ([(3, 46), (4, 46), (50, 3)], [[3, 1, 1, 1, 1, 1, 1, 1], [20] + [4, -4] * 15, [10]], [3] + [0] * 30 + [1]),
    ]
    xyb = [[[190] * 56 for _ in range(48)], [[4] * 56 for _ in range(48)], [[2] * 56 for _ in range(48)]]
    for name, some, fine in [('splines', lines, 0), ('splines with fine numbers', lines[:2], 12), ('splines with coarse numbers', lines[2:], -3)]:
        f = File(56, 48, xyb=True)
        f.frame(xyb, over=splines(some, fine))
        yield name, f.data, 3
    names = ['replace', 'add', 'blend', 'add with alpha', 'multiply']
    for m in range(5):
        for extras in [(), (('alpha',),), (('premultiplied',),), (('alpha',), ('depth',), ('alpha',))]:
            if m == 0 and len(extras) == 1 or m in (1, 4) and extras == (('premultiplied',),):
                continue
            n = len(extras)
            a = 2 if n == 3 else 0
            f = File(32, 24, extras=extras)
            f.frame(smooth(32, 24) + [alpha(32, 24, i) for i in range(n)], last=False, slot=1)
            ways = [(m, a, n & 1, 1)] + [((m + i) % 5, a, 1, 1) for i in range(n)]
            f.frame(smooth(20, 24, 1) + [alpha(20, 24, 1 + i) for i in range(n)], place=(9, -5, 20, 24), blends=ways, last=False, slot=2)
            ways = [w[:3] + (2,) for w in ways]
            f.frame(smooth(18, 30, 2) + [alpha(18, 30, 2 + i) for i in range(n)], place=(-3, -4, 18, 30), blends=ways)
            yield 'layers: %s, %s' % (names[m], ' and '.join(e[0] for e in extras) or 'no alpha'), f.data, 1
    names = ['nothing', 'replace', 'add', 'multiply', 'blend above', 'blend below', 'add with alpha above', 'add with alpha below']
    for m in range(8):
        for extras in [(), (('alpha',), ('alpha',))] if m != 6 else [(('premultiplied',),)]:
            n = len(extras)
            f = File(32, 24, extras=extras)
            f.frame(smooth(16, 12, 1) + [alpha(16, 12, i + 1) for i in range(n)], hidden=True, place=(0, 0, 16, 12), slot=3)
            ways = [(m, n // 2, 1)] + [((m + 3 * i + 1) % 8, 0, 0) for i in range(n)]
            f.frame(smooth(32, 24) + [alpha(32, 24, i) for i in range(n)], over=patches(3, (2, 1, 12, 9), [(3, 4), (18, 12), (10, 8)], ways, n))
            yield 'patches: %s, %s' % (names[m], ' and '.join(e[0] for e in extras) or 'no alpha'), f.data, 1
    f = File(32, 24, extras=(('spot', (0.1, 0.25, 1.0, 1.0)), ('alpha',), ('spot', (0.1, 0.95, 0.2, 0.5))))
    f.frame(smooth(32, 24) + [alpha(32, 24, k) for k in (0, 2, 1)])
    yield 'spot colors', f.data, 1
    f = File(64, 48, extras=(('alpha',),))
    f.frame(smooth(32, 24) + [alpha(32, 24)], up=1)
    yield 'enlarged by 2', f.data, 1
    for turn in range(2, 9):
        f = File(32, 24, turn=turn)
        f.frame(smooth(32, 24))
        yield 'turn %d' % turn, f.data, 1


def run(*command):
    subprocess.run(command, check=True, capture_output=True)


def tool_files(d):
    rgb = Image.new('RGB', (72, 56))
    rgb.putdata([tuple(level(x, y, c) for c in range(3)) for y in range(56) for x in range(72)])
    wide = Image.new('RGB', (300, 24))
    wide.putdata([((x + y) // 2 % 256, x * 3 // 4, 255 - x * 2 // 3) for y in range(24) for x in range(300)])
    clear = rgb.copy()
    clear.putalpha(Image.frombytes('L', rgb.size, bytes(min(255, x * 4 + y) for y in range(56) for x in range(72))))
    few = rgb.quantize(12).convert('RGB')
    deep = b'P6\n40 30\n65535\n' + b''.join(struct.pack('>3H', x * 1600, y * 2100 + x, x * y * 50) for y in range(30) for x in range(40))
    text = Image.new('RGB', (160, 96), (250, 250, 240))
    for i in range(60):
        x, y = i % 12 * 13 + 4, i // 12 * 18 + 6
        for k in range(8):
            text.putpixel((x + (k * (i % 3 + 1)) % 7, y + k), (10, 10, 30))
            text.putpixel((x + k, y + (3 + i % 3) % 8), (10, 10, 30))
    for name, image in [('rgb', rgb), ('wide', wide), ('clear', clear), ('gray', rgb.convert('L')), ('few', few), ('text', text)]:
        image.save(os.path.join(d, name + '.png'))
    with open(os.path.join(d, 'deep.ppm'), 'wb') as f:
        f.write(deep)
    for name, sub in [('444', 0), ('422', 1), ('420', 2)]:
        rgb.save(os.path.join(d, name + '.jpg'), quality=85, subsampling=sub)
    rgb.convert('L').save(os.path.join(d, 'one.jpg'), quality=85)
    rgb.save(os.path.join(d, 'progressive.jpg'), quality=85, progressive=True)
    cases = [('lossless, effort %d' % e, 'rgb.png', ['-d', '0', '-e', str(e)], 0) for e in (1, 2, 3, 4, 7, 9)] + [
        ('lossless with alpha', 'clear.png', ['-d', '0', '-e', '7'], 0),
        ('lossless gray', 'gray.png', ['-d', '0', '-e', '7'], 0),
        ('lossless with few colors', 'few.png', ['-d', '0', '-e', '7'], 0),
        ('lossless with 16 bits', 'deep.ppm', ['-d', '0', '-e', '5'], 1),
        ('lossless with two groups', 'wide.png', ['-d', '0', '-e', '3', '-g', '0'], 0),
        ('lossless in steps', 'rgb.png', ['-d', '0', '-e', '5', '-R', '1'], 0),
        ('lossless in a container', 'few.png', ['-d', '0', '-e', '7', '--container=1'], 0),
        ('integers with loss', 'rgb.png', ['-d', '3', '-m', '1'], 1),
        ('blocks at distance 1', 'rgb.png', ['-d', '1'], 1),
        ('blocks at distance 3', 'rgb.png', ['-d', '3', '-e', '9'], 1),
        ('blocks with no filters', 'rgb.png', ['-d', '1', '--gaborish=0', '--epf=0'], 1),
        ('blocks with all filters', 'rgb.png', ['-d', '2', '--gaborish=1', '--epf=3'], 1),
        ('large blocks', 'wide.png', ['-d', '4'], 1),
        ('blocks with alpha', 'clear.png', ['-d', '2'], 1),
        ('gray blocks', 'gray.png', ['-d', '2'], 1),
        ('blocks in passes', 'rgb.png', ['-d', '2', '-p', '--progressive_dc=1', '--qprogressive_ac'], 1),
        ('noise', 'rgb.png', ['-d', '2', '--photon_noise=ISO12800'], 1),
        ('text as patches', 'text.png', ['-d', '1', '-e', '8', '--patches=1'], 1),
        ('enlarged by 4', 'clear.png', ['-d', '2', '--resampling=4', '--ec_resampling=8'], 1),
        ('enlarged by 8', 'rgb.png', ['-d', '2', '--resampling=8'], 1),
    ] + [('a JPEG file: ' + n, n + '.jpg', [], 1) for n in ('444', '422', '420', 'one', 'progressive')]
    for name, source, options, most in cases:
        out = os.path.join(d, 'out.jxl')
        run('cjxl', os.path.join(d, source), out, *options)
        with open(out, 'rb') as f:
            yield name, f.read(), most


def reference(d, data):
    """The size and the pixels of the file, with 4 bytes a pixel."""
    path = os.path.join(d, 'in.jxl')
    with open(path, 'wb') as f:
        f.write(data)
    out = os.path.join(d, 'out.png')
    run('djxl', path, out)
    image = Image.open(out)
    if image.mode.startswith('I'):
        raise ValueError('a gray picture of 16 bits')
    if image.mode == 'RGB' or image.mode == 'L' or image.mode.endswith('A'):
        return image.size, image.convert('RGBA').tobytes()
    raise ValueError(image.mode)


def curve(name, v):
    """The light of a sample. White of a usual picture is 1."""
    if name == 'SRG':
        return v / 12.92 if v <= 0.04045 else ((v + 0.055) / 1.055) ** 2.4
    if name == '709':
        return v / 4.5 if v < 0.081243 else ((v + 0.0992968) / 1.0992968) ** (1 / 0.45)
    if name == 'PeQ':
        e = v ** (32 / 2523)
        return (max(e - 0.8359375, 0) / (18.8515625 - 18.6875 * e)) ** (16384 / 2610) * 10000 / 203
    return v ** (1 / float(name[1:]))


def product(a, b):
    return [[sum(a[i][k] * b[k][j] for k in range(3)) for j in range(len(b[0]))] for i in range(3)]


def inverse(m):
    c = [[m[(j + 1) % 3][(i + 1) % 3] * m[(j + 2) % 3][(i + 2) % 3] - m[(j + 1) % 3][(i + 2) % 3] * m[(j + 2) % 3][(i + 1) % 3] for j in range(3)] for i in range(3)]
    d = sum(m[0][k] * c[k][0] for k in range(3))
    return [[v / d for v in row] for row in c]


def to_xyz(points):
    """The matrix to XYZ for the places of red, green and blue, with the
    white of sRGB."""
    m = [[x / y for x, y in points], [1, 1, 1], [(1 - x - y) / y for x, y in points]]
    white = [[0.3127 / 0.329], [1], [(1 - 0.3127 - 0.329) / 0.329]]
    by = product(inverse(m), white)
    return [[m[i][k] * by[k][0] for k in range(3)] for i in range(3)]


SPACES = {
    'SRG': [(0.64, 0.33), (0.3, 0.6), (0.15, 0.06)],
    'DCI': [(0.68, 0.32), (0.265, 0.69), (0.15, 0.06)],
    '202': [(0.708, 0.292), (0.17, 0.797), (0.131, 0.046)],
}


def to_srgb(pixels, most, space):
    """The pixels in sRGB with 8 bits. `space` has the names of cjxl for the
    primaries and the curve."""
    points, name = space
    m = product(inverse(to_xyz(SPACES['SRG'])), to_xyz(SPACES[points]))
    out = []
    for i in range(0, len(pixels), 3):
        c = [v[0] for v in product(m, [[curve(name, v / most)] for v in pixels[i:i + 3]])]
        top = max(c)
        if name == 'PeQ' and top > 0.6:
            x, end = (top - 0.6) / 0.4, (10000 / 203 - 0.6) / 0.4
            c = [v * (0.6 + 0.4 * x * (1 + x / end ** 2) / (1 + x)) / top for v in c]
        c = [min(max(v, 0), 1) for v in c]
        out += [round(255 * (12.92 * v if v <= 0.0031308 else 1.055 * v ** (1 / 2.4) - 0.055)) for v in c] + [255]
    return bytes(out)


def color_files(d):
    """Pictures in other color spaces, with their pixels in sRGB."""
    for name, space, options in [
        ('the colors of Display P3', 'RGB_D65_DCI_Rel_SRG', ['-d', '0']),
        ('the curve of BT.709', 'RGB_D65_SRG_Rel_709', ['-d', '0']),
        ('a power as the curve', 'RGB_D65_SRG_Rel_g0.5', ['-d', '0']),
        ('a high range', 'RGB_D65_202_Rel_PeQ', ['-d', '0']),
    ]:
        parts = space.split('_')
        source = os.path.join(d, 'in.ppm')
        most = 65535 if parts[4] == 'PeQ' else 255
        pixels = [v * most // 255 for px in zip(*[sum(p, []) for p in smooth(40, 32)]) for v in px]
        with open(source, 'wb') as f:
            f.write(b'P6\n40 32\n%d\n' % most + (struct.pack('>%dH' % len(pixels), *pixels) if most > 255 else bytes(pixels)))
        out = os.path.join(d, 'out.jxl')
        run('cjxl', source, out, '-e', '7', '-x', 'color_space=' + space, *options)
        with open(out, 'rb') as f:
            yield name, f.read(), 1, (40, 32), to_srgb(pixels, most, (parts[2], parts[4]))


def places(count):
    """The places of the pixels of a case. The test has the same rule."""
    return [(i * 7919 + i * i * 31) % count for i in range(PLACES)]


def line(name, data, most, size, pixels):
    w, h = size
    some = b''.join(pixels[4 * k:4 * k + 4] for k in places(w * h))
    return '    Case { name: "%s", data: "%s", width: %d, height: %d, pixels: "%s", most: %d },' % (
        name, base64.b64encode(data).decode(), w, h, base64.b64encode(some).decode(), most)


def main():
    lines = ['// Generated by scripts/gen-jxl-vectors.py -- do not edit by hand.',
             '// JPEG XL files for the tests of the decoder of std/jxl, in base64.',
             '// `pixels` has the pixels that libjxl gives at %d places, with 4 bytes' % PLACES,
             '// each. `most` is the largest difference that a test permits.',
             '',
             'pub struct Case { name: string, data: string, width: i32, height: i32, pixels: string, most: i32 }',
             '',
             'pub function cases(): Case[] {',
             '  [']
    with tempfile.TemporaryDirectory() as d:
        for name, data, most in [*tool_files(d), *own_files()]:
            lines.append(line(name, data, most, *reference(d, data)))
        lines += [line(*c) for c in color_files(d)]
    lines += ['  ]', '}', '']
    with open(OUT, 'w') as f:
        f.write('\n'.join(lines))


if __name__ == '__main__':
    main()
