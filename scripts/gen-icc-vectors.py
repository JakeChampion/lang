#!/usr/bin/env python3
"""Write tests/stdlib/icc_vectors.fern: ICC profiles for the tests of
std/icc, and the sRGB colour that each profile gives for a set of
colours.

Run:  python3 scripts/gen-icc-vectors.py

The script needs Pillow with Little CMS (`PIL.ImageCms`). The file in
the repository is from Pillow 13.0.0 with Little CMS 2.19.

The script writes each profile itself, from primaries and curves that
it gives. No profile is from a different source.

The colours of a profile with three channels are the 216 colours with
the levels 0, 51, 102, 153, 204 and 255, and 40 more colours from a
fixed sequence. The colours of a gray profile are the 256 levels.

`want` of a case has the sRGB levels that exact arithmetic gives: the
curves, the matrix of the profile, the matrix from the connection
space to linear sRGB, and the sRGB curve. The script makes sure that
Little CMS gives each level within 2 of that. Little CMS uses
arithmetic of fixed precision, and it is less exact near black, so its
levels are not the reference.
"""
import base64
import io
import os
import struct

from PIL import Image, ImageCms

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, 'tests', 'stdlib', 'icc_vectors.fern')

D50 = (0.9642, 1.0, 0.8249)
D65_XY = (0.3127, 0.3290)
D50_XY = (0.3457, 0.3585)

BRADFORD = ((0.8951, 0.2664, -0.1614), (-0.7502, 1.7135, 0.0367), (0.0389, -0.0685, 1.0296))


def mul(a, b):
    return tuple(tuple(sum(a[i][k] * b[k][j] for k in range(3)) for j in range(3)) for i in range(3))


def apply(m, v):
    return tuple(sum(m[i][k] * v[k] for k in range(3)) for i in range(3))


def inverse(m):
    (a, b, c), (d, e, f), (g, h, i) = m
    det = a * (e * i - f * h) - b * (d * i - f * g) + c * (d * h - e * g)
    return (((e * i - f * h) / det, (c * h - b * i) / det, (b * f - c * e) / det),
            ((f * g - d * i) / det, (a * i - c * g) / det, (c * d - a * f) / det),
            ((d * h - e * g) / det, (b * g - a * h) / det, (a * e - b * d) / det))


def white_of(xy):
    return (xy[0] / xy[1], 1.0, (1 - xy[0] - xy[1]) / xy[1])


def adapted(white):
    """The Bradford matrix that changes a colour under `white` for D50."""
    src, dst = apply(BRADFORD, white), apply(BRADFORD, D50)
    scale = tuple(tuple((dst[i] / src[i]) if i == j else 0.0 for j in range(3)) for i in range(3))
    return mul(inverse(BRADFORD), mul(scale, BRADFORD))


def colorants(primaries, white_xy):
    """The D50 XYZ of the three primaries, as the columns of a matrix."""
    white = white_of(white_xy)
    cols = tuple(white_of(p) for p in primaries)
    m = tuple(tuple(cols[j][i] for j in range(3)) for i in range(3))
    s = apply(inverse(m), white)
    native = tuple(tuple(m[i][j] * s[j] for j in range(3)) for i in range(3))
    return mul(adapted(white), native)


def s15(x):
    return struct.pack('>i', int(round(x * 65536)))


def fixed(x):
    """The number that a profile keeps for `x`."""
    return int(round(x * 65536)) / 65536


def xyz(v):
    return b'XYZ \0\0\0\0' + b''.join(s15(x) for x in v)


def curv(values):
    return b'curv\0\0\0\0' + struct.pack('>I', len(values)) + b''.join(struct.pack('>H', v) for v in values)


def para(kind, params):
    return b'para\0\0\0\0' + struct.pack('>H', kind) + b'\0\0' + b''.join(s15(p) for p in params)


def mluc(text):
    data = text.encode('utf-16-be')
    return b'mluc\0\0\0\0' + struct.pack('>II', 1, 12) + b'enUS' + struct.pack('>II', len(data), 28) + data


def desc(text):
    data = text.encode('ascii') + b'\0'
    return b'desc\0\0\0\0' + struct.pack('>I', len(data)) + data + b'\0' * 78


def plain_text(text):
    return b'text\0\0\0\0' + text.encode('ascii') + b'\0'


def profile(version, space, tags, pcs=b'XYZ ', kind=b'mntr'):
    """The bytes of a profile with the tags `tags`: pairs of a signature
    and the data of the tag. Tags with equal data share it."""
    table, body, seen = b'', b'', {}
    start = 128 + 4 + 12 * len(tags)
    for sig, data in tags:
        if data not in seen:
            seen[data] = (start + len(body), len(data))
            body += data + b'\0' * (-len(data) % 4)
        table += sig + struct.pack('>II', *seen[data])
    size = start + len(body)
    head = struct.pack('>I4sI', size, b'\0\0\0\0', version) + kind + space + pcs
    head += struct.pack('>6H', 2026, 1, 1, 0, 0, 0) + b'acsp' + b'\0' * 4
    head += b'\0' * 24 + b''.join(s15(x) for x in D50) + b'\0' * 48
    assert len(head) == 128
    return head + struct.pack('>I', len(tags)) + table + body


def notes(version, name):
    if version >= 0x04000000:
        return [(b'desc', mluc(name)), (b'cprt', mluc('No copyright'))]
    return [(b'desc', desc(name)), (b'cprt', plain_text('No copyright'))]


def rgb_profile(name, primaries, white_xy, curves, version=0x04300000, more=()):
    m = colorants(primaries, white_xy)
    tags = notes(version, name) + [(b'wtpt', xyz(D50))]
    for k, sig in enumerate((b'rXYZ', b'gXYZ', b'bXYZ')):
        tags.append((sig, xyz(tuple(m[i][k] for i in range(3)))))
    for k, sig in enumerate((b'rTRC', b'gTRC', b'bTRC')):
        tags.append((sig, curves[k % len(curves)]))
    return profile(version, b'RGB ', tags + list(more))


def gray_profile(name, curve, version=0x04300000):
    tags = notes(version, name) + [(b'wtpt', xyz(D50)), (b'kTRC', curve)]
    return profile(version, b'GRAY', tags)


# The exact arithmetic of a profile.

def curve_at(data, x):
    kind = data[:4]
    if kind == b'curv':
        count = struct.unpack('>I', data[8:12])[0]
        values = struct.unpack('>%dH' % count, data[12:12 + 2 * count])
        if count == 0:
            return x
        if count == 1:
            return x ** (values[0] / 256)
        at = x * (count - 1)
        low = min(int(at), count - 2)
        part = at - low
        return (values[low] * (1 - part) + values[low + 1] * part) / 65535
    which = struct.unpack('>H', data[8:10])[0]
    n = (1, 3, 4, 5, 7)[which]
    p = [v / 65536 for v in struct.unpack('>%di' % n, data[12:12 + 4 * n])]
    g, a, b, c, d, e, f = p[0], 1.0, 0.0, 0.0, 0.0, 0.0, 0.0
    if which >= 1:
        a, b = p[1], p[2]
        d = -b / a
    if which == 2:
        e = f = p[3]
    if which >= 3:
        c, d = p[3], p[4]
    if which == 4:
        e, f = p[5], p[6]
    if x >= d:
        base = a * x + b
        y = (base ** g if base > 0 else 0.0) + e
    else:
        y = c * x + f
    return min(max(y, 0.0), 1.0)


def encoded(x):
    x = min(max(x, 0.0), 1.0)
    y = 12.92 * x if x <= 0.0031308 else 1.055 * x ** (1 / 2.4) - 0.055
    return int(min(max(y, 0.0), 1.0) * 255 + 0.5)


SRGB = ((0.64, 0.33), (0.30, 0.60), (0.15, 0.06))

# The matrix from the D50 connection space to the linear light of sRGB.
LIGHT = inverse(colorants(SRGB, D65_XY))


def tags_of(data):
    count = struct.unpack('>I', data[128:132])[0]
    out = {}
    for k in range(count):
        sig, at, size = struct.unpack('>4sII', data[132 + 12 * k:144 + 12 * k])
        out[sig] = data[at:at + size]
    return out


def exact(data, colours):
    tags = tags_of(data)
    out = bytearray()
    if data[16:20] == b'GRAY':
        for v in colours:
            level = encoded(curve_at(tags[b'kTRC'], v / 255))
            out += bytes((level, level, level))
        return bytes(out)
    cols = [struct.unpack('>3i', tags[sig][8:20]) for sig in (b'rXYZ', b'gXYZ', b'bXYZ')]
    m = tuple(tuple(cols[j][i] / 65536 for j in range(3)) for i in range(3))
    both = mul(LIGHT, m)
    curves = [tags[sig] for sig in (b'rTRC', b'gTRC', b'bTRC')]
    for k in range(0, len(colours), 3):
        lin = tuple(curve_at(curves[c], colours[k + c] / 255) for c in range(3))
        out += bytes(encoded(x) for x in apply(both, lin))
    return bytes(out)


def with_lcms(data, colours):
    source = ImageCms.ImageCmsProfile(io.BytesIO(data))
    target = ImageCms.createProfile('sRGB')
    gray = data[16:20] == b'GRAY'
    count = len(colours) if gray else len(colours) // 3
    im = Image.frombytes('L' if gray else 'RGB', (count, 1), bytes(colours))
    out = ImageCms.profileToProfile(im, source, target, renderingIntent=ImageCms.Intent.RELATIVE_COLORIMETRIC, outputMode='RGB')
    return out.tobytes()


def rgb_colours():
    out = bytearray()
    steps = (0, 51, 102, 153, 204, 255)
    for r in steps:
        for g in steps:
            for b in steps:
                out += bytes((r, g, b))
    state = 12345
    for _ in range(120):
        state = (state * 1103515245 + 12345) & 0x7fffffff
        out.append(state >> 16 & 0xff)
    return bytes(out)


def srgb_curve():
    return para(3, (2.4, 1 / 1.055, 0.055 / 1.055, 1 / 12.92, 0.04045))


def sampled(count, f):
    return curv([int(round(f(k / (count - 1)) * 65535)) for k in range(count)])


P3 = ((0.680, 0.320), (0.265, 0.690), (0.150, 0.060))
ADOBE = ((0.64, 0.33), (0.21, 0.71), (0.15, 0.06))
WIDE = ((0.7347, 0.2653), (0.1596, 0.8404), (0.0366, 0.0001))


def cases():
    s = srgb_curve()
    out = [
        ('the sRGB primaries and curve', rgb_profile('sRGB', SRGB, D65_XY, [s])),
        ('the P3 primaries', rgb_profile('P3', P3, D65_XY, [s])),
        ('a gamma in a curve of one number, version 2', rgb_profile('gamma 2.2', ADOBE, D65_XY, [curv([563])], version=0x02100000)),
        ('wide primaries with the white D50', rgb_profile('wide', WIDE, D50_XY, [para(0, (1.8,))])),
        ('a curve with no numbers', rgb_profile('linear', SRGB, D65_XY, [curv([])])),
        ('a curve of 256 samples', rgb_profile('samples', P3, D65_XY, [sampled(256, lambda x: x ** 2.2)])),
        ('a curve of 5 samples', rgb_profile('few samples', SRGB, D65_XY, [sampled(5, lambda x: x * x)])),
        ('a curve of 2 samples', rgb_profile('two samples', SRGB, D65_XY, [curv([0, 65535])])),
        ('a parametric curve of type 1', rgb_profile('type 1', SRGB, D65_XY, [para(1, (2.0, 1.1, -0.1))])),
        ('a parametric curve of type 2', rgb_profile('type 2', ADOBE, D65_XY, [para(2, (2.0, 1.0, -0.05, 0.02))])),
        ('a parametric curve of type 4', rgb_profile('type 4', P3, D65_XY, [para(4, (2.4, 0.94, 0.05, 0.08, 0.05, 0.004, 0.002))])),
        ('a different curve for each channel', rgb_profile('three curves', SRGB, D65_XY, [para(0, (1.8,)), curv([563]), s])),
        ('a gray profile with a gamma', gray_profile('gray 2.2', curv([563]))),
        ('a gray profile with a parametric curve, version 2', gray_profile('gray sRGB', s, version=0x02100000)),
        ('a gray profile with a curve of 17 samples', gray_profile('gray samples', sampled(17, lambda x: x ** 1.5))),
    ]
    return out


def refused():
    s = srgb_curve()
    good = rgb_profile('sRGB', SRGB, D65_XY, [s])
    table = rgb_profile('table', SRGB, D65_XY, [s], more=[(b'A2B0', b'mft2' + b'\0' * 48)])
    lab = profile(0x04300000, b'RGB ', tags_list(good), pcs=b'Lab ')
    inks = profile(0x04300000, b'CMYK', tags_list(good), kind=b'prtr')
    return [
        ('a profile with a table from the device to the connection space', table),
        ('a connection space of Lab', lab),
        ('a profile for four inks', inks),
    ]


def tags_list(data):
    count = struct.unpack('>I', data[128:132])[0]
    out = []
    for k in range(count):
        sig, at, size = struct.unpack('>4sII', data[132 + 12 * k:144 + 12 * k])
        out.append((sig, data[at:at + size]))
    return out


def text(data):
    return base64.b64encode(data).decode()


def main():
    colours, grays = rgb_colours(), bytes(range(256))
    lines = ['// Generated by scripts/gen-icc-vectors.py -- do not edit by hand.',
             '// ICC profiles for the tests of std/icc, in base64. `want` of a case',
             '// has the sRGB levels of each colour of `colours()`, or of each gray of',
             '// `grays()` for a profile with one channel. `refused()` has profiles',
             '// that the module does not read.',
             '',
             'pub struct Case { name: string, profile: string, channels: i32, want: string }',
             '',
             'pub function colours(): string {',
             '  return "%s";' % text(colours),
             '}',
             '',
             'pub function grays(): string {',
             '  return "%s";' % text(grays),
             '}',
             '',
             'pub function cases(): Case[] {',
             '  return [']
    worst = 0
    for name, data in cases():
        gray = data[16:20] == b'GRAY'
        given = grays if gray else colours
        want, other = exact(data, given), with_lcms(data, given)
        most = max(abs(a - b) for a, b in zip(want, other))
        if most > 2:
            raise SystemExit('%s: Little CMS gives a level that is %d from the exact level' % (name, most))
        worst = max(worst, most)
        lines.append('    Case { name: "%s", profile: "%s", channels: %d, want: "%s" },' % (name, text(data), 1 if gray else 3, text(want)))
    lines += ['  ];', '}', '', 'pub function refused(): Case[] {', '  return [']
    for name, data in refused():
        lines.append('    Case { name: "%s", profile: "%s", channels: 0, want: "" },' % (name, text(data)))
    lines += ['  ];', '}', '']
    with open(OUT, 'w') as f:
        f.write('\n'.join(lines))
    print('%d cases, %d refused, the largest difference from Little CMS is %d' % (len(cases()), len(refused()), worst))


if __name__ == '__main__':
    main()
