"""Shared measurement controls for the matched MPEG decode benchmarks."""
import os


def pin_cpu(requested):
    allowed = sorted(os.sched_getaffinity(0))
    cpu = allowed[0] if requested is None else requested
    if cpu not in allowed:
        raise ValueError(f'CPU {cpu} is outside the allowed affinity {allowed}')
    os.sched_setaffinity(0, {cpu})
    return allowed, cpu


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
