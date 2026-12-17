#!/usr/bin/env python3
"""Drives the remote desktop client APK on a running Android device or
emulator, against a host process on this computer.

Usage: emulator_check.py APK HOST BEACON OUT_DIR

HOST is the program of examples/remote/remote_host.fern, built for this
computer. The emulator reaches the 127.0.0.1 of this computer at 10.0.2.2.
BEACON is the program of examples/remote/android/beacon.fern, built for
the emulator.

The check runs the app four times, and stops it after each run.

1. It starts a second host for one session, and starts the app with an
   invite that has the secret of the second host and the key of the
   first host. The app must find the wrong key and end the session
   before the pairing is complete. The second host must record no
   pairing, and must stop while the app still runs.
2. It starts the app with the invite of the first host: the address, the
   port, the public key and the pairing secret. It requires a pairing,
   the session line of the app with the public key of the host, the
   line of the kept host, the stream line, and 30 pictures. It requires
   the picture of the capture source on the screen: a column of grey
   that gets lighter from top to bottom, and the white bar. It taps the
   middle of the picture and presses the key A.
3. It starts the app with the same invite again, in the trackpad mode.
   The app must connect to the kept host with no pairing and get the
   stream. The check moves a finger to the right below the picture.
4. It starts the beacon in the emulator, because multicast does not
   cross the link to this computer. The beacon announces the first host
   at 10.0.2.2. The check starts the app with no host. The app must find
   the host, connect to it with the kept key and get the stream.

The first host serves three sessions. The check requires that it recorded
one pairing, three sessions, the press and the release of the primary
button near the middle of its display, the key, and the move of the
pointer of the trackpad mode, and that it stopped.
It fails on a crash in logcat.
OUT_DIR gets the frames, logcat and the output of the hosts.
"""

from pathlib import Path
import re
import shlex
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, crashes, fail, failures, finish, logcat, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.remote"
HOST_KEY = "02" * 32
SECRET = "ab" * 32
OTHER_KEY = "03" * 32
OTHER_SECRET = "cd" * 32
LOST_KEY = "04" * 32
LOST_SECRET = "ef" * 32
BEACON = "/data/local/tmp/fern-remote-beacon"
# The bar and the grey column each cover some hundreds of rows on a screen.
MIN_ROWS = 100
MIN_GREYS = 50
# A position is from 0 to 65535. A tap in the middle of the screen is in
# this range on each axis.
MIDDLE = (20000, 45000)
# A finger that moves half of the width of the screen moves the pointer of
# the trackpad mode from the middle to a position past this one.
TRACKPAD_RIGHT = 55000


def line(host, name):
    """The value of the next line of the host, which starts with `name`."""
    text = host.stdout.readline().strip()
    if not text.startswith(name + " "):
        fail(f"the host printed {text!r}, not a {name} line")
        return ""
    return text[len(name) + 1:]


def rising(levels):
    """The length of the longest run of `levels` in which each level is
    above the level before it."""
    best = run = 0
    last = -1
    for level in levels:
        run = run + 1 if level > last else 1
        last = level
        best = max(best, run)
    return best


def picture(out, name):
    """The size of the screen, the rows of white in the column with the
    most of them, and the longest run of grey levels that get lighter from
    top to bottom in one column."""
    width, height, pixels = screen(out, name)
    bar = 0
    greys = 0
    for x in range(width):
        white = 0
        column = []
        for y in range(height):
            at = (y * width + x) * 4
            r, g, b = pixels[at], pixels[at + 1], pixels[at + 2]
            if (r, g, b) == (255, 255, 255):
                white += 1
            elif r == g == b and 8 < r < 248 and (not column or column[-1] != r):
                column.append(r)
        bar = max(bar, white)
        greys = max(greys, rising(column))
    print(f"{name}: {width}x{height}, bar {bar} rows, {greys} grey levels that rise", flush=True)
    return width, height, bar, greys


def check_input(log):
    """Records a failure when the log of the host does not have the tap
    near the middle of its display and the key A."""
    press = re.search(r"pointer 2 button 0 at (\d+) (\d+)", log)
    if not press:
        fail("the host did not get the press of the primary button")
    elif not all(MIDDLE[0] <= int(v) <= MIDDLE[1] for v in press.groups()):
        fail(f"the host got the press at {press.group(1)} {press.group(2)}, not near the middle")
    if "pointer 3 button 0 at " not in log:
        fail("the host did not get the release of the primary button")
    if "key 458756 down" not in log or "key 458756 up" not in log:
        fail("the host did not get the key A")


def check_trackpad(log):
    """Records a failure when the log of the host does not have a move of
    the pointer to the right of its display, at the height of the middle.
    In the trackpad mode the pointer starts in the middle, and a finger
    that moves to the right below the picture moves it there."""
    moves = re.findall(r"pointer 1 button 0 at (\d+) 32767\b", log)
    if not any(int(x) > TRACKPAD_RIGHT for x in moves):
        fail("the host did not get the move of the pointer of the trackpad mode")


def check_sessions(log, pairings, sessions):
    """Records a failure when the log of a host does not have `pairings`
    pairings and `sessions` ended sessions."""
    if log.count("paired ") != pairings:
        fail(f"the host recorded {log.count('paired ')} pairings, not {pairings}")
    if log.count("ended ") != sessions:
        fail(f"the host recorded {log.count('ended ')} sessions, not {sessions}")


def start(invite, logs, trackpad=False):
    """Clears logcat after it adds it to `logs`, and starts the app with
    `invite`, or with no extras when `invite` is None. `trackpad` starts
    the app in the trackpad mode."""
    logs.append(logcat())
    adb("logcat", "-c")
    extras = []
    if invite is not None:
        # The shell of the device reads the command, so the text has quotes.
        extras = ["-e", "invite", shlex.quote(invite)]
    if trackpad:
        extras += ["-e", "pointer", "trackpad"]
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity", *extras)
    if not wait_for(r"remote: window \d+x\d+"):
        fail("no window line from the app in logcat")


def stop():
    """Closes the app with the back key and stops its process."""
    adb("shell", "input", "keyevent", "4")
    if not wait_for(r"remote: destroyed after \d+ pictures"):
        fail("the back key did not close the app")
    adb("shell", "am", "force-stop", PACKAGE)


def wrong_key(host_bin, out, public, logs):
    """Runs the app against a second host that does not have the key of
    the invite."""
    other = subprocess.Popen([host_bin, "127.0.0.1", "0", OTHER_KEY, OTHER_SECRET, "1"], stdout=subprocess.PIPE, text=True)
    try:
        port = line(other, "listening")
        line(other, "key")
        start(f"fern-remote:1?host=10.0.2.2&port={port}&key={public}&secret={OTHER_SECRET}", logs)
        if not wait_for(r"remote: the host does not have the key of the invite"):
            fail("the app did not find the wrong key of the host")
        try:
            rest, _ = other.communicate(timeout=10)
        except subprocess.TimeoutExpired:
            fail("the app did not end the session with the wrong host at once")
            other.kill()
            rest, _ = other.communicate()
        Path(out, "other-host.txt").write_text(rest)
        check_sessions(rest, 0, 1)
        stop()
    finally:
        if other.poll() is None:
            other.kill()


def lost_link(host_bin, out, logs):
    """Stops a third host in the middle of a session and starts it again
    on the same port. The host keeps the keys of its clients in a file, so
    the app must connect again with its kept key and no pairing."""
    kept = str(Path(out, "lost-clients"))
    first = subprocess.Popen([host_bin, "127.0.0.1", "0", LOST_KEY, LOST_SECRET, "1", "", "0", kept], stdout=subprocess.PIPE, text=True)
    second = None
    try:
        port = line(first, "listening")
        public = line(first, "key")
        start(f"fern-remote:1?host=10.0.2.2&port={port}&key={public}&secret={LOST_SECRET}", logs)
        if not wait_for(r"remote: stream 320x200"):
            fail("the app did not get the stream of the third host")
        logs.append(logcat())
        adb("logcat", "-c")
        first.kill()
        first.communicate()
        if not wait_for(r"remote: the link to the host is lost"):
            fail("the app did not find that the link was lost")
        second = subprocess.Popen([host_bin, "127.0.0.1", port, LOST_KEY, LOST_SECRET, "1", "", "0", kept], stdout=subprocess.PIPE, text=True)
        line(second, "listening")
        line(second, "key")
        if not wait_for(r"remote: connection \d after the lost link", timeout=40):
            fail("the app did not connect again")
        if not wait_for(r"remote: connected again", timeout=40):
            fail("the app did not open a session after the lost link")
        if not wait_for(r"remote: stream 320x200"):
            fail("the app did not get the stream after the lost link")
        stop()
        try:
            rest, _ = second.communicate(timeout=10)
        except subprocess.TimeoutExpired:
            fail("the third host did not stop after the session")
            second.kill()
            rest, _ = second.communicate()
        Path(out, "lost-host.txt").write_text(rest)
        check_sessions(rest, 0, 1)
    finally:
        for host in (first, second):
            if host is not None and host.poll() is None:
                host.kill()


def interface():
    """The name and the index of the network interface of the emulator:
    Wi-Fi when it has one that is up, else Ethernet."""
    for name in ("wlan0", "eth0"):
        state = adb("shell", "cat", f"/sys/class/net/{name}/operstate", check=False).strip()
        index = adb("shell", "cat", f"/sys/class/net/{name}/ifindex", check=False).strip()
        if state == "up" and index.isdigit():
            return name, index
    fail("the emulator has no network interface that is up")
    return "", "0"


def discovered(beacon_bin, out, port, public, logs):
    """Runs the app with no host, while the beacon in the emulator
    announces the first host."""
    name, index = interface()
    print(f"the beacon announces on {name}, index {index}", flush=True)
    adb("push", beacon_bin, BEACON)
    adb("shell", "chmod", "755", BEACON)
    beacon = subprocess.Popen(["adb", "shell", BEACON, "Fern-Test", "10.0.2.2", port, public, "60", index],
                              stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    try:
        announced = beacon.stdout.readline().strip()
        if announced != "announced Fern-Test":
            fail(f"the beacon printed {announced!r}, not its announcement")
        start(None, logs)
        if not wait_for(r"remote: found [1-9]\d* hosts"):
            fail("the app did not find the host")
        if not wait_for(r"remote: connecting to a kept host"):
            fail("the app did not connect to the host that it found")
        if not wait_for(r"remote: session with host " + public):
            fail("the app did not open a session with the host that it found")
        if not wait_for(r"remote: stream 320x200"):
            fail("the app did not get the stream of the host that it found")
        stop()
    finally:
        adb("shell", "pkill", "-f", BEACON, check=False)
        try:
            rest, _ = beacon.communicate(timeout=10)
        except subprocess.TimeoutExpired:
            beacon.kill()
            rest, _ = beacon.communicate()
        Path(out, "beacon.txt").write_text(rest)


def main(apk, host_bin, beacon_bin, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    logs = []
    host = subprocess.Popen([host_bin, "127.0.0.1", "0", HOST_KEY, SECRET, "3"], stdout=subprocess.PIPE, text=True)
    try:
        port = line(host, "listening")
        public = line(host, "key")
        adb("install", "-r", apk)
        adb("shell", "pm", "clear", PACKAGE)
        wrong_key(host_bin, out, public, logs)

        invite = f"fern-remote:1?host=10.0.2.2&port={port}&key={public}&secret={SECRET}"
        start(invite, logs)
        if not wait_for(r"remote: pairing"):
            fail("the app did not pair with the host")
        m = wait_for(r"remote: session with host ([0-9a-f]{64})")
        if not m:
            fail("the app did not open a session")
        elif m.group(1) != public:
            fail("the app has a different host key from the key of the host")
        if not wait_for(r"remote: kept 1 hosts"):
            fail("the app did not keep the host")
        if not wait_for(r"remote: waits for the socket"):
            fail("the app did not put the socket of the session on its looper")
        if not wait_for(r"remote: stream 320x200"):
            fail("the app did not get the stream of the host")
        if not wait_for(r"remote: picture \d+ shown (3\d|[4-9]\d|\d{3,}) at", timeout=60):
            fail("the app did not show 30 pictures")

        width, height, bar, greys = picture(out, "picture")
        if bar < MIN_ROWS:
            fail("the white bar of the picture is not on the screen")
        if greys < MIN_GREYS:
            fail("the grey of the picture does not get lighter from top to bottom")

        adb("shell", "input", "tap", str(width // 2), str(height // 2))
        adb("shell", "input", "keyevent", "KEYCODE_A")
        time.sleep(2)
        stop()

        start(invite, logs, trackpad=True)
        if not wait_for(r"remote: connecting to a kept host"):
            fail("the app did not connect to the kept host")
        if not wait_for(r"remote: session with host " + public):
            fail("the app did not open a session with the kept key")
        if not wait_for(r"remote: stream 320x200"):
            fail("the app did not get the stream of the kept host")
        below = str(height * 17 // 20)
        adb("shell", "input", "swipe", str(width // 4), below, str(width * 3 // 4), below, "500")
        time.sleep(2)
        stop()

        discovered(beacon_bin, out, port, public, logs)
        try:
            rest, _ = host.communicate(timeout=20)
        except subprocess.TimeoutExpired:
            fail("the host did not stop after the session")
            host.kill()
            rest, _ = host.communicate()
        Path(out, "host.txt").write_text(rest)
        check_sessions(rest, 1, 3)
        if host.returncode != 0:
            fail(f"the host stopped with status {host.returncode}")
        check_input(rest)
        check_trackpad(rest)
        lost_link(host_bin, out, logs)
    finally:
        if host.poll() is None:
            host.kill()

    logs.append(logcat())
    log = "".join(logs)
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for found in crashes(log):
        fail("logcat: " + found)
    if failures:
        print(f"{len(failures)} failures", flush=True)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 5:
        sys.exit(__doc__)
    main(*sys.argv[1:])
