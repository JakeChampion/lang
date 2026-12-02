#!/usr/bin/env python3
"""Generate the SBR tables of HE-AAC from a hash-pinned reference.

The Huffman codes, the start-frequency offsets, the QMF prototype window and
the noise table are the normative tables of ISO/IEC 14496-3. This script reads
them from the FFmpeg 6.1.1 source, which holds them as data, and checks the
digest of each file it reads. The QMF rotation table comes from its
mathematical definition.
"""
import argparse
import hashlib
import io
import math
from pathlib import Path
import re
import struct
import tarfile
import urllib.request

ROOT = Path(__file__).resolve().parent.parent
ARCHIVE = 'http://archive.ubuntu.com/ubuntu/pool/universe/f/ffmpeg/ffmpeg_6.1.1.orig.tar.xz'
ARCHIVE_HASH = '8684f4b00f94b85461884c3719382f1261f0d9eb3d59640a1f4ac0873616f968'
HASHES = {
    'aacsbrdata.h': '39284bba3b9045a9310867765131e27992f7740a9eadb99cdece6cb776021cc8',
    'sbrdsp_template.c': '6508448c9af5b82d7108f6661a0e7bffce4ab359d159328a0d91be1677f37ab9',
}
BOOKS = ['t_huffman_env_1_5dB', 'f_huffman_env_1_5dB', 't_huffman_env_bal_1_5dB', 'f_huffman_env_bal_1_5dB',
         't_huffman_env_3_0dB', 'f_huffman_env_3_0dB', 't_huffman_env_bal_3_0dB', 'f_huffman_env_bal_3_0dB',
         't_huffman_noise_3_0dB', 't_huffman_noise_bal_3_0dB']
MISSING = 2147483647


def sources(source_dir):
    if source_dir:
        files = {name: (source_dir / 'libavcodec' / name).read_bytes() for name in HASHES}
    else:
        raw = urllib.request.urlopen(urllib.request.Request(ARCHIVE, headers={'User-Agent': 'gen-aac-sbr-tables'}), timeout=120).read()
        if hashlib.sha256(raw).hexdigest() != ARCHIVE_HASH:
            raise ValueError('reference archive digest mismatch')
        with tarfile.open(fileobj=io.BytesIO(raw), mode='r:xz') as tar:
            files = {name: tar.extractfile(f'ffmpeg-6.1.1/libavcodec/{name}').read() for name in HASHES}
    for name, data in files.items():
        if hashlib.sha256(data).hexdigest() != HASHES[name]:
            raise ValueError(f'reference digest mismatch: {name}')
    return {name: data.decode() for name, data in files.items()}


def body(source, name):
    match = re.search(rf'{name}\)*\s*(\[[^\]]*\])+\s*=\s*\{{(.*?)\n\}};', source, re.S)
    if not match:
        raise ValueError(f'missing reference table: {name}')
    return re.sub(r'//[^\n]*', '', match[2])


def integers(source, name):
    return [int(x, 0) for x in re.findall(r'-?(?:0x[0-9a-fA-F]+|\d+)', body(source, name))]


def reals(source, name):
    pairs = re.findall(r'(-?)\s*Q31\(\s*(-?\d+\.\d+)f\)', body(source, name))
    return [-float(value) if outer else float(value) for outer, value in pairs]


def huffman(source):
    nodes = []
    fast = []
    for book in BOOKS:
        lengths, codes = integers(source, book + '_bits'), integers(source, book + '_codes')
        if len(lengths) != len(codes):
            raise ValueError('Huffman table length mismatch')
        root = len(nodes)
        nodes.append([MISSING, MISSING])
        for symbol, (length, code) in enumerate(zip(lengths, codes)):
            if not 1 <= length <= 20 or code >= 1 << length:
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


def generate(files):
    data, dsp = files['aacsbrdata.h'], files['sbrdsp_template.c']
    fast, children = huffman(data)
    offsets = integers(data, 'sbr_offset')
    window = reals(data, 'sbr_qmf_window_us')
    noise = reals(dsp, 'ff_sbr_noise_table')[:1024]
    if len(offsets) != 96 or len(window) != 640 or len(noise) != 1024:
        raise ValueError('unexpected reference table size')
    roots = [v for m in range(512) for v in (math.cos(math.pi * m / 256), math.sin(math.pi * m / 256))]
    tables = '\n'.join([
        declaration('HUFF_FAST', fast),
        declaration('HUFF_CHILDREN', children),
        declaration('OFFSETS', offsets),
        declaration('QMF_WINDOW', window, True),
        declaration('NOISE', noise, True),
        declaration('ROOTS', roots, True),
    ])
    return f'''# SBR tables

These fixed tables support the spectral band replication of HE-AAC.
The Huffman codes, the start-frequency offsets, the QMF window and the noise table are normative tables of ISO/IEC 14496-3.
The script reads them from the FFmpeg 6.1.1 source. It checks the digest of each file that it reads.

`HUFF_FAST` and `HUFF_CHILDREN` hold the ten SBR codebooks in the layout of the AAC-LC codebooks.
`ROOTS` holds exp(i pi m / 256) for m from 0 to 511, as binary32 pairs. Both QMF banks rotate by these values.

Regenerate with `scripts/gen-aac-sbr-tables.py`. Use `--check` for a byte-exact check.

```fern
<<*>>=
// Generated by scripts/gen-aac-sbr-tables.py. DO NOT EDIT.

{tables}```
'''


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--source-dir', type=Path, help='an extracted ffmpeg-6.1.1 directory')
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    text = generate(sources(args.source_dir))
    target = ROOT / 'internal/stdlib/std/audio/aac/sbr_tables.fern.md'
    if args.check:
        if not target.exists() or target.read_text() != text:
            parser.exit(1, 'SBR tables are stale; run scripts/gen-aac-sbr-tables.py\n')
    else:
        target.write_text(text)


if __name__ == '__main__':
    main()
