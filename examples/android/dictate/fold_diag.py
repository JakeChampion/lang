import re, sys, time
from emulator_check import *
import emulator_check as c

apk, todo, out = sys.argv[1:]
adb("install", "-r", apk); adb("install", "-r", todo)
adb("shell", "settings", "put", "secure", "show_ime_with_hard_keyboard", "1")
print(adb("shell", "ime", "list", "-a", "-s"))
default = adb("shell", "settings", "get", "secure", "default_input_method").strip()
KEYS = ("mShowInputRequested", "mDecorViewVisible", "mInputStarted", "mInputViewStarted", "mInputShown", "mIsInputViewShown", "mWindowVisible", "mShowRequested", "mLastKnownConfig")

def state(name):
    d = adb("shell", "dumpsys", "input_method")
    open(f"{out}/{name}.txt", "w").write(d + "\n=====\n" + adb("shell", "dumpsys", "window"))
    return " ".join(sorted({m for k in KEYS[:-1] for m in re.findall(r"\b%s=\w+" % k, d)}))

def shown(p, w, h):
    """The keys cover the right edge 60 pixels above the bottom: compare with the page without keys."""
    at = ((h - 100) * w + w - 3) * 4
    return tuple(p[at:at + 3])

def look(name, page):
    time.sleep(5)
    w, h, p = screen(out, name)
    has = page is not None and any(shown(p, w, h)[k] != page[k] for k in range(3))
    open(f"{out}/{name}-sf.txt", "w").write(adb("shell", "dumpsys", "SurfaceFlinger") + "\n=====\n" + adb("shell", "dumpsys", "activity", "top"))
    print(f"{name}: {w}x{h} {'KEYS' if has else 'none'} {shown(p, w, h)} {state(name)}", flush=True)
    return w, h, shown(p, w, h), has

def size(s): adb("shell", "wm", "size", s)
def asleep(s):
    adb("shell", "input", "keyevent", "223"); time.sleep(2); size(s); time.sleep(2)
    adb("shell", "input", "keyevent", "224"); adb("shell", "wm", "dismiss-keyguard")

def field():
    """The middle of the first text field of the screen."""
    adb("shell", "uiautomator", "dump", "/sdcard/ui.xml", check=False)
    x = adb("shell", "cat", "/sdcard/ui.xml", check=False)
    m = re.search(r'class="android.widget.(?:EditText|AutoCompleteTextView)"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"', x)
    print("field", m and m.groups(), flush=True)
    return ((int(m[1]) + int(m[3])) // 2, (int(m[2]) + int(m[4])) // 2) if m else (100, 113)

APPS = {
    "todo": ("am", "start", "-W", "-S", "-n", TODO + "/android.app.NativeActivity"),
    "contact": ("am", "start", "-W", "-S", "-a", "android.intent.action.INSERT", "-t", "vnd.android.cursor.dir/contact"),
    "message": ("am", "start", "-W", "-S", "-a", "android.intent.action.SENDTO", "-d", "sms:5551234"),
}
STEPS = (("asleep-small", asleep, "320x576"), ("awake-back", size, "reset"), ("awake-small", size, "320x576"), ("asleep-back", asleep, "reset"), ("awake-wide", size, "400x640"), ("awake-back2", size, "reset"))
for app, start in APPS.items():
    for label, method in (("dictate", METHOD), ("android", default)):
        size("reset")
        adb("shell", "ime", "enable", method); adb("shell", "ime", "set", method)
        adb("shell", *start)
        time.sleep(4)
        x, y = field()
        adb("shell", "input", "keyevent", "111"); time.sleep(2)
        _, _, page, _ = look(f"{app}-{label}-0", None)
        adb("shell", "input", "tap", str(x), str(y))
        look(f"{app}-{label}-1-tapped", page)
        for n, (how, f, s) in enumerate(STEPS):
            f(s)
            _, _, _, has = look(f"{app}-{label}-{n + 2}-{how}", page)
            if not has:
                asleep(s)  # the next step starts with the keys
                time.sleep(4)
        adb("shell", "am", "force-stop", start[-1].split("/")[0], check=False)
open(out + "/logcat.txt", "w").write(adb("logcat", "-d"))
