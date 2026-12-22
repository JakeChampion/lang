#!/usr/bin/env python3
"""Drives the live wallpaper of tests/android/wallpaper on a running
Android device or emulator.

Usage: emulator_check.py APK OUT_DIR [OTHER_APK]

It installs the APK, which fern -apk wrote, and opens the preview of the
wallpaper picker for its service. It requires the engine of the preview in
the log of the app, and a canvas on its surface. It sets the wallpaper
with the buttons of the picker, which UI Automator finds.

On the home screen it requires the engine of the home screen, and the
colour of the app on the screen. A touch must change that colour. Then it
opens the preview again, and requires a second engine while the first one
lives.

OTHER_APK is the APK of a second live wallpaper, the one of
examples/android/fluid. With it, the check sets that wallpaper in place of
the one of the app. Android then destroys the service of the app, and the
check requires that the loop of the app ends after the onDestroy of the
service. The loop thread must be attached to the JVM after the loop ends,
because the app closes its canvas then.

It fails on a crash and on a class that ART cannot use. OUT_DIR gets the
frames, the trees of UI Automator and logcat.

At its end the check removes the apps, so the device has its first
wallpaper again.
"""

from pathlib import Path
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from emulator import adb, class_errors, confirm_wallpaper, crashes, dump, ended_after, fail, finish, lines, logcat, open_wallpaper_preview, screen, wait_for, wait_more  # noqa: E402

PACKAGE = "dev.fern.papertest"
SERVICE = PACKAGE + "/" + PACKAGE + ".Paper"
# The package and the service of examples/android/fluid.
OTHER_PACKAGE = "dev.fern.fluid"
OTHER_SERVICE = OTHER_PACKAGE + "/" + OTHER_PACKAGE + ".Paper"
# The blue part of the colour of the app, and its green part before and
# after one touch.
BLUE = 120
GREEN = 60
GREEN_TOUCHED = 100
# The part of the screen that must have the colour of the app. The icons
# and the search bar of the launcher cover the remainder.
PAINTED = 0.3
# How far a channel of a pixel can be from the colour of the app. A scrim of
# the launcher can change the colour by a small amount.
NEAR = 8


def painted(pixels, green, step=16):
    """The part of `pixels` that is near the green part `green` and the
    blue part of the app, when one pixel in each `step` is read."""
    n = 0
    hit = 0
    for at in range(0, len(pixels) - 3, 4 * step):
        n += 1
        if abs(pixels[at + 1] - green) <= NEAR and abs(pixels[at + 2] - BLUE) <= NEAR:
            hit += 1
    return hit / n if n else 0.0


def home_screen(out):
    """The checks of the engine of the home screen."""
    adb("shell", "input", "keyevent", "3")
    made = wait_for(r"papertest: created (\d+) preview false", 30)
    if not made:
        fail("no engine of the home screen in logcat")
        return
    slot = made.group(1)
    if not wait_for(rf"papertest: visible {slot} true", 30):
        fail("the engine of the home screen is not visible")
    if not wait_for(rf"papertest: canvas {slot}\b", 30):
        fail("the engine of the home screen got no canvas on its surface")
    time.sleep(2)
    width, height, pixels = screen(out, "home")
    part = painted(pixels, GREEN)
    if part < PAINTED:
        fail(f"the colour of the app is on {part:.2f} of the home screen, want {PAINTED} or more")

    # A swipe on the home screen gives its touches to the wallpaper.
    before = len(lines(rf"papertest: touch {slot} green {GREEN_TOUCHED}"))
    adb("shell", "input", "swipe", str(width // 4), str(height // 2), str(3 * width // 4), str(height * 3 // 5), "600")
    if not wait_more(rf"papertest: touch {slot} green {GREEN_TOUCHED}", before, 15):
        fail("the wallpaper got no touch from the home screen")
    else:
        time.sleep(1)
        _, _, pixels = screen(out, "touched")
        part = painted(pixels, GREEN_TOUCHED)
        if part < PAINTED:
            fail(f"the colour after the touch is on {part:.2f} of the home screen, want {PAINTED} or more")

    # The preview of the picker is a second engine while the first one
    # lives.
    previews = len(lines(r"papertest: created \d+ preview true"))
    gone = len(lines(rf"papertest: destroyed {slot}\b"))
    open_wallpaper_preview(SERVICE)
    if not wait_more(r"papertest: created \d+ preview true", previews, 30):
        fail("the picker made no engine for its preview while the wallpaper was set")
    else:
        second = lines(r"papertest: created (\d+) preview true")[-1]
        if second == slot or len(lines(rf"papertest: destroyed {slot}\b")) != gone:
            fail("the engine of the preview took the place of the engine of the home screen")
        screen(out, "second-preview")
    adb("shell", "input", "keyevent", "4")
    adb("shell", "input", "keyevent", "3")


def replaced(out, other):
    """Sets the wallpaper of the APK `other` in place of the one of the
    app, and requires that the loop of the app ends after the onDestroy of
    its service, with its thread attached to the JVM."""
    adb("install", "-r", other)
    gone = len(lines(r"papertest: service destroyed"))
    open_wallpaper_preview(OTHER_SERVICE)
    if not confirm_wallpaper(out, OTHER_SERVICE, "other-picker"):
        fail("the picker did not set the second wallpaper: dumpsys wallpaper does not name " + OTHER_SERVICE)
        screen(out, "other-not-set")
        return
    adb("shell", "input", "keyevent", "3")
    if not wait_more(r"papertest: service destroyed", gone, 60):
        fail("Android did not destroy the service of the wallpaper after another wallpaper took its place")
        return
    deadline = time.time() + 60
    while time.time() < deadline:
        log = logcat()
        if ended_after(log, r"papertest: service destroyed", r"papertest: end attached true"):
            return
        if ended_after(log, r"papertest: service destroyed", r"papertest: end attached false"):
            fail("the loop thread of the app was not attached to the JVM after the loop ended")
            return
        time.sleep(0.5)
    fail("the loop of the app did not end after the onDestroy of the service of the wallpaper")


def main(apk, out, other=None):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    try:
        open_wallpaper_preview(SERVICE)
        preview = wait_for(r"papertest: created (\d+) preview true", 60)
        if not preview:
            fail("the picker made no engine for its preview: no line of it in logcat")
            dump(out, "no-preview")
            screen(out, "no-preview")
        else:
            if not wait_for(rf"papertest: canvas {preview.group(1)}\b", 30):
                fail("the engine of the preview got no canvas on its surface")
            screen(out, "preview")
            if not confirm_wallpaper(out, SERVICE):
                fail("the picker did not set the wallpaper: dumpsys wallpaper does not name " + SERVICE)
                screen(out, "not-set")
            else:
                home_screen(out)
                if other:
                    replaced(out, other)

        log = logcat()
        with open(f"{out}/logcat.txt", "w") as f:
            f.write(log)
        print("\n".join(line for line in log.splitlines() if "papertest: " in line), flush=True)
        for line in crashes(log):
            fail("logcat: " + line)
        for line in class_errors(PACKAGE):
            fail("logcat: " + line)
    finally:
        adb("shell", "input", "keyevent", "3", check=False)
        # The device has its first wallpaper again without the two apps.
        adb("uninstall", PACKAGE, check=False)
        if other:
            adb("uninstall", OTHER_PACKAGE, check=False)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) not in (3, 4):
        sys.exit(__doc__)
    main(*sys.argv[1:])
