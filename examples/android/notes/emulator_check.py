#!/usr/bin/env python3
"""Drives the Fern Notes APK on a running Android emulator.

Usage: emulator_check.py APK OUT_DIR

The check opens a new note and draws a line with a finger. The line must show
on the page, and the app must save it. The step back must take the line away.
The page with the delay of the line must open.
Then the check stops the app and starts it again: the same note must be open.
The back key must show the list with the note. The check holds the note and
shares it as a picture: the share sheet must open, and the phone must have the
file. The check fails on a crash in
logcat. OUT_DIR gets the screens, the trees of the screen and logcat.
"""

from pathlib import Path
import re
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, buttons, count, crashes, dump, fail, finish, logcat, read_until, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.notes"
FOLDER = "/sdcard/Pictures/Fern Notes"
ACTIVITY = PACKAGE + "/android.app.NativeActivity"
# The black ink of a light page, and the white ink of a dark page.
INKS = ((34, 34, 34), (240, 240, 240))


def start():
    adb("shell", "am", "start", "-W", "-n", ACTIVITY)


def tap(out, step, label):
    """Taps the first node whose name starts with `label`."""
    def found():
        return next(((x, y) for name, x, y in buttons(dump(out, step)) if name.startswith(label)), None)
    at = read_until(found, bool)
    if not at:
        screen(out, step)
        fail(f"{step}: the screen does not show {label!r}")
        return False
    adb("shell", "input", "tap", str(at[0]), str(at[1]))
    time.sleep(0.5)
    return True


def hold(out, step, label):
    """Holds the first node whose name starts with `label`."""
    at = next(((x, y) for name, x, y in buttons(dump(out, step)) if name.startswith(label)), None)
    if not at:
        fail(f"{step}: the screen does not show {label!r}")
        return False
    x, y = str(at[0]), str(at[1])
    adb("shell", "input", "swipe", x, y, x, y, "900")
    time.sleep(0.5)
    return True


def share(out):
    """Shares the note of the list as a picture."""
    adb("shell", "rm", "-rf", f"'{FOLDER}'")
    if not (hold(out, "hold", "Note, ") and tap(out, "options", "Share") and tap(out, "share", "Picture")):
        return
    if not wait_for(r"notes: shared Note\.png \d+ bytes true"):
        fail("the app did not share the note")
    front = lambda: adb("shell", "dumpsys", "activity", "activities", check=False)
    if "action.CHOOSER" not in read_until(front, lambda text: "action.CHOOSER" in text):
        fail("the share sheet is not open")
    screen(out, "sheet")
    files = adb("shell", "ls", f"'{FOLDER}'", check=False)
    print(f"shared: {files.strip()}", flush=True)
    if not re.search(r"Note.*\.png", files):
        fail("the phone does not have the picture")
    adb("shell", "input", "keyevent", "KEYCODE_BACK")


def delay(out):
    """Opens the page with the delay of the line. An emulator can have no times
    of its frames, so the check wants the page and not a number."""
    if not (tap(out, "ink", "Color and size") and tap(out, "panel", "How late is the line?")):
        return
    screen(out, "delay")
    told = re.findall(r"notes: the line is .*", logcat())
    print(told[-1] if told else "the emulator gives no delay", flush=True)
    tap(out, "delay-page", "Done")


def middle(out, step):
    """The pixels of the ink in the middle half of the rows, which has no
    button."""
    width, height, pixels = screen(out, step)
    rows = pixels[width * 4 * (height // 4):width * 4 * (height * 3 // 4)]
    return max(count(rows, rgb) for rgb in INKS)


def main():
    apk, out = sys.argv[1], Path(sys.argv[2])
    out.mkdir(parents=True, exist_ok=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    start()
    if not wait_for(r"notes: \d+ notes"):
        fail("the app did not start")
        return finish(out)
    width, height, _ = screen(out, "start")
    if not tap(out, "list", "New note"):
        return finish(out)
    before = middle(out, "page")
    x0, x1, y0, y1 = width // 5, width * 4 // 5, height * 2 // 5, height * 3 // 5
    adb("shell", "input", "swipe", str(x0), str(y0), str(x1), str(y1), "400")
    ink = read_until(lambda: middle(out, "line"), lambda n: n > before + width)
    print(f"line: {before} pixels of ink before it, {ink} after it", flush=True)
    if ink <= before + width:
        fail(f"the line has {ink - before} pixels, want more than {width}")
    if not wait_for(r"notes: saved 1 strokes"):
        fail("the app did not save the note")
    if tap(out, "undo", "Undo"):
        gone = read_until(lambda: middle(out, "undone"), lambda n: n <= before)
        if gone > before:
            fail(f"the page has {gone} pixels of ink after the step back, want {before}")
        tap(out, "redo", "Redo")
        time.sleep(3)
    delay(out)
    adb("shell", "input", "keyevent", "KEYCODE_HOME")
    time.sleep(2)
    adb("shell", "am", "force-stop", PACKAGE)
    start()
    again = read_until(lambda: middle(out, "again"), lambda n: n > before + width)
    print(f"again: {again} pixels of ink", flush=True)
    if again <= before + width:
        fail("the note is not open after a new start")
    adb("shell", "input", "keyevent", "KEYCODE_BACK")
    if not read_until(lambda: [n for n, _, _ in buttons(dump(out, "notes")) if n.startswith("Note, ")], bool):
        fail("the list does not show the note")
    screen(out, "notes")
    share(out)
    for line in crashes(logcat()):
        fail(f"logcat: {line}")
    return finish(out)


if __name__ == "__main__":
    sys.exit(main())
