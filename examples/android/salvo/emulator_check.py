#!/usr/bin/env python3
"""Drives the Fern Salvo APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and starts its NativeActivity.
The app draws its own pixels, so the check reads the log lines of the app
and the colors of the screen. It requires a window in landscape, a title
with many colors, the button that sets the sound off and on, a tap that
starts a game, a foe that goes down while a finger moves the ship up and
down, the pause of the back key, which makes the picture darker, a tap that
resumes the game, the title after a second back key, and a back key that
closes the app. It fails on a crash in logcat. OUT_DIR gets the frames and
logcat.
"""

from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, crashes, fail, failures, finish, lines, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.salvo"
# The title has the colors of its sky, its planet and its name.
MIN_COLORS = 20


def frame(out, name):
    """The count of the colors in one screen frame, and the mean light of
    its pixels."""
    width, height, pixels = screen(out, name)
    points = [tuple(pixels[at : at + 3]) for at in range(0, len(pixels), 4 * 7)]
    colors = len(set(points))
    light = sum(map(sum, points)) / (3 * len(points))
    print(f"{name}: {width}x{height}, {colors} colors, light {light:.1f}", flush=True)
    return colors, light


def tap(x, y):
    adb("shell", "input", "tap", str(x), str(y))


def back():
    adb("shell", "input", "keyevent", "4")


def landscape(timeout=30):
    """The size of the window of the app after it turned to landscape."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        for w, h in reversed(lines(r"salvo: window (\d+)x(\d+)")):
            if int(w) > int(h):
                return int(w), int(h)
        time.sleep(1)
    return None


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("shell", "pm", "clear", PACKAGE)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")

    size = landscape()
    if not size:
        fail("no window in landscape in the log of the app")
        size = sorted(map(int, re.findall(r"\d+", adb("shell", "wm", "size"))[-2:]), reverse=True)
    width, height = size
    time.sleep(2)
    colors, _ = frame(out, "1-title")
    if colors < MIN_COLORS:
        fail(f"the title has {colors} colors, not {MIN_COLORS} or more")

    # The button of the sound is 120 dp by 34 dp, 16 dp from the right side
    # and 14 dp from the top. 1 dp is 1/400 of the short side.
    dp = min(width, height) / 400
    x, y = int(width - 76 * dp), int(31 * dp)
    tap(x, y)
    if not wait_for(r"salvo: sound off"):
        fail("a tap on the button of the sound did not set the sound off")
    tap(x, y)
    if not wait_for(r"salvo: sound on"):
        fail("a second tap on the button of the sound did not set the sound on")

    tap(width // 2, height // 2)
    if not wait_for(r"salvo: play"):
        fail("a tap on the title did not start a game")
    time.sleep(1)
    _, light = frame(out, "2-start")

    # The ship shoots without a button. A finger moves it up and down until
    # a shot downs a foe.
    x = str(width // 4)
    top = str(height * 2 // 5)
    low = str(height * 3 // 5)
    deadline = time.time() + 60
    while time.time() < deadline and not wait_for(r"salvo: kills \d+", timeout=1):
        adb("shell", "input", "swipe", x, low, x, top, "700")
        adb("shell", "input", "swipe", x, top, x, low, "700")
    if not wait_for(r"salvo: kills \d+", timeout=1):
        fail("no foe went down while a finger moved the ship")
    frame(out, "3-play")

    back()
    if not wait_for(r"salvo: paused"):
        fail("the back key did not pause the game")
    time.sleep(1)
    _, dark = frame(out, "4-paused")
    if dark > light * 0.8:
        fail(f"the pause has the light {dark:.1f}, and the game {light:.1f}")
    tap(width // 2, height // 2)
    if not wait_for(r"salvo: resumed"):
        fail("a tap did not resume the game")

    back()
    time.sleep(1)
    back()
    if not wait_for(r"salvo: over, score (\d+)"):
        fail("the back key on the pause did not end the game")
    if not wait_for(r"salvo: title"):
        fail("the back key on the pause did not show the title")
    time.sleep(1)
    frame(out, "5-title")

    back()
    if not wait_for(r"salvo: destroyed"):
        fail("the back key on the title did not close the app")

    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in crashes(log):
        fail("logcat: " + line)

    if failures:
        print(f"{len(failures)} check(s) failed", flush=True)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
