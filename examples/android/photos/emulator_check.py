#!/usr/bin/env python3
"""Drives the photo gallery APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

It puts a JPEG photo of a turned camera, a PNG photo and a video on the
device, and tells the MediaStore to read them. It installs the APK, which
fern -apk wrote, and starts it. The app must ask for access. The check gives
the permissions, and the grid must then show the colours of the two photos,
with the red half of the turned photo above its blue half. Android must give
the app a small picture of the video. The tab Map must have the city of the
JPEG photo, which has its place in its EXIF data. The tab Search must ask for the files of
its model.

A tap on the PNG photo shows it alone. The check turns it on the page Edit
and saves a copy, which the MediaStore must have. Delete must show the dialog of
Android. The check agrees, and the photo must go from the app and from the
MediaStore. The back key closes the app. It fails on a crash in logcat.
OUT_DIR gets the frames, the trees of the screen and logcat.
"""

import base64
import os
from pathlib import Path
import re
import struct
import subprocess
import sys
import time
import zlib

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, buttons, crashes, dump, fail, failures, finish, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.photos"
STORAGE = "/sdcard"
GREEN = (30, 180, 60)
PERMISSIONS = ("READ_MEDIA_IMAGES", "READ_MEDIA_VIDEO", "READ_EXTERNAL_STORAGE", "ACCESS_MEDIA_LOCATION")

# 96 by 64 pixels, for the EXIF orientation 6. The left half is red and the
# right half is blue, so the red half is at the top.
TURNED_JPEG = (
    "/9j/4AAQSkZJRgABAQAAAQABAAD/2wCEAAgG"
    "BgcGBQgHBwcJCQgKDBQNDAsLDBkSEw8UHRofHh0aHBwgJC4nICIsIxwcKDcpLDAxNDQ0Hyc5PTgyPC4zNDIB"
    "CQkJDAsMGA0NGDIhHCEyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIy"
    "Mv/AABEIAEAAYAMBIgACEQEDEQH/xABNAAEBAAAAAAAAAAAAAAAAAAAABhABAAAAAAAAAAAAAAAAAAAAAAEB"
    "AQEAAAAAAAAAAAAAAAAAAAcFEQEAAAAAAAAAAAAAAAAAAAAA/9oADAMBAAIRAxEAPwCPAYKsgAAAJoBd0YAA"
    "AAUoCELOAAAAmgF3RgAAABSgIQs4AAACaAXdGAAAAFKAhCzgAAAJoBd0YAAAAf/Z"
)


def exif(turn, latitude, longitude):
    """The EXIF part of a JPEG file: a turn, and a place in the north and the
    east."""
    def entry(tag, kind, count, value):
        return struct.pack(">HHI", tag, kind, count) + value

    def angle(degrees):
        parts = round(degrees * 360000)
        return struct.pack(">6I", parts // 360000, 1, parts // 6000 % 60, 1, parts % 6000, 100)
    data = (b"MM\0\x2a" + struct.pack(">IH", 8, 2) + entry(0x112, 3, 1, struct.pack(">HH", turn, 0))
            + entry(0x8825, 4, 1, struct.pack(">I", 38)) + struct.pack(">IH", 0, 4)
            + entry(1, 2, 2, b"N\0\0\0") + entry(2, 5, 3, struct.pack(">I", 92))
            + entry(3, 2, 2, b"E\0\0\0") + entry(4, 5, 3, struct.pack(">I", 116)) + struct.pack(">I", 0)
            + angle(latitude) + angle(longitude))
    return b"\xff\xe1" + struct.pack(">H", len(data) + 8) + b"Exif\0\0" + data


def png(width, height, rgb):
    """A PNG file of one colour."""
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    row = b"\0" + bytes(rgb) * width
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(row * height)) + chunk(b"IEND", b""))


def rows_of(pixels, width, height, like):
    """How many pixels `like` accepts, and the mean of their rows. It reads
    one pixel in each sixteen."""
    n = total = 0
    for y in range(0, height, 4):
        row = y * width * 4
        for x in range(0, width, 4):
            at = row + x * 4
            if like(pixels[at], pixels[at + 1], pixels[at + 2]):
                n += 1
                total += y
    return n, total // max(n, 1)


def tap(out, step, name, timeout=30):
    """Taps the element with the name `name` in any letter case, or whose name
    starts with `name` when that ends with a space. False with none."""
    deadline = time.time() + timeout
    found = []
    while time.time() < deadline:
        found = buttons(dump(out, step))
        for said, x, y in found:
            if said.lower() == name.lower() or (name.endswith(" ") and said.startswith(name)):
                adb("shell", "input", "tap", str(x), str(y))
                return True
        time.sleep(1)
    print(f"{step}: " + ", ".join(sorted({said for said, _, _ in found})), flush=True)
    return False


def names():
    """The names of the photos and the videos of the MediaStore."""
    text = adb("shell", "content", "query", "--uri", "content://media/external/file",
               "--projection", "_display_name", check=False)
    return re.findall(r"_display_name=(\S+)", text)


def put_files(out):
    plain = base64.b64decode(TURNED_JPEG)
    Path(out, "turned.jpg").write_bytes(plain[:2] + exif(6, 48.858, 2.294) + plain[2:])
    Path(out, "green.png").write_bytes(png(200, 120, GREEN))
    # adb push keeps the time of a file, so the PNG photo is the newest one.
    os.utime(Path(out, "turned.jpg"), (time.time() - 60, time.time() - 60))
    os.utime(Path(out, "green.png"), (time.time() + 60, time.time() + 60))
    adb("shell", "mkdir", "-p", f"{STORAGE}/DCIM/Camera", f"{STORAGE}/Movies")
    adb("shell", "screenrecord", "--time-limit", "3", f"{STORAGE}/Movies/fern-check.mp4", check=False)
    for name in ("turned.jpg", "green.png"):
        adb("push", f"{out}/{name}", f"{STORAGE}/DCIM/Camera/{name}")
    adb("shell", "content", "call", "--uri", "content://media/", "--method", "scan_volume", "--arg", "external_primary", check=False)
    deadline = time.time() + 30
    while time.time() < deadline and not {"turned.jpg", "green.png"} <= set(names()):
        time.sleep(1)


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    put_files(out)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    adb("shell", "monkey", "-p", PACKAGE, "-c", "android.intent.category.LAUNCHER", "1")
    if not wait_named(out, "asks", "Allow access"):
        fail("the app did not ask for access")
    for name in PERMISSIONS:
        adb("shell", "pm", "grant", PACKAGE, "android.permission." + name, check=False)
    adb("shell", "input", "keyevent", "KEYCODE_HOME")
    time.sleep(2)
    adb("shell", "monkey", "-p", PACKAGE, "-c", "android.intent.category.LAUNCHER", "1")

    green = (0, 0)
    deadline = time.time() + 30
    while time.time() < deadline and green[0] < 200:
        time.sleep(1)
        width, height, pixels = screen(out, "days")
        green = rows_of(pixels, width, height, lambda r, g, b: (r, g, b) == GREEN)
    red = rows_of(pixels, width, height, lambda r, g, b: r > 190 and 5 < g < 45 and 5 < b < 45 and abs(g - b) < 5)
    blue = rows_of(pixels, width, height, lambda r, g, b: b > 190 and r < 45 and g < 45)
    print(f"days: green {green}, red {red}, blue {blue}", flush=True)
    if green[0] < 200:
        fail("the grid does not show the PNG photo")
    if red[0] < 100 or blue[0] < 100 or red[1] >= blue[1]:
        fail("the grid does not show the turned JPEG photo with its top up")
    if "fern-check.mp4" in names() and not wait_for(r"photos: Android gave a picture of fern-check\.mp4"):
        fail("the app has no picture of the video")

    if not tap(out, "map", "Map, tab 3 of 4") or not wait_named(out, "places", "Paris, 1 photo"):
        fail("the tab Map does not have the city of the JPEG photo")
    if not tap(out, "search", "Search, tab 4 of 4") or not wait_named(out, "model", "Choose a file"):
        fail("the tab Search does not ask for the files of its model")
    tap(out, "photos", "Photos, tab 1 of 4")

    remove_photo(out)
    adb("shell", "input", "keyevent", "4")
    if not wait_for(r"photos: closed with \d+ items"):
        fail("the back key did not close the app")

    log = logcat()
    Path(out, "logcat.txt").write_text(log)
    for line in crashes(log):
        fail("logcat: " + line)
    if failures:
        print(f"{len(failures)} failures", flush=True)
    finish(out)


def wait_named(out, step, name, timeout=30):
    """An element of the screen has the name `name`."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        if any(said == name for said, _, _ in buttons(dump(out, step))):
            return True
        time.sleep(1)
    return False


def save_copy(out):
    """Saves a turned copy of the photo on the page Edit."""
    for name in ("Edit", "Turn", "Save"):
        if not tap(out, "edit-" + name.lower(), name):
            fail(f"the page Edit has no {name}")
            return
        time.sleep(2)
    screen(out, "copy")
    deadline = time.time() + 30
    while time.time() < deadline and "green_edit.jpg" not in names():
        time.sleep(1)
    if "green_edit.jpg" not in names():
        fail("the MediaStore does not have the copy")


def remove_photo(out):
    """Moves the PNG photo, the first one of the grid, to the trash."""
    if not tap(out, "grid", "Photo, "):
        fail("the grid has no photo to tap")
        return
    if not wait_named(out, "photo", "green.png"):
        fail("the tap did not show the PNG photo")
        return
    save_copy(out)
    if not tap(out, "bar", "Delete"):
        fail("the photo has no Delete")
        return
    if not tap(out, "dialog", "Allow"):
        fail("Android did not show its dialog for the trash")
        return
    deadline = time.time() + 20
    while time.time() < deadline and "green.png" in names():
        time.sleep(1)
    if "green.png" in names():
        fail("the photo is still in the MediaStore")
    time.sleep(2)
    if any(said == "green.png" for said, _, _ in buttons(dump(out, "after"))):
        fail("the app still shows the photo")
    # The page of the photo that took its place closes first.
    adb("shell", "input", "keyevent", "4")
    time.sleep(1)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
