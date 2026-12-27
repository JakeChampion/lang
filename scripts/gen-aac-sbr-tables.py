#!/usr/bin/env python3
"""Generate the SBR tables of the AAC decoder from a hash-pinned reference.

The tables are the numeric tables of ISO/IEC 14496-3, 4.A.6: the QMF prototype
window, the start and stop frequency offsets, the ten SBR Huffman tables, the
noise table, and the Huffman tables and band maps of parametric stereo. The script reads them from the copy in FFmpeg n7.1, so that no
value is typed by hand, and checks the size of each table.
"""
import argparse
import hashlib
from pathlib import Path
import re
import struct
import urllib.request

ROOT = Path(__file__).resolve().parent.parent
PIN = 'b08d7969c550a804a59511c7b83f2dd8cc0499b8'
HASHES = {
    'libavcodec/aacsbrdata.h': 'eea9c19d1dfd7adea5a95ff37e5b1accfd7bd00ae2fcaa4bde63308e37beecb8',
    'libavcodec/aac/aacdec_tab.c': 'd96d5ca380246363d924a2c07cb81fbec8a9a2f16556b56178578529c8c552ec',
    'libavcodec/sbrdsp_template.c': 'ea6727752506534d4f04cea61c99ff75aabecf2a41e9aa8804192c685d74c252',
    'libavcodec/aacpsdata.c': '5a5b8d9cb3afc3c8a141b4a27086725f98d6132605cac720cf2ea795e39cbd1e',
}
# The number of codes and the offset that maps a symbol to its value, in the order of the reference.
BOOKS = [
    ('T_ENV_15', 121, -60), ('F_ENV_15', 121, -60), ('T_BAL_15', 49, -24), ('F_BAL_15', 49, -24),
    ('T_ENV_30', 63, -31), ('F_ENV_30', 63, -31), ('T_BAL_30', 25, -12), ('F_BAL_30', 25, -12),
    ('T_NOISE_30', 63, -31), ('T_NOISE_BAL_30', 25, -12),
]
# The parametric stereo books follow them: the fine and default intensity, the coherence, and the phase books.
PS_BOOKS = [
    ('F_IID_FINE', 61, -30), ('T_IID_FINE', 61, -30), ('F_IID', 29, -14), ('T_IID', 29, -14),
    ('F_ICC', 15, -7), ('T_ICC', 15, -7), ('F_IPD', 8, 0), ('T_IPD', 8, 0), ('F_OPD', 8, 0), ('T_OPD', 8, 0),
]
MISSING = 2147483647


def reference(name, source):
    raw = (source / name).read_bytes() if source else urllib.request.urlopen(
        f'https://raw.githubusercontent.com/FFmpeg/FFmpeg/{PIN}/{name}', timeout=60).read()
    if hashlib.sha256(raw).hexdigest() != HASHES[name]:
        raise ValueError(f'reference digest mismatch: {name}')
    return raw.decode()


def body(source, pattern):
    match = re.search(pattern + r'[^=]*=\s*\{(.*?)\n\};', source, re.S)
    if not match:
        raise ValueError(f'missing reference table: {pattern}')
    return re.sub(r'/\*.*?\*/|//[^\n]*', '', match[1], flags=re.S)


def numbers(text):
    # A minus sign can stand outside the macro, as in `-Q31( 0.36f)`.
    text = re.sub(r'-\s*Q31\(\s*(-?)', lambda m: 'Q31(' + ('' if m[1] else '-'), text)
    text = re.sub(r'Q31\(([^)]*)\)', r'\1', text)
    return [float(x.rstrip('f')) for x in re.findall(r'-?\d+\.?\d*(?:e-?\d+)?f?', text)]


def tree(entries):
    """Build a binary decode tree from (symbol, length) pairs in canonical order."""
    nodes = [[MISSING, MISSING]]
    code = 0
    for symbol, length in entries:
        if not 1 <= length <= 20:
            raise ValueError('invalid Huffman length')
        value = code >> (32 - length)
        node = 0
        for shift in range(length - 1, -1, -1):
            bit = value >> shift & 1
            child = nodes[node][bit]
            if shift == 0:
                if child != MISSING:
                    raise ValueError('duplicate Huffman code')
                nodes[node][bit] = -symbol - 1
            else:
                if child == MISSING:
                    child = len(nodes)
                    nodes.append([MISSING, MISSING])
                    nodes[node][bit] = child
                elif child < 0:
                    raise ValueError('Huffman prefix collision')
                node = child
        code += 1 << (32 - length)
    if code != 1 << 32:
        raise ValueError('incomplete Huffman code')
    return nodes


def f32(value):
    return struct.unpack('<f', struct.pack('<f', value))[0]


def literal(value):
    text = format(f32(value), '.9g')
    if '.' not in text and 'e' not in text:
        text += '.0'
    return text + 'f32'


def declaration(name, values, kind):
    values = [literal(v) if kind == 'f32' else str(v) for v in values]
    rows = [', '.join(values[i:i + 10]) for i in range(0, len(values), 10)]
    return f'pub const {name}: {kind}[] = [\n  ' + ',\n  '.join(rows) + ',\n];\n'


def book_entries(source, pattern, books):
    pairs = [int(v) for v in numbers(body(source, pattern))]
    entries = list(zip(pairs[0::2], pairs[1::2]))
    if len(entries) != sum(count for _, count, _ in books):
        raise ValueError(f'unexpected Huffman table size: {pattern}')
    return entries


def generate(data, tab, dsp, ps):
    offsets = [int(v) for v in numbers(body(data, r'static const int8_t sbr_offset\[6\]\[16\]'))]
    window = numbers(body(data, r'sbr_qmf_window_us\)\[640\]'))
    down = numbers(body(data, r'sbr_qmf_window_ds\)\[320\]'))
    noise = numbers(body(dsp, r'ff_sbr_noise_table\)\)\[\]\[2\]'))
    entries = book_entries(tab, r'static const uint8_t sbr_huffman_tab\[\]\[2\]', BOOKS)
    entries += book_entries(ps, r'static const uint8_t aacps_huff_tabs\[\]\[2\]', PS_BOOKS)
    groups = [[int(v) for v in numbers(body(ps, rf'const int8_t ff_k_to_i_{n}\[\]'))] for n in (20, 34)]
    if len(offsets) != 96 or len(window) != 640 or len(noise) <= 1024:
        raise ValueError('unexpected reference table size')
    if noise[1024:] != noise[:len(noise) - 1024]:
        raise ValueError('the noise table does not repeat its first values after entry 512')
    if down != window[::2]:
        raise ValueError('the analysis window is not every second tap of the synthesis window')
    if [len(g) for g in groups] != [71, 91]:
        raise ValueError('unexpected parameter band map size')
    text = '// Generated by scripts/gen-aac-sbr-tables.py. DO NOT EDIT.\n\n'
    text += declaration('OFFSETS', offsets, 'i32') + '\n'
    text += declaration('QMF_WINDOW', window, 'f32') + '\n'
    text += declaration('NOISE', noise[:1024], 'f32') + '\n'
    text += declaration('PS_BANDS_20', groups[0], 'i32') + '\n'
    text += declaration('PS_BANDS_34', groups[1], 'i32') + '\n'
    starts = []
    offsets_by_book = []
    children = []
    at = 0
    for name, count, offset in BOOKS + PS_BOOKS:
        nodes = tree(entries[at:at + count])
        at += count
        starts.append(len(children) // 2)
        offsets_by_book.append(offset)
        for left, right in nodes:
            for child in (left, right):
                if child == MISSING:
                    raise ValueError(f'{name}: incomplete tree')
                children.append(child + starts[-1] if child >= 0 else child)
    text += declaration('HUFF_STARTS', starts, 'i32') + '\n'
    text += declaration('HUFF_OFFSETS', offsets_by_book, 'i32') + '\n'
    text += declaration('HUFF_CHILDREN', children, 'i32')
    return text


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true')
    parser.add_argument('--source-dir', type=Path, help='an FFmpeg checkout at the pinned commit')
    args = parser.parse_args()
    tables = generate(*(reference(name, args.source_dir) for name in HASHES))
    target = ROOT / 'internal/stdlib/std/audio/aac/sbr_tables.fern.md'
    head = target.read_text().split('```fern\n<<*>>=\n')[0] if target.exists() else ''
    if not head:
        raise ValueError('the prose of the module is missing')
    text = head + '```fern\n<<*>>=\n' + tables + '```\n'
    if args.check:
        if target.read_text() != text:
            parser.exit(1, 'AAC SBR tables are stale; run scripts/gen-aac-sbr-tables.py\n')
    else:
        target.write_text(text)


if __name__ == '__main__':
    main()
