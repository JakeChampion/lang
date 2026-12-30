#!/usr/bin/env python3
"""Drives the Paper APK on a running Android device or emulator.

Usage: emulator_check.py PAPER_APK NOTIFY_TEST_APK OUT_DIR

It installs Paper and the notification test app, makes Paper the home app, and
presses the home key. The app draws its own pixels, so the check reads the
log lines of the app and the colours of the screen. It requires the home
screen in the paper colour above the wallpaper, a tap on the time that
opens the clock app, the clock as a button for an accessibility service, a
swipe up that opens the app list in the paper
colour with the keyboard for its text field, a tap on the search field that
shows the keyboard again after the back key hid it, a search for "pap" that
finds Paper and opens it, Back that hides the keyboard, then Back that goes
home, a frame section in the system trace while the list slides, the
notification filter that takes a new notification out of the shade and
shows it as held, a tap that sends an app-provided PendingIntent and brings
the posting activity to the front, the background setting that gives the
window a pixel format with an alpha and takes the picture of Paper off the
home screen, and back again, the accessibility service that presses
"Force stop" and "OK" in the settings app for the notification test app,
and no crash in logcat. OUT_DIR gets the frames, logcat and the trace.
"""

from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[3] / "tests" / "android"))
from emulator import adb, count, crashes, fail, finish, logcat, save_log, screen, wait_for  # noqa: E402

PACKAGE = "dev.fern.paper"
ACTIVITY = PACKAGE + "/.Home"
PAPER = (8, 9, 12)
LISTENER = PACKAGE + "/" + PACKAGE + ".Filter"
STOPPER = PACKAGE + "/" + PACKAGE + ".Stopper"


def paper_part(out, name, top_half=False):
    """The share of the screen in the paper colour, from one pixel of each
    four. With `top_half`, only the top half counts, above the keyboard."""
    time.sleep(1.0)
    width, height, pixels = screen(out, name)
    rows = height // 2 if top_half else height
    part = count(pixels[: rows * width * 4], PAPER, 4) * 4 / (width * rows)
    print(f"{name}: {width}x{height}, paper {part:.3f}", flush=True)
    return width, height, part


def wait_for_keyboard(shown, timeout=5.0):
    """The keyboard reaches the requested state within `timeout` seconds."""
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        visible = bool(re.search(r"mInputShown=true", adb("shell", "dumpsys", "input_method", check=False)))
        if visible == shown:
            return True
        time.sleep(0.5)
    return False


def keyboard_shown(timeout=5.0):
    return wait_for_keyboard(True, timeout)


def editor_is_field():
    """The keyboard types into the text field of the app: an editor of text
    with the action Go, not the decor view."""
    dump = adb("shell", "dumpsys", "input_method", check=False)
    # Android prints editor history before the current client's editor.
    current = re.search(r"(?m)^  mCurrentEditorInfo:([^\n]*)", dump)
    body = re.match(r"\r?\n((?:    [^\n]*(?:\n|$))+)", dump[current.end():]) if current and not current.group(1).strip() else None
    info = body.group(1) if body else ""
    editor = re.search(r"inputType=0x(\w+) imeOptions=0x(\w+)", info)
    package = re.search(r"\bpackageName=" + re.escape(PACKAGE) + r"(?=\s|$)", info)
    if not editor or not package or editor.group(1) != "1" or editor.group(2) != "10000002":
        fail("the keyboard does not type into the text field: " + (editor.group(0) if editor else "no editor"))
        return False
    return True


def hide_keyboard():
    """Back hides the keyboard before the app receives a Back event."""
    if not keyboard_shown():
        fail("the app list opened without the keyboard")
        return False
    if not editor_is_field():
        return False
    adb("shell", "input", "keyevent", "KEYCODE_BACK")
    if not wait_for_keyboard(False, 1.5):
        fail("the back key did not hide the keyboard")
        return False
    return True


def check_keyboard(width, out):
    """The app list opens with the keyboard. After Back hides it, a tap on
    the search field shows it again. The field is 36 dp below the status
    bar, so a tap 74 dp from the top is on it."""
    if not hide_keyboard():
        return
    density = re.findall(r"(\d+)", adb("shell", "wm", "density"))
    scale = int(density[-1]) / 160 if density else 1.0
    adb("shell", "input", "tap", str(width // 2), str(int(74 * scale)))
    if not keyboard_shown():
        fail("a tap on the search field did not show the keyboard")
        save_log(out, "logcat-keyboard.txt")


def check_access(out):
    """An accessibility service reads the home screen: uiautomator dumps the
    window through the accessibility layer, and the dump has the clock of
    Paper as a button with the time as its text. The box of the button has
    its middle where Paper drew the middle of the time, so a service puts
    its focus on the clock and not below it."""
    dump = ui_dump(out, "ui")
    clock = re.search(r'<node [^>]*text="\d{1,2}:\d\d[^"]*"[^>]*class="android\.widget\.Button"[^>]*package="dev\.fern\.paper"[^>]*clickable="true"[^>]*', dump)
    if not clock:
        fail("the accessibility layer has no clock button of Paper")
        return
    box = re.search(r'bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"', clock.group(0))
    places = re.findall(r"paper: (?:drawn|moved).*clock at (\d+) (\d+)", logcat())
    if not box or not places:
        fail("the clock has no box in the accessibility layer, or Paper did not log where it drew the clock")
        return
    left, top, right, bottom = (int(v) for v in box.groups())
    x, y = (left + right) // 2, (top + bottom) // 2
    drawn = places[-1]
    if abs(x - int(drawn[0])) > 2 or abs(y - int(drawn[1])) > 2:
        fail(f"the accessibility layer has the clock at {x} {y}, and Paper drew it at {drawn[0]} {drawn[1]}")


def open_clock():
    """Taps the time, which opens the clock app, and goes home again. Paper
    logs the middle of the time when it draws it at a new place."""
    places = re.findall(r"paper: (?:drawn|moved).*clock at (\d+) (\d+)", logcat())
    if not places:
        fail("the home screen did not log the place of the clock")
        return
    adb("shell", "input", "tap", *places[-1])
    opened = wait_for(r"paper: open clock (\S+)")
    if not opened or opened.group(1) == "by":
        fail("a tap on the time did not find the clock app")
    else:
        time.sleep(2.0)
        resumed = adb("shell", "dumpsys", "activity", "activities", check=False)
        if not re.search(r"(mResumedActivity|topResumedActivity).*" + re.escape(opened.group(1)), resumed):
            fail(f"a tap on the time did not bring {opened.group(1)} to the front")
    adb("shell", "input", "keyevent", "KEYCODE_HOME")
    time.sleep(1.5)


def ui_dump(out, name):
    """The window of the app as the accessibility layer has it."""
    adb("shell", "uiautomator", "dump", "/sdcard/paper-ui.xml", check=False)
    dump = adb("shell", "cat", "/sdcard/paper-ui.xml", check=False)
    Path(out, name + ".xml").write_text(dump)
    return dump


def find_node(dump, label):
    """The middle of the first node whose text matches the pattern `label`,
    and the match of the text. None when no node has such a text."""
    node = re.search(r'<node [^>]*(?:text|content-desc)="(' + label + r')"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"', dump)
    if not node:
        return None
    left, top, right, bottom = (int(node.group(i)) for i in range(node.lastindex - 3, node.lastindex + 1))
    return (left + right) // 2, (top + bottom) // 2, node.group(1)


def wait_for_node(out, name, label, timeout=30.0):
    """find_node on a new dump each second, until two dumps in a row give
    the node one place, or for `timeout` seconds. A sheet slides in, and
    a tap on the place that a row had while it moved hits another row."""
    deadline = time.monotonic() + timeout
    last = None
    while True:
        found = find_node(ui_dump(out, name), label)
        if found and found == last or time.monotonic() >= deadline:
            return found
        last = found
        time.sleep(1.0)


def settings_row(out, name, label, width, height):
    """wait_for_node for a row of the settings of Paper. The rows scroll on
    a small screen, and a row below the last line that shows has no node,
    so this drags the rows up until the row shows."""
    row = wait_for_node(out, name, label, 10.0)
    drags = 0
    while not row and drags < 4:
        x = str(width // 2)
        adb("shell", "input", "swipe", x, str(height // 2), x, str(height // 4), "400")
        drags += 1
        row = wait_for_node(out, name, label, 5.0)
    return row


def free_point(dump, width, height):
    """A point of the home screen that no node with an action covers. A
    long press there opens the settings."""
    boxes = [tuple(int(v) for v in box) for box in re.findall(r'<node [^>]*clickable="true"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"', dump)]
    for y in range(height * 3 // 10, height * 7 // 10, max(1, height // 40)):
        for x in range(width // 10, width * 9 // 10, max(1, width // 20)):
            if not any(l <= x <= r and t <= y <= b for l, t, r, b in boxes):
                return x, y
    return None


def shell(*args):
    """The output and the errors of a shell command on the device."""
    done = subprocess.run(["adb", "shell", *args], check=False, capture_output=True, text=True)
    return done.stdout + done.stderr


def poster():
    """The words that make a command run as the shell user. On an emulator
    adb runs as root, and the device has no package for a notification
    that root posts, so it drops that notification."""
    return ["su", "shell"] if shell("id", "-u").strip() == "0" else []


def post(out, tag, text, *flags):
    """Posts a notification as the shell user, and keeps what the command
    printed."""
    printed = shell(*poster(), "cmd", "notification", "post", "-t", "Fern", *flags, tag, text)
    Path(out, "post-" + tag + ".txt").write_text(printed)
    return printed


def keep(out, group, answers):
    """Keeps each answer of the device in a file, and prints its start.
    The log of the job is the only place where a person reads it."""
    for name, text in answers.items():
        Path(out, group + "-" + name + ".txt").write_text(text)
        print(f"{group} {name}: {text[:900]!r}", flush=True)


def shade_evidence(out, printed):
    """What the device says about its notifications, for a check that
    cannot read the shade."""
    keep(out, "shade", {
        "post": printed,
        "list": shell("cmd", "notification", "list"),
        "service": shell("logcat", "-d", "-t", "400", "NotificationService:V", "NotificationManager:V", "*:S"),
        "dumpsys": shell("dumpsys", "notification", "--noredact"),
    })


# The directory of the files of Paper on the device.
FILES = "/data/data/" + PACKAGE + "/files/"


def places(dump):
    """Each text of a dump with the bounds of its node."""
    nodes = re.findall(r'<node [^>]*(?:text|content-desc)="([^"]+)"[^>]*bounds="([^"]+)"', dump)
    return " | ".join(text + "@" + bounds for text, bounds in nodes)


def held_evidence(out, printed, dump):
    """What the device and Paper say when the home screen shows no held
    notification: the post, the shade, the listeners of the device, the
    two files of Paper, its log lines, and the texts on the screen."""
    keep(out, "held", {
        "post": printed,
        "list": shell("cmd", "notification", "list"),
        "listeners": shell("settings", "get", "secure", "enabled_notification_listeners"),
        "settings-file": shell("cat", FILES + "settings"),
        "held-file": shell("cat", FILES + "held"),
        "log": "\n".join(logcat().splitlines()[-40:]),
        "service": shell("logcat", "-d", "-t", "200", "NotificationService:V", "NotificationManager:V", "NotificationListeners:V", "*:S"),
        "texts": " | ".join(re.findall(r'(?:text|content-desc)="([^"]+)"', dump)),
    })


def shown_evidence(out):
    """What the device says about the notification from before the filter,
    when it is not in the shade: the lines of the notification service
    that have its tag or a cancel, and the held file of Paper."""
    lines = shell("logcat", "-d", "-v", "time", "NotificationService:V", "NotificationManager:V", "NotificationListeners:V", "fern:V", "*:S").splitlines()
    told = [line[:220] for line in lines if re.search(r"fern_shown|[Cc]ancel|paper:", line)]
    for at in range(0, min(len(told), 40), 4):
        keep(out, f"shown-{at:02}", {"service": "\n".join(told[-40:][at:at + 4])})
    keep(out, "shown", {"list": shell("cmd", "notification", "list"), "held-file": shell("cat", FILES + "held")})


def in_shade(tag):
    """Whether the notification with the tag `tag` is in the shade."""
    # Each line is the key of one notification, and a key has the tag
    # between two bars.
    return "|" + tag + "|" in adb("shell", "cmd", "notification", "list", check=False)


def wait_for_shade(tag, shown, timeout=15.0):
    """The notification `tag` reaches the requested state within `timeout`
    seconds."""
    deadline = time.monotonic() + timeout
    while True:
        if in_shade(tag) == shown:
            return True
        if time.monotonic() >= deadline:
            return False
        time.sleep(0.5)


def tap(point):
    adb("shell", "input", "tap", str(point[0]), str(point[1]))


def filter_on(out, width, height):
    """Turns the notification filter on in the settings of Paper, which a
    long press on the home screen opens."""
    place = free_point(ui_dump(out, "ui-home"), width, height)
    if not place:
        fail("the home screen has no place for a long press")
        return False
    x, y = str(place[0]), str(place[1])
    adb("shell", "input", "swipe", x, y, x, y, "900")
    row = wait_for_node(out, "ui-settings", "Notification filter: (?:on|off)", 10.0)
    if not row:
        fail("a long press on the home screen did not open the settings")
        return False
    if not row[2].endswith("off"):
        adb("shell", "input", "keyevent", "KEYCODE_BACK")
        time.sleep(1.5)
        return True
    tap(row)
    time.sleep(1.5)
    # Paper writes its settings file when a setting changes.
    if "filter\t1" in shell("cat", FILES + "settings"):
        return True
    keep(out, "filter", {
        "tap": f"{row[0]} {row[1]}",
        "home": places(Path(out, "ui-home.xml").read_text()),
        "rows": places(Path(out, "ui-settings.xml").read_text()),
        "after": places(ui_dump(out, "ui-after-filter")),
        "log": "\n".join(logcat().splitlines()[-12:]),
    })
    fail("a tap on the filter row did not turn the filter on")
    return False


def check_filter(out, width, height):
    """The filter holds a notification: Paper takes it out of the shade,
    shows it on the home screen, and opens it after a tap. A notification
    from before the filter was on stays in the shade, which shows that
    in_shade can see a notification."""
    printed = post(out, "fern_shown", "shown_text")
    if not wait_for_shade("fern_shown", True):
        shade_evidence(out, printed)
        fail("the shade does not show a notification that the shell posted")
        return
    adb("shell", "cmd", "notification", "allow_listener", LISTENER, check=False)
    if not filter_on(out, width, height):
        return
    if not in_shade("fern_shown"):
        shown_evidence(out)
        fail("the notification from before the filter left the shade when the filter came on")
        return
    printed = post(out, "fern_held", "held_text")
    held = wait_for_node(out, "ui-held", r"\d+ held notifications?")
    if not held:
        held_evidence(out, printed, ui_dump(out, "ui-not-held"))
        fail("the home screen does not show a held notification")
        return
    if not wait_for_shade("fern_held", False):
        fail("the filter did not take the notification out of the shade")
    if not in_shade("fern_shown"):
        shown_evidence(out)
        fail("the filter took a notification from before it was on")
    tap(held)
    row = wait_for_node(out, "ui-held-list", '[^"]*held_text[^"]*', 10.0)
    if not row:
        fail("the list of held notifications does not have the text of the notification")
        return
    tap(row)
    if not wait_for(r"paper: open held com\.android\.shell"):
        fail("a tap on the held notification did not open it")
    time.sleep(1.0)
    if find_node(ui_dump(out, "ui-opened"), r"\d+ held notifications?"):
        fail("the held notification stayed on the home screen after it opened")
    # A listener that connects while the filter is on holds each
    # notification that the shade has.
    adb("shell", "cmd", "notification", "disallow_listener", LISTENER, check=False)
    adb("shell", "cmd", "notification", "allow_listener", LISTENER, check=False)
    if not wait_for_shade("fern_shown", False):
        fail("the filter did not hold the notifications of the shade when its listener connected")


# The names that `dumpsys window` gives a pixel format with an alpha.
TRANSLUCENT = ("RGBA_8888", "TRANSLUCENT", "1")


def window_format(dump):
    """The pixel format of the window of Paper in `dumpsys window windows`,
    or None when the dump has no such window or its attributes name no
    format."""
    head = re.search(r"Window\{[^}]*\b" + re.escape(PACKAGE) + r"/[^}]*\}:", dump)
    if not head:
        return None
    # The attributes have braces in them and can take more than one line.
    # They end where the next window or the next field of the window starts.
    block = re.split(r"\n\s*Window #", dump[head.end():])[0]
    attrs = re.search(r"mAttrs=(.*(?:\n(?!\s*(?:m[A-Z]\w*=|Requested ))[^\n]*)*)", block)
    fmt = re.search(r"\bfmt=(\w+)", attrs.group(1)) if attrs else None
    return fmt.group(1) if fmt else None


def set_background(out, width, height, system):
    """Sets the background in the settings of Paper to the wallpaper of the
    system, or to the picture of Paper. True when the settings file has
    the new value."""
    place = free_point(ui_dump(out, "ui-home-background"), width, height)
    if not place:
        fail("the home screen has no place for a long press")
        return False
    x, y = str(place[0]), str(place[1])
    adb("shell", "input", "swipe", x, y, x, y, "900")
    row = settings_row(out, "ui-background", "Background: (?:Paper|system wallpaper)", width, height)
    if not row:
        fail("the settings have no background row")
        return False
    if row[2].endswith("system wallpaper") == system:
        adb("shell", "input", "keyevent", "KEYCODE_BACK")
    else:
        tap(row)
    time.sleep(1.5)
    return ("system_wallpaper\t1" in shell("cat", FILES + "settings")) == system


def background_evidence(out, name):
    """What the window manager says about the window of Paper and the
    wallpaper behind it."""
    windows = shell("dumpsys", "window", "windows")
    keep(out, name, {
        "format": str(window_format(windows)),
        "wallpaper-target": " | ".join(re.findall(r"mWallpaperTarget=[^\n]*", windows)),
        "settings-file": shell("cat", FILES + "settings"),
    })
    Path(out, name + "-windows.txt").write_text(windows)


def check_wallpaper(out, width, height):
    """With the background set to the wallpaper of the system, the window
    has a pixel format with an alpha, the home screen has none of the
    paper colour, and the settings have a row for the wallpaper picker.
    The background set to Paper gives an opaque window with the picture
    of Paper again."""
    if not set_background(out, width, height, True):
        background_evidence(out, "background-on")
        fail("a tap on the background row did not select the wallpaper of the system")
        return
    if not wait_for(r"paper: translucent true"):
        fail("Paper did not make its window translucent")
    time.sleep(2.0)
    fmt = window_format(shell("dumpsys", "window", "windows"))
    if fmt not in TRANSLUCENT:
        background_evidence(out, "background-on")
        fail(f"the window of Paper has the pixel format {fmt}, which has no alpha")
    _, _, part = paper_part(out, "system-wallpaper")
    if part > 0.02:
        fail(f"the home screen has {part:.3f} of the paper colour over the wallpaper of the system")
    place = free_point(ui_dump(out, "ui-home-system"), width, height)
    if place:
        x, y = str(place[0]), str(place[1])
        adb("shell", "input", "swipe", x, y, x, y, "900")
        row = wait_for_node(out, "ui-picker-sheet", 'Temperature: [^"]*', 10.0)
        if not row:
            fail("a long press did not open the settings over the wallpaper of the system")
        else:
            # The rows scroll on a small screen, and a row below the last
            # line that shows has no node. A drag from a row in the middle
            # of the sheet shows the last rows.
            rx = str(row[0])
            adb("shell", "input", "swipe", rx, str(row[1]), rx, str(row[1] - height // 3), "400")
            if not wait_for_node(out, "ui-picker-row", "Choose a wallpaper", 10.0):
                fail("the settings have no row for the wallpaper picker")
        adb("shell", "input", "keyevent", "KEYCODE_BACK")
        time.sleep(1.5)
    if not set_background(out, width, height, False):
        background_evidence(out, "background-off")
        fail("a tap on the background row did not select the picture of Paper")
        return
    if not wait_for(r"paper: translucent false"):
        fail("Paper did not make its window opaque again")
    time.sleep(2.0)
    fmt = window_format(shell("dumpsys", "window", "windows"))
    if fmt in TRANSLUCENT:
        fail(f"the window of Paper kept the pixel format {fmt} with the picture of Paper")
    _, _, part = paper_part(out, "paper-wallpaper")
    if part < 0.05 or part > 0.7:
        fail(f"the home screen has {part:.3f} of the paper colour after the picture of Paper came back")


def clear_shade():
    """Stops the listener, and makes sure that the shade has no
    notification of this check. A check of another app reads the shade
    after this one, and the shade shows the buttons of only its first
    notifications. The shell has no command that cancels a notification:
    check_filter ends with a step in which Paper holds them."""
    adb("shell", "cmd", "notification", "disallow_listener", LISTENER, check=False)
    if "|fern_" in adb("shell", "cmd", "notification", "list", check=False):
        fail("the check left its notification in the shade")


def check_held_intent(out):
    package = "dev.fern.notifytest"
    activity = package + "/android.app.NativeActivity"
    adb("shell", "am", "start", "-S", "-W", "-a", package + ".POST_HELD", "-n", activity)
    if not wait_for("notifytest: held probe true"):
        fail("the notification test app did not post its intent")
        return
    held = wait_for_node(out, "ui-intent-home", r"\d+ held notifications?")
    if not held:
        fail("Paper did not show its held notifications after the probe")
        return
    tap(held)
    row = wait_for_node(out, "ui-intent-list", '[^"]*Paper held intent probe[^"]*')
    if not row:
        fail("the held list has no notification from the intent probe")
        return
    tap(row)
    if not wait_for("paper: sent held intent " + re.escape(package)):
        fail("Paper did not send the held PendingIntent")
        return
    deadline = time.monotonic() + 5
    while time.monotonic() < deadline:
        resumed = adb("shell", "dumpsys", "activity", "activities")
        if re.search(r"(mResumedActivity|topResumedActivity).*" + re.escape(activity), resumed):
            return
        time.sleep(0.2)
    fail("the held PendingIntent did not bring the notification test app to the front")


def check_force_stop(out, width, height):
    """With the accessibility service of Paper on, "Force stop other apps"
    opens the App info page of each app, presses "Force stop" and "OK", and
    ends on the home screen. Android then has the notification test app as
    stopped."""
    target = "dev.fern.notifytest"
    adb("shell", "am", "start", "-W", "-n", target + "/android.app.NativeActivity")
    adb("shell", "settings", "put", "secure", "enabled_accessibility_services", STOPPER)
    adb("shell", "settings", "put", "secure", "accessibility_enabled", "1")
    if not wait_for("paper: stopper connected"):
        fail("Android did not connect the accessibility service of Paper")
        return
    adb("shell", "input", "keyevent", "KEYCODE_HOME")
    time.sleep(1.5)
    place = free_point(ui_dump(out, "ui-home-stop"), width, height)
    if not place:
        fail("the home screen has no place for a long press")
        return
    x, y = str(place[0]), str(place[1])
    adb("shell", "input", "swipe", x, y, x, y, "900")
    row = settings_row(out, "ui-stop", "Force stop other apps", width, height)
    if not row:
        fail("the settings have no row that stops the other apps")
        return
    tap(row)
    if not wait_for("paper: stop ok " + re.escape(target) + " 1", 300):
        fail("Paper did not press Force stop and OK for the notification test app")
    elif not wait_for("paper: stop home", 300):
        fail("the run of force stops did not end on the home screen")
    elif "stopped=true" not in adb("shell", "dumpsys", "package", target, check=False):
        fail("Android does not have the notification test app as stopped")
    adb("shell", "settings", "delete", "secure", "enabled_accessibility_services", check=False)


def main(apk, notify_apk, out):
    subprocess.run(["mkdir", "-p", out], check=True)
    adb("install", "-r", "-g", notify_apk)
    adb("install", "-r", "-g", apk)
    adb("logcat", "-c")
    adb("shell", "cmd", "package", "set-home-activity", ACTIVITY, check=False)
    adb("shell", "input", "keyevent", "KEYCODE_HOME")
    if not wait_for(r"paper: drawn \d+x\d+"):
        adb("shell", "am", "start", "-W", "-n", ACTIVITY)
        if not wait_for(r"paper: drawn \d+x\d+"):
            fail("the home screen did not draw")
    if not wait_for(r"paper: apps \d+, Paper listed true"):
        fail("the apps did not load with Paper among them")
    width, height, part = paper_part(out, "home")
    # The wallpaper is 947 by 2048 at the width of the screen, so on a
    # screen of 1 by 2 it covers the screen, and only its paper-coloured top
    # shows the paper colour.
    if part < 0.05 or part > 0.7:
        fail(f"the home screen has {part:.3f} of the paper colour, not paper above the wallpaper")
    check_access(out)
    open_clock()

    adb("shell", "atrace", "--async_start", "-c", "-b", "4096", "-a", PACKAGE, check=False)
    adb("shell", "input", "swipe", str(width // 2), str(height * 3 // 4), str(width // 2), str(height // 4), "150")
    if not wait_for(r"paper: layer 1"):
        fail("a swipe up did not open the app list")
    trace = adb("shell", "atrace", "--async_stop", check=False)
    with open(f"{out}/trace.txt", "w") as f:
        f.write(trace)
    if not re.search(r"B\|\d+\|frame", trace):
        fail("the system trace has no frame section of the app")
    _, _, part = paper_part(out, "drawer", top_half=True)
    Path(out, "input-method-drawer.txt").write_text(adb("shell", "dumpsys", "input_method", check=False))
    if part < 0.6:
        fail(f"the app list has {part:.3f} of the paper colour")
    check_keyboard(width, out)

    adb("shell", "input", "text", "pap")
    if not wait_for(r"paper: launch dev\.fern\.paper/dev\.fern\.paper\.Home"):
        fail("a search for pap did not open Paper")
    adb("shell", "input", "keyevent", "KEYCODE_HOME")
    time.sleep(1.5)

    adb("shell", "input", "swipe", str(width // 2), str(height * 3 // 4), str(width // 2), str(height // 4), "150")
    time.sleep(1.0)
    keyboard_hidden = hide_keyboard()
    if keyboard_hidden:
        _, _, part = paper_part(out, "keyboard-back", top_half=True)
        if part < 0.6:
            fail("the back key hid the keyboard and closed the app list")
    early = logcat()
    adb("logcat", "-c")
    if keyboard_hidden:
        adb("shell", "input", "keyevent", "KEYCODE_BACK")
        if not wait_for(r"paper: layer 0"):
            fail("the back key did not go back to the home screen")
    _, _, part = paper_part(out, "back")
    if part < 0.05 or part > 0.7:
        fail(f"the home screen after Back has {part:.3f} of the paper colour, not paper above the wallpaper")

    check_wallpaper(out, width, height)
    check_filter(out, width, height)
    check_held_intent(out)
    check_force_stop(out, width, height)
    adb("shell", "am", "force-stop", "dev.fern.notifytest")
    clear_shade()

    log = early + logcat()
    with open(f"{out}/logcat.txt", "w") as f:
        f.write(log)
    for line in crashes(log):
        fail("logcat: " + line)
    adb("shell", "cmd", "package", "set-home-activity", "com.android.launcher3/.uioverrides.QuickstepLauncher", check=False)
    finish(out)


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    main(*sys.argv[1:])
