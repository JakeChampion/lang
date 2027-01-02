#!/usr/bin/env python3
"""Drives the Fern Dim APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and turns its accessibility
service on with no activity of the app, which darkens the screen. It opens
the settings of the system, adds the Quick Settings tile of the app, and
clicks it to get the light back and to darken the screen again. The screen
must then be 40% darker, from the status bar to the last row under the
navigation bar. A tap on the settings must go through the overlay and open a
page. A click on the tile must give the first brightness again. The shortcut
button of Android turns the service off and on, and the check does the same:
the screen must be darker after it. Then it starts the activity of the app,
turns the service off, and requires that the app says so.

With root, it writes the settings in the file of the app, and requires these
effects. The buttons of the notification change the darkness and turn it off.
The schedule darkens the screen at the start time. A light above the limit
pauses the darker screen, and a dark room brings it back. After a new start
of the phone, which the check gives as a higher boot count, the darker screen
is on only with "Start at boot".

It fails on a crash in logcat. OUT_DIR gets the frames and logcat.
"""

from pathlib import Path
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, crashes, fail, finish, logcat, root, save_log, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.dim"
SERVICE = PACKAGE + "/" + PACKAGE + ".Screen"
TILE = PACKAGE + "/" + PACKAGE + ".Switch"
STORE = f"/data/data/{PACKAGE}/files/dim.kv"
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


def check_log():
    for line in crashes(logcat()):
        fail("logcat: " + line)


def service(on):
    check_log()
    adb("logcat", "-c")
    if on:
        adb("shell", "settings", "put", "secure", "enabled_accessibility_services", SERVICE)
    else:
        adb("shell", "settings", "delete", "secure", "enabled_accessibility_services")
    adb("shell", "settings", "put", "secure", "accessibility_enabled", "1" if on else "0")
    state = "ready" if on else "gone"
    if not wait_for(rf"dim: the overlay is {state}"):
        fail(f"the overlay of the accessibility service is not {state}")
    time.sleep(1)


def stored():
    """The settings in the file of the app."""
    rows = adb("shell", "cat", STORE, check=False).splitlines()[1:]
    return dict(row.split("\t", 1) for row in rows if "\t" in row)


def begin(**changed):
    """Starts the service again in a new process, with these settings. The
    file says that no person turned the service off, so the new start does not
    turn the darker screen on by itself."""
    service(False)
    adb("shell", "am", "force-stop", PACKAGE)
    values = {**stored(), "stopped": "false", **changed}
    text = "fern-kv 1\n" + "".join(f"{key}\t{values[key]}\n" for key in sorted(values))
    # `cat` keeps the owner of the file.
    subprocess.run(["adb", "shell", f"cat > {STORE}"], input=text, text=True, check=True)
    service(True)


def reaches(out, name, want, seconds=8):
    """Requires the level `want` in the middle of the screen in `seconds`."""
    deadline = time.time() + seconds
    while True:
        now = bands(screen(out, name))[0]
        if abs(now - want) <= want * 0.03:
            print(f"{name}: {now:.0f}", flush=True)
            return
        if time.time() >= deadline:
            fail(f"{name}: the screen has the level {now:.0f}, not {want:.0f}")
            return
        time.sleep(1)


def note_buttons(frame):
    """The middles of the three buttons of the notification. They are the one
    row of the screen with three words in the accent colour. Android takes
    that colour from the wallpaper, so it can have any hue. UI Automator
    cannot find them: it stops each accessibility service while it runs, and
    then the app has no notification."""
    width, height, pixels = frame
    for y in range(height // 4, height):
        words = []
        for x in range(width):
            at = (y * width + x) * 4
            most, least = max(pixels[at:at + 3]), min(pixels[at:at + 3])
            if most > 40 and least < 0.8 * most:
                if words and x - words[-1][1] <= width // 18:
                    words[-1][1] = x
                else:
                    words.append([x, x])
        if len(words) == 3 and all(right - left > width // 16 for left, right in words):
            return [((left + right) // 2, y + 4) for left, right in words]
    return []


def press(out, button):
    """Taps a button of the notification: 0 for Darker, 1 for Lighter and 2
    for Turn off."""
    adb("shell", "cmd", "statusbar", "expand-notifications")
    found = []
    deadline = time.time() + 10
    while not found and time.time() < deadline:
        time.sleep(1.5)
        found = note_buttons(screen(out, f"notices-{button}"))
    if found:
        adb("shell", "input", "tap", *map(str, found[button]))
    else:
        fail("the notification does not show its three buttons")
    time.sleep(1)
    adb("shell", "cmd", "statusbar", "collapse")
    time.sleep(1)


def check_notification(out, light, dark):
    begin(on="true", dark="40")
    reaches(out, "notification", dark)
    press(out, 0)
    reaches(out, "darker", light * 0.5)
    press(out, 1)
    reaches(out, "lighter", dark)
    press(out, 2)
    reaches(out, "turned-off", light)


def start_time(now):
    """The first minute of the day that is 30 seconds or more after `now`,
    which is HH:MM:SS. The new start of the service takes a part of that
    time, and the screen must not be dark before it."""
    hour, minute, second = map(int, now.strip().split(":"))
    return (hour * 60 + minute + (1 if second <= 30 else 2)) % 1440


def check_schedule(out, light, dark):
    begin(on="false", auto_on="true", on_at=str(start_time(adb("shell", "date", "+%H:%M:%S"))))
    reaches(out, "before-start-time", light)
    # The start time can be 89 seconds away, and the app looks at the clock
    # each 30 seconds.
    reaches(out, "start-time", dark, 130)


def check_sensor(out, light, dark):
    adb("emu", "sensor", "set", "light", "5")
    begin(on="true", auto_on="false", light="true", lux="100", smooth="false")
    reaches(out, "dark-room", dark)
    adb("emu", "sensor", "set", "light", "2000")
    reaches(out, "bright-room", light)
    adb("emu", "sensor", "set", "light", "5")
    reaches(out, "dark-again", dark)


def check_boot(out, light, dark):
    boots = int(adb("shell", "settings", "get", "global", "boot_count"))
    begin(on="true", light="false", boot="false")
    reaches(out, "same-start", dark)
    adb("shell", "settings", "put", "global", "boot_count", str(boots + 1))
    begin(on="true", boot="false", boots=str(boots))
    reaches(out, "no-start-at-boot", light)
    begin(on="true", boot="true", boots=str(boots))
    reaches(out, "start-at-boot", dark)
    adb("shell", "settings", "put", "global", "boot_count", str(boots))


def main(apk, out):
    Path(out).mkdir(parents=True, exist_ok=True)
    adb("install", "-r", apk)
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    adb("logcat", "-c")
    adb("shell", "cmd", "uimode", "night", "no", check=False)
    service(True)

    adb("shell", "am", "start", "-W", "-a", "android.settings.SETTINGS")
    adb("shell", "cmd", "statusbar", "add-tile", TILE, check=False)
    time.sleep(4)
    click()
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
        fail("a click on the tile did not give the light back")

    service(False)
    service(True)
    back = bands(screen(out, "shortcut"))
    print(f"after a new start of the service {back}", flush=True)
    if abs(back[0] - dark[0]) > dark[0] * 0.03:
        fail("the screen is not darker after a new start of the service")

    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity")
    time.sleep(3)
    screen(out, "app")
    service(False)
    screen(out, "setup")

    if root():
        service(True)
        adb("shell", "am", "start", "-W", "-a", "android.settings.SETTINGS")
        check_notification(out, before[0], dark[0])
        check_schedule(out, before[0], dark[0])
        check_sensor(out, before[0], dark[0])
        check_boot(out, before[0], dark[0])
        service(False)
    else:
        fail("the device refuses root, which writes the settings of the app")
    adb("shell", "cmd", "statusbar", "remove-tile", TILE, check=False)

    save_log(out, "logcat.txt")
    check_log()
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
