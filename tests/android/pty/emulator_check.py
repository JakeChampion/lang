#!/usr/bin/env python3
"""Runs the pseudo-terminal test APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

The app starts the shell of the device on a pseudo-terminal at its first
focus. It types commands, and reads each reply when the loop says that the
terminal has bytes. The check requires the lines of the app in logcat in
order: the shell has a terminal, the terminal has the size that the app
gave and then the size that the app set, the interrupt key stops a
command, and the shell ends with the status that the app asked for. The
check also requires that no crash is in logcat. OUT_DIR gets logcat.
"""

from pathlib import Path
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402
from emulator import adb, fail  # noqa: E402

PACKAGE = "dev.fern.ptytest"
WANT = [
    "spawn true",
    "watch true",
    "terminal true",
    "size true",
    "resize 30x100",
    "resized true",
    "interrupt true",
    "end true status 7 signal 0",
    "done",
]


def lines_of(log):
    return [line.split("ptytest: ", 1)[1].strip() for line in log.splitlines() if "ptytest: " in line]


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")
    finished = emulator.wait_for(r"ptytest: done", timeout=60)
    log = emulator.logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    got = lines_of(log)
    print("\n".join(got), flush=True)
    if not finished:
        shell = [line.split("ptyout: ", 1)[1] for line in log.splitlines() if "ptyout: " in line]
        print("\n".join(shell), flush=True)
        fail("the shell on the pseudo-terminal did not end")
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
