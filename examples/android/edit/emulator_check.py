#!/usr/bin/env python3
"""Drives the editor APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and opens hello.fern of the
first start. It types a line with an error, and requires the message of the
language server. It corrects the line and runs the program, and requires the
output of the program on the screen. The build and the program must run on
the device, and the program must not need the interpreter. Then it runs
taps.fern: the editor must build the APK, Android must install it, and the
app must open and count a tap. It fails on a crash in logcat. OUT_DIR gets the frames, the trees and logcat.
"""

from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, buttons, crashes, dump, fail, failures, finish, installer_point, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.edit"
# The package of samples/taps.fern.
MADE = "dev.fern.taps"
DELETE = "67"
ENTER = "66"


def find(out, step, wanted, timeout=60):
    """The name and the middle of the first node whose name `wanted` takes,
    or None."""
    deadline = time.monotonic() + timeout
    while True:
        found = buttons(dump(out, step))
        for name, x, y in found:
            if wanted(name):
                return name, x, y
        if time.monotonic() >= deadline:
            fail(f"{step}: not on the screen; it has " + " / ".join(name for name, _, _ in found))
            return None
        time.sleep(1)


def tap(x, y):
    adb("shell", "input", "tap", str(x), str(y))


def press(out, step, wanted, timeout=60):
    target = find(out, step, wanted, timeout)
    if target:
        tap(target[1], target[2])
    return target


def typed(text):
    """Types `text`. The single quotes keep it from the shell of adb, and
    `input` reads %s as a space."""
    adb("shell", "input text '" + text.replace(" ", "%s") + "'")


def edited(out):
    """Types a line with an error after the line of `print`, reads its
    message, and corrects it."""
    row = find(out, "open", lambda name: name.startswith("2:") and "print" in name)
    if not row:
        return
    width, _, _ = screen(out, "open")
    tap(width - 20, row[2])
    time.sleep(2)
    adb("shell", "input", "keyevent", ENTER)
    typed("print(nope);")
    if not find(out, "error", lambda name: "cannot find" in name and "nope" in name, 120):
        return
    screen(out, "error")
    for _ in "nope);":
        adb("shell", "input", "keyevent", DELETE)
    typed('"again");')
    if not find(out, "fixed", lambda name: name.startswith("3:") and name.endswith('print("again");')):
        return
    # The editor saves the file and checks it after the last key.
    time.sleep(3)
    for name, _, _ in buttons(dump(out, "clean")):
        if "cannot find" in name:
            fail("the message stays after the correction: " + name)


def ran(out):
    press(out, "run", lambda name: name == "Run")
    if not wait_for(r"edit: the program runs, interpreted false", timeout=120):
        fail("the program did not start, or only the interpreter can run it")
    if not wait_for(r"edit: the program runs[\s\S]*edit: ended 0\b", timeout=60):
        fail("the program did not end with the status 0")
    for line in ("Hello, world!", "again", "The program ended with the status 0."):
        find(out, "ran", lambda name, line=line: name == line, 20)
    screen(out, "ran")


def made(out):
    """Runs the sample app, accepts the question of Android, and taps the
    button of the new app."""
    # The keyboard, the console and the file close before the list shows.
    for _ in range(4):
        if any(name == "taps.fern" for name, _, _ in buttons(dump(out, "app-files"))):
            break
        adb("shell", "input", "keyevent", "BACK")
        time.sleep(2)
    if not press(out, "app-files", lambda name: name == "taps.fern", 5):
        return
    press(out, "app-run", lambda name: name == "Run")
    opened = rf"edit: the app {MADE} starts"
    deadline = time.monotonic() + 420
    while time.monotonic() < deadline and not re.search(opened, logcat()):
        point = installer_point(dump(out, "app-install"), PACKAGE)
        if point:
            tap(*point)
        time.sleep(2)
    screen(out, "app-made")
    if not re.search(opened + " true", logcat()):
        fail("the editor did not open the app that it made")
        return
    press(out, "app-open", lambda name: name == "Tap")
    find(out, "app-tapped", lambda name: name == "1", 20)
    screen(out, "app-tapped")


def faults(log):
    """The crashes of `log`. The compiler runs on the phone, and its note
    about a new key for the apps of the editor is not a crash."""
    note = f"fern: wrote a new signing key to /data/user/0/{PACKAGE}/files/sign.pem; sign each update of the app with it"
    return [line for line in crashes(log) if not line.endswith(": " + note)]


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("shell", "appops", "set", PACKAGE, "REQUEST_INSTALL_PACKAGES", "allow")
    adb("uninstall", MADE, check=False)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")
    if press(out, "files", lambda name: name == "hello.fern"):
        edited(out)
        if not failures:
            ran(out)
        if not failures:
            made(out)
    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in faults(log):
        fail("logcat: " + line)
    adb("shell", "am", "force-stop", PACKAGE, check=False)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
