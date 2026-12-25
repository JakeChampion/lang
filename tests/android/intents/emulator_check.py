#!/usr/bin/env python3
"""Runs the intents test APK on a running Android device or emulator.

Usage: emulator_check.py APK OUT_DIR

Each start has an action and the name of the package, and no class. Thus
Android finds the activity from the intent filters of the app. The check
starts the first activity with a VIEW intent whose URI agrees with its
filter. The loop must write the action, the URI and the extras of that
intent. A SEND intent with a MIME type then comes to the same activity, in
its onNewIntent, and the loop must get an event and take it. A VIEW intent
whose URI agrees with the filter of the second activity starts that
activity, and the loop must take its intent when it comes in front. The
back key ends the second activity. The first activity then comes back in
front, and the loop must get no intent a second time. Android must find no
activity for a URI with another host, or with a path that the filter of the
second activity does not have. The check requires one loop and no crash.

An intent then asks the app to send a link out with intents.browse. The
first activity takes links of that form, so the loop must get the intent of
the link. The filter of the second activity does not have the category
BROWSABLE, so browse must be false for a link of its form.

The last intent asks the app to share a text with intents.share. The call
must be true, and Android must show its sheet for the share.

OUT_DIR gets logcat.
"""

from pathlib import Path
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402

PACKAGE = "dev.fern.intentstest"
VIEW = "android.intent.action.VIEW"
SEND = "android.intent.action.SEND"


def adb(*args):
    return subprocess.run(["adb", *args], check=True, capture_output=True, text=True).stdout


def start(*args):
    """Starts an activity of the app for an intent, and gives the output of am."""
    done = subprocess.run(["adb", "shell", "am", "start", "-W", *args, "-p", PACKAGE], capture_output=True, text=True)
    return done.stdout + done.stderr


def logcat():
    return adb("logcat", "-d", "-v", "brief", "fern:I", "AndroidRuntime:E", "art:W", "*:F")


def lines_of(log):
    return [line.split("intents: ", 1)[1].strip() for line in log.splitlines() if "intents: " in line]


def wait_for(want):
    """Waits until the app wrote the line `want`."""
    deadline = time.time() + 30
    while time.time() < deadline:
        if want in lines_of(logcat()):
            return True
        time.sleep(0.5)
    return False


def window_of(name):
    """Waits until the activity `name` has a window, so it gets the keys."""
    deadline = time.time() + 30
    while time.time() < deadline:
        if f"intentstest: window {name}" in logcat():
            return True
        time.sleep(0.5)
    return False


def sheet_shows():
    """Waits until the activity of the system for a share is on the screen."""
    deadline = time.time() + 30
    while time.time() < deadline:
        shown = adb("shell", "dumpsys", "activity", "activities")
        if "ChooserActivity" in shown or "ResolverActivity" in shown:
            return True
        time.sleep(0.5)
    return False


def main(apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", apk)
    adb("shell", "am", "force-stop", PACKAGE)
    adb("logcat", "-c")
    failures = []
    want = [
        f"start action={VIEW} data=fernintents://open/first mime= text= stream= count=7",
        f"new action={SEND} data= mime=text/plain text=shared stream=content://dev.fern.none/doc count=-1",
        f"front {PACKAGE}.Second action={VIEW} data=fernintents://second/a/b mime= text= stream= count=-1",
        f"front {PACKAGE}.Main none of {SEND}",
        f"new action={VIEW} data=fernintents://open/go mime= text= stream= count=-1",
        "browse fernintents://open/out true",
        f"new action={VIEW} data=fernintents://open/out mime= text= stream= count=-1",
        f"new action={VIEW} data=fernintents://open/no mime= text= stream= count=-1",
        "browse fernintents://second/a/out false",
        f"new action={VIEW} data=fernintents://open/share mime= text= stream= count=-1",
        "share hello true",
    ]
    start("-a", VIEW, "-d", "fernintents://open/first", "--ei", "count", "7")
    if not wait_for(want[0]):
        failures.append("the loop did not read the intent that started the first activity")
    start("-a", SEND, "-t", "text/plain", "--es", "android.intent.extra.TEXT", "shared", "--eu", "android.intent.extra.STREAM", "content://dev.fern.none/doc")
    if not wait_for(want[1]):
        failures.append("the loop got no event for the intent of onNewIntent")
    start("-a", VIEW, "-d", "fernintents://second/a/b")
    if not wait_for(want[2]):
        failures.append("the loop did not read the intent of the second activity")
    if not window_of(f"{PACKAGE}.Second"):
        failures.append("the second activity gave no window")
    adb("shell", "input", "keyevent", "4")
    if not wait_for(want[3]):
        failures.append("the loop did not tell that the first activity came back with no new intent")
    start("-a", VIEW, "-d", "fernintents://open/go", "--es", "browse", "fernintents://open/out")
    if not wait_for(want[6]):
        failures.append("the loop did not get the intent of the link that the app sent out")
    start("-a", VIEW, "-d", "fernintents://open/no", "--es", "browse", "fernintents://second/a/out")
    if not wait_for(want[8]):
        failures.append("browse was not false for a link that no browsable activity takes")
    for uri in ["fernintents://other/first", "fernintents://second/b/a", "otherscheme://open/first"]:
        answer = start("-a", VIEW, "-d", uri)
        if "unable to resolve Intent" not in answer:
            failures.append(f"Android found an activity for {uri}: {answer.strip()}")
    start("-a", VIEW, "-d", "fernintents://open/share", "--es", "share", "hello")
    if not wait_for(want[10]):
        failures.append("share was not true")
    if not sheet_shows():
        failures.append("Android did not show its sheet for the share")
    time.sleep(2)
    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    lines = lines_of(log)
    if lines != want:
        failures.append(f"the lines of the app are {lines}, want {want}")
    failures += ["logcat: " + line for line in emulator.crashes(log)]
    adb("shell", "input", "keyevent", "4")
    adb("shell", "am", "force-stop", PACKAGE)
    for f in failures:
        print("FAIL " + f, flush=True)
    if failures:
        sys.exit(1)
    print("ok", flush=True)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
