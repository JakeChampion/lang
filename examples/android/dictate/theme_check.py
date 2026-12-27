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
scales("1")
def state(name):
    shot(name)
    open(f"{out}/{name}.ime.txt", "w").write(adb("shell", "dumpsys", "input_method"))
    adb("shell", "log", "-t", "DIAG", "after-" + name)
adb("shell", "cmd", "overlay", "enable-exclusive", "--category", "com.android.internal.systemui.navbar.gestural"); time.sleep(6)
def fresh():
    adb("shell", "am", "force-stop", "dev.fern.dictate"); adb("shell", "ime", "enable", METHOD); adb("shell", "ime", "set", METHOD); time.sleep(2)
fresh(); opened(); state("1-fresh")
adb("shell", "input", "keyevent", "4"); time.sleep(2); tap(100, 113); state("2-again")
opened(); state("3-app-again")
fresh(); opened(); state("4-fresh")
log = adb("logcat", "-d"); open(out + "/logcat.txt", "w").write(log)
