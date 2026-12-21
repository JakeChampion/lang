#!/usr/bin/env python3
"""Runs the clipboard test APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

The app puts a text on the clipboard at its first focus, reads it back,
does the same with a secret, and clears the clipboard. The check requires
the lines of the app in logcat in that order, and no crash. OUT_DIR gets
logcat.
"""

from pathlib import Path
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402
from emulator import adb, fail  # noqa: E402

PACKAGE = "dev.fern.clipboardtest"
WANT = [
    "set true",
    "has true",
    "text [copied by fern]",
    "secret true",
    "has true",
    "text [secret of fern]",
    "clear true",
    "has false",
    "text none",
    "done",
]


def lines_of(log):
    return [line.split("clipboard: ", 1)[1].strip() for line in log.splitlines() if "clipboard: " in line]


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")
    if not emulator.wait_for(r"clipboard: done"):
        fail("the app did not finish its clipboard calls")
    log = emulator.logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    got = lines_of(log)
    print("\n".join(got), flush=True)
    if got != WANT:
        fail(f"the lines of the app are {got}, want {WANT}")
    for line in emulator.crashes(log):
        fail("logcat: " + line)
    adb("shell", "am", "force-stop", PACKAGE, check=False)
    emulator.finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
