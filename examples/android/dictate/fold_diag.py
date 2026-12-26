import re, subprocess, sys, time
from emulator_check import *
import emulator_check as c

apk, todo, out, KIND = sys.argv[1:]
adb("install", "-r", apk); adb("install", "-r", todo)
adb("shell", "settings", "put", "secure", "show_ime_with_hard_keyboard", "1")
print(adb("shell", "ime", "list", "-a", "-s"))
default = adb("shell", "settings", "get", "secure", "default_input_method").strip()
KEYS = ("mShowInputRequested", "mDecorViewVisible", "mInputStarted", "mInputViewStarted", "mInputShown", "mIsInputViewShown", "mWindowVisible", "mShowRequested", "mLastKnownConfig")

def state(name):
    d = adb("shell", "dumpsys", "input_method")
    open(f"{out}/{name}.txt", "w").write(d + "\n=====\n" + adb("shell", "dumpsys", "window"))
    return " ".join(sorted({m for k in KEYS[:-1] for m in re.findall(r"\b%s=\w+" % k, d)}))

def look(name, page):
    """The keys show when a layer of the input method is in the list of the
    layers that SurfaceFlinger draws."""
    time.sleep(6)
    d = adb("shell", "dumpsys", "SurfaceFlinger")
    drawn = d.split("Composition list", 1)[1].split("Input list", 1)[0]
    has = "InputMethod" in drawn
    open(f"{out}/{name}-sf.txt", "w").write(d + "\n=====\n" + adb("shell", "dumpsys", "activity", "top"))
    ids = re.findall(r"Display (\d+) ", adb("shell", "dumpsys", "SurfaceFlinger", "--display-id"))
    for k, n in enumerate(ids):
        subprocess.run(f"adb exec-out 'screencap -p -d {n} 2>/dev/null' > {out}/{name}-d{k}.png", shell=True, check=False)
    wm = adb("shell", "wm", "size").split()[-1]
    print(f"{name}: {wm} {'KEYS' if has else 'none'} {state(name)}", flush=True)
    return 0, 0, None, has

def size(s): adb("shell", "wm", "size", s)
def asleep(s):
    adb("shell", "input", "keyevent", "223"); time.sleep(2); size(s); time.sleep(2)
    adb("shell", "input", "keyevent", "224"); adb("shell", "wm", "dismiss-keyguard")

adb("logcat", "-G", "16M")
adb("shell", "settings", "put", "global", "hide_error_dialogs", "1")
print(adb("shell", "wm", "logging", "enable-text", "WM_DEBUG_IME", "WM_DEBUG_WINDOW_INSETS", check=False), flush=True)
if KIND == "fold":
    time.sleep(60)
def dpi():
    return int(re.findall(r"density: (\d+)", adb("shell", "wm", "density"))[-1])

def field():
    """The middle of the first text field of the screen."""
    adb("shell", "uiautomator", "dump", "/sdcard/ui.xml", check=False)
    x = adb("shell", "cat", "/sdcard/ui.xml", check=False)
    m = re.search(r'class="android.widget.(?:EditText|AutoCompleteTextView)"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"', x)
    print("field", m and m.groups(), flush=True)
    return ((int(m[1]) + int(m[3])) // 2, (int(m[2]) + int(m[4])) // 2) if m else (100 * dpi() // 160, 113 * dpi() // 160)

APPS = {
    "todo": ("am", "start", "-W", "-S", "-n", TODO + "/android.app.NativeActivity"),
    "contact": ("am", "start", "-W", "-a", "android.intent.action.INSERT", "-t", "vnd.android.cursor.dir/contact"),
    "message": ("am", "start", "-W", "-a", "android.intent.action.SENDTO", "-d", "sms:5551234"),
}
def emu(*a):
    time.sleep(0.1)
    print("emu", a, repr(adb("emu", *a, check=False))[:200], flush=True)
def posture():
    time.sleep(3); print("posture", adb("shell", "cmd", "device_state", "state", check=False).strip(), adb("shell", "wm", "size").split(), re.findall(r"cur=\S+", adb("shell", "dumpsys", "window", "displays")), flush=True)
def unfold(s): emu("unfold"); posture()
def fold(s): emu("fold"); posture()
if KIND == "fold":
    print(adb("shell", "cmd", "device_state", "print-states", check=False), adb("shell", "cmd", "device_state", "state", check=False), adb("shell", "wm", "size"), flush=True)
    STEPS = (("unfold", unfold, ""), ("fold", fold, ""), ("unfold2", unfold, ""), ("fold2", fold, ""), ("unfold3", unfold, ""))
else:
    STEPS = (("asleep-small", asleep, "320x576"), ("awake-back", size, "reset"), ("awake-small", size, "320x576"), ("asleep-back", asleep, "reset"), ("awake-wide", size, "400x640"), ("awake-back2", size, "reset"))
def reset():
    if KIND == "fold":
        emu("fold"); time.sleep(3); adb("shell", "input", "keyevent", "224"); adb("shell", "wm", "dismiss-keyguard")
    else:
        size("reset")
print(adb("shell", "pm", "list", "packages"), flush=True)
for app, start in APPS.items():
    for label, method in (("dictate", METHOD), ("android", default)):
        reset()
        adb("shell", "ime", "enable", method); adb("shell", "ime", "set", method)
        try:
            adb("shell", *start)
        except Exception as x:
            print("start", app, x, x.stdout, x.stderr, flush=True)
            continue
        time.sleep(4)
        x, y = field()
        if "mInputShown=true" in state("x"):
            adb("shell", "input", "keyevent", "4"); time.sleep(2)
        _, _, page, _ = look(f"{app}-{label}-0", None)
        adb("shell", "input", "tap", str(x), str(y))
        look(f"{app}-{label}-1-tapped", page)
        for n, (how, f, s) in enumerate(STEPS):
            f(s)
            _, _, _, has = look(f"{app}-{label}-{n + 2}-{how}", page)
            if not has:
                fx, fy = field()
                adb("shell", "input", "tap", str(fx), str(fy))
                _, _, _, has = look(f"{app}-{label}-{n + 2}-{how}-touch", page)
            if not has and KIND != "fold":
                asleep(s)  # the next step starts with the keys
                time.sleep(4)
        adb("shell", "am", "force-stop", start[-1].split("/")[0], check=False)
open(out + "/logcat.txt", "w").write(adb("logcat", "-d"))
