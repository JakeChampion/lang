"""Construct source-profile to sRGB bytes with exact arithmetic, plus offline LittleCMS observations."""
from decimal import Decimal
from fractions import Fraction
import gzip
import hashlib
import itertools
import json
from pathlib import Path
import platform
import random
import struct
import sys

sys.path.insert(0, str(Path(__file__).parent))
from generate_icc_matrix_trc_eval import curve, decimal_reference, frozen_model, linear_reference
from generate_icc_srgb_destination import MATRIX, encode, quantize, solve

ROOT = Path(__file__).resolve().parents[1]
FROZEN = ROOT / 'tests/fixtures/icc-feasibility-srgb.icc'
IDENTITY_MATRIX = [65536, 0, 0, 0, 65536, 0, 0, 0, 65536]
# Synthetic colorant columns in row order. The names describe the shape, not conformance to a standard.
WIDE_A = [33758, 19130, 10302, 15807, 45364, 4365, -72, 2746, 51387]
WIDE_B = [39957, 13455, 9778, 20388, 41006, 4142, 1278, 3991, 48798]
WIDE_C = [52278, 8860, 2051, 18874, 46655, 7, 0, 0, 54060]
# ICC parametric function 3 coefficients: g, a, b, c, d.
POWER_22 = [144128, 65536, 0, 65536, 0]
POWER_18 = [117965, 65536, 0, 65536, 0]
SEGMENT = [145636, 59632, 5904, 14564, 5308]


def sha(data):
    return hashlib.sha256(data).hexdigest()


def profiles():
    """The frozen profile, then copies with new colorant numerators and new shared curve coefficients."""
    raw = FROZEN.read_bytes()
    manifest = json.loads((ROOT / 'tests/fixtures/icc-feasibility-reference.json').read_text())
    tags = {t['signature']: t for t in manifest['tags']}
    assert len({tags[s]['offset'] for s in ('rTRC', 'gTRC', 'bTRC')}) == 1
    frozen_matrix, frozen_curves = frozen_model()
    result = [dict(name='frozen', bytes=raw, matrix=frozen_matrix, coefficients=frozen_curves[0]['values'])]
    for name, matrix, coefficients in [('wide-a', WIDE_A, frozen_curves[0]['values']), ('wide-b', WIDE_B, POWER_22),
                                       ('wide-c', WIDE_C, POWER_18), ('segment', frozen_matrix, SEGMENT)]:
        data = bytearray(raw)
        for column, signature in enumerate(['rXYZ', 'gXYZ', 'bXYZ']):
            struct.pack_into('>iii', data, tags[signature]['offset'] + 8, *[matrix[3*row + column] for row in range(3)])
        struct.pack_into('>5i', data, tags['rTRC']['offset'] + 12, *coefficients)
        result.append(dict(name=name, bytes=bytes(data), matrix=list(matrix), coefficients=list(coefficients)))
    return result


def packet(case):
    profile = case['profile']
    result = b'FST1' + struct.pack('<iiiii', case['requested'], case['max_samples'], case['cancel_at'], profile,
                                   0 if profile >= 0 else len(case['matrix'])) + bytes(case['device']) + b'\0'
    if profile < 0:
        result += struct.pack('<' + 'i'*len(case['matrix']), *case['matrix'])
        for c in case['curves']:
            result += struct.pack('<iii', c['kind'], c['parameter'], len(c['values']))
            result += struct.pack('<' + 'i'*len(c['values']), *c['values'])
    return result


def source_polls(curves):
    return 4 + sum(2 + (len(c['values']) + 63)//64 if c['kind'] == 2 else 2 for c in curves)


def expected(matrix, curves, device, cancel):
    """Exact bytes for an admitted model. The caller supplies each expected source error."""
    polls = source_polls(curves)
    if 0 < cancel <= polls:
        return dict(status='error', error='Cancelled', polls=cancel)
    linear = [Fraction(decimal_reference(linear_reference(c, v / 255))) for c, v in zip(curves, device, strict=True)]
    xyz = [sum((Fraction(matrix[3*i + j], 65536) * linear[j] for j in range(3)), Fraction()) for i in range(3)]
    if any(abs(x) > 2 for x in xyz):
        assert all(abs(abs(x) - 2) > Fraction(1, 10**6) for x in xyz)
        return dict(status='error', error='Destination(Unsupported)', polls=polls)
    assert all(abs(x) == 2 or abs(abs(x) - 2) > Fraction(1, 10**6) for x in xyz)
    if polls < cancel <= polls + 2:
        return dict(status='error', error='Cancelled', polls=cancel)
    bytes_, allowed, gaps = [], [], []
    for channel in solve(xyz):
        byte, permitted, gap = quantize(encode(channel))
        bytes_.append(byte); allowed.append(permitted); gaps.append(gap)
    return dict(status='ok', polls=polls + 2, bytes=bytes_, allowed=allowed, boundary_gaps=gaps)


def generate(lcms=None):
    cases = []
    models = profiles()
    def add(name, device, *, profile=-1, matrix=None, curves=None, maximum=4096, requested=1, stop=0, error=None, polls=0, control=False):
        if profile >= 0:
            matrix, curves = models[profile]['matrix'], [curve(3, 3, models[profile]['coefficients'])]*3
        c = dict(name=name, profile=profile, matrix=list(matrix), curves=curves, device=list(device), max_samples=maximum,
                 requested=requested, cancel_at=stop, control=control)
        c['expected'] = dict(status='error', error=error, polls=polls) if error else expected(c['matrix'], curves, c['device'], stop)
        if control:
            assert c['expected']['status'] == 'ok' and all(len(a) == 1 for a in c['expected']['allowed']), name
        c['lcms_applicable'] = profile >= 0 and c['expected']['status'] == 'ok'
        c['payload_sha256'] = sha(packet(c))
        cases.append(c)
    identity = [curve() for _ in range(3)]
    masks = [m for m in itertools.product([0, 1], repeat=3) if any(m)]
    for v in range(256):
        add(f'control-frozen-gray-{v}', [v]*3, profile=0, control=True)
        add(f'control-identity-gray-{v}', [v]*3, matrix=MATRIX, curves=identity, control=True)
    for n, mask in enumerate(masks):
        for v in (64, 128, 255):
            add(f'control-frozen-columns-{n}-{v}', [v*m for m in mask], profile=0, control=True)
            add(f'control-identity-columns-{n}-{v}', [v*m for m in mask], matrix=MATRIX, curves=identity, control=True)
    rng = random.Random(13659)
    levels = [0, 1, 64, 128, 254, 255]
    for index, model in enumerate(models):
        name = model['name']
        if index:
            for v in range(256):
                add(f'{name}-gray-{v}', [v]*3, profile=index)
        for channel in range(3):
            for v in range(5, 256, 5):
                device = [0]*3; device[channel] = v
                add(f'{name}-channel-{channel}-{v}', device, profile=index)
        for n, device in enumerate(itertools.product(levels, repeat=3)):
            add(f'{name}-grid-{n}', device, profile=index)
        for n in range(384):
            add(f'{name}-random-{n}', [rng.randrange(256) for _ in range(3)], profile=index)
    ramp = [i*65535//255 for i in range(256)]
    bent = [round(65535*(i/32)**2) for i in range(33)]
    explicit = [
        ('gamma', MATRIX, [curve(1, 563), curve(1, 256), curve(1, 1024)]),
        ('samples', WIDE_A, [curve(2, values=ramp), curve(2, values=bent), curve(2, values=[0, 65535])]),
        ('raised-black', MATRIX, [curve(2, values=[4096, 65535]), curve(2, values=[0, 61439]), curve(2, values=[65535, 0])]),
        ('mixed', WIDE_B, [curve(), curve(1, 512), curve(3, 4, [131072, 65536, 0, 65536, 32768, -16384, 8192])]),
        ('parametric', WIDE_C, [curve(3, 0, [157286]), curve(3, 1, [65537, 65536, -16384]), curve(3, 2, [144179, 49152, 0, 16384])]),
        ('signed', [72000, -9000, 2000, 14581, 46983, 3972, -900, 6361, 46787], [curve(1, 563)]*3),
    ]
    for name, matrix, curves in explicit:
        for v in range(0, 256, 3):
            add(f'{name}-gray-{v}', [v]*3, matrix=matrix, curves=curves)
        for n in range(192):
            add(f'{name}-random-{n}', [rng.randrange(256) for _ in range(3)], matrix=matrix, curves=curves)
    for n, (numerator, device) in enumerate([(131072, [255, 0, 0]), (-131072, [255, 0, 0]), (131072, [255, 255, 255])]):
        add(f'domain-edge-{n}', device, matrix=[numerator, 0, 0, 0, 65536, 0, 0, 0, 65536], curves=identity)
    for n, (numerator, device) in enumerate([(131073, [255, 0, 0]), (-131073, [255, 0, 0]), (196608, [255, 128, 0]),
                                             (2147483647, [1, 0, 0]), (-2147483648, [255, 255, 255])]):
        for row in range(3):
            matrix = list(IDENTITY_MATRIX); matrix[3*row] = numerator
            add(f'domain-{n}-{row}', device, matrix=matrix, curves=identity)
    for n, maximum in enumerate([-2147483648, -1, 0]):
        add(f'limit-{n}', [128]*3, matrix=MATRIX, curves=identity, maximum=maximum, error='Source(Limit)')
        add(f'limit-profile-{n}', [128]*3, profile=0, maximum=maximum, error='Source(Limit)')
    for request in [0, 2, 3]:
        add(f'intent-{request}', [128]*3, matrix=MATRIX, curves=identity, requested=request, error='Source(Intent)')
        add(f'intent-profile-{request}', [128]*3, profile=0, requested=request, error='Source(Intent)')
    for count in [0, 1, 8, 10]:
        add(f'matrix-shape-{count}', [128]*3, matrix=[0]*count, curves=identity, error='Source(Shape)')
    invalid = [(curve(1, 0), 'Source(Curve(Value))', 0), (curve(1, 65536), 'Source(Curve(Value))', 0),
               (curve(2, values=[1]), 'Source(Curve(Shape))', 0), (curve(2, values=[0, 65536]), 'Source(Curve(Value))', 2),
               (curve(3, 5, []), 'Source(Parametric(Function))', 0), (curve(3, 0, []), 'Source(Parametric(Shape))', 0),
               (curve(3, 0, [0]), 'Source(Parametric(Domain))', 0), (curve(3, 1, [32768, 65536, 0]), 'Source(Parametric(Unsupported))', 0)]
    for channel in range(3):
        for n, (bad, error, local_polls) in enumerate(invalid):
            curves = identity.copy(); curves[channel] = bad
            add(f'curve-error-{channel}-{n}', [128]*3, matrix=MATRIX, curves=curves, error=error, polls=1 + channel*2 + local_polls)
    add('sample-limit', [128]*3, matrix=MATRIX, curves=[curve(2, values=[0]*4097), curve(), curve()], error='Source(Curve(Limit))', polls=1)
    for n, (profile, matrix, curves) in enumerate([(-1, MATRIX, identity), (-1, MATRIX, [curve(2, values=[0]*65), curve(1, 512), curve()]), (0, None, None)]):
        total = source_polls(curves if profile < 0 else [curve(3, 3, [])]*3) + 2
        for stop in range(1, total + 2):
            add(f'cancel-{n}-{stop}', [64, 128, 192], profile=profile, matrix=matrix, curves=curves, stop=stop)
    assert len({c['name'] for c in cases}) == len(cases)
    reference = dict(method='Device byte v as binary64 v/255; exact Fraction branches and 90-digit Decimal powers for the source curves; exact Fraction forward matrix, Gaussian solve of the frozen sRGB colorants, and clip; 90-digit Decimal IEC 61966-2-1 encoding; floor(255e + 1/2)',
                     criterion='Equal bytes; a difference of one only within 1e-9 of a byte boundary on the 255e scale; exact control bytes; LittleCMS within one code value',
                     seed=13659, Python=platform.python_version(),
                     profiles=[dict(name=m['name'], sha256=sha(m['bytes']), hex=m['bytes'].hex()) for m in models],
                     sha256={name: sha((Path(__file__).parent / name).read_bytes()) for name in
                             ['generate_icc_srgb_transform.py', 'generate_icc_srgb_destination.py', 'generate_icc_matrix_trc_eval.py', 'generate_icc_parametric_eval.py']})
    if lcms is not None:
        observe, provenance = lcms
        for index, model in enumerate(models):
            applicable = [c for c in cases if c['lcms_applicable'] and c['profile'] == index]
            for case, observed in zip(applicable, observe(model['bytes'], models[0]['bytes'], [c['device'] for c in applicable]), strict=True):
                case['lcms_bytes'] = observed
        reference['offline_cmm'] = provenance()
    return dict(schema=1, reference=reference, cases=cases)


if __name__ == '__main__':
    from reference_icc_srgb_transform import observe, provenance
    out = ROOT / 'tests/fixtures/icc-srgb-transform-reference.json.gz'
    out.write_bytes(gzip.compress((json.dumps(generate((observe, provenance)), sort_keys=True, separators=(',', ':')) + '\n').encode(), mtime=0))
    print(out, sha(out.read_bytes()))
