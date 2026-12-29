#!/usr/bin/env python3
"""Writes tests/stdlib/jpeg_ink_vectors.fern: JPEG files with four
components, and a file whose three components are red, green and blue.

Pillow writes each file and decodes it. The script needs the Python
package Pillow. Run it from the root of the repository:

    python3 scripts/gen-jpeg-ink-vectors.py

Pillow writes a CMYK picture with an Adobe segment that has the colour
transform 0. The script makes the YCCK file itself: it gives Pillow the
YCbCr form of the picture as the first three components, and then
changes the transform of the segment to 2.

Pillow reverses the levels of a CMYK file when it reads the file. The
levels of a vector are those of the file, so the script reverses them
again.
"""
import base64
import io

from PIL import Image

SIDE = 16
OUT = 'tests/stdlib/jpeg_ink_vectors.fern'


def picture():
    """A picture with no sharp side, which a JPEG file keeps well."""
    im = Image.new('RGB', (SIDE, SIDE))
    px = im.load()
    for y in range(SIDE):
        for x in range(SIDE):
            px[x, y] = (x * 16, y * 16, 255 - x * 8 - y * 8)
    return im


def saved(im, **options):
    data = io.BytesIO()
    im.save(data, 'JPEG', quality=95, **options)
    return data.getvalue()


def adobe_at(data):
    """The offset of the Adobe segment of `data`, from its marker."""
    at = data.index(b'Adobe') - 4
    assert data[at:at + 2] == b'\xff\xee'
    return at


def ycck(inks):
    """A file with the picture `inks` as YCCK. Pillow reverses each level
    that it writes, so the script reverses the levels that it gives."""
    c, m, y, k = inks.split()
    reversed_inks = Image.merge('RGB', [band.point(lambda v: 255 - v) for band in (c, m, y)])
    luma, blue, red = reversed_inks.convert('YCbCr').split()
    bands = [band.point(lambda v: 255 - v) for band in (luma, blue, red)] + [k]
    data = bytearray(saved(Image.merge('CMYK', bands), subsampling=0))
    at = adobe_at(data)
    assert data[at + 15] == 0
    data[at + 15] = 2
    return bytes(data)


def no_adobe(data):
    at = adobe_at(data)
    return data[:at] + data[at + 2 + int.from_bytes(data[at + 2:at + 4], 'big'):]


def decoded(data, half=False):
    """The levels of the file `data`, and the RGB colours that Pillow
    gives for them."""
    im = Image.open(io.BytesIO(data))
    if half:
        im.draft(None, (SIDE // 2, SIDE // 2))
        assert im.size == (SIDE // 2, SIDE // 2)
    im.load()
    levels = im.tobytes()
    if im.mode == 'CMYK':
        levels = bytes(255 - v for v in levels)
    return levels, im.convert('RGB').tobytes()


def text(data):
    return base64.b64encode(data).decode('ascii')


def vector(name, data, slack, half=False):
    levels, colours = decoded(data, half)
    return ('Ink { name: "%s", file: "%s", levels: "%s", colours: "%s", slack: %d }'
            % (name, text(data), text(levels), text(colours), slack))


def main():
    rgb = picture()
    inks = rgb.convert('CMYK')
    plain = saved(inks, subsampling=0)
    lines = [
        vector('CMYK', plain, 0),
        vector('CMYK, progressive', saved(inks, subsampling=0, progressive=True), 0),
        vector('CMYK with fewer samples of three components', saved(inks, subsampling=2), 12),
        vector('YCCK', ycck(inks), 0),
        vector('four components and no Adobe segment', no_adobe(plain), 0),
        vector('red, green and blue', saved(rgb, keep_rgb=True), 0),
    ]
    with open(OUT, 'w') as out:
        out.write('// Test vectors that scripts/gen-jpeg-ink-vectors.py wrote. Do not edit.\n')
        out.write('//\n')
        out.write('// A JPEG file of 16 by 16 pixels, in base64. `levels` has the levels of\n')
        out.write('// the components of each pixel, as the file has them. `colours` has the\n')
        out.write('// red, the green and the blue that Pillow gives for each pixel. Each\n')
        out.write('// level of the decoder can differ from them by `slack`.\n')
        out.write('pub struct Ink { name: string, file: string, levels: string, colours: string, slack: i32 }\n\n')
        out.write('pub function inks(): Ink[] {\n  return [\n')
        out.write(''.join('    %s,\n' % line for line in lines))
        out.write('  ];\n}\n\n')
        out.write('// The first file of `inks`, with the 8 by 8 pixels of a decode at half\n')
        out.write('// of the size.\n')
        out.write('pub function half(): Ink {\n')
        out.write('  return %s;\n}\n' % vector('CMYK at half of the size', plain, 0, True))


main()
