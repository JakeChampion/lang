#!/usr/bin/env python3
"""Runs the Bluetooth LE test APK on a running Android emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the app with its permissions and starts it. It requires the
lines of the app in logcat: the radio opens, which shows that Android
accepts the two callback classes of std/android/ble. A scan starts when
Bluetooth is on and does not start when it is off. An address that is not
valid gives no link. It fails on a crash. OUT_DIR gets logcat.
"""

import re
import subprocess
import sys
import time

PACKAGE = "dev.fern.bletest"
LINES = (
    re.compile(r"bletest: permissions android\.permission\.BLUETOOTH_SCAN,android\.permission\.BLUETOOTH_CONNECT"),
    re.compile(r"bletest: open true"),
    re.compile(r"bletest: enabled (true|false) scan \1"),
    re.compile(r"bletest: connect (true|false)"),
    re.compile(r"bletest: bad address false"),
    re.compile(r"bletest: done"),
)
CRASH = re.compile(r"Fatal signal|UnsatisfiedLinkError|AbstractMethodError|VerifyError|java\.lang\.\w+Exception|fern: ")


def adb(*args, check=True):
    return subprocess.run(["adb", *args], check=check, capture_output=True, text=True).stdout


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
        time.sleep(1)
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    print("\n".join(line for line in log.splitlines() if "bletest" in line), flush=True)
    failures = [f"no line matching {p.pattern!r}" for p in LINES if not p.search(log)]
    failures += ["logcat: " + line for line in log.splitlines() if CRASH.search(line)]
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
