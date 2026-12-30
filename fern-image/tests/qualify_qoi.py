"""Compare the Fern codec with a pinned offline QOI reference header."""
import argparse
import ctypes
import hashlib
import json
import os
from pathlib import Path
import random
import re
import shutil
import struct
import subprocess
import sys
import time

REFERENCE_REVISION = "ffb2d2cb74a1de60819b21b939f7209aa53e91c1"
REFERENCE_SHA256 = "7de6fca1a285b1c20d38f2723dec8b774eb9f144edb9710800a95feeea09375a"


PORTRAIT = Path(__file__).with_name("fixtures") / "astronaut-32x32.rgb"
SCREENSHOT = PORTRAIT.with_name("ulc-readme-160x48.rgb")
SCREENSHOT_SHA256 = "0a563be7e30194dfa139d900b447a2a5294e61ca114dc469247b6ca1067c80bb"
PORTRAIT_SHA256 = "de7644cedc754783efd9d94dbe8989a4a7ed48868ca0f14c1f454331fbf4d36d"


class Descriptor(ctypes.Structure):
    _fields_ = [("width", ctypes.c_uint), ("height", ctypes.c_uint),
                ("channels", ctypes.c_ubyte), ("colorspace", ctypes.c_ubyte)]


def check_framing(encoded, wanted):
    header = struct.pack(">4sIIBB", b"qoif", wanted.width, wanted.height, wanted.channels, wanted.colorspace)
    if not encoded.startswith(header) or not encoded.endswith(b"\0" * 7 + b"\1"):
        raise ValueError("incorrect QOI header or end marker")
    end = len(encoded) - 8
    offset = len(header)
    pixels = 0
    while offset < end:
        tag = encoded[offset]
        offset += 1
        pixels += 1
        if tag == 0xfe:
            offset += 3
        elif tag == 0xff:
            offset += 4
        elif tag >> 6 == 2:
            offset += 1
        elif tag >> 6 == 3:
            pixels += tag & 63
    if offset != end or pixels != wanted.width * wanted.height:
        raise ValueError("QOI chunks do not cover the declared pixels exactly")


def digest(path):
    result = hashlib.sha256()
    with path.open("rb") as source:
        for chunk in iter(lambda: source.read(256 * 1024), b""):
            result.update(chunk)
    return result.hexdigest()


def fixtures():
    rng = random.Random(20261107)
    for channels in (3, 4):
        for color in (0, 1):
            for width, height in ((1, 1), (2, 3), (63, 1), (17, 11)):
                for pattern in ("black", "ramp", "random"):
                    size = width * height * channels
                    if pattern == "black":
                        raw = bytes(size)
                    elif pattern == "ramp":
                        raw = bytes((i * 17 + i // channels) % 256 for i in range(size))
                    else:
                        raw = bytes(rng.randrange(256) for _ in range(size))
                    yield pattern, Descriptor(width, height, channels, color), raw

    yield portrait_fixture()
    yield screenshot_fixture()
    yield from thin_line_art()


def thin_line_art():
    # The two scan orders traverse the same drawing: long transparent runs
    # interrupted by a dashed line, including a partially covered edge.
    background = bytes((19, 47, 83, 0))
    ink = bytes((242, 232, 210, 255))
    edge = bytes((242, 232, 210, 96))
    for width, height in ((193, 2), (2, 193)):
        raw = bytearray()
        for y in range(height):
            for x in range(width):
                along, across = (x, y) if width > height else (y, x)
                if along % 67 < 3:
                    raw.extend(ink if across == 0 else edge)
                else:
                    raw.extend(background)
        yield f"line-art-{width}x{height}", Descriptor(width, height, 4, 0), bytes(raw)



def portrait_fixture():
    return rgb_fixture("nasa-astronaut", PORTRAIT, 32, 32, PORTRAIT_SHA256)


def screenshot_fixture():
    return rgb_fixture("ulc-readme", SCREENSHOT, 160, 48, SCREENSHOT_SHA256)


def rgb_fixture(name, path, width, height, expected):
    raw = path.read_bytes()
    if len(raw) != width * height * 3 or hashlib.sha256(raw).hexdigest() != expected:
        raise ValueError(f"unexpected RGB fixture: {name}")
    return name, Descriptor(width, height, 3, 0), raw


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fern", type=Path, required=True)
    parser.add_argument("--reference-header", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--target", choices=("arm64-darwin", "arm64-linux", "x86-64-linux", "wasm32-wasi"), required=True)
    parser.add_argument("--runner", action="append", default=[])
    parser.add_argument("--cc", default="cc")
    args = parser.parse_args()
    repo = Path(__file__).resolve().parents[2]
    image = repo / "fern-image"
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    if digest(args.reference_header) != REFERENCE_SHA256:
        raise ValueError("reference header hash differs")
    inputs = [image / "packages/codecs/qoi/qoi.fern", image / "packages/pixels/pixels.fern", Path(__file__).resolve(), PORTRAIT, SCREENSHOT]
    frozen = {str(p): digest(p) for p in inputs}
    compiler_hash = digest(args.fern)
    wrapper = out / "reference.c"
    wrapper.write_text('#define QOI_IMPLEMENTATION\n#define QOI_NO_STDIO\n#include ' + json.dumps(str(args.reference_header.resolve())) + '\nvoid reference_free(void *p) { free(p); }\n')
    library = out / "reference.so"
    subprocess.run([args.cc, "-shared", "-fPIC", "-O2", str(wrapper), "-o", str(library)], check=True)
    ref = ctypes.CDLL(str(library))
    ref.qoi_encode.argtypes = [ctypes.c_void_p, ctypes.POINTER(Descriptor), ctypes.POINTER(ctypes.c_int)]
    ref.qoi_encode.restype = ctypes.c_void_p
    ref.qoi_decode.argtypes = [ctypes.c_void_p, ctypes.c_int, ctypes.POINTER(Descriptor), ctypes.c_int]
    ref.qoi_decode.restype = ctypes.c_void_p
    ref.reference_free.argtypes = [ctypes.c_void_p]
    modules = out / "source"
    for path in inputs[:2]:
        dest = modules / path.relative_to(image)
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(path, dest)
    lines = ['import "./packages/codecs/qoi/qoi";', 'import "std/hex";']
    expected = []
    manifest = []
    for i, (name, desc, raw) in enumerate(fixtures()):
        length = ctypes.c_int()
        pointer = ref.qoi_encode(ctypes.c_char_p(raw), ctypes.byref(desc), ctypes.byref(length))
        if not pointer:
            raise ValueError(f"reference failed to encode fixture {i}")
        try:
            if length.value <= 22:
                raise ValueError(f"reference produced a short encoding for fixture {i}")
            encoded = ctypes.string_at(pointer, length.value)
        finally:
            ref.reference_free(pointer)
        expected.append((desc, raw))
        manifest.append(dict(fixture=name, width=desc.width, height=desc.height, channels=desc.channels,
                             colorspace=desc.colorspace, raw_sha256=hashlib.sha256(raw).hexdigest(),
                             encoded_sha256=hashlib.sha256(encoded).hexdigest(), reference_encoded_bytes=len(encoded)))
        array = '[' + ','.join(str(b) for b in encoded) + ']'
        want = '[' + ','.join(str(b) for b in raw) + ']'
        color = "qoi.Srgb" if desc.colorspace == 0 else "qoi.Linear"
        lines += [f'function case{i}(): bool {{', f'  let input: u8[] = {array};',
                  '  let Ok(decoded) = qoi.decode(input, qoi.default_limits(), (): bool => false) else { return false; };',
                  f'  let want: u8[] = {want};',
                  f'  if (decoded.image.layout.width != {desc.width} || decoded.image.layout.height != {desc.height} || decoded.color_space != {color} || decoded.image.data.len() != want.len()) {{ return false; }}',
                  '  for j in 0..want.len() { if (decoded.image.data[j] != want[j]) { return false; } }',
                  '  let Ok(encoded) = qoi.encode(decoded.image, decoded.color_space, 10000, (): bool => false) else { return false; };',
                  '  print(hex.encode(encoded));', '  return true;', '}']
    lines += ['function main(): i32 {']
    lines += [f'  if (!case{i}()) {{ return 1; }}' for i in range(len(expected))]
    lines += ['  return 0;', '}']
    source = modules / "reference.fern"
    source.write_text('\n'.join(lines) + '\n')
    source_hash = digest(source)
    artifact = out / "fern-reference"
    flags = ["-emit", "core-module"] if args.target == "wasm32-wasi" else ["-sanitize"]
    command = [str(args.fern.resolve()), "-stdlib", str(repo / "internal/stdlib"), "-target", args.target, *flags, "-o", str(artifact), str(source)]
    started = time.monotonic()
    build = subprocess.run(command, cwd=repo, env=dict(os.environ, FERN_LEAKCHECK="1"), capture_output=True, timeout=120)
    (out / "build.stdout").write_bytes(build.stdout)
    (out / "build.stderr").write_bytes(build.stderr)
    build.check_returncode()
    artifact_hash = digest(artifact)
    run = subprocess.run([*args.runner, str(artifact)], cwd=repo, capture_output=True, timeout=120)
    (out / "run.stdout").write_bytes(run.stdout)
    (out / "run.stderr").write_bytes(run.stderr)
    run.check_returncode()
    rows = run.stdout.decode().splitlines()
    if len(rows) != len(expected):
        raise ValueError(f"expected {len(expected)} image records, received {len(rows)}")
    leak = re.fullmatch(rb'leakcheck: allocs=(\d+) frees=\1 live_bytes=0\n', run.stderr)
    if not leak or int(leak[1]) == 0:
        raise ValueError(f"invalid allocation census: {run.stderr!r}")
    for i, (row, (wanted, raw)) in enumerate(zip(rows, expected)):
        encoded = bytes.fromhex(row)
        check_framing(encoded, wanted)
        actual = Descriptor()
        pointer = ref.qoi_decode(ctypes.c_char_p(encoded), len(encoded), ctypes.byref(actual), wanted.channels)
        if not pointer:
            raise ValueError(f"reference refused Fern encoding for fixture {i}")
        try:
            if (actual.width, actual.height, actual.channels, actual.colorspace) != (wanted.width, wanted.height, wanted.channels, wanted.colorspace):
                raise ValueError(f"reference descriptor mismatch for fixture {i}")
            decoded = ctypes.string_at(pointer, len(raw))
        finally:
            ref.reference_free(pointer)
        if decoded != raw:
            raise ValueError(f"reference pixel mismatch for fixture {i}")
        manifest[i].update(fern_encoded_bytes=len(encoded), fern_encoded_sha256=hashlib.sha256(encoded).hexdigest())
    if any(digest(Path(p)) != value for p, value in frozen.items()) or digest(args.fern) != compiler_hash or digest(args.reference_header) != REFERENCE_SHA256:
        raise ValueError("qualification input changed during the run")
    if digest(source) != source_hash or digest(artifact) != artifact_hash:
        raise ValueError("generated qualification source or worker changed during the run")
    record = dict(complete=True, target=args.target, cases=len(expected), source_inventory=frozen,
                  compiler_sha256=compiler_hash, driver_sha256=source_hash, worker_sha256=artifact_hash,
                  reference_revision=REFERENCE_REVISION,
                  reference_header_sha256=REFERENCE_SHA256, manifest=manifest,
                  python_version=sys.version, reference_library_sha256=digest(library),
                  cc_version=subprocess.check_output([args.cc, "--version"], text=True).splitlines()[0],
                  allocations=int(leak[1]), live_bytes=0, seconds=time.monotonic()-started,
                  scope="Finite bidirectional reference comparison. Exact pixels and declarations. No timing improvement, broad compatibility or process-memory-bound claim.")
    (out / "proof.json").write_text(json.dumps(record, indent=2) + '\n')
    print(json.dumps({k: v for k, v in record.items() if k not in ("manifest", "source_inventory")}))


if __name__ == "__main__":
    main()
