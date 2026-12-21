#!/usr/bin/env python3
"""Runs the lifecycle test APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

The check sets the day mode and starts the activity. Then it sets the night
mode. The manifest of the app keeps the activity at that change, so the one
loop of the app must get a CONFIGURATION event and read the night mode.
Then the check asks Android to send onTrimMemory with the level
RUNNING_MODERATE, which is 5, and the loop must get a MEMORY event with
that level. The home key hides the app, and the loop must get the level
UI_HIDDEN, which is 20. The check requires those lines of the app in logcat
in that order, one loop, and no crash. OUT_DIR gets logcat.
"""

import re
import subprocess
import sys
import time

PACKAGE = "dev.fern.lifecycletest"
ACTIVITY = "android.app.NativeActivity"
CRASH = re.compile(r"Fatal signal|UnsatisfiedLinkError|ClassNotFoundException|VerifyError|AbstractMethodError|fern: ")


def adb(*args):
    return subprocess.run(["adb", *args], check=True, capture_output=True, text=True).stdout


def logcat():
    return adb("logcat", "-d", "-v", "brief", "fern:I", "AndroidRuntime:E", "art:W", "*:F")


def lines_of(log):
    return [line.split("lifecycle: ", 1)[1].strip() for line in log.splitlines() if "lifecycle: " in line]


def wait_for(want):
    """Waits until the app wrote the line `want`."""
    deadline = time.time() + 30
    while time.time() < deadline:
        if want in lines_of(logcat()):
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


def run(apk, out):
    adb("install", "-r", apk)
    adb("shell", "cmd", "uimode", "night", "no")
    adb("logcat", "-c")
    failures = []
    adb("shell", "am", "start", "-W", "-n", f"{PACKAGE}/{ACTIVITY}")
    if not wait_for("window"):
        failures.append("the activity gave no window")
    adb("shell", "cmd", "uimode", "night", "yes")
    if not wait_for("config night"):
        failures.append("the loop got no CONFIGURATION event with the night mode")
    trim = subprocess.run(["adb", "shell", "am", "send-trim-memory", PACKAGE, "RUNNING_MODERATE"], capture_output=True, text=True)
    if trim.returncode != 0 or "Exception" in trim.stdout + trim.stderr:
        failures.append(f"am send-trim-memory: {trim.stdout}{trim.stderr}")
    if not wait_for("memory 5"):
        failures.append("the loop got no MEMORY event with the level 5")
    adb("shell", "input", "keyevent", "3")
    if not wait_for("memory 20"):
        failures.append("the loop got no MEMORY event with the level 20 after the home key")
    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    lines = lines_of(log)
    want = ["loop day", "window", "config night", "memory 5", "memory 20"]
    if not ordered(lines, want):
        failures.append(f"the lines of the app are {lines}, want {want} in that order")
    loops = len([line for line in lines if line.startswith("loop ")])
    if loops != 1:
        failures.append(f"the app started {loops} loops, want 1: Android must keep the activity at the change")
    failures += ["logcat: " + line for line in log.splitlines() if CRASH.search(line)]
    return failures


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    try:
        failures = run(apk, out)
    finally:
        subprocess.run(["adb", "shell", "cmd", "uimode", "night", "no"], check=False)
        subprocess.run(["adb", "shell", "am", "force-stop", PACKAGE], check=False)
    for f in failures:
        print("FAIL " + f, flush=True)
    if failures:
        sys.exit(1)
    print("ok", flush=True)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
