"""Check the device run of the sustained playback app against a stand-in for adb."""
import importlib.util
import io
import json
import os
from contextlib import redirect_stdout
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('audio_device_run', Path(__file__).with_name('device_run.py'))
device = importlib.util.module_from_spec(spec)
spec.loader.exec_module(device)

# Answers each command from the files of its directory, and keeps the commands.
FAKE_ADB = r'''#!/usr/bin/env python3
import sys
from pathlib import Path
here = Path(__file__).parent
args = sys.argv[1:]
with open(here / "calls.txt", "a") as calls:
    calls.write(" ".join(args) + "\n")
def answer(name):
    sys.stdout.write((here / name).read_text())
if args[:2] == ["shell", "getprop"]:
    props = dict(line.split("=", 1) for line in (here / "props.txt").read_text().splitlines())
    print(props.get(args[2], ""))
elif args[:2] == ["logcat", "-d"]:
    answer("log.txt")
elif args[:3] == ["shell", "dumpsys", "battery"] and len(args) == 3:
    answer("battery.txt")
elif args[:3] == ["shell", "dumpsys", "thermalservice"]:
    answer("thermal.txt")
elif args[:4] == ["shell", "dumpsys", "batterystats", "--charged"]:
    answer("stats.txt")
elif args[:4] == ["shell", "pm", "list", "packages"]:
    print("package:dev.fern.audiodevice uid:10234")
elif args[:3] == ["shell", "am", "force-stop"] and (here / "stop-fails").exists():
    sys.exit(1)
'''

WINDOW = ("W/fern    ( 1): audio-device: window t_s={t} blocks=500 decode_ns_p50=21000 decode_ns_p95={p95} "
          "decode_ns_max=90000 steady_allocations=0 underruns=0 callback_gap_ns=12000000 queued=8900\n")
TOTAL = ("W/fern    ( 1): audio-device: total end={end} seconds={seconds} blocks={blocks} wrote=5292000 underruns=2 "
         "callbacks=3000 largest_frames=192 callback_gap_ns=12500000 device_id=3\n")


def log(seconds=30, end="complete", blocks=None, done=True):
    text = "W/fern    ( 1): audio-device: start seconds=30 sdk=36 rate=44100 channels=2 sample_format=1\n"
    text += "".join(WINDOW.format(t=10 * (k + 1), p95=40000 + 1000 * k) for k in range(seconds // 10))
    text += TOTAL.format(end=end, seconds=seconds, blocks=seconds * 50 if blocks is None else blocks)
    return text + ("W/fern    ( 1): audio-device: done\n" if done else "")


class DeviceRun(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.bin = Path(self.tmp.name) / "bin"
        self.bin.mkdir()
        adb = self.bin / "adb"
        adb.write_text(FAKE_ADB)
        adb.chmod(0o700)
        self.put("props.txt", "ro.product.model=Pixel 9\nro.soc.model=Tensor G4\nro.build.version.release=16\n"
                 "ro.build.version.security_patch=2026-11-05\nro.build.version.sdk=36\nro.product.cpu.abi=arm64-v8a\n")
        self.put("battery.txt", "Current Battery Service state:\n  level: 87\n  voltage: 4201\n  temperature: 305\n")
        self.put("thermal.txt", "IsStatusOverride: false\nThermal Status: 1\n")
        self.put("stats.txt", "  Estimated power use (mAh):\n    Capacity: 4700\n    UID u0a234: 1.75 fg: 1.75 ( cpu=1.2 audio=0.55 )\n")
        self.put("log.txt", log())
        self.apk = Path(self.tmp.name) / "app.apk"
        self.apk.write_bytes(b"apk")
        self.out = Path(self.tmp.name) / "out"

    def put(self, name, text):
        (self.bin / name).write_text(text)

    def run_device(self, seconds=30, allow_emulator=False):
        printed = io.StringIO()
        with patch.dict(os.environ, {"PATH": f"{self.bin}{os.pathsep}{os.environ['PATH']}"}), redirect_stdout(printed):
            code = device.run(str(self.apk), str(self.out), seconds, None, allow_emulator, sleep=lambda s: None)
        return code, printed.getvalue()

    def calls(self):
        return (self.bin / "calls.txt").read_text().splitlines()

    def test_a_complete_run_gives_the_row_and_the_record(self):
        code, printed = self.run_device()
        self.assertEqual(code, 0, printed)
        row = printed.splitlines()[-1]
        self.assertRegex(row, r"^\| \d{4}-\d\d-\d\d \| Pixel 9 \(Tensor G4\) \| 16, 2026-11-05 \| \w*\+? \| 30 \| 2 \| "
                              r"42 / 90 \| 0 \| 12\.5 \| 87 to 87 \| 1\.75 \| 30\.5 to 30\.5 \| 1 \|$")
        record = json.loads((self.out / "run.json").read_text())
        self.assertTrue(record["hardware"])
        self.assertEqual(record["estimated_mah"], 1.75)
        self.assertEqual(len(record["playback"]["windows"]), 3)
        self.assertEqual(record["playback"]["total"]["end"], "complete")
        self.assertEqual(record["samples"][0]["thermal_status"], 1)
        self.assertEqual((self.out / "logcat.txt").read_text(), log())
        calls = self.calls()
        # The battery statistics start at zero, and the phone reports no charger for the run only.
        order = [calls.index(c) for c in ("shell dumpsys batterystats --reset", "shell dumpsys battery unplug",
                                          "shell am start -W -n dev.fern.audiodevice/android.app.NativeActivity --es seconds 30",
                                          "shell dumpsys batterystats --charged dev.fern.audiodevice",
                                          "shell dumpsys battery reset", "shell am force-stop dev.fern.audiodevice")]
        self.assertEqual(order, sorted(order))

    def test_an_emulator_is_refused_before_the_install(self):
        self.put("props.txt", "ro.product.model=sdk_gphone64\nro.kernel.qemu=1\n")
        code, printed = self.run_device()
        self.assertEqual(code, 1)
        self.assertIn("FAIL the device is an emulator", printed)
        self.assertFalse(any(c.startswith("install") for c in self.calls()))

    def test_an_allowed_emulator_gives_no_row(self):
        self.put("props.txt", "ro.product.model=sdk_gphone64\nro.boot.qemu=1\n")
        code, printed = self.run_device(allow_emulator=True)
        self.assertEqual(code, 0, printed)
        self.assertEqual(printed.splitlines()[-1], "ok, on an emulator: no row")
        self.assertFalse(json.loads((self.out / "run.json").read_text())["hardware"])

    def test_a_run_that_is_no_measurement_fails_and_restores_the_battery(self):
        cases = [(log(end="paused", seconds=10), "the run ended with paused"),
                 (log(blocks=700), "700 blocks for 30 seconds"),
                 (log().replace("audio-device: total", "audio-device: other"), "no total line"),
                 (log() + "F/libc    ( 1): Fatal signal 11 (SIGSEGV)\n", "logcat: F/libc")]
        for text, want in cases:
            with self.subTest(want=want):
                (self.bin / "calls.txt").unlink(missing_ok=True)
                self.put("log.txt", text)
                code, printed = self.run_device()
                self.assertEqual(code, 1)
                self.assertIn("FAIL " + want, printed)
                self.assertNotIn("| Pixel 9", printed)
                self.assertIn("shell dumpsys battery reset", self.calls())

    def test_a_failed_cleanup_fails_the_run(self):
        self.put("stop-fails", "")
        code, printed = self.run_device()
        self.assertEqual(code, 1)
        self.assertIn("FAIL shell am force-stop dev.fern.audiodevice", printed)

    def test_readings_that_the_phone_does_not_give_are_unavailable(self):
        self.put("battery.txt", "Current Battery Service state:\n")
        self.put("thermal.txt", "")
        self.put("stats.txt", "")
        code, printed = self.run_device()
        self.assertEqual(code, 0, printed)
        self.assertTrue(printed.splitlines()[-1].endswith("| unavailable | unavailable | unavailable | unavailable |"))

    def test_the_uid_of_a_second_user(self):
        self.assertEqual(device.app_uid("package:dev.fern.audiodevice uid:1010234"), "u10a234")
        self.assertIsNone(device.app_uid("package:other uid:10001"))
        self.assertEqual(device.estimated_mah("  Uid u10a234: 0.5 ( cpu=0.5 )\n", "u10a234"), 0.5)


if __name__ == "__main__":
    unittest.main()
