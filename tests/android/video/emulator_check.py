#!/usr/bin/env python3
"""Verify codec export and playback on a running Android emulator or device.

Usage: emulator_check.py APK OUT_DIR [CONTENT_URI]
       emulator_check.py APK OUT_DIR --native-av-uri CONTENT_URI
Requires adb, FFmpeg, and ffprobe. OUT_DIR receives clips, logs, and metrics.
Set ANDROID_SERIAL to select a physical device. The test requires API 29.
"""

import json
import hashlib
import importlib.util
from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402

PACKAGE = "dev.fern.videotest"

fixture_spec = importlib.util.spec_from_file_location("native_av_fixture", Path(__file__).with_name("native_av_fixture.py"))
fixture = importlib.util.module_from_spec(fixture_spec)
fixture_spec.loader.exec_module(fixture)


def require(condition, detail):
    if not condition:
        raise AssertionError(detail)


def adb(*args, binary=False):
    return subprocess.run(
        ["adb", *args], check=True, capture_output=True, text=not binary, timeout=45
    ).stdout


def verify_clip(path):
    result = subprocess.run(
        ["ffprobe", "-v", "error", "-select_streams", "v:0", "-count_frames",
         "-show_entries", "stream=codec_name,width,height,nb_read_frames",
         "-of", "json", str(path)],
        check=True, capture_output=True, text=True, timeout=30,
    )
    streams = json.loads(result.stdout)["streams"]
    require(len(streams) == 1, streams)
    stream = streams[0]
    require(stream == {
        "codec_name": "h264", "width": 128, "height": 128, "nb_read_frames": "12"
    }, stream)
    decoded = subprocess.run(
        ["ffmpeg", "-v", "error", "-i", str(path), "-f", "rawvideo", "-pix_fmt",
         "rgb24", "-"], check=True, capture_output=True, timeout=30,
    ).stdout
    require(len(decoded) == 12 * 128 * 128 * 3, len(decoded))
    # Both producers generate neutral 50-percent gray. Check every decoded sample.
    bounds = min(decoded), max(decoded)
    require(bounds[0] >= 110 and bounds[1] <= 145, bounds)
    return stream


def verify_screen(data):
    # FFmpeg decodes the Android screenshot. No additional image package is needed.
    pixels = subprocess.run(
        ["ffmpeg", "-v", "error", "-i", "pipe:0", "-vf",
         "crop=32:32:iw/2-16:ih/2-16", "-f", "rawvideo", "-pix_fmt", "rgb24", "-"],
        input=data, check=True, capture_output=True, timeout=30,
    ).stdout
    require(len(pixels) == 32 * 32 * 3, len(pixels))
    bounds = min(pixels), max(pixels)
    require(bounds[0] >= 105 and bounds[1] <= 150, bounds)


def native_cursor_metrics(log):
    lines = [line for line in log.splitlines() if 'videotest: native AV cursor' in line]
    require(len(lines) == 2, lines)
    peaks = []
    for line in lines:
        match = re.search(r'videotest: native AV cursor peak_samples=([0-9]+)$', line)
        require(match is not None, line)
        peak = int(match.group(1))
        require(0 < peak <= 2048, peak)
        peaks.append(peak)
    return peaks


def latency_metrics(log):
    """The access units before the first frame, without and with the low-latency key."""
    rows = re.findall(r"videotest: latency low_latency=(false|true) inputs_before_output=([0-9]+) "
                      r"held_all=(false|true) feature=(false|true) decoder=(\S+)$", log, re.MULTILINE)
    require([row[0] for row in rows] == ["false", "true"], f"latency rows: {rows}")
    require(all(int(row[1]) >= 1 for row in rows), f"latency rows: {rows}")
    return [{"low_latency": row[0] == "true", "inputs_before_output": int(row[1]),
             "held_all": row[2] == "true", "feature": row[3] == "true", "decoder": row[4]} for row in rows]


def native_av_metrics(log):
    require("videotest: native AAC frames=19200 rate=48000 channels=2" in log, "missing native AAC format")
    submissions = re.findall(r"videotest: native AV submitted_frames=(\d+) origin_us=(\d+)", log)
    require(submissions == [('19200', '0'), ('14400', '100000')], submissions)
    timestamps = []
    for line in log.splitlines():
        if "videotest: native AV timestamp" not in line:
            continue
        if line.endswith("videotest: native AV timestamp unavailable"):
            timestamps.append(None)
            continue
        value = re.search(r"videotest: native AV timestamp frames=(\d+) monotonic_ns=(\d+)$", line)
        require(value is not None, line)
        position, time_ns = map(int, value.groups())
        require(max(position, time_ns) <= (1 << 63) - 1, "native timestamp exceeds int64")
        timestamps.append({'frame_position': position, 'monotonic_ns': time_ns})
    require(len(timestamps) == 2, timestamps)
    return {'rate': 48000, 'channels': 2, 'frames': 19200, 'timestamps': timestamps,
            'cursor_peak_samples': native_cursor_metrics(log),
            'submissions': [{'frames': int(n), 'origin_us': int(at)} for n, at in submissions]}


# Neither decoder is the ISO reference, so the limit is the limited-accuracy criterion of ISO/IEC 14496-26:
# an RMS difference below 2^-11/sqrt(12) of full scale, 16/sqrt(12) signed 16-bit units. It sets no peak limit.
AUDIO_CODEC_RMS_MILLI = 4618


def audio_codec_metrics(log):
    """MediaCodec decodes the fixture AAC twice, with a flush between, and matches the native PCM."""
    names = re.findall(r"videotest: audio codec name=(\S+) implementation=(Hardware|Software|Unknown) "
                       r"attempts=([0-9]+)$", log, re.MULTILINE)
    require(len(names) == 1, f"audio codec rows: {names}")
    formats = re.findall(r"videotest: audio codec format rate=([0-9]+) channels=([0-9]+) encoding=([0-9]+)$",
                         log, re.MULTILINE)
    require(formats == [("48000", "2", "2")], f"audio codec format: {formats}")
    passes = re.findall(r"videotest: audio codec pass=([0-9]+) frames=([0-9]+) packets=([0-9]+) lag=(-?[0-9]+) "
                        r"peak=([0-9]+) rms_milli=([0-9]+)$", log, re.MULTILINE)
    require([row[0] for row in passes] == ["1", "2"], f"audio codec passes: {passes}")
    rows = [{"frames": int(row[1]), "packets": int(row[2]), "lag": int(row[3]), "peak": int(row[4]),
             "rms_milli": int(row[5])} for row in passes]
    for row in rows:
        require(row["frames"] == 1024 * row["packets"] and row["frames"] >= fixture.FRAMES, f"audio codec frames: {row}")
        require(row["lag"] == 0, f"audio codec output is not aligned with the edit list: {row}")
        require(row["rms_milli"] <= AUDIO_CODEC_RMS_MILLI, f"audio codec PCM differs from the native decode: {row}")
    require(rows[0]["frames"] == rows[1]["frames"] and rows[0]["packets"] == rows[1]["packets"],
            f"audio codec flush changed the frame count: {rows}")
    name, implementation, attempts = names[0]
    return {"decoder": name, "implementation": implementation, "attempts": int(attempts),
            "format": {"rate": 48000, "channels": 2, "encoding": 2}, "passes": rows}


def native_content_metrics(log, expected):
    require(0 < len(expected) <= 2097152, len(expected))
    values = re.findall(r"videotest: native content bytes=([0-9]+) sha256=([0-9a-f]{64})$", log, re.MULTILINE)
    require(len(values) == 1, values)
    count, digest = values[0]
    require(int(count) == len(expected), values)
    require(digest == hashlib.sha256(expected).hexdigest(), values)
    return {'bytes': int(count), 'sha256': digest}


def native_content_av_metrics(log, expected):
    lines = [line for line in log.splitlines() if 'videotest: native AV source=' in line]
    require(len(lines) == 1 and lines[0].endswith('videotest: native AV source=content'), lines)
    return {'audio': native_av_metrics(log), 'content': native_content_metrics(log, expected)}


def main(apk, out_dir, content_uri=None, av_path=None, av_uri=None):
    require(sum(value is not None for value in (content_uri, av_path, av_uri)) <= 1, "select only one fixture source")
    native_content = av_uri is not None
    if native_content:
        content_uri = av_uri
    out = Path(out_dir)
    out.mkdir(parents=True, exist_ok=True)
    sdk = int(adb("shell", "getprop", "ro.build.version.sdk").strip())
    require(sdk >= 29, f"Android API 29 required, got {sdk}")
    adb("install", "-r", apk)
    adb("shell", "am", "force-stop", PACKAGE)
    adb("logcat", "-c")
    command = ["shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity"]
    if av_path is not None:
        command += ['--es', 'av_path', av_path]
    if content_uri is not None:
        require(content_uri.startswith("content://"), content_uri)
        # The shell owns the MediaStore fixture and cannot grant its URI.
        permission = "READ_MEDIA_VIDEO" if sdk >= 33 else "READ_EXTERNAL_STORAGE"
        adb("shell", "pm", "grant", PACKAGE, "android.permission." + permission)
        command += ["--es", "av_uri" if native_content else "uri", content_uri, "-d", content_uri]
    log = ""
    playback_failed = True
    try:
        adb(*command)
        deadline = time.monotonic() + 75
        while time.monotonic() < deadline:
            log = adb("logcat", "-d", "-v", "brief", "fern:I", "AndroidRuntime:E", "*:F")
            if "videotest: roundtrip complete" in log or "videotest: FAIL" in log:
                break
            time.sleep(0.25)
        (out / "logcat.txt").write_text(log)
        print("\n".join(line for line in log.splitlines() if "videotest:" in line), flush=True)
        require("videotest: FAIL" not in log, log)
        require(not emulator.crashes(log), log)
        require("videotest: roundtrip complete" in log, "codec test timeout")
        if content_uri is None and av_path is None:
            require("export surface=false frames=12" in log, log)
            require("export surface=true frames=12" in log, log)
        elif content_uri is not None:
            require("videotest: source=content offset=" in log, log)
        require("decoder name=" in log, log)
        require("videotest: same surface accepted while paused" in log, log)
        directory = re.search(r"videotest: sdk=\d+ directory=(\S+)", log).group(1)
        metrics = {"build": adb("shell", "getprop", "ro.build.fingerprint").strip(),
                   "abi": adb("shell", "getprop", "ro.product.cpu.abi").strip(),
                   "clips": {}}
        if content_uri is None and av_path is None:
            metrics['latency'] = latency_metrics(log)
        if av_path is not None:
            metrics['native_av'] = native_av_metrics(log)
            metrics['audio_codec'] = audio_codec_metrics(log)
        if content_uri is not None:
            expected = adb('exec-out', 'content', 'read', '--uri', content_uri, binary=True)
            metrics['native_content'] = native_content_metrics(log, expected)
            if native_content:
                metrics['native_content_av'] = native_content_av_metrics(log, expected)
        for name in (("byte", "surface") if content_uri is None and av_path is None else ()):
            path = out / (name + ".mp4")
            path.write_bytes(adb("exec-out", "run-as", PACKAGE, "cat", directory + "/" + name + ".mp4", binary=True))
            metrics["clips"][name] = verify_clip(path)
        # Keep the codec alive until the scheduled last frame reaches the display.
        time.sleep(0.3)
        screen = adb("exec-out", "screencap", "-p", binary=True)
        (out / "screen.png").write_bytes(screen)
        verify_screen(screen)
        (out / "meminfo.txt").write_text(adb("shell", "dumpsys", "meminfo", PACKAGE))
        (out / "metrics.json").write_text(json.dumps(metrics, indent=2) + "\n")
        playback_failed = False
    except BaseException:
        if log:
            try:
                (out / "logcat.txt").write_text(log)
            except OSError as error:
                print(f"Could not save playback log: {error}", file=sys.stderr)
        raise
    finally:
        try:
            adb("shell", "am", "force-stop", PACKAGE)
        except (OSError, subprocess.SubprocessError) as error:
            if not playback_failed:
                raise
            print(f"Could not stop video activity: {error}", file=sys.stderr)
    print("Android video export, pixels, surface playback, pause, and seek passed", flush=True)
    return directory


def native_av(apk, directory, private_directory):
    out = Path(directory)
    path = out / 'native-av.mp4'
    metadata = fixture.create(out / 'byte.mp4', path)
    (out / 'native-av-fixture.json').write_text(json.dumps(metadata, indent=2) + '\n')
    require(re.fullmatch(r'/data/(?:user/\d+|data)/dev\.fern\.videotest/files', private_directory), private_directory)
    destination = private_directory + '/native-av.mp4'
    data = path.read_bytes()
    subprocess.run(['adb', 'shell', '-T', 'run-as', PACKAGE, 'tee', destination], input=data,
                   stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, check=True, timeout=45)
    require(adb('exec-out', 'run-as', PACKAGE, 'cat', destination, binary=True) == data, "private fixture readback differs")
    main(apk, out / 'native-av', av_path=destination)


if __name__ == "__main__":
    if len(sys.argv) == 5 and sys.argv[3] == '--native-av-uri':
        main(sys.argv[1], sys.argv[2], av_uri=sys.argv[4])
        sys.exit(0)
    if len(sys.argv) not in (3, 4):
        sys.exit(__doc__)
    private = main(*sys.argv[1:])
    if len(sys.argv) == 3:
        native_av(sys.argv[1], sys.argv[2], private)
