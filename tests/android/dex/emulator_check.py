#!/usr/bin/env python3
"""Runs the DEX test APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

The app loads its own Ping class, constructs one and calls its native
method, which returns 7 * 6. It sets and reads the static field `fern` of
the class. Then it reads a Java string back with
jni.string_of, and calls a static method that returns an int and one that
returns a string. Then it makes an object of each class whose constructor
has parameters: one argument, a long, five ints, five registers, and the
outer instance of an inner superclass. The check requires the eleven lines of the app in logcat,
and no crash. OUT_DIR gets logcat.
"""

from pathlib import Path
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402

PACKAGE = "dev.fern.dextest"
WANT = ("dextest: activity class bound", "dextest: ping 42", "dextest: field 99", "dextest: string Fern ü", "dextest: parse 42", "dextest: value 7", "dextest: named worker 1", "dextest: wide 1234567890123 2", "dextest: range 45 3", "dextest: five calm 6", "dextest: inner 4 5", "dextest: overload 11 12", "dextest: refused 0 java.lang.IllegalArgumentException: pick([BI)I does not fit the call: the arguments are (int, int)", "dextest: refused void false true")


def adb(*args):
    return subprocess.run(["adb", *args], check=True, capture_output=True, text=True).stdout


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/.Main")
    log = ""
    deadline = time.time() + 30
    while time.time() < deadline:
        log = adb("logcat", "-d", "-v", "brief", "fern:I", "AndroidRuntime:E", "art:W", "*:F")
        if all(w in log for w in WANT):
            break
        time.sleep(0.5)
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    failures = [f"no line {w!r} in logcat" for w in WANT if w not in log]
    failures += ["logcat: " + line for line in emulator.crashes(log)]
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
