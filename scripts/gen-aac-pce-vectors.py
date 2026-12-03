#!/usr/bin/env python3
"""Freeze ADTS AAC-LC streams of channel configuration 0 and their independent float PCM.

The FFmpeg encoder writes a program configuration element in the first raw
data block for each layout here. FFmpeg decodes the streams to float PCM.
FFmpeg gives the channels in element order, so this script puts them in WAVE
speaker order with its own map of the program configuration.
The quad stream also gives an AudioSpecificConfig that holds its program
configuration, for the raw access unit path.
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
# FFmpeg writes the pairs of 6.0(front) in an element order that is not the order of its program configuration.
LAYOUTS = ['2.1', 'quad', 'hexagonal', '7.0', '6.0(front)']
# FFmpeg writes a side single channel for 6.1.
UNSUPPORTED = ['6.1']
# The WAVE position of the first channel of each (section, kind), as in std/audio/aac/config.
PLACES = {(0, 0): 2, (0, 1): 0, (1, 1): 9, (2, 0): 8, (2, 1): 4, (3, 3): 3}


class Reader:
    def __init__(self, data, at):
        self.bits = ''.join(f'{byte:08b}' for byte in data)
        self.at = at

    def read(self, width):
        value = int(self.bits[self.at:self.at + width], 2)
        self.at += width
        return value


class Writer:
    def __init__(self):
        self.data = []

    def put(self, value, width):
        if not 0 <= value < 1 << width:
            raise ValueError('value does not fit field width')
        self.data += [value >> (width - 1 - i) & 1 for i in range(width)]

    def align(self):
        self.data += [0] * (-len(self.data) % 8)

    def bytes(self):
        self.align()
        return bytes(int(''.join(map(str, self.data[i:i + 8])), 2) for i in range(0, len(self.data), 8))


def program(reader, writer):
    """Copy a program configuration element from its tag and return its (section, kind) list."""
    def copy(width):
        value = reader.read(width)
        writer.put(value, width)
        return value

    copy(4 + 2 + 4)
    counts = [copy(width) for width in (4, 4, 4, 2, 3, 4)]
    for width in (4, 4, 3):
        if copy(1):
            copy(width)
    layout = []
    for section in range(4):
        for _ in range(counts[section]):
            kind = copy(1) if section < 3 else 3
            copy(4)
            layout.append((section, kind))
    for _ in range(counts[4]):
        copy(4)
    for _ in range(counts[5]):
        copy(5)
    reader.at += -reader.at % 8
    writer.align()
    for _ in range(copy(8)):
        copy(8)
    return layout


def frames(stream):
    if not stream:
        raise ValueError("empty ADTS stream")
    at = 0
    while at < len(stream):
        if len(stream) - at < 7 or stream[at] != 0xff or stream[at + 1] & 0xf6 != 0xf0:
            raise ValueError(f'invalid ADTS header at byte {at}')
        size = (stream[at + 3] & 3) << 11 | stream[at + 4] << 3 | stream[at + 5] >> 5
        header = 7 if stream[at + 1] & 1 else 7 + 2 * (1 + (stream[at + 6] & 3))
        if size <= header or size > len(stream) - at:
            raise ValueError(f'invalid ADTS frame size {size} at byte {at}')
        yield stream[at:at + size]
        at += size


def check_pcm(name, stream, channels, pcm):
    blocks = sum(1 + (frame[6] & 3) for frame in frames(stream))
    expected = blocks * 1024 * channels * 4
    if len(pcm) != expected:
        raise ValueError(f'{name}: expected {expected} PCM bytes, got {len(pcm)}')


def first_program(stream):
    if not stream[1] & 1:
        raise ValueError('unprotected ADTS')
    if ((stream[2] & 1) << 2 | stream[3] >> 6) != 0:
        raise ValueError('channel configuration 0')
    reader = Reader(stream, 7 * 8)
    if reader.read(3) != 5:
        raise ValueError('program configuration first')
    writer = Writer()
    return program(reader, writer), writer


def order(layout):
    """Give the output channel of each channel in element order."""
    places = []
    for section, kind in layout:
        place = PLACES[(section, kind)]
        if place == 0 and 0 in places:
            place = 6
        places += [place, place + 1] if kind == 1 else [place]
    if len(set(places)) != len(places):
        raise ValueError('duplicate speaker positions')
    ranked = sorted(places)
    return [ranked.index(place) for place in places]


def asc(stream):
    """An AudioSpecificConfig with the program configuration of the first frame."""
    _, pce = first_program(stream)
    writer = Writer()
    writer.put(2, 5)
    writer.put(stream[2] >> 2 & 15, 4)
    writer.put(0, 4)
    writer.put(0, 3)
    writer.data += pce.data
    return writer.bytes()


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
    text = '// Generated by scripts/gen-aac-pce-vectors.py.\n'
    text += '// Independent encoder and decoder: ' + ffmpeg + ', SHA-256 ' + provenance() + '\n'
    text += 'import "aac_vectors";\n\n'
    rows = []
    unsupported = []
    with tempfile.TemporaryDirectory() as directory:
        temp = Path(directory)

        def encode(layout):
            count = int(subprocess.check_output(
                ['ffprobe', '-v', 'error', '-f', 'lavfi', '-i', f'anullsrc=cl={layout}',
                 '-show_entries', 'stream=channels', '-of', 'csv=p=0'], text=True))
            inputs = []
            for channel in range(count):
                inputs += ['-f', 'lavfi', '-i', f'sine=f={300 + 170 * channel}:d=0.03:r=48000']
            graph = ''.join(f'[{i}]' for i in range(count)) + f'join=inputs={count}:channel_layout={layout}'
            subprocess.run(['ffmpeg', '-v', 'error', '-nostdin', '-y', *inputs, '-filter_complex', graph,
                            '-c:a', 'aac', '-b:a', f'{48000 * count}', '-f', 'adts', str(temp / 'out.aac')], check=True)
            return (temp / 'out.aac').read_bytes(), count

        for layout in LAYOUTS:
            stream, count = encode(layout)
            elements, _ = first_program(stream)
            subprocess.run(['ffmpeg', '-v', 'error', '-nostdin', '-y', '-i', str(temp / 'out.aac'),
                            '-c:a', 'pcm_f32le', '-f', 'f32le', str(temp / 'out.f32')], check=True)
            pcm = (temp / 'out.f32').read_bytes()
            outputs = order(elements)
            check_pcm(layout, stream, count, pcm)
            if len(outputs) != count:
                raise ValueError(f'{layout}: invalid output channel order {outputs}')
            placed = bytearray(len(pcm))
            for frame in range(len(pcm) // (4 * count)):
                for channel in range(count):
                    source = 4 * (frame * count + channel)
                    target = 4 * (frame * count + outputs[channel])
                    placed[target:target + 4] = pcm[source:source + 4]
            rows.append(f'    aac_vectors.Vector {{ name: "{layout}", rate: 48000, channels: {count}, '
                        f'count: {len(pcm) // 4}, bytes: "{packed(stream)}", pcm: "{packed(bytes(placed))}" }}')
            print(layout, 'frames', len(list(frames(stream))), 'order', outputs)
            if layout == 'quad':
                text += f'pub const QUAD_ASC: string = "{asc(stream).hex()}";\n\n'
        for layout in UNSUPPORTED:
            stream, _ = encode(layout)
            unsupported.append(f'    "{packed(stream)}"')
    text += 'pub function vectors(): aac_vectors.Vector[] {\n  return [\n' + ',\n'.join(rows) + ',\n  ];\n}\n\n'
    text += 'pub function unsupported(): string[] {\n  return [\n' + ',\n'.join(unsupported) + ',\n  ];\n}\n'
    target = ROOT / 'tests/stdlib/aac_pce_vectors.fern'
    if args.check:
        if not target.exists() or target.read_text() != text:
            parser.exit(1, 'AAC program configuration vectors are stale; run scripts/gen-aac-pce-vectors.py\n')
    else:
        target.write_text(text)


if __name__ == '__main__':
    main()
