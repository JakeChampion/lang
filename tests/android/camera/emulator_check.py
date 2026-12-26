#!/usr/bin/env python3
"""Runs the camera test APK on a running Android emulator.

Usage: emulator_check.py APK OUT_DIR

The emulator needs the emulated back camera (-camera-back emulated). The
check starts the app, and requires its lines in logcat: the app has the
permission, the camera gives frames of 320 by 240, five frames come whole
with a picture that is not one flat value, and the app closes the camera.
After the third frame the app uses the torch, the zoom and the focus, and
each answer must agree with what the lens can do.
It fails on a crash. OUT_DIR gets logcat.
"""

from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402

PACKAGE = "dev.fern.cameratest"
LINES = (
    re.compile(r"cameratest: allowed true, size true, started true, turn (0|90|180|270)\b"),
    re.compile(r"cameratest: frame 1 whole true varied true"),
    re.compile(r"cameratest: frame 2 whole true varied true"),
    re.compile(r"cameratest: frame 3 whole true varied true"),
    re.compile(r"cameratest: controls agree true"),
    re.compile(r"cameratest: frame 4 whole true varied true"),
    re.compile(r"cameratest: frame 5 whole true varied true"),
    re.compile(r"cameratest: stopped"),
)


def adb(*args):
    return subprocess.run(["adb", *args], check=True, capture_output=True, text=True).stdout


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", "-g", apk)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")
    log = ""
    deadline = time.time() + 60
    while time.time() < deadline:
        log = adb("logcat", "-d", "-v", "brief", "fern:I", "AndroidRuntime:E", "*:F")
        if all(p.search(log) for p in LINES):
            break
        time.sleep(0.5)
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    print("\n".join(line for line in log.splitlines() if "cameratest" in line), flush=True)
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
