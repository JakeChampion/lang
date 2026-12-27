import subprocess, sys, time
from emulator_check import *
apk, todo, out = sys.argv[1:4]
adb("install", "-r", apk); adb("install", "-r", todo)
adb("shell", "settings", "put", "secure", "show_ime_with_hard_keyboard", "1")
adb("shell", "ime", "enable", METHOD); adb("shell", "ime", "set", METHOD)
adb("shell", "cmd", "uimode", "night", "no")
def shot(name):
    time.sleep(3)
    subprocess.run(f"adb exec-out screencap -p > {out}/{name}.png", shell=True, check=True)
    open(f"{out}/{name}.txt", "w").write(adb("shell", "dumpsys", "window"))
    print(name, flush=True)
def tap(x, y): adb("shell", "input", "tap", str(x), str(y)); time.sleep(1)
def opened():
    adb("shell", "am", "start", "-W", "-S", "-n", TODO + "/android.app.NativeActivity"); time.sleep(3)
    tap(100, 113); time.sleep(3)
def scales(n):
    for s in ("window_animation_scale", "transition_animation_scale", "animator_duration_scale"): adb("shell", "settings", "put", "global", s, n)
opened(); tap(16, 357); tap(270, 570); tap(16, 357)
shot("1-three-still")
adb("shell", "am", "start", "-W", "-a", "android.settings.SETTINGS"); shot("2-three-settings-still")
scales("1"); adb("shell", "am", "start", "-W", "-S", "-a", "android.settings.SETTINGS"); shot("3-three-settings-moving")
opened(); shot("4-three-moving")
adb("shell", "cmd", "overlay", "enable-exclusive", "--category", "com.android.internal.systemui.navbar.gestural"); time.sleep(6)
opened(); shot("5-gestural-same-process")
adb("shell", "am", "force-stop", "dev.fern.dictate"); adb("shell", "ime", "enable", METHOD); adb("shell", "ime", "set", METHOD)
opened(); shot("6-gestural-new-process")
