#!/usr/bin/env python3
"""Drives the synthesizer APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and starts its NativeActivity.
It requires that the phone opens the audio stream and starts it. It holds a
key of the keyboard for three seconds, and requires that the engine has a
voice in that time: the audio thread of the phone took the note from the
ring of events. It requires that the voice ends after the finger lifts. It
changes the sound, and it requires that the stream stops when the app
leaves the screen. Then it presses the back key, and requires that the
engine lost no event. It fails on a crash in logcat. OUT_DIR gets the
frames, the trees of the screen and logcat.
"""

from pathlib import Path
import subprocess
import sys
import threading
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, buttons, crashes, dump, fail, failures, finish, lines, logcat, screen, wait_for, wait_more  # noqa: E402

PACKAGE = "dev.fern.synth"
ACTIVITY = PACKAGE + "/android.app.NativeActivity"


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


def hold(x, y, ms):
    """A finger stays at x and y for `ms` milliseconds."""
    adb("shell", "input", "swipe", str(x), str(y), str(x), str(y), str(ms), check=False)


def played(out):
    """Holds a key and requires a voice while the finger is down."""
    at = place(out, "keyboard", "Keyboard from ")
    if not at:
        fail("the keyboard is not on the screen")
        return
    # The engine tells the count of its voices one time each second.
    finger = threading.Thread(target=hold, args=(at[0], at[1], 3000))
    finger.start()
    sounded = wait_for(r"synth: voices 1\b", 20)
    screen(out, "key-down")
    finger.join()
    if not sounded:
        fail("the engine had no voice while a finger held a key")
        return
    # The plain saw has a short release.
    if not wait_for(r"synth: voices 0\b", 20):
        fail("the voice did not end after the finger lifted")


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", ACTIVITY)

    m = wait_for(r"synth: stream (\d+) Hz, burst (\d+), buffer (\d+)")
    if not m:
        fail("the app did not open a stream")
    elif int(m.group(1)) < 8000 or int(m.group(2)) < 1 or int(m.group(3)) < int(m.group(2)):
        fail(f"the stream has the rate {m.group(1)}, the burst {m.group(2)} and the buffer {m.group(3)}")
    else:
        print(f"stream: {m.group(1)} Hz, burst {m.group(2)}, buffer {m.group(3)}", flush=True)
    if not wait_for(r"synth: play true"):
        fail("the stream did not start")
    screen(out, "start")

    played(out)

    at = place(out, "sounds", "Wide pad")
    if not at:
        fail("the tab of the second sound is not on the screen")
    else:
        adb("shell", "input", "tap", str(at[0]), str(at[1]))
        if not place(out, "pad", "Wide pad, tab 2 of 5, selected"):
            fail("a tap on a tab did not change the sound")

    # The app leaves the screen: the stream stops. It comes back: the
    # stream starts again.
    starts = len(lines(r"synth: play true"))
    adb("shell", "input", "keyevent", "3")
    if not wait_for(r"synth: stop"):
        fail("the stream did not stop when the app left the screen")
    adb("shell", "am", "start", "-W", "-n", ACTIVITY)
    if not wait_more(r"synth: play true", starts):
        fail("the stream did not start again when the app came back")
    screen(out, "back")

    adb("shell", "input", "keyevent", "4")
    m = wait_for(r"synth: closed, (\d+) events lost")
    if not m:
        fail("the back key did not close the app")
    elif m.group(1) != "0":
        fail(f"the engine lost {m.group(1)} events")

    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in crashes(log):
        fail("logcat: " + line)

    if failures:
        print(f"{len(failures)} failures", flush=True)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
