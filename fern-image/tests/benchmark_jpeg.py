"""Compare the Fern JPEG codecs with libjpeg-turbo and MozJPEG as offline references.

No reference library enters the Fern runtime. See docs/jpeg-benchmarks.md.
"""

import argparse
import hashlib
import io
import json
import math
import os
from pathlib import Path
import platform
import shutil
import statistics
import subprocess
import sys
import tarfile
import zipfile

from PIL import Image, ImageChops, ImageStat

ROOT = Path(__file__).resolve().parents[2]
SCREENSHOT = ROOT / 'fern-image/tests/fixtures/ulc-readme-160x48.rgb'
SCREENSHOT_SHA256 = '0a563be7e30194dfa139d900b447a2a5294e61ca114dc469247b6ca1067c80bb'
# The scikit-image 0.25.2 wheel holds the photographs.
PHOTOGRAPHS_SHA256 = 'a17e17eb8562660cc0d31bb55643a4da996a81944b82c54805c91b3fe66f4824'
PHOTOGRAPHS = ('astronaut', 'chelsea', 'coffee')
# The mozjpeg-lossless-optimization 1.3.3 source package holds the MozJPEG sources.
MOZJPEG_SHA256 = 'aee20943cae353f28271e042415fac42876e6dd553310d1d406442ee2a097f9c'

# The largest permitted difference from libjpeg-turbo for a channel of a pixel.
# fern-image has the limit of the JPEG RGB campaign. The others must be exact.
MAX_DIFFERENCE = {'fern-image': 4}
QUALITIES = (50, 75, 90)
DECODE_QUALITY = 75


def checked(path, expected):
    data = Path(path).read_bytes()
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError(f'unexpected bytes: {path}')
    return data


def corpus(photographs):
    images = [('ulc-readme', 160, 48, checked(SCREENSHOT, SCREENSHOT_SHA256))]
    if photographs:
        with zipfile.ZipFile(io.BytesIO(checked(photographs, PHOTOGRAPHS_SHA256))) as wheel:
            for name in PHOTOGRAPHS:
                with Image.open(io.BytesIO(wheel.read(f'skimage/data/{name}.png'))) as image:
                    rgb = image.convert('RGB')
                    images.append((name, rgb.width, rgb.height, rgb.tobytes()))
    return images


def rgb_image(data, width, height):
    """The image of packed RGB or RGBA bytes, without the alpha."""
    mode = {3: 'RGB', 4: 'RGBA'}.get(len(data) // (width * height))
    if mode is None or len(data) != width * height * len(mode):
        raise ValueError('decoded length does not agree with the dimensions')
    return Image.frombytes(mode, (width, height), data).convert('RGB')


def largest_difference(a, b):
    return max(high for _, high in ImageChops.difference(a, b).getextrema())


def psnr(a, b):
    squares = sum(ImageStat.Stat(ImageChops.difference(a, b)).sum2)
    if squares == 0:
        return None
    return round(10 * math.log10(255 * 255 * 3 * a.width * a.height / squares), 3)


def intervals(stdout, count):
    values = [int(line) for line in stdout.split()]
    if len(values) != count or any(value <= 0 for value in values):
        raise ValueError('invalid timing record')
    return values


def summary(values):
    return dict(calls=len(values), min_ns=min(values), median_ns=round(statistics.median(values)))


def build(command, cwd=ROOT):
    subprocess.run([str(part) for part in command], cwd=cwd, check=True, stdout=subprocess.PIPE)


def build_mozjpeg(archive, out, cc):
    source = out / 'mozjpeg-source'
    with tarfile.open(fileobj=io.BytesIO(checked(archive, MOZJPEG_SHA256))) as package:
        package.extractall(source, filter='data')
    tree = next(source.glob('*/mozjpeg'))
    made = out / 'mozjpeg-build'
    build(['cmake', '-S', tree, '-B', made, '-DCMAKE_BUILD_TYPE=Release',
           '-DBUILD_SHARED_LIBS=FALSE', '-DPNG_SUPPORTED=FALSE'])
    build(['cmake', '--build', made, '--parallel', str(os.cpu_count())])
    worker = out / 'mozjpeg'
    build([cc, '-O3', '-DMOZJPEG', '-Wall', '-Wextra', '-Werror', '-I', made, '-I', tree,
           ROOT / 'fern-image/benchmarks/jpeg_reference_worker.c', made / 'libjpeg.a', '-lm', '-o', worker])
    return worker


class Bench:
    def __init__(self, out, workers, trials, iterations):
        self.out, self.workers, self.trials, self.iterations = out, workers, trials, iterations
        self.rows = []

    def call(self, implementation, op, source, image, quality, count):
        name, width, height, _ = image
        target = self.out / 'output'
        env = dict(os.environ, LC_ALL='C')
        env.pop('JSIMD_FORCENONE', None)
        worker = implementation
        if implementation.endswith('-scalar'):
            worker = implementation.removesuffix('-scalar')
            env['JSIMD_FORCENONE'] = '1'
        result = subprocess.run([str(part) for part in [self.workers[worker], op, source, target, width, height, quality, count]],
                                env=env, capture_output=True, text=True, timeout=120)
        if result.returncode:
            raise ValueError(f'{implementation} {op} {name}: exit code {result.returncode} {result.stderr}')
        return target.read_bytes(), intervals(result.stdout, count)

    def compare(self, operation, image, quality, source, entries, describe):
        """Time each entry in turn. The order reverses on every other trial."""
        times = {label: [] for label, _, _, _ in entries}
        outputs = {}
        for trial in range(self.trials):
            for label, implementation, op, count in entries if trial % 2 == 0 else entries[::-1]:
                output, values = self.call(implementation, op, source, image, quality, count)
                if outputs.setdefault(label, output) != output:
                    raise ValueError(f'{label} output changes between processes')
                times[label] += values
        for label, _, _, _ in entries:
            self.rows.append(dict(operation=operation, image=image[0], width=image[1], height=image[2],
                                  quality=quality, implementation=label, **summary(times[label]),
                                  **describe(label, outputs[label])))


def run(bench, images, quick):
    n = bench.iterations
    turbo = 'libjpeg-turbo'
    for image in images:
        name, width, height, raw = image
        raw_path = bench.out / f'{name}.rgb'
        raw_path.write_bytes(raw)
        original = rgb_image(raw, width, height)
        for operation, writer in (('decode-baseline', 'encode'), ('decode-progressive', 'encode-progressive')):
            encoded, _ = bench.call(turbo, writer, raw_path, image, DECODE_QUALITY, 0)
            path = bench.out / f'{name}-{operation}.jpg'
            path.write_bytes(encoded)
            wanted = rgb_image(bench.call(turbo, 'decode', path, image, DECODE_QUALITY, 0)[0], width, height)
            entries = [('std/jpeg', 'fern', 'decode-std', n), (turbo, turbo, 'decode', n),
                       (turbo + '-scalar', turbo + '-scalar', 'decode', n)]
            if operation == 'decode-baseline':
                entries.insert(1, ('fern-image', 'fern', 'decode-image', max(1, n // 5)))
            if 'mozjpeg' in bench.workers:
                entries.append(('mozjpeg', 'mozjpeg', 'decode', n))

            def describe(label, output):
                difference = largest_difference(rgb_image(output, width, height), wanted)
                if difference > MAX_DIFFERENCE.get(label, 0):
                    raise ValueError(f'{label} {operation} {name}: a channel differs by {difference}')
                return dict(largest_difference=difference)

            bench.compare(operation, image, DECODE_QUALITY, path, entries, describe)
        for quality in QUALITIES[1:2] if quick else QUALITIES:
            entries = [('std/jpeg', 'fern', 'encode-std', n), (turbo, turbo, 'encode', n),
                       (turbo + '-scalar', turbo + '-scalar', 'encode', n)]
            if 'mozjpeg' in bench.workers:
                entries += [('mozjpeg', 'mozjpeg', 'encode', n),
                            ('mozjpeg-default', 'mozjpeg', 'encode-moz', max(1, n // 5))]

            def describe(label, output):
                path = bench.out / 'encoded.jpg'
                path.write_bytes(output)
                pixels, _ = bench.call(turbo, 'decode-smooth', path, image, quality, 0)
                return dict(bytes=len(output), psnr_db=psnr(rgb_image(pixels, width, height), original))

            bench.compare('encode', image, quality, raw_path, entries, describe)


def table(rows):
    lines = ['| Operation | Image | Quality | Implementation | Median ms | Ratio to libjpeg-turbo | Bytes | PSNR dB |',
             '|---|---|---:|---|---:|---:|---:|---:|']
    base = {(row['operation'], row['image'], row['quality']): row['median_ns']
            for row in rows if row['implementation'] == 'libjpeg-turbo'}
    for row in rows:
        ratio = row['median_ns'] / base[row['operation'], row['image'], row['quality']]
        lines.append(f"| {row['operation']} | {row['image']} | {row['quality']} | {row['implementation']} | "
                     f"{row['median_ns'] / 1e6:.3f} | {ratio:.2f} | {row.get('bytes', '')} | {row.get('psnr_db', '')} |")
    return '\n'.join(lines)


def first_line(command):
    return subprocess.check_output(command, text=True).splitlines()[0]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--fern', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True, help='new directory for the workers and proof.json')
    parser.add_argument('--photographs', type=Path, help='the pinned scikit-image wheel')
    parser.add_argument('--mozjpeg', type=Path, help='the pinned source package that holds MozJPEG')
    parser.add_argument('--iterations', type=int, default=20, help='timed calls in each process')
    parser.add_argument('--trials', type=int, default=4, help='processes for each row')
    parser.add_argument('--quick', action='store_true', help='encode at one quality only')
    parser.add_argument('--cc', default='cc')
    options = parser.parse_args()
    targets = {('Linux', 'x86_64'): 'x86-64-linux', ('Linux', 'aarch64'): 'arm64-linux'}
    target = targets.get((platform.system(), platform.machine()))
    if target is None or options.iterations < 1 or options.trials < 1:
        parser.error('requires native Linux and positive counts')
    out = options.output.resolve()
    out.mkdir(parents=True)
    fern = options.fern.resolve()
    images = corpus(options.photographs)

    workers = {'fern': out / 'fern', 'libjpeg-turbo': out / 'libjpeg-turbo'}
    build([fern, '-target', target, '-O', '-o', workers['fern'], ROOT / 'fern-image/benchmarks/jpeg_worker.fern'])
    build([options.cc, '-O3', '-Wall', '-Wextra', '-Werror',
           ROOT / 'fern-image/benchmarks/jpeg_reference_worker.c', '-ljpeg', '-o', workers['libjpeg-turbo']])
    if options.mozjpeg:
        workers['mozjpeg'] = build_mozjpeg(options.mozjpeg, out, options.cc)

    # One processor for all workers, so that a worker does not move.
    cpu = max(os.sched_getaffinity(0))
    os.sched_setaffinity(0, {cpu})
    load = os.getloadavg()
    bench = Bench(out, workers, options.trials, options.iterations)
    run(bench, images, options.quick)

    model = [line.split(':', 1)[1].strip() for line in Path('/proc/cpuinfo').read_text().splitlines()
             if line.startswith('model name')]
    record = dict(target=target, host=platform.platform(), cpu=model[0] if model else platform.machine(),
                  pinned_cpu=cpu, load_before=load, load_after=os.getloadavg(),
                  fern_version=first_line([str(fern), '-version']),
                  fern_sha256=hashlib.sha256(fern.read_bytes()).hexdigest(),
                  std_jpeg_sha256=hashlib.sha256((ROOT / 'internal/stdlib/std/jpeg.fern.md').read_bytes()).hexdigest(),
                  cc_version=first_line([options.cc, '--version']),
                  libjpeg_turbo_version=first_line(['pkg-config', '--modversion', 'libjpeg'])
                  if shutil.which('pkg-config') else None,
                  mozjpeg_package_sha256=MOZJPEG_SHA256 if options.mozjpeg else None,
                  iterations=options.iterations, trials=options.trials, max_difference=MAX_DIFFERENCE,
                  images={name: hashlib.sha256(raw).hexdigest() for name, _, _, raw in images}, rows=bench.rows)
    (out / 'proof.json').write_text(json.dumps(record, indent=1) + '\n')
    print(table(bench.rows))


if __name__ == '__main__':
    sys.exit(main())
