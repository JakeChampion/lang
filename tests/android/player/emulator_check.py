#!/usr/bin/env python3
"""Check AAC+AVC platform playback on an Android emulator or device.

Usage: emulator_check.py APK OUT_DIR [VIDEO_APK BYTE_FIXTURE]
Requires adb, FFmpeg, and ffprobe. Set ANDROID_SERIAL for a physical device.
"""

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import importlib.util
import json
from pathlib import Path
import re
import shlex
import subprocess
import sys
import threading
import time
import uuid

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import emulator  # noqa: E402

PACKAGE = "dev.fern.playertest"
# The lines that this check also takes as a crash.
ALSO = re.compile(r"JNI DETECTED ERROR")


def adb(*args, binary=False):
    decoding = {} if binary else {"encoding": "utf-8", "errors": "replace"}
    return subprocess.run(["adb", *args], check=True, capture_output=True,
                          timeout=45, **decoding).stdout


def handler_for(path):
    data = path.read_bytes()

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_args):
            pass

        def do_HEAD(self):
            self.do_GET()

        def do_GET(self):
            if self.path != "/av.mp4":
                self.send_error(404)
                return
            start, end = 0, len(data) - 1
            requested = self.headers.get("Range") if self.command == "GET" else None
            if requested:
                match = re.fullmatch(r"bytes=([0-9]*)-([0-9]*)", requested)
                if match and match[1]:
                    start = int(match[1])
                    if match[2]:
                        end = min(end, int(match[2]))
                elif match and match[2]:
                    start = max(0, len(data) - int(match[2]))
                else:
                    start = len(data)
                if start > end:
                    self.send_response(416)
                    self.send_header("Content-Range", f"bytes */{len(data)}")
                    self.send_header("Content-Length", "0")
                    self.end_headers()
                    return
            self.send_response(206 if requested else 200)
            self.send_header("Content-Type", "video/mp4")
            self.send_header("Accept-Ranges", "bytes")
            self.send_header("Content-Length", str(end - start + 1))
            if requested:
                self.send_header("Content-Range", f"bytes {start}-{end}/{len(data)}")
            self.end_headers()
            if self.command != "HEAD":
                try:
                    self.wfile.write(data[start:end + 1])
                except (BrokenPipeError, ConnectionResetError):
                    pass

    return Handler


def write_fixture(out):
    path = out / "av.mp4"
    subprocess.run([
        "ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i",
        "testsrc=size=320x240:rate=25", "-f", "lavfi", "-i",
        "sine=frequency=440:sample_rate=48000", "-t", "4", "-c:v", "libx264",
        "-g", "25", "-pix_fmt", "yuv420p", "-c:a", "aac", "-ac", "2",
        "-movflags", "+faststart", str(path),
    ], check=True, timeout=45)
    result = subprocess.run([
        "ffprobe", "-v", "error", "-show_streams", "-show_format", "-of", "json",
        str(path),
    ], check=True, capture_output=True, text=True, timeout=15)
    metadata = json.loads(result.stdout)
    streams = metadata["streams"]
    if len(streams) != 2:
        raise AssertionError(f"expected one video and one audio stream: {streams}")
    video, audio = streams
    if (video.get("codec_name"), video.get("width"), video.get("height")) != ("h264", 320, 240):
        raise AssertionError(f"invalid video fixture: {video}")
    if (audio.get("codec_name"), audio.get("sample_rate"), audio.get("channels")) != ("aac", "48000", 2):
        raise AssertionError(f"invalid audio fixture: {audio}")
    (out / "fixture.json").write_text(json.dumps(metadata, indent=2) + "\n")


def verify_screen(data):
    pixels = subprocess.run([
        "ffmpeg", "-v", "error", "-i", "pipe:0", "-vf",
        "crop=iw/2:ih/2:iw/4:ih/4,scale=32:32", "-pix_fmt", "rgb24", "-f",
        "rawvideo", "-",
    ], input=data, check=True, capture_output=True, timeout=15).stdout
    if len(pixels) != 32 * 32 * 3:
        raise AssertionError(f"unexpected screenshot size: {len(pixels)} bytes")
    colors = {pixels[i:i + 3] for i in range(0, len(pixels), 3)}
    if len(colors) <= 8 or max(pixels) - min(pixels) <= 100:
        raise AssertionError("video surface is blank")


def run_playback(uri, error_uri, out):
    out.mkdir(parents=True, exist_ok=True)
    adb("shell", "am", "force-stop", PACKAGE)
    log = ""
    try:
        adb("logcat", "-c")
        command = ["shell", "am", "start", "-W", "-n", PACKAGE + "/android.app.NativeActivity",
                   "--es", "uri", uri, "--es", "error_uri", error_uri]
        if uri.startswith("content://"):
            # The shell owns the MediaStore fixture and cannot grant its URI.
            sdk = int(adb("shell", "getprop", "ro.build.version.sdk").strip())
            permission = "READ_MEDIA_VIDEO" if sdk >= 33 else "READ_EXTERNAL_STORAGE"
            adb("shell", "pm", "grant", PACKAGE, "android.permission." + permission)
            command += ["-d", uri]
        adb(*command)
        # Two playback rounds take about 12 seconds. The error round waits for
        # the retries of the platform's HTTP source, about 30 seconds more.
        deadline = time.monotonic() + 120
        screen = None
        audio_dump = False
        while time.monotonic() < deadline:
            log = adb("logcat", "-d", "-v", "time", "fern:I", "AndroidRuntime:E", "*:F")
            if "playertest: FAIL" in log or "playertest: passed" in log:
                break
            if "playertest: paused position_ms=" in log and screen is None:
                screen = adb("exec-out", "screencap", "-p", binary=True)
                (out / "screen.png").write_bytes(screen)
            if "playertest: seeked" in log and not audio_dump:
                (out / "audio-flinger.txt").write_text(adb("shell", "dumpsys", "media.audio_flinger"))
                (out / "media-player.txt").write_text(adb("shell", "dumpsys", "media.player"))
                audio_dump = True
            time.sleep(0.1)
        print("\n".join(line for line in log.splitlines() if "playertest:" in line), flush=True)
        if "playertest: FAIL" in log or emulator.crashes(log, ALSO):
            raise AssertionError(log)
        for marker in ("opened", "prepared round=0", "paused position_ms=", "pause stable",
                       "seeked position_ms=", "timestamp media_us=", "completed round=0",
                       "prepared round=1", "speed took_ms=", "completed round=1", "slots ", "expected error", "passed"):
            if "playertest: " + marker not in log:
                raise AssertionError("missing " + marker)
        if screen is None:
            raise AssertionError("no screenshot during playback")
        verify_screen(screen)
        (out / "logcat.txt").write_text(log)
        (out / "meminfo.txt").write_text(adb("shell", "dumpsys", "meminfo", PACKAGE))
        (out / "device.txt").write_text(adb("shell", "getprop", "ro.build.fingerprint"))
    finally:
        playback_failed = sys.exc_info()[0] is not None
        if playback_failed:
            try:
                (out / "logcat.txt").write_text(log)
            except OSError as error:
                print("Player diagnostic failed: logcat.txt: " + str(error), flush=True)
        # Keep platform errors and URI grants before force-stop removes them.
        for name, command in (
            ("logcat-all.txt", ("logcat", "-d", "-v", "time")),
            ("activity-permissions.txt", ("shell", "dumpsys", "activity", "permissions")),
            ("media-player-final.txt", ("shell", "dumpsys", "media.player")),
        ):
            try:
                details = adb(*command)
                (out / name).write_text(details)
                if name == "logcat-all.txt" and "playertest: FAIL" in log:
                    print("\n".join(details.splitlines()[-160:]), flush=True)
            except (OSError, subprocess.SubprocessError) as error:
                print("Player diagnostic failed: " + name + ": " + str(error), flush=True)
        try:
            adb("shell", "am", "force-stop", PACKAGE)
        except (OSError, subprocess.SubprocessError) as error:
            if not playback_failed:
                raise
            print("Player cleanup failed: " + str(error), flush=True)


def insert_media():
    collection = "content://media/external/video/media"
    name = "fern-player-" + uuid.uuid4().hex + ".mp4"
    adb("shell", "content", "insert", "--uri", collection,
        "--bind", "_display_name:s:" + name, "--bind", "mime_type:s:video/mp4")
    # Some Android releases return no URI from content insert.
    result = adb("shell", "content", "query", "--uri", collection,
                 "--projection", "_id", "--where", shlex.quote("_display_name='" + name + "'"))
    match = re.fullmatch(r"Row: 0 _id=([0-9]+)", result.strip())
    if match is None:
        raise AssertionError("MediaStore query did not return one created video item: " + result)
    return collection + "/" + match[1]


def write_media(uri, path):
    data = path.read_bytes()
    subprocess.run(["adb", "shell", "-T", "content", "write", "--uri", uri],
                   input=data, check=True, capture_output=True, timeout=45)
    actual = adb("exec-out", "content", "read", "--uri", uri, binary=True)
    if actual != data:
        raise AssertionError("MediaStore fixture differs")


def native_content_fixture(video, output):
    path = Path(__file__).resolve().parents[1] / 'video' / 'native_av_fixture.py'
    spec = importlib.util.spec_from_file_location('native_content_fixture', path)
    fixture = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(fixture)
    fixture.create(video, output)


def main(apk, directory, video_apk=None, byte_fixture=None):
    out = Path(directory).resolve()
    out.mkdir(parents=True, exist_ok=True)
    write_fixture(out)
    server = ThreadingHTTPServer(("127.0.0.1", 0), handler_for(out / "av.mp4"))
    threading.Thread(target=server.serve_forever, daemon=True).start()
    port = str(server.server_address[1])
    mapped = False
    media_uri = None
    video_uri = None
    native_uri = None
    try:
        adb("install", "-r", apk)
        adb("reverse", "tcp:" + port, "tcp:" + port)
        mapped = True
        uri = "http://127.0.0.1:" + port + "/av.mp4"
        run_playback(uri, uri + ".missing", out / "http")
        media_uri = insert_media()
        write_media(media_uri, out / "av.mp4")
        (out / "content-uri.txt").write_text(media_uri + "\n")
        run_playback(media_uri, uri + ".missing", out / "content")
        if video_apk is not None:
            video_uri = insert_media()
            write_media(video_uri, Path(byte_fixture))
            (out / "video-content-uri.txt").write_text(video_uri + "\n")
            runner = Path(__file__).resolve().parents[1] / "video" / "emulator_check.py"
            subprocess.run([sys.executable, str(runner), video_apk,
                            str(out / "video-content"), video_uri], check=True, timeout=180)
            native_path = out / 'native-content-av.mp4'
            native_content_fixture(Path(byte_fixture), native_path)
            native_uri = insert_media()
            write_media(native_uri, native_path)
            (out / 'native-av-content-uri.txt').write_text(native_uri + '\n')
            subprocess.run([sys.executable, str(runner), video_apk, str(out / 'native-av-content'),
                            '--native-av-uri', native_uri], check=True, timeout=180)
    finally:
        try:
            try:
                try:
                    if native_uri is not None:
                        adb("shell", "content", "delete", "--uri", native_uri)
                finally:
                    if video_uri is not None:
                        adb("shell", "content", "delete", "--uri", video_uri)
            finally:
                if media_uri is not None:
                    adb("shell", "content", "delete", "--uri", media_uri)
        finally:
            try:
                if mapped:
                    adb("reverse", "--remove", "tcp:" + port)
            finally:
                server.shutdown()
                server.server_close()
    print("Android HTTP and content URI playback, pause, seek, timeline, reuse, and errors passed", flush=True)


if __name__ == "__main__":
    if len(sys.argv) not in (3, 5):
        sys.exit(__doc__)
    main(*sys.argv[1:])
