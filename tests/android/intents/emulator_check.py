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
OUT_DIR gets logcat.
"""

import re
import subprocess
import sys
import time

PACKAGE = "dev.fern.intentstest"
VIEW = "android.intent.action.VIEW"
SEND = "android.intent.action.SEND"
CRASH = re.compile(r"Fatal signal|UnsatisfiedLinkError|ClassNotFoundException|VerifyError|AbstractMethodError|fern: ")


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
    for uri in ["fernintents://other/first", "fernintents://second/b/a", "otherscheme://open/first"]:
        answer = start("-a", VIEW, "-d", uri)
        if "unable to resolve Intent" not in answer:
            failures.append(f"Android found an activity for {uri}: {answer.strip()}")
    time.sleep(2)
    log = logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    lines = lines_of(log)
    if lines != want:
        failures.append(f"the lines of the app are {lines}, want {want}")
    failures += ["logcat: " + line for line in log.splitlines() if CRASH.search(line)]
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
