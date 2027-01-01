#!/usr/bin/env python3
"""Drives the Fern 2048 APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and starts its NativeActivity.
The app draws its own pixels, so the check reads the log lines of the app
and the colors of the screen. It requires the title with its PLAY button, a
tap that starts a game, swipes that move the tiles, a board that an
accessibility service reads, an undo, the same score after the app stops and
starts again, a NEW button that asks for a second tap, the title after the
back key, a game on the board of the day, and a back key that closes the app.
It fails on a crash in logcat. OUT_DIR gets the frames and logcat.
"""

from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, count, crashes, dump, fail, failures, finish, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.twenty48"
# The color of the PLAY button, and the color of an empty cell.
INK = (255, 255, 255)
EMPTY = (26, 26, 26)
# The PLAY button covers more than MIN_INK_PART of the screen, and the empty
# cells of a new board more than MIN_EMPTY_PART.
MIN_INK_PART = 0.01
MIN_EMPTY_PART = 0.1


def part(out, name, color):
    """The share of the screen in `color`, in one screen frame."""
    width, height, pixels = screen(out, name)
    share = count(pixels, color) / (width * height)
    print(f"{name}: {width}x{height}, {color} {share:.3f}", flush=True)
    return share


def tap(x, y):
    adb("shell", "input", "tap", str(int(x)), str(int(y)))


def back():
    adb("shell", "input", "keyevent", "4")


def start():
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")


def play_button(width, height):
    """The middle of the PLAY button. This is arcade.button."""
    return width / 2, height - 100 * min(width, height) / 400


def mode_button(width, height, mode):
    """The middle of the button of a mode, from 0. This is ui.mode_button."""
    dp = min(width, height) / 400
    return width / 2 + (mode - 1.5) * 92 * dp, height - 170 * dp


def buttons(width, height):
    """The middles of UNDO and NEW. This is ui.layout with no top inset. A
    top inset moves the buttons down by half of its height at most, and the
    points stay on them."""
    dp = min(width, height) / 400
    y = 12 * dp
    side = min(height - y - 176 * dp, width - 32 * dp)
    row = y + (height - y - side - 176 * dp) / 2 + side + 130 * dp
    left = (width - side) / 2
    return (left + side / 4, row), (left + side * 3 / 4, row)


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("shell", "pm", "clear", PACKAGE)
    adb("logcat", "-c")
    start()

    m = wait_for(r"2048: window (\d+)x(\d+)")
    if not m:
        fail("no window line from the app in logcat")
        width, height = map(int, re.findall(r"\d+", adb("shell", "wm", "size"))[-2:])
    else:
        width, height = int(m.group(1)), int(m.group(2))
    time.sleep(2)
    ink = part(out, "1-title", INK)
    if ink < MIN_INK_PART:
        fail(f"the title has ink on {ink:.3f} of the screen, not {MIN_INK_PART} or more")

    tap(*play_button(width, height))
    if not wait_for(r"2048: play"):
        fail("a tap on PLAY did not start a game")
    time.sleep(1)
    empty = part(out, "2-start", EMPTY)
    if empty < MIN_EMPTY_PART:
        fail(f"the empty cells cover {empty:.3f} of the screen, not {MIN_EMPTY_PART} or more")

    # 12 swipes around the board move tiles more than one time.
    x, y, d = width // 2, height // 2, width // 4
    for dx, dy in [(d, 0), (0, d), (-d, 0), (0, -d)] * 3:
        adb("shell", "input", "swipe", str(x), str(y), str(x + dx), str(y + dy), "100")
    time.sleep(1)
    part(out, "3-moves", INK)
    found = re.findall(r"2048: move \d, score (\d+)", logcat())
    if len(found) < 4:
        fail(f"12 swipes gave {len(found)} moves, not 4 or more")

    tree = dump(out, "tree")
    for text in ["Score ", "Row 1: ", "Row 4: ", "Undo", "New game", "Move left"]:
        if text not in tree:
            fail(f"an accessibility service does not read {text!r}")

    undo, new = buttons(width, height)
    tap(*undo)
    if not wait_for(r"2048: undo"):
        fail("a tap on UNDO did not undo a move")
    score = found[-2] if len(found) > 1 else "0"
    adb("shell", "am", "force-stop", PACKAGE)
    start()
    m = wait_for(r"2048: continued, score (\d+)")
    if not m:
        fail("the game did not continue after a new start")
    elif m.group(1) != score:
        fail(f"the game continued with the score {m.group(1)}, not {score}")
    time.sleep(2)
    part(out, "4-continued", INK)

    tap(*new)
    if not wait_for(r"2048: sure\?"):
        fail("a tap on NEW did not ask for a second tap")
    time.sleep(1)
    part(out, "5-sure", INK)
    tap(*new)
    if not wait_for(r"2048: over, score " + score + r"\b"):
        fail("a second tap on NEW did not end the game")
    time.sleep(1)

    back()
    if not wait_for(r"2048: title"):
        fail("the back key did not show the title")
    time.sleep(1)
    part(out, "6-title", INK)
    tap(*mode_button(width, height, 3))
    if not wait_for(r"2048: board DAILY"):
        fail("a tap on DAILY did not show the board of the day")
    time.sleep(1)
    plays = len(re.findall(r"2048: play", logcat()))
    tap(*play_button(width, height))
    time.sleep(2)
    if len(re.findall(r"2048: play", logcat())) != plays + 1:
        fail("a tap on PLAY did not start the board of the day")
    part(out, "7-daily", EMPTY)
    back()
    time.sleep(1)
    back()
    if not wait_for(r"2048: destroyed"):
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
