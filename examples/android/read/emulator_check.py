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
and the same size of the text after the next start.

A different app then gives the app a book with an SVG picture, and a PDF
file, with "open with". The check requires the text of the two files from
the accessibility layer, and the picture on the screen. It then sends a
file that the app cannot open, and requires the problem. It fails on a
crash in logcat. OUT_DIR gets the frames and logcat.
"""

import io
from pathlib import Path
import re
import subprocess
import sys
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, count, crashes, downloaded, dump, fail, finish, lines, logcat, read_until, screen, wait_for, wait_for_touch, wait_more  # noqa: E402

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


# The colour of the picture of the book that a different app gives.
SEA = (0x00, 0xA0, 0x50)

CONTAINER = """<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles><rootfile full-path="book.opf" media-type="application/oebps-package+xml"/></rootfiles></container>"""

PACKAGE_FILE = """<?xml version="1.0"?>
<package version="3.0" xmlns="http://www.idpf.org/2007/opf" unique-identifier="id">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="id">urn:fern:harbour</dc:identifier>
<dc:title>The harbour</dc:title><dc:language>en</dc:language></metadata>
<manifest><item id="one" href="one.xhtml" media-type="application/xhtml+xml" properties="svg"/></manifest>
<spine><itemref idref="one"/></spine></package>"""

# The second heading starts a new page.
CHAPTER = """<?xml version="1.0"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>The harbour</title>
<style>h2 { break-before: page } svg { display: block }</style></head>
<body><h1>The harbour</h1>
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="100" height="40" fill="#00a050"/>
<text x="50" y="25" text-anchor="middle" font-size="12" fill="#fff">North pier</text></svg>
<p>Two boats came in before noon.</p>
<h2>The evening tide</h2><p>No boat went out again.</p></body></html>"""


def epub():
    """An EPUB book of two pages with a drawing on the first page."""
    out = io.BytesIO()
    with zipfile.ZipFile(out, "w") as z:
        z.writestr("mimetype", "application/epub+zip")
        z.writestr("META-INF/container.xml", CONTAINER)
        z.writestr("book.opf", PACKAGE_FILE)
        z.writestr("one.xhtml", CHAPTER)
    return out.getvalue()


def pdf():
    """A PDF file of one page with one line of text."""
    text = b"BT /F1 24 Tf 40 340 Td (Harbour dues) Tj ET"
    objects = [
        b"<< /Type /Catalog /Pages 2 0 R >>",
        b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
        b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
        b"<< /Length %d >>\nstream\n%s\nendstream" % (len(text), text),
        b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
    ]
    out = b"%PDF-1.7\n"
    places = []
    for number, body in enumerate(objects, 1):
        places.append(len(out))
        out += b"%d 0 obj\n%s\nendobj\n" % (number, body)
    table = len(out)
    out += b"xref\n0 %d\n0000000000 65535 f \n" % (len(objects) + 1)
    out += b"".join(b"%010d 00000 n \n" % place for place in places)
    return out + b"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n" % (len(objects) + 1, table)


def has_text(out, step, text):
    """True when the accessibility layer has an item of the app with
    `text`."""
    item = re.compile(r'<node [^>]*text="[^"]*' + re.escape(text) + r'[^"]*"[^>]*package="dev\.fern\.read"')
    return bool(read_until(lambda: item.search(dump(out, step)), bool, timeout=60))


def check_given(out, width, height):
    """A different app gives the app a file of MediaStore, with the intent
    of "open with". The filter of the manifest must select the app. The
    root user cannot give the permission to read a file, and the shell user
    can."""
    shell = ["su", "shell"] if adb("shell", "id", "-u").strip() == "0" else []
    for name, mime, data, text in (("fern-harbour.epub", "application/epub+zip", epub(), "The harbour"),
                                   ("fern-dues.pdf", "application/pdf", pdf(), "Harbour dues")):
        uri = downloaded(name, mime, data)
        if not uri:
            continue
        said = adb("shell", *shell, "am", "start", "-W", "--grant-read-uri-permission", "-a", "android.intent.action.VIEW",
                   "-d", uri, "-t", mime, "-p", PACKAGE, check=False)
        if not wait_for(rf"read: a book of {len(data)} bytes from a different app", timeout=60):
            fail(f"the app did not get {name}: {said.strip()}")
            continue
        if not has_text(out, name, text):
            fail(f"the accessibility layer does not have the text of {name}")
        if name.endswith(".epub"):
            check_harbour(out, width, height)
        adb("shell", "content", "delete", "--uri", uri, check=False)


def check_harbour(out, width, height):
    """The first page of the book has its picture, and the next page has
    the second heading."""
    seen = read_until(lambda: count(screen(out, "harbour")[2], SEA), lambda n: n > 0)
    print(f"harbour: {seen} pixels of the picture", flush=True)
    if seen < width * width / 10:
        fail(f"the picture of the book has {seen} pixels, want {width * width // 10} or more")
    if after("a touch in the book", lambda: tap(width * 0.9, height / 2)) and not has_text(out, "harbour-2", "The evening tide"):
        fail("the accessibility layer does not have the heading of the second page")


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

    check_given(out, width, height)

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
