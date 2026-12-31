#!/usr/bin/env python3
"""Drives the Fern GB APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and starts its NativeActivity.
The app draws its own pixels, so the check reads the log lines of the app
and the colours of the screen. It requires the list with the row of the
ROM of the app, the page of the free games with a row, the page of the settings with a SOUND row and a SHADES
row, a tap on the row that starts the machine, 60 pictures of the machine,
the display in the green shades, a finger on the pad and a tap on A that
hold their buttons, the list after the back key with a row that goes back
to the machine, and a back key that closes the app. It fails on a crash
in logcat. It requires a note for a file of another app that the app cannot
read. It requires that the OPEN A ROM button starts the picker of
documents, and it chooses no document there. OUT_DIR gets the frames and
logcat.
"""

from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, count, crashes, fail, failures, finish, lines, logcat, save_log, screen, wait_for, wait_for_focus, wait_for_touch, wait_more  # noqa: E402

PACKAGE = "dev.fern.gb"
ACTIVITY = PACKAGE + "/.MainActivity"
# The colour of a row of the list, and the lightest of the green shades.
SURFACE = (26, 26, 26)
LIGHT_GREEN = (224, 248, 208)
# The lightest shade covers more than MIN_LIGHT_PART of the screen while
# the ROM of the app runs.
MIN_LIGHT_PART = 0.05
# A row of the list is higher than MIN_ROW pixels.
MIN_ROW = 20
# The distance from a row to the next one. 1 dp is 1/400 of the short side
# of the screen.
ROW_PITCH = 60
# The packages of the document picker of AOSP and of Google.
PICKERS = ("com.android.documentsui", "com.google.android.documentsui")


def first_row(width, height, pixels):
    """The y of the middle of the first row of the list: the first run of
    the surface colour in the space at the left side of a row. None
    when the screen has no row."""
    # A row is 320 dp wide, and its picture starts 8 dp from its side.
    x = width // 2 - 154 * min(width, height) // 400
    start = None
    for y in range(height):
        at = (y * width + x) * 4
        if (pixels[at], pixels[at + 1], pixels[at + 2]) == SURFACE:
            if start is None:
                start = y
        elif start is not None:
            if y - start >= MIN_ROW:
                return (start + y) // 2
            start = None
    return None


def tap(x, y):
    adb("shell", "input", "tap", str(x), str(y))


def back():
    adb("shell", "input", "keyevent", "4")


def close_picker():
    """Whether the back key closes the picker. The picker starts in a
    folder, so the first back key can go to the folder above it."""
    for _ in range(3):
        back()
        if wait_for(r"gb: no file chosen", timeout=8):
            return True
    return False


def held(pattern, bit, what):
    """Requires a log line of the buttons that has the bit `bit`."""
    m = wait_for(pattern)
    if not m or (int(m.group(1)) & bit) == 0:
        fail(what)


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("shell", "pm", "clear", PACKAGE)
    adb("logcat", "-c")
    adb("shell", "monkey", "-p", PACKAGE, "-c", "android.intent.category.LAUNCHER", "1")

    m = wait_for(r"gb: window (\d+)x(\d+)")
    if not m:
        fail("no window line from the app in logcat")
        width, height = map(int, re.findall(r"\d+", adb("shell", "wm", "size"))[-2:])
    else:
        width, height = int(m.group(1)), int(m.group(2))
    time.sleep(2)
    _, _, pixels = screen(out, "1-list")
    row = first_row(width, height, pixels)
    if row is None:
        fail("the list shows no row")
        row = height // 3

    # The FREE GAMES and SETTINGS buttons are at the bottom, next to each
    # other. The check gets no free game, because it uses no server.
    dp = min(width, height) / 400
    tap(int(width // 2 - 83 * dp), int(height - 42 * dp))
    if not wait_for(r"gb: free games"):
        fail("a tap on the FREE GAMES button did not show the free games")
    time.sleep(1)
    _, _, pixels = screen(out, "1-free")
    if first_row(width, height, pixels) is None:
        fail("the page of the free games shows no row")
    back()
    if not wait_for(r"gb: page closed"):
        fail("the back key on the free games did not show the list")

    tap(int(width // 2 + 83 * dp), int(height - 42 * dp))
    if not wait_for(r"gb: settings"):
        fail("a tap on the SETTINGS button did not open the settings")
    time.sleep(1)
    _, _, pixels = screen(out, "1-settings")
    sound = first_row(width, height, pixels)
    if sound is None:
        fail("the page of the settings shows no row")
        sound = height // 3
    tap(width // 2, sound)
    if not wait_for(r"gb: sound off"):
        fail("a tap on the SOUND row did not set the sound off")
    tap(width // 2, sound)
    if not wait_for(r"gb: sound on"):
        fail("a second tap on the SOUND row did not set the sound on")
    # The SHADES row is below the SOUND row.
    tap(width // 2, int(sound + ROW_PITCH * dp))
    if not wait_for(r"gb: SHADES GREEN"):
        fail("a tap on the SHADES row did not change the shades")
    closed = len(lines(r"gb: page closed"))
    back()
    if not wait_more(r"gb: page closed", closed):
        fail("the back key on the settings did not show the list")

    # The OPEN A ROM button is above the SETTINGS button.
    tap(width // 2, int(height - 100 * dp))
    if not wait_for(r"gb: pick"):
        fail("a tap on the OPEN A ROM button did not ask for the picker")
    top = wait_for_focus(PICKERS)
    screen(out, "2-picker")
    if top not in PICKERS:
        fail(f"the button did not start the document picker: {top or 'no activity'} has the focus")
    else:
        if not close_picker():
            fail("the app did not get the empty result of the picker")
    # The activity result can arrive before the window regains input focus.
    top = wait_for_focus((PACKAGE,))
    if top != PACKAGE:
        fail(f"Fern GB did not regain input focus: {top or 'no window'} has the focus")
    if not wait_for_touch(PACKAGE):
        fail("a different window gets the touches of Fern GB")

    # Another app gives a file, and no app has the content of this URI.
    adb("shell", "am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", "content://dev.fern.none/game.gba",
        "-t", "application/octet-stream", "-n", ACTIVITY)
    if not wait_for(r"gb: refused Fern GB could not read", timeout=30):
        fail("the app did not tell that it cannot open the file of another app")
    if not wait_for_touch(PACKAGE):
        fail("a different window gets the touches of Fern GB after the file of another app")

    tap(width // 2, row)
    if not wait_for(r"gb: play DEMO"):
        fail("a tap on the first row did not start the ROM of the app")
    if not wait_for(r"gb: running", timeout=60):
        fail("the machine did not make 60 pictures")
    time.sleep(1)
    _, _, pixels = screen(out, "3-play")
    light = count(pixels, LIGHT_GREEN) / (width * height)
    print(f"3-play: light green {light:.3f}", flush=True)
    if light < MIN_LIGHT_PART:
        fail(f"the display has its lightest shade on {light:.3f} of the screen, not {MIN_LIGHT_PART} or more")

    # The layout of ui.fern with nothing above the bar. The pad and the
    # buttons take a finger that is some distance from their middle, so a
    # part of the screen that the system covers does not move the finger
    # off them.
    scale = max(min(int(width - 16 * dp) // 160, (height // 2) // 144), 1)
    area_y = int(12 * dp) + int(44 * dp) + int(10 * dp) + 144 * scale + int(16 * dp)
    area_h = height - area_y - int(24 * dp)
    pad_r = max(min(width * 18 // 100, area_h * 30 // 100), 4)
    pad_y = area_y + area_h * 40 // 100
    btn_r = pad_r * 48 // 100
    x = str(width * 25 // 100 + pad_r * 7 // 10)
    adb("shell", "input", "swipe", x, str(pad_y), x, str(pad_y), "1500")
    held(r"gb: keys ([1-9]\d*)", 1, "a finger on the right of the pad did not hold RIGHT")
    if not wait_for(r"gb: keys 0"):
        fail("the lift of the finger did not let the pad go")
    save_log(out, "logcat-start.txt")
    adb("logcat", "-c")
    tap(width * 86 // 100, pad_y - btn_r * 8 // 10)
    held(r"gb: keys ([1-9]\d*)", 16, "a tap on A did not hold A")
    time.sleep(1)
    screen(out, "4-buttons")

    back()
    if not wait_for(r"gb: menu"):
        fail("the back key on the machine did not show the list")
    time.sleep(1)
    _, _, pixels = screen(out, "5-menu")
    row = first_row(width, height, pixels)
    if row is None:
        fail("the list shows no row after the machine ran")
        row = height // 3
    tap(width // 2, row)
    if not wait_for(r"gb: resumed"):
        fail("a tap on the first row did not go back to the machine")

    back()
    time.sleep(1)
    back()
    if not wait_for(r"gb: destroyed"):
        fail("the back key on the list did not close the app")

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
