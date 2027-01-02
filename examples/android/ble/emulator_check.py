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
and requires the summary and the end of the service. It saves the CSV file
of the session, and requires the file with its header in the downloads of
the emulator. It opens the page of the simulator and turns the sensor on,
and requires the call that opens the GATT server. When the server opens,
the app must give it the first service and must shut it: after the switch
goes off, or after Android refuses a service or the advertisement. Then it
presses the back key, and requires the line of the app with the
rows of the session. It fails on a crash in logcat. OUT_DIR gets the
frames, the trees and logcat.
"""

from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, button_of, buttons, crashes, dump, fail, failures, finish, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.ble"

FOLDER = "/sdcard/Download/Sensors"

# The primary color of the light theme, which fills a button.
PRIMARY = (0x67, 0x50, 0xA4)


def saved_csv(out):
    """Saves the CSV file of the last session, and requires it in FOLDER."""
    if not tap(out, "summary", "Save the CSV file"):
        return
    m = wait_for(r"ble: save (sensors-[0-9-]+\.csv) (true|false)")
    if not m or m.group(2) != "true":
        fail("the app did not save the CSV file")
        return
    screen(out, "saved")
    names = adb("shell", "ls", FOLDER, check=False)
    if not re.search(re.escape(m.group(1)), names):
        fail(f"{FOLDER} does not have {m.group(1)}: {names!r}")
        return
    text = adb("shell", "cat", f"{FOLDER}/{m.group(1)}", check=False)
    if not text.startswith("time,elapsed_s,heart_rate_bpm,"):
        fail(f"the CSV file does not start with its header: {text[:80]!r}")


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


def find_below(out, step, label):
    """The middle of the node `label`, after the list of the screen moves up
    until the node is above the bottom edge or the list is at its end. None
    when no move shows it."""
    size = re.search(r"(\d+)x(\d+)", adb("shell", "wm", "size"))
    width, height = int(size.group(1)), int(size.group(2))
    before = None
    for _ in range(8):
        point = point_of(out, step, label, timeout=3)
        # A node that a move does not change is at the end of the list.
        if point and (point[1] < height * 0.85 or point == before):
            return point
        before = point
        x = str(width // 2)
        adb("shell", "input", "swipe", x, str(height * 2 // 3), x, str(height // 3), "600")
        time.sleep(1.5)
    return None


def simulated(out):
    """Turns the sensor of the simulator page on and off."""
    point = find_below(out, "home-end", "Open the simulator")
    if not point:
        screen(out, "home-end")
        fail("the home screen does not show the way to the simulator")
        return
    adb("shell", "input", "tap", str(point[0]), str(point[1]))
    time.sleep(0.5)
    if not tap(out, "simulator", "Heart rate sensor, off"):
        return
    m = wait_for(r"ble: server open (true|false)")
    if not m:
        fail("the switch of the simulator did not ask for the GATT server")
    screen(out, "simulator")
    if m and m.group(1) == "true":
        if not wait_for(r"ble: server add 180d (true|false)"):
            fail("the app did not give the Heart Rate service to the GATT server")
        # With Bluetooth off, Android can refuse a service or the
        # advertisement. The app then shuts the server, and the switch
        # goes off.
        time.sleep(3)
        point = point_of(out, "simulator-on", "Heart rate sensor, on", timeout=3)
        if point:
            adb("shell", "input", "tap", str(point[0]), str(point[1]))
        if not wait_for(r"ble: server shut true"):
            fail("the app did not shut the GATT server")
    adb("shell", "input", "keyevent", "4")
    if not point_of(out, "home-again", "Sensor logger"):
        fail("the back key did not close the page of the simulator")


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", "-g", apk)
    adb("shell", "rm", "-rf", FOLDER)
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
        # The clock of the session changes each second. The one filled
        # button of this screen ends the session.
        width, _, pixels = screen(out, "recording")
        end = button_of(width, pixels, PRIMARY)
        if not end:
            fail("recording: the screen does not show the button that ends the session")
        else:
            adb("shell", "input", "tap", str(end[0]), str(end[1]))
            if not wait_for(r"ble: service false"):
                fail("the end of the session did not stop its foreground service")
            if not point_of(out, "summary", "Last session"):
                fail("the summary of the session does not show")
            screen(out, "summary")
            rows = 3
            saved_csv(out)

    simulated(out)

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
