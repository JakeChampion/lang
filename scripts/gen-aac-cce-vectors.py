#!/usr/bin/env python3
"""Freeze ADTS AAC-LC streams with coupling channel elements and their independent float PCM.

No common encoder writes a coupling channel element, so this script makes the
streams from FFmpeg streams:

1. FFmpeg encodes a stereo or a 3.0 stream, and a mono stream for each coupling
   channel. The mono streams give the individual channel stream of each coupling
   channel element, one frame for each frame of the base stream.
2. The script sets channel configuration 0 and writes a program configuration
   element that lists the elements and the coupling channels. FFmpeg decodes a
   coupling channel element only when such a layout lists it.
3. The script puts the coupling channel elements first in each raw data block,
   with gain element lists that it writes from the scalefactor codebook.

FFmpeg decodes the streams to float PCM. For these layouts FFmpeg gives the
channels in WAVE speaker order. The script checks this: with no coupling
channel, the stream of channel configuration 0 decodes to the same PCM as the
FFmpeg stream of channel configuration 2 or 3.
"""
import argparse
import importlib.util
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parent.parent
RATE = 48000


def load(name):
    spec = importlib.util.spec_from_file_location(name.replace('-', '_'), ROOT / 'scripts' / f'{name}.py')
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


PCE = load('gen-aac-pce-vectors')
TABLES = load('gen-aac-tables')


class Bits:
    def __init__(self, text, at=0):
        self.text = text
        self.at = at

    def read(self, width):
        value = int(self.text[self.at:self.at + width], 2)
        self.at += width
        return value


def bit_text(data):
    return ''.join(f'{byte:08b}' for byte in data)


def frames(stream):
    out = list(PCE.frames(stream))
    for frame in out:
        if frame[0] != 0xff or frame[1] & 0xf6 != 0xf0:
            raise ValueError('ADTS sync')
        if not frame[1] & 1:
            raise ValueError('unprotected ADTS')
        if frame[6] & 3 != 0:
            raise ValueError('one raw data block')
    return out


def block(frame):
    """The bits of the raw data block of one ADTS frame, to the end of its END element."""
    text = bit_text(frame)
    last = text.rindex('1') + 1
    if text[last - 3:last] != '111':
        raise ValueError('END element')
    return text[56:last]


def ics(frame):
    """The individual channel stream of the single channel element of a mono frame."""
    text = block(frame)
    reader = Bits(text)
    if reader.read(3) != 0:
        raise ValueError('single channel element first')
    reader.read(4)
    return text[reader.at:len(text) - 3]


def books(stream):
    """The section codebook of each window group and band of an individual channel stream."""
    reader = Bits(stream)
    reader.read(8 + 1)
    sequence = reader.read(2)
    reader.read(1)
    groups = 1
    if sequence == 2:
        max_sfb = reader.read(4)
        groups += bit_text([reader.read(7) << 1])[:7].count('0')
        width = 3
    else:
        max_sfb = reader.read(6)
        if reader.read(1) != 0:
            raise ValueError('no prediction')
        width = 5
    out = []
    for _ in range(groups):
        band = 0
        while band < max_sfb:
            book = reader.read(4)
            length = 0
            while True:
                step = reader.read(width)
                length += step
                if step != (1 << width) - 1:
                    break
            out += [book] * length
            band += length
        if band != max_sfb:
            raise ValueError('section lengths do not match the scale-factor band count')
    return out


class Scalefactors:
    def __init__(self):
        source = TABLES.reference('codebooks.rs', None)
        self.lengths = TABLES.array(source, 'SCF_CODEBOOK_LENS')
        self.codes = TABLES.array(source, 'SCF_CODEBOOK_CODES')

    def put(self, writer, delta):
        writer.put(self.codes[delta + 60], self.lengths[delta + 60])


class Coupling:
    """One coupling channel element.

    `targets` holds (is_cpe, tag, ch_select) for each coupled element.
    ch_select is the two bits cc_l and cc_r of a channel pair.
    `gains` holds one entry for each gain element list after the first:
    an int is a common gain, a list is a delta for each band that is not zero.
    """

    def __init__(self, tag, independent, targets, domain, sign, scale, donor, gains):
        self.tag = tag
        self.independent = independent
        self.targets = targets
        self.domain = domain
        self.sign = sign
        self.scale = scale
        self.donor = donor
        self.gains = gains

    def count(self):
        return sum(1 + (cpe and select == 3) for cpe, _, select in self.targets)

    def write(self, writer, stream, sf):
        writer.put(2, 3)
        writer.put(self.tag, 4)
        writer.put(self.independent, 1)
        writer.put(len(self.targets) - 1, 3)
        for cpe, tag, select in self.targets:
            writer.put(cpe, 1)
            writer.put(tag, 4)
            if cpe:
                writer.put(select, 2)
        writer.put(self.domain, 1)
        writer.put(self.sign, 1)
        writer.put(self.scale, 2)
        writer.data += [int(bit) for bit in stream]
        coded = [book for book in books(stream) if book != 0]
        if len(self.gains) != self.count() - 1:
            raise ValueError('coupling gain count mismatch')
        for gain in self.gains:
            if self.independent:
                sf.put(writer, gain)
            elif isinstance(gain, int):
                writer.put(1, 1)
                sf.put(writer, gain)
            else:
                writer.put(0, 1)
                for band in range(len(coded)):
                    sf.put(writer, gain[band % len(gain)])


def program(layout, couplings):
    """A program configuration element of front elements and coupling channels, from its element identifier."""
    writer = PCE.Writer()
    writer.put(5, 3)
    writer.put(0, 4)
    writer.put(1, 2)
    writer.put(3, 4)
    for count, width in zip([len(layout), 0, 0, 0, 0, len(couplings)], (4, 4, 4, 2, 3, 4)):
        writer.put(count, width)
    writer.put(0, 3)
    for cpe, tag in layout:
        writer.put(cpe, 1)
        writer.put(tag, 4)
    for c in couplings:
        writer.put(c.independent, 1)
        writer.put(c.tag, 4)
    return writer


def coupled(base, donors, layout, couplings, sf):
    out = bytearray()
    for index, frame in enumerate(frames(base)):
        writer = program(layout, couplings) if index == 0 else PCE.Writer()
        if index == 0:
            writer.data += [0] * (-(56 + len(writer.data)) % 8)
            writer.put(0, 8)
        for c in couplings:
            c.write(writer, ics(donors[c.donor][index]), sf)
        writer.data += [int(bit) for bit in block(frame)]
        payload = writer.bytes()
        size = 7 + len(payload)
        header = bytearray(frame[:7])
        header[2] &= 0xfe
        header[3] = (header[3] & 0x3c) | (size >> 11 & 3)
        header[4] = size >> 3 & 0xff
        header[5] = (size & 7) << 5 | 0x1f
        header[6] = 0xfc
        out += header + payload
    return bytes(out)


VARIANTS = [
    ('stereo dependent before TNS', 'stereo', [Coupling(0, 0, [(1, 0, 3)], 0, 1, 1, 'tone', [[2, -1, 3, 0, -4, 1, 0, -2]])]),
    ('stereo dependent after TNS', 'stereo', [
        Coupling(3, 0, [(1, 0, 0)], 1, 0, 0, 'noise', []),
        Coupling(5, 0, [(1, 0, 2), (1, 0, 1)], 1, 0, 3, 'tone', [-1]),
    ]),
    ('stereo independent', 'stereo', [Coupling(1, 1, [(1, 0, 2), (1, 0, 1)], 0, 0, 2, 'tone', [3])]),
    ('3.0 mixed', '3.0', [
        Coupling(0, 0, [(0, 0, 0), (1, 0, 3), (0, 7, 0)], 0, 1, 0, 'noise', [[1, 0, -3, 2], 2, [4, -1, -1]]),
        Coupling(1, 1, [(0, 0, 0), (1, 0, 1)], 1, 0, 1, 'tone', [-2]),
    ]),
]

# Two coupling channel elements with one tag in a raw data block. The decoder refuses this stream.
REPEATED = [Coupling(2, 0, [(1, 0, 0)], 0, 0, 0, 'tone', []), Coupling(2, 0, [(1, 0, 0)], 1, 0, 0, 'tone', [])]

# The front elements of each base layout as (is_cpe, tag), in element order.
LAYOUTS = {'stereo': [(1, 0)], '3.0': [(0, 0), (1, 0)]}
FILES = {'stereo': 'stereo.aac', '3.0': '3.aac'}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    ffmpeg = subprocess.check_output(['ffmpeg', '-version'], text=True).splitlines()[0]
    text = '// Generated by scripts/gen-aac-cce-vectors.py.\n'
    text += '// Independent encoder and decoder: ' + ffmpeg + ', SHA-256 ' + PCE.provenance() + '\n'
    text += 'import "aac_vectors";\n\n'
    sf = Scalefactors()
    rows = []
    with tempfile.TemporaryDirectory() as directory:
        temp = Path(directory)

        def run(*argv):
            result = subprocess.run(['ffmpeg', '-v', 'error', '-nostdin', '-y', *argv], capture_output=True, text=True)
            if result.returncode or result.stderr:
                raise RuntimeError(f'FFmpeg exited {result.returncode}: {result.stderr}')

        def encode(name, source, layout, bitrate):
            run('-f', 'lavfi', '-i', source, '-af', f'aformat=channel_layouts={layout}', '-c:a', 'aac',
                '-b:a', str(bitrate), '-flags', '+bitexact', '-f', 'adts', str(temp / name))
            return (temp / name).read_bytes()

        burst = 'sin(2*PI*660*t)*0.3+0.4*sin(2*PI*3100*t)*lt(mod(t\\,0.043)\\,0.004)'
        bases = {
            'stereo': encode(FILES['stereo'], f'aevalsrc=0.4*sin(2*PI*440*t)|0.3*sin(2*PI*550*t)+{burst}:s={RATE}:d=0.12',
                             'stereo', 128000),
            '3.0': encode(FILES['3.0'], f'aevalsrc=0.3*sin(2*PI*330*t)|0.3*sin(2*PI*495*t)|{burst}:s={RATE}:d=0.12',
                          '3.0', 160000),
        }
        donors = {
            'tone': frames(encode('tone.aac', f'aevalsrc={burst}:s={RATE}:d=0.12', 'mono', 64000)),
            'noise': frames(encode('noise.aac', f'anoisesrc=d=0.12:c=pink:r={RATE}:a=0.2:seed=7', 'mono', 32000)),
        }
        for name, base, couplings in VARIANTS:
            for c in couplings:
                if len(donors[c.donor]) != len(frames(bases[base])):
                    raise ValueError('donor frame count')
            stream = coupled(bases[base], donors, LAYOUTS[base], couplings, sf)
            (temp / 'in.aac').write_bytes(stream)
            run('-i', str(temp / 'in.aac'), '-c:a', 'pcm_f32le', '-f', 'f32le', str(temp / 'out.f32'))
            run('-i', str(temp / FILES[base]), '-c:a', 'pcm_f32le', '-f', 'f32le', str(temp / 'plain.f32'))
            pcm = (temp / 'out.f32').read_bytes()
            plain = (temp / 'plain.f32').read_bytes()
            if pcm == plain:
                raise ValueError(name + ': coupling changes no sample')
            (temp / 'in.aac').write_bytes(coupled(bases[base], donors, LAYOUTS[base], [], sf))
            run('-i', str(temp / 'in.aac'), '-c:a', 'pcm_f32le', '-f', 'f32le', str(temp / 'layout.f32'))
            if (temp / 'layout.f32').read_bytes() != plain:
                raise ValueError(name + ': FFmpeg channel order')
            count = 2 if base == 'stereo' else 3
            if len(pcm) % (4 * count) != 0:
                raise ValueError('partial FFmpeg PCM frame')
            rows.append(f'    aac_vectors.Vector {{ name: "{name}", rate: {RATE}, channels: {count}, '
                        f'count: {len(pcm) // 4}, bytes: "{PCE.packed(stream)}", pcm: "{PCE.packed(pcm)}" }}')
            print(name, 'frames', len(frames(stream)))
        repeated = coupled(bases['stereo'], donors, LAYOUTS['stereo'], REPEATED, sf)
    text += f'pub const REPEATED: string = "{PCE.packed(repeated)}";\n\n'
    text += 'pub function vectors(): aac_vectors.Vector[] {\n  return [\n' + ',\n'.join(rows) + ',\n  ];\n}\n'
    target = ROOT / 'tests/stdlib/aac_cce_vectors.fern'
    if args.check:
        if not target.exists() or target.read_text() != text:
            parser.exit(1, 'AAC coupling channel vectors are stale; run scripts/gen-aac-cce-vectors.py\n')
    else:
        target.write_text(text)


if __name__ == '__main__':
    main()
