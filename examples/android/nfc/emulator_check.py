#!/usr/bin/env python3
"""Drives the loyalty card APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and starts its NativeActivity.
It requires the line of the start in logcat, which tells whether the phone
has an NFC adapter. It selects the reader tab and requires the switch of
that tab. It sets the switch to on. It selects the write tab and requires
the switch that makes a tag read-only. It selects the passport tab and
requires the field of the document number. It goes back to the card tab.
Then it presses the back key, and requires that the app closes. It fails on a
crash in logcat, and on a class that ART cannot use. OUT_DIR gets the
frames, the trees of the screen and logcat.

An emulator has no tag and no reader, so the check exchanges no data.
"""

from pathlib import Path
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, buttons, class_errors, crashes, dump, fail, failures, finish, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.nfc"
ACTIVITY = PACKAGE + "/android.app.NativeActivity"
SWITCH = "Add 10 points to a card, "
READ_ONLY = "Make the tag read-only, "


def place(out, step, start):
    """The middle of the first node of the screen whose name starts with
    `start`, or None. It waits up to 30 seconds for the node."""
    deadline = time.time() + 30
    while time.time() < deadline:
        for name, x, y in buttons(dump(out, step)):
            if name.startswith(start):
                return x, y
        time.sleep(1)
    return None


def tap(out, step, start):
    """Taps the node whose name starts with `start`. It gives False when
    the node is not on the screen."""
    at = place(out, step, start)
    if not at:
        return False
    adb("shell", "input", "tap", str(at[0]), str(at[1]))
    return True


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", "-g", apk)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", ACTIVITY)

    m = wait_for(r"nfc: started with (\d+) points, adapter (true|false)")
    if not m:
        fail("the app did not start")
    else:
        print(f"start: {m.group(1)} points, adapter {m.group(2)}", flush=True)
    if not place(out, "card", "Card, tab 1 of 4, selected"):
        fail("the card tab is not on the screen")
    screen(out, "card")

    if not tap(out, "tabs", "Reader, tab 2 of 4"):
        fail("the reader tab is not on the screen")
    elif not place(out, "reader", "Reader, tab 2 of 4, selected"):
        fail("a tap on the reader tab did not select it")
    if not tap(out, "switch", SWITCH + "off"):
        fail("the switch of the reader is not on the screen")
    elif not place(out, "switch-on", SWITCH + "on"):
        fail("a tap on the switch did not set it to on")
    screen(out, "reader")

    if not tap(out, "tabs-write", "Write, tab 3 of 4"):
        fail("the write tab is not on the screen")
    elif not place(out, "write", "Write, tab 3 of 4, selected"):
        fail("a tap on the write tab did not select it")
    if not tap(out, "read-only", READ_ONLY + "off"):
        fail("the switch of the writer is not on the screen")
    elif not place(out, "read-only-on", READ_ONLY + "on"):
        fail("a tap on the switch of the writer did not set it to on")
    screen(out, "write")

    if not tap(out, "tabs-passport", "Passport, tab 4 of 4"):
        fail("the passport tab is not on the screen")
    elif not place(out, "passport", "Passport, tab 4 of 4, selected"):
        fail("a tap on the passport tab did not select it")
    if not place(out, "passport-field", "Document number"):
        fail("the field of the document number is not on the screen")
    screen(out, "passport")

    if not tap(out, "tabs-back", "Card, tab 1 of 4"):
        fail("the card tab is not on the screen of the passport tab")
    elif not place(out, "card-back", "Card, tab 1 of 4, selected"):
        fail("a tap on the card tab did not select it")

    adb("shell", "input", "keyevent", "4")
    if not wait_for(r"nfc: closed with \d+ points"):
        fail("the back key did not close the app")

    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in crashes(log):
        fail("logcat: " + line)
    for line in class_errors(PACKAGE):
        fail("class: " + line)

    if failures:
        print(f"{len(failures)} failures", flush=True)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
