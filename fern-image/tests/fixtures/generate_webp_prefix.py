"""Build VP8L streams with normal prefix codes and verify each one with libwebp through Pillow."""

import argparse
import heapq
import io
from pathlib import Path
import struct

from PIL import Image

ORDER = [17, 18, 0, 1, 2, 3, 4, 5, 16, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15]


class Bits:
    def __init__(self):
        self.bits = []

    def put(self, value, width):
        self.bits.extend(value >> i & 1 for i in range(width))

    def code(self, table, symbol):
        code, length = table[symbol]
        self.bits.extend(code >> i & 1 for i in reversed(range(length)))

    def payload(self):
        bits = self.bits + [0] * (-len(self.bits) % 8)
        return bytes(sum(bits[i + k] << k for k in range(8)) for i in range(0, len(bits), 8))


def huffman_lengths(counts, limit):
    """Return complete code lengths for the symbols with a nonzero count."""
    used = [s for s, n in counts.items() if n]
    if len(used) == 1:
        return {used[0]: 1}
    heap = [(counts[s], s, [s]) for s in sorted(used)]
    heapq.heapify(heap)
    depth = {s: 0 for s in used}
    while len(heap) > 1:
        a, ka, sa = heapq.heappop(heap)
        b, kb, sb = heapq.heappop(heap)
        for s in sa + sb:
            depth[s] += 1
        heapq.heappush(heap, (a + b, min(ka, kb), sa + sb))
    assert max(depth.values()) <= limit
    return depth


def canonical(lengths):
    """Map each symbol to its canonical (code, length). A lone symbol uses zero bits."""
    used = sorted((n, s) for s, n in lengths.items() if n)
    if not used:
        return {}
    if len(used) == 1:
        return {used[0][1]: (0, 0)}
    table, code, previous = {}, 0, used[0][0]
    for n, s in used:
        code <<= n - previous
        previous = n
        table[s] = (code, n)
        code += 1
    return table


def tokens(lengths, size, repeat):
    """Code-length tokens as (symbol, extra value, extra width)."""
    values = [lengths.get(s, 0) for s in range(size)]
    out, i, previous = [], 0, 8
    while i < size:
        value = values[i]
        run = 1
        while i + run < size and values[i + run] == value:
            run += 1
        if repeat and value == 0 and run >= 11:
            k = min(run, 138)
            out.append((18, k - 11, 7))
        elif repeat and value == 0 and run >= 3:
            k = min(run, 10)
            out.append((17, k - 3, 3))
        elif repeat and value and value == previous and run >= 3:
            k = min(run, 6)
            out.append((16, k - 3, 2))
        else:
            k = 1
            out.append((value, 0, 0))
            if value:
                previous = value
        i += k
    return out


def normal_code(w, lengths, size, repeat=True, trim=False):
    """Write a normal prefix code and return its symbol table."""
    seq = tokens(lengths, size, repeat)
    if trim:
        while seq and seq[-1][0] in (0, 17, 18):
            seq.pop()
    counts = {}
    for symbol, _, _ in seq:
        counts[symbol] = counts.get(symbol, 0) + 1
    clc = canonical(huffman_lengths(counts, 7))
    clc_lengths = huffman_lengths(counts, 7)
    last = max(ORDER.index(s) for s in clc_lengths)
    count = max(4, last + 1)
    w.put(0, 1)
    w.put(count - 4, 4)
    for s in ORDER[:count]:
        w.put(clc_lengths.get(s, 0), 3)
    if trim:
        w.put(1, 1)
        nbits = next(n for n in range(2, 17, 2) if len(seq) - 2 < 1 << n)
        w.put((nbits - 2) // 2, 3)
        w.put(len(seq) - 2, nbits)
    else:
        w.put(0, 1)
    for symbol, extra, width in seq:
        w.code(clc, symbol)
        w.put(extra, width)
    return canonical(lengths)


def simple_zero(w):
    """A simple code with the single symbol zero."""
    w.put(1, 1)
    w.put(0, 1)
    w.put(0, 1)
    w.put(0, 1)


def simple(w, first, second=None):
    """A simple code. libwebp ignores a symbol outside the alphabet and merges a repeated one."""
    w.put(1, 1)
    w.put(0 if second is None else 1, 1)
    w.put(1 if first > 1 else 0, 1)
    w.put(first, 8 if first > 1 else 1)
    if second is not None:
        w.put(second, 8)


def simple_merge(w):
    # Green repeats symbol 9, and the distance code also names symbol 100 of 40.
    rows = [[(0, 9, 0, 255)] * 3]
    w.put(0, 3)
    simple(w, 9, 9)
    simple(w, 0)
    simple(w, 0)
    simple(w, 255)
    simple(w, 3, 100)
    return rows


def header(w, width, height):
    w.put(0x2F, 8)
    w.put(width - 1, 14)
    w.put(height - 1, 14)
    w.put(1, 1)
    w.put(0, 3)


def frequencies(values):
    counts = {}
    for v in values:
        counts[v] = counts.get(v, 0) + 1
    return counts


def literal_image(w, rows, options):
    """Write one prefix-code group and the literal ARGB pixels of rows."""
    flat = [p for row in rows for p in row]
    tables = []
    for channel, size in [(1, 280), (0, 256), (2, 256), (3, 256)]:
        lengths = options.get(channel) or huffman_lengths(frequencies(p[channel] for p in flat), 15)
        repeat, trim = options.get('repeat', True), channel in options.get('trim', ())
        tables.append(normal_code(w, lengths, size, repeat, trim))
    simple_zero(w)
    for p in flat:
        for table, channel in zip(tables, [1, 0, 2, 3]):
            w.code(table, p[channel])


def riff(payload):
    chunk = b'VP8L' + struct.pack('<I', len(payload)) + payload + b'\0' * (len(payload) & 1)
    return b'RIFF' + struct.pack('<I', 4 + len(chunk)) + b'WEBP' + chunk


def decode(payload):
    with Image.open(io.BytesIO(riff(payload))) as image:
        return image.size, image.convert('RGBA').tobytes()


def accepted(name, width, height, build):
    w = Bits()
    header(w, width, height)
    rows = build(w)
    payload = w.payload()
    size, data = decode(payload)
    assert size == (width, height), name
    assert data == bytes(c for row in rows for p in row for c in p), name
    return (name, payload, data, width, height, '')


def rejected(name, width, height, build, error):
    w = Bits()
    header(w, width, height)
    build(w)
    payload = w.payload()
    try:
        decode(payload)
    except (OSError, SyntaxError, ValueError):
        return (name, payload, b'', width, height, error)
    raise AssertionError(f'libwebp accepted {name}')


def gradient(w):
    rows = [[((x * 37 + y) % 256, (x + y) % 5 * 50, 200 if x % 3 else 17, 255 if y else 128) for x in range(7)] for y in range(3)]
    w.put(0, 1)  # no transform
    w.put(0, 1)  # no color cache
    w.put(0, 1)  # no meta prefix codes
    literal_image(w, rows, {})
    return rows


def every_red(w):
    # 256 red values at length 8. Code 16 repeats the initial previous length 8.
    rows = [[(y * 16 + x, (x * y) % 3, 9, 255) for x in range(16)] for y in range(16)]
    w.put(0, 3)
    literal_image(w, rows, {0: {s: 8 for s in range(256)}})
    return rows


def trimmed(w):
    # Each tree stops early through max_symbol instead of coding trailing zeros.
    rows = [[(x * 3, x % 2 * 7, 1 + x % 3, 255) for x in range(9)]]
    w.put(0, 3)
    literal_image(w, rows, {'trim': (0, 1, 2, 3), 'repeat': False})
    return rows


def lone_symbol(w):
    # A normal tree with one used length codes its symbol with zero bits.
    rows = [[(5, 100, 9 + x, 255) for x in range(4)] for _ in range(2)]
    w.put(0, 3)
    literal_image(w, rows, {1: {100: 3}, 0: {5: 1}, 3: {255: 7}})
    return rows


def palette(w):
    colors = [(10, 20, 30, 255), (200, 0, 0, 255), (0, 220, 0, 128), (1, 2, 3, 4), (90, 91, 92, 255)]
    indices = [[(x + y * 2) % 5 for x in range(5)] for y in range(3)]
    w.put(1, 1)
    w.put(3, 2)
    w.put(len(colors) - 1, 8)
    deltas, previous = [], (0, 0, 0, 0)
    for c in colors:
        deltas.append(tuple((c[k] - previous[k]) % 256 for k in range(4)))
        previous = c
    w.put(0, 1)  # palette image: no color cache
    literal_image(w, [deltas], {})
    w.put(0, 1)
    # Five entries pack two four-bit indices into each green sample.
    packed = []
    for row in indices:
        out = []
        for x in range(0, len(row), 2):
            pair = row[x] | (row[x + 1] << 4 if x + 1 < len(row) else 0)
            out.append((0, pair, 0, 255))
        packed.append(out)
    w.put(0, 1)
    w.put(0, 1)
    literal_image(w, packed, {})
    return [[colors[i] for i in row] for row in indices]


def bad_tree(lengths):
    def build(w):
        w.put(0, 3)
        normal_code(w, {0: 1}, 280)
        normal_code(w, lengths, 256)
        for _ in range(3):
            simple_zero(w)
        w.put(0, 8)
    return build


def copy_symbol(w):
    # Green symbol 256 starts an LZ77 copy.
    w.put(0, 3)
    green = normal_code(w, {7: 1, 256: 1}, 280)
    for _ in range(4):
        simple_zero(w)
    w.code(green, 7)
    w.code(green, 256)
    w.put(0, 8)


def repeat_overflow(w):
    # Code 18 asks for 138 zeros after symbol 200 of a 256-symbol alphabet.
    w.put(0, 3)
    simple_zero(w)
    w.put(0, 1)
    w.put(0, 4)
    clc = {0: 1, 18: 1}
    for s in ORDER[:4]:
        w.put(clc.get(s, 0), 3)
    w.put(0, 1)
    table = canonical(clc)
    for _ in range(200):
        w.code(table, 0)
    w.code(table, 18)
    w.put(127, 7)
    w.put(0, 64)


def large_max_symbol(w):
    # max_symbol 2 + 300 exceeds the 256-symbol red alphabet.
    w.put(0, 3)
    simple_zero(w)
    w.put(0, 1)
    w.put(0, 4)
    for s in ORDER[:4]:
        w.put({0: 1, 1: 1}.get(s, 0), 3)
    w.put(1, 1)
    w.put(4, 3)
    w.put(300, 10)
    w.put(0, 64)


def cases():
    return [
        accepted('gradient', 7, 3, gradient),
        accepted('every_red', 16, 16, every_red),
        accepted('trimmed', 9, 1, trimmed),
        accepted('lone_symbol', 4, 2, lone_symbol),
        accepted('palette', 5, 3, palette),
        accepted('simple_merge', 3, 1, simple_merge),
        rejected('incomplete', 1, 1, bad_tree({0: 1, 1: 2}), 'InvalidCode'),
        rejected('oversubscribed', 1, 1, bad_tree({0: 1, 1: 1, 2: 1}), 'InvalidCode'),
        rejected('empty', 1, 1, bad_tree({}), 'InvalidCode'),
        rejected('copy', 2, 1, copy_symbol, 'Unsupported'),
        rejected('repeat_overflow', 1, 1, repeat_overflow, 'InvalidCode'),
        rejected('large_max_symbol', 1, 1, large_max_symbol, 'InvalidCode'),
    ]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true')
    options = parser.parse_args()
    rows = cases()
    lines = ['// Generated by generate_webp_prefix.py. Each stream was checked with libwebp.',
             'import "std/hex";', '',
             'pub struct Case { name: string, encoded: u8[], expected: u8[], width: i32, height: i32, error: string }', '',
             'pub function count(): i32 {', f'  return {len(rows)};', '}', '',
             'pub function get(index: i32): Case {',
             '  let (name, data, pixels, width, height, error) = match (index) {']
    for index, (name, payload, data, width, height, error) in enumerate(rows):
        lines.append(f'    {index} => ("{name}", "{payload.hex()}", "{data.hex()}", {width}, {height}, "{error}"),')
    lines.extend(['    _ => ("", "", "", 0, 0, ""),', '  };',
                  '  let Ok(encoded) = hex.decode(data) else {',
                  '    return Case { name: name, encoded: [], expected: [], width: 0, height: 0, error: error };', '  };',
                  '  let Ok(expected) = hex.decode(pixels) else {',
                  '    return Case { name: name, encoded: [], expected: [], width: 0, height: 0, error: error };', '  };',
                  '  return Case { name: name, encoded: encoded, expected: expected, width: width, height: height, error: error };',
                  '}', ''])
    source = '\n'.join(lines)
    if options.check:
        assert Path(__file__).with_name('webp_prefix.fern').read_text() == source
    else:
        print(source, end='')


if __name__ == '__main__':
    main()
