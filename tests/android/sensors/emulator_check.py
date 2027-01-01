#!/usr/bin/env python3
"""Runs the sensor test APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It starts the app, and requires its lines in logcat: the accelerometer is
on, three readings come, the size of each is near gravity, and the app
turns the sensor off. The screen has no turn, and the motor runs. It fails
on a crash. OUT_DIR gets logcat.
"""

from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402

PACKAGE = "dev.fern.sensortest"
LINES = (
    re.compile(r"sensortest: has accelerometer true, started true"),
    re.compile(r"sensortest: reading 1 near gravity true"),
    re.compile(r"sensortest: reading 2 near gravity true"),
    re.compile(r"sensortest: reading 3 near gravity true"),
    re.compile(r"sensortest: stopped"),
    re.compile(r"sensortest: turn 0, vibrated true"),
)


def adb(*args):
    return subprocess.run(["adb", *args], check=True, capture_output=True, text=True).stdout


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", "-g", apk)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")
    log = ""
    deadline = time.time() + 40
    while time.time() < deadline:
        log = adb("logcat", "-d", "-v", "brief", "fern:I", "AndroidRuntime:E", "*:F")
        if all(p.search(log) for p in LINES):
            break
        time.sleep(0.5)
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    print("\n".join(line for line in log.splitlines() if "sensortest" in line), flush=True)
    failures = [f"no line matching {p.pattern!r}" for p in LINES if not p.search(log)]
    failures += ["logcat: " + line for line in emulator.crashes(log, emulator.EXCEPTION)]
    adb("shell", "am", "force-stop", PACKAGE)
    for f in failures:
        print("FAIL " + f, flush=True)
    if failures:
        sys.exit(1)
    print("ok", flush=True)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
