# Sustained playback on a physical device

The emulator of CI has no battery and no audio hardware. Its time
measurements are not those of a phone. This procedure plays decoded sound
on a phone for ten minutes or more, and records the run. Record each run in
"Device runs of sustained playback" in `docs/AUDIO-CODECS.md`.

## The test app

`sustained_app.fern` is a NativeActivity app. It encodes half a second of a
stereo tone to QOA one time. Then it decodes the frames again and again on
the thread of the app, while a `Buffered` stream of `std/android/audio`
plays them. It logs one line for each ten seconds:

```
audio-device: window t_s=T blocks=N decode_ns_p50=A decode_ns_p95=B decode_ns_max=C steady_allocations=K underruns=U callback_gap_ns=G queued=Q
```

- `N` is the number of frames that the app decoded in the ten seconds. A
  frame has 20 ms of sound.
- `A`, `B` and `C` are the median, the 95th percentile and the largest
  decode time of one frame.
- `K` is the largest number of allocations of one decode.
- `U` is the number of underruns of the stream from its start.
- `G` is the largest time between two calls of the data callback, from the
  start.
- `Q` is the number of frames in the ring.

At the end it logs a line that starts with `audio-device: total`, and then
`audio-device: done`. The total has `end=complete` for a full run. A run
that leaves the screen has `end=paused`, and is not a measurement.

## Prepare

1. Charge the phone to 80% or more. Let it cool to the temperature of the
   room.
2. Stop the other apps. Turn on the airplane mode. Set the brightness of
   the screen to its minimum. The app keeps the screen on.
3. Set the media volume to a level that you can hear. Use the loudspeaker
   of the phone, with no headset.
4. Connect the phone with USB debugging on. Do `adb devices` and make sure
   that it shows one device.

## Do the run

```sh
make build
./bin/fern -apk build/audiodevice.apk -apk-package dev.fern.audiodevice \
  -apk-min-sdk 28 tests/android/audio/sustained_app.fern
python3 tests/android/audio/device_run.py build/audiodevice.apk build/audio-device --seconds 600
```

Do not touch the phone during the run. The script does these steps:

1. It reads the model, the SoC, the Android version and the patch level.
2. It sets the battery statistics of Android to zero. It tells Android that
   the phone is not on a charger, so that Android counts the power.
3. It starts the app, and reads the battery and the thermal service each
   30 seconds.
4. It reads the power that Android estimates for the app.
5. It tells Android to read the charger again, and stops the app.

Use `--seconds 1800` for a run of 30 minutes, which shows the thermal
behavior better.

## The result

The script fails when the run is not a measurement, and gives the cause.
After a good run its last line is the row for the table. `build/audio-device`
has `run.json`, `logcat.txt` and `batterystats.txt`.

These results are defects. Open an issue for each one, with `run.json`:

- The number of underruns is more than 0.
- `steady_allocations` is more than 0 in a window.
- The largest callback gap is more than 100 ms.
- The thermal status is more than 1 at the end of a run of ten minutes.

The battery level of a phone on USB goes up during the run. The power of
the app comes from the statistics of Android, which estimate it from the
time of the CPU and of the audio. It is not a measurement of the current.
For a measurement of the current, use a phone with a power monitor.

## With no computer

`sustained_screen.fern` is the same playback with the result on the screen.
It plays the tone for three minutes. It does not read the battery or the
temperature, so it is not the ten-minute run.

```sh
./bin/fern -apk build/soundcheck.apk -apk-package dev.fern.soundcheck \
  -apk-label "Fern sound check" -apk-min-sdk 28 tests/android/audio/sustained_screen.fern
```

The Android job of CI builds the same file as `fern-soundcheck.apk`.

1. Install the APK on the phone and open "Fern sound check".
2. Keep the screen open. The tone is in the left channel only, so listen
   with the left ear of a headset.
3. To test a change of the audio device, connect a headset or a Bluetooth
   device while the tone plays, and then remove it.
4. After three minutes the screen shows the result. Take a screenshot.

The result has the underruns, the number of decoded blocks, the longest
decode, the allocations of a decode and the longest callback gap. It has
one line for each change of the audio device id, with the second of the
change. "New streams" is the number of streams that the app opened after
Android disconnected one. Record the run in "Runs of the app with a screen"
in `docs/AUDIO-CODECS.md`.
