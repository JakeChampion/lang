#!/usr/bin/env python3
"""Drives the keyboard APK on a running Android device or emulator.

Usage: emulator_check.py APK TODO_APK EDITOR_APK OUT_DIR

It installs the keyboard and the to-do app, which has a text field. It
starts the activity of the keyboard and requires its page. Then it selects
the keyboard as the input method and taps the text field of the to-do
app. It finds the keys by the red label of the microphone key. It taps the
keys H, I and space. An accessibility service must then find a node for
each key at its place. The check taps the microphone key. The app has no
permission for the microphone then, so the check requires that no
dictation starts. It grants the permission and taps the microphone key
again. The stub recognizer gives its words while the microphone of the
emulator is open, and the check requires the red dot of a dictation. The
enter key adds the item, the back key closes the to-do app, and the check
requires the line of that app in logcat with the text. The app of
tests/android/editor then shows a text field of Android with many lines.
The check uses each function that changes a text or moves the cursor, and
it reads the text of the field after each one. A key of a different
keyboard then removes a character during a dictation, and the dictation
must write no more words. The check fails on a crash in logcat. At the end it gives the device its first input method again.
OUT_DIR gets the frames and logcat.
"""

from html import unescape
from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, count, crashes, fail, failures, finish, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.dictate"
METHOD = PACKAGE + "/.Keys"
TODO = "dev.fern.todo"
EDITOR = "dev.fern.editortest"
# The primary color of the to-do app, in its light theme and its dark theme.
PRIMARY = ((103, 80, 164), (208, 188, 255))
# A marker for the red of the app. A small dot of a label mixes with the
# color of its key, so `red` takes each color near that red.
RED = "red"
INK = (255, 255, 255)
# The height of the keys in dp, as app.fern has it.
HEIGHT_DP = 260
MIN_PIXELS = 40
STUB_WORDS = "this is the stub recognizer"
WANT = "hi " + STUB_WORDS + "."


def red(r, g, b):
    """True for the red of the app, pure or mixed with a dark key."""
    return r >= 80 and r >= 2 * g + 20 and r >= 2 * b + 20


def middle(pixels, width, colors, box):
    """The middle of the pixels in `box`, which is x0, y0, x1 and y1, that
    have one of `colors`, and how many there are. `RED` is each red of the
    app."""
    x0, y0, x1, y1 = box
    n = sx = sy = 0
    for y in range(y0, y1):
        row = y * width * 4
        for x in range(x0, x1):
            at = row + x * 4
            rgb = (pixels[at], pixels[at + 1], pixels[at + 2])
            if red(*rgb) if colors == RED else rgb in colors:
                n += 1
                sx += x
                sy += y
    if n == 0:
        return 0, 0, 0
    return sx // n, sy // n, n


def key_at(width, view_top, view_h, row, column):
    """The middle of the key in the row `row` of four whose middle is at
    `column` of 20 half columns, as keys.fern puts the keys."""
    strip = view_h // 5
    row_h = (view_h - strip) // 4
    return width * column // 20, view_top + strip + row * row_h + row_h // 2


def tap(x, y):
    adb("shell", "input", "tap", str(x), str(y))
    time.sleep(1)


def keys_back(out, name):
    """Waits until the keys are on the screen."""
    n = 0
    deadline = time.time() + 20
    while time.time() < deadline and n < MIN_PIXELS:
        time.sleep(1)
        width, height, pixels = screen(out, name)
        _, _, n = middle(pixels, width, RED, (0, height // 2, width, height))
    return n >= MIN_PIXELS


def unfold(out, width, height):
    """The screen gets a new size while it is off, as when the person opens
    a foldable phone. The editor keeps the focus, so the keys must come
    back with no touch. Only the height changes, because the activity of
    the to-do app starts again at a new smallest width."""
    adb("shell", "input", "keyevent", "223")  # sleep
    time.sleep(2)
    adb("shell", "wm", "size", f"{width}x{height * 9 // 10}")
    time.sleep(2)
    adb("shell", "input", "keyevent", "224")  # wake up
    adb("shell", "wm", "dismiss-keyguard")
    if not keys_back(out, "unfolded"):
        fail("the keys did not come back after a new size of the screen")
    adb("shell", "wm", "size", "reset")
    if not keys_back(out, "folded"):
        fail("the keys did not come back at the first size of the screen")


def nodes(out, name, package):
    """The text and the bounds of each node of `package` on the screen. An
    accessibility service reads them: uiautomator dumps each window."""
    adb("shell", "uiautomator", "dump", "--windows", "/sdcard/dictate-ui.xml", check=False)
    tree = adb("exec-out", "cat", "/sdcard/dictate-ui.xml", check=False)
    with open(f"{out}/{name}.xml", "w") as f:
        f.write(tree)
    found = []
    for node in re.findall(r"<node [^>]*>", tree):
        text = re.search(r' text="([^"]*)"', node)
        box = re.search(r'bounds="\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]"', node)
        if f'package="{package}"' in node and text and box:
            found.append((unescape(text.group(1)), [int(n) for n in box.groups()], node))
    return found


def named(out, want):
    """Each name of `want` must have a node that holds its place."""
    found = nodes(out, "keys", PACKAGE)
    if not found:
        fail("the accessibility tree has no window of the keyboard")
        return
    for name, (x, y) in want.items():
        places = [box for text, box, _ in found if text == name]
        if not any(l <= x < r and t <= y < b for l, t, r, b in places):
            fail(f"no node {name!r} at {x},{y}: {places}")


def key_places(out, name):
    """The middle of each key on the screen, by its name in small letters."""
    return {text.lower(): ((l + r) // 2, (t + b) // 2) for text, (l, t, r, b), _ in nodes(out, name, PACKAGE)}


def field_now(out, name):
    """The text of the text field of Android in small letters, or None."""
    fields = [text for text, _, node in nodes(out, name, EDITOR) if 'class="android.widget.EditText"' in node]
    return fields[0].lower() if fields else None


def field_text(out, name, want, step):
    """Waits until the text field of Android has the text `want`."""
    text = None
    for _ in range(4):
        text = field_now(out, name)
        if text == want:
            return
        time.sleep(1)
    fail(f"{step}: the field has {text!r}, not {want!r}")


def change_text(out):
    """Each function that changes a text or moves the cursor, in a text field
    of Android."""
    adb("shell", "am", "start", "-W", "-n", EDITOR + "/.Editor")
    time.sleep(2)
    width, height, _ = screen(out, "editor")
    adb("shell", "input", "tap", str(width // 2), str(height // 4))
    if not keys_back(out, "editor-keys"):
        fail("the text field of Android shows no keys")
        return
    letters = key_places(out, "letters")
    missing = [k for k in ("o", "n", "e", "t", "w", "s", "space", "enter", "delete", "clipboard") if k not in letters]
    if missing:
        fail(f"no nodes for the keys {missing}: {sorted(letters)}")
        return

    def press(places, *names):
        for name in names:
            x, y = places[name]
            adb("shell", "input", "tap", str(x), str(y))
            time.sleep(0.4)

    def move(name, dx, dy):
        """A finger from the key `name`, by widths of a key."""
        x, y = letters[name]
        by = width // 10
        adb("shell", "input", "swipe", str(x), str(y), str(x + round(dx * by)), str(y + round(dy * by)), "200")
        time.sleep(0.5)

    press(letters, *"one", "space", *"two")
    field_text(out, "typed-words", "one two", "seven letters and a space")
    move("delete", -1.4, 0)
    field_text(out, "word-erased", "one ", "a move to the left from Delete")

    press(letters, "clipboard")
    edits = key_places(out, "clipboard")
    missing = [k for k in ("all", "copy", "cut", "paste", "undo", "redo", "letters") if k not in edits]
    if missing:
        fail(f"no nodes for the keys {missing}: {sorted(edits)}")
        return
    for names, want in (
        (("undo",), "one two"),
        (("redo",), "one "),
        (("all", "cut"), ""),
        (("paste", "paste"), "one one "),
        (("all", "copy", "paste", "paste"), "one one one one "),
        (("all", "cut"), ""),
    ):
        press(edits, *names)
        field_text(out, "-".join(names), want, " and ".join(names))

    press(edits, "letters")
    press(letters, *"one", "enter", *"two")
    move("space", 0, -1.4)
    press(letters, "s")
    field_text(out, "line-up", "ones\ntwo", "a move up from Space")
    move("space", 0, 1.4)
    press(letters, "s")
    field_text(out, "line-down", "ones\ntwos", "a move down from Space")
    # A key of a different keyboard moves the cursor, so the keyboard
    # learns the new place only from the editor.
    adb("shell", "input", "keyevent", "21", "21")
    time.sleep(1)
    move("delete", -1.4, 0)
    field_text(out, "moved-word-erased", "ones\nos", "a move to the left from Delete after the cursor moved")

    # The text changes during a dictation, as when an app sends a message
    # and makes its field empty. The Delete key of a different keyboard
    # removes one character while the stub recognizer gives its words. The
    # dictation must then end, so the field keeps that text. A key that
    # comes before the first word or after the last one shows nothing, so
    # the check tries three times.
    if "dictate" not in letters:
        fail(f"no node for the microphone key: {sorted(letters)}")
        return
    words = STUB_WORDS.split(" ")
    cut = [" ".join(words[:n])[:-1] for n in range(1, len(words))]
    texts = []
    for n in range(3):
        press(letters, "clipboard")
        press(edits, "all", "cut", "letters")
        press(letters, "dictate")
        time.sleep(0.8)
        adb("shell", "input", "keyevent", "67")
        # The stub listens for 8 seconds when the dictation does not end.
        time.sleep(9)
        texts.append(field_now(out, f"changed-{n}"))
        if texts[-1] in cut:
            break
    else:
        fail(f"a dictation wrote words after the text of the field changed: the field had {texts}")
    adb("shell", "input", "keyevent", "3")


def type_and_dictate(out):
    adb("shell", "am", "start", "-W", "-n", TODO + "/android.app.NativeActivity")
    x = y = n = 0
    deadline = time.time() + 30
    while time.time() < deadline and n < 100:
        time.sleep(1)
        width, height, pixels = screen(out, "todo")
        x, y, n = middle(pixels, width, PRIMARY, (0, 0, width, height))
    if n < 100:
        fail("the Add button of the to-do app is not on the screen")
        return
    adb("shell", "input", "tap", str(width // 4), str(y))

    # The icon of the microphone is the only red on the screen.
    mx = my = n = 0
    deadline = time.time() + 30
    while time.time() < deadline and n < MIN_PIXELS:
        time.sleep(1)
        width, height, pixels = screen(out, "keys")
        mx, my, n = middle(pixels, width, RED, (0, height // 2, width, height))
    print(f"keys: {width}x{height}, microphone at {mx},{my} with {n} pixels", flush=True)
    if n < MIN_PIXELS:
        fail("the keys are not on the screen: no red icon of the microphone")
        return

    density = int(re.findall(r"density: (\d+)", adb("shell", "wm", "density"))[-1])
    view_h = HEIGHT_DP * density // 160
    strip = view_h // 5
    # A system bar can cover the bottom of the view, below the keys.
    view_top = my - strip // 2
    dot_box = (0, view_top, strip, view_top + strip)
    mic_box = (width * 9 // 10, view_top, width, view_top + strip)
    tap(*key_at(width, view_top, view_h, 1, 12))  # H
    tap(*key_at(width, view_top, view_h, 0, 15))  # I
    tap(*key_at(width, view_top, view_h, 3, 10))  # space
    screen(out, "typed")
    named(out, {"h": key_at(width, view_top, view_h, 1, 12), "i": key_at(width, view_top, view_h, 0, 15), "Space": key_at(width, view_top, view_h, 3, 10), "Dictate": (mx, my)})

    # With no permission the keys for text stay, with a line in the strip.
    tap(mx, my)
    time.sleep(2)
    width, height, pixels = screen(out, "refused")
    _, _, dot = middle(pixels, width, RED, dot_box)
    _, _, n = middle(pixels, width, RED, mic_box)
    if dot != 0 or n < MIN_PIXELS:
        fail("a dictation started with no permission for the microphone")
    adb("shell", "pm", "grant", PACKAGE, "android.permission.RECORD_AUDIO")
    adb("shell", "input", "tap", str(mx), str(my))

    # A dictation shows a red dot at the left of the strip.
    dot = 0
    deadline = time.time() + 5
    while time.time() < deadline and dot < MIN_PIXELS:
        width, height, pixels = screen(out, "listening")
        _, _, dot = middle(pixels, width, RED, dot_box)
    if dot < MIN_PIXELS:
        fail("the strip has no red dot after a tap on the microphone")

    # The keys for text come back when the stub recognizer has its last word.
    n = 0
    deadline = time.time() + 20
    while time.time() < deadline:
        time.sleep(1)
        width, height, pixels = screen(out, "done")
        _, _, dot = middle(pixels, width, RED, dot_box)
        _, _, n = middle(pixels, width, RED, mic_box)
        if dot == 0 and n >= MIN_PIXELS:
            break
    else:
        fail("the dictation did not end")

    unfold(out, width, height)

    adb("shell", "input", "keyevent", "66")
    time.sleep(1)
    screen(out, "added")
    m = None
    for _ in range(3):
        adb("shell", "input", "keyevent", "4")
        m = wait_for(r"todo: closed with (\d+) items, (\d+) left: (.*)", timeout=5)
        if m:
            break
    if not m:
        fail("the back key did not close the to-do app")
    elif (m.group(1), m.group(3).strip()) != ("1", WANT):
        fail(f"the to-do app closed with {m.group(0)!r}, not with {WANT!r}")


def main(apk, todo_apk, editor_apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("install", "-r", todo_apk)
    adb("install", "-r", editor_apk)
    adb("logcat", "-c")

    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/.Main")
    ink = 0
    deadline = time.time() + 30
    while time.time() < deadline and ink < MIN_PIXELS:
        time.sleep(1)
        _, _, pixels = screen(out, "page")
        ink = count(pixels, INK)
    if ink < MIN_PIXELS:
        fail("the page of the activity has no text")
    adb("shell", "input", "keyevent", "4")

    before = adb("shell", "settings", "get", "secure", "default_input_method").strip()
    # An emulator with a hardware keyboard shows no input method without this.
    soft = adb("shell", "settings", "get", "secure", "show_ime_with_hard_keyboard").strip()
    adb("shell", "settings", "put", "secure", "show_ime_with_hard_keyboard", "1")
    adb("shell", "ime", "enable", METHOD)
    adb("shell", "ime", "set", METHOD)
    try:
        type_and_dictate(out)
        change_text(out)
    finally:
        if before and before != "null":
            adb("shell", "ime", "set", before, check=False)
        adb("shell", "ime", "disable", METHOD, check=False)
        if soft in ("0", "1"):
            adb("shell", "settings", "put", "secure", "show_ime_with_hard_keyboard", soft, check=False)
        else:
            adb("shell", "settings", "delete", "secure", "show_ime_with_hard_keyboard", check=False)

    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in crashes(log):
        fail("logcat: " + line)

    if failures:
        print(f"{len(failures)} failures", flush=True)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 5:
        sys.exit(__doc__)
    main(*sys.argv[1:])
