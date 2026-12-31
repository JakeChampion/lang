# Fluid

Fluid is a fluid simulation that fills the screen, and nothing else. Each
finger that moves on the screen pushes coloured dye through the fluid.

It is the Android app of the web page
[JakeChampion/neo](https://github.com/JakeChampion/neo). It is a
NativeActivity with no Java code of its own. The simulation runs on the GPU,
in the GLSL shaders of the page, through OpenGL ES 3.

The app is a live wallpaper also. [Live wallpaper](#live-wallpaper) tells
how to set it. The wallpaper has a Quick Settings tile and a settings
screen, which [Settings of the wallpaper](#settings-of-the-wallpaper)
describes.

Build it and put it on a phone:

```sh
fern -apk fluid.apk examples/android/fluid/app.fern
adb install fluid.apk
```

`fern -apk fluid.apk -apk-run examples/android/fluid/app.fern` builds the app,
installs it, starts it, and shows its log lines.

## Controls

The button in the top right corner opens a dialog. Each row of the dialog
does one thing at a tap. A keyboard does the same things with the keys of
the page.

| Row | Key | What it does |
|---|---|---|
| Pause, or Resume | `P` | Stops the fluid, or lets it move again |
| Add a splat burst | `Space` | Adds a number of random splats |
| Save this frame | `S` | Puts a PNG picture of the fluid in `Pictures/Fluid` of the gallery |
| Kid mode | `K` | Starts or stops kid mode |
| Full screen | `F` | Hides or shows the system bars |
| Bloom | `B` | Turns the glow on or off |
| Sun rays | `R` | Turns the sun rays on or off |
| Colour cycling | `C` | Lets the colour of the dye change with the time, or keeps it |

The `?` key opens and closes the dialog. The back key, the Escape key, the
close button and a tap outside the dialog close it. The back key then closes
the app. On a window that is too low for the dialog, a drag scrolls its rows.

TalkBack reads the button and each row, with the state of each switch. A
double tap does the action of the row.

## Kid mode

Kid mode is for a phone in the hands of a small child. It takes the button
and the dialog away, hides the system bars, and keeps the screen on. The
back key does nothing.

Kid mode also pins the app to the screen. A web page cannot do that. Android
asks you before it pins the app. While the app is pinned, the Home key and
the Overview key do not leave it.

To leave kid mode, hold the faint ring in the top right corner for 3
seconds. The ring fills while you hold it. The app then takes its pin off.
A keyboard leaves with `K`. TalkBack leaves with a double tap on the ring,
because a person who uses TalkBack cannot hold a button.

## Live wallpaper

The same APK has the wallpaper service `dev.fern.fluid.Paper`. `fern -apk`
finds the service class in `app.fern`. It writes the permission, the intent
filter and the XML resource that the wallpaper picker needs. No flag is
necessary.

To set the wallpaper on a phone:

1. Install the APK.
2. Hold a finger on an empty part of the home screen.
3. Select "Wallpaper & style", and then the list of the live wallpapers.
4. Select "Fluid", and then "Set wallpaper".

This command opens the preview of the picker directly:

```sh
adb shell am start -a android.service.wallpaper.CHANGE_LIVE_WALLPAPER \
  --ecn android.service.wallpaper.extra.LIVE_WALLPAPER_COMPONENT \
  dev.fern.fluid/dev.fern.fluid.Paper
```

| Case | What the wallpaper does |
|---|---|
| A finger on an empty part of the home screen | The finger pushes dye through the fluid, as in the app |
| No touch | Each 2.5 seconds, the wallpaper adds one soft splat, so it always shows dye |
| The pages of the home screen | The fluid is 12% wider than the screen. The first page shows its left part, and the last page shows its right part |
| No engine that a person can see | The wallpaper draws no frame, and the loop of the app sleeps. A window that covers the home screen does this, and a screen that is off |
| A display of 60 or 90 Hz | One frame for each refresh |
| A display of 120 Hz | One frame for each second refresh |
| The battery saver | 20 frames in a second, and the loop sleeps between two frames. Each texture has half the resolution on each side. The pressure takes 10 iterations. The fluid has no bloom and no sun rays, and it moves more slowly, with one step for each frame |
| The dark theme | A black background, with the bloom and the sun rays |
| The light theme | A light background, with no bloom and no sun rays |
| The colours of the system | The wallpaper gives the system the hue of its dye and the colour of its background. The hue goes around one time in 8 minutes. The system gets new colours when the hue goes to the next of 6 parts, and when the theme changes |
| The preview of the picker | The preview and the home screen each have an engine. One fluid shows on the two surfaces |
| An engine that loses its surface | The fluid stays, and it shows again on the new surface |

The wallpaper reads the theme and the battery saver when an engine becomes
visible, and then each 2 seconds while it draws. Android gives no event for
them to a service with no activity.

The app and the wallpaper are in one process with one loop, and they draw
with one OpenGL ES context. Each has its own fluid. The wallpaper ignores
the settings of the Intent, the dialog and "Remove animations".

The frame time and the battery use on a phone are not measured yet.

### Settings of the wallpaper

The wallpaper has three settings. The table above shows what the wallpaper
does with the default of each one.

| Setting | Default | What it does |
|---|---|---|
| Palette | All colours | The colours of the dye. "All colours" has each hue, and its main hue goes around one time in 8 minutes. "Ember", "Forest", "Ocean" and "Violet" each have the hues near one hue. The dye of a finger, the splats with no touch and the colours for the system follow the palette |
| Splats with no touch | On | With the setting off, only a finger adds dye |
| Slow down with the battery saver | On | With the setting off, the wallpaper ignores the battery saver of the system |

The APK has the tile service `dev.fern.fluid.Palette`. `fern -apk` finds the
class in `app.fern`, and `tile_icon` of `fern.toml` gives its icon. To add
the tile, edit the Quick Settings panel and drag "Fluid" into it. A tap on
the tile selects the next palette. The tile shows "Fluid palette" and the
name of the palette. It is on for each palette of one hue.

The APK has the settings activity `dev.fern.fluid.Settings`, which
`fern.toml` declares with `wallpaper_settings`. The wallpaper picker shows a
settings button for the wallpaper, which opens the activity. The activity
shows one row for each setting, and a tap on a row changes its setting.
TalkBack reads each row with its value. The back key closes the activity.
This command opens it directly:

```sh
adb shell am start -n dev.fern.fluid/dev.fern.fluid.Settings
```

The app keeps the settings in the file `wallpaper.txt` of its private
files. Each loop of the app reads the file when it starts. Thus the
settings stay when Android stops the process, and the tile changes the
palette while the app has no activity. The settings activity and the tile
are in the loop of the app and the wallpaper.

## Animations of the system

When the animations of the system are off, the app starts with a still
fluid. The setting is "Remove animations", or an animator duration scale of
0. A touch on the fluid, or a burst, starts the fluid. A pause that you
chose stays.

A paused fluid uses no power: the app draws a frame only after a change.

## Touch

Each finger pushes the dye, and each finger has its own colour. A mouse
pushes the dye when it moves, with no button down. One finger at a time
uses the button or the dialog. The other fingers stay on the fluid.

Android collects the places of a finger, and gives them at the next frame
of the display. On Android 11 and later, the app asks for each place at
once, with `unbatched_touch` of `std/android`. `touch_pointers` gives the
places of each finger of an event, with their times.

The places come at times that are not the times of the frames of the
display. A frame can thus get no place, and the next frame two. So each
frame asks the path of each finger for its place at a time before the
frame, between two places of the path. A finger with a constant speed
pushes the fluid by the same amount in each frame.

The time before the frame is the lag, and 1 ms. The lag is the longest
time that the newest place was old at a frame, while the finger moved. A
finger that stops does not make the lag longer. The lag gets shorter again
when the places come sooner.

### Where the dye goes

The display shows a frame some time after the app starts it: 2 refreshes
on most phones, which is 33 ms at 60 Hz. A finger that moves 1500 pixels in
a second is 50 pixels away by then. The page puts the dye at the last place
of the finger that it knows, so the dye is behind the finger.

The app puts the dye where the finger is at the time of the display.
Android tells the app when it showed each frame, with `frame_times` of
`std/android/gl`, so the app knows that time. The app estimates the place
of the finger from the curve that fits its last places best. In the
estimate, a finger that gets slower stops, and does not go back.

`fingers_test.fern` moves a finger along a line, two waves, a circle and a
reach, on displays of 60 and 120 Hz. It measures the distance from the dye
to the finger at the time of the display, on a window of 2000 pixels. For
the slow wave at 60 Hz, the usual distance is 110 pixels with no estimate.
With the estimate, it is 11 pixels. The test requires that the estimate brings the dye
3 times nearer or more for each motion.

The `touch_prediction` setting is the part of the estimate that the app
uses. With 0, the dye goes to the place that the frame took.

`fingers.fern` has these rules, and `trail.fern` has the path of a finger.

## Speed

The fluid draws at most 2 pixels across one dp, as the page does, and the
GPU makes that picture as large as the window. The controls draw at the
resolution of the window. The `max_pixel_ratio` setting changes the limit.

The app asks for the fastest mode of the display unless the battery saver
is on, and draws a frame at each
refresh: 60, 90 or 120 frames in a second. Each frame does one step of the
simulation, of the time of the frame. The work of the GPU for one second
is almost the same at each rate:

- A frame of 120 Hz does half of the pressure passes of a frame of 60 Hz.
- The app makes the bloom and the sun rays at most 60 times in a second.
- The background colour is a clear of the frame, not a pass.

When more than 15 frames in 100 are late for 2 seconds, the app takes one
more refresh for each frame: a lower rate with no late frame looks better
than a higher rate with late frames. After 10 seconds with no late frame,
the app tries the faster pace again.

After a late frame, Android can keep one frame more in its queue than it
needs. Each frame then shows one refresh later. The app measures the time
from a frame to the display. When that time is longer than the best that
the app measured, the app leaves one refresh with no frame. The queue then
has one frame less. `pace.fern` has these rules.

The loop of the app asks for the priority of a thread that draws for the
display. The details of the dialog tell whether the phone allowed it.

Each pass that writes each pixel of its target tells the GPU so. A phone
GPU draws in tiles, and it then does not load the old pixels of the target.

### The work of the GPU

The simulation counts the work of each pass: the pixels that it writes,
and the texels that it reads. `work_check.fern` runs the passes on Mesa's
OpenGL ES for a phone of 1080 by 2400 pixels. It compares one second of
the app with one second of the page, in millions of pixels and texels:

| Display | The app | The page |
|---|---|---|
| 60 Hz | 1831 | 1831 |
| 90 Hz | 2411 | 2510 |
| 120 Hz | 3123 | 3188 |

The page takes a step of 1/60 second for each 1/60 second. On a display of
120 Hz it thus shows each picture for 2 refreshes. The app shows a new
picture at each refresh, and it does less work than the page.

A frame that the app only draws again costs 2 passes. The display pass
writes the picture of the fluid, and a copy makes it as large as the
window. The copy is about one quarter of that work.

### What the app measured

The dialog shows the frame rate of the last second next to its close
button. Its Details, below the rows, show what the app measured in that
second:

- The frame rate, the rate of the display, and the longest time from one
  frame to the next.
- The time from a frame to the display, or that the phone does not tell
  it.
- Whether the phone gives each place of a finger at once, and how old a
  place is when the app reads it.
- The work of the GPU in a second, and the time from a refresh to the time
  that the GPU completed its frame.
- Whether the loop has the priority of a thread that draws.

A screenshot of the dialog thus tells what is slow on a phone. Each 5
seconds, the app writes the same lines to its log. `adb logcat -s fern`
shows them.

## Settings

Each value of the simulation has a default. A string extra of the Intent
that starts the app sets a value, which is useful for a test:

```sh
adb shell am start -n dev.fern.fluid/android.app.NativeActivity \
  --es dye_resolution 256 --es bloom false --es back_color 101020
```

A boolean takes `true`, `false`, `1`, `0`, `yes`, `no`, `on` or `off`. A
colour takes `rrggbb`, `rgb`, or `r,g,b` with each channel from 0 to 255. A
number outside its range takes the nearest limit. `dithering_resolution`
takes the nearest power of two. The app writes a value that it cannot read
to its log, and ignores it.

The app reads the settings one time, from the Intent of the first activity
of its loop that shows the fluid. While the wallpaper runs, the loop lives,
and a new activity does not read them again. These settings are not the
[settings of the wallpaper](#settings-of-the-wallpaper).

| Setting | Default | Range |
|---|---|---|
| `sim_resolution` | 128 | 16 to 512 |
| `dye_resolution` | 512 | 64 to 2048 |
| `capture_resolution` (for the saved picture) | 512 | 64 to 4096 |
| `density_dissipation` | 1 | 0 to 10 |
| `velocity_dissipation` | 0.2 | 0 to 10 |
| `pressure` | 0.8 | 0 to 1 |
| `pressure_iterations` | 20 | 1 to 60 |
| `dithering_resolution` | 64 | 8 to 512 |
| `curl` (vorticity) | 30 | 0 to 200 |
| `splat_radius` | 0.25 | 0.01 to 2 |
| `splat_force` | 6000 | 0 to 20000 |
| `shading` | `true` | boolean |
| `colorful` | `true` | boolean |
| `color_update_speed` | 10 | 0 to 100 |
| `paused` | `false` | boolean |
| `back_color` | `000` | colour |
| `bloom` | `true` | boolean |
| `bloom_iterations` | 8 | 1 to 12 |
| `bloom_resolution` | 256 | 32 to 1024 |
| `bloom_intensity` | 0.4 | 0 to 2 |
| `bloom_threshold` | 0.8 | 0 to 2 |
| `bloom_soft_knee` | 0.7 | 0 to 1 |
| `sunrays` | `true` | boolean |
| `sunrays_resolution` | 196 | 32 to 1024 |
| `sunrays_weight` | 0.5 | 0 to 2 |
| `max_pixel_ratio` | 2 | 0.5 to 4 |
| `touch_prediction` | 1 | 0 to 2 |

## What is not the same as the page

| The page | The app |
|---|---|
| Two backends, WebGPU and WebGL, and a `backend` setting | One backend, OpenGL ES 3 |
| A step of 1/60 second, and a frame with no step or with two steps on some displays | One step for each frame, of the time of the frame, so the fluid moves by the same amount in each frame at 60, 90 and 120 Hz |
| The dye at the last place of the finger that the page knows | The dye at the place of the finger at the time that the display shows the frame |
| The move of the finger since the last frame, which is not the same in each frame | The move of the finger in the time of one frame, from its path |
| One colour for each touch | One colour for each finger |
| A default `dye_resolution` of 1024, and 512 on a phone | A default of 512 |
| A slower advection shader for a GPU that does not filter float textures | No such shader: each OpenGL ES 3 GPU filters half-float textures |
| A text for a browser with no WebGPU and no WebGL | A text for a device with no OpenGL ES 3, or with no half-float texture that it can draw into |

## Files

| File | Contents |
|---|---|
| `app.fern` | The activities, the wallpaper service and the tile service: the window, the GPU context, the events and the system calls |
| `fluid.fern` | The behaviour: what a touch, a key and a frame do |
| `config.fern` | The values of the simulation and the reader of the settings |
| `clock.fern` | The time step of each frame |
| `fingers.fern` | The fingers on the fluid, the push of each one in a frame, and the place of its dye |
| `trail.fern` | The path of a finger, its place at one time, and the estimate of its place after the path |
| `pace.fern` | The refreshes of the display for one frame, and the times of the frames |
| `report.fern` | The text of what the app measured, for the dialog and the log |
| `color.fern` | The colours of the dye |
| `sim.fern` | The passes of the simulation and of the display |
| `shaders.fern` | The GLSL source of each pass |
| `gles.fern` | The OpenGL ES functions that the passes call |
| `overlay.fern` | The places and the pictures of the controls |
| `screen.fern` | The frame: the fluid and the controls over it |
| `device.fern` | The JNI calls: the animation setting and the pin. The priority of the loop |
| `paper.fern` | The rules of the wallpaper: the events of the engines, the place of the fluid on a surface, the frames, the touches and the colours. Its settings, their text in the file, and what the tile shows |
| `sheet.fern` | The settings screen of the wallpaper: the places of its rows, its picture, and what a tap does |
| `wall.fern` | The wallpaper on the phone: a canvas for each engine, one fluid, and the frames on each engine that a person can see |

`std/android/gl` makes the OpenGL ES context and draws the controls.
`sim.fern` draws the fluid with its own OpenGL ES calls on that context, and
`resume` of the canvas follows them. `std/android/wallpaper` gives the
events of the engines to the loop. Each engine has a canvas of `beside` on
the context of the app, and `show_on` of `sim.fern` draws the fluid on it.

## Tests

These tests run on the host:

- `TestAndroidFluidRules` runs `fluid_test.fern` on the host: the settings,
  the clock, and the rules of the touches, the keys, the dialog and kid
  mode.
- `TestAndroidFluidFingers` runs `fingers_test.fern` on the host: the
  estimate of the place of a finger, the lag, and the distance from the dye
  to a finger that moves.
- `TestAndroidFluidPace` runs `pace_test.fern` on the host: the pace of the
  frames at each display rate, the slower pace after late frames, and the
  queue of the frames.
- `TestAndroidFluidReport` runs `report_test.fern` on the host: the text
  of what the app measured.
- `TestAndroidFluidOverlay` runs `overlay_test.fern` on the host: the
  places of the controls and what TalkBack reads.
- `TestAndroidFluidPaper` runs `paper_test.fern` on the host: the rules of
  the wallpaper for the events of its engines, the pages of the home screen,
  the battery saver, the touches and the colours.

These tests of the settings of the wallpaper run on the host:

- `TestAndroidFluidPaper` also checks the text of the settings, the palette
  of the tile, the splats with no touch, and the battery saver that the
  settings ignore.
- `TestAndroidFluidSheet` runs `sheet_test.fern`: the places of the rows of
  the settings screen, its picture, what a tap does, and what TalkBack
  reads.

These tests run with Mesa's OpenGL ES on the host:

- `TestAndroidFluidGPU` runs `gpu_test.fern`: the simulation, the controls
  over it, and the settings screen of the wallpaper.
- `TestAndroidFluidGPUWork` runs `work_check.fern`: the work of the GPU in
  a second of the app and of the page.
- `TestAndroidFluidPaperGPU` runs `paper_gpu_test.fern`: one fluid on two
  canvases of one context, for each page of the home screen. It also checks
  a touch, a surface that went away and came back, and the battery saver.

These tests use the APK:

- `TestAndroidFluidApk` builds the APK and checks its entries. It checks
  the wallpaper service, the tile service and the settings activity in its
  manifest. It also checks the settings activity in the XML resource of the
  wallpaper, and the native methods that the library of each ABI exports.
- `emulator_check.py` drives the APK on an emulator in the Android lane of
  CI. It swipes with one finger and with two fingers, and prints the
  details that the app wrote to its log.
- `wallpaper_check.py` sets the wallpaper on that emulator with the
  wallpaper picker and UI Automator. It requires a fluid that moves on the
  preview and on the home screen, and two engines at one time.

`wallpaper_check.py` also does the checks below.
`test_wallpaper_check.py` checks its parts that need no device.

- It changes a setting in the settings activity, and requires that a new
  process of the app reads it.
- It adds the tile with `cmd statusbar`, clicks it, and requires the next
  palette and its dye on the home screen.
- It sets the wallpaper of `tests/android/wallpaper` in place of Fluid.
  Then the loop of the app must end after the `onDestroy` of the service.

With `FLUID_PNG` set to a directory, `overlay_test.fern`,
`sheet_test.fern`, `gpu_test.fern` and `paper_gpu_test.fern` write their
pictures there as PNG files.

## Credits

The simulation is from
[WebGL Fluid Simulation](https://github.com/PavelDoGreat/WebGL-Fluid-Simulation)
by Pavel Dobryakov, under the MIT license in [LICENSE](LICENSE). The GLSL
shaders of `shaders.fern` are his.
