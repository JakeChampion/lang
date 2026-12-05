"""Shared measurement controls for the matched MPEG decode benchmarks."""
import hashlib
import math
import os
from pathlib import Path
import resource
import struct
import subprocess
import time


def update_file(digest, path):
    with Path(path).open('rb') as stream:
        while chunk := stream.read(256 * 1024):
            digest.update(chunk)


def sha(path):
    digest = hashlib.sha256()
    update_file(digest, path)
    return digest.hexdigest()


def tree_hash(root):
    digest = hashlib.sha256()
    for path in sorted(root.rglob('*')):
        if path.is_file():
            digest.update(path.relative_to(root).as_posix().encode() + b'\0')
            update_file(digest, path)
    return digest.hexdigest()


def pin_cpu(requested):
    allowed = sorted(os.sched_getaffinity(0))
    cpu = allowed[0] if requested is None else requested
    if cpu not in allowed:
        raise ValueError(f'CPU {cpu} is outside the allowed affinity {allowed}')
    os.sched_setaffinity(0, {cpu})
    return allowed, cpu


def run_trial(command, name, kind, mode, trial):
    before = resource.getrusage(resource.RUSAGE_CHILDREN)
    start = time.monotonic_ns()
    result = subprocess.run(command, capture_output=True, text=True, check=True, timeout=300)
    process_ns = time.monotonic_ns() - start
    after = resource.getrusage(resource.RUSAGE_CHILDREN)
    row = {key: int(value) for key, value in (line.split('=', 1) for line in result.stdout.splitlines())}
    if not 0 < row['wall_ns'] <= process_ns:
        raise ValueError(f"{name}-{kind}-{mode} trial {trial}: decode {row['wall_ns']} ns, process {process_ns} ns")
    if row['native_peak_rss_kb'] <= 0:
        raise ValueError(f'{name}-{kind}-{mode} trial {trial}: missing native peak RSS')
    row.update(name=name, input=kind, mode=mode, trial=trial,
               process_cpu_seconds=after.ru_utime + after.ru_stime - before.ru_utime - before.ru_stime)
    return row


def max_pcm_error(raw, reference, label):
    if not raw or len(raw) != len(reference) or len(raw) % 4:
        raise ValueError(f'{label}: invalid PCM lengths {len(raw)} and {len(reference)}')
    maximum = 0.0
    for (sample,), (expected,) in zip(struct.iter_unpack('<f', raw), struct.iter_unpack('<f', reference)):
        delta = abs(sample - expected)
        if not math.isfinite(delta):
            raise ValueError(f'{label}: nonfinite PCM')
        if delta > maximum:
            maximum = delta
    return maximum


def timed_metrics(raw, frame_samples, mode, timing, rounds):
    samples = sum(frame_samples)
    if not samples or len(raw) != samples * 4:
        raise ValueError(f'{len(raw)} PCM bytes for {samples} decoded samples')
    if timing == 'checksum':
        payload = raw
    elif mode == 'whole':
        payload = raw[:4]
    else:
        payload = bytearray()
        at = 0
        for count in frame_samples:
            payload.extend(raw[at:at + 4])
            at += count * 4
    checksum = 2166136261
    for _ in range(rounds):
        for byte in payload:
            checksum = ((checksum ^ byte) * 16777619) & 0xffffffff
    return checksum, samples * rounds
