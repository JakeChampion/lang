"""The shared parts of the emulator checks of the Android apps.

Each check drives one APK on a running device or emulator with adb. It
reads the log lines of the app, counts colours on the screen, and keeps
a list of failures. It finds the buttons of a screen with UI Automator,
and it sets a live wallpaper with the wallpaper picker. A check imports
this module from tests/android.
"""
import re
import shlex
import struct
import subprocess
import sys
import time
import xml.etree.ElementTree as ET

# The log lines that show a crash, a refused library, or a Fern abort.
CRASH = re.compile(r"Fatal signal|SIGSYS|UnsatisfiedLinkError|FATAL EXCEPTION|ClassNotFoundException|VerifyError|AbstractMethodError|fern: |Unable to load native library")

# The name of an exception of the Java runtime. A check of an app that
# must log no exception gives this pattern to crashes().
EXCEPTION = re.compile(r"java\.lang\.\w+Exception")

# The first line of a fatal exception of the Java runtime, and the line
# after it, which names the process. The group 1 is the tag of the process.
# A line can have a time before its tag (`logcat -v time`).
FATAL = re.compile(r"(E/AndroidRuntime\(\s*\d+\): )FATAL EXCEPTION")
PROCESS = re.compile(r"(E/AndroidRuntime\(\s*\d+\): )Process: ([\w.:]+)")

# The start of the package name of each app of Fern.
OURS = "dev.fern."

# The errors of a class that ART cannot use, which CRASH does not all have.
CLASS_ERRORS = re.compile(r"NoSuchMethodError|NoSuchFieldError|NoClassDefFoundError|IncompatibleClassChangeError")

# The file of the device that gets each tree of UI Automator.
TREE = "/sdcard/fern-ui.xml"

# The files of the downloads in MediaStore.
DOWNLOADS = "content://media/external/downloads"

# The buttons of the wallpaper picker that set a wallpaper, from the one
# that a check taps first. A picker shows the button of the preview, and
# then asks which screen gets the wallpaper.
PICKER_BUTTONS = [
    r"home( screen)? (and|&) lock screens?",
    r"home screen",
    r"set wallpaper",
    r"apply",
    r"set",
    r"ok",
]

failures = []

# The buttons of the installer of Android that let an installation go on.
INSTALLER_BUTTONS = ("install", "update", "continue", "install anyway")


def adb(*args, check=True):
    return subprocess.run(["adb", *args], check=check, capture_output=True, text=True).stdout


def root(timeout=30):
    """Start adbd again as root. True when the shell of the device then
    runs as root, and False for a device that refuses root."""
    asked = subprocess.run(["adb", "root"], capture_output=True, text=True)
    if "cannot run as root" in asked.stdout + asked.stderr:
        return False
    # `adb root` returns before adbd stops, so `adb wait-for-device` can
    # return while the old adbd still answers. It can also exit with an
    # error while adbd restarts.
    deadline = time.time() + timeout
    while time.time() < deadline:
        uid = subprocess.run(["adb", "shell", "id", "-u"], capture_output=True, text=True)
        if uid.returncode == 0 and uid.stdout.strip() == "0":
            return True
        time.sleep(0.2)
    return False


def fail(message):
    failures.append(message)
    print("FAIL " + message, flush=True)


def logcat():
    return adb("logcat", "-d", "-v", "brief", "fern:I", "AndroidRuntime:E", "DEBUG:*", "libc:*", "*:F")


def wait_for(pattern, timeout=30):
    """The first match of `pattern` in logcat within `timeout` seconds, or
    None."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        m = re.search(pattern, logcat())
        if m:
            return m
        time.sleep(0.5)
    return None


def wait_for_focus(packages, timeout=20):
    """Wait until a window in one of the packages can receive a key."""
    deadline = time.monotonic() + timeout
    package = ""
    while time.monotonic() < deadline:
        windows = adb("shell", "dumpsys", "window", check=False)
        match = re.search(r"mCurrentFocus=Window\{\S+ \S+ ([\w.]+)/", windows)
        package = match.group(1) if match else ""
        if package in packages:
            break
        time.sleep(0.25)
    return package


def touched_package(dump):
    """The package of the first activity in `dump` of `dumpsys input` that
    is on the screen: the one that gets a touch. The windows of the system
    have no activity in their name."""
    for line in dump.splitlines():
        match = re.match(r"\s*\d+: name='?\S+ ([\w.]+)/", line)
        if match and not re.search(r"\bNOT_(VISIBLE|TOUCHABLE)\b", line):
            return match.group(1)
    return ""


def wait_for_touch(package, timeout=20):
    """Wait until a touch goes to `package`. The window of a closed activity
    can stay above it after it has the focus. False, with the windows in the
    output, when the time ends."""
    deadline = time.monotonic() + timeout
    while True:
        dump = adb("shell", "dumpsys", "input", check=False)
        if touched_package(dump) == package:
            return True
        if time.monotonic() >= deadline:
            print("\n".join(line[:200] for line in dump.splitlines() if "name=" in line), flush=True)
            return False
        time.sleep(0.25)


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


def read_until(read, shown, timeout=20):
    """What `read` gives when `shown` is true for it, or its last result
    when the time ends. An app can write its first log line before the
    screen has its first frame."""
    deadline = time.monotonic() + timeout
    while True:
        got = read()
        if shown(got) or time.monotonic() >= deadline:
            return got
        time.sleep(0.5)


def media_id(rows):
    """The id of the one row that a query of MediaStore gave, or None."""
    m = re.fullmatch(r"Row: 0 _id=([0-9]+)", rows.strip())
    return m.group(1) if m else None


def downloaded(name, mime, data):
    """Puts a file with the bytes `data` in the downloads of MediaStore, and
    gives its content URI. None, with a failure, when it cannot."""
    adb("shell", "rm", "-f", f"/sdcard/Download/{name}", check=False)
    adb("shell", "content", "insert", "--uri", DOWNLOADS, "--bind", f"_display_name:s:{name}", "--bind", f"mime_type:s:{mime}")
    rows = adb("shell", "content", "query", "--uri", DOWNLOADS, "--projection", "_id", "--where", shlex.quote(f"_display_name='{name}'"))
    row = media_id(rows)
    if not row:
        fail(f"MediaStore did not give one row for {name}: {rows!r}")
        return None
    uri = f"{DOWNLOADS}/{row}"
    subprocess.run(["adb", "shell", "-T", "content", "write", "--uri", uri], input=data, check=True, capture_output=True, timeout=45)
    return uri


def ended_after(log, first, second):
    """True when `log` has a match of `second` after its last match of
    `first`."""
    at = [m.end() for m in re.finditer(first, log)]
    return bool(at) and re.search(second, log[at[-1]:]) is not None


def crashes(log, also=None):
    """The lines of `log` that show a crash, and the lines that match the
    pattern `also`. An app of the system image can crash during a check, so
    the lines of the fatal exception of a process that is not an app of
    Fern are not in the result."""
    found = []
    other = None
    lines = log.splitlines()
    for at, line in enumerate(lines):
        if other and other in line:
            continue
        other = None
        thrown = FATAL.search(line)
        if thrown:
            process = PROCESS.search(lines[at + 1]) if at + 1 < len(lines) else None
            if process and process.group(1) == thrown.group(1) and not process.group(2).startswith(OURS):
                other = thrown.group(1)
                continue
        if CRASH.search(line) or also and also.search(line):
            found.append(line)
    return found


def class_errors(package):
    """The lines of the log of each tag that name `package` and an error of
    a class that ART cannot use."""
    everything = adb("logcat", "-d", "-v", "brief", check=False)
    return [line for line in everything.splitlines() if package in line and CLASS_ERRORS.search(line)]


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
    """The tree of UI Automator of the screen. OUT gets it as STEP.xml."""
    # A dump that fails must not give the tree of the screen before it.
    adb("shell", "rm", "-f", TREE, check=False)
    said = adb("shell", f"uiautomator dump {TREE} 2>&1", check=False)
    xml = adb("shell", "cat", TREE, check=False)
    if not xml.startswith("<"):
        print(f"{step}: no tree of the screen: {said.strip()}", flush=True)
    with open(f"{out}/{step}.xml", "w") as f:
        f.write(xml)
    return xml


def picker_button(found):
    """The node of `found` that a check taps to set a wallpaper: the first
    one whose name is a button of PICKER_BUTTONS, in the order of
    PICKER_BUTTONS. None when there is none."""
    for pattern in PICKER_BUTTONS:
        for name, x, y in found:
            if re.fullmatch(pattern, name, re.IGNORECASE):
                return name, x, y
    return None


def installer_point(xml, package):
    """The middle of the first button that lets an installation go on, in a
    window of another app than `package`, or None. The match ignores the
    case of the text."""
    try:
        tree = ET.fromstring(xml)
    except ET.ParseError:
        return None
    for node in tree.iter("node"):
        if node.get("package") == package or (node.get("text") or "").strip().lower() not in INSTALLER_BUTTONS:
            continue
        bounds = re.fullmatch(r"\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]", node.get("bounds", ""))
        if bounds:
            x, y, right, bottom = map(int, bounds.groups())
            if right > x and bottom > y:
                return (x + right) // 2, (y + bottom) // 2
    return None


def wallpaper_is(service):
    """The system has the service `service` as its wallpaper."""
    state = adb("shell", "dumpsys", "wallpaper", check=False)
    return re.search(r"[wW]allpaperComponent=ComponentInfo\{" + re.escape(service) + r"\}", state) is not None


def open_wallpaper_preview(service):
    """Opens the preview of the wallpaper picker for the live wallpaper
    `service`."""
    adb("shell", "am", "start", "-W", "-a", "android.service.wallpaper.CHANGE_LIVE_WALLPAPER",
        "--ecn", "android.service.wallpaper.extra.LIVE_WALLPAPER_COMPONENT", service, check=False)


def confirm_wallpaper(out, service, name="picker"):
    """Taps the buttons of the picker until the system has the wallpaper
    `service`. False when it does not get it in 8 taps. The trees go to
    OUT with the name `name`."""
    for step in range(8):
        deadline = time.time() + 5
        while time.time() < deadline:
            if wallpaper_is(service):
                return True
            time.sleep(0.5)
        found = buttons(dump(out, f"{name}-{step}"))
        target = picker_button(found)
        if not target:
            print("picker: no button among " + ", ".join(sorted({name for name, _, _ in found})), flush=True)
            continue
        print(f"picker: tap {target[0]!r} at {target[1]},{target[2]}", flush=True)
        adb("shell", "input", "tap", str(target[1]), str(target[2]))
    return wallpaper_is(service)


def screen(out, name):
    """One frame of the screen: its width, its height and its pixels, four
    bytes of RGBA for each one. The raw frame and a PNG go to OUT."""
    raw = subprocess.run(["adb", "exec-out", "screencap"], check=True, capture_output=True).stdout
    with open(f"{out}/{name}.raw", "wb") as f:
        f.write(raw)
    subprocess.run(f"adb exec-out screencap -p > {out}/{name}.png", shell=True, check=False)
    return parse_screencap(raw)


def parse_screencap(raw):
    """The width, the height and the RGBA pixels of a raw screencap frame,
    which has a header before its pixels."""
    width, height, _ = struct.unpack_from("<III", raw)
    return width, height, raw[len(raw) - width * height * 4:]


def count(pixels, rgb, step=1):
    """The pixels of `pixels` with the colour `rgb`, when one pixel in each
    `step` is read."""
    n = 0
    for at in range(0, len(pixels), 4 * step):
        if (pixels[at], pixels[at + 1], pixels[at + 2]) == rgb:
            n += 1
    return n


def button_of(width, pixels, rgb, least=1000):
    """A point on the largest shape with the colour `rgb`: the median of the
    columns and of the rows of its pixels. None when the frame has fewer
    than `least` of them. UI Automator reads a screen only after a second
    with no change, so a screen with a clock needs a different way to a
    button."""
    at = [i // 4 for i in range(0, len(pixels), 4) if pixels[i:i + 3] == bytes(rgb)]
    if len(at) < least:
        return None
    return sorted(i % width for i in at)[len(at) // 2], at[len(at) // 2] // width


def save_log(out, name):
    """Writes the log of each tag to OUT/NAME."""
    with open(f"{out}/{name}", "w") as f:
        f.write(adb("logcat", "-d", "-v", "threadtime", check=False))


def finish(out=None):
    """Ends the check: exit status 1 after a failure, else "ok". After a
    failure, OUT gets logcat-all.txt, the log of each tag. The device then
    shows the home screen. An activity that stays in front comes back when
    the app of the next check closes, and its text field can then take the
    keyboard from that check."""
    adb("shell", "input", "keyevent", "KEYCODE_HOME", check=False)
    if failures:
        if out:
            save_log(out, "logcat-all.txt")
        sys.exit(1)
    print("ok", flush=True)
