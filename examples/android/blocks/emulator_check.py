#!/usr/bin/env python3
"""Drives the Fern Blocks APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and starts its NativeActivity.
The app draws its own pixels, so the check reads the log lines of the app
and the colours of the screen. It requires the title with its PLAY button,
the page of the settings with a SOUND row that sets the sound off and on,
a tap that starts a game with the well, a tap that turns the piece, a
finger that moves down and puts the piece at rest, the pause of the back
key with its card, a tap that resumes the game, the title after a second
back key with the score in the table, and a back key that closes the app.
It fails on a crash in logcat. OUT_DIR gets the frames and logcat.
"""

from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, count, crashes, fail, failures, finish, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.blocks"
# The colour of the PLAY button and of the piece, and the colour of the
# card of the pause.
INK = (255, 255, 255)
SURFACE = (26, 26, 26)
# The PLAY button covers more than MIN_INK_PART of the screen, and the card
# of the pause more than MIN_CARD_PART.
MIN_INK_PART = 0.01
MIN_CARD_PART = 0.05


def frame(out, name):
    """The share of the screen in the ink colour and in the surface colour,
    in one screen frame."""
    width, height, pixels = screen(out, name)
    ink = count(pixels, INK) / (width * height)
    surface = count(pixels, SURFACE) / (width * height)
    print(f"{name}: {width}x{height}, ink {ink:.3f}, surface {surface:.3f}", flush=True)
    return ink, surface


def tap(x, y):
    adb("shell", "input", "tap", str(x), str(y))


def back():
    adb("shell", "input", "keyevent", "4")


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("shell", "pm", "clear", PACKAGE)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")

    m = wait_for(r"blocks: window (\d+)x(\d+)")
    if not m:
        fail("no window line from the app in logcat")
        width, height = map(int, re.findall(r"\d+", adb("shell", "wm", "size"))[-2:])
    else:
        width, height = int(m.group(1)), int(m.group(2))
    time.sleep(2)
    ink, _ = frame(out, "1-title")
    if ink < MIN_INK_PART:
        fail(f"the title has ink on {ink:.3f} of the screen, not {MIN_INK_PART} or more")

    # The SETTINGS button is below the PLAY button, and the SOUND row is
    # at 38% of the height. 1 dp is 1/400 of the short side.
    dp = min(width, height) / 400
    tap(width // 2, int(height - 42 * dp))
    if not wait_for(r"blocks: settings"):
        fail("a tap on the SETTINGS button did not open the settings")
    tap(width // 2, int(height * 0.38 + 32 * dp))
    if not wait_for(r"blocks: sound off"):
        fail("a tap on the SOUND row did not set the sound off")
    time.sleep(1)
    frame(out, "1-settings")
    tap(width // 2, int(height * 0.38 + 32 * dp))
    if not wait_for(r"blocks: sound on"):
        fail("a second tap on the SOUND row did not set the sound on")
    back()
    if not wait_for(r"blocks: settings closed"):
        fail("the back key on the settings did not show the title")

    tap(width // 2, height // 2)
    if not wait_for(r"blocks: play"):
        fail("a tap on the title did not start a game")
    time.sleep(1)
    ink, _ = frame(out, "2-start")
    if ink <= 0:
        fail("the well shows no piece")

    # A piece of 4 equal sides does not turn, so the check taps until a
    # piece turns. Each finger that moves down puts a piece at rest.
    x = str(width // 2)
    pieces = 1
    turned = False
    while pieces < 8 and not turned:
        tap(width // 2, height // 2)
        turned = bool(wait_for(r"blocks: turn", timeout=3))
        pieces += 1
        adb("shell", "input", "swipe", x, str(height // 5), x, str(height * 9 // 10), "600")
        adb("shell", "input", "swipe", x, str(height // 5), x, str(height * 9 // 10), "600")
        if not wait_for(rf"blocks: pieces {pieces}", timeout=30):
            fail(f"a finger that moved down did not bring the piece {pieces}")
            break
    if not turned:
        fail("a tap did not turn a piece")
    frame(out, "3-play")

    back()
    if not wait_for(r"blocks: paused"):
        fail("the back key did not pause the game")
    time.sleep(1)
    _, surface = frame(out, "4-paused")
    if surface < MIN_CARD_PART:
        fail(f"the card of the pause covers {surface:.3f} of the screen, not {MIN_CARD_PART} or more")
    tap(width // 2, height // 2)
    if not wait_for(r"blocks: resumed"):
        fail("a tap did not resume the game")

    back()
    time.sleep(1)
    back()
    m = wait_for(r"blocks: over, score (\d+)")
    if not m:
        fail("the back key on the pause did not end the game")
    if not wait_for(r"blocks: title"):
        fail("the back key on the pause did not show the title")
    time.sleep(1)
    frame(out, "5-title")

    back()
    if not wait_for(r"blocks: destroyed"):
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
