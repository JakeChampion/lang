---
title: Testing
description: Run a std/android/ui app in a test on your computer — tap its buttons, type into its fields, read its screen, and save a screenshot — with no phone and no emulator.
sidebar:
  order: 3
---

An app is a `view` and an `update` with no Android code in them. So a
test can run the whole app on your computer. `std/android/ui/sim` is a
simulator: it gives the program a window, sends it touches and text,
and lets the test read the screen.

## A test

This program is a complete test of a counter. It runs with `fern -run`,
or as a native binary.

```fern
import "std/android/text";
import "std/android/ui";
import "std/android/ui/sim";
import "std/test";

struct Model { count: i32 }

enum Msg { Add }

function view(m: Model, s: ui.Screen): ui.El[Msg] {
  return ui.column([ui.text(m.count.to_string()), ui.button("Add one", Add)]).centered();
}

function update(own m: Model, msg: Msg): own Model {
  match (msg) {
    Add => {
      return Model { count: m.count + 1 };
    }
  }
}

function started(): sim.Sim[Model, Msg] {
  let program = ui.program(view, update);
  let no_fonts = text.from_faces([], []);
  return sim.start(Model { count: 0 }, program, no_fonts, 1080, 2400, 2.75);
}

function test_add(): test.TestOutcome {
  let s = sim.tap(sim.tap(started(), "Add one"), "Add one");
  return test.assert_eq(s.shell.app.count.to_string() + " " + sim.shows(s, "2").to_string(), "2 true");
}

function test_back_closes(): test.TestOutcome {
  return test.assert_eq(sim.finished(sim.back(started())), true);
}

function main(): i32 {
  let r = test.new("counter");
  r = r.it("two taps count to 2", test_add);
  r = r.it("the back key closes the app", test_back_closes);
  return r.finish();
}
```

`sim.start` takes the first state, the program, the fonts, the size of
the window in pixels, and the pixels of one dp. `sim.tap(s, "Add one")`
finds the text `Add one` on the screen and taps the middle of it, as a
person does. It also finds an element by what TalkBack reads for it. A
test taps what a person can see: an element that is off the screen, or
under a dialog, takes no tap.

Each function takes the simulator and returns the next one.

## What a test can do

| Function | What it does |
|---|---|
| `sim.tap(s, label)` | Taps the first element that shows or says `label` |
| `sim.tap_nth(s, label, n)` | Taps element number `n`, from 0, that shows or says `label` |
| `sim.tap_at(s, x, y)` | Taps a point |
| `sim.hold(s, label)`, `sim.hold_nth(s, label, n)` | A long press |
| `sim.send(s, msg)` | Gives `update` a message, with no touch |
| `sim.slide(s, label, part)` | Puts a finger on the slider that says `label`, at a part from 0 to 1 |
| `sim.drag(s, x0, y0, x1, y1, ms)` | Moves a finger, which scrolls a list |
| `sim.settle(s)` | Waits for a fling to end |
| `sim.type_in(s, field, text)` | Taps a field and types |
| `sim.enter(s)` | The action key of the keyboard |
| `sim.key(s, code)` | A key of a hardware keyboard, by its Android key code |
| `sim.back(s)` | The back key |
| `sim.after(s, ms)` | Lets time go by, with each tick of `with_tick` on the way |
| `sim.themed(s, dark)` | The dark theme or the light theme |
| `sim.scaled(s, font)` | The font size of the system: 1 is the default |
| `sim.kept(s, on)` | Keeps the loop alive after a Destroy, as `android.keep_alive` does |
| `sim.event(s, e)` | Any `android.Event` |
| `sim.jobs_done(s)` | Waits for each job of `with_jobs`, and gives its message to `update` |
| `sim.looped(s, on)` | Gives the device a looper that watches the jobs, as a phone has |
| `sim.job_ended(s)` | The event of the looper for a job that ended |
| `sim.relaunch(s, state)` | Android ends the process, and the app starts again from `state` with what the last Pause kept |

## What a test can read

| Function | What it gives |
|---|---|
| `s.shell.app` | The state of the app |
| `sim.texts(s)` | The texts on the screen, in order |
| `sim.shows(s, text)` | Whether the screen shows a text |
| `sim.says(s, label)` | Whether the screen shows a text, or an element says it, as a button of icons does |
| `sim.spoken(s)` | What TalkBack reads |
| `sim.keyboard(s)` | The text of the keyboard, or `None` while it does not show |
| `sim.finished(s)` | Whether the app closed |

## Screenshots

With no fonts, a test runs fast and its texts have no width. Give the
simulator real fonts to draw the screen as a phone does.
`sim.picture` draws it on a frame, and `testkit.save_png` writes a PNG
file:

```fern
let fr = sim.picture(s);
let ok = testkit.save_png(fr, "counter.png");
draw.release(fr);
```

`examples/android/counter/counter_test.fern` loads Roboto from files and
writes a screenshot in the light theme and in the dark theme.

## On a web page

`std/android/ui/web` runs the same program as a WebAssembly command, so a
web page can show the app on a canvas with no Android. The command reads
the fonts and the events of a person from stdin, one for each line. For
each `frame` line, it writes the pixels of the screen to stdout.

```fern target=wasm32-wasi
import "std/android/ui";
import "std/android/ui/web";

struct Model { count: i32 }

enum Msg { Add }

function view(m: Model, s: ui.Screen): ui.El[Msg] {
  return ui.column([ui.text(m.count.to_string()), ui.button("Add one", Add)]).centered();
}

function update(own m: Model, msg: Msg): own Model {
  match (msg) {
    Add => {
      return Model { count: m.count + 1 };
    }
  }
}

function main(): i32 {
  return web.run(Model { count: 0 }, ui.program(view, update));
}
```

```sh
fern -target wasm32-wasi -emit core-module -o counter.wasm web.fern
```

The command stays up until stdin ends. Where the browser can make a
WebAssembly module wait for a promise, the page starts the command one
time and writes each event when it occurs. In other browsers, the page
keeps the list of the events and runs the command again with the full
list after each new event. `web/app.html` in the repository does both,
and `examples/android/counter/web.fern` is the counter for it.

## On a phone

`fern -apk app.apk -apk-run app.fern` runs the app on the phone or the
emulator that `adb` sees, and shows its log. A line that the app writes
with `std/log` goes to logcat with the tag `fern`.
