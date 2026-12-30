# Paper for Android

Paper is a minimal home screen. It shows the date, the time and the
weather. It also shows a music button and your home apps, as lines of
text over an illustrated wallpaper. The app is in Fern only. It is a NativeActivity app, and
`fern -apk` writes its APK with no Android SDK.

## What it does

| Gesture | Result |
| --- | --- |
| Swipe up, left or right | Opens the app list, with the search field ready. Paper is in the list too. |
| Tap or drag a letter at either edge of the app list | Goes to the apps that start with that letter. |
| Type | Filters the list. When one app matches, it opens. |
| Enter | Opens the first match, or searches the web when no app matches. |
| Swipe down | Opens the notification shade. |
| Long-press the wallpaper | Opens the settings: the home apps, the weather, the music button, the notification filter, the hidden apps, the background, the rotation and the force stop of the other apps. |
| Long-press an app | Add to home, move, rename, hide, block for a while, pause before opening, app info, uninstall. |
| Tap the time or the date | Opens the clock app or the calendar. |
| Tap the weather | Asks for the location, or gets the weather again. |
| Tap the round button | Opens the music app. Long-press it to choose the app. |

- The home screen holds any number of apps. The list scrolls when it is
  longer than the space under the ridge.
- "Rename" gives an app a name of your choice, such as "Email" or "Web
  browser". A search finds an app by your name and by its own name.
- To exclude hidden apps from search results, turn off **Search hidden apps** in Paper settings.
- **Weather: off** takes the weather off the home screen. Paper then sends
  no weather request and does not ask for the location.
- **Music button: off** takes the round button off the home screen.
- Paper keeps the screen upright, so Android shows no rotate button in the
  navigation bar when the phone turns. **Rotate with the phone: on** lets
  the screen turn again.
- "Pause before opening" shows a calm screen for 5 seconds before the app
  opens.
- "Block for a while" closes an app for 15 minutes, 1 hour, 4 hours or the
  rest of the day.
- Paper uses a near-black background and light text in both Android themes.
  The wallpaper uses the same background color for the sky and dims the landscape.

Paper also does these things:

- The notification filter takes notifications out of the shade, except
  from the apps that you allow. The home screen shows how many it holds.
  Calls, alarms, navigation and media always come through.
- The weather comes from Open-Meteo, which needs no key. Paper asks only
  for the approximate location.
- The home key goes back to the home screen, with Android's home-screen
  transitions.
- While another app shows, Paper draws nothing and asks for no vsync. It
  wakes one time each hour, or when an event comes.

## Force stop other apps

**Force stop other apps** in the settings stops each app but Paper. Android
has no call that lets an app stop another app. Thus Paper has an
accessibility service, which opens the App info page of each app and
presses **Force stop** and **OK** there. A run takes about one second for
each app, and ends on the home screen. A touch on Paper ends a run.

To turn the service on, tap the row one time. Paper opens the accessibility
settings of Android, where you select Paper. On Android 13 and later,
Android refuses this for an app that did not come from an app store. Open
the App info page of Paper, open the menu at the top, and select **Allow
restricted settings**. Then turn the service on.

Paper does not stop these apps:

- an app that Android has as stopped already
- the apps in **Apps to keep running**
- the phone app, the SMS app, the keyboard and the settings app

A stopped app gets no alarm and no message until you open it again. Put
your messaging apps in **Apps to keep running**.

The service asks for no accessibility events. It reads a window only
during a run, and only a window of the settings app.

## The background

**Background** in the settings selects the picture of Paper or the
wallpaper of the system. The picture of Paper is the default.

With **Background: system wallpaper**, the home screen shows the wallpaper
that you set in Android. It can be a still picture or a live wallpaper. A
shade of 60% black keeps the text readable. A live wallpaper gets your
touches on the home screen.

The settings then have a **Choose a wallpaper** row, which opens the
wallpaper picker of Android. The app list and the other screens keep the
near-black background.

## Where the code is

| file | what it does |
| --- | --- |
| `paper.fern` | The rules: the names and the search, the settings file, the blocks, the notification filter, the weather reply and the text of the clock. Every function is pure. |
| `face.fern` | The text: Roboto in five weights, which `std/truetype` draws at the size of each piece of text. `std/android/fonts` finds the files on the device, so the APK holds no font. |
| `ui.fern` | The look of each screen, with the sizes of Android views in dp and sp. `nodes` lays out a screen as nodes of `std/android/ui/scene`. What Paper draws itself, such as the wallpaper and the weather, is a custom paint of a node. |
| `control.fern` | The behaviour on each event: the touches, the keys, the timers and the files. Each input and output goes through a `Device`. |
| `app.fern` | The NativeActivity, the `Device` of the phone through JNI, and the four Java classes of the app: the activity, a task that sets the system bars, the notification listener, and the accessibility service. |
| `paper_test.fern`, `ui_test.fern`, `control_test.fern` | The tests of the rules, of each screen and of the behaviour, on the host. |
| `gpu_test.fern` | The test of the screens on the GPU painter of `std/android/ui/painter` against the CPU drawing, with OpenGL ES 2 on the host. |
| `emulator_check.py` | Runs the APK on an emulator. |
| `assets/` | The wallpaper, which `std/jpeg` decodes on a worker. The first frame shows the paper until the worker ends. |
| `testfonts/` | The Roboto fonts of the tests on the host, with their licence. The APK does not hold them. |

## Build

```sh
make build
./bin/fern -apk paper.apk examples/android/paper/app.fern
adb install -r paper.apk
```

Then open Settings > Apps > Default apps > Home app, and select Paper.

The `[android]` table of `fern.toml` gives the settings of the APK. `home = true` makes the activity a home screen, with the wallpaper of the system behind its window. `translucent` of `std/android` lets that wallpaper show through the window while the settings ask for it. `assets` puts the wallpaper and the fonts in the APK, where `android.asset` reads them.

## Tests

`internal/testing/e2e/android_paper_test.go` runs four checks:

- `TestAndroidPaperModel` runs `paper_test.fern`.
- `TestAndroidPaperUI` runs `ui_test.fern`. With `PAPER_UI_PNG` set to a
  directory, the test writes each screen there as a PNG file.
- `TestAndroidPaperControl` runs `control_test.fern`.
- `TestAndroidPaperApk` builds the APK and checks its entries, its
  manifest and the exports of each library.

The Android CI lane runs `emulator_check.py`. It makes Paper the home app
and opens the app list. Then it searches for Paper and opens it. It sets the
background to the wallpaper of the system. Then it requires a window with an
alpha and no picture of Paper on the home screen.

It turns the accessibility service on and runs "Force stop other apps".
Then it requires that Android has the notification test app as stopped. It
requires no crash in logcat.

The wallpaper art is by @codex_401. Roboto is under the SIL Open Font
License, in `testfonts/OFL.txt`.
