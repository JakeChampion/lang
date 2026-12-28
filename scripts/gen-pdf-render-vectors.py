#!/usr/bin/env python3
"""Write tests/stdlib/pdf_render_vectors.fern: pages of PDF files and the
colours of their pixels, for the tests of std/pdf/render.

Run:  python3 scripts/gen-pdf-render-vectors.py

The script needs pypdfium2. It writes one PDF file for each case, and
PDFium draws the page at one pixel for each unit. The file in the
repository is from pypdfium2 5.14.0 with PDFium 156.0.8076.0.

PDFium and std/pdf/render do not give the same level to each pixel. They
do not make the same lines from a curve. PDFium also covers more of a
pixel than the area of a stroke at a sharp corner. Thus each case has a
`slack`, which is the largest difference that the test permits for one
level of one pixel. The slack of a case is the difference of
std/pdf/render at the time of writing, and a few levels more. The test
also permits a mean difference of one level at most.

Some content is not in a case, because PDFium does not draw it as the
PDF standard tells:

- A line of a width below one pixel. PDFium makes such a line thicker.
- A path of one rectangle with a side between two pixels. PDFium moves
  such a side to the nearest pixel.
- A CMYK colour. PDFium does not use the conversion of the standard.
- A fill after `cs` with no `sc`. PDFium does not give the colour its
  first value in the new space.
- A dash that ends near a corner, where PDFium leaves a hole.

tests/stdlib/pdf_render_test.fern has tests of those parts.

A case has the keys of its page, the keys of its resources and its
content. `extra` has the objects after the content, and the first of
them is object 5. `rgb` has two hexadecimal digits for the red, the
green and the blue of each pixel, row after row. The test and this
script make the same objects from a case.
"""
import os
import tempfile

import pypdfium2

BOX = '/MediaBox [0 0 32 32]'
CIRCLE = '16 4 m 22.6 4 28 9.4 28 16 c 28 22.6 22.6 28 16 28 c 9.4 28 4 22.6 4 16 c 4 9.4 9.4 4 16 4 c'


def form(keys, content):
    """The object of a form with the keys `keys` and the content `content`."""
    return '<< /Type /XObject /Subtype /Form %s /Length %d >>\nstream\n%s\nendstream' % (keys, len(content), content)


# Each case: its name, the keys of its page, the keys of its resources,
# its content, its objects after the content, and its slack.
CASES = [
    ('fills', BOX, '', '1 0 0 rg 4 4 12 10 re f 0 0.5 0 rg 16.5 6 m 28 9.25 l 20 27.5 l f', [], 5),
    ('the even-odd rule', BOX, '', '0 0 1 rg 4 4 24 24 re 10.5 10.5 11 11 re f* 0.5 g 13 13 m 19 13 l 19 19 l 13 19 l f', [], 5),
    ('a fill of curves', BOX, '', '0.4 g ' + CIRCLE + ' f', [], 10),
    ('a stroke', BOX, '', '3 w 1 J 1 j 0 0 1 RG 5 6 m 26 9 l 9 25 l S', [], 22),
    ('a stroke with dashes in a transform', BOX, '', 'q 1 0 0.3 1 0 0 cm 2 w [4 2] 1 d 4 6 m 20 6 l S 3 w 8 12 m 8 27 l S Q', [], 5),
    ('a fill and a stroke', BOX, '', '0.9 0.8 0.1 rg 0.1 0.1 0.6 RG 2 w 1 j 6 6 m 26 8 l 16 26 l b', [], 32),
    ('a clip', BOX, '', '10 4 m 28 16 l 10 28 l h W n 1 0 0 rg 0 0 32 32 re f 0 g 4 w 0 16 m 32 16 l S', [], 5),
    ('a clip in a saved state', BOX, '',
     'q 4 4 24 24 re 12 12 8 8 re W* n 0 0.6 0.6 rg 0 0 32 32 re f Q 0.5 g 0 0 8 8 re f', [], 4),
    ('two clips', BOX, '', CIRCLE + ' W n 0 0 m 20.5 0 l 11.5 32 l 0 32 l h W n 0.8 0.2 0.2 rg 0 0 32 32 re f', [], 12),
    ('the alpha of a graphics state', BOX, '/ExtGState << /GS1 << /ca 0.5 /CA 0.25 >> >>',
     '1 0 0 rg 4 4 16 16 re f /GS1 gs 0 0 1 rg 12 12 16 16 re f 4 w 0 G 2 30 m 30 2 l S', [], 5),
    ('colour spaces', BOX, '',
     '0.25 g 2 2 10 10 re f /DeviceRGB cs 0.2 0.4 0.8 sc 14 14 12 12 re f /DeviceGray CS 0.3 SC 3 w 4 20 m 12 28 l S '
     '0.7 G 20 4 m 28 4 l S /DeviceGray cs 0.6 sc 16 6 4 4 re f', [], 5),
    ('an indexed colour space', BOX, '/ColorSpace << /CS0 [/Indexed /DeviceRGB 2 <FF000000FF000000FF>] >>',
     '/CS0 cs 0 sc 2 2 8 28 re f 1 sc 12 2 8 28 re f 2 scn 22 2 8 28 re f', [], 4),
    ('a form', BOX, '/XObject << /Fm0 5 0 R >>', 'q 2 0 0 1 4 4 cm /Fm0 Do Q q 0 1 -1 0 30 14 cm /Fm0 Do Q',
     [form('/BBox [0 0 10 10]', '0 0.5 1 rg -5 -5 30 12 re f 1 0.5 0 rg 5 5 m 20 5 l 5 20 l f')], 4),
    ('a form with a matrix and resources', BOX, '/XObject << /Fm0 5 0 R >> /ExtGState << /GS1 << /LW 5 >> >>',
     '/GS1 gs /Fm0 Do 0 0 m 32 32 l S',
     [form('/BBox [0 0 16 16] /Matrix [1 0 0 1 8 8] /Resources << /ExtGState << /GS1 << /LW 1 /LC 2 >> >> >>',
           'q q q Q Q Q Q Q 0 0.6 0 RG /GS1 gs 3 3 m 13 3 l 13 13 l S')], 37),
    ('the pen of a graphics state', BOX, '/ExtGState << /GS2 << /LW 4 /LC 2 /LJ 2 /D [[6 3] 0] >> >>',
     '/GS2 gs 6 6 m 26 6 l 26 26 l S', [], 4),
    ('curves with one control point', BOX, '', '2 w 4 4 m 10 20 20 20 v 28 28 30 10 y S', [], 26),
    ('a page with a rotation', '/MediaBox [0 0 32 24] /Rotate 90', '',
     '1 0 0 rg 2 2 12 6 re f 0 0 1 rg 20 12 8 10 re f', [], 4),
    ('a page with a rotation the other way', '/MediaBox [0 0 32 24] /Rotate 270', '',
     '1 0 0 rg 2 2 12 6 re f 0 0 1 rg 20 12 8 10 re f', [], 4),
    ('a page that is upside down', '/MediaBox [0 0 32 24] /Rotate 180', '',
     '1 0 0 rg 2 2 12 6 re f 0 0 1 rg 20 12 8 10 re f', [], 4),
    ('a crop box', '/MediaBox [0 0 32 32] /CropBox [4 8 28 30]', '',
     '0 0.5 0 rg 0 0 16 16 re f 0.5 0 0.5 rg 16.5 16.5 m 36 16.5 l 36 36 l 20.5 36 l f', [], 6),
]


def objects(case):
    """The objects of the file of a case, from object 1."""
    _, page, resources, content, extra, _ = case
    return ['<< /Type /Catalog /Pages 2 0 R >>',
            '<< /Type /Pages /Kids [3 0 R] /Count 1 >>',
            '<< /Type /Page /Parent 2 0 R %s /Contents 4 0 R /Resources << %s >> >>' % (page, resources),
            '<< /Length %d >>\nstream\n%s\nendstream' % (len(content), content)] + extra


def document(case):
    """The PDF file of a case."""
    out = bytearray(b'%PDF-1.4\n')
    offsets = []
    bodies = objects(case)
    for number, body in enumerate(bodies, 1):
        offsets.append(len(out))
        out += b'%d 0 obj\n' % number + body.encode() + b'\nendobj\n'
    start = len(out)
    out += b'xref\n0 %d\n0000000000 65535 f \n' % (len(bodies) + 1)
    for offset in offsets:
        out += b'%010d 00000 n \n' % offset
    out += b'trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n' % (len(bodies) + 1, start)
    return bytes(out)


def picture(path):
    """The width, the height and the pixels of the first page of a file."""
    pdf = pypdfium2.PdfDocument(path)
    bitmap = pdf[0].render(scale=1, rev_byteorder=True)
    width, height, channels = bitmap.width, bitmap.height, bitmap.n_channels
    if channels < 3:
        raise SystemExit('the page has no colour pixels')
    rgb = bytearray()
    for y in range(height):
        for x in range(width):
            at = y * bitmap.stride + x * channels
            rgb += bytes(bitmap.buffer[at:at + 3])
    pdf.close()
    return width, height, rgb.hex()


def quoted(text):
    return '"' + text.replace('\\', '\\\\').replace('"', '\\"').replace('\n', '\\n') + '"'


def main():
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    lines = ['// Generated by scripts/gen-pdf-render-vectors.py -- do not edit by hand.',
             '// Pages of PDF files and the colours of their pixels. The script tells',
             '// the form of a case.', '',
             'pub struct Case { name: string, page: string, resources: string, content: string, extra: string[], '
             'slack: i32, width: i32, height: i32, rgb: string }', '',
             'pub function cases(): Case[] {', '  return [']
    with tempfile.TemporaryDirectory() as tmp:
        for case in CASES:
            path = os.path.join(tmp, 'page.pdf')
            with open(path, 'wb') as out:
                out.write(document(case))
            width, height, rgb = picture(path)
            name, page, resources, content, extra, slack = case
            lines.append('    Case { name: %s, page: %s, resources: %s, content: %s, extra: [%s], slack: %d, width: %d, '
                         'height: %d, rgb: %s },'
                         % (quoted(name), quoted(page), quoted(resources), quoted(content),
                            ', '.join(quoted(body) for body in extra), slack, width, height, quoted(rgb)))
    lines += ['  ];', '}', '']
    with open(os.path.join(root, 'tests', 'stdlib', 'pdf_render_vectors.fern'), 'w') as out:
        out.write('\n'.join(lines))


if __name__ == '__main__':
    main()
