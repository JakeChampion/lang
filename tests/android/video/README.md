# Low-latency decode on a physical device

The emulator of CI has one software AVC decoder. It gives its first frame
after one access unit, with the low-latency fields of `video.Config` and
without them. Thus the emulator does not show what the fields do. This
procedure measures a hardware decoder on a phone. Do it on each new phone
model. Record each run in "Device runs of the low-latency procedure" in
`docs/VIDEO-CODECS.md`.

## The test app

`latency_app.fern` is a NativeActivity app. At its start it does these
steps for each of three frame sizes, and then stops:

1. An AVC encoder of the phone makes 12 frames.
2. A decoder with no low-latency field takes the access units one at a
   time. The app counts the access units before the first frame.
3. A decoder with `low_latency` and `realtime` does the same.

The sizes are 320x240, 1280x720 and 1920x1080. A line has this form:

```
latency-device: size=WxH low_latency=LOW inputs_before_output=N held_all=HELD feature=FEATURE decoder=NAME
```

- `N` is the number of access units that the decoder took before its first
  frame. The decoder has 50 ms after each access unit.
- `HELD` is `true` when the decoder gave no frame for the 12 access units.
- `FEATURE` is `true` when the codec declares `FEATURE_LowLatency`.
- `NAME` is the codec that `open_preferred` selected.

A size that the phone cannot encode or decode gives one line with `error`.

## Do the run

1. Connect the phone with USB debugging on. Do `adb devices` and make sure
   that it shows one device.
2. Build the app, install it and start it:

   ```sh
   make build
   ./bin/fern -apk build/latency.apk -apk-package dev.fern.latencytest \
     -apk-min-sdk 29 -apk-run tests/android/video/latency_app.fern
   ```

3. Wait for the line `latency-device: done`. To read the lines again, do
   this:

   ```sh
   adb logcat -d -s fern | grep latency-device
   ```

4. Read the identity of the phone:

   ```sh
   adb shell getprop ro.product.model
   adb shell getprop ro.build.version.release
   adb shell getprop ro.soc.model
   git rev-parse --short HEAD
   ```

## With no computer

`latency_screen.fern` is the same check with a screen. Build it on a
computer one time, and send the APK to the phone:

```sh
./bin/fern -apk build/latency-check.apk -apk-package dev.fern.latencycheck \
  -apk-label "Fern Latency Check" -apk-min-sdk 29 tests/android/video/latency_screen.fern
```

On the phone, install the APK, open the app and tap "Run the check". After
about 20 seconds the screen shows one line for each size. Take a
screenshot. The model of the phone is in the settings of the phone.

## The result

The low-latency fields do their work when, for each size, the line with
`low_latency=true` has `inputs_before_output=1`. A larger number without
the fields shows the frames that the decoder holds.

These results are defects. Open an issue for each one, with the lines:

- A line with `low_latency=true` has `feature=true` and a number larger
  than 1.
- The number with the fields is larger than the number without them.
- A line has `error` for a size that the phone plays in other apps.

A phone before Android 11 ignores the `low-latency` key. Write the Android
version in the record.

## The record

Add one row for each size to the table in `docs/VIDEO-CODECS.md`. Put the
log lines under the table, with the date of the run as their heading.
