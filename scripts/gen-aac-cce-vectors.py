#!/usr/bin/env python3
"""Freeze ADTS AAC-LC streams with coupling-channel elements and their independent float PCM.

No common encoder writes a coupling-channel element. So this script builds
each stream from two FFmpeg streams. The target stream gives one channel
element in each frame. The source stream gives one mono individual channel
stream in each frame, and this script puts it in a coupling-channel element.
Each frame is of channel configuration 0, and the first frame holds a program
configuration element. FFmpeg decodes the result to float PCM.
"""
import argparse
import base64
import hashlib
from pathlib import Path
import shutil
import subprocess
import tempfile
import zlib

ROOT = Path(__file__).resolve().parent.parent
RATE = 48000
RATE_INDEX = 3
# The codes of hcod_sf for the values -4 to 4, from ISO/IEC 14496-3 Table 4.A.1.
SCALE_CODES = {-4: '111000', -3: '11010', -2: '1011', -1: '100', 0: '0', 1: '1010', 2: '1100', 3: '11011', 4: '111001'}
# name, target is a pair, element before target, independent, domain, sign, scale, targets as (cc_l, cc_r), gains.
# A gain list is an integer (a common gain) or a list of band deltas.
CASES = [
    ('pair-before-tns', True, False, False, 0, 0, 1, (1, 1), [-4]),
    ('pair-after-tns', True, True, False, 1, 1, 2, (1, 1), [[1, -2, 3, 0, -1, 2]]),
    ('pair-shared', True, False, False, 1, 0, 0, (0, 0), []),
    ('pair-right', True, True, False, 0, 0, 3, (0, 1), []),
    ('pair-independent', True, False, True, 0, 0, 1, (1, 1), [2]),
    ('single-dependent', False, True, False, 0, 1, 1, None, []),
    ('single-independent', False, False, True, 0, 0, 2, None, []),
]


class Bits:
    def __init__(self, data):
        self.bits = ''.join(f'{byte:08b}' for byte in data)
        self.at = 0

    def read(self, width):
        value = int(self.bits[self.at:self.at + width], 2)
        self.at += width
        return value


class Writer:
    def __init__(self):
        self.data = ''

    def put(self, value, width):
        assert 0 <= value < 1 << width
        self.data += format(value, f'0{width}b') if width else ''

    def bits(self, text):
        self.data += text

    def bytes(self):
        text = self.data + '0' * (-len(self.data) % 8)
        return bytes(int(text[i:i + 8], 2) for i in range(0, len(text), 8))


def frames(stream):
    at = 0
    while at < len(stream):
        assert stream[at] == 0xff and stream[at + 1] & 0xf6 == 0xf0, 'ADTS sync'
        assert stream[at + 1] & 1, 'unprotected ADTS'
        size = (stream[at + 3] & 3) << 11 | stream[at + 4] << 3 | stream[at + 5] >> 5
        assert stream[at + 6] & 3 == 0, 'one raw data block'
        yield stream[at:at + size]
        at += size


def element(frame, kind):
    """The bits of the one element of the frame after its identifier, to the end element."""
    bits = Bits(frame[7:])
    assert bits.read(3) == kind, 'the element kind'
    end = bits.bits.rstrip('0')
    assert end.endswith('111'), 'an end element last'
    return bits.bits[3:len(end) - 3]


def bands(stream):
    """The window group count, max_sfb and the codebook of each band, from an ICS."""
    bits = Bits(b'')
    bits.bits = stream
    bits.read(8)
    assert bits.read(1) == 0
    sequence = bits.read(2)
    bits.read(1)
    if sequence == 2:
        max_sfb = bits.read(4)
        grouping = bits.read(7)
        groups = 1 + sum(1 for i in range(7) if not grouping >> (6 - i) & 1)
        width, escape = 3, 7
    else:
        max_sfb = bits.read(6)
        assert bits.read(1) == 0, 'no prediction'
        groups, width, escape = 1, 5, 31
    books = []
    for _ in range(groups):
        band = 0
        while band < max_sfb:
            book = bits.read(4)
            count = 0
            while True:
                value = bits.read(width)
                count += value
                if value != escape:
                    break
            books += [book] * count
            band += count
    return books


def program(single, independent):
    w = Writer()
    w.put(5, 3)
    w.put(0, 4)
    w.put(1, 2)
    w.put(RATE_INDEX, 4)
    for value, width in ((1, 4), (0, 4), (0, 4), (0, 2), (0, 3), (1, 4)):
        w.put(value, width)
    w.put(0, 3)
    w.put(0 if single else 1, 1)
    w.put(0, 4)
    w.put(1 if independent else 0, 1)
    w.put(0, 4)
    return w.data


def coupling(case, ics):
    name, pair, before, independent, domain, sign, scale, select, gains = case
    w = Writer()
    w.put(2, 3)
    w.put(0, 4)
    w.put(1 if independent else 0, 1)
    w.put(0, 3)
    w.put(1 if pair else 0, 1)
    w.put(0, 4)
    lists = 1
    if pair:
        w.put(select[0], 1)
        w.put(select[1], 1)
        lists += select[0] & select[1]
    assert len(gains) == lists - 1, name
    w.put(domain, 1)
    w.put(sign, 1)
    w.put(scale, 2)
    w.bits(ics)
    books = bands(ics)
    for gain in gains:
        if not independent:
            w.put(0 if isinstance(gain, list) else 1, 1)
        if isinstance(gain, list):
            assert not independent
            used = [book for book in books if book != 0]
            for i in range(len(used)):
                w.bits(SCALE_CODES[gain[i % len(gain)]])
        else:
            w.bits(SCALE_CODES[gain])
    return w.data


def header(size):
    w = Writer()
    w.put(0xfff, 12)
    w.put(0, 1)
    w.put(0, 2)
    w.put(1, 1)
    w.put(1, 2)
    w.put(RATE_INDEX, 4)
    w.put(0, 1)
    w.put(0, 3)
    w.put(0, 4)
    w.put(size, 13)
    w.put(0x7ff, 11)
    w.put(0, 2)
    return w.data


def build(case, targets, sources, twice=False):
    name, pair, before, independent = case[:4]
    out = b''
    for index, (target, source) in enumerate(zip(targets, sources)):
        block = Writer()
        if index == 0:
            block.bits(program(not pair, independent))
            block.data += '0' * (-(56 + len(block.data)) % 8)
            block.put(0, 8)
        channel = format(1 if pair else 0, '03b') + element(target, 1 if pair else 0)
        cce = coupling(case, element(source, 0)[4:])
        if twice:
            cce += cce
        block.bits(cce + channel if before else channel + cce)
        block.put(7, 3)
        payload = block.bytes()
        whole = Writer()
        whole.bits(header(7 + len(payload)))
        out += whole.bytes() + payload
    return out


def packed(data):
    return base64.b64encode(zlib.compress(data, 9)).decode()


def provenance():
    binary = Path(shutil.which('ffmpeg')).resolve()
    return hashlib.sha256(binary.read_bytes()).hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    ffmpeg = subprocess.check_output(['ffmpeg', '-version'], text=True).splitlines()[0]
    text = '// Generated by scripts/gen-aac-cce-vectors.py.\n'
    text += '// Independent encoder and decoder: ' + ffmpeg + ', SHA-256 ' + provenance() + '\n'
    text += 'import "aac_vectors";\n\n'
    rows = []
    with tempfile.TemporaryDirectory() as directory:
        temp = Path(directory)

        def encode(name, inputs, graph, channels):
            path = temp / (name + '.aac')
            subprocess.run(['ffmpeg', '-v', 'error', '-nostdin', '-y', *inputs, '-filter_complex', graph,
                            '-ac', str(channels), '-c:a', 'aac', '-b:a', f'{64000 * channels}', '-flags', '+bitexact',
                            '-f', 'adts', str(path)], check=True)
            return list(frames(path.read_bytes()))

        clicks = "aevalsrc='0.6*sin(2*PI*440*t)*exp(-40*mod(t,0.05))':d=0.1:s=48000"
        tone = 'sine=f=300:d=0.1:r=48000'
        pair = encode('pair', ['-f', 'lavfi', '-i', tone, '-f', 'lavfi', '-i', clicks],
                      '[0][1]join=inputs=2:channel_layout=stereo', 2)
        single = encode('single', ['-f', 'lavfi', '-i', tone], '[0]anull', 1)
        source = encode('source', ['-f', 'lavfi', '-i', clicks.replace('440', '1250')], '[0]anull', 1)
        assert len(pair) == len(single) == len(source)
        duplicate = build(CASES[0], pair, source, twice=True)
        for case in CASES:
            stream = build(case, pair if case[1] else single, source)
            path = temp / 'out.aac'
            path.write_bytes(stream)
            subprocess.run(['ffmpeg', '-v', 'error', '-xerror', '-nostdin', '-y', '-i', str(path),
                            '-c:a', 'pcm_f32le', '-f', 'f32le', str(temp / 'out.f32')], check=True)
            pcm = (temp / 'out.f32').read_bytes()
            channels = 2 if case[1] else 1
            assert len(pcm) == 4 * channels * 1024 * len(source), case[0]
            rows.append(f'    aac_vectors.Vector {{ name: "{case[0]}", rate: {RATE}, channels: {channels}, '
                        f'count: {len(pcm) // 4}, bytes: "{packed(stream)}", pcm: "{packed(pcm)}" }}')
            print(case[0], 'frames', len(source), 'bytes', len(stream))
    text += 'pub function vectors(): aac_vectors.Vector[] {\n  return [\n' + ',\n'.join(rows) + ',\n  ];\n}\n\n'
    text += '// Two coupling-channel elements with one tag in each raw data block.\n'
    text += f'pub const DUPLICATE: string = "{packed(duplicate)}";\n'
    target = ROOT / 'tests/stdlib/aac_cce_vectors.fern'
    if args.check:
        if not target.exists() or target.read_text() != text:
            parser.exit(1, 'AAC coupling vectors are stale; run scripts/gen-aac-cce-vectors.py\n')
    else:
        target.write_text(text)


if __name__ == '__main__':
    main()
