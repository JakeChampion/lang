#!/usr/bin/env python3
"""Runs the audio test APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It grants RECORD_AUDIO, starts the app, and requires its diagnostics in
logcat: the permission seen through JNI from the loop thread, a capture
stream that read samples, a playback stream that wrote them, a stereo
stream of music that took whole frames before and after a flush, a
buffered stream whose data callback played each frame before and after a
flush, a buffered stream that played QOA blocks decoded on the device, and a
timestamp, pending frame count and underrun diagnostics for each playback
stream. A buffered stream has no pending frame count. It fails on a crash.
OUT_DIR gets logcat, run.json with the device build, APK identity, negotiated
stream configurations and per-stream playback readings, and before/after
battery and thermal service dumps. The readings of the buffered streams
include the calls of the data callback, the largest frames of one call, and
the largest time between two calls, which the callback measures.
The decoded stream adds the decode time of each block as a count, p50, p95
and maximum in nanoseconds, and the allocations of the first decode and the
most of one later decode. The check requires these fields to be well formed.
It does not judge their values, because an emulator does not give device
timing.
These snapshots record what the selected device reports during this check.
"""

from contextlib import ExitStack
import functools
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402

PACKAGE = "dev.fern.audiotest"
TIMESTAMP = re.compile(r"audiotest: timestamp (?:unavailable|frames (?P<frames>\d+) monotonic_ns (?P<monotonic_ns>\d+))$", re.MULTILINE)
MUSIC_TIMESTAMP = re.compile(r"audiotest: music timestamp (?:unavailable|frames (?P<frames>\d+) monotonic_ns (?P<monotonic_ns>\d+))$", re.MULTILINE)
PLAYBACK_UNDERRUNS = re.compile(r"audiotest: playback underruns (?:unavailable|(?P<value>\d+))$", re.MULTILINE)
MUSIC_UNDERRUNS = re.compile(r"audiotest: music underruns (?:unavailable|(?P<value>\d+))$", re.MULTILINE)
BUFFERED_TIMESTAMP = re.compile(r"audiotest: buffered timestamp (?:unavailable|frames (?P<frames>\d+) monotonic_ns (?P<monotonic_ns>\d+))$", re.MULTILINE)
BUFFERED_UNDERRUNS = re.compile(r"audiotest: buffered underruns (?:unavailable|(?P<value>\d+))$", re.MULTILINE)
BUFFERED = re.compile(r"audiotest: buffered rate ([1-9]\d*), channels 2, wrote 44100 samples, 4 before the flush, played true, "
                      r"last 8000,0,8000,0, kept 0, 4 after the flush, played true, last 100,100,200,200$", re.MULTILINE)
BUFFERED_CALLBACKS = re.compile(r"audiotest: buffered callbacks (?P<calls>[1-9]\d*) largest frames (?P<largest_frames>[1-9]\d*)$", re.MULTILINE)


def gap_pattern(name):
    return re.compile(rf"audiotest: {name} callback gap ns (?P<value>\d+)$", re.MULTILINE)


DECODED_BLOCKS = 25
DECODED = re.compile(rf"audiotest: decoded rate ([1-9]\d*), channels 2, blocks {DECODED_BLOCKS}, wrote 44100 samples, played true$", re.MULTILINE)
DECODED_READINGS = {
    "underruns": re.compile(r"audiotest: decoded underruns (?:unavailable|(?P<value>\d+))$", re.MULTILINE),
    "decode_ns": re.compile(r"audiotest: decoded decode ns count (?P<count>\d+) p50 (?P<p50>\d+) p95 (?P<p95>\d+) max (?P<max>\d+)$", re.MULTILINE),
    "allocations": re.compile(r"audiotest: decoded allocations first (?P<first>\d+) steady max (?P<steady_max>\d+)$", re.MULTILINE),
    "callbacks": re.compile(r"audiotest: decoded callbacks (?P<calls>[1-9]\d*) largest frames (?P<largest_frames>[1-9]\d*)$", re.MULTILINE),
    "callback_gap_ns": gap_pattern("decoded"),
}
READINGS = {
    "playback": {"timestamp": TIMESTAMP, "underruns": PLAYBACK_UNDERRUNS,
                 "pending_frames": re.compile(r"audiotest: playback pending frames (?:unavailable|(?P<value>\d+))$", re.MULTILINE)},
    "music": {"timestamp": MUSIC_TIMESTAMP, "underruns": MUSIC_UNDERRUNS,
              "pending_frames": re.compile(r"audiotest: music pending frames (?:unavailable|(?P<value>\d+))$", re.MULTILINE)},
    "buffered": {"timestamp": BUFFERED_TIMESTAMP, "underruns": BUFFERED_UNDERRUNS, "callbacks": BUFFERED_CALLBACKS,
                 "callback_gap_ns": gap_pattern("buffered")},
    "decoded": DECODED_READINGS,
}
STREAM_CHANNELS = {"capture": 1, "playback": 1, "music": 2, "buffered": 2}


def device_id_pattern(name):
    return re.compile(rf"audiotest: {name} device id (?:unavailable|(?P<value>[1-9]\d*))$", re.MULTILINE)


CONFIGURATIONS = {
    name: {
        "rate_hz": re.compile(rf"audiotest: {name} rate (?P<value>[1-9]\d*), "),
        "format": re.compile(rf"audiotest: {name} stream format (?:unavailable|channels (?P<channels>\d+) sample_format (?P<sample_format>-?\d+))$", re.MULTILINE),
        "device_id": device_id_pattern(name),
    }
    for name in STREAM_CHANNELS
}
CONFIGURATIONS["music"]["device_id_after_flush"] = device_id_pattern("music after flush")
CONFIGURATIONS["decoded"] = {"rate_hz": re.compile(r"audiotest: decoded rate (?P<value>[1-9]\d*), ")}
LINES = (
    re.compile(r"audiotest: sdk (\d+), record permission true$", re.MULTILINE),
    re.compile(r"audiotest: capture rate ([1-9]\d*), read ([1-9]\d*) samples$", re.MULTILINE),
    re.compile(r"audiotest: playback rate ([1-9]\d*), wrote 24000 samples$", re.MULTILINE),
    re.compile(r"audiotest: music rate ([1-9]\d*), channels 2, wrote 44100 samples, 0 odd, 4 after the flush$", re.MULTILINE),
    *(re.compile(rf"audiotest: {name} stream format channels {channels} sample_format 1$", re.MULTILINE)
      for name, channels in STREAM_CHANNELS.items()),
    *(CONFIGURATIONS[name]["device_id"] for name in STREAM_CHANNELS),
    CONFIGURATIONS["music"]["device_id_after_flush"],
    *(pattern for stream in READINGS.values() for pattern in stream.values()),
    BUFFERED,
    DECODED,
)


def adb(*args, timeout=40):
    return subprocess.run(["adb", *args], check=True, capture_output=True, encoding="utf-8", errors="replace", timeout=timeout).stdout


def stream_readings(log, streams):
    readings = {}
    for stream, patterns in streams.items():
        values = {}
        for metric, pattern in patterns.items():
            match = pattern.search(log)
            if match is None:
                continue
            numbers = {key: int(value) for key, value in match.groupdict().items() if value is not None}
            values[metric] = numbers.get("value", numbers or None)
        if values:
            readings[stream] = values
    return readings


def metric_failures(playback):
    """Gives a message for each decode time summary that is not well formed."""
    decode = playback.get("decoded", {}).get("decode_ns")
    if not isinstance(decode, dict):
        return []
    failures = []
    if decode["count"] != DECODED_BLOCKS:
        failures.append(f"decode time count {decode['count']}, not {DECODED_BLOCKS}")
    if not decode["p50"] <= decode["p95"] <= decode["max"]:
        failures.append(f"decode time p50 {decode['p50']}, p95 {decode['p95']} and max {decode['max']} are not in order")
    return failures


def capture_device_state(directory, phase):
    state = {}
    for service in ("battery", "thermalservice"):
        start = time.monotonic_ns()
        try:
            output = adb("shell", "dumpsys", service, timeout=10)
            state[service] = {"stdout": output, "exit_code": 0}
        except subprocess.TimeoutExpired as exc:
            state[service] = {"stdout": (exc.stdout or b"").decode(errors="replace"),
                              "stderr": (exc.stderr or b"").decode(errors="replace"),
                              "exit_code": None, "timeout_seconds": exc.timeout}
        except subprocess.CalledProcessError as exc:
            state[service] = {"stdout": exc.stdout, "stderr": exc.stderr,
                              "exit_code": exc.returncode}
        except OSError as exc:
            state[service] = {"exit_code": None, "error": str(exc)}
        state[service]["host_start_ns"] = start
        state[service]["host_end_ns"] = time.monotonic_ns()
    (directory / f"device-{phase}.json").write_text(json.dumps(state, indent=2) + "\n")


def recorded_command(directory, record, stage, *args, timeout=40, error_key="setup_error"):
    try:
        adb(*args, timeout=timeout)
    except (subprocess.CalledProcessError, subprocess.TimeoutExpired, OSError) as exc:
        detail = {"stage": stage}
        if isinstance(exc, subprocess.TimeoutExpired):
            detail.update(timeout_seconds=exc.timeout, stdout=(exc.stdout or b"").decode(errors="replace"),
                          stderr=(exc.stderr or b"").decode(errors="replace"))
        elif isinstance(exc, subprocess.CalledProcessError):
            detail.update(exit_code=exc.returncode, stdout=exc.stdout, stderr=exc.stderr)
        else:
            detail["error"] = str(exc)
        record[error_key] = detail
        (directory / "run.json").write_text(json.dumps(record, indent=2) + "\n")
        raise


def stop_activity(directory, record, exc_type, exc_value, traceback):
    try:
        recorded_command(directory, record, "force_stop", "shell", "am", "force-stop", PACKAGE,
                         error_key="cleanup_error")
    except (subprocess.SubprocessError, OSError):
        if exc_type is None:
            raise
        # The report contains the cleanup failure. Propagate the original failure.
    return False


def main(apk, out):
    directory = Path(out)
    directory.mkdir(parents=True, exist_ok=True)
    record = {"apk_sha256": hashlib.sha256(Path(apk).read_bytes()).hexdigest()}
    # A retry may fail before producing any new snapshots or playback logs.
    for name in ("device-before.json", "device-after.json", "logcat.txt", "logcat-partial.txt"):
        (directory / name).unlink(missing_ok=True)
    properties = {"model": "ro.product.model", "fingerprint": "ro.build.fingerprint",
                  "android_release": "ro.build.version.release", "sdk": "ro.build.version.sdk",
                  "abi": "ro.product.cpu.abi"}
    try:
        for key, prop in properties.items():
            record[key] = adb("shell", "getprop", prop).strip()
    except subprocess.TimeoutExpired as exc:
        record["device_property_error"] = {"property": prop, "timeout_seconds": exc.timeout,
                                           "stderr": (exc.stderr or b"").decode(errors="replace")}
        raise
    except subprocess.CalledProcessError as exc:
        record["device_property_error"] = {"property": prop, "exit_code": exc.returncode, "stderr": exc.stderr}
        raise
    except OSError as exc:
        record["device_property_error"] = {"property": prop, "error": str(exc)}
        raise
    finally:
        (directory / "run.json").write_text(json.dumps(record, indent=2) + "\n")
    for stage, args, timeout in (
        ("install", ("install", "-r", "-g", apk), 120),
        ("grant", ("shell", "pm", "grant", PACKAGE, "android.permission.RECORD_AUDIO"), 40),
        ("clear_logcat", ("logcat", "-c"), 40),
    ):
        recorded_command(directory, record, stage, *args, timeout=timeout)
    capture_device_state(directory, "before")
    log = ""
    with ExitStack() as cleanup:
        cleanup.push(functools.partial(stop_activity, directory, record))
        cleanup.callback(capture_device_state, directory, "after")
        try:
            recorded_command(directory, record, "start", "shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")
            deadline = time.monotonic() + 40
            while (remaining := deadline - time.monotonic()) > 0:
                try:
                    log = adb("logcat", "-d", "-v", "brief", "fern:I", "AndroidRuntime:E", "*:F", timeout=remaining)
                except (subprocess.TimeoutExpired, subprocess.CalledProcessError) as exc:
                    if isinstance(exc, subprocess.CalledProcessError):
                        record["logcat_error"] = {"exit_code": exc.returncode, "stderr": exc.stderr}
                    else:
                        record["logcat_error"] = {"exit_code": None, "timeout_seconds": exc.timeout,
                                                  "stderr": (exc.stderr or b"").decode(errors="replace")}
                    if exc.stdout:
                        # A dump can end mid-line or mid-character. Keep its
                        # bytes separately from the last complete playback log.
                        partial = directory / "logcat-partial.txt"
                        if isinstance(exc.stdout, bytes):
                            partial.write_bytes(exc.stdout)
                        else:
                            partial.write_text(exc.stdout, encoding="utf-8")
                        record["partial_logcat"] = partial.name
                    raise
                except OSError as exc:
                    record["logcat_error"] = {"exit_code": None, "error": str(exc)}
                    raise
                if emulator.crashes(log, emulator.EXCEPTION) or all(p.search(log) for p in LINES):
                    break
                time.sleep(0.5)
        finally:
            (directory / "logcat.txt").write_text(log)
            record["playback"] = stream_readings(log, READINGS)
            record["stream_configurations"] = stream_readings(log, CONFIGURATIONS)
            (directory / "run.json").write_text(json.dumps(record, indent=2) + "\n")
    print("\n".join(line for line in log.splitlines() if "audiotest" in line), flush=True)
    failures = [f"no line matching {p.pattern!r}" for p in LINES if not p.search(log)]
    failures += metric_failures(record["playback"])
    failures += ["logcat: " + line for line in emulator.crashes(log, emulator.EXCEPTION)]
    for f in failures:
        print("FAIL " + f, flush=True)
    if failures:
        sys.exit(1)
    print("ok", flush=True)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
