#!/usr/bin/env python3
"""Drives the live wallpaper of the Fluid APK on a running Android device
or emulator.

Usage: wallpaper_check.py APK OUT_DIR

It installs the APK, which fern -apk wrote, and opens the preview of the
wallpaper picker with the intent
android.service.wallpaper.CHANGE_LIVE_WALLPAPER. It requires the engine of
the preview in the log of the app, and a fluid on its surface. It sets the
wallpaper with the buttons of the picker, which UI Automator finds. On the
home screen it then requires the engine of the home screen, frames of a
fluid that moves, a touch, the colours for the system, the dark theme and
the battery saver of the system in the app, no frame while a window covers
the wallpaper, and a second engine for a preview while the first one
lives. It fails on a crash in logcat. OUT_DIR gets the frames, the trees of
UI Automator and logcat.

At its end the check removes the app, so the device has its first wallpaper
again.
"""

from pathlib import Path
import re
import subprocess
import sys
import time
import xml.etree.ElementTree as ET

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, crashes, fail, finish, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.fluid"
SERVICE = PACKAGE + "/" + PACKAGE + ".Paper"
TREE = "/sdcard/fluid-wallpaper-ui.xml"

# The buttons of the wallpaper picker that set a wallpaper, from the one
# that the check taps first. A picker shows the button of the preview, and
# then asks which screen gets the wallpaper.
BUTTONS = [
    r"home( screen)? (and|&) lock screens?",
    r"home screen",
    r"set wallpaper",
    r"apply",
    r"set",
    r"ok",
]

# The errors of a class that ART cannot use, which the crash lines of
# tests/android/emulator.py do not all have.
CLASS_ERRORS = re.compile(r"NoSuchMethodError|NoSuchFieldError|NoClassDefFoundError|IncompatibleClassChangeError")


def lines(pattern):
    """Each match of `pattern` in logcat."""
    return re.findall(pattern, logcat())


def wait_more(pattern, before, timeout=30):
    """True when logcat has more matches of `pattern` than `before` within
    `timeout` seconds."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        if len(lines(pattern)) > before:
            return True
        time.sleep(0.5)
    return False


def is_set():
    """The system has the service of the app as its wallpaper."""
    state = adb("shell", "dumpsys", "wallpaper", check=False)
    return re.search(r"[wW]allpaperComponent=ComponentInfo\{" + re.escape(SERVICE) + r"\}", state) is not None


def buttons(xml):
    """The name and the middle of each node of a uiautomator dump that has
    a text or a content description."""
    try:
        tree = ET.fromstring(xml)
    except ET.ParseError:
        return []
    out = []
    for node in tree.iter("node"):
        bounds = re.fullmatch(r"\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]", node.get("bounds", ""))
        if not bounds:
            continue
        x, y, right, bottom = map(int, bounds.groups())
        if right <= x or bottom <= y:
            continue
        for name in (node.get("text"), node.get("content-desc")):
            if name:
                out.append((name.strip(), (x + right) // 2, (y + bottom) // 2))
    return out


def dump(out, step):
    # A dump that fails must not give the tree of the screen before it.
    adb("shell", "rm", "-f", TREE, check=False)
    adb("shell", "uiautomator", "dump", TREE, check=False)
    xml = adb("shell", "cat", TREE, check=False)
    with open(f"{out}/{step}.xml", "w") as f:
        f.write(xml)
    return xml


def choose(found):
    """The node of `found` that the check taps: the first one whose name is
    a button of BUTTONS, in the order of BUTTONS. None when there is none."""
    for pattern in BUTTONS:
        for name, x, y in found:
            if re.fullmatch(pattern, name, re.IGNORECASE):
                return name, x, y
    return None


def confirm(out):
    """Taps the buttons of the picker until the system has the wallpaper of
    the app. False when it does not get it in 8 taps."""
    for step in range(8):
        deadline = time.time() + 5
        while time.time() < deadline:
            if is_set():
                return True
            time.sleep(0.5)
        found = buttons(dump(out, f"picker-{step}"))
        target = choose(found)
        if not target:
            print("picker: no button among " + ", ".join(sorted({name for name, _, _ in found})), flush=True)
            continue
        print(f"picker: tap {target[0]!r} at {target[1]},{target[2]}", flush=True)
        adb("shell", "input", "tap", str(target[1]), str(target[2]))
    return is_set()


def open_preview():
    adb("shell", "am", "start", "-W", "-a", "android.service.wallpaper.CHANGE_LIVE_WALLPAPER",
        "--ecn", "android.service.wallpaper.extra.LIVE_WALLPAPER_COMPONENT", SERVICE, check=False)


def colours(pixels, step=16):
    """The count of the different colours of one pixel in each `step`, and
    the part of those pixels that have the most common colour."""
    seen = {}
    for at in range(0, len(pixels), 4 * step):
        rgb = pixels[at:at + 3]
        seen[rgb] = seen.get(rgb, 0) + 1
    total = sum(seen.values())
    return len(seen), max(seen.values()) / total if total else 1.0


def differ(a, b, step=4):
    """The part of the pixels of two frames of one size that differ by more
    than 8 in a channel, when one pixel in each `step` is read."""
    if len(a) != len(b) or not a:
        return 1.0
    n = 0
    total = 0
    for at in range(0, len(a), 4 * step):
        total += 1
        if any(abs(a[at + k] - b[at + k]) > 8 for k in range(3)):
            n += 1
    return n / total


def moving(out, name):
    """True when the screen changes between two frames that are 1.5 seconds
    apart, in one of 4 pairs. The fluid moves, and the icons of the home
    screen do not. It also requires that the screen is not one flat
    colour."""
    for k in range(4):
        _, _, first = screen(out, f"{name}-{k}a")
        time.sleep(1.5)
        _, _, second = screen(out, f"{name}-{k}b")
        count, most = colours(second)
        part = differ(first, second)
        print(f"{name}-{k}: {count} colours, the most common one on {most:.3f}, {part:.4f} of the pixels changed", flush=True)
        if count < 16 or most > 0.98:
            continue
        if part > 0.005:
            return True
    return False


def saver_on(timeout=20):
    """Turns the battery saver of the system on, and tells if the system did
    it. The system refuses the battery saver while it has power, and it reads
    `cmd battery unplug` some time after that command returns. The check
    thus gives the command of the battery saver again until the setting of
    the system has it."""
    adb("shell", "cmd", "battery", "unplug", check=False)
    deadline = time.time() + timeout
    while time.time() < deadline:
        adb("shell", "cmd", "power", "set-mode", "1", check=False)
        if adb("shell", "settings", "get", "global", "low_power", check=False).strip() == "1":
            return True
        time.sleep(0.5)
    return False


def frames_after(marker, timeout=25):
    """The frame count of the second line about the frames that the app
    wrote after the last log line that matches `marker`, or None. The first
    such line can have frames from before the marker."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        log = logcat()
        at = [m.end() for m in re.finditer(marker, log)]
        if at:
            found = re.findall(r"fluid: paper drew (\d+) frames, longest (\d+) ms", log[at[-1]:])
            if len(found) >= 2:
                print(f"frames: {found[1][0]} in a report, longest {found[1][1]} ms", flush=True)
                return int(found[1][0])
        time.sleep(1)
    return None


def home_screen(out):
    """The checks of the engine of the home screen."""
    adb("shell", "input", "keyevent", "3")
    made = wait_for(r"fluid: paper created (\d+) preview false", 30)
    if not made:
        fail("no engine of the home screen in logcat")
        return
    slot = made.group(1)
    if not wait_for(rf"fluid: paper visible {slot} true", 30):
        fail("the engine of the home screen is not visible")
    if not wait_for(rf"fluid: paper surface {slot} \d+x\d+", 30):
        fail("the engine of the home screen got no canvas on its surface")
    if not wait_for(r"fluid: paper colors \d+ true", 30):
        fail("the system did not take the colours of the wallpaper")
    time.sleep(2)
    if not moving(out, "home"):
        fail("the home screen shows no fluid that moves")
    width, height, _ = screen(out, "home-size")

    # A swipe on the home screen gives its touches to the wallpaper.
    before = len(lines(rf"fluid: paper touch {slot} "))
    adb("shell", "input", "swipe", str(width // 4), str(height // 2), str(3 * width // 4), str(height * 3 // 5), "600")
    if not wait_more(rf"fluid: paper touch {slot} ", before, 15):
        fail("the wallpaper got no touch from the home screen")

    # The app reads the theme of the system again while it draws.
    state = lines(r"fluid: paper dark (true|false) saver (?:true|false)")
    if not state:
        fail("the app wrote no line about the theme and the battery saver")
        return
    other = "false" if state[-1] == "true" else "true"
    adb("shell", "cmd", "uimode", "night", "yes" if other == "true" else "no", check=False)
    themed = wait_for(rf"fluid: paper dark {other} saver", 20)
    adb("shell", "cmd", "uimode", "night", "no", check=False)
    if not themed:
        fail(f"the app did not read the dark theme {other} of the system")

    # With the battery saver on, the app draws 20 frames in a second: a line
    # about 5 seconds of frames has 100 of them.
    saving = saver_on()
    read = saving and wait_for(r"fluid: paper dark (?:true|false) saver true", 20)
    if not saving:
        fail("the system did not turn its battery saver on")
    elif not read:
        fail("the app did not read the battery saver of the system")
    else:
        saved = frames_after(r"fluid: paper dark (?:true|false) saver true")
        if saved is None:
            fail("the app wrote no line about its frames with the battery saver on")
        elif saved > 125:
            fail(f"the app drew {saved} frames in a line of 5 seconds with the battery saver on, not 100")
    adb("shell", "cmd", "power", "set-mode", "0", check=False)
    adb("shell", "cmd", "battery", "reset", check=False)
    if read and not wait_for(r"fluid: paper dark (?:true|false) saver true[\s\S]*fluid: paper dark (?:true|false) saver false", 20):
        fail("the app did not read that the battery saver is off again")

    # A window that covers the wallpaper stops its frames.
    adb("shell", "am", "start", "-W", "-a", "android.settings.SETTINGS", check=False)
    if not wait_for(rf"fluid: paper visible {slot} true[\s\S]*fluid: paper visible {slot} false", 30):
        fail("the engine of the home screen is visible below the Settings app")
    else:
        time.sleep(1)
        drew = len(lines(r"fluid: paper (?:drew \d+ frames|first frame)"))
        time.sleep(8)
        if len(lines(r"fluid: paper (?:drew \d+ frames|first frame)")) != drew:
            fail("the app drew frames while no engine was visible")

    # The preview of the picker is a second engine while the first one
    # lives.
    previews = len(lines(r"fluid: paper created \d+ preview true"))
    gone = len(lines(rf"fluid: paper destroyed {slot}\b"))
    open_preview()
    if not wait_more(r"fluid: paper created \d+ preview true", previews, 30):
        fail("the picker made no engine for its preview while the wallpaper was set")
    else:
        second = lines(r"fluid: paper created (\d+) preview true")[-1]
        if second == slot or len(lines(rf"fluid: paper destroyed {slot}\b")) != gone:
            fail("the engine of the preview took the place of the engine of the home screen")
        if not wait_for(rf"fluid: paper surface {second} \d+x\d+", 30):
            fail("the second engine got no canvas on its surface")
        time.sleep(2)
        screen(out, "second-preview")
    visible = len(lines(rf"fluid: paper visible {slot} true"))
    adb("shell", "input", "keyevent", "4")
    adb("shell", "am", "force-stop", "com.android.settings", check=False)
    adb("shell", "input", "keyevent", "3")
    if not wait_more(rf"fluid: paper visible {slot} true", visible, 30):
        fail("the engine of the home screen is not visible again")


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("logcat", "-c")
    try:
        open_preview()
        preview = wait_for(r"fluid: paper created (\d+) preview true", 60)
        if not preview:
            fail("the picker made no engine for its preview: no line of it in logcat")
            dump(out, "no-preview")
            screen(out, "no-preview")
        else:
            gpu = wait_for(r"fluid: paper gpu (true|false)", 60)
            if not gpu or gpu.group(1) != "true":
                fail("the GPU of the device does not run the simulation of the wallpaper")
            if not wait_for(r"fluid: paper first frame on \d+ engines", 30):
                fail("the app drew no frame on the engine of the preview")
            time.sleep(2)
            if not moving(out, "preview"):
                fail("the preview of the picker shows no fluid that moves")
            if not confirm(out):
                fail("the picker did not set the wallpaper: dumpsys wallpaper does not name " + SERVICE)
                screen(out, "not-set")
            else:
                home_screen(out)

        log = logcat()
        with open(f"{out}/logcat.txt", "w") as f:
            f.write(log)
        for line in crashes(log):
            fail("logcat: " + line)
        everything = adb("logcat", "-d", "-v", "brief", check=False)
        for line in everything.splitlines():
            if PACKAGE in line and CLASS_ERRORS.search(line):
                fail("logcat: " + line)
    finally:
        adb("shell", "cmd", "uimode", "night", "no", check=False)
        adb("shell", "cmd", "power", "set-mode", "0", check=False)
        adb("shell", "cmd", "battery", "reset", check=False)
        adb("shell", "input", "keyevent", "3", check=False)
        # The device has its first wallpaper again without the app.
        adb("uninstall", PACKAGE, check=False)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:3])
