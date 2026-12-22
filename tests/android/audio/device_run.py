#!/usr/bin/env python3
"""Runs the sustained playback app on the phone that adb sees, and records the run.

Usage: device_run.py APK OUT_DIR [--seconds N] [--compiler PATH] [--allow-emulator]

The app plays a stereo tone from QOA frames that it decodes while it plays.
This script installs it, sets the battery statistics to zero, tells Android
that the phone is not on a charger, starts the app, and reads the battery
and the thermal service each 30 seconds. After the run it reads the power
that Android estimates for the app.

OUT_DIR gets run.json, logcat.txt and batterystats.txt. run.json has the
identity of the phone, of the APK, of the compiler and of the commit, the
line of each ten seconds of playback, the total, the samples of the battery
and the thermal service, and the estimated power. The last line of the
output is a row for the table in docs/AUDIO-CODECS.md.

An emulator has no battery and no audio hardware. The script refuses one,
unless --allow-emulator is given. Then run.json has "hardware": false, and
the script prints no row.
"""

import argparse
import datetime
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402

PACKAGE = "dev.fern.audiodevice"
PROPERTIES = {"model": "ro.product.model", "soc": "ro.soc.model", "fingerprint": "ro.build.fingerprint",
              "android_release": "ro.build.version.release", "security_patch": "ro.build.version.security_patch",
              "sdk": "ro.build.version.sdk", "abi": "ro.product.cpu.abi"}
FIELD = r"(\w+)=(\S+)"
START = re.compile(r"audio-device: start (.*)$", re.MULTILINE)
WINDOW = re.compile(r"audio-device: window (.*)$", re.MULTILINE)
TOTAL = re.compile(r"audio-device: total (.*)$", re.MULTILINE)
DONE = re.compile(r"audio-device: done$", re.MULTILINE)


def adb(*args, timeout=40):
    return subprocess.run(["adb", *args], check=True, capture_output=True, encoding="utf-8", errors="replace", timeout=timeout).stdout


def fields(text):
    """The NAME=VALUE pairs of a log line. A value of digits is an int."""
    return {name: int(value) if re.fullmatch(r"-?\d+", value) else value for name, value in re.findall(FIELD, text)}


def parse_log(log):
    """The start line, the window lines and the total line of the app."""
    start = START.search(log)
    total = TOTAL.search(log)
    return {"start": fields(start.group(1)) if start else None,
            "windows": [fields(m.group(1)) for m in WINDOW.finditer(log)],
            "total": fields(total.group(1)) if total else None}


def battery_sample(dump):
    """The level, the temperature and the voltage of `dumpsys battery`."""
    def number(name):
        m = re.search(rf"^\s*{name}: (-?\d+)\s*$", dump, re.MULTILINE)
        return int(m.group(1)) if m else None
    tenths = number("temperature")
    return {"level": number("level"), "voltage_mv": number("voltage"),
            "temperature_c": None if tenths is None else tenths / 10}


def thermal_status(dump):
    m = re.search(r"Thermal Status: (\d+)", dump)
    return int(m.group(1)) if m else None


def sample(started):
    """One reading of the battery and of the thermal service. A reading that fails is None."""
    reading = {"t_s": round(time.monotonic() - started, 1)}
    try:
        reading.update(battery_sample(adb("shell", "dumpsys", "battery", timeout=10)))
    except (subprocess.SubprocessError, OSError) as exc:
        reading["battery_error"] = str(exc)
    try:
        reading["thermal_status"] = thermal_status(adb("shell", "dumpsys", "thermalservice", timeout=10))
    except (subprocess.SubprocessError, OSError) as exc:
        reading["thermal_error"] = str(exc)
    return reading


def app_uid(listing):
    """The name that batterystats gives the app, from `pm list packages -U`."""
    m = re.search(rf"package:{re.escape(PACKAGE)} uid:(\d+)", listing)
    if not m:
        return None
    uid = int(m.group(1))
    return f"u{uid // 100000}a{uid % 100000 - 10000}" if uid % 100000 >= 10000 else str(uid)


def estimated_mah(stats, uid):
    """The power that batterystats estimates for `uid`, in mAh."""
    if uid is None:
        return None
    m = re.search(rf"^\s*uid {re.escape(uid)}: ([0-9.]+)", stats, re.MULTILINE | re.IGNORECASE)
    return float(m.group(1)) if m else None


def failures(record, seconds):
    """What makes the run no measurement."""
    out = []
    playback = record["playback"]
    total = playback["total"]
    if playback["start"] is None:
        out.append("no start line")
    if total is None:
        return out + ["no total line"]
    if total.get("end") != "complete":
        out.append(f"the run ended with {total.get('end')}")
    if total.get("seconds", 0) < seconds:
        out.append(f"the run played {total.get('seconds')} of {seconds} seconds")
    if len(playback["windows"]) < seconds // 10 - 1:
        out.append(f"{len(playback['windows'])} window lines for {seconds} seconds")
    if total.get("blocks", 0) < seconds * 50 - 100:
        out.append(f"{total.get('blocks')} blocks for {seconds} seconds")
    return out


def cell(value, unit=""):
    return "unavailable" if value is None else f"{value}{unit}"


def table_row(record):
    """The row of the run for docs/AUDIO-CODECS.md."""
    playback = record["playback"]
    windows, total, samples = playback["windows"], playback["total"], record["samples"]
    p95 = max((w.get("decode_ns_p95", 0) for w in windows), default=None)
    slowest = max((w.get("decode_ns_max", 0) for w in windows), default=None)
    allocations = max((w.get("steady_allocations", 0) for w in windows), default=None)
    levels = [s["level"] for s in samples if s.get("level") is not None]
    temperatures = [s["temperature_c"] for s in samples if s.get("temperature_c") is not None]
    thermal = [s["thermal_status"] for s in samples if s.get("thermal_status") is not None]
    gap = total.get("callback_gap_ns")
    columns = [
        record["date"],
        f"{record['model']} ({record['soc'] or 'SoC unknown'})",
        f"{record['android_release']}, {record['security_patch']}",
        record["commit"][:9] + ("+" if record["dirty"] else ""),
        str(total.get("seconds")),
        str(total.get("underruns")),
        "unavailable" if p95 is None else f"{p95 / 1000:.0f} / {slowest / 1000:.0f}",
        cell(allocations),
        "unavailable" if not isinstance(gap, int) or gap < 0 else f"{gap / 1e6:.1f}",
        f"{levels[0]} to {levels[-1]}" if levels else "unavailable",
        cell(record["estimated_mah"]),
        f"{temperatures[0]} to {max(temperatures)}" if temperatures else "unavailable",
        cell(max(thermal) if thermal else None),
    ]
    return "| " + " | ".join(columns) + " |"


def git(*args):
    try:
        return subprocess.run(["git", *args], check=True, capture_output=True, encoding="utf-8", timeout=20).stdout.strip()
    except (subprocess.SubprocessError, OSError):
        return ""


def sha256(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest() if path and Path(path).is_file() else None


def play(seconds, interval, sleep):
    """Starts the app, and gives its log and the samples of the run."""
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity", "--es", "seconds", str(seconds))
    started = time.monotonic()
    samples = [sample(started)]
    next_sample = interval
    log = ""
    while time.monotonic() - started < seconds + 60:
        log = adb("logcat", "-d", "-v", "brief", "fern:I", "AndroidRuntime:E", "*:F")
        if DONE.search(log) or emulator.crashes(log, emulator.EXCEPTION):
            break
        if time.monotonic() - started >= next_sample:
            samples.append(sample(started))
            next_sample += interval
        sleep(1)
    samples.append(sample(started))
    return log, samples


def run(apk, out, seconds, compiler, allow_emulator, sleep=time.sleep):
    directory = Path(out)
    directory.mkdir(parents=True, exist_ok=True)
    for name in ("run.json", "logcat.txt", "batterystats.txt"):
        (directory / name).unlink(missing_ok=True)
    record = {"date": datetime.date.today().isoformat(), "apk_sha256": sha256(apk), "compiler_sha256": sha256(compiler),
              "commit": git("rev-parse", "HEAD"), "dirty": git("status", "--porcelain") != "", "seconds": seconds}
    for key, prop in PROPERTIES.items():
        record[key] = adb("shell", "getprop", prop).strip()
    emulated = adb("shell", "getprop", "ro.kernel.qemu").strip() == "1" or adb("shell", "getprop", "ro.boot.qemu").strip() == "1"
    record["hardware"] = not emulated
    if emulated and not allow_emulator:
        print("FAIL the device is an emulator: it has no battery and no audio hardware", flush=True)
        return 1
    adb("install", "-r", apk, timeout=120)
    adb("logcat", "-c")
    adb("shell", "dumpsys", "batterystats", "--reset")
    adb("shell", "dumpsys", "battery", "unplug")
    log, samples, stats = "", [], ""
    try:
        log, samples = play(seconds, min(30, max(1, seconds // 4)), sleep)
        stats = adb("shell", "dumpsys", "batterystats", "--charged", PACKAGE, timeout=60)
    finally:
        for args in (("shell", "dumpsys", "battery", "reset"), ("shell", "am", "force-stop", PACKAGE)):
            try:
                adb(*args)
            except (subprocess.SubprocessError, OSError) as exc:
                record.setdefault("cleanup_errors", []).append(f"{' '.join(args)}: {exc}")
        (directory / "logcat.txt").write_text(log)
        (directory / "batterystats.txt").write_text(stats)
        record["playback"] = parse_log(log)
        record["samples"] = samples
        try:
            record["estimated_mah"] = estimated_mah(stats, app_uid(adb("shell", "pm", "list", "packages", "-U", PACKAGE)))
        except (subprocess.SubprocessError, OSError):
            record["estimated_mah"] = None
        (directory / "run.json").write_text(json.dumps(record, indent=2) + "\n")
    print("\n".join(line for line in log.splitlines() if "audio-device" in line), flush=True)
    found = failures(record, seconds) + ["logcat: " + line for line in emulator.crashes(log, emulator.EXCEPTION)]
    found += record.get("cleanup_errors", [])
    for f in found:
        print("FAIL " + f, flush=True)
    if found:
        return 1
    if record["hardware"]:
        print(table_row(record), flush=True)
    else:
        print("ok, on an emulator: no row", flush=True)
    return 0


if __name__ == "__main__":
    parser = argparse.ArgumentParser(usage=__doc__)
    parser.add_argument("apk")
    parser.add_argument("out")
    parser.add_argument("--seconds", type=int, default=600)
    parser.add_argument("--compiler", default="bin/fern")
    parser.add_argument("--allow-emulator", action="store_true")
    options = parser.parse_args()
    sys.exit(run(options.apk, options.out, options.seconds, options.compiler, options.allow_emulator))
