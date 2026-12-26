# Running a user interface on a web page

This module runs a program of `std/android/ui` as a WASI command, for a web page that shows the screen on a canvas.

## Model

`run` reads what a person did from stdin, one line at a time. It gives each event to the program on the simulator of `std/android/ui/sim`. For each `frame` line, it writes the screen to stdout. The command ends when stdin ends.

A page can use the command in two ways. A page that can make the command wait for stdin starts the command one time, and writes each event when it occurs. A page that cannot do this keeps the list of the events. After each new event, it runs the command again with the full list and one `frame` line.

```fern
import "std/android/ui/web";
import "./counter";

function main(): i32 {
  return web.run(counter.Model { count: 0 }, counter.program());
}
```

The first lines of stdin give the device:

| Line | Device |
| --- | --- |
| `window W H D` | The window is W by H pixels, with D pixels to the dp. |
| `font W B` | The font for the weight W is the font file B, in base64. The weights are 400, 500 and 700. |

Each line after them is one event:

| Line | Event |
| --- | --- |
| `dark 1`, `dark 0` | The system changes to the dark theme, or to the light theme. |
| `touch A X Y` | A finger goes down (A is 0), lifts (1) or moves (2) at X and Y, in pixels. |
| `key C` | The key with the Android key code C goes down and up. |
| `text T` | The keyboard gives the field the text T. |
| `enter` | The action key of the keyboard goes down. |
| `back` | The back key goes down and up. |
| `after MS` | MS milliseconds go by. |
| `frame` | Not an event: `run` writes the screen to stdout. |

`run_with` takes a function for the lines of one program. The function gives the message of a line, or None for a line that it does not know. `run_with` gives the function each line that is not in the table.

A frame draws after each event, as on the simulator.

For each `frame` line, stdout gets the pixels of the screen, row by row: red, green, blue and alpha for each pixel. Each alpha is 255. The pixels of a window of W by H are W × H × 4 bytes.

stderr gets one line for each thing that the program asks of the device:

| Line | Meaning |
| --- | --- |
| `calls finish` | The program closed the app. |
| `calls keyboard T` | The keyboard shows, with the text T. A line break in T shows as `↵`. |
| `calls no keyboard` | The keyboard does not show. |
| `spoken A⇥B⇥C` | What an accessibility service reads on the screen, with a tab between two items. This line comes after each frame. |
| `waits MS` | The program waits MS milliseconds for its next tick. This line comes for each `frame` line while the program waits for a tick. |

A program can write its own lines to stderr with `eprint`, for a page that knows them.

## Contracts

A line that `run` does not know has no effect. With no `window` line, the window is 720 by 1280 pixels with 2 pixels to the dp. A weight with no `font` line takes the first font that there is, and with no font the texts do not draw. The device has no files, so a program does not get back the state that it kept.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<lines>>

<<device>>

<<events>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module runs a program of std/android/ui as a WASI command, for a web
// page that shows the screen on a canvas.
import "std/android";
import "std/android/draw";
import "std/android/fonts";
import "std/android/text";
import "std/android/ui";
import "std/android/ui/sim";
import "std/base64";
import "std/f64";
import "std/i32";
import "std/i64";
import "std/io";
import "std/option";
import "std/result";
import "std/utf8";
```

### `lines`

```fern
<<lines>>=
// The lines of stdin. `held` has the bytes that came after the last line.
struct Lines { r: Reader, held: u8[] }

const CHUNK: i32 = 65536;

// The next line with no line break, or None at the end of stdin.
function next(own l: Lines): (Option[string], Lines) {
  let from = 0;
  while (true) {
    for i in from..l.held.len() {
      if (l.held[i] == 10u8) {
        let line = utf8.from_bytes(joined(l.held, 0, i, [])).unwrap_or("");
        return (Some(line), Lines { r: l.r, held: joined(l.held, i + 1, l.held.len(), []) });
      }
    }
    from = l.held.len();
    let chunk = l.r.read_chunk_bytes(CHUNK).unwrap_or([]);
    if (chunk.len() == 0) {
      if (from == 0) {
        return (None, l);
      }
      return (Some(utf8.from_bytes(l.held).unwrap_or("")), Lines { r: l.r, held: [] });
    }
    l = Lines { r: l.r, held: joined(l.held, 0, from, chunk) };
  }
}

// The bytes of `a` from `from` to `to`, then the bytes of `b`.
function joined(a: u8[], from: i32, to: i32, b: u8[]): u8[] {
  let out = buf_new(to - from + b.len());
  buf_push_bytes_range(out, a, from, to);
  buf_push_bytes_range(out, b, 0, b.len());
  let bytes = buf_take_bytes(out);
  buf_free(out);
  return bytes;
}
```

### `device`

```fern
<<device>>=
// The window and the font files that the first lines of stdin give.
struct Device { w: i32, h: i32, d: f64, files: u8[][] }

const WEIGHTS: i32[] = [400, 500, 700];

// The device after the line, or None when the line does not give a part of
// the device.
function with_line(dev: Device, line: string): Option[Device] {
  let args = line.split(" ");
  if (args.len() == 4 && args[0] == "window") {
    return Some(Device { ...dev, w: int(args[1]), h: int(args[2]), d: f64.parse_f64(args[3]).unwrap_or(2.0) });
  }
  if (args.len() == 3 && args[0] == "font") {
    for i in 0..WEIGHTS.len() {
      if (WEIGHTS[i] == int(args[1])) {
        return Some(Device { ...dev, files: dev.files.with(i, base64.decode(args[2]).unwrap_or([])) });
      }
    }
    return Some(dev);
  }
  return None;
}

// The weights of the faces for italic text.
const ITALIC_WEIGHTS: i32[] = [400, 700];

// The fonts of the files: the file `i` is for the weight `i` of WEIGHTS.
// The faces for italic text are the regular and the bold files with a
// slant.
function loaded(files: u8[][]): text.Fonts {
  let found: Option[fonts.Found][] = [];
  let italics: Option[(fonts.Found, boolean)][] = [];
  for i in 0..files.len() {
    let file: Option[fonts.Found] = None;
    if (files[i].len() > 0) {
      file = Some(fonts.Found { path: i.to_string(), index: 0, weight: WEIGHTS[i], axes: [] });
    }
    found = found.append(file);
    if (i < WEIGHTS.len() && ITALIC_WEIGHTS.contains(WEIGHTS[i])) {
      italics = italics.append(file.map((f: fonts.Found): (fonts.Found, boolean) => (f, false)));
    }
  }
  return text.load_with_italics(found, WEIGHTS, italics, ITALIC_WEIGHTS, (path: string): u8[] => files[int(path)]);
}

function int(s: string): i32 {
  return i32.parse_i32(s).unwrap_or(0);
}
```

### `events`

```fern
<<events>>=
// Notes that go to stderr, one line for each. The page cannot give a note
// back, so `get` gives "".
function notes(): sim.Notes {
  return sim.Notes {
    add: (name: string, line: string): void => eprint(name + " " + line),
    put: (name: string, text: string): void => eprint(name + " " + text.replace("\n", "\t")),
    get: (name: string): string => "",
    state: "",
  };
}

// The first words of the lines that `applied` knows.
const EVENTS: string[] = ["touch", "dark", "key", "text", "enter", "back", "after"];

// The simulator after the event of `line`.
function applied[S, M](own s: sim.Sim[S, M], line: string): sim.Sim[S, M] {
  let (name, rest) = line.split_once(" ").unwrap_or((line, ""));
  let args = rest.split(" ");
  if (name == "touch" && args.len() == 3) {
    return sim.event(s, android.Touch(int(args[0]), int(args[1]) as f32, int(args[2]) as f32));
  }
  if (name == "dark") {
    return sim.themed(s, rest == "1");
  }
  if (name == "key") {
    return sim.key(s, int(rest));
  }
  if (name == "text") {
    return sim.event(s, android.Text(rest));
  }
  if (name == "enter") {
    return sim.enter(s);
  }
  if (name == "back") {
    return sim.back(s);
  }
  if (name == "after") {
    return sim.after(s, i64.parse_i64(rest).unwrap_or(0i64));
  }
  return s;
}

// Runs the program `p` from the state `state` on the events of stdin, and
// writes the pixels of the screen to stdout for each `frame` line. It gives
// the exit code of the command: 1 when stdout cannot be written.
pub function run[S, M](own state: S, own p: ui.Program[S, M]): i32 {
  return run_with(state, p, (line: string): Option[M] => None);
}

// As `run`. `told` gives the message of a line that is not an event of
// `run`, or None.
pub function run_with[S, M](own state: S, own p: ui.Program[S, M], told: (string) => Option[M]): i32 {
  let dev = Device { w: 720, h: 1280, d: 2.0, files: [[], [], []] };
  let (line, lines) = next(Lines { r: stdin(), held: [] });
  while (true) {
    let Some(text) = line else {
      break;
    };
    let Some(more) = with_line(dev, text) else {
      break;
    };
    dev = more;
    let (after, rest) = next(lines);
    line = after;
    lines = rest;
  }
  let s = sim.start_with(state, p, loaded(dev.files), notes(), dev.w, dev.h, dev.d);
  while (true) {
    let Some(text) = line else {
      break;
    };
    if (text == "frame") {
      let fr = sim.picture(s);
      let ok = stdout().write_bytes(fr.bytes()[:]).is_ok();
      draw.release(fr);
      if (!ok) {
        return 1;
      }
      let wait = sim.wait(s);
      if (wait >= 0) {
        eprint("waits " + wait.to_string());
      }
    } else if (EVENTS.contains(text.split_once(" ").unwrap_or((text, "")).0)) {
      s = applied(s, text);
    } else if let Some(m) = told(text) {
      s = sim.send(s, m);
    }
    let (after, rest) = next(lines);
    line = after;
    lines = rest;
  }
  return 0;
}
```
