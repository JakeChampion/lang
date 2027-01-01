---
title: Android apps in Fern
description: Write an Android app in Fern only — a state, a view and an update — and build a signed APK with one command and no Android SDK.
sidebar:
  order: 0
  label: Your first app
---

An Android app in Fern has no Java code and no XML. You write the state of
the app, a function that makes the screen from the state, and a function
that changes the state. `fern -apk` writes the signed APK. It needs no
Android SDK, no Gradle and no JDK.

`std/android/ui` does the work between your functions and the phone:

- It lays out the screen, in dp and sp.
- It draws on the GPU, with the font of the system.
- It finds what a touch is on, scrolls lists, and shows the keyboard.
- It follows the dark theme of the system.
- It gives the screen to TalkBack.

## A counter

This is a whole app. Save it as `app.fern`.

```fern
import "std/android";
import "std/android/launch";
import "std/android/ui";
import "std/android/ui/app";

struct Model { count: i32 }

enum Msg { Add, Reset }

function view(m: Model, s: ui.Screen): ui.El[Msg] {
  ui.column(
    [
      ui.text(m.count.to_string()).sized(96.0).weighted(700),
      ui.row([ui.outlined_button("Reset", Reset), ui.button("Add one", Add)]).spaced(12.0),
    ],
  ).spaced(16.0).centered()
}

function update(own m: Model, msg: Msg): own Model {
  match msg {
    Add => {
      return Model { count: m.count + 1 };
    },
    Reset => {
      return Model { count: 0 };
    }
  }
}

pub function ANativeActivity_onCreate(activity: usize, saved: usize, saved_size: usize): () {
  unsafe {
    launch.start(activity, app_main_entry());
  }
}

@callback("app_main")
function app_main_entry(): usize;

function app_main(raw: usize): usize {
  let ctx = unsafe { android.app_from_raw(raw) };
  let program = ui.program(view, update);
  let last = app.run(ctx, Model { count: 0 }, program);
  0 as usize
}
```

The counter of `examples/android/counter` runs here, in your browser. It
is the same `view` and `update`, compiled to WebAssembly. Tap its buttons.

<iframe src="/playground/app.html?app=counter" title="The counter app" loading="lazy" style="width: 100%; max-width: 400px; height: 760px; border: 0;"></iframe>

The app has four parts:

- **`Model`** is the state. Here it is one number.
- **`Msg`** lists what can occur. Here a person can add one, or reset
  the count.
- **`view`** makes the screen from the state. It returns a tree of
  elements: a column with a text and a row of two buttons. Each button
  has the message that a tap on it gives. `view` does not draw, and it
  has no positions in pixels.
- **`update`** takes the state and a message, and returns the next state.

The messages are your own type, so the compiler checks them. A button
with a message that does not exist does not compile. When you add a
message to `Msg`, the `match` in `update` does not compile until it
handles the new message.

After each message, the module calls `view` again and draws the new
screen. Your code never changes the screen directly.

The last three declarations start the app. Android calls
`ANativeActivity_onCreate`, and `app.run` runs the program until Android
closes the activity. They are the same in each app.

## Build it and run it

```bash
fern -apk counter.apk app.fern
adb install counter.apk
```

`fern -apk` builds the app for arm64 phones and for x86-64 emulators,
and signs the APK. The first build makes a signing key next to the APK,
in `counter.key.pem`. Keep that file: Android installs an update only
when the same key signs it.

While you work on the app, one command builds it, installs it, starts
it, and shows its log:

```bash
fern -apk counter.apk -apk-run app.fern
```

## Settings of the app

A `fern.toml` next to `app.fern` gives the name of the app and what it
needs from Android:

```toml
[package]
name = "counter"
lib = "app.fern"

[android]
package = "dev.example.counter"
label = "Counter"
icon = "icon.png"
min_sdk = 26
version_code = 3
version_name = "1.2"
permissions = ["INTERNET"]
```

Google Play takes a new release of an app only when its `version_code`
is larger than that of the last release. `version_name` is the version
that the app shows to people.

Google Play takes an Android App Bundle, not an APK. When OUT ends in
`.aab`, `fern -apk` writes a bundle with the same settings:

```sh
fern -apk counter.aab app.fern
```

Upload the bundle to Google Play. Sign each release with the same key,
`counter.key.pem` next to the bundle, or the file that `-apk-key` gives.
Google Play keeps that key as the upload key of the app.

The app targets Android 16 (API level 36), as Google Play asks for each
new app and each update. So from Android 15 the window goes under the
status bar, the navigation bar and the keyboard. `std/android/ui` keeps
the content out from under them.

## Where to go next

| Page | What it covers |
|---|---|
| [Screens](./screens/) | Elements, sizes, colors, buttons, lists that scroll, text fields, pictures, and your own drawing |
| [State and messages](./messages/) | Messages with values, timers, animation, the back key, and the events of Android |
| [Testing](./testing/) | Tests that tap buttons and type text on your computer, with no phone |

The `todo` app also runs in your browser. Tap its field, type, and press
Enter.

<iframe src="/playground/app.html?app=todo" title="The todo app" loading="lazy" style="width: 100%; max-width: 400px; height: 760px; border: 0;"></iframe>

`press` makes an image file smaller. Open an image, change the format and
the quality, and save the result. The image does not leave your browser.

<iframe src="/playground/app.html?app=press" title="The Press app" loading="lazy" style="width: 100%; max-width: 400px; height: 760px; border: 0;"></iframe>

`tune` is a music player. It makes three short tunes for a device with no
music. Tap one to play it.

<iframe src="/playground/app.html?app=tune" title="The Tune app" loading="lazy" style="width: 100%; max-width: 400px; height: 760px; border: 0;"></iframe>

Complete apps are in
[`examples/android`](https://github.com/JakeChampion/lang/tree/main/examples/android):
`counter` is this page, `todo` has a text field and a list, and `tune` is
a music player that decodes and plays its files in Fern.
