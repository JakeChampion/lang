#!/usr/bin/env python3
"""Drives the Fern Files APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR INSTALL_APK [SHARE_DIR PORT [DAV_DIR DAV_PORT [VIDEO.mp4]]]

It installs the APK, gives it access to all files, and puts a text file,
a picture and the APK INSTALL_APK in the Download folder of the device.
INSTALL_APK is an app with the package dev.fern.installcheck. The check
then uses the accessibility tree to operate the app as a person does:

- The home screen shows the storage and does not ask for access.
- The Download folder shows the two files.
- The text file shows its text.
- A picture with an Exif orientation shows turned.
- A PDF file with a password shows its pages after the password.
- A copy of the picture arrives in the Pictures folder with the same bytes.
- A delete moves the text file to the trash, and Restore puts it back.
- The two content providers of the app answer.
- Open gives the file to another app.
- The screen of the APK shows its package, and Install gives the APK to
  the installer of Android. The check allows the installation there, and
  the device then has the package.

With SHARE_DIR and PORT, it also uses an SMB server on this computer,
which scripts/files-samba-serve starts. SHARE_DIR is the directory of its
share. The emulator reaches the computer at 10.0.2.2.

- The form of a server takes the address, the user and the password, and
  the server gives the name of its share.
- The folder of the server shows a file of the share, and its text.
- A copy of that file arrives in the Download folder with the same bytes.
- A copy of the picture arrives on the share with the same bytes.
- As root, the provider of documents gives the saved server as a root,
  the file of the share as a child of that root, and the text of the file.
  A write to that file through the provider reaches the share.

With DAV_DIR and DAV_PORT, it also adds the WebDAV server on this computer
that scripts/files-dav-serve starts, and does the same read and copies
with it. DAV_DIR is the directory of its folder.

With FILES_FTP_SERVED and FILES_SFTP_SERVED in the environment, it also
adds the FTP server and the SSH server on this computer, and does the
same read and copies with each. Each value is "DIRECTORY:PORT", where
DIRECTORY is the work directory of scripts/files-ftp-serve or of
scripts/files-sftp-serve. The FTP server needs TLS, so the check accepts
its certificate. The check accepts the key of the SSH server after the
app shows the fingerprint that the server has.

It fails on a crash in logcat. OUT_DIR gets the frames, the trees and
logcat.
"""

import base64
import hashlib
import os
from pathlib import Path
import re
import shlex
import struct
import subprocess
import sys
import time
import urllib.parse
import xml.etree.ElementTree as ET
import zipfile
import zlib

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, crashes, fail, failures, finish, logcat, root, save_log, screen  # noqa: E402

PACKAGE = "dev.fern.files"
ACTIVITY = PACKAGE + "/" + PACKAGE + ".Main"
STORAGE = "/storage/emulated/0"
NOTE = "notes-check.txt"
NOTE_TEXT = "The emulator check of Fern Files wrote this line."
PICTURE = "dot-check.png"
PAPER = "paper-check.pdf"
LOCKED_PAPER = "locked-check.pdf"
PAPER_PASSWORD = "open-sesame-1"
TURNED = "turned-check.jpg"
# A JPEG file of 96 by 32 pixels whose Exif orientation is 6: a viewer
# turns it by 90 degrees, and then it has 32 by 96 pixels.
TURNED_JPEG = (
    "/9j/4AAQSkZJRgABAQAAAQABAAD/4QAiRXhpZgAATU0AKgAAAAgAAQESAAMAAAABAAYAAAAAAAD/2wBDABQODxIPDRQSEBIX"
    "FRQYHjIhHhwcHj0sLiQySUBMS0dARkVQWnNiUFVtVkVGZIhlbXd7gYKBTmCNl4x9lnN+gXz/2wBDARUXFx4aHjshITt8U0ZT"
    "fHx8fHx8fHx8fHx8fHx8fHx8fHx8fHx8fHx8fHx8fHx8fHx8fHx8fHx8fHx8fHx8fHz/wAARCAAgAGADASIAAhEBAxEB/8QA"
    "FgABAQEAAAAAAAAAAAAAAAAAAAQF/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/EABcBAQEBAQAAAAAAAAAAAAAAAAAGBAX/xAAU"
    "EQEAAAAAAAAAAAAAAAAAAAAA/9oADAMBAAIRAxEAPwDFAd1jAAAAUAJdYAAAAJwFQjwAAAFACXWAAAAD/9k="
)
FILM = "pattern-check.mp4"
INSTALL_NAME = "install-check.apk"
BUNDLE_NAME = "install-check.xapk"
BUNDLE_DATA = "Android/obb/dev.fern.installcheck/main.obb"
BUNDLE_TEXT = "data of the bundle\n"
INSTALL_PACKAGE = "dev.fern.installcheck"
# The APK that another app gives, and the downloads of MediaStore.
GIVEN_NAME = "given-check.apk"
DOWNLOADS = "content://media/external/downloads"
# The buttons of the installer of Android that let an installation go on.
INSTALLER_BUTTONS = ("install", "update", "continue", "install anyway")
# The tags of the installer of Android in logcat.
INSTALLER_LOG = re.compile(r"PackageInstaller|InstallStart|InstallStaging|InstallRepository|InstallLaunch|UriGrants|" + re.escape(INSTALL_PACKAGE))
TREE = "/sdcard/fern-files-ui.xml"
# The address of the computer that runs the emulator, from the emulator.
HOST = "10.0.2.2"
SMB_USER = os.environ.get("FILES_SMB_USER", "fernfiles")
SMB_PASSWORD = os.environ.get("FILES_SMB_PASSWORD", "live-check-1")
SMB_NOTE = "smb-check.txt"
SMB_TEXT = "The share of the emulator check has this line."
CHANGED_TEXT = "Another app changed this file through the file picker.\n"
DAV_USER = os.environ.get("FILES_DAV_USER", "fernfiles")
DAV_PASSWORD = os.environ.get("FILES_DAV_PASSWORD", "live-check-1")
DAV_NOTE = "dav-check.txt"
DAV_TEXT = "The WebDAV folder of the emulator check has this line."
# The FTP server and the SSH server of this computer, as "DIRECTORY:PORT".
# DIRECTORY is the work directory of scripts/files-ftp-serve or of
# scripts/files-sftp-serve.
FTP_SERVER = os.environ.get("FILES_FTP_SERVED", "")
FTP_USER = os.environ.get("FILES_FTP_USER", "fernfiles")
FTP_PASSWORD = os.environ.get("FILES_FTP_PASSWORD", "live-check-1")
FTP_NOTE = "ftp-check.txt"
FTP_TEXT = "The FTP folder of the emulator check has this line."
SFTP_SERVER = os.environ.get("FILES_SFTP_SERVED", "")
SFTP_USER = os.environ.get("FILES_SFTP_USER", "fernfiles")
SFTP_PASSWORD = os.environ.get("FILES_SFTP_PASSWORD", "live-check-1")
SFTP_NOTE = "sftp-check.txt"
SFTP_TEXT = "The SFTP folder of the emulator check has this line."


def png(width, height, rgb):
    """The bytes of a PNG of one colour."""
    def chunk(kind, data):
        body = kind + data
        return struct.pack(">I", len(data)) + body + struct.pack(">I", zlib.crc32(body))
    row = b"\x00" + bytes(rgb) * width
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(row * height)) + chunk(b"IEND", b""))


def rc4(key, data):
    """`data` with the RC4 cipher of `key`."""
    box = list(range(256))
    j = 0
    for i in range(256):
        j = (j + box[i] + key[i % len(key)]) % 256
        box[i], box[j] = box[j], box[i]
    out = bytearray()
    i = j = 0
    for byte in data:
        i = (i + 1) % 256
        j = (j + box[i]) % 256
        box[i], box[j] = box[j], box[i]
        out.append(byte ^ box[(box[i] + box[j]) % 256])
    return bytes(out)


# The bytes that the PDF standard puts after a short password.
PDF_PAD = bytes.fromhex("28bf4e5e4e758a4164004e56fffa01082e2e00b6d0683e802f0ca9fe6453697a")


def pdf_lock(password, file_id):
    """The /Encrypt dictionary of the standard security handler, revision
    2, for a file with the identifier `file_id`. The owner and the user
    have the same password."""
    padded = (password.encode() + PDF_PAD)[:32]
    owner = rc4(hashlib.md5(padded).digest()[:5], padded)
    rights = struct.pack("<i", -4)
    key = hashlib.md5(padded + owner + rights + file_id).digest()[:5]
    user = rc4(key, PDF_PAD)
    return f"<< /Filter /Standard /V 1 /R 2 /O <{owner.hex()}> /U <{user.hex()}> /P -4 >>"


def pdf(pages, password=None):
    """A PDF file with `pages` empty pages of 200 by 300 points. With
    `password`, the file needs it. The file has no string and no stream,
    so it has no bytes to encrypt."""
    kids = " ".join(f"{3 + at} 0 R" for at in range(pages))
    objects = ["<< /Type /Catalog /Pages 2 0 R >>", f"<< /Type /Pages /Kids [{kids}] /Count {pages} >>"]
    objects += ["<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 300] >>"] * pages
    locked = ""
    if password:
        file_id = hashlib.md5(b"Fern Files emulator check").digest()
        objects.append(pdf_lock(password, file_id))
        locked = f" /Encrypt {len(objects)} 0 R /ID [<{file_id.hex()}> <{file_id.hex()}>]"
    body = b"%PDF-1.4\n"
    offsets = []
    for at, text in enumerate(objects):
        offsets.append(len(body))
        body += f"{at + 1} 0 obj\n{text}\nendobj\n".encode()
    table = len(body)
    body += f"xref\n0 {len(objects) + 1}\n0000000000 65535 f \n".encode()
    for offset in offsets:
        body += f"{offset:010d} 00000 n \n".encode()
    body += f"trailer\n<< /Size {len(objects) + 1} /Root 1 0 R{locked} >>\nstartxref\n{table}\n%%EOF\n".encode()
    return body


def nodes(xml):
    """Each node of the app in a uiautomator dump: its name and the middle
    of its bounds. The name is its text, or else its content description."""
    try:
        tree = ET.fromstring(xml)
    except ET.ParseError:
        return []
    out = []
    for node in tree.iter("node"):
        if node.get("package") != PACKAGE:
            continue
        bounds = re.fullmatch(r"\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]", node.get("bounds", ""))
        if not bounds:
            continue
        x, y, right, bottom = map(int, bounds.groups())
        if right <= x or bottom <= y:
            continue
        for name in (node.get("text"), node.get("content-desc")):
            if name:
                out.append((name, (x + right) // 2, (y + bottom) // 2))
    return out


def preview_shows(xml, text):
    """Fern Files exposes each rendered line of a text preview as a separate node."""
    lines = (name.strip() for name, _, _ in nodes(xml))
    return text in " ".join(lines)


def shows_unbroken(xml, text):
    """True when the screen shows `text`, which can go across more than one line."""
    return text in "".join(name.strip() for name, _, _ in nodes(xml))


def point_of(xml, label):
    """The middle of the first node with the name `label`, or None."""
    for name, x, y in nodes(xml):
        if name == label:
            return x, y
    return None


def installer_point(xml):
    """The middle of the first button of another app that lets an
    installation go on, or None. The match ignores the case of the text."""
    try:
        tree = ET.fromstring(xml)
    except ET.ParseError:
        return None
    for node in tree.iter("node"):
        if node.get("package") == PACKAGE or (node.get("text") or "").strip().lower() not in INSTALLER_BUTTONS:
            continue
        bounds = re.fullmatch(r"\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]", node.get("bounds", ""))
        if bounds:
            x, y, right, bottom = map(int, bounds.groups())
            if right > x and bottom > y:
                return (x + right) // 2, (y + bottom) // 2
    return None


def field_point(xml, hint):
    """The middle of the text field with the hint `hint`, or None. The name
    of an empty field is its hint, and the name of a field with text starts
    with the hint and a comma. A label can have the same words, so only a
    node that takes a tap is a field."""
    try:
        tree = ET.fromstring(xml)
    except ET.ParseError:
        return None
    for node in tree.iter("node"):
        name = node.get("content-desc") or node.get("text") or ""
        if node.get("package") != PACKAGE or node.get("clickable") != "true":
            continue
        if name != hint and not name.startswith(hint + ", "):
            continue
        bounds = re.fullmatch(r"\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]", node.get("bounds", ""))
        if bounds:
            x, y, right, bottom = map(int, bounds.groups())
            if right > x and bottom > y:
                return (x + right) // 2, (y + bottom) // 2
    return None


def crash_blocks(log):
    """Each crash in `log`: the line of the fatal exception and the lines of
    the same process after it, which name the process and give the stack."""
    lines = log.splitlines()
    blocks = []
    for at, line in enumerate(lines):
        if not re.match(r"E/AndroidRuntime\(\s*\d+\): FATAL EXCEPTION", line):
            continue
        tag = line[:line.index(")") + 1]
        block = [line]
        for after in lines[at + 1:at + 40]:
            if not after.startswith(tag):
                break
            block.append(after)
        blocks.append("\n".join(block))
    return blocks


def keyboard_shown(dumpsys):
    """True when `dumpsys input_method` shows the keyboard on the screen."""
    return "mInputShown=true" in dumpsys


def document_uri(document_id, children=False):
    """The URI of a document of the provider of documents, as
    DocumentsContract builds it: the ID is one encoded part of the path."""
    uri = f"content://{PACKAGE}.Documents/document/{urllib.parse.quote(document_id, safe='')}"
    return uri + "/children" if children else uri


def trash_entry(listing, name):
    """The entry of the trash that holds the file `name`, or None. An entry
    has a time, the folder of the file in base64, and the name."""
    for line in listing.splitlines():
        parts = line.strip().split("~", 2)
        if len(parts) == 3 and parts[0].isdigit() and parts[2] == name:
            return line.strip()
    return None


def swipe_up(xml):
    """The two points of a swipe that moves the screen of a uiautomator dump
    up by two fifths of its height, or None when the dump has no screen. The
    swipe starts above the middle, because the bars of a task and of the
    clipboard can cover the bottom of the screen, and they do not scroll."""
    try:
        top = ET.fromstring(xml).find("node")
    except ET.ParseError:
        return None
    bounds = re.fullmatch(r"\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]", top.get("bounds", "") if top is not None else "")
    if not bounds:
        return None
    x, y, right, bottom = map(int, bounds.groups())
    if right <= x or bottom <= y:
        return None
    middle, height = (x + right) // 2, bottom - y
    return (middle, y + height * 11 // 20), (middle, y + height * 3 // 20)


def digest(text):
    """The first word of the output of sha256sum, or "" for no output."""
    words = text.split()
    return words[0] if words else ""


def dump(out, step):
    # A dump that fails must not give the tree of the screen before it.
    adb("shell", "rm", "-f", TREE, check=False)
    adb("shell", "uiautomator", "dump", TREE, check=False)
    xml = adb("shell", "cat", TREE, check=False)
    with open(f"{out}/{step}.xml", "w") as f:
        f.write(xml)
    return xml


def find(out, step, label, timeout=30, scroll=False):
    """The middle of the node `label`, when it shows in `timeout` seconds.
    With `scroll`, each dump that does not show it scrolls the screen down,
    and the time is 60 seconds at least. When two scrolls in a row do not
    change the names on the screen, the list is at its end, and the next
    scrolls go the other way."""
    deadline = time.monotonic() + (max(timeout, 60) if scroll else timeout)
    down = True
    before = None
    still = 0
    while time.monotonic() < deadline:
        xml = dump(out, step)
        point = point_of(xml, label)
        if point:
            return point
        swipe = swipe_up(xml) if scroll else None
        if swipe:
            names = sorted(name for name, _, _ in nodes(xml))
            still = still + 1 if names == before else 0
            if still >= 2:
                down = not down
                still = 0
            before = names
            print(f"{step}: no {label}, scroll {'down' if down else 'up'} from {names[:2]} … {names[-2:]}", flush=True)
            (x, y), (x2, y2) = swipe if down else reversed(swipe)
            # A slow drag scrolls the list and does not fling it.
            adb("shell", "input", "swipe", str(x), str(y), str(x2), str(y2), "800")
            time.sleep(1)
        else:
            time.sleep(0.5)
    return None


def focused_window(dumpsys):
    """The window that has the focus in a dump of `dumpsys window`: its
    component, or the word that the dump gives, or "" for no such line."""
    m = re.search(r"mCurrentFocus=Window\{\S+ \S+ ([^}]+)\}", dumpsys) or re.search(r"mCurrentFocus=(\S+)", dumpsys)
    return m.group(1) if m else ""


def front_window():
    return focused_window(adb("shell", "dumpsys", "window", check=False))


def tap(out, step, label, hold=False, scroll=False):
    """Taps the node `label`, or holds it. False when it does not show."""
    point = find(out, step, label, scroll=scroll)
    if not point:
        screen(out, step)
        shown = sorted({name for name, _, _ in nodes(dump(out, step))})
        fail(f"{step}: the screen does not show {label}. It shows {shown}, and the window in front is {front_window()!r}")
        return False
    x, y = map(str, point)
    if hold:
        adb("shell", "input", "swipe", x, y, x, y, "900")
    else:
        adb("shell", "input", "tap", x, y)
    time.sleep(0.5)
    return True


def taps(out, step, labels):
    return all(tap(out, f"{step}-{at}", label, scroll=True) for at, label in enumerate(labels))


def type_in(out, step, hint, text):
    """Types `text` in the field with the hint `hint`. False when the field
    does not show or does not take the text."""
    xml = dump(out, step)
    point = field_point(xml, hint)
    if not point:
        screen(out, step)
        fail(f"{step}: the screen has no field {hint}. It shows {sorted({name for name, _, _ in nodes(xml)})}")
        return False
    adb("shell", "input", "tap", str(point[0]), str(point[1]))
    time.sleep(1.5)
    adb("shell", "input", "text", text)
    time.sleep(1)
    # The keyboard covers the fields below, and the back key closes it.
    if keyboard_shown(adb("shell", "dumpsys", "input_method", check=False)):
        adb("shell", "input", "keyevent", "4")
        time.sleep(1)
    names = [name for name, _, _ in nodes(dump(out, step + "-typed"))]
    if not any(name.startswith(hint + ", ") for name in names):
        screen(out, step + "-typed")
        fail(f"{step}: the field {hint} did not take the text. The screen shows {sorted(set(names))}")
        return False
    return True


def device_has(path):
    return subprocess.run(["adb", "shell", "test", "-e", path]).returncode == 0


def until(test, timeout=20):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if test():
            return True
        time.sleep(0.5)
    return False


def sum_of(path):
    return digest(adb("shell", "sha256sum", path, check=False))


def start():
    adb("shell", "am", "force-stop", PACKAGE)
    adb("shell", "am", "start", "-W", "-n", ACTIVITY)


def check_home(out):
    start()
    if not find(out, "home", "Phone storage"):
        screen(out, "home")
        return fail("the home screen does not show the storage of the phone")
    if point_of(dump(out, "home"), "Allow access"):
        fail("the app asks for access that it has")


def check_text(out):
    if not taps(out, "text", ["Downloads", NOTE, "Preview as text"]):
        return
    if not until(lambda: preview_shows(dump(out, "text-shown"), NOTE_TEXT)):
        screen(out, "text-shown")
        fail("the text file does not show its text")
    screen(out, "text-shown")


def video_rows(width, height, px):
    """The first row and the row after the last one of the video, or None.

    A row of the app has the background and the shades of a text. A row of
    a video with a test pattern has more colours than that. The video is
    the longest run of such rows.
    """
    best = None
    first = None
    for y in range(0, height + 2, 2):
        colors = set()
        if y < height:
            for x in range(0, width, 4):
                at = (y * width + x) * 4
                colors.add((px[at] >> 5, px[at + 1] >> 5, px[at + 2] >> 5))
        if len(colors) >= 7:
            if first is None:
                first = y
        elif first is not None:
            if best is None or y - first > best[1] - best[0]:
                best = (first, y)
            first = None
    return best


def video_fault(width, height, px):
    """What is wrong with a screen that shows the 4:3 test pattern, or ""."""
    rows = video_rows(width, height, px)
    if rows is None:
        return "no row of the screen shows a video"
    top, bottom = rows
    shape = (bottom - top) / width
    if not 0.55 <= shape <= 0.85:
        return f"the video is rows {top} to {bottom} of {height} on {width} columns, not 4:3"
    return ""


def film_time(xml):
    """The position in seconds that the Video page shows, or None."""
    for name, _, _ in nodes(xml):
        found = re.search(r"(\d+):(\d\d) / \d+:\d\d", name)
        if found:
            return int(found.group(1)) * 60 + int(found.group(2))
    return None


def film_fills(xml):
    """True when the video has the whole screen and the page has no controls."""
    return any(name == f"Video {FILM}, full screen" for name, _, _ in nodes(xml))


def film_ended(xml):
    """True when the video is at its start again, which is its state after
    the end."""
    return film_time(xml) == 0


def pause_film(out, timeout=60):
    """Pauses the video. The controls hide after 3 seconds, and a dump can
    take that time, so a tap on the hidden video and the tap on Pause have no
    dump between them. A video that ended plays again."""
    deadline = time.monotonic() + timeout
    pause = None
    while time.monotonic() < deadline:
        xml = dump(out, "video-pause")
        play = point_of(xml, "Play")
        if play and not film_ended(xml):
            return True
        pause = point_of(xml, "Pause") or pause or play
        film = point_of(xml, f"Video {FILM}, full screen")
        if film:
            press(film)
        if pause and (film or play or point_of(xml, "Pause")):
            press(pause)
    return False


def press(point):
    adb("shell", "input", "tap", str(point[0]), str(point[1]))
    time.sleep(0.5)


def check_video(out, video):
    """The player of the app plays a film of the phone. The controls hide
    after 3 seconds of play, and a tap on the video shows them again."""
    adb("push", video, f"{STORAGE}/Download/{FILM}")
    start()
    if not taps(out, "video", ["Downloads", FILM, "Play here"]):
        return
    if not until(lambda: film_fills(dump(out, "video-plays")), timeout=40):
        screen(out, "video-plays")
        fail("the video does not play: its controls did not hide")
        return
    width, height, px = screen(out, "video-plays")
    fault = video_fault(width, height, px)
    if fault:
        fail("video: " + fault)
    if not tap(out, "video-controls", f"Video {FILM}, full screen"):
        return
    if not until(lambda: (film_time(dump(out, "video-time")) or 0) >= 2, timeout=10):
        screen(out, "video-time")
        fail("the video does not play: the position stays below 2 seconds")
        return
    if not pause_film(out):
        screen(out, "video-pause")
        fail("the Pause button did not pause the video")
    adb("shell", "input", "keyevent", "4")
    adb("shell", "rm", "-f", f"{STORAGE}/Download/{FILM}", check=False)


def check_pdf(out):
    """PdfRenderer of Android draws the pages of a file of the phone."""
    start()
    if not taps(out, "pdf", ["Downloads", PAPER, "View PDF"]):
        return
    if not until(lambda: preview_shows(dump(out, "pdf-first"), "Page 1 of 2")):
        screen(out, "pdf-first")
        fail("the PDF file does not show its first page")
        return
    if not tap(out, "pdf-next", "Next page"):
        return
    if not until(lambda: preview_shows(dump(out, "pdf-second"), "Page 2 of 2")):
        fail("the PDF file does not show its second page")
    screen(out, "pdf-second")


def check_locked_pdf(out):
    """A PDF file with a password shows its pages after the password. The
    file is in Pictures, so the Download folder keeps its short list."""
    start()
    if not taps(out, "locked-pdf", ["Pictures", LOCKED_PAPER, "View PDF"]):
        return
    if not until(lambda: preview_shows(dump(out, "locked-pdf-asks"), "The PDF file needs a password.")):
        screen(out, "locked-pdf-asks")
        fail("the PDF file with a password does not ask for it")
        return
    if not type_in(out, "locked-pdf-password", "Password", PAPER_PASSWORD) or not tap(out, "locked-pdf-go", "Continue"):
        return
    if not until(lambda: preview_shows(dump(out, "locked-pdf-first"), "Page 1 of 2")):
        screen(out, "locked-pdf-first")
        fail("the PDF file with a password does not show its first page after the password")
    screen(out, "locked-pdf-first")


def check_turned(out):
    """The decoder of Android turns a picture as its Exif orientation tells."""
    start()
    if not taps(out, "turned", ["Pictures", TURNED, "View picture"]):
        return
    if not until(lambda: preview_shows(dump(out, "turned-shown"), "32 × 96 shown")):
        screen(out, "turned-shown")
        fail("the picture with the Exif orientation 6 does not show as 32 by 96 pixels")
    screen(out, "turned-shown")


def check_apps(out):
    """The Apps page lists this app, copies its APK, and shows its page in
    the settings of Android."""
    start()
    if not tap(out, "apps", "Apps of the phone"):
        return
    if not type_in(out, "apps-search", "Search the apps", "Fern Files"):
        return
    if not tap(out, "apps-own", "App Fern Files", scroll=True):
        return
    if not find(out, "app", PACKAGE):
        screen(out, "app")
        fail("the page of the app does not show its package")
        return
    if not tap(out, "app-save", "Save the APK", scroll=True):
        return
    saved = "The APK is in Download: "
    if not until(lambda: any(name.startswith(saved) for name, _, _ in nodes(dump(out, "app-saved"))), timeout=60):
        screen(out, "app-saved")
        fail("the app did not copy its APK to Download")
    copies = adb("shell", "ls", f"{STORAGE}/Download", check=False)
    if "Fern Files" not in copies:
        fail(f"Download has no copy of the APK. It has {copies.split()}")
    adb("shell", f"rm -f {STORAGE}/Download/Fern\\ Files*", check=False)
    if not tap(out, "app-info", "App info", scroll=True):
        return
    if not until(lambda: "settings" in front_window().lower(), timeout=20):
        screen(out, "app-info")
        fail(f"App info did not show the settings of Android. The window in front is {front_window()!r}")
    adb("shell", "input", "keyevent", "4")


def check_copy(out, picture):
    start()
    # The clipboard is in the memory of the app, so the Home button of the
    # app goes to Pictures, and not a new start.
    if not taps(out, "copy", ["Downloads", PICTURE, "Copy", "Home", "Pictures", "Paste here"]):
        return
    want = hashlib.sha256(picture).hexdigest()
    target = f"{STORAGE}/Pictures/{PICTURE}"
    if not until(lambda: sum_of(target) == want):
        screen(out, "paste-done")
        fail(f"the copy in Pictures has the digest {sum_of(target) or 'of no file'}, not {want}")


def check_trash(out):
    start()
    source = f"{STORAGE}/Download/{NOTE}"
    if not taps(out, "delete", ["Downloads", NOTE, "Delete", "Confirm delete"]):
        return
    listing = lambda: adb("shell", "ls", "-a", STORAGE + "/.FernTrash", check=False)
    if not until(lambda: trash_entry(listing(), NOTE) and not device_has(source)):
        screen(out, "delete-done")
        return fail("the delete did not move the text file to the trash")
    start()
    # The Trash row is below the fold of a small screen.
    if not tap(out, "trash", "Trash", scroll=True) or not tap(out, "trash-hold", NOTE, hold=True) or not tap(out, "restore", "Restore"):
        return
    if not until(lambda: NOTE_TEXT in adb("shell", "cat", source, check=False)):
        screen(out, "restore-done")
        fail("Restore did not put the text file back in Download")


def check_providers(out):
    if not root():
        return print("the device refuses root: the providers are not read", flush=True)
    shared = subprocess.run(["adb", "shell", "content", "read", "--uri", f"content://{PACKAGE}.Shared{STORAGE}/Download/{NOTE}"],
                            capture_output=True, text=True)
    if NOTE_TEXT not in shared.stdout:
        fail(f"the provider of shared files gave {shared.stdout!r} {shared.stderr!r}")
    row = adb("shell", "content", "query", "--uri", f"content://{PACKAGE}.Shared{STORAGE}/Download/{NOTE}", check=False)
    if NOTE not in row or str(len(NOTE_TEXT) + 1) not in row:
        fail(f"the provider of shared files describes the file as {row!r}")
    servers = subprocess.run(["adb", "shell", "content", "query", "--uri", f"content://{PACKAGE}.Documents/root"],
                             capture_output=True, text=True)
    if "No result found" not in servers.stdout:
        fail(f"the provider of documents gave {servers.stdout!r} {servers.stderr!r} for no saved server")
    with open(f"{out}/providers.txt", "w") as f:
        f.write(shared.stdout + row + servers.stdout + servers.stderr)


def check_open(out):
    start()
    if not taps(out, "open", ["Downloads", NOTE, "Open"]):
        return
    # Another activity comes to the front: a viewer, or the list of them.
    front = lambda: adb("shell", "dumpsys", "activity", "activities", check=False)
    if not until(lambda: any("ResumedActivity" in line and PACKAGE + "/" not in line for line in front().splitlines())):
        screen(out, "open-done")
        if not point_of(dump(out, "open-done"), "No app on this phone opens this file."):
            fail("Open did not give the file to another app and did not say so")
    screen(out, "open-done")
    adb("shell", "input", "keyevent", "4")


def has_package(name):
    return "package:" in adb("shell", "pm", "path", name, check=False)


def check_install(out, name=INSTALL_NAME, shows=(), says=None):
    """Installs the file `name` of the Download folder with the Install
    button. `shows` has more text that the screen of the file must show.
    The installation is done when the app shows `says`, or without `says`
    when the phone has the package."""
    done = lambda xml: point_of(xml, says) if says else has_package(INSTALL_PACKAGE)
    start()
    if not taps(out, "install", ["Downloads", name]):
        return
    # The app reads the manifest of the APK.
    for want in ("Package " + INSTALL_PACKAGE, *shows):
        if not find(out, "install-package", want):
            screen(out, "install-package")
            shown = sorted({label for label, _, _ in nodes(dump(out, "install-package"))})
            fail(f"the screen of {name} does not show {want!r}. It shows {shown}")
    if not tap(out, "install-start", "Install"):
        return
    # The installer of Android asks the person. Each of its buttons that
    # lets the installation go on gets a tap.
    deadline = time.monotonic() + 120
    while time.monotonic() < deadline and not done(xml := dump(out, "install-system")):
        point = installer_point(xml)
        if point:
            adb("shell", "input", "tap", str(point[0]), str(point[1]))
        time.sleep(1)
    screen(out, "install-done")
    if not done(dump(out, "install-done")):
        said = [line for line in logcat().splitlines() if INSTALLER_LOG.search(line)]
        print("\n".join(said[-80:]), flush=True)
        shown = sorted({(node.get("package"), node.get("text")) for node in ET.fromstring(dump(out, "install-done")).iter("node") if node.get("text")})
        fail(f"Install did not install {name}. The window in front is {front_window()!r}, and the screen shows {shown}")


def media_id(rows):
    """The id of the one row that a query of MediaStore gave, or None."""
    m = re.fullmatch(r"Row: 0 _id=([0-9]+)", rows.strip())
    return m.group(1) if m else None


def given_uri(install_apk):
    """Puts the APK in the downloads of MediaStore, and gives its content
    URI, or None. The app has access to all files, so it reads the URI
    without a grant. The shell runs as root, and root cannot give a grant."""
    adb("shell", "content", "insert", "--uri", DOWNLOADS, "--bind", f"_display_name:s:{GIVEN_NAME}",
        "--bind", "mime_type:s:application/vnd.android.package-archive")
    rows = adb("shell", "content", "query", "--uri", DOWNLOADS, "--projection", "_id",
               "--where", shlex.quote(f"_display_name='{GIVEN_NAME}'"))
    row = media_id(rows)
    if not row:
        fail(f"MediaStore did not give one row for {GIVEN_NAME}: {rows!r}")
        return None
    uri = f"{DOWNLOADS}/{row}"
    subprocess.run(["adb", "shell", "-T", "content", "write", "--uri", uri], input=Path(install_apk).read_bytes(),
                   check=True, capture_output=True, timeout=45)
    return uri


def check_received(out, install_apk):
    """Another app gives an APK of MediaStore to the app. The app must show
    the screen of that APK."""
    adb("shell", "rm", "-f", f"{STORAGE}/Download/{GIVEN_NAME}", check=False)
    uri = given_uri(install_apk)
    if not uri:
        return
    for running in (False, True):
        if not running:
            adb("shell", "am", "force-stop", PACKAGE)
        else:
            start()
        adb("shell", "am", "start", "-W", "-a", "android.intent.action.VIEW", "-t", "application/vnd.android.package-archive",
            "-d", uri, "-n", ACTIVITY)
        step = "received-running" if running else "received-start"
        if not find(out, step, "Package " + INSTALL_PACKAGE):
            screen(out, step)
            shown = sorted({label for label, _, _ in nodes(dump(out, step))})
            fail(f"the app does not show the APK that another app gave (app runs: {running}). It shows {shown}")
    adb("shell", "content", "delete", "--uri", uri, check=False)


def check_bundle(out, install_apk):
    """Installs a bundle: the APK as a packed base.apk, an APK for a
    processor that no phone has, and one data file. The phone has the
    APK from the check before, and the screen must tell that."""
    bundle = Path(out, BUNDLE_NAME)
    with zipfile.ZipFile(bundle, "w", zipfile.ZIP_DEFLATED) as z:
        z.write(install_apk, "base.apk")
        z.writestr("config.mips.apk", "This part is for another phone.")
        z.writestr(BUNDLE_DATA, BUNDLE_TEXT * 50000)
    adb("push", str(bundle), f"{STORAGE}/Download/{BUNDLE_NAME}")
    check_install(out, BUNDLE_NAME, ("Bundle of 1", "Does not install 1 for other phones", "Copies 1 data files to the storage", "The phone has this version"),
                  says="The app is installed.")
    wrote = adb("shell", "wc", "-c", f"{STORAGE}/{BUNDLE_DATA}", check=False).split()
    if not wrote or wrote[0] != str(len(BUNDLE_TEXT) * 50000):
        fail(f"the data file of the bundle is not in the storage: wc gives {wrote}")
    adb("shell", "input", "keyevent", "4")


def check_server(out, share_dir, port):
    server = f"share on {HOST}"
    Path(share_dir, SMB_NOTE).write_text(SMB_TEXT + "\n")
    start()
    if not tap(out, "server-add", "Add a server", scroll=True):
        return
    if not (type_in(out, "server-host", "192.168.1.10 or nas.local:4450", f"{HOST}:{port}")
            and type_in(out, "server-user", "Leave empty for a guest", SMB_USER)
            and type_in(out, "server-password", "Password", SMB_PASSWORD)):
        return
    # The server gives the names of its shares over the srvsvc pipe.
    if not (tap(out, "server-shares", "Find shares", scroll=True) and tap(out, "server-share", "Share share", scroll=True)
            and tap(out, "server-save", "Save", scroll=True)):
        return
    round_trip(out, "smb", server, SMB_NOTE, SMB_TEXT, share_dir)


def round_trip(out, kind, server, note, text, share_dir, trust=None, shown=None):
    """Opens the saved server `server` and shows the text of its file
    `note`, copies that file to the Download folder, and copies the picture
    to the server. `share_dir` is the directory of the server on this
    computer. The names of the steps start with `kind`. `trust` is the
    button that accepts the key or the certificate of the server, which
    the app shows with the fingerprint `shown`."""
    if not tap(out, f"{kind}-open", server, scroll=True):
        return
    if trust:
        if not find(out, f"{kind}-trust", trust, scroll=True):
            screen(out, f"{kind}-trust")
            return fail(f"{kind}: the app does not ask about the key of the server")
        if shown and not shows_unbroken(dump(out, f"{kind}-fingerprint"), shown):
            screen(out, f"{kind}-fingerprint")
            fail(f"{kind}: the app does not show the fingerprint {shown}")
        if not tap(out, f"{kind}-trust", trust, scroll=True):
            return
    if not taps(out, f"{kind}-text", [note, "Preview as text"]):
        return
    if not until(lambda: preview_shows(dump(out, f"{kind}-text-shown"), text)):
        screen(out, f"{kind}-text-shown")
        fail(f"{kind}: the file of the server does not show its text")
    screen(out, f"{kind}-text-shown")

    # From the server to the phone. A new start reads the saved server again.
    start()
    if not tap(out, f"{kind}-download-open", server, scroll=True) or not taps(out, f"{kind}-download", [note, "Copy", "Home", "Downloads", "Paste here"]):
        return
    want = hashlib.sha256((text + "\n").encode()).hexdigest()
    target = f"{STORAGE}/Download/{note}"
    if not until(lambda: sum_of(target) == want):
        screen(out, f"{kind}-download-done")
        fail(f"{kind}: the copy from the server has the digest {sum_of(target) or 'of no file'}, not {want}")

    # From the phone to the server.
    if not taps(out, f"{kind}-upload", [PICTURE, "Copy", "Home"]) or not tap(out, f"{kind}-upload-open", server, scroll=True) or not tap(out, f"{kind}-upload-paste", "Paste here"):
        return
    sent = Path(share_dir, PICTURE)
    picture = Path(out, PICTURE).read_bytes()
    if not until(lambda: sent.exists() and sent.read_bytes() == picture):
        screen(out, f"{kind}-upload-done")
        fail(f"{kind}: the copy of the picture did not arrive on the server with the same bytes")


def check_dav(out, dav_dir, port):
    """Adds the WebDAV server on this computer in the form, and does the
    round trip with it."""
    server = f"files on {HOST}"
    Path(dav_dir, DAV_NOTE).write_text(DAV_TEXT + "\n")
    start()
    if not tap(out, "dav-add", "Add a server", scroll=True) or not tap(out, "dav-kind", "WebDAV server"):
        return
    if not (type_in(out, "dav-address", "https://nas.local:5006/home", f"http://{HOST}:{port}/files")
            and type_in(out, "dav-user", "Leave empty for no user", DAV_USER)
            and type_in(out, "dav-password", "Password", DAV_PASSWORD)
            and tap(out, "dav-save", "Save", scroll=True)):
        return
    round_trip(out, "dav", server, DAV_NOTE, DAV_TEXT, dav_dir)


def served(server):
    """The directory of the share and the port of "DIRECTORY:PORT"."""
    work, _, port = server.rpartition(":")
    return work, f"{work}/share", port


def check_ftp(out):
    """Adds the FTP server on this computer, which needs TLS, accepts its
    certificate, and does the round trip with it."""
    _, share, port = served(FTP_SERVER)
    Path(share, FTP_NOTE).write_text(FTP_TEXT + "\n")
    start()
    if not tap(out, "ftp-add", "Add a server", scroll=True) or not tap(out, "ftp-kind", "FTP server"):
        return
    if not (type_in(out, "ftp-address", "192.168.1.10 or nas.local:2121", f"{HOST}:{port}")
            and type_in(out, "ftp-user", "Leave empty for anonymous", FTP_USER)
            and type_in(out, "ftp-password", "Password", FTP_PASSWORD)
            and find(out, "ftp-name-shows", "Optional", scroll=True)
            and type_in(out, "ftp-name", "Optional", "ftp-check")
            and tap(out, "ftp-save", "Save", scroll=True)):
        return
    round_trip(out, "ftp", "ftp-check", FTP_NOTE, FTP_TEXT, share, trust="Trust this certificate")


def check_sftp(out):
    """Adds the SSH server on this computer, accepts the key that has the
    fingerprint of the server, and does the round trip with it."""
    work, share, port = served(SFTP_SERVER)
    Path(share, SFTP_NOTE).write_text(SFTP_TEXT + "\n")
    start()
    if not tap(out, "sftp-add", "Add a server", scroll=True) or not tap(out, "sftp-kind", "SFTP server"):
        return
    if not (type_in(out, "sftp-address", "192.168.1.10 or nas.local:2222", f"{HOST}:{port}")
            and type_in(out, "sftp-user", "The user of the server", SFTP_USER)
            and type_in(out, "sftp-password", "Password", SFTP_PASSWORD)
            and find(out, "sftp-name-shows", "Optional", scroll=True)
            and type_in(out, "sftp-name", "Optional", "sftp-check")
            and tap(out, "sftp-save", "Save", scroll=True)):
        return
    shown = Path(work, "fingerprint").read_text().strip()
    round_trip(out, "sftp", "sftp-check", SFTP_NOTE, SFTP_TEXT, share, trust="Trust this key", shown=shown)


def check_documents(out, share_dir):
    """Reads the saved server through the provider of documents, which the
    file picker of the system uses, and writes a file of it. The first
    server has the ID 0."""
    if not root():
        return print("the device refuses root: the provider of documents is not read", flush=True)
    queries = {
        "roots": ["query", "--uri", f"content://{PACKAGE}.Documents/root"],
        "children": ["query", "--uri", document_uri("0:", children=True)],
        "text": ["read", "--uri", document_uri("0:" + SMB_NOTE)],
    }
    got = {name: subprocess.run(["adb", "shell", "content", *args], capture_output=True, text=True) for name, args in queries.items()}
    with open(f"{out}/documents.txt", "w") as f:
        for name, done in got.items():
            f.write(f"== {name}\n{done.stdout}{done.stderr}")
    if f"smb://{HOST}/share" not in got["roots"].stdout:
        fail(f"the provider of documents does not give the saved server as a root: {got['roots'].stdout!r} {got['roots'].stderr!r}")
    if f"_display_name={SMB_NOTE}" not in got["children"].stdout:
        fail(f"the provider of documents does not give the file of the share: {got['children'].stdout!r} {got['children'].stderr!r}")
    if SMB_TEXT not in got["text"].stdout:
        fail(f"the provider of documents does not give the text of the file: {got['text'].stdout!r} {got['text'].stderr!r}")
    # A write goes to the cache of the app, and to the server when the
    # writer closes the file.
    wrote = subprocess.run(["adb", "shell", "content", "write", "--uri", document_uri("0:" + SMB_NOTE)],
                           input=CHANGED_TEXT, capture_output=True, text=True)
    target = Path(share_dir, SMB_NOTE)
    if not until(lambda: target.exists() and target.read_text() == CHANGED_TEXT):
        now = target.read_text() if target.exists() else "no file"
        fail(f"a write through the provider of documents did not reach the share: it holds {now!r}, and the write gave {wrote.stdout!r} {wrote.stderr!r}")


def main(apk, out, install_apk, share_dir=None, port=None, dav_dir=None, dav_port=None, video=None):
    subprocess.run(["mkdir", "-p", out], check=True)
    picture = png(48, 48, (215, 25, 33))
    Path(out, NOTE).write_text(NOTE_TEXT + "\n")
    Path(out, PICTURE).write_bytes(picture)
    Path(out, PAPER).write_bytes(pdf(2))
    Path(out, LOCKED_PAPER).write_bytes(pdf(2, PAPER_PASSWORD))
    Path(out, TURNED).write_bytes(base64.b64decode(TURNED_JPEG))
    adb("install", "-r", apk)
    adb("shell", "appops", "set", PACKAGE, "MANAGE_EXTERNAL_STORAGE", "allow")
    # A copy shows a notification. Without this permission the first copy
    # asks for it, and the dialog of Android covers the app.
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS", check=False)
    # Without this the installer sends the person to the settings of
    # Android first, for the permission of this app to install apps.
    adb("shell", "appops", "set", PACKAGE, "REQUEST_INSTALL_PACKAGES", "allow")
    adb("uninstall", INSTALL_PACKAGE, check=False)
    adb("shell", "rm", "-rf", f"{STORAGE}/.FernTrash", f"{STORAGE}/Pictures/{PICTURE}", check=False)
    adb("shell", "mkdir", "-p", f"{STORAGE}/Download", f"{STORAGE}/Pictures")
    adb("push", f"{out}/{NOTE}", f"{STORAGE}/Download/{NOTE}")
    adb("push", f"{out}/{PICTURE}", f"{STORAGE}/Download/{PICTURE}")
    adb("push", f"{out}/{PAPER}", f"{STORAGE}/Download/{PAPER}")
    adb("push", f"{out}/{TURNED}", f"{STORAGE}/Pictures/{TURNED}")
    adb("push", f"{out}/{LOCKED_PAPER}", f"{STORAGE}/Pictures/{LOCKED_PAPER}")
    adb("push", install_apk, f"{STORAGE}/Download/{INSTALL_NAME}")
    adb("logcat", "-c")

    check_home(out)
    if not failures:
        check_text(out)
        check_pdf(out)
        check_locked_pdf(out)
        check_turned(out)
        check_apps(out)
        if video:
            check_video(out, video)
        else:
            print("no VIDEO.mp4: the video player is not checked", flush=True)
        check_copy(out, picture)
        check_trash(out)
        check_providers(out)
        check_open(out)
        check_install(out)
        adb("shell", "input", "keyevent", "4")
        check_bundle(out, install_apk)
        adb("uninstall", INSTALL_PACKAGE, check=False)
        check_received(out, install_apk)
        if share_dir:
            check_server(out, share_dir, port)
            check_documents(out, share_dir)
        if dav_dir:
            check_dav(out, dav_dir, dav_port)
        if FTP_SERVER:
            check_ftp(out)
        if SFTP_SERVER:
            check_sftp(out)

    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in crashes(log):
        fail("logcat: " + line)
    for block in crash_blocks(log):
        print(block, flush=True)
    save_log(out, "logcat-all.txt")
    adb("shell", "am", "force-stop", PACKAGE, check=False)
    if failures:
        print(f"{len(failures)} failures", flush=True)
    finish()


if __name__ == "__main__":
    if len(sys.argv) not in (4, 6, 8, 9):
        sys.exit(__doc__)
    main(*sys.argv[1:])
