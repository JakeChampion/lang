#!/usr/bin/env python3
"""Regenerate independent MP3 golden vectors with FFmpeg and scalar minimp3."""
import hashlib
import importlib.util
import math
import os
from pathlib import Path
import shutil
import struct
import subprocess
import tempfile
import urllib.request
import wave
import zlib

ROOT = Path(__file__).resolve().parent.parent
spec = importlib.util.spec_from_file_location('tables', ROOT / 'scripts/gen-mp3-tables.py')
tables = importlib.util.module_from_spec(spec)
spec.loader.exec_module(tables)
EX_SHA = '8437f3fc1d4d8ab2269a1624f5380a08df1967a048f8887789bae6e25db7db79'
ISO = {
    'l3-si_block.bit': '1d12956840638bf6b81164fc510c3e8269eeb038a51dc4548469e21a71e52b69',
    'l3-test45.bit': '384ccca2d558a3505bb2e7c2860e12aa3b651473ace655cda3a2c8cfb1b2fc53',
    'l3-test46.bit': 'c44f835c6efbfad67359aa327d78f0feaf22c443e191d68f80e6d2fefd6d8af5',
}
ISO_PCM = {
    'l3-si_block.bit': '7ed181c7dad40e7033d73303131345ac57b914fab9eb1ae8c00a263aa9b0b7cb',
    'l3-test45.bit': 'bd79ae04a9437ffa9794df9540c119b45c89b29488c6b6584cc32c3ccde21fe0',
    'l3-test46.bit': '5038a9c90f640474261da37833d3ad9c172301938a8e75c06d39e7ef1610edf1',
}


def download(name, expected):
    data = urllib.request.urlopen(f'https://raw.githubusercontent.com/lieff/minimp3/{tables.REV}/{name}', timeout=30).read()
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError(f"minimp3 source hash mismatch: {name}")
    return data


def reference(temp):
    (temp / 'minimp3.h').write_bytes(download('minimp3.h', tables.SHA))
    (temp / 'minimp3_ex.h').write_bytes(download('minimp3_ex.h', EX_SHA))
    shutil.copy(ROOT / 'scripts/audio-reference/mp3.c', temp / 'mp3.c')
    subprocess.run(['cc', '-O3', '-ffp-contract=off', '-o', str(temp / 'reference'), str(temp / 'mp3.c')], check=True)
    return temp / 'reference'


def frame_offsets(data):
    at = 0
    while data.startswith(b'ID3', at):
        header = data[at:at + 10]
        if len(header) != 10 or any(b >= 128 for b in header[6:]):
            raise ValueError("invalid ID3 header size")
        version, revision, flags = header[3:6]
        reserved_flags = {2: 0x3f, 3: 0x1f, 4: 0x0f}
        if version not in reserved_flags or revision == 255 or flags & reserved_flags[version]:
            raise ValueError("invalid ID3 version or flags")
        size = 0
        for b in header[6:]:
            size = size * 128 + b
        at += 10 + size
        if at > len(data):
            raise ValueError("truncated ID3 tag")
        if version == 4 and flags & 0x10:
            if data[at:at + 10] != b'3DI' + header[3:]:
                raise ValueError("invalid ID3 footer")
            at += 10
    offsets = []
    while at < len(data):
        if len(data) - at < 4:
            raise ValueError(f"truncated Layer III frame header at byte {at}")
        a, b, c = data[at + 1:at + 4]
        if data[at] != 255 or a & 0xe6 != 0xe2 or a & 0x18 == 0x08 or c & 3 == 2:
            raise ValueError(f"invalid Layer III frame header at byte {at}")
        if (b >> 2 & 3) == 3 or not 0 < b >> 4 < 15:
            raise ValueError(f"unsupported sample rate or bitrate at byte {at}")
        version = 1 if a & 8 else 2 if a & 16 else 25
        rates = [44100, 48000, 32000]
        rate = rates[b >> 2 & 3] // (1 if version == 1 else 2 if version == 2 else 4)
        kbps = ([0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320] if version == 1 else
                [0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160])[b >> 4]
        size = (144000 if version == 1 else 72000) * kbps // rate + (b >> 1 & 1)
        if size > len(data) - at:
            raise ValueError(f"truncated Layer III frame at byte {at}")
        offsets.append((at, size, rate, 1 if c >> 6 == 3 else 2))
        at += size
    return offsets


def signal(rate, cc, count):
    values = []
    for i in range(count):
        for ch in range(cc):
            value = int(17000 * math.sin(i * (0.14 + ch * 0.03)) + 4000 * math.sin(i * 1.41))
            if i % 301 < 12:
                value = (i * 179 + ch * 311) % 50000 - 25000
            values.append(value)
    return values


def write_wave(path, rate, cc, values):
    with wave.open(str(path), 'wb') as output:
        output.setnchannels(cc)
        output.setsampwidth(2)
        output.setframerate(rate)
        output.writeframes(struct.pack('<' + 'h' * len(values), *values))


def encoded(temp, rate, cc, *, gapless=False, vbr=False, values=None, joint=True, bitrate=None):
    if values is None:
        values = signal(rate, cc, int(rate * 0.025))
    write_wave(temp / 'source.wav', rate, cc, values)
    mode = ['-q:a', '1'] if vbr else ['-b:a', bitrate or ('32k' if rate < 32000 else '128k')]
    subprocess.run(['ffmpeg', '-v', 'error', '-y', '-i', str(temp / 'source.wav'), '-c:a', 'libmp3lame',
                    *mode, '-joint_stereo', '1' if joint else '0', '-write_xing', str(int(gapless)),
                    '-map_metadata', '-1', '-fflags', '+bitexact', '-flags:a', '+bitexact', str(temp / 'encoded.mp3')], check=True)
    data = (temp / 'encoded.mp3').read_bytes()
    offsets = frame_offsets(data)
    return data[offsets[0][0]:]


def pcm_of(temp, ref, data, gapless=False):
    path = temp / 'case.mp3'
    path.write_bytes(data)
    subprocess.run([str(ref), str(path), str(temp / 'reference.f32'), 'gapless' if gapless else 'raw'], check=True)
    return (temp / 'reference.f32').read_bytes()


def remuxed(temp, data):
    (temp / 'raw.mp3').write_bytes(data)
    subprocess.run(['ffmpeg', '-v', 'error', '-y', '-f', 'mp3', '-i', str(temp / 'raw.mp3'),
                    '-c:a', 'copy', '-map_metadata', '-1', '-write_xing', '1', '-fflags', '+bitexact',
                    str(temp / 'remux.mp3')], check=True)
    data = (temp / 'remux.mp3').read_bytes()
    data = data[frame_offsets(data)[0][0]:]
    tag = data.find(b'Lavf', 0, frame_offsets(data)[0][1])
    if tag < 0 or data[tag + 21:tag + 24] != bytes(3):
        raise ValueError("expected a remux tag with zero delay and padding")
    return data


def crc16(data):
    c = 65535
    for byte in data:
        c ^= byte << 8
        for _ in range(8):
            c = ((c << 1) ^ (0x8005 if c & 0x8000 else 0)) & 65535
    return c


def protected_silence():
    header = bytes.fromhex('fffa9000')
    side = bytes(32)
    crc = crc16(header[2:] + side)
    return header + crc.to_bytes(2, 'big') + side + bytes(417 - 38)


def switched(rate=8000, block=2, mixed=True):
    version = 3 if rate >= 32000 else 2 if rate >= 16000 else 0
    rates = {3: [44100, 48000, 32000], 2: [22050, 24000, 16000], 0: [11025, 12000, 8000]}[version]
    region = (72 if rate == 8000 else 36) if block == 2 else (36 if version == 3 else 108 if rate == 8000 else 54)
    def field(value, width):
        return format(value, f'0{width}b')
    def granule(kind):
        active = kind == block
        fields = [(9 if active else 0, 12), (region // 2 + 7 if active else 0, 9),
                  (180, 8), (0, 4 if version == 3 else 9), (1, 1), (kind, 2),
                  (int(mixed and kind == 2), 1), (1, 10), (0, 9)]
        if version == 3:
            fields += [(0, 1)]
        return ''.join(field(v, n) for v, n in fields + [(0, 1), (0, 1)])
    count = 2 if version == 3 else 1
    kinds = [2] * (count * 2) if block == 2 else [1, 2, 2, 3]
    frames = []
    for at in range(0, len(kinds), count):
        side = '0' * (20 if version == 3 else 10)
        payload = ''
        for kind in kinds[at:at + count]:
            side += granule(kind) * 2
            if kind == block:
                # Table zero consumes no bits. Table one codes six zero pairs, then +/- one.
                payload += '1' * 6 + '010' + '1' * 6 + '011'
        if len(side) != (256 if version == 3 else 136):
            raise ValueError(f"invalid side information length {len(side)}")
        data = int(payload.ljust((len(payload) + 7) // 8 * 8, '0') or '0', 2).to_bytes((len(payload) + 7) // 8, 'big')
        header = bytes([255, 0xe3 | (version << 3), 0x10 | (rates.index(rate) << 2), 0])
        size = (144000 * 32 if version == 3 else 72000 * 8) // rate
        frame = header + int(side, 2).to_bytes(len(side) // 8, 'big') + data
        if len(frame) > size:
            raise ValueError(f"encoded frame exceeds its {size}-byte slot")
        frames.append(frame.ljust(size, b'\0'))
    return b''.join(frames)


def check_mixed_pcm(pcm):
    if len(pcm) != 2304 * 4:
        raise ValueError(f"expected 2304 mixed-block samples, got {len(pcm)} PCM bytes")
    left_active = right_active = distinct = False
    for left, right in struct.iter_unpack('<ff', pcm):
        if not (math.isfinite(left) and math.isfinite(right)):
            raise ValueError("nonfinite mixed-block PCM")
        left_active |= left != 0
        right_active |= right != 0
        distinct |= left != right
    if not (left_active and right_active and distinct):
        raise ValueError("expected distinct non-silent mixed-block channels")


def main():
    cases = []
    mixed = switched()
    with tempfile.TemporaryDirectory() as temp:
        temp = Path(temp)
        ref = reference(temp)
        for index, rate in enumerate([8000, 11025, 12000, 16000, 22050, 24000, 32000, 44100, 48000]):
            cc = 1 + index % 2
            data = encoded(temp, rate, cc)
            cases.append((f'mpeg-{rate}-{cc}', data, rate, cc, False, pcm_of(temp, ref, data)))
        for rate, cc in [(16000, 2), (48000, 2)]:
            source = signal(rate, cc, rate // 40)
            data = encoded(temp, rate, cc, gapless=True, vbr=True, values=source)
            pcm = pcm_of(temp, ref, data, True)
            if len(pcm) != len(source) * 4:
                raise ValueError(f"gapless VBR at {rate} Hz: expected {len(source)} float32 samples, got {len(pcm)} bytes")
            cases.append((f'gapless-vbr-{rate}', data, rate, cc, True, pcm))
        for name, count in [('l3-si_block.bit', 20), ('l3-test45.bit', 8), ('l3-test46.bit', 8)]:
            data = download('vectors/' + name, ISO[name])
            offsets = frame_offsets(data)
            end = offsets[count - 1][0] + offsets[count - 1][1]
            data = data[:end]
            rate, cc = offsets[0][2:]
            cases.append((name, data, rate, cc, False, pcm_of(temp, ref, data)))
        data = remuxed(temp, encoded(temp, 48000, 2))
        cases.append(('remux-zero-padding', data, 48000, 2, True, pcm_of(temp, ref, data, True)))
        data = protected_silence() * 2
        cases.append(('protected-silence', data, 44100, 2, False, pcm_of(temp, ref, data)))
        # ISO PCM checks cover the intensity-stereo cases. FFmpeg checks the other cases.
        for name, data, rate, cc, gapless, pcm in cases:
            path = temp / 'verify.mp3'
            path.write_bytes(data)
            if not gapless:
                samples = sum((1152 if rate >= 32000 else 576) * channels
                              for _, _, rate, channels in frame_offsets(data))
                if len(pcm) != samples * 4:
                    raise ValueError(f"{name}: expected {samples} raw samples, got {len(pcm)} PCM bytes")
            b = struct.unpack('<' + 'f' * (len(pcm) // 4), pcm)
            if name in ISO_PCM:
                source = download('vectors/' + name.removesuffix('.bit') + '.pcm', ISO_PCM[name])
                values = source[:len(pcm)//2]
                a = [v / 32768 for v in struct.unpack('<' + 'h' * (len(values)//2), values)]
                if not b or len(a) != len(b) or not all(abs(x - y) <= 1 / 32768 for x, y in zip(a, b)):
                    raise ValueError(f"{name}: scalar PCM differs from the ISO reference")
            else:
                actual = subprocess.run(['ffmpeg', '-v', 'error', '-f', 'mp3', '-i', str(path), '-f', 'f32le', 'pipe:1'], capture_output=True, check=True).stdout
                if not pcm or len(actual) != len(pcm):
                    raise ValueError(f"{name}: FFmpeg returned {len(actual)} bytes for {len(pcm)} bytes of scalar PCM")
                a = struct.unpack('<' + 'f' * (len(actual) // 4), actual)
                if not all(abs(x - y) < 0.0001 for x, y in zip(a, b)):
                    raise ValueError(f"{name}: scalar PCM differs from FFmpeg")
        (temp / 'mixed8k.mp3').write_bytes(mixed)
        mixed_pcm = subprocess.run(['ffmpeg', '-v', 'error', '-f', 'mp3', '-i', str(temp / 'mixed8k.mp3'), '-f', 'f32le', 'pipe:1'], capture_output=True, check=True).stdout
        check_mixed_pcm(mixed_pcm)
    lines = ['// Generated by scripts/gen-mp3-vectors.py.',
             '// minimp3 reference: ' + tables.REV + ' (CC0).',
             'pub struct Vector { name: string, bytes: string, rate: i32, channels: i32, gapless: boolean, samples: i32, crc: u32 }',
             'pub function cases(): Vector[] {', '  return [']
    for name, data, rate, cc, gapless, pcm in cases:
        lines.append(f'    Vector {{ name: "{name}", bytes: "{data.hex()}", rate: {rate}, channels: {cc}, gapless: {str(gapless).lower()}, samples: {len(pcm)//4}, crc: {zlib.crc32(pcm)}u32 }},')
    lines += ['  ];', '}', '', 'pub struct Independent { bytes: string, pcm: string }',
              'pub function mixed8k(): Independent {',
              f'  return Independent {{ bytes: \"{mixed.hex()}\", pcm: \"{mixed_pcm.hex()}\" }};', '}', '']
    path = ROOT / 'tests/stdlib/mp3_vectors.fern'
    path.write_text('\n'.join(lines))
    compiler = os.environ.get('FERN') or subprocess.check_output([str(ROOT / 'bootstrap/bootstrap.sh'), 'stage0'], text=True).strip()
    subprocess.run([compiler, '-fmt', '-w', str(path)], check=True)
    print(f'{len(cases)} scalar golden vectors and one independent 8 kHz mixed-block vector')


if __name__ == '__main__':
    main()
