#!/usr/bin/env python3
"""Freeze ADTS HE-AAC v2 streams and their independent float PCM.

The encoders on the build hosts do not write parametric stereo, so this script
puts parameters from a seeded generator into the SBR payload of a mono FFmpeg
stream. `gen-aac-sbr-vectors.py` writes the SBR data.

The streams use each intensity and coherence mode, delta coding in time and in
frequency, both frame classes, frames with no envelope, and a change between 20
and 34 parameter bands. FFmpeg decodes each stream.

For a subband with a negative centre frequency, FFmpeg takes the conjugate of
the phase matrix at the start of an envelope only, and it also does so for two
subbands with a positive one. The streams with phases hold no signal below
1500 Hz, so those subbands hold no signal that the comparison can see.

`ABSENT` is the first stream with no parameters in the frame that has no
envelope. Both keep the last matrices, so both must give the same PCM.
"""
import argparse
import importlib.util
from pathlib import Path
import random
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parent.parent


def load(name):
    spec = importlib.util.spec_from_file_location(name.replace('-', '_'), ROOT / 'scripts' / f'{name}.py')
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


SBR = load('gen-aac-sbr-vectors')
PCE = SBR.PCE
CCE = SBR.CCE
BOOKS = SBR.huffman_books('libavcodec/aacpsdata.c', r'static const uint8_t aacps_huff_tabs\[\]\[2\]', SBR.TABLES.PS_BOOKS)
F_IID_FINE, T_IID_FINE, F_IID, T_IID, F_ICC, T_ICC, F_IPD, T_IPD, F_OPD, T_OPD = range(10)
MODES = [10, 20, 34, 10, 20, 34]
PHASE_MODES = [5, 11, 17, 5, 11, 17]
COUNTS = [[0, 1, 2, 4], [1, 2, 3, 4]]

HEADER = {'amp': 1, 'start': 5, 'stop': 4, 'xover': 0, 'scale': 2, 'alter': 1, 'noise': 2, 'lim_bands': 2, 'lim_gains': 2, 'interp': 1, 'smooth': 1}

LOW = '0.25*sin(2*PI*440*t)+0.15*sin(2*PI*(200+2500*t)*t)+0.1*sin(2*PI*70*t)*lt(mod(t\\,0.11)\\,0.04)'
HIGH = '0.25*sin(2*PI*1900*t)+0.15*sin(2*PI*(2500+2500*t)*t)+0.1*sin(2*PI*3300*t)*(1+sin(2*PI*20*t))'

# Each stream: a name, the core rate, the source, and the parameters of each frame.
# `iid` and `icc` give the mode of a header, `none` a frame with no parameters, and `empty` a frame with no envelope.
CASES = [
    ('default 20 bands', 22050, LOW, [
        {'iid': 1, 'icc': 1}, {}, {}, {}, {'iid': 4, 'icc': 0}, {}, {'empty': True}, {}, {'iid': 0, 'icc': 4}, {}]),
    ('fine 34 bands', 24000, LOW, [
        {'iid': 5, 'icc': 2}, {}, {}, {'iid': 1, 'icc': 4}, {}, {'iid': 2, 'icc': 3}, {}, {'empty': True}, {'iid': 0, 'icc': 5}, {}]),
    ('late header', 16000, LOW, [
        {'before': True}, {'before': True}, {'iid': None, 'icc': 1}, {}, {'iid': 3, 'icc': None}, {}]),
    ('phases', 22050, HIGH, [
        {'iid': 1, 'icc': 1, 'phases': True}, {}, {}, {}, {'iid': 3, 'icc': 1, 'phases': True}, {}, {}, {}]),
    ('phases 34 bands', 22050, HIGH, [
        {'iid': 2, 'icc': 2, 'phases': True}, {}, {}, {}, {}, {'iid': 4, 'icc': 5, 'phases': True}, {}, {}]),
]


class Parameters:
    """The parameter values that the decoder keeps from one frame to the next."""

    def __init__(self, rng):
        self.rng = rng
        self.iid = self.icc = None
        self.phases = False
        self.rows = {}
        self.w = None

    def row(self, name, book, bands, low, high, wrap=False):
        rng = self.rng
        centre = rng.randrange(low // 2, high // 2 + 1)
        values = [max(low, min(high, centre + rng.randrange(-2, 3))) for _ in range(bands)]
        last = self.rows.get(name)
        def steps(refs):
            found = [v - r for v, r in zip(values, refs)]
            return [d & 7 for d in found] if wrap else found
        in_time = last is not None and len(last) == bands and rng.randrange(2) == 1
        deltas = steps(last) if in_time else steps([0] + values[:-1])
        if in_time and any(d not in BOOKS[book + 1] for d in deltas):
            in_time, deltas = False, steps([0] + values[:-1])
        self.w.put(int(in_time), 1)
        for d in deltas:
            bits, length = BOOKS[book + int(in_time)][d]
            self.w.put(bits, length)
        self.rows[name] = values

    def frame(self, plan):
        """The bits of the parameters of one frame, after the extension identifier."""
        rng = self.rng
        self.w = w = PCE.Writer()
        header = 'iid' in plan
        w.put(int(header), 1)
        if header:
            self.iid, self.icc, self.phases = plan['iid'], plan['icc'], plan.get('phases', False)
            self.rows = {}
            for mode in (self.iid, self.icc):
                w.put(int(mode is not None), 1)
                if mode is not None:
                    w.put(mode, 3)
            w.put(int(self.phases), 1)
        coded = 0 if plan.get('empty') else rng.randrange(2)
        index = 0 if plan.get('empty') else rng.randrange(1 - coded, 4)
        w.put(coded, 1)
        w.put(index, 2)
        count = COUNTS[coded][index]
        if coded:
            for border in sorted(rng.sample(range(2, 32), count)):
                w.put(border, 5)
        if self.iid is not None:
            most = 15 if self.iid > 2 else 7
            for _ in range(count):
                self.row('iid', F_IID_FINE if self.iid > 2 else F_IID, MODES[self.iid], -most, most)
        if self.icc is not None:
            for _ in range(count):
                self.row('icc', F_ICC, MODES[self.icc], 0, 7)
        if self.phases:
            outer, self.w = w, PCE.Writer()
            self.w.put(0, 2)
            self.w.put(1, 1)
            for _ in range(count):
                self.row('ipd', F_IPD, PHASE_MODES[self.iid], 0, 7, True)
                self.row('opd', F_OPD, PHASE_MODES[self.iid], 0, 7, True)
            self.w.put(0, 1)
            self.w.align()
            size = len(self.w.data) // 8
            outer.put(min(size, 15), 4)
            if size >= 15:
                outer.put(size - 15, 8)
            outer.data += self.w.data
            self.w = outer
        return self.w.data


def make(rate, plans, core, seed):
    rng = random.Random(seed)
    parameters = Parameters(rng)
    state = SBR.Channel()
    n_low, n_high, n_q = SBR.tables(2 * rate, HEADER)
    out = bytearray()
    for index, (frame, plan) in enumerate(zip(CCE.frames(core), plans)):
        extension = None if plan.get('none') else (2, parameters.frame(plan))
        if plan.get('before'):
            # Parameters before the first header: no envelope, and no enabled parameter.
            extension = (2, [0, 0, 0, 0])
        bits = SBR.sbr_payload(rng, rate, HEADER, index == 0, [state], False, False, extension, (n_low, n_high), n_q)
        out += SBR.splice(frame, SBR.fill(bits, False))
    return bytes(out)


def stream(core):
    """Add SBR and parametric stereo of 20 bands to each frame of a 22050 Hz ADTS stream of one channel."""
    count = len(CCE.frames(core))
    return make(22050, [{'iid': 1, 'icc': 1}] + [{}] * (count - 1), core, 0)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true')
    parser.add_argument('--keep', type=Path, help='a directory for the streams and the PCM')
    args = parser.parse_args()
    ffmpeg = subprocess.check_output(['ffmpeg', '-version'], text=True).splitlines()[0]
    text = '// Generated by scripts/gen-aac-ps-vectors.py.\n'
    text += '// Independent encoder and decoder: ' + ffmpeg + ', SHA-256 ' + PCE.provenance() + '\n'
    text += 'pub struct Vector { name: string, rate: i32, count: i32, bytes: string, pcm: string }\n\n'
    rows = []
    with tempfile.TemporaryDirectory() as directory:
        temp = args.keep or Path(directory)
        for seed, (name, rate, source, plans) in enumerate(CASES):
            core = temp / 'core.aac'
            SBR.run('-f', 'lavfi', '-i', f'aevalsrc={source}:s={rate}:d={len(plans) * 1024 / rate:.4f}', '-c:a', 'aac', '-b:a', '48000',
                    '-cutoff', str(rate * 4 // 10), '-flags', '+bitexact', '-f', 'adts', str(core))
            stream = make(rate, plans, core.read_bytes(), seed)
            if seed == 0:
                absent = make(rate, [{'none': True} if plan.get('empty') else plan for plan in plans], core.read_bytes(), seed)
                text += f'pub const ABSENT: string = "{PCE.packed(absent)}";\n\n'
            label = name.replace(' ', '-')
            (temp / f'{label}.aac').write_bytes(stream)
            SBR.run('-i', str(temp / f'{label}.aac'), '-c:a', 'pcm_f32le', '-f', 'f32le', str(temp / f'{label}.f32'))
            pcm = (temp / f'{label}.f32').read_bytes()
            expected = len(plans) * 2048 * 2 * 4
            if len(pcm) != expected:
                raise ValueError(f'{name}: expected {expected} PCM bytes, got {len(pcm)}')
            rows.append(f'    Vector {{ name: "{name}", rate: {2 * rate}, count: {len(pcm) // 4}, bytes: "{PCE.packed(stream)}", pcm: "{PCE.packed(pcm)}" }}')
            print(name, 'frames', len(plans))
    text += 'pub function vectors(): Vector[] {\n  return [\n' + ',\n'.join(rows) + ',\n  ];\n}\n'
    target = ROOT / 'tests/stdlib/aac_ps_vectors.fern'
    if args.check:
        if not target.exists() or target.read_text() != text:
            parser.exit(1, 'AAC PS vectors are stale; run scripts/gen-aac-ps-vectors.py\n')
    else:
        target.write_text(text)


if __name__ == '__main__':
    main()
