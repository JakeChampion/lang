#!/usr/bin/env python3
"""Writes tests/stdlib/pdf_render_image_vectors.fern: pages of PDF files
with images, and the colours of their pixels.

PDFium draws each page. The script needs the Python packages pypdfium2
and Pillow. libtiff, which Pillow has, writes the data of the fax images. Run it from the root of the repository:

    python3 scripts/gen-pdf-image-vectors.py

A case has the same form as a case of scripts/gen-pdf-render-vectors.py,
and this script uses the functions of that script. The first image of a
page is object 5.

The sides of each image are on whole pixels, and each sample is a
square of whole pixels. Thus the result does not show how a program
makes an image smaller, or how it paints a part of a pixel.
"""
import importlib.util
import io
import os
import tempfile

from PIL import Image


def render_vectors():
    """The module of scripts/gen-pdf-render-vectors.py."""
    path = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'gen-pdf-render-vectors.py')
    spec = importlib.util.spec_from_file_location('render_vectors', path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


PAGES = render_vectors()
BOX = '/MediaBox [0 0 32 32]'
IM1 = '/XObject << /Im1 5 0 R >>'
# An image of 16 by 16 units at (8, 8).
SHOW = 'q 16 0 0 16 8 8 cm /Im1 Do Q'
# A fill of the page, so that a mask shows.
UNDER = '0.2 0.6 1 rg 0 0 32 32 re f '


def image(keys, data, filters='/ASCIIHexDecode'):
    """The object of an image with the keys `keys` and the bytes `data`,
    as hexadecimal digits."""
    digits = data.hex().upper() + '>'
    return ('<< /Type /XObject /Subtype /Image %s /Length %d /Filter %s >>\nstream\n%s\nendstream'
            % (keys, len(digits), filters, digits))


def size(width, height, bits, space):
    return '/Width %d /Height %d /BitsPerComponent %d /ColorSpace %s' % (width, height, bits, space)


def packed(rows, bits):
    """The bytes of rows of numbers of `bits` bits. Each row starts at a
    byte."""
    out = bytearray()
    for row in rows:
        value = 0
        count = 0
        for number in row:
            value = value << bits | number
            count += bits
        pad = -count % 8
        out += (value << pad).to_bytes((count + pad) // 8, 'big')
    return bytes(out)


# 4 by 4 samples of three bytes.
COLOURS = bytes(part for y in range(4) for x in range(4) for part in (x * 80, y * 80, (x + y) * 30))
PLAIN = image(size(4, 4, 8, '/DeviceRGB'), COLOURS)
# A gradient with no sharp side, which a JPEG file keeps well.
SMOOTH = Image.new('RGB', (16, 16))
SMOOTH.putdata([(40 + 12 * x, 220 - 10 * y, 60 + 5 * x + 5 * y) for y in range(16) for x in range(16)])


def jpeg(picture):
    data = io.BytesIO()
    picture.save(data, 'JPEG', quality=92, subsampling=0)
    return data.getvalue()


# The spaces with inks of the cases. Their tint function is object 6, or
# it is in the space.
SPOT = '[/Separation /Spot /DeviceRGB 6 0 R]'
SPOT_PROGRAM = PAGES.calculator('/Domain [0 1] /Range [0 1 0 1 0 1]', '{ dup 0.5 mul exch dup 1 exch sub exch 0.25 mul }')
FADE = '[/Separation /Fade /DeviceRGB << /FunctionType 2 /Domain [0 1] /C0 [1 1 0.5] /C1 [0 0.2 0.6] /N 1 >>]'
TWO_INKS = '[/DeviceN [/First /Second] /DeviceRGB 6 0 R]'
TWO_PROGRAM = PAGES.calculator('/Domain [0 1 0 1] /Range [0 1 0 1 0 1]', '{ 2 copy mul }')

# 16 by 16 pixels for the fax images: 1 is a black pixel. The rows have
# runs that go down to the right, a row of one colour, and a row that
# starts black.
INK = [[1 if (x + 2 * y) % 7 < 3 or y == 5 else 0 for x in range(16)] for y in range(16)]
INK[9] = [0] * 16
INK[12] = [1] * 5 + [0] * 11


def fax(compression, options=None, ink=INK):
    """The fax data that libtiff writes for the pixels `ink`. `options` is
    the T4Options tag."""
    picture = Image.new('1', (len(ink[0]), len(ink)), 0)
    pixels = picture.load()
    for y, row in enumerate(ink):
        for x, black in enumerate(row):
            pixels[x, y] = black
    info = {278: len(ink)}
    if options is not None:
        info[292] = options
    data = io.BytesIO()
    picture.save(data, format='TIFF', compression=compression, tiffinfo=info)
    tags = Image.open(io.BytesIO(data.getvalue())).tag_v2
    assert len(tags[273]) == 1 and tags[262] == 1, 'the strip is not in the form that the script reads'
    return data.getvalue()[tags[273][0]:tags[273][0] + tags[279][0]]


def fax_image(keys, parms, data):
    return image('%s /DecodeParms [null << %s >>]' % (keys, parms), data, '[/ASCIIHexDecode /CCITTFaxDecode]')


BITS = size(16, 16, 1, '/DeviceGray')
PALETTE = ''.join('%02X%02X%02X' % (16 * k, 255 - 16 * k, (k * 67) % 256) for k in range(16))
CASES = [
    ('an RGB image of 8 bits', BOX, IM1, SHOW, [PLAIN], 1),
    ('a gray image of 1 bit with rows that end in a part of a byte', BOX, IM1, 'q 20 0 0 16 4 8 cm /Im1 Do Q',
     [image(size(5, 4, 1, '/DeviceGray'), packed([[1, 0, 1, 0, 1], [0, 1, 0, 1, 0], [1, 1, 0, 0, 1], [0, 0, 0, 1, 1]], 1))], 1),
    ('a gray image of 2 bits', BOX, IM1, 'q 24 0 0 16 4 8 cm /Im1 Do Q',
     [image(size(3, 2, 2, '/DeviceGray'), packed([[0, 1, 2], [3, 2, 1]], 2))], 1),
    ('a gray image of 4 bits', BOX, IM1, 'q 24 0 0 24 4 4 cm /Im1 Do Q',
     [image(size(3, 3, 4, '/DeviceGray'), packed([[0, 5, 10], [15, 7, 3], [1, 12, 14]], 4))], 1),
    ('a gray image of 16 bits', BOX, IM1, SHOW,
     [image(size(2, 2, 16, '/DeviceGray'), packed([[0x0000, 0x4000], [0x8FFF, 0xFFFF]], 16))], 1),
    ('an RGB image of 4 bits', BOX, IM1, SHOW,
     [image(size(2, 2, 4, '/DeviceRGB'), packed([[15, 0, 0, 0, 15, 0], [0, 0, 15, 8, 8, 8]], 4))], 1),
    ('an image with an Indexed space of 4 bits', BOX, IM1, 'q 32 0 0 16 0 8 cm /Im1 Do Q',
     [image(size(4, 2, 4, '[/Indexed /DeviceRGB 15 <%s>]' % PALETTE), packed([[0, 3, 9, 15], [12, 7, 1, 5]], 4))], 1),
    ('an image with an Indexed space of 1 bit', BOX, IM1, SHOW,
     [image(size(2, 2, 1, '[/Indexed /DeviceRGB 1 <FF8000 0040C0>]'), packed([[0, 1], [1, 0]], 1))], 1),
    ('an image with a Separation space of 8 bits', BOX, IM1, SHOW,
     [image(size(4, 4, 8, SPOT), bytes(17 * k for k in range(16))), SPOT_PROGRAM], 1),
    ('an image with a Separation space of 2 bits and a Decode array', BOX, IM1, 'q 24 0 0 16 4 8 cm /Im1 Do Q',
     [image(size(3, 2, 2, FADE) + ' /Decode [1 0]', packed([[0, 1, 2], [3, 2, 1]], 2))], 1),
    ('an image with a DeviceN space of two inks', BOX, IM1, SHOW,
     [image(size(4, 4, 8, TWO_INKS), bytes(part for y in range(4) for x in range(4) for part in (85 * (x // 2 * 2), 85 * y))),
      TWO_PROGRAM], 1),
    ('an image with a DeviceN space of 4 bits and a Decode array', BOX, IM1, SHOW,
     [image(size(2, 2, 4, TWO_INKS) + ' /Decode [0 1 1 0]', packed([[15, 0, 0, 15], [5, 5, 10, 3]], 4)), TWO_PROGRAM], 1),
    ('an image with an Indexed space of Separation colours', BOX, IM1, 'q 32 0 0 16 0 8 cm /Im1 Do Q',
     [image(size(4, 2, 4, '[/Indexed %s 3 <0055AAFF>]' % SPOT), packed([[0, 1, 2, 3], [3, 1, 0, 2]], 4)), SPOT_PROGRAM], 1),
    ('a JPEG image with a Separation space', BOX, IM1, SHOW,
     [image(size(16, 16, 8, SPOT), jpeg(SMOOTH.convert('L')), '[/ASCIIHexDecode /DCTDecode]'), SPOT_PROGRAM], 4),
    ('a gray image with a Decode array', BOX, IM1, SHOW,
     [image(size(2, 2, 8, '/DeviceGray') + ' /Decode [1 0]', bytes([0, 64, 128, 255]))], 1),
    ('an RGB image with a Decode array', BOX, IM1, SHOW,
     [image(size(4, 4, 8, '/DeviceRGB') + ' /Decode [0 0.5 1 0 0 1]', COLOURS)], 1),
    ('a stencil', BOX, IM1, '1 0 0 rg ' + SHOW,
     [image('/Width 4 /Height 4 /ImageMask true', packed([[1, 0, 0, 1], [0, 1, 1, 0], [0, 1, 1, 0], [1, 0, 0, 0]], 1))], 1),
    ('a stencil with a Decode array', BOX, IM1, UNDER + '0 0.5 0 rg ' + SHOW,
     [image('/Width 4 /Height 4 /ImageMask true /Decode [1 0]',
            packed([[1, 0, 0, 1], [0, 1, 1, 0], [0, 1, 1, 0], [1, 0, 0, 0]], 1))], 1),
    ('an image with a soft mask', BOX, IM1, UNDER + SHOW,
     [image(size(4, 4, 8, '/DeviceRGB') + ' /SMask 6 0 R', COLOURS),
      image(size(4, 4, 8, '/DeviceGray'), bytes(17 * k for k in range(16)))], 1),
    ('an image with a soft mask of more samples', BOX, IM1, UNDER + SHOW,
     [image(size(2, 2, 8, '/DeviceRGB') + ' /SMask 6 0 R', bytes([255, 0, 0, 0, 255, 0, 0, 0, 255, 255, 255, 0])),
      image(size(4, 4, 8, '/DeviceGray'), bytes(255 - 17 * k for k in range(16)))], 1),
    ('an image with a stencil mask', BOX, IM1, UNDER + SHOW,
     [image(size(4, 4, 8, '/DeviceRGB') + ' /Mask 6 0 R', COLOURS),
      image('/Width 4 /Height 4 /ImageMask true', packed([[1, 0, 0, 1], [0, 1, 1, 0], [0, 0, 1, 0], [1, 0, 0, 0]], 1))], 1),
    ('an image with a colour key mask', BOX, IM1, UNDER + SHOW,
     [image(size(4, 4, 8, '/DeviceRGB') + ' /Mask [0 90 0 90 0 255]', COLOURS)], 1),
    ('an image that a matrix turns', BOX, IM1, 'q 0 16 -16 0 24 8 cm /Im1 Do Q', [PLAIN], 1),
    ('an image that a matrix flips', BOX, IM1, 'q 16 0 0 -16 8 24 cm /Im1 Do Q', [PLAIN], 1),
    ('an image with the alpha of the graphics state', BOX, IM1 + ' /ExtGState << /G1 << /ca 0.5 >> >>',
     UNDER + '/G1 gs ' + SHOW, [PLAIN], 1),
    ('an image in a clip', BOX, IM1, '8 8 8 16 re W n ' + SHOW, [PLAIN], 1),
    ('a JPEG image', BOX, IM1, SHOW,
     [image(size(16, 16, 8, '/DeviceRGB'), jpeg(SMOOTH), '[/ASCIIHexDecode /DCTDecode]')], 4),
    ('a gray JPEG image', BOX, IM1, SHOW,
     [image(size(16, 16, 8, '/DeviceGray'), jpeg(SMOOTH.convert('L')), '[/ASCIIHexDecode /DCTDecode]')], 4),
    ('a gray JPEG image with a Decode array', BOX, IM1, SHOW,
     [image(size(16, 16, 8, '/DeviceGray') + ' /Decode [1 0]', jpeg(SMOOTH.convert('L')), '[/ASCIIHexDecode /DCTDecode]')], 4),
    ('a JPEG image with a Decode array', BOX, IM1, SHOW,
     [image(size(16, 16, 8, '/DeviceRGB') + ' /Decode [1 0 0 1 0.2 0.8]', jpeg(SMOOTH), '[/ASCIIHexDecode /DCTDecode]')], 4),
    ('a JPEG image with a colour key', BOX, IM1, UNDER + SHOW,
     [image(size(16, 16, 8, '/DeviceGray') + ' /Mask [0 139]', jpeg(SMOOTH.convert('L')), '[/ASCIIHexDecode /DCTDecode]')], 4),
    ('an inline image', BOX, '',
     'q 16 0 0 16 8 8 cm BI /W 2 /H 2 /BPC 8 /CS /RGB /F /AHx ID FF0000 00FF00 0000FF FFFF00> EI Q', [], 1),
    ('an inline stencil', BOX, '', '1 0 0 rg q 16 0 0 16 8 8 cm BI /W 4 /H 4 /IM true /F /AHx ID 90 60 60 80> EI Q', [], 1),
    ('an inline image with a colour space of the resources', BOX,
     '/ColorSpace << /C1 [/Indexed /DeviceRGB 1 <FF8000 0040C0>] >>',
     'q 16 0 0 16 8 8 cm BI /W 2 /H 2 /BPC 1 /CS /C1 /F /AHx ID 40 80> EI Q', [], 1),
    ('an inline image with the long names of its keys', BOX, '',
     'q 16 0 0 16 8 8 cm BI /Width 2 /Height 1 /BitsPerComponent 8 /ColorSpace /DeviceGray /Filter /ASCIIHexDecode '
     'ID 40 C0> EI Q', [], 1),
    ('a fax image of Group 4', BOX, IM1, SHOW, [fax_image(BITS, '/K -1 /Columns 16 /Rows 16', fax('group4'))], 1),
    ('a fax image of Group 3', BOX, IM1, SHOW, [fax_image(BITS, '/Columns 16', fax('group3'))], 1),
    ('a fax image of Group 3 with two-dimensional rows', BOX, IM1, SHOW,
     [fax_image(BITS, '/K 4 /Columns 16 /EndOfLine true', fax('group3', 1))], 1),
    ('a fax image with rows that start at a byte', BOX, IM1, SHOW,
     [fax_image(BITS, '/K 0 /Columns 16 /Rows 16 /EncodedByteAlign true', fax('tiff_ccitt'))], 1),
    ('a fax image with BlackIs1', BOX, IM1, SHOW,
     [fax_image(BITS, '/K -1 /Columns 16 /BlackIs1 true', fax('group4'))], 1),
    ('a fax stencil', BOX, IM1, UNDER + '0.8 0 0 rg ' + SHOW,
     [fax_image('/Width 16 /Height 16 /ImageMask true', '/K -1 /Columns 16', fax('group4'))], 1),
    ('a fax image of 5 columns', BOX, IM1, 'q 20 0 0 16 4 8 cm /Im1 Do Q',
     [fax_image(size(5, 4, 1, '/DeviceGray'), '/K -1 /Columns 5 /Rows 4',
                fax('group4', None, [[1, 0, 1, 0, 1], [0, 1, 0, 1, 0], [1, 1, 0, 0, 1], [0, 0, 0, 1, 1]]))], 1),
    ('an inline fax image', BOX, '',
     'q 16 0 0 16 8 8 cm BI /W 16 /H 16 /BPC 1 /CS /G /F [/AHx /CCF] /DP [null << /K -1 /Columns 16 >>] ID %s> EI Q'
     % fax('group4').hex().upper(), [], 1),
]


def main():
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    lines = ['// Generated by scripts/gen-pdf-image-vectors.py -- do not edit by hand.',
             '// Pages of PDF files with images, and the colours of their pixels. The',
             '// script tells the form of a case.', '',
             'pub struct Case { name: string, page: string, resources: string, content: string, extra: string[], '
             'slack: i32, width: i32, height: i32, rgb: string }', '',
             'pub function cases(): Case[] {', '  return [']
    with tempfile.TemporaryDirectory() as tmp:
        for case in CASES:
            path = os.path.join(tmp, 'page.pdf')
            with open(path, 'wb') as out:
                out.write(PAGES.document(case))
            width, height, rgb = PAGES.picture(path, 1)
            name, page, resources, content, extra, slack = case
            lines.append('    Case { name: %s, page: %s, resources: %s, content: %s, extra: [%s], slack: %d, width: %d, '
                         'height: %d, rgb: %s },'
                         % (PAGES.quoted(name), PAGES.quoted(page), PAGES.quoted(resources), PAGES.quoted(content),
                            ', '.join(PAGES.quoted(body) for body in extra), slack, width, height, PAGES.quoted(rgb)))
    lines += ['  ];', '}', '']
    with open(os.path.join(root, 'tests', 'stdlib', 'pdf_render_image_vectors.fern'), 'w') as out:
        out.write('\n'.join(lines))


if __name__ == '__main__':
    main()
