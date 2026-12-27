#!/usr/bin/env python3
"""Freeze ADTS HE-AAC v1 streams and their independent float PCM.

The encoders on the build hosts do not write SBR, so this script makes the
streams:

1. FFmpeg encodes an AAC-LC core at half the output rate, with a low cutoff.
2. The script writes an SBR payload for each frame, from a seeded generator, and
   puts it in a fill element before the END element of the raw data block.
   The payloads use each time grid class, delta coding in time and in
   frequency, both amplitude resolutions, coupled and independent channel
   pairs, added sinusoids, header changes, a CRC payload, extended data, and a
   frame with no payload. FFmpeg turns SBR off at that frame, and reports it.
3. FFmpeg finds the implicit SBR in the first frame and decodes each stream to
   float PCM at twice the core rate. FFmpeg gives a mono HE-AAC stream as two
   equal channels, and the script keeps the first.

The script derives the frequency band tables only to know how many values each
payload holds. FFmpeg reports an error for a payload that does not fit its
tables, and the script fails on any FFmpeg message.
"""
import argparse
import importlib.util
import math
from pathlib import Path
import random
import struct
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parent.parent


def load(name):
    spec = importlib.util.spec_from_file_location(name.replace('-', '_'), ROOT / 'scripts' / f'{name}.py')
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


PCE = load('gen-aac-pce-vectors')
CCE = load('gen-aac-cce-vectors')
TABLES = load('gen-aac-sbr-tables')

OFFSETS = [[-8, -7, -6, -5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7],
           [-5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13],
           [-5, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16],
           [-6, -4, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16],
           [-4, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16, 20],
           [-2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 9, 11, 13, 16, 20, 24]]
ROWS = {16000: 0, 22050: 1, 24000: 2, 32000: 3, 44100: 4, 48000: 4, 64000: 4, 88200: 5, 96000: 5}
CEIL_LOG2 = [0, 1, 2, 2, 3, 3]


def f32(x):
    return struct.unpack('<f', struct.pack('<f', x))[0]


def make_bands(start, stop, count):
    base = f32(math.pow(f32(stop / start), f32(1.0 / count)))
    product = f32(start)
    previous = start
    out = []
    for _ in range(count - 1):
        product = f32(product * base)
        present = round(product)
        out.append(present - previous)
        previous = present
    return out + [stop - previous]


def band_count(ratio, half, warp=1.0):
    return round(f32(f32(half * warp) * f32(math.log2(f32(ratio))))) * 2


def master(rate, h):
    """Return k0, k2 and the band widths of the master table, as ISO/IEC 14496-3, 4.6.18.3.2 derives them."""
    temp = 3000 if rate < 32000 else 4000 if rate < 64000 else 5000
    start_min = ((temp << 7) + (rate >> 1)) // rate
    stop_min = ((temp << 8) + (rate >> 1)) // rate
    k0 = start_min + OFFSETS[ROWS[rate]][h['start']]
    if h['stop'] < 14:
        k2 = stop_min + sum(sorted(make_bands(stop_min, 64, 13))[:h['stop']])
    else:
        k2 = (h['stop'] - 12) * k0
    k2 = min(k2, 64)
    if k2 - k0 > (48 if rate <= 32000 else 35 if rate == 44100 else 32):
        raise ValueError('too many subbands')
    if h['scale'] == 0:
        dk = h['alter'] + 1
        count = ((k2 - k0 + (dk & 2)) >> dk) << 1
        steps = [dk] * count
        diff = k2 - k0 - count * dk
        if diff < 0:
            steps[0] -= 1
            if diff < -1:
                steps[1] -= 1
        elif diff > 0:
            steps[-1] += 1
    else:
        half = 7 - h['scale']
        two = 49 * k2 > 110 * k0
        k1 = 2 * k0 if two else k2
        steps = sorted(make_bands(k0, k1, band_count(k1 / k0, half)))
        if not steps or min(steps) <= 0:
            raise ValueError('empty band')
        if two:
            upper = make_bands(k1, k2, band_count(k2 / k1, half, 0.76923076923076923077 if h['alter'] else 1.0))
            if min(upper) < steps[-1]:
                upper = sorted(upper)
                change = min(steps[-1] - upper[0], (upper[-1] - upper[0]) >> 1)
                upper[0] += change
                upper[-1] -= change
            steps += sorted(upper)
    if not steps or min(steps) <= 0 or not 0 <= h['xover'] < len(steps):
        raise ValueError('master table')
    return k0, k2, steps


def tables(rate, h):
    """Return the band counts of the low and high tables, and of the noise floor table."""
    k0, k2, steps = master(rate, h)
    n_high = len(steps) - h['xover']
    kx = k0 + sum(steps[:h['xover']])
    n_q = min(5, max(1, round(f32(h['noise'] * f32(math.log2(f32(k2 / kx)))))))
    return (n_high + 1) >> 1, n_high, n_q


def huffman_books(name, pattern, table):
    """Map each value of each book to its code and length."""
    entries = TABLES.book_entries(TABLES.reference(name, None), pattern, table)
    books = []
    at = 0
    for _, count, offset in table:
        code = 0
        book = {}
        for symbol, length in entries[at:at + count]:
            book[symbol + offset] = (code >> (32 - length), length)
            code += 1 << (32 - length)
        books.append(book)
        at += count
    return books


BOOKS = huffman_books('libavcodec/aac/aacdec_tab.c', r'static const uint8_t sbr_huffman_tab\[\]\[2\]', TABLES.BOOKS)
T_ENV_15, F_ENV_15, T_BAL_15, F_BAL_15, T_ENV_30, F_ENV_30, T_BAL_30, F_BAL_30, T_NOISE_30, T_NOISE_BAL_30 = range(10)


class Channel:
    """The values that the decoder keeps from one frame to the next, for one channel."""

    def __init__(self):
        self.envelopes = 0
        self.freq_res = [0]
        self.t_env = [0]
        self.env = [0] * 48
        self.noise = [0] * 5
        self.coded = False


class Payload:
    def __init__(self, rng, rate, header):
        self.rng = rng
        self.rate = rate
        self.h = header
        self.w = PCE.Writer()

    def flag(self, value):
        self.w.put(int(value), 1)

    def code(self, book, value):
        bits, length = BOOKS[book][value]
        self.w.put(bits, length)

    def header(self):
        h = self.h
        self.flag(h['amp'])
        self.w.put(h['start'], 4)
        self.w.put(h['stop'], 4)
        self.w.put(h['xover'], 3)
        self.w.put(0, 2)
        extra1 = (h['scale'], h['alter'], h['noise']) != (2, 1, 2)
        extra2 = (h['lim_bands'], h['lim_gains'], h['interp'], h['smooth']) != (2, 2, 1, 1)
        self.flag(extra1)
        self.flag(extra2)
        if extra1:
            self.w.put(h['scale'], 2)
            self.flag(h['alter'])
            self.w.put(h['noise'], 2)
        if extra2:
            self.w.put(h['lim_bands'], 2)
            self.w.put(h['lim_gains'], 2)
            self.flag(h['interp'])
            self.flag(h['smooth'])

    def grid(self, c, lead_extra):
        """Write a random time grid that starts where the previous frame ended."""
        rng = self.rng
        while True:
            classes = [2, 3] if lead_extra else [0, 1, 2, 3]
            kind = rng.choice(classes)
            if kind == 0:
                count = rng.choice([1, 2, 4])
                step = (16 + (count >> 1)) // count
                t = [step * i for i in range(count)] + [16]
                fields = [(count.bit_length() - 1, 2)]
                res = [rng.randrange(2)] * count
                pointer = 0
            else:
                lead = rng.randrange(4) if kind in (2, 3) else 0
                rel = rng.randrange(4) if kind in (1, 3) else 0
                count = lead + rel + 1
                if count > 5:
                    continue
                trail = 16 + (rng.randrange(4) if kind in (1, 3) else 0)
                first = lead_extra if kind in (2, 3) else 0
                leads = [rng.randrange(4) for _ in range(lead)]
                trails = [rng.randrange(4) for _ in range(rel)]
                t = [0] * (count + 1)
                t[0] = first
                t[count] = trail
                for i, v in enumerate(leads):
                    t[i + 1] = t[i] + 2 * v + 2
                for i, v in enumerate(trails):
                    t[count - 1 - i] = t[count - i] - 2 * v - 2
                if any(t[i - 1] >= t[i] for i in range(1, count + 1)):
                    continue
                width = CEIL_LOG2[count]
                pointer = rng.randrange(min(1 << width, count + 2)) if width else 0
                res = [rng.randrange(2) for _ in range(count)]
                fields = []
                if kind in (2, 3):
                    fields.append((first, 2))
                if kind in (1, 3):
                    fields.append((trail - 16, 2))
                if kind in (2, 3):
                    fields.append((lead, 2))
                if kind in (1, 3):
                    fields.append((rel, 2))
                fields += [(v, 2) for v in leads] + [(v, 2) for v in trails] + [(pointer, width)]
                fields += [(r, 1) for r in (reversed(res) if kind == 1 else res)]
            break
        self.w.put(kind, 2)
        if kind == 0:
            self.w.put(*fields[0])
            self.w.put(res[0], 1)
        else:
            for value, width in fields:
                self.w.put(value, width)
        amp = self.h['amp'] if not (kind == 0 and count == 1) else 0
        return {'count': count, 'res': res, 't': t, 'amp': amp, 'noises': 2 if count > 1 else 1}

    def values(self, c, g, bands, balance, delta_ok):
        """Choose the envelope values, then write each row in time or in frequency."""
        rng = self.rng
        n_low, n_high = bands
        odd = n_high & 1
        amp = g['amp']
        step = 2 if balance else 1
        if balance:
            centre, spread = (12 if amp else 24), 6
        else:
            centre, spread = (15 if amp else 30), 7
        t_book = (T_BAL_15 if balance else T_ENV_15) + (4 if amp else 0)
        width = (5 if balance else 6) + (0 if amp else 1)
        rows = [c.env[:]]
        res = [c.freq_res[-1]] + g['res']
        df = []
        for i in range(g['count']):
            count = n_high if res[i + 1] else n_low
            base = centre + rng.randrange(-spread, spread + 1)
            row = []
            for j in range(count):
                value = base + rng.randrange(-3, 4)
                row.append(max(0, min(127, value - value % step)))
            previous = rows[-1]
            refs = []
            for j in range(count):
                if res[i + 1] == res[i]:
                    k = j
                elif res[i + 1]:
                    k = (j + odd) >> 1
                else:
                    k = 0 if j == 0 else 2 * j - odd
                refs.append(previous[k])
            in_time = delta_ok and rng.randrange(2) == 1 and all((v - r) % step == 0 and (v - r) // step in BOOKS[t_book] for v, r in zip(row, refs))
            df.append(in_time)
            rows.append(row + [0] * (48 - count))
            delta_ok = True
        for value in df:
            self.flag(value)
        return rows, df, res, t_book, width, step

    def write_values(self, rows, df, res, t_book, width, step, bands):
        n_low, n_high = bands
        odd = n_high & 1
        for i, in_time in enumerate(df):
            count = n_high if res[i + 1] else n_low
            row = rows[i + 1]
            if in_time:
                for j in range(count):
                    if res[i + 1] == res[i]:
                        k = j
                    elif res[i + 1]:
                        k = (j + odd) >> 1
                    else:
                        k = 0 if j == 0 else 2 * j - odd
                    self.code(t_book, (row[j] - rows[i][k]) // step)
            else:
                self.w.put(row[0] // step, width)
                for j in range(1, count):
                    self.code(t_book + 1, (row[j] - row[j - 1]) // step)

    def noise_values(self, c, g, n_q, balance):
        rng = self.rng
        step = 2 if balance else 1
        rows = [c.noise[:]]
        df = []
        t_book = T_NOISE_BAL_30 if balance else T_NOISE_30
        f_book = F_BAL_30 if balance else F_ENV_30
        for _ in range(g['noises']):
            base = 12 + rng.randrange(-4, 5) if balance else 4 + rng.randrange(0, 12)
            row = [max(0, min(30, base + rng.randrange(-2, 3))) for _ in range(n_q)]
            row = [v - v % step for v in row]
            previous = rows[-1]
            in_time = c.coded and rng.randrange(2) == 1 and all((v - p) // step in BOOKS[t_book] for v, p in zip(row, previous))
            df.append(in_time)
            rows.append(row + [0] * (5 - n_q))
        return rows, df, t_book, f_book, step

    def write_noise(self, rows, df, n_q, t_book, f_book, step):
        for i, in_time in enumerate(df):
            row = rows[i + 1]
            if in_time:
                for j in range(n_q):
                    self.code(t_book, (row[j] - rows[i][j]) // step)
            else:
                self.w.put(row[0] // step, 5)
                for j in range(1, n_q):
                    self.code(f_book, (row[j] - row[j - 1]) // step)


def keep(c, g, rows, noise_rows):
    c.envelopes = g['count']
    c.freq_res = [c.freq_res[-1]] + g['res']
    c.t_env = g['t']
    c.env = rows[-1]
    c.noise = noise_rows[-1]
    c.coded = True


def sbr_payload(rng, rate, header, write_header, channels, pair, coupled, extension, bands, n_q):
    """The bits of one SBR payload, after the extension type."""
    p = Payload(rng, rate, header)
    p.flag(write_header)
    if write_header:
        p.header()
    p.flag(0)
    if pair:
        p.flag(coupled)
    count = 2 if pair else 1
    lead = [c.t_env[c.envelopes] - 16 if c.envelopes else 0 for c in channels]
    grids = [p.grid(channels[0], lead[0])]
    if pair:
        grids.append(dict(grids[0]) if coupled else p.grid(channels[1], lead[1]))
    if coupled:
        grids[1]['res'] = list(grids[0]['res'])
    plans = []
    # The delta flags of both channels come before the inverse filtering modes, so choose every value first.
    for side in range(count):
        c = channels[side]
        balance = coupled and side == 1
        env = p.values(c, grids[side], bands, balance, c.coded)
        noise = p.noise_values(c, grids[side], n_q, balance)
        for value in noise[1]:
            p.flag(value)
        plans.append((env, noise))
    for side in range(1 if coupled else count):
        for _ in range(n_q):
            p.w.put(rng.randrange(4), 2)
    order = [(0, 'env'), (0, 'noise'), (1, 'env'), (1, 'noise')] if coupled else \
        [(s, 'env') for s in range(count)] + [(s, 'noise') for s in range(count)]
    for side, what in order:
        env, noise = plans[side]
        if what == 'env':
            p.write_values(*env, bands)
        else:
            rows, df, t_book, f_book, step = noise
            p.write_noise(rows, df, n_q, t_book, f_book, step)
    for side in range(count):
        harmonic = rng.randrange(5) < 2
        p.flag(harmonic)
        if harmonic:
            for _ in range(bands[1]):
                p.flag(rng.randrange(10) < 3)
    p.flag(extension is not None)
    if extension is not None:
        identifier, data = extension
        body = [identifier >> 1, identifier & 1] + data
        body += [0] * (-len(body) % 8)
        size = len(body) // 8
        p.w.put(min(size, 15), 4)
        if size >= 15:
            p.w.put(size - 15, 8)
        p.w.data += body
    for side in range(count):
        env, noise = plans[side]
        keep(channels[side], grids[side], env[0], noise[0])
    return p.w.data


def checksum(bits):
    """The CRC of an SBR payload: x^10 + x^9 + x^5 + x^4 + x + 1 over its bits, which include the alignment bits."""
    value = 0
    for bit in bits:
        feedback = value >> 9 ^ bit
        value = value << 1 & 0x3ff
        if feedback:
            value ^= 0x233
    return value


def fill(bits, crc, damage=0):
    """A fill element with an SBR extension payload. `damage` changes bits of the CRC."""
    w = PCE.Writer()
    w.put(6, 3)
    body = [1, 1, 1, 0] if crc else [1, 1, 0, 1]
    if crc:
        bits = bits + [0] * (-(14 + len(bits)) % 8)
        body += [int(b) for b in format(checksum(bits) ^ damage, '010b')]
    body += bits
    body += [0] * (-len(body) % 8)
    count = len(body) // 8
    if count < 15:
        w.put(count, 4)
    else:
        w.put(15, 4)
        w.put(count - 14, 8)
    w.data += body
    return w.data


def splice(frame, element):
    """Put `element` before the END element of a one-block ADTS frame."""
    text = CCE.block(frame)
    bits = [int(b) for b in text[:-3]] + element + [1, 1, 1]
    bits += [0] * (-(56 + len(bits)) % 8)
    payload = bytes(int(''.join(map(str, bits[i:i + 8])), 2) for i in range(0, len(bits), 8))
    size = 7 + len(payload)
    header = bytearray(frame[:7])
    header[3] = (header[3] & 0xfc) | (size >> 11 & 3)
    header[4] = size >> 3 & 0xff
    header[5] = (header[5] & 0x1f) | (size & 7) << 5
    return bytes(header) + payload


def plan(index):
    """What frame `index` of each stream holds: a header, a payload, CRC, and extended data."""
    if index == 5:
        return None
    return {'header': index in (0, 3, 7, 9), 'crc': index == 2, 'extension': (0, []) if index == 4 else None, 'reset': index == 9}


CASES = [
    ('mono 44100', 22050, 1, False,
     {'amp': 0, 'start': 5, 'stop': 4, 'xover': 0, 'scale': 2, 'alter': 1, 'noise': 2, 'lim_bands': 2, 'lim_gains': 2, 'interp': 1, 'smooth': 1},
     {'start': 5, 'stop': 5, 'xover': 1, 'scale': 1, 'smooth': 0, 'interp': 0}),
    ('stereo 48000', 24000, 2, False,
     {'amp': 1, 'start': 3, 'stop': 1, 'xover': 0, 'scale': 2, 'alter': 0, 'noise': 1, 'lim_bands': 1, 'lim_gains': 0, 'interp': 0, 'smooth': 0},
     {'start': 1, 'stop': 2, 'xover': 1, 'scale': 3, 'lim_bands': 3, 'lim_gains': 3, 'smooth': 1}),
    ('stereo coupled 44100', 22050, 2, True,
     {'amp': 1, 'start': 6, 'stop': 4, 'xover': 0, 'scale': 0, 'alter': 1, 'noise': 3, 'lim_bands': 3, 'lim_gains': 1, 'interp': 1, 'smooth': 0},
     {'amp': 0, 'stop': 3, 'alter': 0, 'noise': 0}),
    ('mono 32000', 16000, 1, False,
     {'amp': 1, 'start': 2, 'stop': 14, 'xover': 2, 'scale': 3, 'alter': 1, 'noise': 2, 'lim_bands': 0, 'lim_gains': 2, 'interp': 1, 'smooth': 1},
     {'stop': 10, 'xover': 0, 'scale': 2, 'lim_bands': 2}),
]


def make(rate, channels, coupled, first, second, core, seed):
    rng = random.Random(seed)
    out = bytearray()
    states = [Channel() for _ in range(channels)]
    header = dict(first)
    active = False
    for index, frame in enumerate(CCE.frames(core)):
        p = plan(index)
        if p is None:
            out += frame
            active = False
            continue
        if p['reset']:
            header = {**header, **second}
            # New band tables: the first rows after the change are coded in frequency.
            for c in states:
                c.coded = False
        n_low, n_high, n_q = tables(2 * rate, header)
        if p['header']:
            active = True
        if not active:
            out += frame
            continue
        bits = sbr_payload(rng, rate, header, p['header'], states, channels == 2, coupled, p['extension'], (n_low, n_high), n_q)
        out += splice(frame, fill(bits, p['crc']))
    return bytes(out)


def stream(core):
    """Add an SBR payload with fixed band tables to each frame of a 22050 Hz ADTS stream of two channels."""
    rng = random.Random(0)
    states, header = [Channel(), Channel()], CASES[0][4]
    n_low, n_high, n_q = tables(44100, header)
    return b''.join(splice(frame, fill(sbr_payload(rng, 22050, header, index == 0, states, True, False, None, (n_low, n_high), n_q), False))
                    for index, frame in enumerate(CCE.frames(core)))


def run(*argv, expected=0):
    result = subprocess.run(['ffmpeg', '-v', 'error', '-nostdin', '-y', *argv], capture_output=True, text=True)
    lines = result.stderr.splitlines()
    # Frame 5 has no SBR payload, so FFmpeg turns SBR off there and reports it once.
    if result.returncode or len(lines) != expected or any(
            not line.endswith('No quantized data read for sbr_dequant.') for line in lines):
        raise RuntimeError(f'FFmpeg exited {result.returncode}, expected {expected} SBR diagnostics: {result.stderr}')


def reference_pcm(name, pcm, channels, frames):
    # The reference decoder emits stereo even for a mono HE-AAC stream.
    expected = frames * 2048 * 2 * 4
    if not frames or len(pcm) != expected:
        raise ValueError(f'{name}: expected {expected} PCM bytes for {frames} frames, got {len(pcm)}')
    if channels == 1:
        samples = memoryview(pcm).cast('I')
        if samples[::2] != samples[1::2]:
            raise ValueError(f'{name}: unequal mono channels')
        return samples[::2].tobytes()
    return pcm


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true')
    parser.add_argument('--keep', type=Path, help='a directory for the streams and the PCM')
    args = parser.parse_args()
    ffmpeg = subprocess.check_output(['ffmpeg', '-version'], text=True).splitlines()[0]
    text = '// Generated by scripts/gen-aac-sbr-vectors.py.\n'
    text += '// Independent encoder and decoder: ' + ffmpeg + ', SHA-256 ' + PCE.provenance() + '\n'
    text += 'pub struct Vector { name: string, rate: i32, channels: i32, count: i32, bytes: string, pcm: string }\n\n'
    rows = []
    extra = ''
    with tempfile.TemporaryDirectory() as directory:
        temp = args.keep or Path(directory)

        for seed, (name, rate, channels, coupled, first, second) in enumerate(CASES):
            layout = 'mono' if channels == 1 else 'stereo'
            source = '0.4*sin(2*PI*440*t)+0.2*sin(2*PI*(300+2000*t)*t)'
            if channels == 2:
                source += '|0.3*sin(2*PI*660*t)+0.15*sin(2*PI*1500*t)*lt(mod(t\\,0.09)\\,0.03)'
            core = temp / 'core.aac'
            run('-f', 'lavfi', '-i', f'aevalsrc={source}:s={rate}:d={12 * 1024 / rate:.4f}', '-af', f'aformat=channel_layouts={layout}',
                '-c:a', 'aac', '-b:a', str(48000 * channels), '-cutoff', str(rate * 4 // 10), '-flags', '+bitexact',
                '-f', 'adts', str(core))
            stream = make(rate, channels, coupled, first, second, core.read_bytes(), seed)
            (temp / 'he.aac').write_bytes(stream)
            run('-i', str(temp / 'he.aac'), '-c:a', 'pcm_f32le', '-f', 'f32le', str(temp / 'he.f32'), expected=1)
            pcm = (temp / 'he.f32').read_bytes()
            frames = len(CCE.frames(stream))
            pcm = reference_pcm(name, pcm, channels, frames)
            rows.append(f'    Vector {{ name: "{name}", rate: {2 * rate}, channels: {channels}, count: {len(pcm) // 4}, '
                        f'bytes: "{PCE.packed(stream)}", pcm: "{PCE.packed(pcm)}" }}')
            print(name, 'frames', frames)
        # One frame with a CRC, and the same frame with one wrong bit in the CRC.
        core = temp / 'core.aac'
        run('-f', 'lavfi', '-i', 'aevalsrc=0.3*sin(2*PI*440*t):s=22050:d=0.05', '-c:a', 'aac', '-flags', '+bitexact', '-f', 'adts', str(core))
        rng = random.Random(99)
        frame = CCE.frames(core.read_bytes())[0]
        header = CASES[0][4]
        n_low, n_high, n_q = tables(44100, header)
        bits = sbr_payload(rng, 22050, header, True, [Channel()], False, False, None, (n_low, n_high), n_q)
        extra += f'pub const PROTECTED: string = "{PCE.packed(splice(frame, fill(bits, True)))}";\n\n'
        extra += f'pub const DAMAGED: string = "{PCE.packed(splice(frame, fill(bits, True, 64)))}";\n\n'
    text += extra
    text += 'pub function vectors(): Vector[] {\n  return [\n' + ',\n'.join(rows) + ',\n  ];\n}\n'
    target = ROOT / 'tests/stdlib/aac_sbr_vectors.fern'
    if args.check:
        if not target.exists() or target.read_text() != text:
            parser.exit(1, 'AAC SBR vectors are stale; run scripts/gen-aac-sbr-vectors.py\n')
    else:
        target.write_text(text)


if __name__ == '__main__':
    main()
