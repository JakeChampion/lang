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

def look(name):
    time.sleep(6)
    w, h, p = screen(out, name)
    _, _, red = middle(p, w, RED, (0, h // 2, w, h))
    _, y, add = middle(p, w, PRIMARY, (0, 0, w, h))
    print(f"{name}: {w}x{h} red={red} add={add}@{y} {state(name)}", flush=True)
    return w, h, y, red

def size(s): adb("shell", "wm", "size", s)
def asleep(s):
    adb("shell", "input", "keyevent", "223"); time.sleep(2); size(s); time.sleep(2)
    adb("shell", "input", "keyevent", "224"); adb("shell", "wm", "dismiss-keyguard")

for label, method in (("dictate", METHOD), ("android", default)):
    size("reset")
    adb("shell", "ime", "enable", method); adb("shell", "ime", "set", method)
    adb("shell", "am", "force-stop", TODO)
    adb("shell", "am", "start", "-W", "-n", TODO + "/android.app.NativeActivity")
    w, h, y, _ = look(f"{label}-0")
    adb("shell", "input", "tap", str(w // 4), str(y))
    look(f"{label}-1-tapped")
    n = 2
    for r in range(2):
        for how, f, s in (("asleep-small", asleep, "320x576"), ("awake-back", size, "reset"), ("awake-small", size, "320x576"), ("asleep-back", asleep, "reset"), ("awake-wide", size, "400x640"), ("asleep-back2", asleep, "reset")):
            f(s)
            w, h, y, red = look(f"{label}-{n}-{how}")
            if "mInputShown=false" in state("x") or (label == "dictate" and red < 10):
                print("   LOST: a new touch", flush=True)
                adb("shell", "input", "tap", str(w // 4), str(y))
                look(f"{label}-{n}-again")
            n += 1
open(out + "/logcat.txt", "w").write(adb("logcat", "-d"))
