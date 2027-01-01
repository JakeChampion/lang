# A simulator for user interfaces

This module runs a program of `std/android/ui` on the host with no phone, for the tests of an app.

## Model

A `Sim` holds the shell of a program and a `Device` that draws nothing. `start` gives the program a window and draws its first frame.

Each function then does what a person does. `tap` and `hold` find an element by the text that it shows, or by what an accessibility service reads for it. `drag` moves a finger, `hold_drag` moves a finger after a long press, and `type_in` types a text into a field. `enter` presses the action key of the keyboard, `key` presses a key of a hardware keyboard, and `back` presses the back key. `after` lets time go by, and `send` gives the program a message with no touch. `place_of` gives the place of an element, for a gesture that starts or ends there.

`finger_down`, `finger_to` and `finger_up` move one finger while the others stay, for an element that takes each finger. The test gives each finger a number. `pen` moves a pen through places with a pressure, and `fingers_lost` takes each finger away, as Android does for a gesture of the system.

After each event, the simulator draws a frame, as the display does at the next vsync. So the layout that the test reads is the layout that the person sees.

`themed` sets the dark theme, and `scaled` sets the font size of the system. `directed` sets a layout that is right to left. `resized` gives the window a new size, as when the screen turns. `kept` keeps the loop alive after a Destroy event, as `android.keep_alive` does, so a test can check what the program closes.

`texts` gives the texts that the screen shows, and `shows` tells whether it shows one text. `says` also finds an element by what an accessibility service reads for it, such as a button of icons. `finished` tells whether the program closed the app, and `keyboard` gives the text that the keyboard of the system shows. `spoken` gives what an accessibility service reads. `picture` draws the screen on a frame, which `testkit.save_png` writes as a PNG file.

The simulator keeps the clock. A touch, a frame and a wait each take the time that they take on a phone: a frame is 16 ms.

## Contracts

The device of the simulator writes what the program asks of it into `Notes`. `start` keeps the notes in files in a temporary directory, so two simulators do not share a directory. `start_with` takes other notes, for a host with no files. The size of the window is in pixels, and `d` is the pixels of one dp.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<device>>

<<events>>

<<gestures>>

<<reading>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module runs a program of std/android/ui on the host with no phone.
import "std/android";
import "std/android/draw";
import "std/android/fonts";
import "std/android/testkit";
import "std/android/text";
import "std/android/ui";
import "std/android/ui/painter";
import "std/android/ui/scene";
import "std/number_parse";
import "std/option";
import "std/result";
import "std/worker";
```

### `device`

```fern
<<device>>=
// Where a device keeps what the program asks of it. `add` adds a line to
// the text of a name, `put` replaces that text, and `get` reads it. `state`
// is the path of the file for the state of the program.
pub struct Notes { add: (string, string) => (), put: (string, string) => (), get: (string) => string, state: string }

// Notes in the files of the directory `dir`.
pub function files(dir: string): Notes {
  Notes {
    add: (name: string, line: string): () => { let ok = write_file(dir + "/" + name, testkit.read_text(dir + "/" + name) + line + "\n"); },
    put: (name: string, text: string): () => { let ok = write_file(dir + "/" + name, text); },
    get: (name: string): string => testkit.read_text(dir + "/" + name),
    state: dir + "/state.kv",
  }
}

// The program, its shell, the notes of the device, the size of the
// window, and the time in ms.
pub struct Sim[S, M] { p: ui.Program[S, M], shell: ui.Shell[S, M], notes: Notes, w: i32, h: i32, d: f64, dark: bool, font: f64, rtl: bool, now: i64 }

const FRAME_MS: i64 = 16i64;

function said(items: android.AccessItem[]): string {
  let out: string[] = [];
  for it in items {
    out = out.append(it.text);
  }
  out.join("\n")
}

// A device with a window of w by h pixels at the time `now` in ms.
function device(notes: Notes, w: i32, h: i32, d: f64, dark: bool, font: f64, rtl: bool, now: i64): ui.Device {
  ui.Device {
    stays: (): bool => notes.get("kept") == "true",
    size: (window: android.Window): (i32, i32) => (w, h),
    density: (): f64 => d,
    dark: (): bool => dark,
    font_scale: (): f64 => font,
    now: (): i64 => now * 1000000i64,
    request_frame: (): () => notes.put("frames", notes.get("frames") + "f"),
    finish: (): () => notes.add("calls", "finish"),
    attach: (p: painter.Painter, window: android.Window): painter.Painter => p,
    detach: (p: painter.Painter): painter.Painter => p,
    close: (p: painter.Painter): painter.Painter => p,
    trim: (p: painter.Painter): painter.Painter => {
      notes.put("trims", notes.get("trims") + "t");
      p
    },
    present: (own p: painter.Painter, window: android.Window, nodes: scene.Node[], background: i32): painter.Painter => p,
    publish: (items: android.AccessItem[]): () => {
      notes.put("spoken", said(items));
      notes.put("published", notes.get("published") + "p");
    },
    show_keyboard: (text: string, lines: bool): () => notes.add("calls", "keyboard " + text.replace("\n", "↵")),
    set_keyboard: (text: string, caret: i32): () => notes.add("calls", "keyboard " + text.replace("\n", "↵")),
    hide_keyboard: (): () => notes.add("calls", "no keyboard"),
    state_file: (): string => notes.state,
    fallbacks: (weight: i32, cp: i32): fonts.Found[] => [],
    rtl: (): bool => rtl,
    pointers: (action: i32): ui.Pointer[] => pointers(notes, "pointers"),
    watch: (fd: i32): bool => watched(notes, fd),
    unwatch: (fd: i32): () => notes.add("looper", "unwatch " + fd.to_string()),
  }
}

// The device has a looper when the note `looper` has text. It then takes
// each descriptor, and the note gets a line for each call.
function watched(notes: Notes, fd: i32): bool {
  if notes.get("looper").len() == 0 {
    return false;
  }
  notes.add("looper", "watch " + fd.to_string());
  true
}

// The tool with the name `w` in a note.
function tool_of(w: string): ui.Tool {
  match w {
    "stylus" => ui.Stylus,
    "rubber" => ui.Rubber,
    "mouse" => ui.Mouse,
    _ => ui.Skin,
  }
}

function tool_name(t: ui.Tool): string {
  match t {
    ui.Stylus => "stylus",
    ui.Rubber => "rubber",
    ui.Mouse => "mouse",
    ui.Skin => "skin",
  }
}

function dot_word(d: ui.Dot): string {
  [d.ns.to_string(), d.x.to_string(), d.y.to_string(), d.pressure.to_string(), d.tilt.to_string(), d.turn.to_string()].join(",")
}

function dot_of(w: string): ui.Dot {
  let v = w.split(",");
  let at = (k: i32): f64 => if k < v.len() { v[k].parse[f64]().unwrap_or(0.0) } else { 0.0 };
  ui.Dot { ns: v[0].parse[i64]().unwrap_or(0i64), x: at(1), y: at(2), pressure: at(3), tilt: at(4), turn: at(5) }
}

// The pointers of the note `name`: a line for each, with its id, its x,
// its y, 1 when it is on the screen, its tool, and its places. The note
// `pointers` has the pointers of the touch event that the simulator gives
// now, and the note `fingers` has the fingers that are down between two
// events.
function pointers(notes: Notes, name: string): ui.Pointer[] {
  let out: ui.Pointer[] = [];
  for line in notes.get(name).split("\n") {
    let w = line.split(" ");
    if w.len() >= 5 {
      let dots: ui.Dot[] = [];
      for k in 5..w.len() {
        dots = dots.append(dot_of(w[k]));
      }
      out = out.append(ui.Pointer { id: w[0].parse[i32]().unwrap_or(0), x: w[1].parse[i32]().unwrap_or(0), y: w[2].parse[i32]().unwrap_or(0), down: w[3] == "1", tool: tool_of(w[4]), dots: dots });
    }
  }
  out
}

function pointer_lines(ps: ui.Pointer[]): string {
  let out: string[] = [];
  for p in ps {
    let words = [p.id.to_string(), p.x.to_string(), p.y.to_string(), if p.down { "1" } else { "0" }, tool_name(p.tool)];
    for d in p.dots {
      words = words.append(dot_word(d));
    }
    out = out.append(words.join(" "));
  }
  out.join("\n")
}

// A simulator of the program `p` from the state `state`, on a window of
// w by h pixels with `d` pixels to the dp, in the light theme. It draws
// the first frame.
pub function start[S, M](own state: S, own p: ui.Program[S, M], fonts: text.Fonts, w: i32, h: i32, d: f64): Sim[S, M] {
  start_with(state, p, fonts, files(temp_dir("fern-ui-sim").unwrap_or(".")), w, h, d)
}

// As `start`, with a device that keeps what the program asks of it in
// `notes`.
pub function start_with[S, M](own state: S, own p: ui.Program[S, M], fonts: text.Fonts, notes: Notes, w: i32, h: i32, d: f64): Sim[S, M] {
  let dev = device(notes, w, h, d, false, 1.0, false, 0i64);
  let first = ui.restored(state, p, dev);
  let shell: ui.Shell[S, M] = ui.shell(first, fonts, dev);
  let s = Sim { p: p, shell: shell, notes: notes, w: w, h: h, d: d, dark: false, font: 1.0, rtl: false, now: 0i64 };
  event(event(s, android.Start), android.WindowCreated(unsafe { android.window_from_raw(1 as usize) }))
}

// The simulator after Android ended the process of the app and started
// it again from `state`. The program restores what the last Pause kept.
pub function relaunch[S, M](own s: Sim[S, M], own state: S): Sim[S, M] {
  start_with(state, s.p, s.shell.host.fonts, s.notes, s.w, s.h, s.d)
}

// The simulator with the text of the system at the scale `font`: 1 is the
// default font size.
pub function scaled[S, M](own s: Sim[S, M], font: f64): Sim[S, M] {
  event(Sim { p: s.p, shell: s.shell, notes: s.notes, w: s.w, h: s.h, d: s.d, dark: s.dark, font: font, rtl: s.rtl, now: s.now }, android.WindowResized(unsafe { android.window_from_raw(1 as usize) }))
}

// The simulator with a looper that watches the jobs, as the loop of a
// phone has, or with none. With a looper, a job that ends gets its poll
// from `job_ended` only. The note `looper` has a line for each descriptor
// that the looper gets or loses: `watch` or `unwatch`, and the descriptor.
pub function looped[S, M](own s: Sim[S, M], on: bool): Sim[S, M] {
  s.notes.put("looper", if on { "on\n" } else { "" });
  s
}

// Gives the shell the event of the looper for a job that ended, and draws
// a frame.
pub function job_ended[S, M](own s: Sim[S, M]): Sim[S, M] {
  event(s, android.Ready(android.IDENT_JOBS))
}

// The simulator with the loop kept alive after a Destroy, as
// `android.keep_alive` keeps it, or not.
pub function kept[S, M](own s: Sim[S, M], on: bool): Sim[S, M] {
  s.notes.put("kept", on.to_string());
  s
}

// The simulator with a layout that is right to left, or left to right, as
// a language of the person sets it.
pub function directed[S, M](own s: Sim[S, M], rtl: bool): Sim[S, M] {
  event(Sim { ...s, rtl: rtl }, android.WindowResized(unsafe { android.window_from_raw(1 as usize) }))
}

// The simulator with a window of w by h pixels, as after the screen turned.
pub function resized[S, M](own s: Sim[S, M], w: i32, h: i32): Sim[S, M] {
  event(Sim { ...s, w: w, h: h }, android.WindowResized(unsafe { android.window_from_raw(1 as usize) }))
}

// The simulator in the dark theme, or in the light theme, after a change
// of the configuration that keeps the activity and its window.
pub function reconfigured[S, M](own s: Sim[S, M], dark: bool): Sim[S, M] {
  event(Sim { ...s, dark: dark }, android.Posted(android.CONFIGURATION, 0 as usize))
}

// The simulator in the dark theme, or in the light theme.
pub function themed[S, M](own s: Sim[S, M], dark: bool): Sim[S, M] {
  event(Sim { ...s, dark: dark }, android.WindowResized(unsafe { android.window_from_raw(1 as usize) }))
}
```

### `events`

`themed`, `scaled` and `directed` send a new size of the window, because the shell reads the theme, the font size and the direction when the window changes. `reconfigured` changes the theme as Android does for an activity that it keeps: with `Posted(CONFIGURATION, 0)` and no new window.

```fern
<<events>>=
// The shell with the device of the time of the simulator.
function at_now[S, M](own s: Sim[S, M]): Sim[S, M] {
  let dev = device(s.notes, s.w, s.h, s.d, s.dark, s.font, s.rtl, s.now);
  Sim { p: s.p, shell: ui.Shell { app: s.shell.app, host: ui.Host { ...s.shell.host, dev: dev }, said: s.shell.said, jobs: s.shell.jobs }, notes: s.notes, w: s.w, h: s.h, d: s.d, dark: s.dark, font: s.font, rtl: s.rtl, now: s.now }
}

function stepped[S, M](own s: Sim[S, M], e: android.Event): Sim[S, M] {
  let t = at_now(s);
  Sim { p: t.p, shell: ui.step(t.shell, t.p, e), notes: t.notes, w: t.w, h: t.h, d: t.d, dark: t.dark, font: t.font, rtl: t.rtl, now: t.now }
}

// Draws a frame at the time of the simulator.
pub function frame[S, M](own s: Sim[S, M]): Sim[S, M] {
  let ns = s.now * 1000000i64;
  stepped(s, android.Vsync(ns))
}

function told[S, M](own s: Sim[S, M], m: M): Sim[S, M] {
  let t = at_now(s);
  Sim { p: t.p, shell: ui.send(t.shell, t.p, m), notes: t.notes, w: t.w, h: t.h, d: t.d, dark: t.dark, font: t.font, rtl: t.rtl, now: t.now }
}

// Gives `update` the message `m`, and draws a frame.
pub function send[S, M](own s: Sim[S, M], m: M): Sim[S, M] {
  frame(told(s, m))
}

// The simulator after each job of the shell ended: it waits for each
// worker, `update` gets each result, and a frame draws. A job can end in
// the step of a frame, after that frame drew, so the frame comes also when
// no job runs.
pub function jobs_done[S, M: worker.Send](own s: Sim[S, M]): Sim[S, M] {
  frame(joined(s))
}

function joined[S, M: worker.Send](own s: Sim[S, M]): Sim[S, M] {
  Sim { p: s.p, shell: ui.joined_jobs(s.shell, s.p), notes: s.notes, w: s.w, h: s.h, d: s.d, dark: s.dark, font: s.font, rtl: s.rtl, now: s.now }
}

// Gives the program the event `e`, and draws a frame.
pub function event[S, M](own s: Sim[S, M], e: android.Event): Sim[S, M] {
  frame(stepped(s, e))
}

function later[S, M](own s: Sim[S, M], ms: i64): Sim[S, M] {
  Sim { p: s.p, shell: s.shell, notes: s.notes, w: s.w, h: s.h, d: s.d, dark: s.dark, font: s.font, rtl: s.rtl, now: s.now + ms }
}

// Lets `ms` milliseconds go by. The program gets each tick that it waits
// for in that time, and a frame after each one.
pub function after[S, M](own s: Sim[S, M], ms: i64): Sim[S, M] {
  let t = s;
  let left = ms;
  let turns = 0;
  while turns < 10000 {
    let wait = ui.wait(at_now_view(t), t.p) as i64;
    if wait < 0i64 || wait > left {
      break;
    }
    t = event(later(t, wait.max(1i64)), android.Tick);
    left -= wait.max(1i64);
    turns += 1;
  }
  frame(later(t, left.max(0i64)))
}

// The shell of `s` with the device of its time, to read only.
function at_now_view[S, M](s: Sim[S, M]): ui.Shell[S, M] {
  ui.Shell { app: s.shell.app, host: ui.Host { ...s.shell.host, dev: device(s.notes, s.w, s.h, s.d, s.dark, s.font, s.rtl, s.now) }, said: s.shell.said, jobs: s.shell.jobs }
}

// The milliseconds to the next tick that the program or its jobs wait for,
// or -1 for none.
pub function wait[S, M](s: Sim[S, M]): i32 {
  ui.wait(at_now_view(s), s.p)
}

// Draws frames until no list flings, for at most 10 seconds.
pub function settle[S, M](own s: Sim[S, M]): Sim[S, M] {
  let t = s;
  let turns = 0;
  while t.shell.host.input.flinging() && turns < 625 {
    t = frame(later(t, FRAME_MS));
    turns += 1;
  }
  t
}
```

### `gestures`

```fern
<<gestures>>=
// The finger of each gesture that names no finger.
const FINGER: i32 = 0;

// The simulator after the touch event with the action `action` and the
// pointers `ps`. The fingers that stay down are in the note `fingers`.
function touched[S, M](own s: Sim[S, M], action: i32, ps: ui.Pointer[]): Sim[S, M] {
  if ps.len() == 0 {
    return s;
  }
  let stay: ui.Pointer[] = [];
  for p in ps {
    if p.down {
      stay = stay.append(p);
    }
  }
  s.notes.put("pointers", pointer_lines(ps));
  s.notes.put("fingers", pointer_lines(stay));
  let t = event(s, android.Touch(action, ps[0].x as f32, ps[0].y as f32));
  t.notes.put("pointers", "");
  t
}

// The fingers that are down with the pointer `q`, on the screen or not, and
// the number of the other fingers.
function fingers_with[S, M](s: Sim[S, M], q: ui.Pointer): (ui.Pointer[], i32) {
  let out: ui.Pointer[] = [];
  let found = false;
  for p in pointers(s.notes, "fingers") {
    if p.id == q.id {
      found = true;
      out = out.append(q);
    } else {
      out = out.append(p);
    }
  }
  if found {
    return (out, out.len() - 1);
  }
  (out.append(q), out.len())
}

// The pointer `id` of a finger at x and y.
function skin[S, M](s: Sim[S, M], id: i32, x: i32, y: i32, down: bool): ui.Pointer {
  ui.Pointer { id: id, x: x, y: y, down: down, tool: ui.Skin, dots: [ui.Dot { ...ui.dot(x as f64, y as f64), ns: s.now }] }
}

// The finger `id` goes down at x and y, while each other finger stays
// where it is.
pub function finger_down[S, M](own s: Sim[S, M], id: i32, x: i32, y: i32): Sim[S, M] {
  let (ps, others) = fingers_with(s, skin(s, id, x, y, true));
  touched(s, if others == 0 { 0 } else { 5 }, ps)
}

// The finger `id` moves to x and y, while each other finger stays.
pub function finger_to[S, M](own s: Sim[S, M], id: i32, x: i32, y: i32): Sim[S, M] {
  let (ps, _) = fingers_with(s, skin(s, id, x, y, true));
  touched(s, 2, ps)
}

// The finger `id` lifts where it is, while each other finger stays.
pub function finger_up[S, M](own s: Sim[S, M], id: i32): Sim[S, M] {
  for p in pointers(s.notes, "fingers") {
    if p.id == id {
      let (ps, others) = fingers_with(s, ui.Pointer { ...p, down: false });
      return touched(s, if others == 0 { 1 } else { 6 }, ps);
    }
  }
  s
}

// The pen `tool` with the number `id` goes through `dots` in one event, with
// their places in pixels of the window. It goes down at the first event, and
// `finger_up` lifts it.
pub function pen[S, M](own s: Sim[S, M], id: i32, tool: ui.Tool, dots: ui.Dot[]): Sim[S, M] {
  if dots.len() == 0 {
    return s;
  }
  let at = dots[dots.len() - 1];
  let known = pointers(s.notes, "fingers").any((p: ui.Pointer): bool => p.id == id);
  let (ps, others) = fingers_with(s, ui.Pointer { id: id, x: at.x as i32, y: at.y as i32, down: true, tool: tool, dots: dots });
  touched(s, if known { 2 } else if others == 0 { 0 } else { 5 }, ps)
}

// Android takes each finger away, as it does for a gesture of the system.
pub function fingers_lost[S, M](own s: Sim[S, M]): Sim[S, M] {
  let gone: ui.Pointer[] = [];
  for p in pointers(s.notes, "fingers") {
    gone = gone.append(ui.Pointer { ...p, down: false });
  }
  touched(s, 3, gone)
}

// A finger goes down at x and y, and lifts 50 ms later.
pub function tap_at[S, M](own s: Sim[S, M], x: i32, y: i32): Sim[S, M] {
  finger_up(later(finger_down(s, FINGER, x, y), 50i64), FINGER)
}

// The node shows the text `label`, or an accessibility service reads
// `label` for it.
function labelled(n: scene.Node, label: string): bool {
  if n.say == label {
    return true;
  }
  match n.paint {
    scene.Label(t, _, _, _, _) => {
      return t == label;
    },
    _ => {
      return false;
    }
  }
}

// The middle of the part that shows of the node `n`, or None when no part
// of it shows. A text that no font can draw has no size, and it shows
// while its place is in the rows of its list.
function middle(n: scene.Node): Option[(i32, i32)] {
  let y0 = n.y.max(n.clip0);
  let y1 = (n.y + n.h).min(n.clip1);
  let empty = n.h == 0 && n.y >= n.clip0 && n.y < n.clip1;
  if y1 <= y0 && !empty {
    return None;
  }
  Some((n.x + n.w / 2, (y0 + y1) / 2))
}

// Where a person puts a finger for `label`: the middle of the element
// number `nth`, from 0, that shows or says `label`.
pub function place_of[S, M](s: Sim[S, M], label: string, nth: i32): Option[(i32, i32)] {
  let seen = 0;
  for n in ui.on_screen(s.shell.host.lay.nodes, s.shell.host.screen) {
    if labelled(n, label) {
      if let Some(at) = middle(n) {
        if seen == nth {
          return Some(at);
        }
        seen += 1;
      }
    }
  }
  None
}

// A tap on the first element that shows or says `label`. Nothing happens
// when the screen shows no such element.
pub function tap[S, M](own s: Sim[S, M], label: string): Sim[S, M] {
  tap_nth(s, label, 0)
}

// A tap on the element number `nth`, from 0, that shows or says `label`.
pub function tap_nth[S, M](own s: Sim[S, M], label: string, nth: i32): Sim[S, M] {
  let Some((x, y)) = place_of(s, label, nth) else {
    return s;
  };
  tap_at(s, x, y)
}

// A finger stays for 600 ms on the first element that shows or says
// `label`, then lifts.
pub function hold[S, M](own s: Sim[S, M], label: string): Sim[S, M] {
  hold_nth(s, label, 0)
}

// A finger stays for 600 ms on the element number `nth`, from 0, that
// shows or says `label`, then lifts.
pub function hold_nth[S, M](own s: Sim[S, M], label: string, nth: i32): Sim[S, M] {
  let Some((x, y)) = place_of(s, label, nth) else {
    return s;
  };
  finger_up(after(finger_down(s, FINGER, x, y), 600i64), FINGER)
}

// A finger goes down on the first slider that says `label`, at `part` of
// its width from 0 to 1, and lifts.
pub function slide[S, M](own s: Sim[S, M], label: string, part: f64): Sim[S, M] {
  let at: Option[(i32, i32)] = None;
  for n in ui.on_screen(s.shell.host.lay.nodes, s.shell.host.screen) {
    if at.is_none() && n.tap.name == ui.SLIDER_ACTION && n.say == label {
      if let Some((_, y)) = middle(n) {
        at = Some((ui.slide_x(n, part, s.d), y));
      }
    }
  }
  let Some((x, y)) = at else {
    return s;
  };
  tap_at(s, x, y)
}

// A finger goes down at x0 and y0, moves to x1 and y1 in `ms`
// milliseconds, and lifts there. A frame draws each 16 ms.
pub function drag[S, M](own s: Sim[S, M], x0: i32, y0: i32, x1: i32, y1: i32, ms: i64): Sim[S, M] {
  finger_up(moved_to(finger_down(s, FINGER, x0, y0), (x0, y0), (x1, y1), ms), FINGER)
}

// A finger stays for 600 ms at x0 and y0, so a long press lifts the row of
// a list that moves its rows. Then the finger moves to x1 and y1 in `ms`
// milliseconds, stays there for `stay` milliseconds, and lifts. A frame
// draws each 16 ms.
pub function hold_drag[S, M](own s: Sim[S, M], x0: i32, y0: i32, x1: i32, y1: i32, ms: i64, stay: i64): Sim[S, M] {
  let held = after(finger_down(s, FINGER, x0, y0), 600i64);
  let t = moved_to(held, (x0, y0), (x1, y1), ms);
  for i in 0..(stay / FRAME_MS) as i32 {
    t = frame(later(t, FRAME_MS));
  }
  finger_up(t, FINGER)
}

// The finger that is down at `from` moves to `to` in `ms` milliseconds,
// with one move for each frame.
function moved_to[S, M](own s: Sim[S, M], from: (i32, i32), to: (i32, i32), ms: i64): Sim[S, M] {
  let (x0, y0) = from;
  let (x1, y1) = to;
  let t = s;
  let steps = (ms / FRAME_MS).max(1i64) as i32;
  for i in 1..steps + 1 {
    let x = x0 + (x1 - x0) * i / steps;
    let y = y0 + (y1 - y0) * i / steps;
    t = finger_to(later(t, FRAME_MS), FINGER, x, y);
  }
  t
}

// A tap on the field `name`, then the keyboard of the system gives it the
// text `text`.
pub function type_in[S, M](own s: Sim[S, M], name: string, text: string): Sim[S, M] {
  for n in ui.on_screen(s.shell.host.lay.nodes, s.shell.host.screen) {
    if n.tap.name == ui.FIELD_ACTION + name {
      if let Some((x, y)) = middle(n) {
        return event(tap_at(s, x, y), android.Text(text));
      }
    }
  }
  s
}

// The action key of the keyboard goes down.
pub function enter[S, M](own s: Sim[S, M]): Sim[S, M] {
  event(s, android.TextAction(android.ACTION_DONE))
}

// The key with the Android key code `code` goes down and up: 66 is the
// enter key, 67 is the delete key, and 21 and 22 are the left and the right
// arrow.
pub function key[S, M](own s: Sim[S, M], code: i32): Sim[S, M] {
  event(event(s, android.Key(code, 0)), android.Key(code, 1))
}

// The back key goes down and up.
pub function back[S, M](own s: Sim[S, M]): Sim[S, M] {
  event(event(s, android.Key(4, 0)), android.Key(4, 1))
}
```

### `reading`

```fern
<<reading>>=
// The texts that the screen shows, in the order that they draw. A text
// outside the rows of its list does not show.
pub function texts[S, M](s: Sim[S, M]): string[] {
  let out: string[] = [];
  for n in ui.on_screen(s.shell.host.lay.nodes, s.shell.host.screen) {
    match n.paint {
      scene.Label(t, _, _, _, _) => {
        if n.y + n.h > n.clip0 && n.y < n.clip1 {
          out = out.append(t);
        }
      },
      _ => {}
    }
  }
  out
}

// The screen shows the text `t`.
pub function shows[S, M](s: Sim[S, M], t: string): bool {
  texts(s).contains(t)
}

// The screen shows the text `label`, or an element says it, as a button
// of icons does for an accessibility service.
pub function says[S, M](s: Sim[S, M], label: string): bool {
  place_of(s, label, 0).is_some()
}

// The number of frames that the program asked the device for.
pub function frames_asked[S, M](s: Sim[S, M]): i32 {
  s.notes.get("frames").len()
}

// The number of times that the program gave the screen to the
// accessibility service.
pub function published[S, M](s: Sim[S, M]): i32 {
  s.notes.get("published").len()
}

// The number of times that the shell freed the images of its painter.
pub function trimmed[S, M](s: Sim[S, M]): i32 {
  s.notes.get("trims").len()
}

// The program closed the app.
pub function finished[S, M](s: Sim[S, M]): bool {
  s.notes.get("calls").contains("finish")
}

// The text that the keyboard of the system shows, or None while the
// keyboard does not show.
pub function keyboard[S, M](s: Sim[S, M]): Option[string] {
  let last = "no keyboard";
  for line in s.notes.get("calls").split("\n") {
    if line == "no keyboard" || line.starts_with("keyboard ") {
      last = line.to_owned();
    }
  }
  if last == "no keyboard" {
    return None;
  }
  Some(last.drop(9).to_owned())
}

// What an accessibility service reads on the screen, one item for each
// line.
pub function spoken[S, M](s: Sim[S, M]): string[] {
  let out: string[] = [];
  for line in s.notes.get("spoken").split("\n") {
    out = out.append(line.to_owned());
  }
  out
}

// The screen on a frame, as the CPU draws it. Release the frame with
// draw.release.
pub function picture[S, M](s: Sim[S, M]): draw.Frame {
  let host = s.shell.host;
  let fr = draw.offscreen(s.w, s.h);
  fr.fill(0, 0, s.w, s.h, host.screen.theme.background);
  let c = scene.render(fr, host.fonts, text.new_cache(), ui.on_screen(ui.shown(host.input, host.lay, host.screen.theme.pressed), host.screen));
  fr
}
```
