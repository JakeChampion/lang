#!/usr/bin/env python3
"""Drives the reader APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and starts its activity. The
app writes a line to logcat with the tag "fern" for each change of the
page, of the size of the text and of the problem that it shows. The check
requires the first page of the book of the app and its text on the screen.
It reads the text of the page from the accessibility layer.
It turns the pages with touches, with a key and with the volume keys. It
opens a part of the book from the table of contents, and makes the text
larger. It closes the app with the back key, and requires the same place
and the same size of the text after the next start. It then sends a file
that the app cannot open, and requires the problem. It fails on a crash
in logcat. OUT_DIR gets the frames and logcat.
"""

from pathlib import Path
import re
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, count, crashes, fail, finish, lines, logcat, read_until, screen, wait_for, wait_for_touch, wait_more  # noqa: E402

PACKAGE = "dev.fern.read"
ACTIVITY = PACKAGE + "/" + PACKAGE + ".Main"
# The paper and the ink of paint.fern.
PAPER = (0xFB, 0xF8, 0xF1)
INK = (0x1C, 0x1B, 0x1A)
BACK = "4"
PAGE_DOWN = "93"
VOLUME_UP = "24"
VOLUME_DOWN = "25"
PAGE = r"read: page (\d+):(\d+)/(\d+)"
# The places that the app gives for the touches of a check.
TOUCH = r"read: touch contents (\d+),(\d+) larger (\d+),(\d+) smaller (\d+),(\d+) entry (\d+),(\d+) step (\d+)"


def frame(out, name):
    """The share of the screen in the colour of the paper, and the count
    of the pixels in the colour of the ink, in one screen frame."""
    width, height, pixels = screen(out, name)
    part = count(pixels, PAPER) / (width * height)
    text = count(pixels, INK)
    print(f"{name}: {width}x{height}, paper {part:.3f}, ink {text} pixels", flush=True)
    return width, height, part, text


def tap(x, y):
    adb("shell", "input", "tap", str(int(x)), str(int(y)))


def last_page():
    """The document, the page and the count of the pages of the last page
    line of the log."""
    found = lines(PAGE)
    return tuple(int(n) for n in found[-1]) if found else None


def after(what, action):
    """Does `action`, and gives the last page line when the log then has one
    more. None, with a failure, when it has not."""
    before = len(lines(PAGE))
    action()
    if not wait_more(PAGE, before, timeout=30):
        fail(what + " gave no new page")
        return None
    return last_page()


def places():
    """The places of the buttons of the bar and of the entries of the
    table of contents, from the last line of the app that has them. The
    bars of the system can change them after the first frame."""
    found = lines(TOUCH)
    if not found:
        fail("the app gave no places for the touches")
        return None
    cx, cy, lx, ly, sx, sy, ex, ey, step = (int(n) for n in found[-1])
    return {"contents": (cx, cy), "larger": (lx, ly), "smaller": (sx, sy), "entry": (ex, ey), "step": step}


def start():
    adb("shell", "am", "start", "-W", "-n", ACTIVITY)


def check_access(out, width, height):
    """An accessibility service reads the page: uiautomator dumps the
    window through the accessibility layer. The dump has the heading of
    the first page as text in the window, and the item that turns to the
    next page as a button."""
    adb("shell", "uiautomator", "dump", "/sdcard/read-ui.xml", check=False)
    dump = adb("shell", "cat", "/sdcard/read-ui.xml", check=False)
    Path(out, "ui.xml").write_text(dump)
    heading = re.search(r'<node [^>]*text="The keeper"[^>]*package="dev\.fern\.read"[^>]*', dump)
    if not heading:
        fail("the accessibility layer does not have the heading of the first page")
        return
    box = re.search(r'bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"', heading.group(0))
    if not box:
        fail("the heading has no box in the accessibility layer")
        return
    left, top, right, bottom = (int(v) for v in box.groups())
    if not (0 <= left < right <= width and 0 <= top < bottom <= height / 2):
        fail(f"the heading has the box {left},{top} {right},{bottom}, want a box in the top half of the screen")
    if not re.search(r'<node [^>]*text="Next page"[^>]*package="dev\.fern\.read"[^>]*clickable="true"', dump):
        fail("the accessibility layer has no button for the next page")


def entry(width, height, at, k):
    """Shows the bar with a touch of the middle of the page, then the table
    of contents with its button, and touches the entry `k`."""
    tap(width / 2, height / 2)
    tap(*at["contents"])
    x, y = at["entry"]
    tap(x, y + k * at["step"])


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    start()
    if not wait_for(r"read: page 0:0/\d+", timeout=90):
        fail("the app did not show the first page of its book")
    if not wait_for(r"read: text at 100 percent", timeout=10):
        fail("the app did not start with the text at 100 percent")
    width, height, part, text = read_until(lambda: frame(out, "start"), lambda got: got[2] >= 0.5 and got[3] > 0)
    if part < 0.5:
        fail(f"the paper covers {part:.3f} of the screen, want 0.5 or more")
    if text == 0:
        fail("the first page has no text")
    if not wait_for_touch(PACKAGE):
        fail("the app does not get the touches")
    at = places()
    if at is None:
        finish(out)
    check_access(out, width, height)

    first = last_page()
    turned = after("a touch of the right side", lambda: tap(width * 0.9, height / 2))
    if turned is not None and turned[:2] == first[:2]:
        fail(f"a touch of the right side stayed at {turned}")
    back = after("a touch of the left side", lambda: tap(width * 0.1, height / 2))
    if back is not None and back != first:
        fail(f"a touch of the left side went to {back}, want {first}")
    keyed = after("the Page Down key", lambda: adb("shell", "input", "keyevent", PAGE_DOWN))
    if keyed is not None and keyed != turned:
        fail(f"the Page Down key went to {keyed}, want {turned}")
    louder = after("the volume up key", lambda: adb("shell", "input", "keyevent", VOLUME_UP))
    if louder is not None and louder != first:
        fail(f"the volume up key went to {louder}, want {first}")
    quieter = after("the volume down key", lambda: adb("shell", "input", "keyevent", VOLUME_DOWN))
    if quieter is not None and quieter != turned:
        fail(f"the volume down key went to {quieter}, want {turned}")

    # The third entry of the table of contents is the third document. The
    # reader is in an earlier document, on a screen of each size.
    morning = after("an entry of the table of contents", lambda: entry(width, height, at, 2))
    if morning is not None and morning[:2] != (2, 0):
        fail(f"the third entry of the table of contents went to {morning}, want the first page of the document 2")

    # Two touches of the button for larger text.
    tap(width / 2, height / 2)
    for _ in range(2):
        tap(*at["larger"])
    if not wait_for(r"read: text at 130 percent", timeout=30):
        fail("two touches of the button did not make the text larger")
    frame(out, "larger")
    large = last_page()

    # The back key closes the bar, and then the app.
    adb("shell", "input", "keyevent", BACK)
    adb("shell", "input", "keyevent", BACK)
    if not wait_for(r"read: destroyed at page 2:0/", timeout=30):
        fail("the back key did not end the app at its place")

    adb("logcat", "-c")
    start()
    if not wait_for(PAGE, timeout=90):
        fail("the app did not show a page after the second start")
    elif last_page() != large:
        fail(f"the app started again at {last_page()}, want the saved place {large}")
    if not wait_for(r"read: text at 130 percent", timeout=10):
        fail("the app did not start again with the saved size of the text")

    # No app has the content of this URI.
    adb("shell", "am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", "content://dev.fern.none/book.epub",
        "-t", "application/epub+zip", "-n", ACTIVITY)
    if not wait_for(r"read: The app cannot open this book", timeout=30):
        fail("the app did not tell that it cannot open the file of the intent")
    _, _, _, problem = frame(out, "problem")
    if problem == 0:
        fail("the screen has no text of the problem")

    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in crashes(log):
        fail("logcat: " + line)
    adb("shell", "am", "force-stop", PACKAGE, check=False)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
