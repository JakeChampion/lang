#!/usr/bin/env python3
"""Drives the live wallpaper of the Fluid APK on a running Android device
or emulator.

Usage: wallpaper_check.py APK OUT_DIR [OTHER_APK]

It installs the APK, which fern -apk wrote. It starts the settings activity
of the wallpaper, changes one setting with a tap, and requires that a new
process of the app reads that setting from its file.

Then it opens the preview of the wallpaper picker with the intent
android.service.wallpaper.CHANGE_LIVE_WALLPAPER. It requires the engine of
the preview in the log of the app, and a fluid on its surface. It sets the
wallpaper with the buttons of the picker, which UI Automator finds. On the
home screen it then requires the engine of the home screen, frames of a
fluid that moves, a touch, the colours for the system, the dark theme and
the battery saver of the system in the app, no frame while a window covers
the wallpaper, and a second engine for a preview while the first one
lives.

Then it adds the Quick Settings tile of the app with cmd statusbar, and
clicks it. It requires the next palette in the log of the app, new colours
for the system, and dye of the palette on the home screen. It starts the
settings activity again, in the loop that the wallpaper holds, and changes
the palette there.

OTHER_APK is the APK of tests/android/wallpaper, a second live wallpaper.
With it, the check sets that wallpaper in place of the one of the app.
Android then destroys the service of the app, and the check requires that
the loop of the app ends after the onDestroy of the service.

It fails on a crash in logcat. OUT_DIR gets the frames, the trees of UI
Automator and logcat.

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
SETTINGS = PACKAGE + "/" + PACKAGE + ".Settings"
TILE = PACKAGE + "/" + PACKAGE + ".Palette"
# The package and the service of tests/android/wallpaper.
OTHER_PACKAGE = "dev.fern.papertest"
OTHER_SERVICE = OTHER_PACKAGE + "/" + OTHER_PACKAGE + ".Paper"
# The palettes of the app, in the order that a click on the tile goes
# through them.
PALETTES = ["cycle", "ember", "forest", "ocean", "violet"]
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


def is_set(service=SERVICE):
    """The system has the service `service` as its wallpaper."""
    state = adb("shell", "dumpsys", "wallpaper", check=False)
    return re.search(r"[wW]allpaperComponent=ComponentInfo\{" + re.escape(service) + r"\}", state) is not None


def row_place(log, word):
    """The middle of the row `word` of the settings screen, from the last
    line that the app wrote about it in `log`, or None."""
    found = re.findall(r"fluid: settings row " + re.escape(word) + r" (\d+),(\d+)", log)
    if not found:
        return None
    return int(found[-1][0]), int(found[-1][1])


def last_prefs(log):
    """The palette, the drift and the thrift that the last loop of the app
    read at its start, from `log`, or None."""
    found = re.findall(r"fluid: prefs palette (\w+) drift (true|false) thrift (true|false)", log)
    if not found:
        return None
    return found[-1][0], found[-1][1] == "true", found[-1][2] == "true"


def palette_now(log):
    """The palette of the app at the end of `log`: the one of the last
    change, else the one that the last loop read at its start, else the
    default."""
    at = -1
    word = PALETTES[0]
    for m in re.finditer(r"fluid: (?:prefs palette|palette) (\w+)", log):
        if m.start() > at:
            at = m.start()
            word = m.group(1)
    return word


def next_palette(word):
    """The palette that a click on the tile selects after `word`."""
    return PALETTES[(PALETTES.index(word) + 1) % len(PALETTES)]


def ended_after(log, first, second):
    """True when `log` has a match of `second` after its last match of
    `first`."""
    at = [m.end() for m in re.finditer(first, log)]
    return bool(at) and re.search(second, log[at[-1]:]) is not None


def warmth(pixels, step=4):
    """The mean of the red channel less the blue channel of `pixels`, when
    one pixel in each `step` is read."""
    total = 0
    n = 0
    for at in range(0, len(pixels) - 3, 4 * step):
        total += pixels[at] - pixels[at + 2]
        n += 1
    return total / n if n else 0.0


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


def confirm(out, service=SERVICE, name="picker"):
    """Taps the buttons of the picker until the system has the wallpaper
    `service`. False when it does not get it in 8 taps. The trees go to
    OUT with the name `name`."""
    for step in range(8):
        deadline = time.time() + 5
        while time.time() < deadline:
            if is_set(service):
                return True
            time.sleep(0.5)
        found = buttons(dump(out, f"{name}-{step}"))
        target = choose(found)
        if not target:
            print("picker: no button among " + ", ".join(sorted({name for name, _, _ in found})), flush=True)
            continue
        print(f"picker: tap {target[0]!r} at {target[1]},{target[2]}", flush=True)
        adb("shell", "input", "tap", str(target[1]), str(target[2]))
    return is_set(service)


def open_preview(service=SERVICE):
    adb("shell", "am", "start", "-W", "-a", "android.service.wallpaper.CHANGE_LIVE_WALLPAPER",
        "--ecn", "android.service.wallpaper.extra.LIVE_WALLPAPER_COMPONENT", service, check=False)


def open_settings(out, name):
    """Starts the settings activity, and waits for its window and for the
    places of its rows. OUT gets its tree and its frame with the name
    `name`. False when the app wrote no line about the window."""
    windows = len(lines(r"fluid: settings window \d+x\d+"))
    adb("shell", "am", "start", "-W", "-n", SETTINGS, check=False)
    if not wait_more(r"fluid: settings window \d+x\d+", windows, 30):
        fail(f"{name}: the settings activity gave no window to the loop of the app")
        dump(out, name + "-no-window")
        return False
    # The insets of the window come after the window, and move the rows.
    time.sleep(2)
    found = buttons(dump(out, name))
    screen(out, name)
    print(f"{name}: the tree has " + ", ".join(sorted({text for text, _, _ in found})), flush=True)
    return True


def tap_row(word, expect, name):
    """Taps the row `word` of the settings screen, and requires a new line
    of the app that matches `expect`."""
    place = row_place(logcat(), word)
    if not place:
        fail(f"{name}: the app wrote no place for the row {word} of the settings screen")
        return False
    before = len(lines(expect))
    adb("shell", "input", "tap", str(place[0]), str(place[1]))
    if not wait_more(expect, before, 15):
        fail(f"{name}: a tap on the row {word} at {place[0]},{place[1]} gave no line {expect!r}")
        return False
    return True


def settings_file(out):
    """The checks of the settings activity with no wallpaper: a tap changes
    a setting, and a new process of the app reads it from the file."""
    if not open_settings(out, "settings"):
        return
    first = last_prefs(logcat())
    if first != (PALETTES[0], True, True):
        fail(f"the app started with the settings {first}, not with the defaults")
    if not tap_row("drift", r"fluid: drift false", "settings"):
        return
    screen(out, "settings-drift-off")
    # No wallpaper is set, so the stop of the app changes no wallpaper.
    adb("shell", "am", "force-stop", PACKAGE)
    loops = len(lines(r"fluid: prefs palette"))
    if not open_settings(out, "settings-again"):
        return
    if not wait_more(r"fluid: prefs palette", loops, 15):
        fail("the new process of the app wrote no line about its settings")
    elif last_prefs(logcat()) != (PALETTES[0], False, True):
        fail(f"the new process of the app read the settings {last_prefs(logcat())}, not the drift that the tap turned off")
    # The wallpaper needs its splats with no touch for the checks below.
    tap_row("drift", r"fluid: drift true", "settings-again")
    ended = len(lines(r"fluid: destroyed"))
    adb("shell", "input", "keyevent", "4")
    if not wait_more(r"fluid: destroyed", ended, 20):
        fail("the loop of the app did not end after the back key closed the settings activity")


def dye(out, name, width, height):
    """The warmth of the home screen with new dye of a swipe on it, after
    the dye of the palette before it went away."""
    time.sleep(8)
    adb("shell", "input", "swipe", str(width // 4), str(height // 2), str(3 * width // 4), str(height * 3 // 5), "600")
    _, _, pixels = screen(out, name)
    warm = warmth(pixels)
    print(f"{name}: warmth {warm:.3f}", flush=True)
    return warm


def click_tile(out, name):
    """Opens the Quick Settings panel, clicks the tile, and closes the
    panel. It requires the next palette in the log of the app, new colours
    for the system, and a tile that took what the app shows on it. It gives
    the palette that the app has then."""
    word = next_palette(palette_now(logcat()))
    # Android shows the tile when its page of the panel shows, or at the
    # click. The line has "true" when the tile took its state and its texts.
    listening = len(lines(r"fluid: tile listening true"))
    adb("shell", "cmd", "statusbar", "expand-settings", check=False)
    time.sleep(2)
    changes = len(lines(rf"fluid: palette {word}\b"))
    told = len(lines(r"fluid: paper colors \d+ true"))
    adb("shell", "cmd", "statusbar", "click-tile", TILE, check=False)
    if not wait_more(rf"fluid: palette {word}\b", changes, 20):
        fail(f"{name}: a click on the tile did not select the palette {word}")
    elif not wait_more(r"fluid: paper colors \d+ true", told, 20):
        fail(f"{name}: the system did not take the colours of the palette {word}")
    if len(lines(r"fluid: tile listening true")) <= listening:
        fail(f"{name}: the tile did not take its state and its texts from the app")
    time.sleep(1)
    found = buttons(dump(out, name))
    screen(out, name)
    print(f"{name}: the tree has " + ", ".join(sorted({text for text, _, _ in found})), flush=True)
    adb("shell", "cmd", "statusbar", "collapse", check=False)
    return palette_now(logcat())


def tile(out):
    """The checks of the Quick Settings tile, while the wallpaper shows on
    the home screen. The dark theme has a black background, on which the
    dye shows its colour."""
    width, height, _ = screen(out, "tile-home")
    dark = len(lines(r"fluid: paper dark true saver"))
    adb("shell", "cmd", "uimode", "night", "yes", check=False)
    if not wait_more(r"fluid: paper dark true saver", dark, 20):
        fail("the app did not read the dark theme of the system before the checks of the tile")
    adb("shell", "cmd", "statusbar", "add-tile", TILE, check=False)
    # Each click selects the next palette: ember is warm, and ocean is not.
    warm = None
    cold = None
    for step in range(len(PALETTES)):
        now = click_tile(out, f"tile-{step}")
        if now == "ember":
            warm = dye(out, "tile-ember", width, height)
        if now == "ocean":
            cold = dye(out, "tile-ocean", width, height)
            break
    if warm is None or cold is None:
        fail("the clicks on the tile did not select the palettes ember and ocean")
    elif warm - cold < 1.0:
        fail(f"the home screen is not more red with the palette ember ({warm:.3f}) than with the palette ocean ({cold:.3f})")
    adb("shell", "cmd", "uimode", "night", "no", check=False)

    # The settings activity takes over the loop that the wallpaper holds.
    if open_settings(out, "settings-live"):
        word = next_palette(palette_now(logcat()))
        tap_row("palette", rf"fluid: palette {word}\b", "settings-live")
        screen(out, "settings-live-palette")
        left = len(lines(r"fluid: settings false"))
        adb("shell", "input", "keyevent", "4")
        if not wait_more(r"fluid: settings false", left, 20):
            fail("settings-live: the back key did not end the settings activity")
    adb("shell", "cmd", "statusbar", "remove-tile", TILE, check=False)
    adb("shell", "input", "keyevent", "3")
    time.sleep(2)
    # Android gives onTileAdded and onTileRemoved when it binds the service
    # for them, which this check does not require.
    for event in ("added", "removed", "stopped", "service destroyed"):
        print(f"tile: {len(lines('fluid: tile ' + event))} lines of the app about {event}", flush=True)


def replaced(out, other):
    """Sets the wallpaper of the APK `other` in place of the one of the
    app, and requires that the loop of the app ends after the onDestroy of
    its service."""
    adb("install", "-r", other)
    gone = len(lines(r"fluid: paper service destroyed"))
    open_preview(OTHER_SERVICE)
    if not confirm(out, OTHER_SERVICE, "other-picker"):
        fail("the picker did not set the second wallpaper: dumpsys wallpaper does not name " + OTHER_SERVICE)
        screen(out, "other-not-set")
        return
    adb("shell", "input", "keyevent", "3")
    if not wait_more(r"fluid: paper service destroyed", gone, 60):
        fail("Android did not destroy the service of the wallpaper after another wallpaper took its place")
        return
    deadline = time.time() + 60
    while time.time() < deadline:
        if ended_after(logcat(), r"fluid: paper service destroyed", r"fluid: destroyed"):
            return
        time.sleep(0.5)
    log = logcat()
    held = len(re.findall(r"fluid: tile service destroyed", log))
    fail(f"the loop of the app did not end after the onDestroy of the service of the wallpaper: {held} lines about the onDestroy of the service of the tile")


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
    adb("shell", "cmd", "battery", "unplug", check=False)
    adb("shell", "cmd", "power", "set-mode", "1", check=False)
    if not wait_for(r"fluid: paper dark (?:true|false) saver true", 20):
        fail("the app did not read the battery saver of the system")
    else:
        saved = frames_after(r"fluid: paper dark (?:true|false) saver true")
        if saved is None:
            fail("the app wrote no line about its frames with the battery saver on")
        elif saved > 125:
            fail(f"the app drew {saved} frames in a line of 5 seconds with the battery saver on, not 100")
    adb("shell", "cmd", "power", "set-mode", "0", check=False)
    adb("shell", "cmd", "battery", "reset", check=False)
    if not wait_for(r"fluid: paper dark (?:true|false) saver true[\s\S]*fluid: paper dark (?:true|false) saver false", 20):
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


def main(apk, out, other=None):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    # The app starts with the default settings.
    adb("shell", "pm", "clear", PACKAGE)
    adb("logcat", "-c")
    try:
        settings_file(out)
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
                tile(out)
                if other:
                    replaced(out, other)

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
        adb("shell", "cmd", "statusbar", "collapse", check=False)
        adb("shell", "cmd", "statusbar", "remove-tile", TILE, check=False)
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
