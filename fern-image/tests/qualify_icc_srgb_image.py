"""Validate sRGB rows and images against exact and offline LittleCMS references, and worker cleanup."""
import argparse
import gzip
import hashlib
import importlib
import json
from pathlib import Path
import platform
import re
import shutil
import subprocess
import sys
import tempfile
from generate_icc_srgb_image import TABLE_BYTES, packet

ERROR = re.compile(r"Cancelled|Shape|Limit|Image\((Dimensions|Overflow|Stride|Limit|Storage)\)|Source\((Limit|Intent|Shape|(Curve|Parametric)\([A-Z][a-z]+\))\)|Destination\(Unsupported\)")
OK_KEYS = {'status', 'table_polls', 'pixel_polls', 'width', 'height', 'stride', 'bytes', 'input_bytes', 'planned_bytes', 'output', 'alternates'}
GEOMETRY = ['table_polls', 'pixel_polls', 'width', 'height', 'stride', 'bytes', 'input_bytes', 'planned_bytes']
MAX_POLLS = 256 * (4 + 3*(2 + 65)) + 2**16

def sha(data): return hashlib.sha256(data).hexdigest()

def validate_case(case):
    if case['api'] not in ('row', 'image') or case['channels'] not in (3, 4): raise ValueError('worker api or format')
    if type(case['cancel_at']) is not int or not 0 <= case['cancel_at'] < 2**31: raise ValueError('worker configuration range')
    if type(case['profile']) is not int or not -1 <= case['profile'] <= 15: raise ValueError('source profile index')
    if sha(packet(case)) != case['payload_sha256']: raise ValueError('reference payload identity')
    e = case['expected']
    if e['status'] == 'error':
        if set(e) != {'status', 'stage', 'error', 'polls'} or e['stage'] not in ('tables', 'pixels') or not ERROR.fullmatch(e['error']):
            raise ValueError('reference error')
        if type(e['polls']) is not int or not 0 <= e['polls'] <= MAX_POLLS: raise ValueError('reference polls')
        if case['control'] or case['lcms_applicable'] or 'lcms' in case: raise ValueError('reference error with byte observations')
    elif e['status'] == 'ok':
        if set(e) != OK_KEYS or any(type(e[k]) is not int or not 0 <= e[k] <= MAX_POLLS for k in GEOMETRY): raise ValueError('reference output shape')
        output = bytes.fromhex(e['output'])
        channels = case['channels']
        if len(output) != e['bytes'] or e['bytes'] != e['width'] * e['height'] * channels or e['stride'] != e['width'] * channels:
            raise ValueError('reference output length')
        if e['planned_bytes'] != (e['input_bytes'] + e['bytes'] + TABLE_BYTES if case['api'] == 'image' else 0): raise ValueError('reference planned bytes')
        seen = set()
        for alternate in e['alternates']:
            if len(alternate) != 3: raise ValueError('reference boundary shape')
            offset, byte, gap = alternate
            if type(offset) is not int or not 0 <= offset < len(output) or offset in seen or offset % channels == 3: raise ValueError('reference boundary position')
            if type(byte) is not int or not 0 <= byte <= 255 or abs(byte - output[offset]) != 1 or not 0 <= gap < 1e-9: raise ValueError('reference boundary bytes')
            seen.add(offset)
        if case['control'] and e['alternates']: raise ValueError('control at a byte boundary')
        if case['lcms_applicable'] != ('lcms' in case): raise ValueError('offline CMM applicability')
        if 'lcms' in case and len(bytes.fromhex(case['lcms'])) != e['width'] * e['height'] * 3: raise ValueError('offline CMM bytes')
    else: raise ValueError('reference status')
    return packet(case)

def source_alpha(case):
    """The alpha byte of each pixel of the source, in output order."""
    data, e = bytes.fromhex(case['data']), case['expected']
    stride = case['stride'] if case['api'] == 'image' else len(data)
    return bytes(data[y * stride + x * 4 + 3] for y in range(e['height']) for x in range(e['width']))

def check_pixels(case, observed):
    e, channels = case['expected'], case['channels']
    exact = bytes.fromhex(e['output'])
    if len(observed) != len(exact): raise ValueError('output storage length in ' + case['name'])
    if channels == 4 and observed[3::4] != source_alpha(case): raise ValueError('alpha byte changed in ' + case['name'])
    alternates = {offset: (byte, gap) for offset, byte, gap in e['alternates']}
    boundary = []
    for offset, (byte, reference) in enumerate(zip(observed, exact, strict=True)):
        if byte != reference:
            if offset not in alternates or alternates[offset][0] != byte: raise ValueError('exact reference byte in ' + case['name'])
            boundary.append(dict(offset=offset, byte=byte, exact=reference, gap=alternates[offset][1]))
    observation = dict(status='ok', output_sha256=sha(observed), boundary_differences=boundary, **{k: e[k] for k in GEOMETRY})
    if 'lcms' in case:
        color = bytes(b for i, b in enumerate(observed) if channels == 3 or i % 4 != 3)
        differences = [abs(a - b) for a, b in zip(color, bytes.fromhex(case['lcms']), strict=True)]
        if max(differences) > 1: raise ValueError('offline CMM criterion in ' + case['name'])
        observation['lcms_channels'] = len(differences)
        observation['lcms_differences_of_one'] = sum(differences)
    return observation

def check_output(stdout, stderr, cases, names, outputs, returncode=0):
    if returncode != 0: raise ValueError(f'worker exit {returncode}')
    census=re.findall(r'leakcheck: allocs=(\d+) frees=(\d+) live_bytes=(\d+)',stderr)
    if 'fern-sanitizer:' in stderr or len(census)!=1: raise ValueError('expected exactly one worker heap census')
    allocations,frees,live=map(int,census[0])
    if allocations==0 or allocations!=frees or live!=0: raise ValueError('unbalanced or empty worker heap census')
    lines=stdout.splitlines()
    if len(lines)!=len(cases) or len(cases)!=len(names): raise ValueError('missing or extra worker cases')
    if len(set(names))!=len(names) or len({c['name'] for c in cases})!=len(cases): raise ValueError('duplicate worker cases')
    if set(outputs)-set(names): raise ValueError('unexpected worker output file')
    samples=[]
    for case,name,line in zip(cases,names,lines,strict=True):
        validate_case(case); e=case['expected']
        if e['status']=='error':
            if line!=f"image {name} error {e['stage']} {e['error']} {e['polls']}": raise ValueError('error or poll mismatch in '+case['name'])
            if name in outputs: raise ValueError('output file after an error in '+case['name'])
            observation=dict(e)
        else:
            if line!='image '+name+' ok '+' '.join(str(e[k]) for k in GEOMETRY): raise ValueError('layout protocol or poll mismatch in '+case['name'])
            if name not in outputs: raise ValueError('missing output file in '+case['name'])
            observation=check_pixels(case,outputs[name])
        samples.append(dict(name=case['name'],payload_sha256=case['payload_sha256'],api=case['api'],channels=case['channels'],profile=case['profile'],observation=observation))
    return samples,dict(allocs=allocations,frees=frees,live_bytes=live)

def source_paths(root, options):
    paths = {"compiler": options.compiler.resolve(), "worker_binary": options.binary.resolve(),
             "Python": Path(sys.executable).resolve(), "reference_bundle": options.reference.resolve(),
             "frozen_profile": root / "tests/fixtures/icc-feasibility-srgb.icc"}
    for directory in [root / "packages", root.parent / "compiler", root.parent / "internal/stdlib"]:
        for path in sorted(directory.rglob("*")):
            if path.is_file() and (path.suffix == ".fern" or path.name.endswith(".fern.md")):
                paths[str(path.relative_to(root.parent))] = path
    for name in ["icc_srgb_image.fern", "icc_srgb_image_test.fern", "generate_icc_srgb_image.py", "generate_icc_srgb_transform.py",
                 "generate_icc_srgb_destination.py", "generate_icc_matrix_trc_eval.py", "generate_icc_parametric_eval.py",
                 "reference_icc_srgb_transform.py", "reference_icc_srgb_destination.py", "reference_icc_matrix_trc.py",
                 "qualify_icc_srgb_image.py", "qualify_icc_srgb_image_test.py"]:
        paths["fern-image/tests/" + name] = root / "tests" / name
    for name in ["test-icc-srgb-image.sh", "test.sh", "test-wasm.sh"]:
        paths["fern-image/scripts/" + name] = root / "scripts" / name
    paths[".github/workflows/fern-image.yml"] = root.parent / ".github/workflows/fern-image.yml"
    for name in ["json", "gzip", "struct", "_struct", "random", "decimal", "_decimal", "fractions", "math"]:
        module = importlib.import_module(name)
        if getattr(module, "__file__", None):
            paths[name] = Path(module.__file__).resolve()
    return paths


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("binary", type=Path)
    parser.add_argument("compiler", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--reference", type=Path, default=Path(__file__).parent / "fixtures/icc-srgb-image-reference.json.gz")
    runners = parser.add_mutually_exclusive_group()
    runners.add_argument("--wasmtime", type=Path)
    runners.add_argument("--qemu", type=Path)
    options = parser.parse_args()
    root = Path(__file__).resolve().parents[1]
    paths = source_paths(root, options)
    command = []
    runtime = "native x86-64"
    if options.wasmtime:
        paths["runner"] = options.wasmtime.resolve()
        command = [str(paths["runner"]), "run", "--dir=."]
        runtime = subprocess.check_output([str(paths["runner"]), "--version"], text=True).strip()
    elif options.qemu:
        paths["runner"] = options.qemu.resolve()
        command = [str(paths["runner"])]
        runtime = subprocess.check_output([str(paths["runner"]), "--version"], text=True).splitlines()[0]
    hashes = {name: sha(path.read_bytes()) for name, path in paths.items()}
    document = json.loads(gzip.decompress(options.reference.read_bytes()))
    if document["schema"] != 1 or not document["cases"]:
        raise ValueError("invalid reference bundle")
    if len({case["name"] for case in document["cases"]}) != len(document["cases"]):
        raise ValueError("duplicate reference case names")
    expected_hashes = document["reference"]["sha256"]
    if any(digest != hashes["fern-image/tests/" + name] for name, digest in expected_hashes.items()):
        raise ValueError("reference generator changed")
    profiles = [bytes.fromhex(profile["hex"]) for profile in document["reference"]["profiles"]]
    if not profiles or any(sha(data) != profile["sha256"] for data, profile in zip(profiles, document["reference"]["profiles"], strict=True)):
        raise ValueError("source profile identity")
    if sha(profiles[0]) != hashes["frozen_profile"]:
        raise ValueError("frozen profile changed")
    if any(case["profile"] >= len(profiles) for case in document["cases"]):
        raise ValueError("source profile index")
    for case in document["cases"]:
        validate_case(case)
    if options.output.exists():
        raise ValueError("refuse an existing output record")
    options.output.parent.mkdir(parents=True, exist_ok=True)
    directory = Path(tempfile.mkdtemp(prefix="icc-srgb-image-", dir=options.output.parent.resolve()))
    record = {"status": "running", "source_commit": subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=root, text=True).strip(),
              "compiler_version": subprocess.check_output([str(paths["compiler"]), "-version"], text=True).strip(),
              "worktree_dirty": bool(subprocess.check_output(["git", "status", "--porcelain"], cwd=root, text=True)),
              "runtime": runtime, "host": platform.platform(), "host_machine": platform.machine(),
              "Python": platform.python_version(), "reference": document["reference"],
              "cases": len(document["cases"]), "sha256": hashes,
              "samples": [], "batches": [], "limits": {"cases_per_process": 8, "process_timeout_seconds": 20, "concurrency": 1},
              "scope": "Finite row and image observations from RGB8 and RGBA8 device bytes and prepared tables to sRGB bytes, with exact Fraction and Decimal bytes, a recorded one-value allowance within 1e-9 of a byte boundary, exact controls, equal alpha bytes, and offline LittleCMS 2.19 bytes within one value for the profile models; no encoded admission, compatibility, performance, physical bound, or production claim."}
    def checkpoint():
        temporary = options.output.with_suffix(options.output.suffix + ".tmp")
        temporary.write_text(json.dumps(record, indent=2) + "\n")
        temporary.replace(options.output)
    checkpoint()
    try:
        for first in range(0, len(document["cases"]), 8):
            batch = document["cases"][first:first + 8]
            names = [f"case-{i}.icc-worker" for i in range(len(batch))]
            record["active_batch"] = {"first": first, "cases": [c["name"] for c in batch]}
            checkpoint()
            for case, name in zip(batch, names, strict=True):
                (directory / name).write_bytes(packet(case))
            for index, data in enumerate(profiles):
                (directory / f"source-{index}.icc").write_bytes(data)
            result = subprocess.run([*command, str(paths["worker_binary"]), *names], cwd=directory,
                                    capture_output=True, text=True, timeout=20)
            (directory / "stdout.txt").write_text(result.stdout)
            (directory / "stderr.txt").write_text(result.stderr)
            outputs = {name: (directory / (name + ".pixels.raw")).read_bytes() for name in names if (directory / (name + ".pixels.raw")).exists()}
            samples, census = check_output(result.stdout, result.stderr, batch, names, outputs, result.returncode)
            record["samples"].extend(samples)
            record["batches"].append({"first": first, "count": len(batch), "exit_code": result.returncode, **census})
            record.pop("active_batch")
            checkpoint()
            for path in directory.iterdir():
                path.unlink()
            print(f"passed {first + len(batch)}/{len(document['cases'])} cases", flush=True)
        shutil.rmtree(directory)
        record["sources_unchanged"] = hashes == {name: sha(path.read_bytes()) for name, path in paths.items()}
        if not record["sources_unchanged"]:
            raise ValueError("source or tool changed during qualification")
        record["status"] = "complete"
    except BaseException as error:
        record["status"] = "failed"
        if isinstance(error, subprocess.TimeoutExpired):
            for name, value in [("stdout.txt", error.stdout), ("stderr.txt", error.stderr)]:
                if value is not None:
                    (directory / name).write_bytes(value.encode() if isinstance(value, str) else value)
        record["failure_directory"] = str(directory)
        record["failure"] = str(error)
        record["sources_unchanged"] = hashes == {name: sha(path.read_bytes()) for name, path in paths.items()}
        raise
    finally:
        checkpoint()


if __name__ == "__main__":
    main()
