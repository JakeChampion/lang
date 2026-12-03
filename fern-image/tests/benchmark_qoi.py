"""Verify a finite native QOI benchmark pipeline against the offline reference."""

import argparse
import ctypes
import hashlib
import json
import os
from pathlib import Path
import platform
import random
import re
import shutil
import subprocess
import time

from qualify_qoi import Descriptor, PORTRAIT, SCREENSHOT, REFERENCE_REVISION, REFERENCE_SHA256, check_framing, portrait_fixture, screenshot_fixture, thin_line_art


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def observation(stdout, stderr, value, iterations, wall, sanitized, system="Darwin"):
    fields = stdout.split()
    if len(fields) != 4:
        raise ValueError('incorrect timing record shape')
    elapsed, checksum, size, warmup = map(int, fields)
    contribution = len(value) + value[0] + value[-1]
    if size != len(value) or checksum != iterations * contribution or warmup != 2 * contribution:
        raise ValueError('codec loop checksum or output size differs')
    if system == 'Linux':
        rss = re.findall(r'^peak_rss_kib=(\d+)$', stderr, re.M)
    else:
        rss = re.findall(r'^\s*(\d+)\s+maximum resident set size\s*$', stderr, re.M)
    if len(rss) != 1 or not 0 <= elapsed < wall:
        raise ValueError('invalid native timer or RSS observation')
    raw = int(rss[0])
    if system == 'Linux':
        memory = dict(peak_rss_time_kib=raw, peak_rss_bytes=raw * 1024 if raw else None)
    elif raw > 0:
        memory = dict(peak_rss_time_l_raw=raw, peak_rss_bytes=raw)
    else:
        raise ValueError('invalid Darwin RSS observation')
    if sanitized:
        lines = [line for line in stderr.splitlines() if line.startswith('leakcheck:')]
        census = re.fullmatch(r'leakcheck: allocs=(\d+) frees=(\d+) live_bytes=(\d+)', lines[0]) if len(lines) == 1 else None
        if census is None:
            raise ValueError('missing or invalid sanitized heap census')
        allocs, frees, live_bytes = map(int, census.groups())
        if allocs <= 0 or allocs != frees or live_bytes != 0:
            raise ValueError('sanitized heap does not balance')
        memory['worker_heap'] = dict(allocs=allocs, frees=frees, live_bytes=live_bytes)
    return dict(output_bytes=size, inner_ns=elapsed, process_wall_ns=wall,
                **memory, timer_resolution_limited=elapsed == 0,
                checksum=checksum, warmup_checksum=warmup)


def fixtures(side):
    rng = random.Random(20261107)
    for channels in (3, 4):
        for color in (0, 1):
            for pattern in ("black", "ramp", "noise"):
                size = side * side * channels
                if pattern == "black":
                    raw = bytes(size)
                elif pattern == "ramp":
                    raw = bytes((i * 17 + i // channels) % 256 for i in range(size))
                else:
                    raw = bytes(rng.randrange(256) for _ in range(size))
                yield f"{channels}-{color}-{pattern}", Descriptor(side, side, channels, color), raw

    yield portrait_fixture()
    yield screenshot_fixture()
    yield from thin_line_art()


def trial_order(fixture_index, mode_index, trials):
    for trial in range(1, trials + 1):
        order = ('fern', 'reference')
        if (fixture_index + mode_index + trial - 1) % 2:
            order = order[::-1]
        for implementation in order:
            yield trial, implementation
    yield 1, 'sanitized-correctness'


def timing_summary(intervals, pixels, iterations):
    ordered = sorted(intervals)
    count = len(ordered)
    return dict(trials=count, p50_batch_ns=ordered[(count - 1) // 2],
                p95_batch_ns=ordered[(95 * count + 99) // 100 - 1],
                p99_batch_ns=ordered[(99 * count + 99) // 100 - 1],
                resolution_limited_trials=ordered.count(0),
                pixels_per_second=(pixels * iterations * count * 1_000_000_000 / sum(ordered)
                                   if ordered[0] > 0 else None))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fern", type=Path, required=True)
    parser.add_argument("--reference-header", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--side", type=int, default=16)
    parser.add_argument("--iterations", type=int, default=3)
    parser.add_argument("--trials", type=int, default=1, help="fresh release workers per fixture and mode")
    parser.add_argument("--cc", default="cc")
    parser.add_argument("--time", type=Path, default=Path('/usr/bin/time'))
    options = parser.parse_args()
    system = platform.system()
    machine = platform.machine()
    if (system, machine) == ('Darwin', 'arm64'):
        fern_target = 'arm64-darwin'
        timer_flags = ['-l']
        clock_source = 'ARM virtual counter with integer nanosecond conversion'
        rss_source = 'Darwin time -l maximum resident set size in bytes'
    elif system == 'Linux' and machine in ('x86_64', 'aarch64'):
        fern_target = 'arm64-linux' if machine == 'aarch64' else 'x86-64-linux'
        timer_flags = ['-f', 'peak_rss_kib=%M']
        clock_source = 'CLOCK_MONOTONIC'
        rss_source = 'GNU time %M in KiB, converted to bytes. Zero indicates unavailable RSS'
    else:
        parser.error('requires native Apple Silicon macOS or x86-64/ARM64 Linux')
    if not 1 <= options.side <= 1024 or not 1 <= options.iterations <= 1000000:
        parser.error("side must be 1..1024 and iterations must be 1..1000000")
    if options.trials < 1:
        parser.error("trials must be positive")
    if digest(options.reference_header) != REFERENCE_SHA256:
        raise ValueError("reference header hash differs")
    root = Path(__file__).resolve().parents[2]
    out = options.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    cc = shutil.which(options.cc)
    if cc is None:
        raise ValueError('C compiler is unavailable')
    paths = {"compiler": options.fern.resolve(), "reference_header": options.reference_header.resolve(),
             "reference_compiler": Path(cc).resolve(),
             "collector": Path(__file__).resolve(), "fixture_tools": Path(__file__).with_name("qualify_qoi.py"),
             "collector_tests": Path(__file__).with_name("benchmark_qoi_test.py"),
             "timer": options.time.resolve()}
    for path in (PORTRAIT, PORTRAIT.with_suffix('.md'), SCREENSHOT, SCREENSHOT.with_suffix('.md')):
        paths[str(path.relative_to(root))] = path
    for folder in ['compiler', 'internal/stdlib', 'internal/syntax/diag/explanations', 'fern-image/packages']:
        for path in sorted((root / folder).rglob('*')):
            if path.is_file():
                paths[str(path.relative_to(root))] = path
    for relative in ['fern-image/benchmarks/qoi_worker.fern', 'fern-image/benchmarks/qoi_reference_worker.c']:
        paths[relative] = root / relative
    frozen = {name: digest(path) for name, path in paths.items()}
    record = dict(status='running', scope='Pipeline smoke observations only. Host load is uncontrolled. No performance ranking, physical memory bound or fastest implementation claim.',
                  target=fern_target, host=platform.platform(), machine=platform.machine(), load_before=os.getloadavg(),
                  reference_revision=REFERENCE_REVISION, reference_header_sha256=REFERENCE_SHA256,
                  fixture_provenance={'nasa-astronaut': str(PORTRAIT.with_suffix('.md').relative_to(root)),
                                      'ulc-readme': str(SCREENSHOT.with_suffix('.md').relative_to(root))},
                  host_logical_cpus=os.cpu_count(),
                  cpu_affinity=sorted(os.sched_getaffinity(0)) if system == 'Linux' else None,
                  concurrent_workers=1, codec_threads_per_worker=1,
                  cache_policy='Each trial starts a fresh process. The worker reads the fixture into memory, runs preflight and two warmups, then times repeated calls on the same input. OS and CPU caches are left as found between trials.',
                  side=options.side, iterations=options.iterations, trials=options.trials, warmup_iterations=2,
                  timer=f'{clock_source} in both release workers; excludes file I/O, startup, preflight and warmup. Zero intervals remain explicitly resolution-limited.',
                  memory=f'{rss_source}; complete process including startup and preflight',
                  sha256=frozen, commands=[], samples=[], timing_summaries=[])

    def save():
        (out / 'proof.json').write_text(json.dumps(record, indent=2) + '\n')

    def run(label, command, check_heap=False):
        started = time.monotonic_ns()
        env = dict(os.environ, LC_ALL='C')
        if check_heap:
            env['FERN_LEAKCHECK'] = '1'
        result = subprocess.run([str(value) for value in command], cwd=root, capture_output=True,
                                env=env, timeout=60)
        wall = time.monotonic_ns() - started
        (out / (label + '.stdout')).write_bytes(result.stdout)
        (out / (label + '.stderr')).write_bytes(result.stderr)
        record['commands'].append(dict(label=label, command=[str(value) for value in command], exit_code=result.returncode, process_wall_ns=wall))
        save()
        result.check_returncode()
        return result, wall

    save()
    try:
        record['compiler_version'] = subprocess.check_output([str(options.fern), '-version'], text=True).strip()
        record['cc_version'] = subprocess.check_output([options.cc, '--version'], text=True).splitlines()[0]
        if system == 'Linux':
            lines = Path('/proc/cpuinfo').read_text().splitlines()
            record['cpu'] = next((line.split(':', 1)[1].strip() for line in lines
                                  if line.startswith('model name') and ':' in line), platform.machine())
        else:
            record['cpu'] = subprocess.check_output(['/usr/sbin/sysctl', '-n', 'machdep.cpu.brand_string'], text=True).strip()
        fern = out / 'fern-qoi'
        sanitized = out / 'fern-qoi-sanitized'
        reference = out / 'reference-qoi'
        source = root / 'fern-image/benchmarks/qoi_worker.fern'
        for label, target, flags in [('build-fern', fern, ['-O']), ('build-sanitized', sanitized, ['-sanitize'])]:
            run(label, [options.fern.resolve(), '-target', fern_target, *flags, '-o', target, source, root / 'internal/stdlib'])
        run('build-reference', [options.cc, '-O3', '-DNDEBUG', '-Wall', '-Wextra', '-Werror',
                                '-DQOI_REFERENCE_HEADER=' + json.dumps(str(paths['reference_header'])),
                                root / 'fern-image/benchmarks/qoi_reference_worker.c', '-o', reference])
        wrapper = out / 'reference.c'
        wrapper.write_text('#define QOI_IMPLEMENTATION\n#define QOI_NO_STDIO\n#include ' + json.dumps(str(options.reference_header.resolve())) + '\nvoid reference_free(void *p) { free(p); }\n')
        library = out / 'reference.so'
        run('build-fixture-tools', [options.cc, '-shared', '-fPIC', '-O2', wrapper, '-o', library])
        codec = ctypes.CDLL(str(library))
        codec.qoi_encode.argtypes = [ctypes.c_void_p, ctypes.POINTER(Descriptor), ctypes.POINTER(ctypes.c_int)]
        codec.qoi_encode.restype = ctypes.c_void_p
        codec.qoi_decode.argtypes = [ctypes.c_void_p, ctypes.c_int, ctypes.POINTER(Descriptor), ctypes.c_int]
        codec.qoi_decode.restype = ctypes.c_void_p
        codec.reference_free.argtypes = [ctypes.c_void_p]
        record['binaries'] = {path.name: digest(path) for path in [fern, sanitized, reference, library]}
        for fixture_index, (name, description, raw) in enumerate(fixtures(options.side)):
            raw_path, input_path = out / (name + '.raw'), out / (name + '.qoi')
            raw_path.write_bytes(raw)
            length = ctypes.c_int()
            pointer = codec.qoi_encode(ctypes.c_char_p(raw), ctypes.byref(description), ctypes.byref(length))
            if not pointer or length.value <= 22:
                raise ValueError('reference fixture encode failed')
            encoded = ctypes.string_at(pointer, length.value)
            codec.reference_free(pointer)
            input_path.write_bytes(encoded)
            for mode_index, mode in enumerate(['encode', 'decode']):
                binaries = {'fern': fern, 'reference': reference, 'sanitized-correctness': sanitized}
                intervals = {'fern': [], 'reference': []}
                for trial, implementation in trial_order(fixture_index, mode_index, options.trials):
                    binary = binaries[implementation]
                    label = f'{name}-{mode}-{implementation}'
                    if trial > 1:
                        label += f'-trial-{trial}'
                    prefix = out / label
                    check_heap = implementation == 'sanitized-correctness'
                    result, wall = run(label, [paths['timer'], *timer_flags, binary, mode, input_path, raw_path, prefix, options.iterations], check_heap)
                    saved = prefix.with_name(prefix.name + '.qoi').read_bytes()
                    pixels = prefix.with_name(prefix.name + '.raw').read_bytes()
                    check_framing(saved, description)
                    actual = Descriptor()
                    pointer = codec.qoi_decode(ctypes.c_char_p(saved), len(saved), ctypes.byref(actual), 0)
                    if not pointer:
                        raise ValueError('reference rejects worker output')
                    actual_raw = ctypes.string_at(pointer, actual.width * actual.height * actual.channels)
                    codec.reference_free(pointer)
                    if pixels != raw or actual_raw != raw or (actual.width, actual.height, actual.channels, actual.colorspace) != (description.width, description.height, description.channels, description.colorspace):
                        raise ValueError('worker pixels or declarations differ')
                    value = saved if mode == 'encode' else raw
                    observed = observation(result.stdout.decode(), result.stderr.decode(), value,
                                           options.iterations, wall, check_heap, system)
                    record['samples'].append(dict(name=name, mode=mode, implementation=implementation, trial=trial,
                                                  width=description.width, height=description.height,
                                                  channels=description.channels, colorspace=description.colorspace,
                                                  input_sha256=digest(input_path), raw_sha256=digest(raw_path),
                                                  encoded_sha256=hashlib.sha256(saved).hexdigest(), **observed))
                    if not check_heap:
                        intervals[implementation].append(observed['inner_ns'])
                    save()
                for implementation, times in intervals.items():
                    record['timing_summaries'].append(dict(name=name, mode=mode, implementation=implementation,
                                                           **timing_summary(times, description.width * description.height,
                                                                            options.iterations)))
        if frozen != {name: digest(path) for name, path in paths.items()}:
            raise ValueError('source or tool changed during observations')
        record['load_after'] = os.getloadavg()
        record['status'] = 'smoke_passed'
    except BaseException:
        record['status'] = 'failed'
        raise
    finally:
        save()
    print(json.dumps(dict(status=record['status'], samples=len(record['samples']), side=options.side, iterations=options.iterations)))


if __name__ == '__main__':
    main()
