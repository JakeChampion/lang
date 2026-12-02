#!/usr/bin/env python3
"""Freeze ADTS AAC-LC streams with coupling channel elements and their independent float PCM.

FFmpeg does not write coupling channel elements, so this script makes them.
It encodes a 3.0 stream and a mono stream with FFmpeg. Each frame of the 3.0
stream gets a program configuration of channel configuration 0 in its first
frame, and a coupling channel element before its END element. The individual
channel stream of the coupling element is the single channel element of a mono
frame three frames later, so that both long and short windows couple. The gain
elements come from the patterns below.
FFmpeg decodes the streams to float PCM. It gives the 3.0 layout in its native
order, which is the WAVE speaker order: left, right, centre.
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
# The scalefactor Huffman code of each gain delta, from ISO/IEC 14496-3 Table 4.A.1.
SCALEFACTOR = {-2: '1011', -1: '100', 0: '0', 1: '1010', 2: '1100'}
DELTAS = [1, -1, 0, 2, -2, 1]


class Writer:
    def __init__(self):
        self.bits = ''

    def put(self, value, width):
        assert 0 <= value < 1 << width
        if width:
            self.bits += format(value, f'0{width}b')

    def align(self):
        self.bits += '0' * (-len(self.bits) % 8)

    def bytes(self):
        self.align()
        return bytes(int(self.bits[i:i + 8], 2) for i in range(0, len(self.bits), 8))


def frames(stream):
    at = 0
    while at < len(stream):
        size = (stream[at + 3] & 3) << 11 | stream[at + 4] << 3 | stream[at + 5] >> 5
        yield stream[at:at + size]
        at += size


def body(frame):
    """The bits of the raw data block before its END element."""
    assert frame[1] & 1, 'unprotected ADTS'
    bits = ''.join(f'{byte:08b}' for byte in frame[7:])
    end = bits.rindex('1') + 1
    assert bits[end - 3:end] == '111', 'END element'
    return bits[:end - 3]


def skip_fill(bits):
    """Skip a leading FIL element."""
    if bits[:3] != '110':
        return bits
    count = int(bits[3:7], 2)
    at = 7
    if count == 15:
        count += int(bits[7:15], 2) - 1
        at = 15
    return bits[at + 8 * count:]


def mono_stream(bits):
    """The individual channel stream of a frame that holds one single channel element."""
    bits = skip_fill(bits)
    assert bits[:7] == '0000000', 'single channel element with tag 0'
    return bits[7:]


def nonzero_bands(ics):
    """Count the bands with a codebook other than ZERO_HCB, from the section data."""
    at = 8 + 1
    sequence = int(ics[at:at + 2], 2)
    at += 3
    short = sequence == 2
    maximum = int(ics[at:at + (4 if short else 6)], 2)
    at += 4 if short else 6
    groups = 1
    if short:
        groups += ics[at:at + 7].count('0')
        at += 7
    else:
        assert ics[at] == '0', 'no prediction'
        at += 1
    width, escape = (3, 7) if short else (5, 31)
    count = 0
    for _ in range(groups):
        band = 0
        while band < maximum:
            book = int(ics[at:at + 4], 2)
            at += 4
            length = 0
            while True:
                part = int(ics[at:at + width], 2)
                at += width
                length += part
                if part != escape:
                    break
            if book != 0:
                count += length
            band += length
    return count, short


class Coupling:
    def __init__(self, independent, domain, sign, scale, targets, lists, copies=1):
        # targets: (is_cpe, tag, cc_l, cc_r). lists: one entry for each list after the first,
        # 'common' for a common gain element or 'bands' for a gain element for each band.
        self.independent = independent
        self.domain = domain
        self.sign = sign
        self.scale = scale
        self.targets = targets
        self.lists = lists
        self.copies = copies

    def element(self, ics, step):
        w = Writer()
        w.put(2, 3)
        w.put(0, 4)
        w.put(self.independent, 1)
        w.put(len(self.targets) - 1, 3)
        for is_cpe, tag, left, right in self.targets:
            w.put(is_cpe, 1)
            w.put(tag, 4)
            if is_cpe:
                w.put(left, 1)
                w.put(right, 1)
        w.put(self.domain, 1)
        w.put(self.sign, 1)
        w.put(self.scale, 2)
        w.bits += ics
        bands, short = nonzero_bands(ics)
        for n, kind in enumerate(self.lists):
            delta = DELTAS[(step + n) % len(DELTAS)]
            if not self.independent:
                w.put(kind == 'common', 1)
            if kind == 'common':
                w.bits += SCALEFACTOR[delta]
            else:
                for band in range(bands):
                    w.bits += SCALEFACTOR[DELTAS[(step + n + band) % len(DELTAS)]]
        return w.bits, short


def program(coupling):
    w = Writer()
    w.put(5, 3)
    w.put(0, 4)
    w.put(1, 2)
    w.put(3, 4)
    for count, width in ((2, 4), (0, 4), (0, 4), (0, 2), (0, 3), (1, 4)):
        w.put(count, width)
    w.put(0, 3)
    for is_cpe in (0, 1):
        w.put(is_cpe, 1)
        w.put(0, 4)
    w.put(coupling.independent, 1)
    w.put(0, 4)
    w.align()
    w.put(0, 8)
    return w.bits


def couple(main, mono, coupling):
    out = b''
    shorts = 0
    mono_frames = list(frames(mono))
    for n, frame in enumerate(frames(main)):
        bits = program(coupling) if n == 0 else ''
        bits += body(frame)
        element, short = coupling.element(mono_stream(body(mono_frames[n + 3])), n)
        shorts += short
        bits += element * coupling.copies + '111'
        payload = Writer()
        payload.bits = bits
        payload = payload.bytes()
        header = bytearray(frame[:7])
        header[2] &= 0xfe
        header[3] &= 0x3f
        size = 7 + len(payload)
        header[3] = header[3] & 0xfc | size >> 11
        header[4] = size >> 3 & 0xff
        header[5] = header[5] & 0x1f | (size & 7) << 5
        out += bytes(header) + payload
    return out, shorts


CASES = {
    # Before TNS: separate gains for each channel of the pair, a gain for each band, alternating signs.
    'before-tns': Coupling(0, 0, 1, 1, [(1, 0, 1, 1), (0, 0, 0, 0)], ['bands', 'common']),
    # Between TNS and the inverse transform: one shared list for the pair, then a gain for each band.
    'between-tns': Coupling(0, 1, 0, 0, [(1, 0, 0, 0), (0, 0, 0, 0)], ['bands']),
    # After the inverse transform: the centre with unit gain, and the right channel with a common gain.
    'independent': Coupling(1, 1, 0, 2, [(0, 0, 0, 0), (1, 0, 0, 1)], ['common']),
}

# Streams that the decoder must reject with Header: a target that is not in the block, and two
# coupling elements with one tag in a block.
INVALID = [
    Coupling(0, 0, 0, 0, [(1, 5, 0, 0)], []),
    Coupling(1, 1, 0, 0, [(0, 0, 0, 0)], [], 2),
]


def packed(data):
    return base64.b64encode(zlib.compress(data, 9)).decode()


def provenance():
    binary = Path(shutil.which('ffmpeg')).resolve()
    return hashlib.sha256(binary.read_bytes()).hexdigest()


def run(arguments):
    subprocess.run(['ffmpeg', '-v', 'error', '-nostdin', '-y', *arguments], check=True)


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
        inputs = []
        for channel in range(3):
            inputs += ['-f', 'lavfi', '-i', f'sine=f={300 + 170 * channel}:d=0.06:r={RATE}']
        run([*inputs, '-filter_complex', '[0][1][2]join=inputs=3:channel_layout=3.0',
             '-c:a', 'aac', '-aac_pns', '0', '-b:a', '192000', '-f', 'adts', str(temp / 'main.aac')])
        # Short bursts make the encoder choose eight short windows for some frames.
        run(['-f', 'lavfi', '-i', f"aevalsrc='if(gt(mod(t,0.05),0.04),0.1*sin(2*PI*900*t),0.02*sin(2*PI*210*t))':d=0.2:s={RATE}",
             '-c:a', 'aac', '-aac_pns', '0', '-b:a', '96000', '-f', 'adts', str(temp / 'mono.aac')])
        main_stream = (temp / 'main.aac').read_bytes()
        mono = (temp / 'mono.aac').read_bytes()
        for name, coupling in CASES.items():
            stream, shorts = couple(main_stream, mono, coupling)
            (temp / 'out.aac').write_bytes(stream)
            run(['-i', str(temp / 'out.aac'), '-c:a', 'pcm_f32le', '-f', 'f32le', str(temp / 'out.f32')])
            pcm = (temp / 'out.f32').read_bytes()
            layout = subprocess.check_output(['ffprobe', '-v', 'error', '-show_entries', 'stream=channel_layout',
                                              '-of', 'csv=p=0', str(temp / 'out.aac')], text=True).strip()
            assert layout == '3.0', layout
            run(['-i', str(temp / 'main.aac'), '-c:a', 'pcm_f32le', '-f', 'f32le', str(temp / 'plain.f32')])
            assert pcm != (temp / 'plain.f32').read_bytes(), 'the coupling changes the output'
            rows.append(f'    aac_vectors.Vector {{ name: "{name}", rate: {RATE}, channels: 3, '
                        f'count: {len(pcm) // 4}, bytes: "{packed(stream)}", pcm: "{packed(pcm)}" }}')
            print(name, 'frames', len(list(frames(stream))), 'short coupling frames', shorts)
        invalid = [f'    "{packed(couple(main_stream, mono, coupling)[0])}"' for coupling in INVALID]
    text += 'pub function vectors(): aac_vectors.Vector[] {\n  return [\n' + ',\n'.join(rows) + ',\n  ];\n}\n\n'
    text += 'pub function invalid(): string[] {\n  return [\n' + ',\n'.join(invalid) + ',\n  ];\n}\n'
    target = ROOT / 'tests/stdlib/aac_cce_vectors.fern'
    if args.check:
        if not target.exists() or target.read_text() != text:
            parser.exit(1, 'AAC coupling vectors are stale; run scripts/gen-aac-cce-vectors.py\n')
    else:
        target.write_text(text)


if __name__ == '__main__':
    main()
