#!/usr/bin/env python3
"""Write tests/stdlib/fax_vectors.fern: fax data for the tests of std/fax,
and the rows of each picture.

Run:  python3 scripts/gen-fax-vectors.py

The script needs Pillow with libtiff. The file in the repository is from
Pillow 13.0.0 and libtiff 4.7.2.

The script makes each picture itself, and libtiff encodes it. The test
decodes the data of libtiff and compares the rows with the picture.

- `short` has a white run and a black run of each length from 0 to 129
  pixels. Thus the data have each code that ends a run.
- `long` has a white run and a black run of each multiple of 64 pixels to
  2688 pixels, and of some lengths around them. Thus the data have each
  make-up code.
- `wide` has runs that are longer than 2560 pixels two times.

The other pictures are for the modes and for the ends of a row:

- `shifts` has rows that change a small quantity from one row to the
  next. Thus the data have each code of a mode.
- `text` has letters.
- `edges` has rows that start with a black pixel, rows of one color, and
  rows where each pixel has a different color from the pixel before it.
- `one` has rows of one pixel.
- `dense` and `bytes` have runs of 1 to 3 pixels. A row of `dense` ends in
  a part of a byte, and a row of `bytes` ends at a byte.
- `page` has the 1728 pixels of a fax page, with long runs.

Each picture has the six forms that libtiff writes:

- `g4`: the scheme of Group 4.
- `g3`: the one-dimensional scheme of Group 3, with an end-of-line code
  before each row.
- `g3_fill`: the same, and each end-of-line code ends at the end of a byte.
- `g3_2d` and `g3_2d_fill`: the two-dimensional scheme of Group 3.
- `rle`: the one-dimensional scheme with no end-of-line code. Each row
  starts at the first bit of a byte.
"""
import base64
import io
import os
import random
import zlib

from PIL import Image, ImageDraw

OUT = os.path.join(os.path.dirname(__file__), '..', 'tests', 'stdlib', 'fax_vectors.fern')

# The name of a form, the compression of libtiff, the T4Options tag, the
# scheme of std/fax, and whether each row starts at a byte.
FORMS = [
    ('g4', 'group4', None, 'TwoD', False),
    ('g3', 'group3', 0, 'OneD', False),
    ('g3_fill', 'group3', 4, 'OneD', False),
    ('g3_2d', 'group3', 1, 'Mixed', False),
    ('g3_2d_fill', 'group3', 5, 'Mixed', False),
    ('rle', 'tiff_ccitt', None, 'OneD', True),
]


def row_of(columns, runs):
    """A row from run lengths: white first, then black. The pixels after
    the runs are white."""
    row = []
    black = 0
    for run in runs:
        row += [black] * run
        black ^= 1
    return (row + [0] * columns)[:columns]


def short_picture():
    columns = 140
    return columns, [row_of(columns, [white, 129 - white]) for white in range(130)]


def long_picture():
    lengths = [64 * k for k in range(2, 43)]
    for k in (2, 27, 28, 40, 42):
        lengths += [64 * k - 1, 64 * k + 1]
    lengths.sort()
    pairs = list(zip(lengths, reversed(lengths)))
    columns = max(white + black for white, black in pairs) + 10
    return columns, [row_of(columns, pair) for pair in pairs]


def wide_picture():
    columns = 5400
    return columns, [row_of(columns, runs) for runs in ([columns], [0, columns], [2600, 2700], [0, 2561, 2839])]


def dense_picture(columns, seed):
    """Rows with short runs. Each second row starts or ends with a black
    pixel."""
    rng = random.Random(seed)
    rows = []
    for y in range(10):
        runs = [y & 1 ^ 1]
        while sum(runs) < columns:
            runs.append(rng.choice([1, 1, 1, 2, 2, 3]))
        row = row_of(columns, runs)
        row[-1] = y >> 1 & 1
        rows.append(row)
    return columns, rows


def shifts_picture():
    rng = random.Random(7)
    columns = 211
    changes = sorted(rng.sample(range(1, columns), 24))
    rows = []
    for _ in range(160):
        row = [0] * columns
        for k in range(0, len(changes) - 1, 2):
            for x in range(changes[k], changes[k + 1]):
                row[x] = 1
        rows.append(row)
        moved = set()
        for c in changes:
            c += rng.choice([-3, -2, -1, 0, 0, 0, 1, 2, 3])
            if 0 <= c < columns:
                moved.add(c)
        roll = rng.random()
        if roll < 0.25:
            start = rng.randrange(columns - 12)
            moved |= {start, start + rng.randrange(1, 12)}
        elif roll < 0.5 and len(moved) > 4:
            drop = rng.randrange(len(moved) - 1)
            ordered = sorted(moved)
            moved -= {ordered[drop], ordered[drop + 1]}
        changes = sorted(moved)
    return columns, rows


def text_picture():
    im = Image.new('1', (300, 44), 0)
    draw = ImageDraw.Draw(im)
    draw.text((3, 2), 'Fern reads fax data: T.4 and T.6', fill=1)
    draw.text((9, 16), 'ABCDEFGHIJKLMNOPQRSTUVWXYZ 0123456789', fill=1)
    draw.text((1, 30), 'the quick brown fox jumps over the lazy dog', fill=1)
    px = im.load()
    return im.width, [[1 if px[x, y] else 0 for x in range(im.width)] for y in range(im.height)]


def edges_picture():
    columns = 67
    rows = [
        [1] * columns,
        [0] * columns,
        [x & 1 for x in range(columns)],
        [1 - (x & 1) for x in range(columns)],
        [1] * 3 + [0] * 60 + [1] * 4,
        [1] * columns,
        [1] * columns,
        [0] * 66 + [1],
        [1] + [0] * 66,
        [1 - (x & 1) for x in range(columns)],
        [x & 1 for x in range(columns)],
        [0] * columns,
    ]
    return columns, rows


def one_picture():
    return 1, [[v] for v in (0, 1, 1, 0, 1, 0, 0, 1)]


def page_picture():
    rng = random.Random(11)
    columns = 1728
    rows = []
    for y in range(40):
        runs = []
        left = columns
        while left > 0:
            run = min(left, rng.choice([0, 1, 2, 5, 63, 64, 65, 300, 900, 1728]))
            runs.append(run)
            left -= run
        row = row_of(columns, runs)
        rows.append(row)
        if y % 3 == 0:
            rows.append(row)
    return columns, rows


def encoded(columns, rows, compression, options):
    """The one strip of the TIFF file that libtiff writes for the picture."""
    im = Image.new('1', (columns, len(rows)), 0)
    px = im.load()
    for y, row in enumerate(rows):
        for x, black in enumerate(row):
            if black:
                px[x, y] = 1
    info = {278: len(rows)}
    if options is not None:
        info[292] = options
    out = io.BytesIO()
    im.save(out, format='TIFF', compression=compression, tiffinfo=info)
    raw = out.getvalue()
    tags = Image.open(io.BytesIO(raw)).tag_v2
    assert len(tags[273]) == 1, 'more than one strip'
    assert tags[262] == 1 and tags.get(266, 1) == 1, 'a different bit sequence'
    return raw[tags[273][0]:tags[273][0] + tags[279][0]]


def packed(columns, rows):
    """The rows as std/fax gives them: a white pixel is a 1 bit, and the
    bits after the last pixel are white."""
    out = bytearray()
    for row in rows:
        bits = [1 - black for black in row] + [1] * (-columns % 8)
        for k in range(0, len(bits), 8):
            out.append(int(''.join(map(str, bits[k:k + 8])), 2))
    return bytes(out)


def b64(data):
    return base64.b64encode(data).decode('ascii')


def main():
    pictures = [
        ('short', short_picture()),
        ('long', long_picture()),
        ('wide', wide_picture()),
        ('shifts', shifts_picture()),
        ('text', text_picture()),
        ('edges', edges_picture()),
        ('one', one_picture()),
        ('dense', dense_picture(61, 3)),
        ('bytes', dense_picture(64, 5)),
        ('page', page_picture()),
    ]
    lines = [
        '// Generated by scripts/gen-fax-vectors.py -- do not edit by hand.',
        '// Fax data for the tests of std/fax, in base64, as libtiff writes them.',
        '',
        'import "std/fax";',
        '',
        '// A picture: the count of the pixels of a row, the count of the rows, and',
        '// the rows as std/fax gives them, as a zlib stream in base64.',
        'pub struct Picture { name: string, columns: i32, rows: i32, want: string }',
        '',
        '// The data of the picture `picture` in one form.',
        'pub struct Case { picture: i32, form: string, scheme: fax.Scheme, aligned: boolean, data: string }',
        '',
        'pub function pictures(): Picture[] {',
        '  return [',
    ]
    for name, (columns, rows) in pictures:
        assert all(len(row) == columns for row in rows), name
        lines.append('    Picture { name: "%s", columns: %d, rows: %d, want: "%s" },' % (
            name, columns, len(rows), b64(zlib.compress(packed(columns, rows), 9))))
    lines += ['  ];', '}', '', 'pub function cases(): Case[] {', '  return [']
    for index, (name, (columns, rows)) in enumerate(pictures):
        for form, compression, options, scheme, aligned in FORMS:
            data = encoded(columns, rows, compression, options)
            lines.append('    Case { picture: %d, form: "%s", scheme: fax.%s, aligned: %s, data: "%s" },' % (
                index, form, scheme, 'true' if aligned else 'false', b64(data)))
    lines += ['  ];', '}']
    with open(OUT, 'w') as out:
        out.write('\n'.join(lines) + '\n')


if __name__ == '__main__':
    main()
