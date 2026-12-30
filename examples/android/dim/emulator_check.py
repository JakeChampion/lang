#!/usr/bin/env python3
"""Drives the Fern Dim APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and turns its accessibility
service on with no activity of the app. It opens the settings of the system,
adds the Quick Settings tile of the app and clicks it. It requires that the
screen is then 40% darker, from the status bar to the last row under the
navigation bar. A tap on the settings must go through the overlay and open a
page. A second click on the tile must give the first brightness again. Then
it starts the activity of the app, turns the service off, and requires that
the app says so. It fails on a crash in logcat. OUT_DIR gets the frames and
logcat.
"""

from pathlib import Path
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, crashes, fail, finish, logcat, save_log, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.dim"
SERVICE = PACKAGE + "/" + PACKAGE + ".Screen"
TILE = PACKAGE + "/" + PACKAGE + ".Switch"
# The part of the light that the default setting lets through.
LEFT = 0.6


def level(pixels, width, top, bottom):
    """The mean of the colours of the rows from `top` to `bottom`, from one
    pixel in each three."""
    total = n = 0
    for y in range(top, bottom):
        row = y * width * 4
        for at in range(row, row + width * 4, 12):
            total += pixels[at] + pixels[at + 1] + pixels[at + 2]
            n += 3
    return total / n


def bands(frame):
    """The level of the middle of the screen, and of its last rows."""
    width, height, pixels = frame
    return level(pixels, width, height * 2 // 5, height * 3 // 5), level(pixels, width, height - 8, height)


def front():
    for line in adb("shell", "dumpsys", "activity", "activities").splitlines():
        if "topResumedActivity" in line:
            return line.strip()
    return ""


def click():
    adb("shell", "cmd", "statusbar", "click-tile", TILE, check=False)
    time.sleep(3)


def main(apk, out):
    Path(out).mkdir(parents=True, exist_ok=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    adb("shell", "cmd", "uimode", "night", "no", check=False)
    adb("shell", "settings", "put", "secure", "enabled_accessibility_services", SERVICE)
    adb("shell", "settings", "put", "secure", "accessibility_enabled", "1")
    if not wait_for(r"dim: the overlay is ready"):
        fail("Android did not start the overlay of the accessibility service")

    adb("shell", "am", "start", "-W", "-a", "android.settings.SETTINGS")
    adb("shell", "cmd", "statusbar", "add-tile", TILE, check=False)
    time.sleep(4)
    before = bands(screen(out, "before"))
    click()
    dark = bands(screen(out, "dark"))
    print(f"before {before}, dark {dark}", flush=True)
    for name, was, now in zip(("middle", "last rows"), before, dark):
        if was < 40:
            fail(f"the {name} of the settings has a level of {was:.0f}, which is too dark to measure")
        elif abs(now / was - LEFT) > 0.06:
            fail(f"the {name} of the screen has {now / was:.2f} of its light, not {LEFT}")

    settings = front()
    width, height, _ = screen(out, "tap")
    adb("shell", "input", "tap", str(width // 2), str(height * 3 // 5))
    time.sleep(3)
    if front() == settings:
        fail("a tap did not go through the overlay: " + settings)
    adb("shell", "input", "keyevent", "4")
    time.sleep(2)

    click()
    after = bands(screen(out, "after"))
    print(f"after {after}", flush=True)
    if abs(after[0] - before[0]) > before[0] * 0.03:
        fail("a second click on the tile did not give the light back")

    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")
    time.sleep(3)
    screen(out, "app")
    adb("shell", "settings", "delete", "secure", "enabled_accessibility_services")
    if not wait_for(r"dim: the overlay is gone"):
        fail("the app did not see the end of its accessibility service")
    time.sleep(1)
    screen(out, "setup")
    adb("shell", "cmd", "statusbar", "remove-tile", TILE, check=False)

    save_log(out, "logcat.txt")
    for line in crashes(logcat()):
        fail("logcat: " + line)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
