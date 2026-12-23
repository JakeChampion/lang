#!/usr/bin/env python3
"""Drives the Bluetooth LE logger APK on a running Android emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, with its permissions, and starts
its NativeActivity. It requires the line of the app in logcat that tells
that the radio opened and that the app has the permissions. It opens the
scan screen and requires a scan call, then goes back and requires the call
that stops the scan. An emulator can have Bluetooth off, so a scan that
Android refuses is not a failure. It starts a session, and requires the
foreground service of the session. It ends the session after some seconds,
and requires the summary and the end of the service. Then it presses the
back key, and requires the line of the app with the rows of the session. It fails on a
crash in logcat. OUT_DIR gets the frames, the trees and logcat.
"""

from pathlib import Path
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, buttons, crashes, dump, fail, failures, finish, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.ble"


def point_of(out, step, label, timeout=20):
    """The middle of the node with the name `label`, or None."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        for name, x, y in buttons(dump(out, step)):
            if name == label:
                return x, y
        time.sleep(1)
    return None


def tap(out, step, label):
    """Taps the node `label`. False when the screen does not show it."""
    point = point_of(out, step, label)
    if not point:
        screen(out, step)
        fail(f"{step}: the screen does not show {label!r}")
        return False
    adb("shell", "input", "tap", str(point[0]), str(point[1]))
    time.sleep(0.5)
    return True


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", "-g", apk)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")

    if not wait_for(r"ble: started radio true allowed true"):
        fail("the app did not open the radio with its permissions")

    if tap(out, "home", "Add a sensor"):
        if not wait_for(r"ble: scan true (true|false)"):
            fail("the scan screen did not ask for a scan")
        screen(out, "scan")
        adb("shell", "input", "keyevent", "4")
        if not wait_for(r"ble: scan false true"):
            fail("the back key did not stop the scan")

    rows = 0
    if tap(out, "session", "Start a session"):
        if not wait_for(r"ble: service true"):
            fail("the session did not start its foreground service")
        time.sleep(4)
        screen(out, "recording")
        if tap(out, "recording", "End the session"):
            if not wait_for(r"ble: service false"):
                fail("the end of the session did not stop its foreground service")
            if not point_of(out, "summary", "Last session"):
                fail("the summary of the session does not show")
            screen(out, "summary")
            rows = 3

    adb("shell", "input", "keyevent", "4")
    m = wait_for(r"ble: closed with 0 sensors and (\d+) rows")
    if not m:
        fail("the back key did not close the app")
    elif int(m.group(1)) < rows:
        fail(f"the session has {m.group(1)} rows, and at least {rows} are necessary")

    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in crashes(log):
        fail("logcat: " + line)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
