#!/usr/bin/env python3
"""Freeze independent libvorbisfile PCM for Ogg Vorbis transport cases."""
import argparse
import base64
import re
from pathlib import Path
import runpy
import struct
import subprocess
import tempfile
import zlib

ROOT = Path(__file__).resolve().parent.parent
PACKET = runpy.run_path(str(ROOT / 'scripts/gen-vorbis-vectors.py'))


def pack(data):
    return base64.b64encode(zlib.compress(data, 9)).decode()


def checksum(data):
    crc = 0
    for byte in data:
        crc ^= byte << 24
        for _ in range(8):
            crc = ((crc << 1) ^ (0x04c11db7 if crc & 0x80000000 else 0)) & 0xffffffff
    return crc


def page(serial, sequence, granule, flags, payload, lacing):
    if len(lacing) > 255 or sum(lacing) != len(payload):
        raise ValueError("Ogg lacing does not describe the page payload")
    data = bytearray(b'OggS' + bytes([0, flags]) + struct.pack('<qII', granule, serial, sequence) + bytes(4) + bytes([len(lacing)]) + bytes(lacing) + payload)
    data[22:26] = struct.pack('<I', checksum(data))
    return bytes(data)


def complete(serial, sequence, granule, flags, packets):
    lacing = []
    for packet in packets:
        lacing += [255] * (len(packet) // 255) + [len(packet) % 255]
    return page(serial, sequence, granule, flags, b''.join(packets), lacing)


def repage(values, counts, trim=0, offset=0, separate=False, long_comment=False):
    ident, comment, setup = values[:3]
    result = complete(42, 0, 0, 2, [ident])
    sequence = 1
    if long_comment:
        vendor = b'x' * 70000
        comment = b'\x03vorbis' + struct.pack('<I', len(vendor)) + vendor + struct.pack('<I', 0) + b'\x01'
        first = 255 * 255
        result += page(42, sequence, -1, 0, comment[:first], [255] * 255)
        sequence += 1
        result += complete(42, sequence, 0, 1, [comment[first:], setup])
        sequence += 1
    elif separate:
        for packet in [comment, setup]:
            result += complete(42, sequence, 0, 0, [packet])
            sequence += 1
    else:
        result += complete(42, sequence, 0, 0, [comment, setup])
        sequence += 1
    rendered = 0
    audio = values[3:]
    first = 0
    while first < len(audio):
        # Nonzero origins require the second audio packet to flush its page.
        end = min(first + (2 if first == 0 and (trim or offset) else 3), len(audio))
        rendered += sum(counts[first:end])
        granule = rendered - trim + offset
        if granule < 0:
            raise ValueError("negative granule for a completed Vorbis audio packet")
        result += complete(42, sequence, granule, 4 if end == len(audio) else 0, audio[first:end])
        sequence += 1
        first = end
    return result


def read_pcm(name, tracks, output):
    if len(tracks) < 4:
        raise ValueError(f'{name}: missing track count')
    count, = struct.unpack_from('<I', tracks)
    if not count or len(tracks) != 4 + 16 * count:
        raise ValueError(f'{name}: incomplete track inventory')
    expected = list(struct.iter_unpack('<IIQ', tracks[4:]))
    links = []
    for rate, channels, frames in expected:
        if not rate or not 1 <= channels <= 8 or frames >= 2**31:
            raise ValueError(f'{name}: invalid track dimensions')
        links.append([rate, channels, 0, bytearray()])
    previous = -1
    at = 0
    while at < len(output):
        if len(output) - at < 16:
            raise ValueError(f'{name}: truncated PCM header')
        link, rate, channels, frames = struct.unpack_from('<IIII', output, at)
        at += 16
        if link >= count or (rate, channels) != expected[link][:2]:
            raise ValueError(f'{name}: unexpected format for link {link}')
        if not frames:
            raise ValueError(f'{name}: empty PCM record')
        if link < previous:
            raise ValueError(f'{name}: PCM links out of order')
        previous = link
        size = frames * channels * 4
        if size > len(output) - at:
            raise ValueError(f'{name}: truncated PCM for link {link}')
        links[link][2] += frames
        links[link][3].extend(output[at:at + size])
        at += size
    if [tuple(link[:3]) for link in links] != expected:
        raise ValueError(f'{name}: decoded frame counts differ from track inventory')
    return links


def packet_sources(source):
    rows = re.findall(r'Vector \{ name: "([^"]+)"[^\n]*?counts: "([^"]+)"[^\n]*?ogg: "([^"]+)"', source)
    sources = {}
    for name, counts, encoded in rows:
        ogg = zlib.decompress(base64.b64decode(encoded))
        if not ogg and name.startswith('floor0-'):
            continue
        if not ogg:
            raise ValueError(f'empty encoded Vorbis fixture: {name}')
        if name in sources:
            raise ValueError(f'duplicate encoded Vorbis fixture: {name}')
        sources[name] = (ogg, zlib.decompress(base64.b64decode(counts)))
    names = [row[0] for row in PACKET['encoded_fixtures']()]
    if set(names) != sources.keys():
        raise ValueError(f'encoded Vorbis fixture inventory differs: {sorted(set(names) ^ sources.keys())}')
    return [(name, sources[name][0]) for name in names], sources['mono'], sources['stereo'][0]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--reference', type=Path, required=True)
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    source = (ROOT / 'tests/stdlib/vorbis_vectors.fern').read_text()
    fixtures, (mono, mono_counts), stereo = packet_sources(source)
    values = PACKET['packets'](mono)
    counts = struct.unpack('<' + 'I' * (len(values) - 3), mono_counts)
    fixtures += [('repage', repage(values, counts)), ('separate-headers', repage(values, counts, separate=True)),
                 ('continued-comment', repage(values, counts, long_comment=True)),
                 ('initial-trim', repage(values, counts, trim=128)),
                 ('initial-offset', repage(values, counts, offset=12345)),
                 ('chain-rate-channels', repage(values, counts) + stereo)]
    synthetic = PACKET['floor0_packets'](8, 1, 1, 0)
    small = complete(73, 0, 0, 2, synthetic[:1])
    small += complete(73, 1, 0, 0, synthetic[1:3])
    small += complete(73, 2, 95, 4, synthetic[3:])
    fixtures += [('floor0-smoke', small)]
    fixtures += [('initial-trim-one-packet', repage(synthetic, [0, 32, 32, 32], trim=32))]
    ending = complete(74, 0, 0, 2, synthetic[:1]) + complete(74, 1, 0, 0, synthetic[1:3])
    fixtures += [('final-trim-one-packet', ending + complete(74, 2, 64, 4, synthetic[3:]))]
    text = '// Generated by scripts/gen-vorbis-file-vectors.py.\n// Reference: Xiph libvorbisfile 1.3.7, public float API, seekable input.\n'
    text += 'pub struct Vector { name: string, encoded: string, formats: string, pcm: string }\n\n'
    text += 'pub function vectors(): Vector[] {\n  return [\n'
    smoke = text[:text.index('pub function vectors')]
    with tempfile.TemporaryDirectory() as directory:
        path = Path(directory) / 'input.ogg'
        for name, encoded in fixtures:
            path.write_bytes(encoded)
            output = subprocess.check_output([str(args.reference), 'seek', str(path)])
            tracks = subprocess.check_output([str(args.reference), 'tracks', str(path)])
            links = read_pcm(name, tracks, output)
            formats = b''.join(struct.pack('<III', *link[:3]) for link in links)
            pcm = b''.join(link[3] for link in links)
            row = f'Vector {{ name: "{name}", encoded: "{pack(encoded)}", formats: "{pack(formats)}", pcm: "{pack(pcm)}" }}'
            text += '    ' + row + ',\n'
            if name == 'floor0-smoke':
                smoke += 'pub function vector(): Vector {\n  return ' + row + ';\n}\n'
            print(name, len(encoded), [link[:3] for link in links])
    text += '  ];\n}\n'
    for name, content in [('vorbis_file_vectors.fern', text), ('vorbis_file_smoke_vectors.fern', smoke)]:
        target = ROOT / 'tests/stdlib' / name
        if args.check:
            if target.read_text() != content:
                parser.exit(1, f'{name} is stale\n')
        else:
            target.write_text(content)


if __name__ == '__main__':
    main()
