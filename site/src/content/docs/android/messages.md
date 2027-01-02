---
title: State and messages
description: How a std/android/ui app declares its messages as its own type, and how taps, text, timers, animation frames, the back key and Android events give them to update.
sidebar:
  order: 2
---

`update` is the one place where the state of the app changes. It gets a
message, and it returns the next state. This page shows how to declare
the messages, and what gives them to `update`.

## Your own message type

The messages are an enum that you declare. Each variant is one thing
that can occur:

```fern
enum Msg {
  Add,
  Open(i32),
  Named(string),
  Saved,
}
```

A variant can hold values. `Open(i32)` holds the number of a row, and
`Named(string)` holds the text of a field.

`view` returns `ui.El[Msg]`: a tree whose elements give messages of the
type `Msg`. The compiler finds the type from the result type of `view`,
so the elements do not write it:

```fern
function view(m: Model, s: ui.Screen): ui.El[Msg] {
  ui.column([ui.text(m.title), ui.button("Add", Add)])
}
```

`update` is a `match` on the message:

```fern
function update(own m: Model, msg: Msg): own Model {
  match msg {
    Add => {
      return Model { ...m, count: m.count + 1 };
    },
    Open(row) => {
      return Model { ...m, open: row };
    },
    Named(text) => {
      return Model { ...m, name: text };
    },
    Saved => {
      return saved(m);
    }
  }
}
```

The compiler checks that the `match` handles each variant. When you add
a message, the compiler shows you each `match` that does not handle it.

A function that makes a part of the screen has the same result type:

```fern
function row(item: Item, i: i32): ui.El[Msg] {
  ui.row([ui.text(item.title)]).on_tap(Open(i))
}
```

When a variant has the name of a variant of another enum in scope,
write the enum before it: `Msg.Tick`.

## What gives a message

| What occurs | How you give it a message |
|---|---|
| A tap on an element | `.on_tap(msg)`, or the message of `ui.button` |
| A finger on a slider | The function of `ui.slider`, or `.on_slide(slide)` |
| Each finger on an element | `.on_fingers(name, fingers)` |
| Android takes the fingers of an element away | `.on_lost(message)` |
| A long press on an element | `.on_long(msg)` |
| The text of a field changed | `.on_edit((text: string): Msg => Named(text))` |
| The action key of the keyboard, on a field | `.on_submit(msg)` |
| A time went by | `.with_tick(wait, msg)` on the program |
| A frame of the display | `.with_frames(animating, frame)` on the program |
| The back key | `.with_back(back)` on the program |
| Each other event of Android | `.with_system(system)` on the program |

An element or a program with no message for something gives nothing to
`update` when it occurs.

## Effects

`update` does nothing to the phone: it returns the next state only. An app
that plays a sound, reads a file or sends a request puts what it wants in
the state. `with_effects` takes a function that does it. The module calls
that function after each message, with the state, and the function
returns the state. The parameter and the result are `own`: the function
takes the state and gives the next one back:

```fern
enum Want { Load(string), Stop }

struct Model { wants: Want[], ... }

function effects(own m: Model): own Model {
  for want in m.wants {
    // Do it on the phone.
  }
  Model { ...m, wants: [] }
}

ui.program(view, update).with_effects(effects)
```

A test does not give the program that function, or gives one that does
nothing on a phone. Then the test reads `wants` from the state, and the
whole of `update` runs on your computer.
[`examples/android/tune`](https://github.com/JakeChampion/lang/tree/main/examples/android/tune)
is a music player that works this way.

## Jobs

An effect runs on the loop, so the screen waits while it runs. A request
to a server, the decode of a big file or a search of a library belongs in
a job. `with_jobs` takes a function that gets the new state and the
message after each message. It gives the workers that the message starts,
with `worker.spawn`. The result of a worker is a message to `update`, when
the worker ends.

```fern
import "std/worker";

enum Msg { Refresh, Loaded(string) }

ui.program(view, update).with_jobs((m: Model, msg: Msg): own worker.Worker[Msg][] => {
  match msg {
    Refresh => {
      let url = m.url;
      return [worker.spawn((): Msg => Loaded(fetch_text(url)))];
    },
    _ => {
      return [];
    }
  }
})
```

A worker gets a copy of what its closure captures, so it cannot change the
state. The message type must be able to cross to a worker: scalars,
strings, and records, enums and arrays of them. The loop sleeps while a job runs, and the
end of the job wakes it. In a test, `sim.jobs_done(s)` waits for each
job and gives its message to `update`.

## Timers

`with_tick` takes a function that gives the milliseconds to the next
tick, from the state, and the message of the tick. Return -1 for no
tick. A stopwatch that draws ten times a second while it runs:

```fern
ui.program(view, update).with_tick((m: Model): i32 => {
  if (m.running) {
    return 100;
  }
  return -1;
}, Ticked)
```

A phone that waits uses no power. Return -1 when nothing on the screen
changes.

## Animation

`with_frames` takes a function that tells whether the app animates, and
a function that makes a message from the time of a frame in
nanoseconds. While the first one returns true, `update` gets a message
for each frame of the display:

```fern
ui.program(view, update).with_frames((m: Model): bool => m.moving, (ns: i64): Msg => Frame(ns))
```

`std/android/motion` has the curves of Android animations:

```fern
Frame(ns) => {
  let part = ((ns - m.started) as f64 / 300.0e6).min(1.0);
  return Model { ...m, shown: motion.ease(part), moving: part < 1.0 };
},
```

## The back key

The back key closes the app. When the app has more than one screen, it
must go back one screen. `with_back` takes a function that gives the
message of the back key, or `None` to let the back key close the app.
The back gesture gives the same message as the back key:

```fern
ui.program(view, update).with_back((m: Model): Option[Msg] => {
  if (m.screen == HOME) {
    return None;
  }
  return Some(WentBack);
})
```

## More than one screen

Keep the screen in the state, and choose the tree in `view`:

```fern
function view(m: Model, s: ui.Screen): ui.El[Msg] {
  if m.screen == DETAIL {
    return detail(m);
  }
  home(m)
}
```

## Android events

`with_system` takes a function that makes a message from an event that
the module does not use itself: `android.Start`, `android.Resume`,
`android.Pause`, `android.Stop`, `android.Destroy`, and
`android.Posted` for the messages of other modules. Return `None` for
an event that you do not use. To save the state to a file when the app
goes to the background:

```fern
ui.program(view, update).with_system((e: android.Event): Option[Msg] => {
  match e {
    android.Pause => {
      return Some(Paused);
    },
    _ => {
      return None;
    }
  }
})
```

## Play on with no window, and close

A music player plays on when the person closes its window. Call
`android.keep_alive(ctx, true)` while it plays. Then a Destroy of the
activity does not end the loop. The app gets the events of its media
session and of its service with no window.

`with_close` takes the state at the Destroy that ends the loop, and
gives back its closed state. Give back the sound, the session and the
locks there. It runs inside the loop, while Android lets the app call
Java. A Destroy that `keep_alive` keeps the loop through does not close
the state. After `app.run` returns, do not call Java: the loop thread
has no JNIEnv then.

```fern
ui.program(view, update).with_close((own m: Model): own Model => released(m))
```

## Keep the state when Android ends the app

Android can end the process of an app that is not on the screen, to
free memory. When the person comes back, the app starts again from its
first state. `with_state` keeps a part of the state through that.

At each Pause, the shell gives the state to `save`, which puts values
in a `kv.Store`. The shell writes the store to `state.kv` in the files
directory of the app, when it changed. When the app starts, `restore`
gets the first state and that store. At the first start the store is
empty, so give each value a default.

```fern
import "std/kv";

ui.program(view, update).with_state(
  (m: Model, k: kv.Store): kv.Store => k.set_int("count", m.count as i64),
  (own m: Model, k: kv.Store): own Model => Model { ...m, count: k.int("count", 0i64) as i32 })
```

`std/kv` also keeps settings in a file of their own. `kv.open(path)`
reads the file, `set`, `set_int` and `set_flag` change the store, and
`save` writes the file. A save writes a temporary file, flushes it to
the disk, and renames it. So after a crash the file has the old values
or the new values.

## Notifications

`std/android/notify` shows notifications in the status bar. Make a
channel for each kind of notification, and post on it. A post with the
ID of a notification that shows changes that notification.

```fern
import "std/android/notify";

notify.channel(ctx, notify.Channel { id: "downloads", name: "Downloads", importance: notify.Low });
let n = notify.note(1, "downloads", "Album", "Downloading");
let shown = notify.post(ctx, notify.Note { ...n, progress: 40, ongoing: true });
```

From Android 13 the app needs the permission `POST_NOTIFICATIONS`.
Declare it with `-apk-permission POST_NOTIFICATIONS`. `notify.ask(ctx)`
shows the dialog of the permission, and `notify.allowed(ctx)` tells
whether the app can show notifications. `post` gives false when it
cannot.

## Sensors

`std/android/sensors` reads the accelerometer, the gyroscope, the light
sensor and the other sensors of the phone. `start` turns sensors on, and
the loop then gives the event `android.Ready(android.IDENT_SENSORS)` when
values wait. `sensors.event` reads them.

```fern
import "std/android/sensors";

let on = sensors.start(ctx, [sensors.Accelerometer], 20000);

// For each event of the loop:
for r in sensors.event(s, e) {
  // r.values holds x, y and z in m/s².
}
```

Give each event of the loop to `sensors.event`, because the looper gives
the event again while values wait. Stop the sensors at each Pause with
`sensors.stop`, because a sensor that stays on uses power.

## Location

`std/android/location` gives the place of the phone. The app declares a
@jni class that implements `android.location.LocationListener`, and each
method of it calls the function of the module with the same purpose.
Below API level 30 Android calls each of the four methods, so declare
each one.

```fern
import "std/android/location";
import "std/jni";

@jni("dev.example.Where implements android.location.LocationListener", "void onLocationChanged(android.location.Location)")
pub function where_changed(env: jni.Env, thiz: jni.Object, loc: jni.Object): () {
  location.changed(env, thiz, loc);
}

// onProviderEnabled calls location.enabled, onProviderDisabled calls
// location.disabled, and onStatusChanged has an empty body.

let on = location.start(ctx, "dev.example.Where", true, 1000i64);

// For each event of the loop:
if let Some(location.Moved(f)) = location.event(e) {
  // f.latitude and f.longitude are in degrees.
}
```

A precise request needs the permission `ACCESS_FINE_LOCATION`, and other
requests need `ACCESS_COARSE_LOCATION`. `location.ask(ctx, precise)`
shows the dialog. `location.last(ctx, precise)` gives the last fix that
the phone knows, at once. Stop the fixes with `location.stop` before
Destroy.

`std/android/geocoder` gives the place of an address. The service of the
phone answers, which is that of Google on most phones. It needs no key and
no permission, but it needs the internet.

```fern
import "std/android/geocoder";

// The number of the question, or None with no such service.
let asked = geocoder.find(ctx, "10 Downing Street, London", 5, None);

// For each event of the loop:
if let Some(answer) = geocoder.event(e) {
  // answer.id is the number of the question. answer.addresses has the
  // places, the best one first.
}
```

`find` gives None below API level 33. An error is an answer with no
address. `geocoder.around(latitude, longitude, degrees)` gives the area
for an address with no town.

## Speech

`std/android/speech` gives the words that a person speaks, through the
`SpeechRecognizer` of Android. The module declares its own @jni class, so
the app declares none. `speech.new` gives `None` on a device with no
recognition service.

```fern
import "std/android/speech";

let Some(r) = speech.new(ctx) else {
  // The device has no recognition service.
};
let sent = speech.start(ctx, r, "en-US");

// For each event of the loop:
match speech.event(e) {
  Some(speech.Words(text)) => {
    // The person said `text`.
  },
  Some(speech.Failed(why)) => {
    // `why` is a speech.Fault, such as speech.NoMatch.
  },
  _ => {}
}
```

`Ready` comes when the recognizer listens, and `Partial` has the words
while the person speaks. An empty language tag is the language of the
device. `speech.stop` tells the recognizer to listen no more and gives the words, and
`speech.cancel` gives no event.

The app needs the permission `RECORD_AUDIO`. `speech.ask(ctx)` shows the
dialog. Give each event of the loop to `speech.event` one time. Call
`speech.close` before Destroy.

## Speech output

`std/android/voice` reads a text aloud, through the `TextToSpeech` of
Android. The module declares its own @jni classes, so the app declares
none, and it needs no permission.

```fern
import "std/android/voice";

let Some(v) = voice.new(ctx) else {
  return;
};

// In the loop of the app:
match voice.event(e) {
  Some(voice.Ready) => {
    let sent = voice.say(ctx, v, "The answer is 42.");
  },
  Some(voice.Done) => {
    // The engine spoke all the text.
  },
  Some(voice.Failed(why)) => {
    // `why` is a voice.Fault, such as voice.Service.
  },
  _ => {}
}
```

`Ready` comes one time after `voice.new`, when the engine can speak. A
`say` speaks in the language of the device, in the place of the text of
an earlier `say`. It sends a long text in pieces, because the engine
takes 4000 characters at most in one call. `voice.stop` tells the engine
to speak no more, and gives no event.

Give each event of the loop to `voice.event` one time. Call `voice.close`
before Destroy.

## Camera

`std/android/camera` gives the frames of a camera of the phone. `start`
opens a camera, and the loop then gives the event
`android.Ready(android.IDENT_CAMERA)` when a frame waits.
`camera.event` gives the newest frame.

```fern
import "std/android/camera";

let on = camera.start(ctx, camera.Back, 640, 480);

// For each event of the loop:
if let Some(f) = camera.event(c, e) {
  // f.y has the luma, and f.rgba() gives a draw.Image.
}
```

`camera.sizes(camera.Back)` gives the sizes that the camera can give.
The app needs the permission `CAMERA`, and `camera.ask(ctx)` shows its
dialog. Stop the camera at each Pause with `camera.stop`, because an open
camera uses power and other apps cannot use it.

## Languages

`android.languages(ctx)` gives the languages of the person, the first
one the best. `std/i18n` chooses the texts of the app from them. Keep
the texts of each language in a store of `std/kv`, for example in an
asset of the APK.

```fern
import "std/i18n";

let lang = i18n.lookup(["en", "de"], android.languages(ctx), "en");
let texts = i18n.strings(lang, german, english);

texts.text("title");
texts.format("hello", [name]);
texts.plural("files", count);
```

A text that the language does not have comes from the base language.
`plural` takes the key `files.one`, `files.few` or another form of the
count, as the plural rules of the language give it.

Other modules of `std/android` reach more of the phone: `audio`,
`player`, `video`, `service`, `image`, `fonts` and `p2p`. The standard
library reference lists them.
