#!/usr/bin/env python3
"""Runs the NFC test APK on a running Android emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the app and starts it. It requires the lines of the app in
logcat. Android loads the two callback classes of std/android/nfc. A thread
of std/android/handler gets one command and ends. An emulator with no NFC
gives no adapter. An emulator with NFC gives the adapter, and the reader
mode starts. It fails on a crash and on a class that ART cannot use.
OUT_DIR gets logcat.
"""

from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402

PACKAGE = "dev.fern.nfctest"
LINES = (
    re.compile(r"nfctest: classes true"),
    re.compile(r"nfctest: thread true"),
    re.compile(r"nfctest: thread got 7 9"),
    re.compile(r"nfctest: open (false|true)"),
    re.compile(r"nfctest: done"),
)
# With an adapter, the reader mode starts for an activity that is in front.
WITH_ADAPTER = re.compile(r"nfctest: enabled (true|false) listen true")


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
    print("\n".join(line for line in log.splitlines() if "nfctest" in line), flush=True)
    failures = [f"no line matching {p.pattern!r}" for p in LINES if not p.search(log)]
    if "nfctest: open true" in log and not WITH_ADAPTER.search(log):
        failures.append(f"no line matching {WITH_ADAPTER.pattern!r}")
    failures += ["logcat: " + line for line in emulator.crashes(log, emulator.EXCEPTION)]
    failures += ["class: " + line for line in emulator.class_errors(PACKAGE)]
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
