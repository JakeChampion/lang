"""Construct sRGB rows and images from device bytes with exact arithmetic, plus offline LittleCMS observations."""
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
from generate_icc_matrix_trc_eval import curve
from generate_icc_srgb_destination import MATRIX
from generate_icc_srgb_transform import IDENTITY_MATRIX, WIDE_A, WIDE_B, WIDE_C, expected as scalar, profiles, source_polls

ROOT = Path(__file__).resolve().parents[1]
TABLE_BYTES = 768*8 + 9*4
CEILING = 67108864
I32_MAX = 2**31 - 1
DEFAULTS = dict(max_samples=4096, requested=1, cancel_at=0, max_pixels=16777216, max_bytes=CEILING,
                max_planned_bytes=CEILING, max_table_bytes=TABLE_BYTES)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def packet(case):
    profile = case['profile']
    data = bytes.fromhex(case['data'])
    result = b'FSI1' + struct.pack('<16i', 0 if case['api'] == 'row' else 1, case['requested'], case['max_samples'], case['cancel_at'],
                                   profile, 0 if profile >= 0 else len(case['matrix']), case['channels'], case['width'], case['height'],
                                   case['stride'], case['declared_bytes'], case['max_pixels'], case['max_bytes'],
                                   case['max_planned_bytes'], case['max_table_bytes'], len(data))
    if profile < 0:
        result += struct.pack('<' + 'i'*len(case['matrix']), *case['matrix'])
        for c in case['curves']:
            result += struct.pack('<iii', c['kind'], c['parameter'], len(c['values']))
            result += struct.pack('<' + 'i'*len(c['values']), *c['values'])
    return result + data


def layout(width, height, stride, channels, max_pixels, max_bytes):
    """The admission of pixels.checked_layout, with i32 arithmetic."""
    if width <= 0 or height <= 0:
        return 'Dimensions'
    row = width * channels
    if row > I32_MAX:
        return 'Overflow'
    if stride < row:
        return 'Stride'
    if width * height > I32_MAX or stride * height > I32_MAX:
        return 'Overflow'
    if max_pixels <= 0 or max_bytes <= 0 or width * height > max_pixels or stride * height > max_bytes or stride * height > CEILING:
        return 'Limit'
    return stride * height


def expected(case, pixel):
    """pixel(device) gives the scalar reference for one device triple with no cancellation."""
    polls = 0
    stop = case['cancel_at']
    def failure(stage, error):
        return dict(status='error', stage=stage, error=error, polls=polls)
    def poll():
        nonlocal polls
        polls += 1
        return polls == stop
    if case['max_table_bytes'] < TABLE_BYTES:
        return failure('tables', 'Limit')
    table_polls = 256 * source_polls(case['curves'])
    if 0 < stop <= table_polls:
        polls = stop
        return failure('tables', 'Cancelled')
    polls = table_polls
    data = bytes.fromhex(case['data'])
    channels = case['channels']
    if case['api'] == 'row':
        if len(data) <= 0 or len(data) % channels:
            return failure('pixels', 'Shape')
        if case['max_bytes'] <= 0 or len(data) > case['max_bytes']:
            return failure('pixels', 'Limit')
        width, height, stride, input_bytes, planned = len(data) // channels, 1, len(data), 0, 0
        out_bytes = len(data)
    else:
        width, height, stride = case['width'], case['height'], case['stride']
        source = layout(width, height, stride, channels, I32_MAX, CEILING)
        if isinstance(source, str):
            return failure('pixels', f'Image({source})')
        if case['declared_bytes'] != source or len(data) != source:
            return failure('pixels', 'Image(Storage)')
        if case['max_planned_bytes'] <= 0:
            return failure('pixels', 'Limit')
        out_bytes = layout(width, height, width * channels, channels, case['max_pixels'], case['max_bytes'])
        if isinstance(out_bytes, str):
            return failure('pixels', f'Image({out_bytes})')
        input_bytes, planned = source, source + out_bytes + TABLE_BYTES
        if planned > case['max_planned_bytes'] or planned > CEILING:
            return failure('pixels', 'Limit')
    if poll() or poll():
        return failure('pixels', 'Cancelled')
    output, alternates = bytearray(), []
    for y in range(height):
        for x in range(width):
            if x % 64 == 0 and poll():
                return failure('pixels', 'Cancelled')
            at = y * stride + x * channels
            reference = pixel(tuple(data[at:at + 3]))
            if reference['status'] == 'error':
                return failure('pixels', reference['error'])
            for byte, allowed, gap in zip(reference['bytes'], reference['allowed'], reference['boundary_gaps'], strict=True):
                if len(allowed) == 2:
                    alternates.append([len(output), next(a for a in allowed if a != byte), gap])
                output.append(byte)
            if channels == 4:
                output.append(data[at + 3])
    if poll():
        return failure('pixels', 'Cancelled')
    return dict(status='ok', table_polls=table_polls, pixel_polls=polls - table_polls, width=width, height=height,
                stride=width * channels, bytes=out_bytes, input_bytes=input_bytes, planned_bytes=planned,
                output=bytes(output).hex(), alternates=alternates)


def generate(lcms=None):
    cases = []
    models = profiles()
    cache = {}
    rng = random.Random(13659 * 3)
    identity = [curve() for _ in range(3)]

    def add(name, api, channels, data, *, width=0, height=0, padding=0, profile=-1, matrix=None, curves=None, error=None,
            control=False, **options):
        if profile >= 0:
            matrix, curves = models[profile]['matrix'], [curve(3, 3, models[profile]['coefficients'])]*3
        stride = width * channels + padding
        c = dict(DEFAULTS, name=name, api=api, channels=channels, profile=profile, matrix=list(matrix), curves=curves,
                 width=width, height=height, stride=stride, declared_bytes=stride * height, data=bytes(data).hex(), control=control)
        unknown = set(options) - set(c)
        assert not unknown, unknown
        c.update(options)
        key = json.dumps([c['matrix'], curves], sort_keys=True)
        def pixel(device):
            if (key, device) not in cache:
                cache[key, device] = scalar(c['matrix'], curves, list(device), 0)
            return cache[key, device]
        c['expected'] = dict(status='error', stage='tables', error=error[0], polls=error[1]) if error else expected(c, pixel)
        if control:
            assert c['expected']['status'] == 'ok' and not c['expected']['alternates'], name
        c['lcms_applicable'] = profile >= 0 and c['expected']['status'] == 'ok'
        c['payload_sha256'] = sha(packet(c))
        cases.append(c)

    def pixels(triples, channels, width=None, padding=0, alpha=None):
        """Pack device triples. Alpha and padding bytes come from the seeded generator unless alpha gives them."""
        out = bytearray()
        for n, triple in enumerate(triples):
            out += bytes(triple)
            if channels == 4:
                out.append(alpha[n] if alpha else rng.choice([0, 0, 1, 127, 128, 254, 255, rng.randrange(256)]))
            if width and (n + 1) % width == 0:
                out += bytes(rng.randrange(256) for _ in range(padding))
        return out

    def image(name, triples, width, channels, padding=0, alpha=None, **model):
        assert len(triples) % width == 0
        add(name, 'image', channels, pixels(triples, channels, width, padding, alpha), width=width, height=len(triples) // width,
            padding=padding, **model)

    def row(name, triples, channels, alpha=None, **model):
        add(name, 'row', channels, pixels(triples, channels, alpha=alpha), **model)

    def randoms(count):
        return [tuple(rng.randrange(256) for _ in range(3)) for _ in range(count)]

    gray = [(v, v, v) for v in range(256)]
    masks = [m for m in itertools.product([0, 1], repeat=3) if any(m)]
    columns = [tuple(v * m for m in mask) for mask in masks for v in (64, 128, 255)]
    for name, model in [('frozen', dict(profile=0)), ('identity', dict(matrix=MATRIX, curves=identity))]:
        image(f'control-{name}-gray-image', gray, 256, 3, control=True, **model)
        row(f'control-{name}-gray-row', gray, 3, control=True, **model)
        image(f'control-{name}-gray-alpha', gray, 16, 4, padding=3, alpha=[255 - v for v in range(256)], control=True, **model)
        row(f'control-{name}-columns-row', columns, 4, alpha=list(range(0, 252, 12)), control=True, **model)
        image(f'control-{name}-columns-image', columns, 7, 3, padding=1, control=True, **model)
    levels = [(v, 255 - v, v * 7 % 256) for v in range(256)] + [((v * 13 + 5) % 256, v, 255 - v) for v in range(256)]
    for index, model in enumerate(models):
        name = model['name']
        image(f'{name}-levels', levels, 256, 3, padding=5, profile=index)
        image(f'{name}-random-rgb', randoms(33 * 21), 33, 3, profile=index)
        image(f'{name}-random-rgba', randoms(19 * 11), 19, 4, padding=7, profile=index)
        row(f'{name}-row-rgb', randoms(200), 3, profile=index)
        row(f'{name}-row-rgba', randoms(65), 4, profile=index)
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
        image(f'{name}-random-rgb', randoms(24 * 16), 24, 3, padding=2, matrix=matrix, curves=curves)
        row(f'{name}-row-rgba', randoms(130), 4, matrix=matrix, curves=curves)
    linear = dict(matrix=MATRIX, curves=identity)
    for channels in (3, 4):
        for width, height in [(1, 1), (1, 70), (70, 1), (63, 1), (64, 2), (65, 2), (128, 1), (129, 1)]:
            image(f'geometry-{channels}-{width}x{height}', randoms(width * height), width, channels, padding=width % 3, **linear)
        for count in (1, 63, 64, 65):
            row(f'geometry-row-{channels}-{count}', randoms(count), channels, **linear)

    small = randoms(12)
    def limits(name, **options):
        base = dict(width=4, height=3, padding=2, max_pixels=12, max_bytes=48, max_planned_bytes=54 + 48 + TABLE_BYTES)
        base.update(options)
        data = base.pop('data', None)
        add(name, 'image', 4, pixels(small, 4, 4, 2) if data is None else data, **base, **linear)
    limits('limits-exact')
    for n, options in enumerate([dict(max_pixels=11), dict(max_pixels=0), dict(max_pixels=-1), dict(max_bytes=47), dict(max_bytes=0),
                                 dict(max_bytes=-2**31), dict(max_planned_bytes=54 + 48 + TABLE_BYTES - 1), dict(max_planned_bytes=0),
                                 dict(max_planned_bytes=-5), dict(max_table_bytes=TABLE_BYTES - 1), dict(max_table_bytes=0),
                                 dict(max_table_bytes=-1), dict(declared_bytes=53), dict(declared_bytes=55), dict(data=bytes(53)),
                                 dict(data=bytes(55)), dict(data=b''), dict(stride=15), dict(stride=0), dict(stride=-16),
                                 dict(width=0), dict(width=-4), dict(height=0), dict(height=-3), dict(width=2**30, stride=18, declared_bytes=54),
                                 dict(height=2**20, stride=2**12, declared_bytes=54), dict(width=2**16, height=2**16, stride=2**18, declared_bytes=54),
                                 dict(width=4096, height=4097, stride=16384, declared_bytes=4097 * 16384)]):
        limits(f'limits-{n}', **options)
    six = pixels(small[:2], 3)
    for n, (data, channels, maximum) in enumerate([(b'', 3, 64), (six + b'\0', 3, 64), (six, 4, 64), (six, 3, 5), (six, 3, 0), (six, 3, -1)]):
        add(f'row-error-{n}', 'row', channels, data, max_bytes=maximum, **linear)
    add('row-exact-limit', 'row', 3, six, max_bytes=6, **linear)

    block = pixels(small[:4], 3, 2)
    def source(name, error, polls, **options):
        add(name, 'image', 3, block, width=2, height=2, error=(error, polls), **options)
    for n, maximum in enumerate([-2147483648, -1, 0]):
        source(f'limit-{n}', 'Source(Limit)', 0, max_samples=maximum, **linear)
        source(f'limit-profile-{n}', 'Source(Limit)', 0, max_samples=maximum, profile=0)
    for request in [0, 2, 3]:
        source(f'intent-{request}', 'Source(Intent)', 0, requested=request, **linear)
        source(f'intent-profile-{request}', 'Source(Intent)', 0, requested=request, profile=0)
    for count in [0, 1, 8, 10]:
        source(f'matrix-shape-{count}', 'Source(Shape)', 0, matrix=[0]*count, curves=identity)
    invalid = [(curve(1, 0), 'Source(Curve(Value))', 0), (curve(1, 65536), 'Source(Curve(Value))', 0),
               (curve(2, values=[1]), 'Source(Curve(Shape))', 0), (curve(2, values=[0, 65536]), 'Source(Curve(Value))', 2),
               (curve(3, 5, []), 'Source(Parametric(Function))', 0), (curve(3, 0, []), 'Source(Parametric(Shape))', 0),
               (curve(3, 0, [0]), 'Source(Parametric(Domain))', 0), (curve(3, 1, [32768, 65536, 0]), 'Source(Parametric(Unsupported))', 0)]
    for channel in range(3):
        for n, (bad, error, local_polls) in enumerate(invalid):
            curves = identity.copy(); curves[channel] = bad
            source(f'curve-error-{channel}-{n}', error, 1 + channel*2 + local_polls, matrix=MATRIX, curves=curves)
    source('sample-limit', 'Source(Curve(Limit))', 1, matrix=MATRIX, curves=[curve(2, values=[0]*4097), curve(), curve()])

    outside = dict(matrix=[131073, 0, 0, 0, 65536, 0, 0, 0, 65536], curves=identity)
    inside = [(rng.randrange(255), rng.randrange(256), rng.randrange(256)) for _ in range(260)]
    image('domain-inside', inside, 130, 3, **outside)
    image('domain-edge', inside[:129] + [(255, 0, 0)], 130, 3, matrix=[131072, 0, 0, 0, 65536, 0, 0, 0, 65536], curves=identity)
    for position in (0, 63, 64, 129, 130, 259):
        triples = list(inside); triples[position] = (255, 0, 0)
        image(f'domain-image-{position}', triples, 130, 3, padding=1, **outside)
        image(f'domain-alpha-{position}', triples, 130, 4, **outside)
    for position in (0, 64, 129):
        triples = inside[:130]; triples[position] = (255, 255, 255)
        row(f'domain-row-{position}', triples, 3, **outside)

    sampled = dict(matrix=MATRIX, curves=[curve(2, values=[0]*65), curve(1, 512), curve()])
    for n, model in enumerate([linear, sampled, dict(profile=0)]):
        tables = 256 * source_polls(model['curves'] if 'curves' in model else [curve(3, 3, [])]*3)
        per = tables // 256
        for stop in [1, 2, per, per + 1, tables // 2, tables - 1, tables]:
            image(f'cancel-{n}-tables-{stop}', inside[:4], 2, 3, cancel_at=stop, **model)
        for stop in range(tables + 1, tables + 11):
            image(f'cancel-{n}-image-{stop - tables}', inside, 130, 3, padding=3, cancel_at=stop, **model)
        for stop in range(tables + 1, tables + 8):
            row(f'cancel-{n}-row-{stop - tables}', inside[:130], 4, cancel_at=stop, **model)
    assert len({c['name'] for c in cases}) == len(cases)
    reference = dict(method='Each pixel is the scalar reference of generate_icc_srgb_transform.py: device byte v as binary64 v/255, exact Fraction branches and 90-digit Decimal powers for the source curves, exact Fraction forward matrix, Gaussian solve of the frozen sRGB colorants, and clip, 90-digit Decimal IEC 61966-2-1 encoding, and floor(255e + 1/2). Alpha bytes are copies. Layout admission and poll counts come from i32 rules in this generator.',
                     criterion='Equal bytes; a difference of one only within 1e-9 of a byte boundary on the 255e scale; exact control bytes; equal alpha bytes; LittleCMS within one code value',
                     seed=13659 * 3, Python=platform.python_version(), table_bytes=TABLE_BYTES,
                     profiles=[dict(name=m['name'], sha256=sha(m['bytes']), hex=m['bytes'].hex()) for m in models],
                     sha256={name: sha((Path(__file__).parent / name).read_bytes()) for name in
                             ['generate_icc_srgb_image.py', 'generate_icc_srgb_transform.py', 'generate_icc_srgb_destination.py',
                              'generate_icc_matrix_trc_eval.py', 'generate_icc_parametric_eval.py']})
    if lcms is not None:
        observe, provenance = lcms
        for case in cases:
            if case['lcms_applicable']:
                e, channels = case['expected'], case['channels']
                data = bytes.fromhex(case['data'])
                triples = [list(data[y * case['stride'] + x * channels:][:3]) if case['api'] == 'image' else list(data[x * channels:][:3])
                           for y in range(e['height']) for x in range(e['width'])]
                case['lcms'] = bytes(v for triple in observe(models[case['profile']]['bytes'], models[0]['bytes'], triples) for v in triple).hex()
        reference['offline_cmm'] = provenance()
    return dict(schema=1, reference=reference, cases=cases)


if __name__ == '__main__':
    from reference_icc_srgb_transform import observe, provenance
    out = ROOT / 'tests/fixtures/icc-srgb-image-reference.json.gz'
    out.write_bytes(gzip.compress((json.dumps(generate((observe, provenance)), sort_keys=True, separators=(',', ':')) + '\n').encode(), mtime=0))
    print(out, sha(out.read_bytes()))
