#!/usr/bin/env python3
"""Write tests/stdlib/vector_stroke_vectors.fern: strokes and the coverage
of their pixels, for the tests of std/vector.

Run:  python3 scripts/gen-vector-stroke-vectors.py

The script needs pypdfium2. It writes a PDF file with one page for each
case, and PDFium draws each page at one pixel for each unit. The page is
48 by 48 pixels, and its y goes down as in std/vector. The coverage of a
pixel is 255 minus its grey level.

The file in the repository is from pypdfium2 5.14.0 with PDFium
156.0.8076.0. PDFium and std/vector do not give the same coverage. They
do not make the same lines from a curve. On the inner side of a sharp
corner, PDFium covers more of a pixel than the area of the stroke there.
Thus each case has a `slack`, which is the largest difference that the
test permits for one pixel.

The slack of a case is the difference of std/vector at the time of
writing, and a few levels more. The test also permits a mean difference
of one level at most. tests/stdlib/vector_test.fern has the exact
coverage of some pixels at sharp corners.

A case has no line of a width below one pixel, because PDFium makes such
a line thicker. It has no dash that ends near a corner, and no closed
subpath that starts and ends in a dash. PDFium does not add the corner
that std/vector adds there.

A case has the six numbers of the transform, the width of the pen, its
cap (0 for Butt, 1 for RoundCap, 2 for SquareCap) and its corner (0 for
Miter, 1 for RoundJoin, 2 for Bevel). The limit of a `Miter` corner, the
dashes and the phase come next. The verbs are those of `vector.Path`, and
`points` has the x and the y of each point. `coverage` has the 2304
pixels, row after row.
"""
import os
import tempfile

import pypdfium2

SIZE = 48
MOVE, LINE, CUBIC, CLOSE = 0, 1, 3, 4
SAME = (1, 0, 0, 1, 0, 0)
BENT = ([MOVE, LINE, LINE, LINE], [6, 8, 40, 10, 14, 30, 42, 40])
SHARP = ([MOVE, LINE, LINE, LINE], [6, 10, 40, 14, 8, 20, 40, 40])
SHUT = ([MOVE, LINE, LINE, LINE, CLOSE], [10, 10, 38, 14, 30, 38, 8, 30])
WAVE = ([MOVE, CUBIC], [5, 40, 10, -10, 38, 60, 43, 8])
BOW = ([MOVE, CUBIC, LINE], [6, 30, 14, 2, 34, 2, 42, 30, 24, 42])

# The transform, the width, the cap, the corner, the limit, the dashes, the
# phase, the path and the slack.
CASES = [
    (SAME, 4, 0, 0, 10, [], 0, BENT, 32),
    (SAME, 6, 1, 1, 10, [], 0, BENT, 26),
    (SAME, 5, 2, 2, 10, [], 0, BENT, 10),
    (SAME, 3, 0, 0, 2, [], 0, SHARP, 98),
    (SAME, 3, 0, 0, 10, [], 0, SHARP, 98),
    (SAME, 4, 0, 0, 10, [], 0, SHUT, 56),
    (SAME, 4, 1, 1, 10, [], 0, SHUT, 56),
    (SAME, 3, 2, 2, 10, [], 0, SHUT, 48),
    (SAME, 5, 0, 0, 10, [], 0, BOW, 24),
    (SAME, 6, 1, 1, 10, [], 0, BOW, 46),
    (SAME, 2, 0, 0, 10, [], 0, WAVE, 34),
    (SAME, 3, 0, 0, 10, [8, 4], 0, BENT, 8),
    (SAME, 3, 1, 1, 10, [6, 5, 1, 5], 2, BENT, 26),
    (SAME, 3, 0, 0, 10, [9, 4], 5, SHUT, 28),
    (SAME, 2, 2, 0, 10, [5, 6], 4, BOW, 24),
    (SAME, 2, 0, 2, 10, [6], 8, SHUT, 34),
    ((1.5, 0, 0, 0.625, -8, 8), 5, 1, 1, 10, [], 0, BENT, 22),
    ((0.75, 0.25, -0.5, 1, 14, -4), 4, 2, 0, 10, [], 0, SHARP, 46),
    ((-1, 0, 0, 1, 48, 0), 4, 0, 0, 10, [8, 5], 3, SHUT, 22),
]


def content(case):
    """The content stream of the page of a case."""
    matrix, width, cap, join, limit, dashes, phase, (verbs, points), _ = case
    out = ['1 0 0 -1 0 %d cm' % SIZE, '%s cm' % numbers(matrix, ' '), '%g w %d J %d j %g M' % (width, cap, join, limit),
           '[%s] %g d' % (numbers(dashes, ' '), phase)]
    at = 0
    for verb in verbs:
        count = {MOVE: 2, LINE: 2, CUBIC: 6, CLOSE: 0}[verb]
        out.append((numbers(points[at:at + count], ' ') + ' ' + {MOVE: 'm', LINE: 'l', CUBIC: 'c', CLOSE: 'h'}[verb]).strip())
        at += count
    return ('\n'.join(out) + '\nS').encode()


def document():
    """A PDF file with one page for each case."""
    objects = [b'', b'']
    kids = []
    for case in CASES:
        data = content(case)
        objects.append(b'<< /Length %d >>\nstream\n' % len(data) + data + b'\nendstream')
        objects.append(b'<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Contents %d 0 R /Resources << >> >>'
                       % (SIZE, SIZE, len(objects)))
        kids.append(len(objects))
    objects[0] = b'<< /Type /Catalog /Pages 2 0 R >>'
    objects[1] = b'<< /Type /Pages /Count %d /Kids [%s] >>' % (len(kids), b' '.join(b'%d 0 R' % kid for kid in kids))
    out = bytearray(b'%PDF-1.4\n')
    offsets = []
    for number, body in enumerate(objects, 1):
        offsets.append(len(out))
        out += b'%d 0 obj\n' % number + body + b'\nendobj\n'
    start = len(out)
    out += b'xref\n0 %d\n0000000000 65535 f \n' % (len(objects) + 1)
    for offset in offsets:
        out += b'%010d 00000 n \n' % offset
    out += b'trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n' % (len(objects) + 1, start)
    return bytes(out)


def coverage(page):
    """The coverage of the pixels of a page, row after row."""
    bitmap = page.render(scale=1, grayscale=True)
    if bitmap.width != SIZE or bitmap.height != SIZE or bitmap.n_channels != 1:
        raise SystemExit('the page is not %d by %d grey pixels' % (SIZE, SIZE))
    return [255 - bitmap.buffer[y * bitmap.stride + x] for y in range(SIZE) for x in range(SIZE)]


def numbers(values, sep=', '):
    return sep.join('%g' % value if sep == ' ' else repr(float(value)) for value in values)


def main():
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    with tempfile.TemporaryDirectory() as tmp:
        path = os.path.join(tmp, 'strokes.pdf')
        with open(path, 'wb') as out:
            out.write(document())
        pdf = pypdfium2.PdfDocument(path)
        masks = [coverage(pdf[number]) for number in range(len(CASES))]
        pdf.close()
    lines = ['// Generated by scripts/gen-vector-stroke-vectors.py -- do not edit by hand.',
             '// Strokes and the coverage of their pixels. The script tells the form of',
             '// a case.', '',
             'pub const SIZE: i32 = %d;' % SIZE, '',
             'pub struct Case { matrix: f64[], width: f64, cap: i32, join: i32, limit: f64, dashes: f64[], phase: f64, '
             'verbs: i32[], points: f64[], slack: i32, coverage: i32[] }', '',
             'pub function cases(): Case[] {', '  return [']
    for (matrix, width, cap, join, limit, dashes, phase, (verbs, points), slack), mask in zip(CASES, masks):
        lines.append('    Case { matrix: [%s], width: %s, cap: %d, join: %d, limit: %s, dashes: [%s], phase: %s, verbs: [%s], '
                     'points: [%s], slack: %d, coverage: [%s] },'
                     % (numbers(matrix), float(width), cap, join, float(limit), numbers(dashes), float(phase),
                        ', '.join(map(str, verbs)), numbers(points), slack, ', '.join(map(str, mask))))
    lines += ['  ];', '}', '']
    with open(os.path.join(root, 'tests', 'stdlib', 'vector_stroke_vectors.fern'), 'w') as out:
        out.write('\n'.join(lines))


if __name__ == '__main__':
    main()
