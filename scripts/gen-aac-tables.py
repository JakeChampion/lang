#!/usr/bin/env python3
"""Generate bounded AAC-LC decode tables from a hash-pinned MPL-2.0 reference."""
import argparse
import hashlib
import math
from pathlib import Path
import re
import struct
import urllib.request

ROOT = Path(__file__).resolve().parent.parent
PIN = '6d533f26150953a882a6a111ebd13f0abf7129d5'
HASHES = {
    'codebooks.rs': 'e44752c36cf9faf9880db95d34afa4b2e21ea88eea670c579e3d20ab7adfb5f8',
    'common.rs': '654099600baa7d4ef91e9d1e0ea5fb18df27b3a86e2288fdc882baf1368d19ce',
}
MISSING = 2147483647
# Scalefactor band offsets of 960-sample frames: ISO/IEC 14496-3, 4.5.4.
# The 120-sample short windows of 96 and 64 kHz share one table.
OFFSETS_960 = {
    '96': [0, 4, 8, 12, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56, 64, 72, 80, 88, 96, 108, 120, 132, 144, 156, 172,
           188, 212, 240, 276, 320, 384, 448, 512, 576, 640, 704, 768, 832, 896, 960],
    '64': [0, 4, 8, 12, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56, 64, 72, 80, 88, 100, 112, 124, 140, 156, 172, 192,
           216, 240, 268, 304, 344, 384, 424, 464, 504, 544, 584, 624, 664, 704, 744, 784, 824, 864, 904, 944, 960],
    '48': [0, 4, 8, 12, 16, 20, 24, 28, 32, 36, 40, 48, 56, 64, 72, 80, 88, 96, 108, 120, 132, 144, 160, 176, 196, 216,
           240, 264, 292, 320, 352, 384, 416, 448, 480, 512, 544, 576, 608, 640, 672, 704, 736, 768, 800, 832, 864, 896,
           928, 960],
    '24': [0, 4, 8, 12, 16, 20, 24, 28, 32, 36, 40, 44, 52, 60, 68, 76, 84, 92, 100, 108, 116, 124, 136, 148, 160, 172,
           188, 204, 220, 240, 260, 284, 308, 336, 364, 396, 432, 468, 508, 552, 600, 652, 704, 768, 832, 896, 960],
    '16': [0, 8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 100, 112, 124, 136, 148, 160, 172, 184, 196, 212, 228, 244, 260,
           280, 300, 320, 344, 368, 396, 424, 456, 492, 532, 572, 616, 664, 716, 772, 832, 896, 960],
    '8': [0, 12, 24, 36, 48, 60, 72, 84, 96, 108, 120, 132, 144, 156, 172, 188, 204, 220, 236, 252, 268, 288, 308, 328,
          348, 372, 396, 420, 448, 476, 508, 544, 580, 620, 664, 712, 764, 820, 880, 944, 960],
}
OFFSETS_960['32'] = OFFSETS_960['48']
OFFSETS_120 = {
    '64': [0, 4, 8, 12, 16, 20, 24, 32, 40, 48, 64, 92, 120],
    '48': [0, 4, 8, 12, 16, 20, 28, 36, 44, 56, 68, 80, 96, 112, 120],
    '24': [0, 4, 8, 12, 16, 20, 24, 28, 36, 44, 52, 64, 76, 92, 108, 120],
    '16': [0, 4, 8, 12, 16, 20, 24, 28, 32, 40, 48, 60, 72, 88, 108, 120],
    '8': [0, 4, 8, 12, 16, 20, 24, 28, 36, 44, 52, 60, 72, 88, 108, 120],
}


def reference(name, source):
    path = f'symphonia-codec-aac/src/aac/{name}'
    raw = (source / path).read_bytes() if source else urllib.request.urlopen(
        f'https://raw.githubusercontent.com/pdeljanov/Symphonia/{PIN}/{path}', timeout=60).read()
    if hashlib.sha256(raw).hexdigest() != HASHES[name]:
        raise ValueError(f'reference digest mismatch: {path}')
    return raw.decode()


def array(source, name):
    match = re.search(rf'const {name}:\s*\[[^;]+;[^\]]+\]\s*=\s*\[(.*?)\];', source, re.S)
    if not match:
        raise ValueError(f'missing reference table: {name}')
    values = re.sub(r'//[^\n]*', '', match[1])
    return [int(x.strip(), 0) for x in values.split(',') if x.strip()]


def huffman(source):
    nodes = []
    fast = []
    for book in range(12):
        prefix = 'SCF_CODEBOOK' if book == 0 else f'SPECTRUM_CODEBOOK{book}'
        lengths, codes = array(source, prefix + '_LENS'), array(source, prefix + '_CODES')
        if len(lengths) != len(codes):
            raise ValueError('Huffman table length mismatch')
        root = len(nodes)
        nodes.append([MISSING, MISSING])
        for symbol, (length, code) in enumerate(zip(lengths, codes)):
            if not 1 <= length <= 19 or code >= 1 << length:
                raise ValueError('invalid Huffman code')
            node = root
            for shift in range(length - 1, -1, -1):
                bit = (code >> shift) & 1
                child = nodes[node][bit]
                if shift == 0:
                    if child != MISSING:
                        raise ValueError('duplicate Huffman code')
                    nodes[node][bit] = -symbol - 1
                else:
                    if child == MISSING:
                        child = len(nodes)
                        nodes[node][bit] = child
                        nodes.append([MISSING, MISSING])
                    if child < 0:
                        raise ValueError('non-prefix-free Huffman table')
                    node = child
        for prefix_bits in range(512):
            node = root
            entry = MISSING
            for shift in range(8, -1, -1):
                child = nodes[node][(prefix_bits >> shift) & 1]
                if child == MISSING:
                    break
                if child < 0:
                    entry = ((9 - shift) << 16) | (-child - 1)
                    break
                node = child
            else:
                entry = -node - 1
            fast.append(entry)
    return fast, [child for node in nodes for child in node]


def f32(value):
    return struct.unpack('<f', struct.pack('<f', value))[0]


def float_literal(value):
    value = format(f32(value), '.9g')
    if '.' not in value and 'e' not in value:
        value += '.0'
    return value + 'f32'


def declaration(name, values, floats=False):
    values = [float_literal(v) if floats else str(v) for v in values]
    rows = [', '.join(values[i:i + 12]) for i in range(0, len(values), 12)]
    return f'pub const {name}: {"f32" if floats else "i32"}[] = [\n  ' + ',\n  '.join(rows) + ',\n];\n'


def bessel_i0(value):
    result = 1.0
    for n in range(63, 0, -1):
        result = result * value / (n * n) + 1.0
    return result


def kbd(size, alpha):
    factor = (alpha * math.pi / size) ** 2
    total = 0.0
    sums = []
    for n in range(size):
        total += bessel_i0(n * (size - n) * factor)
        sums.append(total)
    return [math.sqrt(value / (total + 1.0)) for value in sums]


def generate(codebooks, common):
    fast, children = huffman(codebooks)
    text = '''# AAC-LC tables

These fixed tables support AAC-LC spectral decoding and inverse transforms.
The codebooks and band boundaries follow Symphonia v0.5.5 at `6d533f26150953a882a6a111ebd13f0abf7129d5`.
Generated prefix tables preserve every codeword in the pinned reference.
The band boundaries of 960-sample frames follow ISO/IEC 14496-3, 4.5.4.
Window and transform coefficients use binary32 values generated from their mathematical definitions.

This module is available under MPL-2.0. See `licenses/aac/MPL-2.0.txt` and `licenses/aac/NOTICE.txt`.
Regenerate with `scripts/gen-aac-tables.py`; use `--check` for a byte-exact check.

```fern
<<*>>=
// Generated by scripts/gen-aac-tables.py. DO NOT EDIT.
// Copyright (c) 2019-2023 The Project Symphonia Developers.
// Previous author: Kostya Shishkov <kostya.shiskov@gmail.com>.
// This Source Code Form is subject to the Mozilla Public License, v. 2.0.
// See licenses/aac/MPL-2.0.txt or https://mozilla.org/MPL/2.0/.

'''
    text += declaration('HUFF_FAST', fast) + '\n' + declaration('HUFF_CHILDREN', children) + '\n'
    text += declaration('POW43', [math.pow(i, 4.0 / 3.0) for i in range(8192)], True) + '\n'
    text += declaration('NORMAL_SCF', [math.pow(2.0, (i - 156) * .25) for i in range(256)], True) + '\n'
    text += declaration('INTENSITY_SCF', [math.pow(.5, (i - 155) * .25) for i in range(256)], True) + '\n'
    for size, name, alpha in [(1024, 'LONG', 4.0), (128, 'SHORT', 6.0), (960, '960', 4.0), (120, '120', 6.0)]:
        text += declaration('SINE_' + name, [math.sin((i + .5) * math.pi / (2 * size)) for i in range(size)], True) + '\n'
        text += declaration('KBD_' + name, kbd(size, alpha), True) + '\n'
        scale = math.sqrt(1.0 / (2 * size))
        twiddle = [v for k in range(size // 2) for v in (scale * math.cos(math.pi * (k + .125) / size), scale * math.sin(math.pi * (k + .125) / size))]
        text += declaration('MDCT_' + name, twiddle, True) + '\n'
    text += declaration('FFT', [v for k in range(256) for v in (math.cos(-2 * math.pi * k / 512), math.sin(-2 * math.pi * k / 512))], True) + '\n'
    text += declaration('FFT_480', [v for k in range(480) for v in (math.cos(-2 * math.pi * k / 480), math.sin(-2 * math.pi * k / 480))], True) + '\n'
    long = ['96', '96', '64', '48', '48', '32', '24', '24', '16', '16', '16', '8', '8']
    short = ['64', '64', '64', '48', '48', '48', '24', '24', '16', '16', '16', '8', '8']
    bands, starts, lengths = [], [], []
    for suffix, rates in [('LONG', long), ('SHORT', short)]:
        for rate in rates:
            values = array(common, f'SWB_OFFSET_{rate}K_{suffix}')
            starts.append(len(bands))
            lengths.append(len(values))
            bands.extend(values)
    for table, rates in [(OFFSETS_960, long), (OFFSETS_120, short)]:
        for rate in rates:
            starts.append(len(bands))
            lengths.append(len(table[rate]))
            bands.extend(table[rate])
    text += declaration('BANDS', bands) + '\n' + declaration('BAND_START', starts) + '\n' + declaration('BAND_LENGTH', lengths) + '\n'
    text += declaration('TNS_LONG_BANDS', [31, 31, 34, 40, 42, 51, 46, 46, 42, 42, 42, 39, 39]) + '\n'
    text += declaration('TNS_SHORT_BANDS', [9, 9, 10, 14, 14, 14, 14, 14, 14, 14, 14, 14, 14]) + '\n'
    tns = []
    for resolution in [3, 4]:
        for compressed in [False, True]:
            width = resolution - int(compressed)
            base = 1 << (resolution - 1)
            for value in range(1 << width):
                signed = value if value < 1 << (width - 1) else value - (1 << width)
                tns.append(math.sin(signed * (math.pi / 2) / (base - .5 if signed >= 0 else base + .5)))
    text += declaration('TNS_COEFFICIENTS', tns, True)
    text += '''
pub struct Bands { start: i32, count: i32 }

// The band layout of a rate index, a frame of 1024 or 960 samples, and a window kind.
pub function bands(rate: i32, frame: i32, short: boolean): Bands {
  let index = rate + (if (short) { 13 } else { 0 }) + (if (frame == 960) { 26 } else { 0 });
  let start = BAND_START[index];
  return Bands { start: start, count: BAND_LENGTH[index] };
}
```
'''
    return text


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--source-dir', type=Path)
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    text = generate(reference('codebooks.rs', args.source_dir), reference('common.rs', args.source_dir))
    target = ROOT / 'internal/stdlib/std/audio/aac/tables.fern.md'
    if args.check:
        if not target.exists() or target.read_text() != text:
            parser.exit(1, 'AAC tables are stale; run scripts/gen-aac-tables.py\n')
    else:
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)


if __name__ == '__main__':
    main()
