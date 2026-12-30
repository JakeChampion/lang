#!/usr/bin/env python3
"""Drives the terminal APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and starts its NativeActivity.
The check types commands with key events. Each command makes the shell of
the app write a line to logcat with the tag "fern". The check requires
that the shell runs a command, that the shell has the environment of the
app, that Ctrl and C stop a command, and that the screen has the text. It
then ends the shell, and requires the exit status in the line that the app
writes when the activity ends. It fails on a crash in logcat. OUT_DIR gets
the frames and logcat.
"""

from pathlib import Path
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, count, crashes, fail, finish, logcat, read_until, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.terminal"
# The background and the text colour of view.fern.
BACKGROUND = (16, 16, 16)
TEXT = (208, 208, 208)
ENTER = "66"
CTRL_LEFT = "113"
KEY_C = "31"


def typed(line):
    """Types `line` and the Enter key. The shell of adb does not change the
    text, and `input` reads %s as a space."""
    adb("shell", "input text '" + line.replace(" ", "%s") + "'")
    adb("shell", "input", "keyevent", ENTER)


def frame(out, name):
    """The share of the screen in the background colour, and the count of
    the pixels in the text colour, in one screen frame."""
    width, height, pixels = screen(out, name)
    part = count(pixels, BACKGROUND) / (width * height)
    text = count(pixels, TEXT)
    print(f"{name}: {width}x{height}, background {part:.3f}, text {text} pixels", flush=True)
    return part, text


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")
    if not wait_for(r"terminal: the shell runs", timeout=60):
        fail("the app did not start the shell")
    part, empty = read_until(lambda: frame(out, "start"), lambda got: got[0] >= 0.5 and got[1] > 0)
    if part < 0.5:
        fail(f"the background covers {part:.3f} of the screen, want 0.5 or more")
    if empty == 0:
        fail("the screen has no cursor")

    typed("log -t fern typed-ok")
    if not wait_for(r"typed-ok", timeout=30):
        fail("the shell did not run the command that the check typed")
    _, text = frame(out, "typed")
    if text <= empty:
        fail(f"the screen has {text} pixels of text after a command and {empty} before, want more")

    typed("log -t fern term-$TERM-${HOME:+home}")
    if not wait_for(r"term-xterm-256color-home", timeout=30):
        fail("the shell does not have the environment of the app")

    typed("sleep 30")
    # The shell must start the command before the keys come.
    time.sleep(2)
    adb("shell", "input", "keycombination", CTRL_LEFT, KEY_C)
    typed("log -t fern rc-$?")
    if not wait_for(r"rc-130", timeout=20):
        fail("Ctrl and C did not stop the command")

    typed("exit 3")
    # The app asks for the status of the shell after the end of its output.
    time.sleep(3)
    frame(out, "ended")
    adb("shell", "input", "keyevent", ENTER)
    if not wait_for(r"terminal: destroyed, status 3", timeout=30):
        fail("the app did not end with the exit status of the shell")

    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in crashes(log):
        fail("logcat: " + line)
    adb("shell", "am", "force-stop", PACKAGE, check=False)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
