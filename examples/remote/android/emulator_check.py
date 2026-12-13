#!/usr/bin/env python3
"""Drives the remote desktop client APK on a running Android device or
emulator, against a host process on this computer.

Usage: emulator_check.py APK HOST OUT_DIR

HOST is the program of examples/remote/remote_host.fern, built for this
computer. The emulator reaches the 127.0.0.1 of this computer at 10.0.2.2.

The check starts the host for two sessions and starts the app with an
invite: the address, the port, the public key and the pairing secret of
the host. It requires the
session line of the app with the public key of the host, the line that
says the app kept the host, the stream line, and 30 pictures. It requires the picture of the capture source on the
screen: a column of grey that gets lighter from top to bottom, and the
white bar. It taps the middle of the picture and presses the key A. Then
the back key closes the app. The check starts the app again with no
extras. It requires a session with the kept host and 30 pictures, and the
back key closes the app again. The check requires that the host recorded
one pairing, two sessions, the press and the release of the primary button
near the middle of its display, and the key, and that the host stopped. It
fails on a crash in logcat.
OUT_DIR gets the frames, logcat and the output of the host.
"""

from pathlib import Path
import re
import shlex
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, crashes, fail, failures, finish, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.remote"
HOST_KEY = "02" * 32
SECRET = "ab" * 32
# The bar and the grey column each cover some hundreds of rows on a screen.
MIN_ROWS = 100
MIN_GREYS = 50
# A position is from 0 to 65535. A tap in the middle of the screen is in
# this range on each axis.
MIDDLE = (20000, 45000)


def line(host, name):
    """The value of the next line of the host, which starts with `name`."""
    text = host.stdout.readline().strip()
    if not text.startswith(name + " "):
        fail(f"the host printed {text!r}, not a {name} line")
        return ""
    return text[len(name) + 1:]


def rising(levels):
    """The length of the longest run of `levels` in which each level is
    above the level before it."""
    best = run = 0
    last = -1
    for level in levels:
        run = run + 1 if level > last else 1
        last = level
        best = max(best, run)
    return best


def picture(out, name):
    """The size of the screen, the rows of white in the column with the
    most of them, and the longest run of grey levels that get lighter from
    top to bottom in one column."""
    width, height, pixels = screen(out, name)
    bar = 0
    greys = 0
    for x in range(width):
        white = 0
        column = []
        for y in range(height):
            at = (y * width + x) * 4
            r, g, b = pixels[at], pixels[at + 1], pixels[at + 2]
            if (r, g, b) == (255, 255, 255):
                white += 1
            elif r == g == b and 8 < r < 248 and (not column or column[-1] != r):
                column.append(r)
        bar = max(bar, white)
        greys = max(greys, rising(column))
    print(f"{name}: {width}x{height}, bar {bar} rows, {greys} grey levels that rise", flush=True)
    return width, height, bar, greys


def check_input(log):
    """Records a failure when the log of the host does not have the tap
    near the middle of its display and the key A."""
    press = re.search(r"pointer 2 button 0 at (\d+) (\d+)", log)
    if not press:
        fail("the host did not get the press of the primary button")
    elif not all(MIDDLE[0] <= int(v) <= MIDDLE[1] for v in press.groups()):
        fail(f"the host got the press at {press.group(1)} {press.group(2)}, not near the middle")
    if "pointer 3 button 0 at " not in log:
        fail("the host did not get the release of the primary button")
    if "key 458756 down" not in log or "key 458756 up" not in log:
        fail("the host did not get the key A")


def watch(public):
    """Records a failure when the app does not open a session with the host
    that has the key `public`, or does not show 30 pictures."""
    if not wait_for(r"remote: window \d+x\d+"):
        fail("no window line from the app in logcat")
    m = wait_for(r"remote: session with host ([0-9a-f]{64})")
    if not m:
        fail("the app did not open a session")
    elif m.group(1) != public:
        fail("the app has a different host key from the key of the host")
    if not wait_for(r"remote: stream 320x200"):
        fail("the app did not get the stream of the host")
    if not wait_for(r"remote: picture \d+ shown (3\d|[4-9]\d|\d{3,}) at", timeout=60):
        fail("the app did not show 30 pictures")


def close():
    """Closes the app with the back key."""
    adb("shell", "input", "keyevent", "4")
    if not wait_for(r"remote: destroyed after \d+ pictures"):
        fail("the back key did not close the app")


def main(apk, host_bin, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    first = ""
    host = subprocess.Popen([host_bin, "127.0.0.1", "0", HOST_KEY, SECRET, "2"], stdout=subprocess.PIPE, text=True)
    try:
        port = line(host, "listening")
        public = line(host, "key")
        adb("install", "-r", apk)
        adb("logcat", "-c")
        invite = f"fern-remote:1?host=10.0.2.2&port={port}&key={public}&secret={SECRET}"
        # The shell of the device reads the command, so the text has quotes.
        adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity",
            "-e", "invite", shlex.quote(invite))

        watch(public)
        if not wait_for(r"remote: kept the host"):
            fail("the app did not keep the host")

        width, height, bar, greys = picture(out, "picture")
        if bar < MIN_ROWS:
            fail("the white bar of the picture is not on the screen")
        if greys < MIN_GREYS:
            fail("the grey of the picture does not get lighter from top to bottom")

        adb("shell", "input", "tap", str(width // 2), str(height // 2))
        adb("shell", "input", "keyevent", "KEYCODE_A")
        time.sleep(2)

        close()
        first = logcat()
        adb("logcat", "-c")

        adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")
        if not wait_for(r"remote: the kept host"):
            fail("the app did not start a session with the kept host")
        watch(public)
        close()
        try:
            rest, _ = host.communicate(timeout=20)
        except subprocess.TimeoutExpired:
            fail("the host did not stop after the two sessions")
            host.kill()
            rest, _ = host.communicate()
        Path(out, "host.txt").write_text(rest)
        if rest.count("paired ") != 1 or rest.count("ended ") != 2:
            fail("the host did not record one pairing and two sessions")
        elif host.returncode != 0:
            fail(f"the host stopped with status {host.returncode}")
        check_input(rest)
    finally:
        if host.poll() is None:
            host.kill()

    log = first + logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for found in crashes(log):
        fail("logcat: " + found)
    if failures:
        print(f"{len(failures)} failures", flush=True)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    main(*sys.argv[1:])
