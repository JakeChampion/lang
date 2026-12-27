import subprocess, sys, time
from emulator_check import *
apk, todo, out = sys.argv[1:4]
adb("install", "-r", apk); adb("install", "-r", todo)
adb("shell", "settings", "put", "secure", "show_ime_with_hard_keyboard", "1")
adb("shell", "ime", "enable", METHOD)
adb("shell", "cmd", "uimode", "night", "no")
stock = [m for m in adb("shell", "ime", "list", "-s").split() if "atin" in m]
print("keyboards", stock, flush=True)
def shot(name):
    time.sleep(3)
    subprocess.run(f"adb exec-out screencap -p > {out}/{name}.png", shell=True, check=True)
    open(f"{out}/{name}.txt", "w").write(adb("shell", "dumpsys", "window"))
    print(name, flush=True)
def tap(x, y): adb("shell", "input", "tap", str(x), str(y)); time.sleep(1)
def opened(method):
    adb("shell", "ime", "set", method)
    adb("shell", "am", "start", "-W", "-S", "-n", TODO + "/android.app.NativeActivity"); time.sleep(3)
    tap(100, 113); time.sleep(3)
opened(METHOD)
tap(16, 357); tap(270, 570); tap(16, 357)
for mode in ("threebutton", "gestural"):
    adb("shell", "cmd", "overlay", "enable-exclusive", "--category", "com.android.internal.systemui.navbar." + mode); time.sleep(6)
    opened(METHOD); shot(mode + "-1-dictate")
    if stock:
        opened(stock[0]); shot(mode + "-2-system")
