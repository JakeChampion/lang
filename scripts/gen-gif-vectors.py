#!/usr/bin/env python3
"""Write tests/stdlib/gif_vectors.fern: GIF files for the tests of the
decoder of std/gif, and the canvases that each file gives.

Run:  python3 scripts/gen-gif-vectors.py

The script needs Pillow. The file in the repository is from Pillow
13.0.0.

The script writes each file itself, so that a file can have the parts
that an encoder does not usually write: a table of codes that is full,
sub-blocks of one byte, an image that is partly off the canvas, and
an index with no color.

`canvases` is a second decoder. It follows the rules in the contracts
of std/gif, and it gives the canvas after each frame. A case has the
size of the canvas, the loop count, and the time and the CRC-32 of the
canvas of each frame.

Pillow reads each file also. For a file with one image that covers the
canvas, the pixels of Pillow that are not transparent must be the
pixels of `canvases`. Pillow gives the color of the transparent index
to a transparent pixel, and `canvases` gives 0 to each of its bytes.
"""
import base64
import io
import os
import random
import zlib

from PIL import Image

OUT = os.path.join(os.path.dirname(__file__), '..', 'tests', 'stdlib', 'gif_vectors.fern')


def le16(v):
    return bytes([v & 255, v >> 8])


def lzw(indices, lit, clears=True, end=True):
    """The LZW data of `indices`. With `clears`, a full table gets the
    clear code. With no `end`, the data has no end code."""
    clear = 1 << lit
    out = bytearray()
    state = {'acc': 0, 'n': 0, 'width': lit + 1}

    def emit(code):
        state['acc'] |= code << state['n']
        state['n'] += state['width']
        while state['n'] >= 8:
            out.append(state['acc'] & 255)
            state['acc'] >>= 8
            state['n'] -= 8

    table = {}
    following = clear + 2

    def grow():
        if following > 1 << state['width'] and state['width'] < 12:
            state['width'] += 1

    emit(clear)
    w = (indices[0],)
    for k in indices[1:]:
        if w + (k,) in table:
            w = w + (k,)
            continue
        emit(table[w] if len(w) > 1 else w[0])
        if following < 4096:
            table[w + (k,)] = following
            following += 1
            grow()
        elif clears:
            emit(clear)
            table = {}
            following = clear + 2
            state['width'] = lit + 1
        w = (k,)
    emit(table[w] if len(w) > 1 else w[0])
    if following < 4096:
        following += 1
        grow()
    if end:
        emit(clear + 1)
    if state['n'] > 0:
        out.append(state['acc'] & 255)
    return bytes(out)


def blocks(data, size=255):
    out = bytearray()
    for at in range(0, len(data), size):
        part = data[at:at + size]
        out.append(len(part))
        out += part
    out.append(0)
    return bytes(out)


def table_bits(colors):
    bits = 1
    while 1 << bits < len(colors):
        bits += 1
    return bits


def table_bytes(colors):
    out = bytearray()
    for k in range(1 << table_bits(colors)):
        out += bytes(colors[k] if k < len(colors) else (0, 0, 0))
    return bytes(out)


def screen(width, height, colors=None, version=b'GIF89a'):
    flags = 0 if colors is None else 128 | table_bits(colors) - 1
    return version + le16(width) + le16(height) + bytes([flags, 0, 0]) + (b'' if colors is None else table_bytes(colors))


def control(dispose=0, delay=0, transparent=None):
    flags = dispose << 2 | (0 if transparent is None else 1)
    return bytes([0x21, 0xf9, 4, flags]) + le16(delay) + bytes([transparent or 0, 0])


def loops(count, name=b'NETSCAPE2.0'):
    return bytes([0x21, 0xff, 11]) + name + bytes([3, 1]) + le16(count) + b'\0'


def image(left, top, width, height, data, lit, interlaced=False, colors=None, size=255):
    flags = (64 if interlaced else 0) | (0 if colors is None else 128 | table_bits(colors) - 1)
    head = b'\x2c' + le16(left) + le16(top) + le16(width) + le16(height) + bytes([flags])
    return head + (b'' if colors is None else table_bytes(colors)) + bytes([lit]) + blocks(data, size)


def interlace(rows):
    """The rows of an image in the order that an interlaced image has."""
    order = list(range(0, len(rows), 8)) + list(range(4, len(rows), 8)) + list(range(2, len(rows), 4)) + list(range(1, len(rows), 2))
    return [rows[y] for y in order]


def flat(rows):
    return [i for row in rows for i in row]


def unlzw(data, lit, count):
    """The first `count` indices of the LZW data `data`."""
    clear = 1 << lit
    out = []
    acc = n = at = 0
    width = lit + 1
    table = [(c,) for c in range(clear)] + [(), ()]
    old = None
    while len(out) < count:
        while n < width:
            acc |= data[at] << n
            n += 8
            at += 1
        code = acc & (1 << width) - 1
        acc >>= width
        n -= width
        if code == clear:
            table = table[:clear + 2]
            width = lit + 1
            old = None
            continue
        assert code != clear + 1
        if old is None:
            entry = table[code]
        elif code < len(table):
            entry = table[code]
        else:
            assert code == len(table)
            entry = table[old] + table[old][:1]
        if old is not None and len(table) < 4096:
            table.append(table[old] + entry[:1])
            if len(table) == 1 << width and width < 12:
                width += 1
        out += entry
        old = code
    return out[:count]


def sub_blocks(file, at):
    data = bytearray()
    while file[at] != 0:
        data += file[at + 1:at + 1 + file[at]]
        at += 1 + file[at]
    return bytes(data), at + 1


def color_table(file, at, flags):
    count = 2 << (flags & 7) if flags & 128 else 0
    return [tuple(file[at + 3 * k:at + 3 * k + 3]) for k in range(count)], at + 3 * count


def canvases(file):
    """The size of the canvas, the loop count, and the time and the
    canvas of each frame of `file`."""
    width, height = file[6] | file[7] << 8, file[8] | file[9] << 8
    globals_, at = color_table(file, 13, file[10])
    canvas = [(0, 0, 0, 0)] * (width * height)
    frames = []
    count = -1
    dispose, delay, transparent = 0, 0, None
    while at < len(file) and file[at] != 0x3b:
        if file[at] == 0x21:
            if file[at + 1] == 0xf9:
                flags = file[at + 3]
                dispose = flags >> 2 & 7
                delay = file[at + 4] | file[at + 5] << 8
                transparent = file[at + 6] if flags & 1 else None
            if file[at + 1] == 0xff and file[at + 3:at + 14] in (b'NETSCAPE2.0', b'ANIMEXTS1.0'):
                count = file[at + 16] | file[at + 17] << 8
            _, at = sub_blocks(file, at + 2)
            continue
        assert file[at] == 0x2c
        left, top = file[at + 1] | file[at + 2] << 8, file[at + 3] | file[at + 4] << 8
        w, h = file[at + 5] | file[at + 6] << 8, file[at + 7] | file[at + 8] << 8
        flags = file[at + 9]
        locals_, at = color_table(file, at + 10, flags)
        colors = locals_ or globals_
        lit = file[at]
        data, at = sub_blocks(file, at + 1)
        indices = unlzw(data, lit, w * h)
        lines = list(range(h))
        if flags & 64:
            lines = interlace(lines)
        before = list(canvas)
        for row, line in enumerate(lines):
            for x in range(w):
                i = indices[row * w + x]
                if top + line < height and left + x < width and i != transparent and i < len(colors):
                    canvas[(top + line) * width + left + x] = colors[i] + (255,)
        frames.append((delay * 10, list(canvas)))
        if dispose == 2:
            for y in range(top, min(top + h, height)):
                for x in range(left, min(left + w, width)):
                    canvas[y * width + x] = (0, 0, 0, 0)
        if dispose == 3:
            canvas = before
        dispose, delay, transparent = 0, 0, None
    return width, height, count, frames


def checked_with_pillow(file, pixels):
    """Compare the one canvas `pixels` of `file` with the pixels that
    Pillow gives, where they are not transparent."""
    raw = Image.open(io.BytesIO(file)).convert('RGBA').tobytes()
    got = [tuple(raw[at:at + 4]) for at in range(0, len(raw), 4)]
    assert len(got) == len(pixels)
    for a, b in zip(got, pixels):
        assert a[3] == b[3] and (b[3] == 0 or a == b), (a, b)


GREYS = [(k, k, k) for k in range(256)]
FOUR = [(255, 0, 0), (0, 255, 0), (0, 0, 255), (255, 255, 255)]
TWO = [(0, 0, 0), (255, 255, 255)]


def rows_of(width, height, value):
    return [[value(x, y) for x in range(width)] for y in range(height)]


def still(width, height, colors, rows, lit, **more):
    """A file with one image that covers the canvas."""
    return screen(width, height, colors) + image(0, 0, width, height, lzw(flat(rows), lit), lit, **more) + b';'


def cases():
    out = []
    checks = set()

    def add(name, file, pillow=False):
        out.append((name, file))
        if pillow:
            checks.add(name)

    stripes = rows_of(4, 3, lambda x, y: (x + y) % 2)
    add('two colors', still(4, 3, TWO, stripes, 2), True)
    add('256 colors', still(16, 16, GREYS, rows_of(16, 16, lambda x, y: 16 * y + x), 8), True)
    add('one color in each pixel', still(9, 7, FOUR, rows_of(9, 7, lambda x, y: 2), 2), True)
    for height in (1, 2, 3, 4, 5, 8, 9, 10, 17):
        rows = rows_of(3, height, lambda x, y: (x + 3 * y) % 4)
        file = screen(3, height, FOUR) + image(0, 0, 3, height, lzw(flat(interlace(rows)), 2), 2, interlaced=True) + b';'
        add('an interlaced image of %d rows' % height, file, True)
    add('a local color table and no global color table',
        screen(4, 3) + image(0, 0, 4, 3, lzw(flat(stripes), 2), 2, colors=FOUR) + b';', True)
    add('a local color table before the global color table',
        screen(4, 3, TWO) + image(0, 0, 4, 3, lzw(flat(stripes), 2), 2, colors=FOUR) + b';', True)
    add('a file of the version 87a',
        screen(4, 3, TWO, b'GIF87a') + image(0, 0, 4, 3, lzw(flat(stripes), 2), 2) + b';', True)
    add('a transparent index',
        screen(4, 3, FOUR) + control(transparent=1) + image(0, 0, 4, 3, lzw(flat(stripes), 2), 2) + b';', True)
    add('an index with no color',
        screen(4, 3, FOUR) + image(0, 0, 4, 3, lzw(flat(rows_of(4, 3, lambda x, y: x + y)), 3), 3) + b';')
    add('no color table', screen(4, 3) + image(0, 0, 4, 3, lzw(flat(stripes), 2), 2) + b';')
    add('an image that is partly off the canvas',
        screen(4, 3, FOUR) + image(2, 1, 4, 3, lzw(flat(rows_of(4, 3, lambda x, y: (x + y) % 3)), 2), 2) + b';')
    add('an image that is off the canvas',
        screen(4, 3, FOUR) + image(4, 3, 2, 2, lzw([1, 1, 1, 1], 2), 2) + b';')
    add('an image of no pixels', screen(4, 3, FOUR) + image(1, 1, 0, 0, lzw([0], 2), 2) + b';')
    noise = random.Random(7)
    grain = rows_of(200, 150, lambda x, y: noise.randrange(8))
    assert lzw(flat(grain), 3) != lzw(flat(grain), 3, clears=False)
    add('a table of codes that becomes full', still(200, 150, GREYS, grain, 3), True)
    add('a full table of codes with no clear code',
        screen(200, 150, GREYS) + image(0, 0, 200, 150, lzw(flat(grain), 3, clears=False), 3) + b';', True)
    add('sub-blocks of one byte',
        screen(16, 16, GREYS) + image(0, 0, 16, 16, lzw(flat(rows_of(16, 16, lambda x, y: 16 * y + x)), 8), 8, size=1) + b';', True)
    add('more indices than the rectangle',
        screen(4, 3, FOUR) + image(0, 0, 4, 3, lzw(flat(rows_of(4, 5, lambda x, y: (x * y) % 4)), 2), 2) + b';')
    add('data with no end code',
        screen(4, 3, FOUR) + image(0, 0, 4, 3, lzw(flat(stripes), 2, end=False), 2) + b';')
    skipped = bytes([0x21, 0xfe]) + blocks(b'a comment') + bytes([0x21, 0x01]) + blocks(bytes(12) + b'text') + bytes([0x21, 0xff, 11]) + b'XMP DataXMP' + blocks(b'more')
    add('extensions that the decoder does not use',
        screen(4, 3, FOUR) + skipped + image(0, 0, 4, 3, lzw(flat(stripes), 2), 2) + skipped + b';', True)
    add('no trailer', screen(4, 3, FOUR) + image(0, 0, 4, 3, lzw(flat(stripes), 2), 2))
    back = lzw(flat(rows_of(6, 5, lambda x, y: (x + y) % 3)), 2)
    patch = lzw(flat(rows_of(3, 2, lambda x, y: 3 if x == y else 1)), 2)
    moving = screen(6, 5, FOUR) + loops(3)
    moving += control(dispose=1, delay=7) + image(0, 0, 6, 5, back, 2)
    moving += control(dispose=2, delay=12, transparent=1) + image(1, 1, 3, 2, patch, 2)
    moving += control(dispose=3, delay=0) + image(2, 2, 3, 2, patch, 2)
    moving += control(dispose=0, delay=65535, transparent=3) + image(4, 4, 3, 2, patch, 2, colors=TWO)
    moving += image(0, 3, 3, 2, patch, 2, interlaced=True)
    add('frames with each disposal method', moving + b';')
    add('a loop count of 0', screen(2, 1, TWO) + loops(0) + image(0, 0, 2, 1, lzw([0, 1], 2), 2) + image(0, 0, 2, 1, lzw([1, 0], 2), 2) + b';')
    add('the ANIMEXTS1.0 extension', screen(2, 1, TWO) + loops(65535, b'ANIMEXTS1.0') + image(0, 0, 2, 1, lzw([0, 1], 2), 2) + b';')
    add('a first frame that goes back to the canvas before it',
        screen(3, 2, FOUR) + control(dispose=3) + image(0, 0, 3, 2, patch, 2) + image(0, 0, 1, 1, lzw([2], 2), 2) + b';')
    return out, checks


def wanted(file, pillow):
    width, height, count, frames = canvases(file)
    if pillow:
        assert len(frames) == 1
        checked_with_pillow(file, frames[0][1])
    parts = ['%dx%d loops %d' % (width, height, count)]
    for delay, canvas in frames:
        parts.append('%dms %d' % (delay, zlib.crc32(bytes(b for pixel in canvas for b in pixel))))
    return ', '.join(parts)


def main():
    lines = ['// Generated by scripts/gen-gif-vectors.py -- do not edit by hand.',
             '// GIF files for the tests of the decoder of std/gif, in base64. `want`',
             '// has the size of the canvas, the loop count, and the time and the',
             '// CRC-32 of the canvas of each frame.',
             '',
             'pub struct Case { name: string, file: string, want: string }',
             '',
             'pub function cases(): Case[] {',
             '  return [']
    all_cases, checks = cases()
    for name, file in all_cases:
        lines.append('    Case { name: "%s", file: "%s", want: "%s" },' % (name, base64.b64encode(file).decode(), wanted(file, name in checks)))
    lines += ['  ];', '}', '']
    with open(OUT, 'w') as f:
        f.write('\n'.join(lines))


if __name__ == '__main__':
    main()
