# Running a user interface on a web page

This module runs a program of `std/android/ui` as a WASI command, for a web page that shows the screen on a canvas.

## Model

`run` reads what a person did from stdin. It gives each event to the program on the simulator of `std/android/ui/sim`. Then it writes the last frame to stdout. The command keeps no state. So the page keeps the list of the events. After each new event, the page runs the command again with the full list.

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

A frame draws after each event, as on the simulator.

stdout gets the pixels of the last frame, row by row: red, green, blue and alpha for each pixel. Each alpha is 255.

stderr gets one line for each thing that the program asks of the device:

| Line | Meaning |
| --- | --- |
| `calls finish` | The program closed the app. |
| `calls keyboard T` | The keyboard shows, with the text T. A line break in T shows as `↵`. |
| `calls no keyboard` | The keyboard does not show. |
| `spoken A⇥B⇥C` | What an accessibility service reads on the screen, with a tab between two items. This line comes after each frame. |

## Contracts

A line that `run` does not know has no effect. With no `window` line, the window is 720 by 1280 pixels with 2 pixels to the dp. A weight with no `font` line takes the first font that there is, and with no font the texts do not draw. The device has no files, so a program does not get back the state that it kept.

## Module assembly

```fern
<<*>>=
<<module introduction>>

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
```

### `device`

```fern
<<device>>=
// The window and the font files of the first lines of stdin, and the
// number of those lines.
struct Device { w: i32, h: i32, d: f64, files: u8[][], lines: i32 }

const WEIGHTS: i32[] = [400, 500, 700];

function device(lines: string[]): Device {
  let dev = Device { w: 720, h: 1280, d: 2.0, files: [[], [], []], lines: 0 };
  for line in lines {
    let args = line.split(" ");
    if (args.len() == 4 && args[0] == "window") {
      dev = Device { ...dev, w: int(args[1]), h: int(args[2]), d: f64.parse_f64(args[3]).unwrap_or(2.0) };
    } else if (args.len() == 3 && args[0] == "font") {
      for i in 0..WEIGHTS.len() {
        if (WEIGHTS[i] == int(args[1])) {
          dev = Device { ...dev, files: dev.files.with(i, base64.decode(args[2]).unwrap_or([])) };
        }
      }
    } else {
      break;
    }
    dev = Device { ...dev, lines: dev.lines + 1 };
  }
  return dev;
}

// The fonts of the files: the file `i` is for the weight `i` of WEIGHTS.
function loaded(files: u8[][]): text.Fonts {
  let found: Option[fonts.Found][] = [];
  for i in 0..files.len() {
    if (files[i].len() == 0) {
      found = found.append(None);
    } else {
      found = found.append(Some(fonts.Found { path: i.to_string(), index: 0, weight: WEIGHTS[i], axes: [] }));
    }
  }
  return text.load(found, WEIGHTS, (path: string): u8[] => files[int(path)]);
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
// writes the pixels of the last frame to stdout. It gives the exit code
// of the command: 1 when stdout cannot be written.
pub function run[S, M](own state: S, own p: ui.Program[S, M]): i32 {
  let lines = io.read_all_stdin().unwrap_or("").split("\n");
  let dev = device(lines);
  let s = sim.start_with(state, p, loaded(dev.files), notes(), dev.w, dev.h, dev.d);
  for i in dev.lines..lines.len() {
    s = applied(s, lines[i]);
  }
  let fr = sim.picture(s);
  let ok = stdout().write_bytes(fr.bytes()[:]).is_ok();
  draw.release(fr);
  if (ok) {
    return 0;
  }
  return 1;
}
```
