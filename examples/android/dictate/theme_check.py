import re, subprocess, sys, time
from emulator_check import *
apk, todo, out = sys.argv[1:4]
adb("install", "-r", apk); adb("install", "-r", todo)
adb("shell", "settings", "put", "secure", "show_ime_with_hard_keyboard", "1")
adb("shell", "ime", "enable", METHOD); adb("shell", "ime", "set", METHOD)
adb("shell", "cmd", "uimode", "night", "no")
adb("shell", "am", "start", "-W", "-S", "-n", TODO + "/android.app.NativeActivity"); time.sleep(4)
def shot(name):
    time.sleep(4)
    subprocess.run(f"adb exec-out screencap -p > {out}/{name}.png", shell=True, check=True)
    open(f"{out}/{name}.txt", "w").write(adb("shell", "dumpsys", "window"))
    print(name, "pid", adb("shell", "pidof", "dev.fern.dictate", check=False).strip(), flush=True)
def tap(x, y): adb("shell", "input", "tap", str(x), str(y)); time.sleep(1)
tap(100, 113); shot("1-dark")
tap(16, 357); shot("2-menu")
tap(270, 570); shot("3-light-menu")
tap(16, 357); shot("4-light")
tap(16, 357); tap(270, 570); tap(16, 357); shot("5-phone-day")
adb("shell", "cmd", "uimode", "night", "yes"); shot("6-phone-night")
adb("shell", "cmd", "uimode", "night", "no"); shot("7-phone-day")
log = adb("logcat", "-d"); open(out + "/logcat.txt", "w").write(log)
print("\n".join(l for l in log.split("\n") if re.search(r"NoSuchMethod|FATAL|JNI DETECTED|hiddenapi.*dictate|Accessing hidden.*(Insets|Window)", l))[:3000])
