#!/usr/bin/env python3
"""Runs the input test APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

The check starts the app and waits for its window and its focus. It then
sends a tap of a finger, a tap of a pen, a tap of a mouse, a button of a
gamepad and a key of a keyboard with `adb shell input`. The app must write
a line for each one with the source that Android gave the event. The back
key ends the activity. The check fails on a crash. OUT_DIR gets logcat.
"""

from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402
from emulator import adb, fail  # noqa: E402

PACKAGE = "dev.fern.inputtest"
TOUCHSCREEN = 4098
MOUSE = 8194
STYLUS = 16386
KEYBOARD = 257
GAMEPAD = 1025
BUTTON_A = 96
SPACE = 62


def touches(log):
    """The source of each touch line of the app, in order."""
    return [int(m.group(1)) for m in re.finditer(r"input: touch (-?\d+) ", log)]


def keys(log):
    """The key code and the source of each key line of the app, in order."""
    return [(int(m.group(1)), int(m.group(2))) for m in re.finditer(r"input: key (-?\d+) (-?\d+) ", log)]


def has_class(source, want):
    return source & want == want


def wait_touches(count, timeout=20):
    """True when the app wrote `count` touch lines or more within `timeout`
    seconds."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        if len(touches(emulator.logcat())) >= count:
            return True
        time.sleep(0.5)
    return False


def tap(source, want, name):
    """Sends a tap from `source`, and requires a touch line whose source
    has each bit of `want`."""
    before = len(touches(emulator.logcat()))
    adb("shell", "input", source, "tap", "160", "320")
    if not wait_touches(before + 1):
        fail(f"{name}: the app got no touch")
        return
    got = touches(emulator.logcat())[before]
    if not has_class(got, want):
        fail(f"{name}: the source of the touch is {got}, want each bit of {want}")


def key(source, code, want, name):
    """Sends the key `code` from `source`, and requires a key line with
    that code whose source has each bit of `want`."""
    adb("shell", "input", source, "keyevent", str(code))
    if not emulator.wait_for(r"input: key %d " % code, 20):
        fail(f"{name}: the app got no key {code}")
        return
    got = [s for c, s in keys(emulator.logcat()) if c == code][0]
    if not has_class(got, want):
        fail(f"{name}: the source of the key is {got}, want each bit of {want}")


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")
    if not emulator.wait_for(r"input: window"):
        fail("the activity gave no window")
    if not emulator.wait_for(r"input: focus true"):
        fail("the window got no focus")
    tap("touchscreen", TOUCHSCREEN, "finger")
    tap("stylus", STYLUS, "pen")
    tap("mouse", MOUSE, "mouse")
    key("gamepad", BUTTON_A, GAMEPAD, "gamepad")
    key("keyboard", SPACE, KEYBOARD, "keyboard")
    adb("shell", "input", "keyevent", "4")
    if not emulator.wait_for(r"input: destroy"):
        fail("the back key did not end the activity")
    log = emulator.logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    print("\n".join(line for line in log.splitlines() if "input: " in line), flush=True)
    for line in emulator.crashes(log):
        fail("logcat: " + line)
    adb("shell", "am", "force-stop", PACKAGE, check=False)
    emulator.finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
