#!/usr/bin/env python3
"""Drives the Fern Map APK on a running Android emulator.

Usage: emulator_check.py APK TOWN OUT_DIR

The check starts the app and requires its first picture: the sea and the land
have their colours on the screen. The check then turns the internet off in the
app, so that no server has an effect on it. A drag and a fling must give a line with the
times of the frames. A search for a town must put the pin on the map. Then the
check gives the emulator a place with `adb emu geo fix`, and the button "My
place" must show the blue dot there. A different app gives the app a map file,
and the app must keep it after a restart. TOWN is the map file that
town_file.fern writes. The app gets it too, and the emulator drives a part of a
trip in this town: the app must read the next turn to the driver, and its
service must be in the foreground. The back key must close the app. The check
fails on a crash in logcat. OUT_DIR gets the frames, the trees of the screen
and logcat.
"""

from pathlib import Path
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, buttons, count, crashes, downloaded, dump, fail, failures, finish, lines, logcat, read_until, screen, wait_for, wait_more  # noqa: E402

PACKAGE = "dev.fern.map"
ACTIVITY = PACKAGE + "/.Main"
WORLD = Path(__file__).resolve().parent / "assets" / "world.pmtiles"
MIME = "application/vnd.pmtiles"
NAME = "fern-region.pmtiles"
FIRST = r"map: first picture after (\d+) ms, (\d+) tiles, (\d+) names"
MOVED = r"map: (\d+) frames, ([\d.]+) ms each, ([\d.]+) ms at most, (\d+) tiles, (\d+) names"
# The colours of the sea and of the land on the light and on the dark map.
SEA = ((0xA9, 0xD3, 0xEE), (0x12, 0x20, 0x2E))
LAND = ((0xF4, 0xF1, 0xEA), (0x23, 0x26, 0x2B))
PIN = (217, 48, 37)
DOT = (66, 133, 244)
LONGITUDE, LATITUDE = "-0.1276", "51.5072"
# The units of the town around the earth, and the places of its streets. See
# town.fern.
AROUND = 1 << 27
STREET, BLOCK = 100, 160
TURN = r"map: says .*[Tt]urn left onto E9"


def drawn(pixels, colours):
    return max(count(pixels, rgb, 4) for rgb in colours)


def find(out, step, label):
    """The middle of the node with the name `label`. Without one, the middle of
    the first node whose name starts with `label`, or None."""
    return middle(buttons(dump(out, step)), label)


def middle(nodes, label):
    starts = [node for node in nodes if node[0].startswith(label)]
    return next((node[1:] for node in starts if node[0] == label), starts[0][1:] if starts else None)


def says(nodes, text):
    """Whether the name of a node has `text` as one of its parts. The name of
    the map has each text that is over it."""
    return any(text in name.split(", ") for name, _, _ in nodes)


def tap(out, step, label):
    """Taps the node `label`. False when the screen does not show it."""
    found = read_until(lambda: find(out, step, label), bool)
    if not found:
        screen(out, step)
        fail(f"{step}: the screen does not show {label!r}")
        return False
    adb("shell", "input", "tap", str(found[0]), str(found[1]))
    time.sleep(0.5)
    return True


def start():
    adb("shell", "am", "start", "-W", "-n", ACTIVITY)


def colour(out, step, rgb, least, what):
    """The screen gets at least `least` pixels of a colour."""
    seen = read_until(lambda: count(screen(out, step)[2], rgb), lambda n: n >= least)
    print(f"{step}: {seen} pixels of {what}", flush=True)
    if seen < least:
        fail(f"{what} has {seen} pixels, want {least} or more")


def check_picture(out):
    first = wait_for(FIRST, timeout=60)
    if not first:
        fail("the app drew no picture of the map")
        return None
    print(first.group(0), flush=True)
    width, height, pixels = screen(out, "world")
    sea, land = drawn(pixels, SEA), drawn(pixels, LAND)
    # One pixel in each 4 is read.
    least = width * height // 4 // 50
    print(f"world: {sea} pixels of the sea, {land} of the land", flush=True)
    if sea < least or land < least:
        fail(f"the map has {sea} pixels of the sea and {land} of the land, want {least} or more")
    return width, height


def go_offline(out):
    if tap(out, "menu-offline", "Map files") and tap(out, "internet", "Use the internet, on"):
        adb("shell", "input", "keyevent", "4")
        time.sleep(1)


def check_moves(out, width, height):
    """Each movement starts after a pause, and the next one writes the times
    of the one before it."""
    before = len(lines(MOVED))
    for x0, x1, ms in ((0.8, 0.2, 600), (0.2, 0.8, 120), (0.8, 0.2, 120)):
        adb("shell", "input", "swipe", str(int(width * x0)), str(height // 2), str(int(width * x1)), str(height // 2), str(ms))
        time.sleep(3)
    if not wait_more(MOVED, before):
        fail("the app wrote no times of the frames of a movement")
    for m in lines(MOVED):
        print(f"movement: {m[0]} frames, {m[1]} ms each, {m[2]} ms at most", flush=True)
    screen(out, "moved")


def check_search(out, width):
    if not tap(out, "bar", "Search") or not tap(out, "field", "A town"):
        return
    time.sleep(1)
    adb("shell", "input", "text", "Reykjav")
    # The full name: the system keeps a node with the text that it typed.
    if not tap(out, "found", "Reykjavík"):
        return
    time.sleep(3)
    # The pin is 48 dp wide, which is a part of a screen of 411 dp.
    colour(out, "pin", PIN, (width // 20) ** 2, "the pin")
    tap(out, "card", "Close")


def check_place(out, width):
    if not tap(out, "locate", "My place"):
        return
    if not wait_for(r"map: place on true"):
        fail("the app did not start the fixes")
        return
    deadline = time.time() + 20
    while time.time() < deadline:
        adb("emu", "geo", "fix", LONGITUDE, LATITUDE, check=False)
        time.sleep(1)
        if count(screen(out, "place")[2], DOT) >= (width // 50) ** 2:
            break
    colour(out, "place", DOT, (width // 50) ** 2, "the blue dot")


def give(name, path):
    """Opens the map file `path` in the app, as a files app does."""
    shell = ["su", "shell"] if adb("shell", "id", "-u").strip() == "0" else []
    uri = downloaded(name, MIME, Path(path).read_bytes())
    if not uri:
        return None, ""
    said = adb("shell", *shell, "am", "start", "-W", "--grant-read-uri-permission", "-a", "android.intent.action.VIEW",
               "-d", uri, "-t", MIME, "-p", PACKAGE, check=False)
    return uri, said.strip()


def check_file(out):
    uri, said = give(NAME, WORLD)
    if not uri:
        return
    if not wait_for(r"map: 1 map files"):
        fail(f"the app did not take the map file: {said}")
        return
    adb("shell", "content", "delete", "--uri", uri, check=False)
    adb("shell", "am", "force-stop", PACKAGE)
    pictures = len(lines(FIRST))
    start()
    if not wait_more(FIRST, pictures, timeout=60):
        fail("the app drew no picture after a restart")
        return
    if tap(out, "menu", "Map files") and not read_until(lambda: find(out, "files", "Show fern-region"), bool):
        fail("the app lost the map file at a restart")


def degrees(across, down):
    """The longitude and the latitude of a place between the streets of the
    town. It is on the equator, where the two have the same scale."""
    return tuple(f"{(STREET + BLOCK * street) / AROUND * 360 * sign:.7f}" for street, sign in ((across, 1), (down, -1)))


def drive_to(across, down):
    adb("emu", "geo", "fix", *degrees(across, down), check=False)
    time.sleep(1)


def check_drive(out, town):
    uri, said = give("fern-town.pmtiles", town)
    if not uri:
        return
    if not wait_for(r"map: 2 map files"):
        fail(f"the app did not take the town: {said}")
        return
    adb("shell", "content", "delete", "--uri", uri, check=False)
    longitude, latitude = (f"{float(d):.5f}" for d in degrees(17, 9))
    if not tap(out, "town", "Search") or not tap(out, "address", "A town"):
        return
    time.sleep(1)
    adb("shell", "input", "text", f"{latitude},{longitude}")
    if not tap(out, "pair", f"{latitude}, {longitude}") or not tap(out, "place-card", "Route"):
        return
    deadline = time.time() + 30
    while time.time() < deadline and not find(out, "trip", "Start"):
        drive_to(2, 3)
    if not tap(out, "trip", "Start"):
        return
    # From the street E3 to E8 on S2, with a speed of 13 metres each second.
    for quarter in range(1, 21):
        drive_to(2, 3 + quarter / 4)
        if lines(TURN):
            break
    screen(out, "drive")
    for m in lines(r"map: says (.*)"):
        print(f"drive: the voice says {m!r}", flush=True)
    if not wait_for(TURN):
        fail("the app did not read the next turn")
    if not read_until(lambda: says(buttons(dump(out, "drive-turn")), "Turn left onto E9"), bool):
        fail("the tree of the screen does not have the next turn")
    service = adb("shell", "dumpsys", "activity", "services", PACKAGE, check=False)
    if "isForeground=true" not in service:
        fail("the service of the drive is not in the foreground")
    tap(out, "drive", "End")
    tap(out, "place-card", "Close")


def main(apk, town, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("shell", "cmd", "location", "set-location-enabled", "true", check=False)
    adb("uninstall", PACKAGE, check=False)
    adb("install", "-g", apk)
    adb("logcat", "-c")
    start()
    size = check_picture(out)
    if size:
        go_offline(out)
        check_moves(out, *size)
        check_search(out, size[0])
        check_place(out, size[0])
        check_file(out)
        check_drive(out, town)

    closed = False
    for _ in range(4):
        adb("shell", "input", "keyevent", "4")
        closed = bool(wait_for(r"map: closed", timeout=5))
        if closed:
            break
    if not closed:
        fail("the back key did not close the app")

    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in crashes(log):
        fail("logcat: " + line)
    if failures:
        print(f"{len(failures)} failures", flush=True)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    main(*sys.argv[1:])
