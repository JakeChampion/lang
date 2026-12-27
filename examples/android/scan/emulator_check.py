#!/usr/bin/env python3
"""Drives the Fern Scan APK on a running Android emulator.

Usage: emulator_check.py APK OUT_DIR

The emulator needs the emulated back camera (-camera-back emulated). The
check installs the APK, gives it the camera permission and starts it. It
requires the lines of the app in logcat: the camera started with a turn,
and a first frame came whole. Then the picture of the camera must be on
the screen: the part below the app bar has more than one flat colour. A
tap on "Document" must start the camera again, and a tap on "Add page" must
give a page or the note that the picture has none. With that note, a tap on
"Use page" must give the page of the corners on the screen. The page must
then give a PDF file in the documents of the phone. The back key must close the camera
and then the app. It fails on a crash in logcat. OUT_DIR gets the frames,
the trees of the screen and logcat.
"""

from collections import Counter
from pathlib import Path
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, buttons, crashes, dump, fail, failures, finish, lines, logcat, screen, wait_for, wait_more  # noqa: E402

PACKAGE = "dev.fern.scan"
CAMERA = r"scan: camera (\d+) by (\d+), turn (0|90|180|270)\b"
CLOSED = r"scan: camera closed"
# The name that std/android/ui gives to the tab.
DOCUMENT = "Document, tab 2 of 2"
# The start of the note. A narrow screen puts the rest on a second line, and
# the tree of the screen has a node for each line.
NO_PAGE = "No page found."
# The line after a page is added. The list of the pages can be below the edge
# of a small screen.
ADDED = "Page 1 added"
HEAT = r"scan: heat (none|light|moderate|severe|critical|emergency|shutdown)\b"
# The folder of the PDF files, in the shared storage.
FOLDER = "/sdcard/Documents/Fern Scan"
# The picture is in the rows from the app bar to the middle of the screen.
TOP = 0.15
BOTTOM = 0.5
# A screen with text only has one colour on more than this part of it.
MOST_FLAT = 0.8


def flat_part(width, height, pixels):
    """The part of the rows of the picture that has the most frequent
    colour. It reads one pixel in each 8 by 8."""
    seen = Counter()
    for y in range(int(height * TOP), int(height * BOTTOM), 8):
        row = y * width * 4
        for x in range(0, width, 8):
            at = row + x * 4
            seen[(pixels[at], pixels[at + 1], pixels[at + 2])] += 1
    total = sum(seen.values())
    return seen.most_common(1)[0][1] / total if total else 1.0


def shown(out, step, wanted, timeout=20):
    """The first node of the screen whose name `wanted` accepts, as its name
    and its middle, or None."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        for name, x, y in buttons(dump(out, step)):
            if wanted(name):
                return name, x, y
        time.sleep(1)
    return None


def tap(out, step, label):
    """Taps the node `label`. False when the screen does not show it."""
    found = shown(out, step, lambda name: name == label)
    if not found:
        screen(out, step)
        fail(f"{step}: the screen does not show {label!r}")
        return False
    adb("shell", "input", "tap", str(found[1]), str(found[2]))
    time.sleep(0.5)
    return True


def answers(name):
    """Whether the name is an answer of the app to "Add page"."""
    return name == ADDED or name.startswith(NO_PAGE)


def document(out):
    """The mode of a document. The scene of the emulated camera can have a
    page or no page, and the app must tell which."""
    cameras, closes = len(lines(CAMERA)), len(lines(CLOSED))
    if not tap(out, "codes", DOCUMENT):
        return
    if not wait_more(CLOSED, closes):
        fail("the camera of the codes did not close")
    if not wait_more(CAMERA, cameras):
        fail("the camera did not start again for a document")
        return
    print(f"document: camera {lines(CAMERA)[-1][0]}x{lines(CAMERA)[-1][1]}", flush=True)
    if not tap(out, "document", "Add page"):
        return
    answer = shown(out, "added", answers)
    if not answer:
        screen(out, "added")
        fail('"Add page" gave no page and no note')
        return
    print(f"document: {answer[0]}", flush=True)
    if answer[0] != ADDED:
        if not tap(out, "corners", "Use page"):
            return
        if not shown(out, "used", lambda name: name == ADDED):
            screen(out, "used")
            fail('"Use page" gave no page')
            return
        print("document: Page 1 added from the corners", flush=True)
    if not tap(out, "page", "Save PDF"):
        return
    saved = shown(out, "saved", lambda name: name.startswith("Saved Scan "))
    if not saved:
        screen(out, "saved")
        fail("the app did not save the PDF file")
        return
    head = adb("shell", f"head -c 5 '{FOLDER}/{saved[0][len('Saved '):]}'", check=False)
    if head != "%PDF-":
        fail(f"the file of {saved[0]!r} starts with {head!r}")


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("shell", "pm", "grant", PACKAGE, "android.permission.CAMERA")
    adb("logcat", "-c")
    adb("shell", "monkey", "-p", PACKAGE, "-c", "android.intent.category.LAUNCHER", "1")

    started = wait_for(CAMERA)
    if not started:
        fail("the camera did not start")
    else:
        width, height = int(started.group(1)), int(started.group(2))
        print(f"camera: {width}x{height}, turn {started.group(3)}", flush=True)
        frame = wait_for(r"scan: first frame (\d+) by (\d+), (\d+) bytes of luma")
        if not frame:
            fail("the camera gave no frame")
        elif (int(frame.group(1)), int(frame.group(2)), int(frame.group(3))) != (width, height, width * height):
            fail(f"the first frame is not whole: {frame.group(0)}")
        heat = wait_for(HEAT)
        if not heat:
            fail("the app did not read the thermal status")
        else:
            print(f"heat: {heat.group(1)}", flush=True)

        flat = 1.0
        deadline = time.time() + 20
        while time.time() < deadline and flat > MOST_FLAT:
            time.sleep(1)
            flat = flat_part(*screen(out, "picture"))
        print(f"picture: the most frequent colour has {flat:.2f} of it", flush=True)
        if flat > MOST_FLAT:
            fail("the picture of the camera is not on the screen")
        document(out)

    closes = len(lines(CLOSED))
    adb("shell", "input", "keyevent", "4")
    if not wait_for(r"scan: closed"):
        fail("the back key did not close the app")
    elif started and not wait_more(CLOSED, closes, timeout=1):
        fail("the app did not close the camera")

    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in crashes(log):
        fail("logcat: " + line)

    if failures:
        print(f"{len(failures)} failures", flush=True)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
