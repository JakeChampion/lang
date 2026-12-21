#!/usr/bin/env python3
"""Runs the two-activity test APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

The check starts the first activity, then the second activity by its
action. The one loop of the app must tell that the second activity is in
front, and give its window. The back key ends the second activity, and the
first activity comes back in front with a window. A second back key ends
the first activity, and the loop gets its Destroy. The check requires those
lines of the app in logcat in that order, one loop, and no crash. OUT_DIR
gets logcat.
"""

import re
import subprocess
import sys
import time

PACKAGE = "dev.fern.activitiestest"
FIRST = "android.app.NativeActivity"
SECOND = PACKAGE + ".Second"
CRASH = re.compile(r"Fatal signal|UnsatisfiedLinkError|ClassNotFoundException|VerifyError|AbstractMethodError|fern: ")


def adb(*args):
    return subprocess.run(["adb", *args], check=True, capture_output=True, text=True).stdout


def logcat():
    return adb("logcat", "-d", "-v", "brief", "fern:I", "AndroidRuntime:E", "art:W", "*:F")


def lines_of(log):
    return [line.split("activities: ", 1)[1].strip() for line in log.splitlines() if "activities: " in line]


def wait_for(want, count):
    """Waits until the app wrote the line `want` `count` times."""
    deadline = time.time() + 30
    while time.time() < deadline:
        if lines_of(logcat()).count(want) >= count:
            return True
        time.sleep(0.5)
    return False


def ordered(lines, want):
    """True when the lines of `want` are in `lines` in that order."""
    at = 0
    for line in lines:
        if at < len(want) and line == want[at]:
            at += 1
    return at == len(want)


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    failures = []
    adb("shell", "am", "start", "-W", "-n", f"{PACKAGE}/{FIRST}")
    if not wait_for("window " + FIRST, 1):
        failures.append("the first activity gave no window")
    adb("shell", "am", "start", "-W", "-a", PACKAGE + ".SECOND", "-p", PACKAGE)
    if not wait_for("window " + SECOND, 1):
        failures.append("the second activity gave no window")
    adb("shell", "input", "keyevent", "4")
    if not wait_for("window " + FIRST, 2):
        failures.append("the first activity gave no window after the end of the second one")
    adb("shell", "input", "keyevent", "4")
    if not wait_for("destroy", 1):
        failures.append("the loop got no Destroy after the end of the first activity")
    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    lines = lines_of(log)
    want = ["loop " + FIRST, "window " + FIRST, "front " + SECOND, "window " + SECOND, "front " + FIRST, "window " + FIRST, "destroy"]
    if not ordered(lines, want):
        failures.append(f"the lines of the app are {lines}, want {want} in that order")
    loops = len([line for line in lines if line.startswith("loop ")])
    if loops != 1:
        failures.append(f"the app started {loops} loops, want 1")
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
