#!/usr/bin/env python3
"""Drives the ask APK on a running Android device or emulator.

Usage: emulator_check.py APK MODEL_DIR OUT_DIR

MODEL_DIR has the files of a checkpoint: examples/ai/testdata/tiny, which
has random weights. The script installs the APK, which fern -apk wrote, and
starts its NativeActivity one time, so the app makes its directory on shared
storage. It puts the files of the checkpoint there and starts the app again.
The app copies the files with a check of each one and loads the model, and
the script requires the line of the app in logcat for that.

Then it finds the Ask button by the primary color of the theme, and taps
the text field at its left. It types a prompt with key events and presses
the enter key, and requires the line of the app in logcat for an answer
with tokens. It asks again and taps the button, which is then the Stop
button, and it asks a third time and requires a third answer. Each answer
needs the foreground service of the app, so the script requires the lines
of the app for its start and for its stop.

At the end it opens a new conversation with the intent of a shortcut, while
the app runs. It types a question with no tap on the field, so the question
gets an answer only when the app gave the field the focus. Then it requires
the two shortcuts in the shortcut service, and taps the Quick Settings tile
behind the home screen, which must open the app again. It fails on a crash
in logcat.
OUT_DIR gets the frames and logcat.
"""

from pathlib import Path
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, crashes, fail, failures, finish, lines, logcat, screen, wait_for, wait_more  # noqa: E402

PACKAGE = "dev.fern.ask"
ACTIVITY = PACKAGE + "/" + PACKAGE + ".Main"
TILE = PACKAGE + "/" + PACKAGE + ".Question"
QUESTION = PACKAGE + ".QUESTION"
SHARED = "/sdcard/Android/data/" + PACKAGE + "/files"
FILES = ("config.json", "generation_config.json", "tokenizer.json", "model.safetensors")
# The primary color of the light theme and of the dark theme of the page.
PRIMARY = ((31, 112, 37), (153, 215, 152))
# The button covers some hundreds of pixels on any screen.
MIN_BUTTON_PIXELS = 400
CANCELLED = "You stopped the answer."
# The line of the page after an answer, and its number of tokens.
ENDED = r"ask: (The answer is complete\.|The answer has the largest length\..*|The conversation is too long.*|You stopped the answer\.) tokens=(\d+)"


def primary(r, g, b):
    """Whether a pixel has a primary color. The color comes from floating
    point arithmetic, so each part can be different by 2."""
    return any(abs(r - pr) <= 2 and abs(g - pg) <= 2 and abs(b - pb) <= 2 for pr, pg, pb in PRIMARY)


def button(pixels, width, height):
    """The middle of the pixels in the primary color, and how many there
    are: the button of the page. It reads one pixel in each four."""
    n = sx = sy = 0
    for y in range(0, height, 2):
        row = y * width * 4
        for x in range(0, width, 2):
            at = row + x * 4
            if primary(pixels[at], pixels[at + 1], pixels[at + 2]):
                n += 1
                sx += x
                sy += y
    if n == 0:
        return 0, 0, 0
    return sx // n, sy // n, n * 4


def ask(width, y, prompt):
    """Types `prompt` in the field at the left of the button and presses
    the enter key."""
    adb("shell", "input", "tap", str(width // 4), str(y))
    time.sleep(2)
    adb("shell", "input", "text", prompt)
    time.sleep(1)
    adb("shell", "input", "keyevent", "66")


def answer(before, name):
    """The answer after the `before` answers that logcat has: its cause and
    its number of tokens, or None."""
    if not wait_more(ENDED, before, timeout=120):
        fail(f"the {name} prompt got no answer")
        return None
    cause, tokens = lines(ENDED)[before]
    # A tap on Stop can come before the first token.
    if int(tokens) < 1 and cause != CANCELLED:
        fail(f"the {name} answer has no tokens")
    return f"{cause}, {tokens} tokens"


def entries(out):
    """Opens a new conversation with a shortcut and with the tile."""
    opened = "ask: a new conversation from " + QUESTION
    adb("shell", "am", "start", "-W", "-a", QUESTION, "-n", ACTIVITY)
    if not wait_for(opened, timeout=30):
        fail("the shortcut opened no conversation")
        return
    time.sleep(3)
    screen(out, "shortcut")
    adb("shell", "input", "text", "leaf")
    time.sleep(1)
    adb("shell", "input", "keyevent", "66")
    fourth = answer(3, "fourth")
    if fourth:
        print(f"answer after the shortcut: {fourth}", flush=True)
    listed = adb("shell", "dumpsys", "shortcut", check=False)
    for action in (QUESTION, PACKAGE + ".SPEAK"):
        if action not in listed:
            fail(f"the launcher has no shortcut for {action}")
    adb("shell", "input", "keyevent", "KEYCODE_HOME")
    adb("shell", "cmd", "statusbar", "add-tile", TILE)
    adb("shell", "cmd", "statusbar", "expand-settings")
    time.sleep(5)
    screen(out, "tile")
    adb("shell", "cmd", "statusbar", "click-tile", TILE)
    if not wait_more(opened, 1, timeout=30):
        fail("the tile opened no conversation")
    screen(out, "after-tile")
    adb("shell", "cmd", "statusbar", "remove-tile", TILE)


def main(apk, model, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    # A person who allowed the notifications of the app sees no question
    # for the permission over the page.
    adb("install", "-r", "-g", apk)
    adb("logcat", "-c")
    adb("shell", "am", "start", "-W", "-n", ACTIVITY)
    if not wait_for(r"ask: The app has no model", timeout=30):
        # The line comes only when the page changes, and the page starts
        # with no model. The directory is there when the app drew a frame.
        time.sleep(5)
    adb("shell", "am", "force-stop", PACKAGE)
    adb("shell", "mkdir", "-p", SHARED)
    for name in FILES:
        adb("push", f"{model}/{name}", f"{SHARED}/{name}")
    adb("shell", "am", "start", "-W", "-n", ACTIVITY)
    if not wait_for(r"ask: The model is ready", timeout=120):
        fail("the app did not copy and load the model")

    x = y = n = 0
    width = height = 0
    deadline = time.time() + 30
    while time.time() < deadline and n < MIN_BUTTON_PIXELS:
        time.sleep(1)
        width, height, pixels = screen(out, "ready")
        x, y, n = button(pixels, width, height)
    print(f"ready: {width}x{height}, button at {x},{y} with {n} pixels", flush=True)
    if n < MIN_BUTTON_PIXELS:
        fail("the Ask button is not on the screen in the primary color")
    elif not failures:
        ask(width, y, "fern")
        first = answer(0, "first")
        screen(out, "answer")
        if first:
            print(f"first answer: {first}", flush=True)
            # The button is the Stop button while the model writes. The
            # small model can end its answer before the tap.
            ask(width, y, "moss")
            adb("shell", "input", "tap", str(x), str(y))
            second = answer(1, "second")
            if second:
                print(f"second answer: {second}", flush=True)
                ask(width, y, "tree")
                third = answer(2, "third")
                if third:
                    print(f"third answer: {third}", flush=True)
                screen(out, "third")
        if not failures:
            entries(out)

    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    if not failures:
        runs = log.count("ask: the service runs")
        stops = log.count("ask: the service stopped")
        print(f"service: {runs} starts, {stops} stops", flush=True)
        if runs < 3 or stops != runs:
            fail(f"the foreground service started {runs} times and stopped {stops} times, want 3 or more of each")
    for line in crashes(log):
        fail("logcat: " + line)

    if failures:
        print(f"{len(failures)} failures", flush=True)
    finish()


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    main(*sys.argv[1:])
