#!/usr/bin/env python3
"""Write tests/stdlib/jpeg2000_vectors.fern: JPEG 2000 data for the
tests of std/jpeg2000, and what each image must give.

Run:  python3 scripts/gen-jpeg2000-vectors.py

The script needs `opj_compress` and `opj_decompress` of OpenJPEG on the
PATH. The file in the repository is from OpenJPEG 2.5.0.

Each picture is from the function `level`, and the test file has the
same function. `opj_compress` makes the codestream from the samples of
the picture, with three levels of the transform unless the case gives
a different count. The script removes the comment that the encoder
adds.

A case with the 5/3 transform has the CRC-32 of its samples. For the
whole image, those are the samples of the picture, and the script
makes sure that `opj_decompress` gives them also. For an image without
its last levels, they are the samples that `opj_decompress` gives. So
are those of a case with a change of the progression order, because
the encoder does not write all the packets of such an image.

`opj_decompress` changes the samples of a component that has fewer
samples than the image, and it does not give the picture for a region
of interest with the bypass. Those cases have the samples of the
picture, and no such check.

A case with the 9/7 transform has two limits: the largest error of a
sample against the picture, and the sum of the errors. The limits are
the errors of `opj_decompress`, plus a small tolerance, because two
correct decoders can round a sample in different directions.

A JP2 file is a codestream in boxes that the script writes. A case of
a file has the CRC-32 of the 8-bit pixels and of the opacity, which
the script knows from the picture and from the boxes.
"""
import base64
import glob
import os
import re
import struct
import subprocess
import tempfile
import zlib

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'tests', 'stdlib', 'jpeg2000_vectors.fern')
W, H = 36, 28


def level(x, y, k, bits, signed):
    """The sample of the picture at the column x and the row y of the
    component k."""
    mask = (1 << bits) - 1
    noise = (x * 7 + y * 13 + k * 31 + (x * y >> 2)) * 2654435761 >> 7 & mask
    smooth = (x * 3 + y * 5 + k * 11) << max(bits - 8, 0) & mask
    v = noise if (x // 11 + y // 6) % 4 == 0 else smooth
    return v - (1 << bits - 1) if signed else v


def picture(w, h, parts, bits=8, signed=False, subs=None):
    planes = []
    for k in range(parts):
        dx, dy = subs[k] if subs else (1, 1)
        planes.append([level(x, y, k, bits, signed) for y in range(-(-h // dy)) for x in range(-(-w // dx))])
    return planes


def without_comment(data):
    at = data.index(b'\xff\x64')
    return data[:at] + data[at + 2 + int.from_bytes(data[at + 2:at + 4], 'big'):]


def encoded(planes, w, h, bits, signed, subs, args):
    with tempfile.TemporaryDirectory() as d:
        code = ('>h' if signed else '>H') if bits > 8 else ('b' if signed else 'B')
        with open(os.path.join(d, 'in.raw'), 'wb') as f:
            for p in planes:
                f.write(b''.join(struct.pack(code, v) for v in p))
        spec = '%d,%d,%d,%d,%s' % (w, h, len(planes), bits, 's' if signed else 'u')
        if subs:
            spec += '@' + ':'.join('%dx%d' % s for s in subs)
        out = os.path.join(d, 'out.j2k')
        if '-n' not in args:
            args = (*args, '-n', '4')
        subprocess.run(['opj_compress', '-i', os.path.join(d, 'in.raw'), '-o', out, '-F', spec, *args], capture_output=True, check=True)
        return without_comment(open(out, 'rb').read())


def pgx(path):
    data = open(path, 'rb').read()
    m = re.match(rb'PG\s+(ML|LM)\s*([+-]?)\s*(\d+)\s+(\d+)\s+(\d+)\n', data)
    bits, w, h = int(m.group(3)), int(m.group(4)), int(m.group(5))
    size = 1 if bits <= 8 else 2
    code = ('b' if m.group(2) == b'-' else 'B') if size == 1 else ('h' if m.group(2) == b'-' else 'H')
    order = '>' if m.group(1) == b'ML' else '<'
    return w, h, list(struct.unpack('%s%d%s' % (order, w * h, code), data[m.end():m.end() + w * h * size]))


def reference(data, reduce):
    """The planes that opj_decompress gives for a codestream."""
    with tempfile.TemporaryDirectory() as d:
        open(os.path.join(d, 'in.j2k'), 'wb').write(data)
        subprocess.run(['opj_decompress', '-i', os.path.join(d, 'in.j2k'), '-o', os.path.join(d, 'out.pgx'), '-r', str(reduce)], capture_output=True, check=True)
        names = glob.glob(os.path.join(d, 'out*.pgx'))
        names.sort(key=lambda n: int(re.search(r'_(\d+)\.pgx$', n).group(1)) if re.search(r'_(\d+)\.pgx$', n) else 0)
        return [pgx(n) for n in names]


def crc(planes):
    return zlib.crc32(b''.join(struct.pack('>H', v & 0xffff) for p in planes for v in p))


def exact(name, parts, *args, w=W, h=H, bits=8, signed=False, subs=None, reduce=0, whole=True, checked=True):
    planes = picture(w, h, parts, bits, signed, subs)
    data = encoded(planes, w, h, bits, signed, subs, args)
    if not subs and checked:
        got = reference(data, reduce)
        if reduce == 0 and whole:
            assert [p for _, _, p in got] == planes, name
        planes = [p for _, _, p in got]
        w, h = got[0][0], got[0][1]
    return Case(name, data, reduce, bits, signed, '%dx%d %d %d' % (w, h, parts, crc(planes)), 0, 0)


def lossy(name, parts, *args, bits=8):
    planes = picture(W, H, parts, bits)
    data = encoded(planes, W, H, bits, False, None, ('-I',) + args)
    errors = [abs(a - b) for (_, _, got), p in zip(reference(data, 0), planes) for a, b in zip(got, p)]
    count = len(errors)
    return Case(name, data, 0, bits, False, '%dx%d %d' % (W, H, parts), max(errors) + 2, sum(errors) + count // 8 + 8)


class Case:
    def __init__(self, name, data, reduce, bits, signed, want, most, total):
        self.name, self.data, self.reduce, self.bits, self.signed = name, data, reduce, bits, signed
        self.want, self.most, self.total = want, most, total

    def line(self):
        return '    Case { name: "%s", data: "%s", reduce: %d, bits: %d, signed: %s, want: "%s", most: %d, total: %d },' % (
            self.name, base64.b64encode(self.data).decode(), self.reduce, self.bits, 'true' if self.signed else 'false', self.want, self.most, self.total)


def streams():
    half = [(1, 1), (2, 2), (2, 2)]
    wide = [(1, 1), (2, 1), (2, 1)]
    small = ('-c', '[16,16],[8,8]', '-b', '8,8', '-n', '3')
    out = [
        exact('one component', 1),
        exact('three components with the colour transform', 3),
        exact('three components with no colour transform', 3, '-mct', '0'),
        exact('four components', 4),
        exact('five components', 5, '-mct', '0'),
        exact('no levels', 1, '-n', '1'),
        exact('one level', 3, '-n', '2'),
        exact('six levels', 1, '-n', '7', w=70, h=66),
        exact('one pixel', 3, '-n', '1', w=1, h=1),
        exact('one row', 1, '-n', '1', w=37, h=1),
        exact('one column', 1, '-n', '1', w=1, h=37),
        exact('tiles', 3, '-t', '16,12', '-n', '3'),
        exact('an image that does not start at the origin', 3, '-d', '13,7', '-n', '4'),
        exact('tiles that do not start at the origin', 3, '-d', '13,7', '-T', '3,5', '-t', '17,13', '-n', '3', '-p', 'RPCL'),
        exact('precincts', 1, '-c', '[16,16],[8,8],[4,4]', '-n', '4'),
        exact('precincts of different shapes', 3, '-c', '[32,8],[8,32],[4,16]', '-b', '8,4', '-n', '4', '-p', 'PCRL'),
        exact('code-blocks of 4 by 4', 1, '-b', '4,4', '-n', '3'),
        exact('wide code-blocks', 1, '-b', '1024,4', '-n', '2'),
        exact('tall code-blocks', 1, '-b', '4,1024', '-n', '2'),
        exact('three layers', 3, '-r', '6,3,1'),
        exact('the order LRCP', 3, '-p', 'LRCP', '-r', '4,1', *small),
        exact('the order RLCP', 3, '-p', 'RLCP', '-r', '4,1', *small),
        exact('the order RPCL', 3, '-p', 'RPCL', '-r', '4,1', *small),
        exact('the order PCRL', 3, '-p', 'PCRL', '-r', '4,1', *small),
        exact('the order CPRL', 3, '-p', 'CPRL', '-r', '4,1', *small),
        exact('a change of the progression order', 3, '-n', '4', '-r', '4,2,1', '-POC', 'T1=0,0,1,3,3,CPRL/T1=0,0,3,4,3,LRCP', whole=False),
        exact('changes of the progression order in tiles', 3, '-n', '3', '-t', '20,16', '-r', '4,1', '-POC', 'T1=0,0,1,2,3,RPCL/T1=0,0,2,3,3,PCRL/T2=0,0,2,3,1,RLCP/T2=0,1,2,3,3,LRCP', whole=False),
        exact('markers in the packets', 3, '-SOP', '-EPH', '-r', '3,1'),
        exact('tile-parts by level', 3, '-TP', 'R', '-t', '20,16'),
        exact('tile-parts by layer', 3, '-TP', 'L', '-r', '4,2,1'),
        exact('the bypass', 1, '-M', '1'),
        exact('the bypass with layers', 3, '-M', '1', '-r', '8,4,2,1'),
        exact('a reset of the contexts', 1, '-M', '2'),
        exact('a termination on each pass', 1, '-M', '4'),
        exact('a termination on each pass with layers', 3, '-M', '4', '-r', '6,3,1'),
        exact('the vertical causal context', 1, '-M', '8'),
        exact('the predictable termination', 1, '-M', '16'),
        exact('the segmentation symbols', 1, '-M', '32'),
        exact('all the mode switches', 3, '-M', '63'),
        exact('all the mode switches with layers', 3, '-M', '63', '-r', '6,3,1'),
        exact('a region of interest', 1, '-ROI', 'c=0,U=5'),
        exact('a region of interest with the bypass', 1, '-ROI', 'c=0,U=6', '-M', '1', checked=False),
        exact('a region of interest in one component', 3, '-ROI', 'c=1,U=9', '-mct', '0'),
        exact('16 bits', 1, bits=16),
        exact('16 bits with the colour transform', 3, bits=16),
        exact('12 bits', 3, '-n', '4', bits=12),
        exact('samples with a sign', 1, signed=True),
        exact('12 bits with a sign', 3, bits=12, signed=True),
        exact('2 bits', 1, bits=2),
        exact('1 bit', 1, bits=1),
        exact('components with one half of the samples each way', 3, '-n', '3', subs=half),
        exact('components with one half of the samples across', 3, '-n', '3', subs=wide),
        exact('fewer samples and tiles', 3, '-n', '2', '-t', '16,16', subs=half),
        exact('fewer samples and the order RPCL', 3, '-p', 'RPCL', *small, subs=half),
        exact('fewer samples and the order PCRL', 3, '-p', 'PCRL', *small, subs=half),
        exact('fewer samples and the order CPRL', 3, '-p', 'CPRL', *small, subs=half),
        exact('without the last level', 1, reduce=1),
        exact('without the last two levels', 3, reduce=2),
        exact('without the last three levels', 3, '-n', '5', reduce=3),
        exact('tiles without the last level', 3, '-t', '16,12', '-n', '3', reduce=1),
        exact('an image that is not at the origin, without the last level', 3, '-d', '13,7', '-n', '4', reduce=1),
        lossy('the 9/7 transform', 1),
        lossy('the 9/7 transform with the colour transform', 3),
        lossy('the 9/7 transform with tiles', 3, '-t', '16,12', '-n', '3'),
        lossy('the 9/7 transform with layers', 3, '-r', '20,10,5', '-p', 'RPCL', '-c', '[32,32]', '-b', '16,16'),
        lossy('the 9/7 transform with all the mode switches', 3, '-M', '63', '-r', '5'),
        lossy('the 9/7 transform with 16 bits', 3, bits=16),
        lossy('the 9/7 transform with a region of interest', 1, '-ROI', 'c=0,U=7', '-r', '3'),
    ]
    return out


def box(kind, body):
    return struct.pack('>I4s', 8 + len(body), kind) + body


def jp2(stream, parts, bits, boxes, colour=None, w=W, h=H):
    head = box(b'ihdr', struct.pack('>IIHBBBB', h, w, parts, bits - 1, 7, 0, 0))
    if colour is not None:
        head += box(b'colr', struct.pack('>BBBI', 1, 0, 0, colour))
    return box(b'jP  ', b'\r\n\x87\n') + box(b'ftyp', b'jp2 \0\0\0\0jp2 ') + box(b'jp2h', head + boxes) + box(b'jp2c', stream)


def cdef(*entries):
    return box(b'cdef', struct.pack('>H', len(entries)) + b''.join(struct.pack('>HHH', *e) for e in entries))


def byte_of(v, bits):
    most = (1 << bits) - 1
    return v >> bits - 8 if bits >= 8 else (v * 255 + most // 2) // most


def mixed(planes):
    return bytes(v for px in zip(*planes) for v in px)


def from_ycc(y, cb, cr):
    """Red, green and blue from sYCC, with the arithmetic of the module."""
    clamp = lambda v: max(0, min(255, v))
    cb, cr = cb - 128, cr - 128
    return clamp(y + (91881 * cr + 32768 >> 16)), clamp(y - (22554 * cb + 46802 * cr + 32768 >> 16)), clamp(y + (116130 * cb + 32768 >> 16))


def stretched(plane, pw, ph):
    """A plane of pw by ph samples at the size of the image."""
    return [plane[(y * ph // H) * pw + x * pw // W] for y in range(H) for x in range(W)]


def file(name, data, channels, colour, opacity, planes, pixels):
    want = '%dx%d %d %s %d %d %d' % (W, H, channels, colour, opacity, planes, zlib.crc32(pixels))
    return Case(name, data, 0, 8, False, want, 0, 0)


def files():
    p = picture(W, H, 4)
    one = encoded(p[:1], W, H, 8, False, None, ())
    two = encoded(p[:2], W, H, 8, False, None, ())
    three = encoded(p[:3], W, H, 8, False, None, ('-mct', '0'))
    four = encoded(p, W, H, 8, False, None, ('-mct', '0'))
    deep = picture(W, H, 3, 16)
    nibble = picture(W, H, 1, 4)
    half = [(1, 1), (2, 2), (2, 2)]
    sub = picture(W, H, 3, 8, False, half)
    entries = [(255, 0, 0), (0, 200, 30), (10, 20, 250), (240, 240, 16)]
    index = [(x // 8 + y // 8) % 4 for y in range(H) for x in range(W)]
    indexed = encoded([index], W, H, 8, False, None, ())
    pclr = box(b'pclr', struct.pack('>HB', 4, 3) + bytes([7, 7, 7]) + bytes(v for e in entries for v in e))
    cmap = box(b'cmap', b''.join(struct.pack('>HBB', 0, 1, k) for k in range(3)))
    reverse = cdef((0, 0, 3), (1, 0, 2), (2, 0, 1))
    ycc = bytes(v for y, cb, cr in zip(p[0], stretched(sub[1], W // 2, H // 2), stretched(sub[2], W // 2, H // 2)) for v in from_ycc(y, cb, cr))
    return [
        file('red, green and blue', jp2(three, 3, 8, b'', 16), 3, 'rgb', -1, 3, mixed(p[:3])),
        file('gray', jp2(one, 1, 8, b'', 17), 1, 'gray', -1, 1, bytes(p[0])),
        file('opacity after the colours', jp2(four, 4, 8, cdef((0, 0, 1), (1, 0, 2), (2, 0, 3), (3, 1, 0)), 16), 3, 'rgb', 3, 4, mixed(p[:3]) + bytes(p[3])),
        file('opacity before the colours', jp2(four, 4, 8, cdef((0, 1, 0), (1, 0, 1), (2, 0, 2), (3, 0, 3)), 16), 3, 'rgb', 3, 4, mixed(p[1:4]) + bytes(p[0])),
        file('opacity that the colours have as a factor', jp2(two, 2, 8, cdef((0, 0, 1), (1, 2, 0)), 17), 1, 'gray', 1, 2, bytes(p[0]) + bytes(p[1])),
        file('the sYCC colour space', jp2(three, 3, 8, b'', 18), 3, 'ycc', -1, 3, bytes(v for px in zip(*p[:3]) for v in from_ycc(*px))),
        file('the sYCC colour space with fewer samples of the colour', jp2(encoded(sub, W, H, 8, False, half, ()), 3, 8, b'', 18), 3, 'ycc', -1, 3, ycc),
        file('a palette', jp2(indexed, 1, 8, pclr + cmap, 16), 3, 'rgb', -1, 3, bytes(v for i in index for v in entries[i])),
        file('a palette and channels in a different order', jp2(indexed, 1, 8, pclr + cmap + reverse, 16), 3, 'rgb', -1, 3, bytes(v for i in index for v in entries[i][::-1])),
        file('channels in a different order', jp2(three, 3, 8, reverse, 16), 3, 'rgb', -1, 3, mixed(p[2::-1])),
        file('a colour space with no name here', jp2(three, 3, 8, b'', 99), 3, 'unknown', -1, 3, mixed(p[:3])),
        file('no colour specification', jp2(three, 3, 8, b''), 3, 'unknown', -1, 3, mixed(p[:3])),
        file('cyan, magenta, yellow and black', jp2(four, 4, 8, b'', 12), 4, 'cmyk', -1, 4, mixed(p)),
        file('three channels as cyan, magenta, yellow and black', jp2(three, 3, 8, b'', 12), 1, 'cmyk', -1, 3, bytes(p[0])),
        file('16 bits in a file', jp2(encoded(deep, W, H, 16, False, None, ()), 3, 16, b'', 16), 3, 'rgb', -1, 3, bytes(byte_of(v, 16) for px in zip(*deep) for v in px)),
        file('4 bits in a file', jp2(encoded(nibble, W, H, 4, False, None, ()), 1, 4, b'', 17), 1, 'gray', -1, 1, bytes(byte_of(v, 4) for v in nibble[0])),
    ]


def main():
    lines = ['// Generated by scripts/gen-jpeg2000-vectors.py -- do not edit by hand.',
             '// JPEG 2000 data for the tests of std/jpeg2000, in base64. A sample of',
             '// the picture of a case has `bits` bits. The decoder does not keep the',
             '// last `reduce` levels. `want` has the size, the count of the planes',
             '// and the CRC-32 of the samples. A case with the 9/7 transform has no',
             '// CRC-32: `most` is the largest error of a sample that it permits, and',
             '// `total` is the largest sum of the errors.',
             '//',
             '// `want` of a file has the size, the count of the bytes of a pixel,',
             '// the colour space, the plane of the opacity, the count of the planes,',
             '// and the CRC-32 of the pixels and the opacity.',
             '',
             'pub struct Case { name: string, data: string, reduce: i32, bits: i32, signed: bool, want: string, most: i32, total: i32 }',
             '',
             'pub function cases(): Case[] {',
             '  return [']
    lines += [c.line() for c in streams()]
    lines += ['  ];', '}', '', 'pub function files(): Case[] {', '  return [']
    lines += [c.line() for c in files()]
    lines += ['  ];', '}', '']
    with open(OUT, 'w') as f:
        f.write('\n'.join(lines))


if __name__ == '__main__':
    main()
