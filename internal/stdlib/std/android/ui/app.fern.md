# Running a user interface on a device

This module runs a program of `std/android/ui` in a NativeActivity app.

## Model

`run` is the loop of the app. It takes the context that `launch.start` gave the loop thread, the first state, and the program. It returns the last state after Android destroys the activity.

`run_over` is `run` for an app that shows a picture of its own under the screen, such as the frame of a video. Before each frame on the GPU, the loop gives the painter to the function of the app. The function gives the painter back, with the drawer of the picture or None. The screen shows the picture where it draws nothing.

```fern
import "std/android";
import "std/android/launch";
import "std/android/ui";
import "std/android/ui/app";

pub function ANativeActivity_onCreate(activity: usize, saved: usize, saved_size: usize): () {
  unsafe {
    launch.start(activity, app_main_entry());
  }
}

@callback("app_main")
function app_main_entry(): usize;

function app_main(raw: usize): usize {
  let ctx = unsafe { android.app_from_raw(raw) };
  let last = app.run(ctx, Model { count: 0 }, ui.program(view, update));
  return 0 as usize;
}
```

`run` makes the `Device` of the phone for the shell of `std/android/ui`:

- The text draws in the sans-serif font of the system, in the weights 400, 500 and 700. The APK holds no font.
- The frames draw on the GPU with `std/android/ui/painter`. On a device with no OpenGL ES 2, they draw on the CPU.
- A frame draws at the vsync after a change, through `android.request_frame`.
- The items of each frame go to the accessibility service through `std/android/access`. So TalkBack reads the screen, and a double tap on an item is a tap on its element.
- The theme is dark when the system is in night mode.
- Text has the font size that the person set for the system.
- A text field types with the keyboard of the system, through `std/android/keyboard`.

## Contracts

Call `run` on the loop thread. This module imports `std/android/access` and `std/android/keyboard`, which declare Java classes. So `fern -apk` writes a `classes.dex` for the app, and a program for the host cannot import this module. The tests of an app on the host use `std/android/ui/sim`.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<device>>

<<loop>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module runs a program of std/android/ui in a NativeActivity app.
import "std/android";
import "std/android/access";
import "std/android/gl";
import "std/android/keyboard";
import "std/android/text";
import "std/android/ui";
import "std/android/ui/painter";
import "std/android/ui/scene";
```

### `device`

The font matcher of Android 10 and later knows the family `sans-serif`. Older versions have files with the name of the family, which is Roboto.

```fern
<<device>>=
function weights(): i32[] {
  [400, 500, 700]
}

// The weights of the faces for italic text.
function italic_weights(): i32[] {
  [400, 700]
}

// The sans-serif fonts of the system, with its fixed-width font when `fixed`
// is true.
function system_fonts(ctx: android.App, fixed: bool): text.Fonts {
  let fs = text.system_with_italics(ctx, "sans-serif", weights(), italic_weights());
  if fs.faces.len() == 0 {
    fs = text.system_with_italics(ctx, "Roboto", weights(), italic_weights());
  }
  if !fixed {
    return fs;
  }
  let mono = text.system(ctx, "monospace", [400, 700]);
  fs.with_fixed(mono.faces, mono.weights)
}

// `under` gives the picture that an app draws under its screen: the
// painter, and the drawer of the picture or None for no picture.
function present(own p: painter.Painter, window: android.Window, nodes: scene.Node[], background: i32, under: (own painter.Painter) => (painter.Painter, Option[(gl.Canvas) => ()])): painter.Painter {
  if !painter.attached(p) {
    return painter.present_cpu_new(p, window, nodes, background);
  }
  let passes = [scene.Pass { nodes: nodes, dy: 0, alpha: 1.0 }];
  let (q, picture) = under(p);
  if let Some(draw) = picture {
    return painter.present_over(q, passes, background, draw);
  }
  painter.present_new(q, passes, background)
}

// Shows the keyboard on `text`, for a field of one line or of more lines.
function show_keyboard(ctx: android.App, text: string, lines: bool): () {
  if lines {
    keyboard.show(ctx, text, android.INPUT_LINES, android.ACTION_DONE);
  } else {
    keyboard.show(ctx, text, android.INPUT_TEXT, android.ACTION_DONE);
  }
}

// The value `i` of `all`, or `other` when there is none.
function nth(all: f32[], i: i32, other: f64): f64 {
  if i < all.len() { all[i] as f64 } else { other }
}

// The tool with the number `n` of `android.TouchPointer`.
function tool_of(n: i32): ui.Tool {
  match n {
    2 => ui.Stylus,
    3 => ui.Mouse,
    4 => ui.Rubber,
    _ => ui.Skin,
  }
}

// The pointers of the Touch event of the step that runs, whose action is
// `action`. The pointer of an action 6 lifts, and each pointer lifts at an
// action 1 or 3.
function pointers(ctx: android.App, action: i32): ui.Pointer[] {
  let lifts = android.touch_index(ctx);
  let all = android.touch_pointers(ctx);
  let out: ui.Pointer[] = [];
  for k in 0..all.len() {
    let p = all[k];
    let at = p.samples[p.samples.len() - 1];
    let pressure = android.motion_axis(ctx, k, android.AXIS_PRESSURE);
    let tilt = android.motion_axis(ctx, k, android.AXIS_TILT);
    let turn = android.motion_axis(ctx, k, android.AXIS_ORIENTATION);
    let dots: ui.Dot[] = [];
    for i in 0..p.samples.len() {
      let s = p.samples[i];
      dots = dots.append(ui.Dot { ns: s.ns, x: s.x as f64, y: s.y as f64, pressure: nth(pressure, i, 1.0), tilt: nth(tilt, i, 0.0), turn: nth(turn, i, 0.0) });
    }
    out = out.append(ui.Pointer { id: p.id, x: at.x as i32, y: at.y as i32, down: action != 1 && action != 3 && !(action == 6 && k == lifts), tool: tool_of(p.tool), dots: dots });
  }
  out
}

// The device of the activity of the context `ctx`.
function device(ctx: android.App, under: (own painter.Painter) => (painter.Painter, Option[(gl.Canvas) => ()])): ui.Device {
  ui.Device {
    stays: (): bool => android.kept(ctx),
    size: (window: android.Window): (i32, i32) => {
      let w = unsafe { android.window_from_raw(window.raw()) };
      (w.width(), w.height())
    },
    density: (): f64 => android.density(ctx) as f64 / 160.0,
    dark: (): bool => android.night_mode(ctx),
    font_scale: (): f64 => android.font_scale(ctx),
    now: (): i64 => monotonic_ns(),
    request_frame: (): () => android.request_frame(ctx),
    finish: (): () => android.finish(ctx),
    attach: (p: painter.Painter, window: android.Window): painter.Painter => painter.attach(p, window),
    detach: (p: painter.Painter): painter.Painter => painter.detach(p),
    close: (p: painter.Painter): painter.Painter => painter.close(p),
    trim: (p: painter.Painter): painter.Painter => painter.trim(p),
    present: (own p: painter.Painter, window: android.Window, nodes: scene.Node[], background: i32): painter.Painter => present(p, window, nodes, background, under),
    publish: (items: android.AccessItem[]): () => access.publish(ctx, items),
    show_keyboard: (text: string, lines: bool): () => show_keyboard(ctx, text, lines),
    set_keyboard: (text: string, caret: i32): () => keyboard.set_text_at(ctx, text, caret),
    hide_keyboard: (): () => keyboard.hide(ctx),
    state_file: (): string => android.data_dir(ctx) + "/state.kv",
    fallbacks: text.system_fallbacks(ctx, "sans-serif"),
    rtl: (): bool => android.rtl_layout(ctx),
    pointers: (action: i32): ui.Pointer[] => pointers(ctx, action),
    watch: (fd: i32): bool => android.watch_as(fd, android.IDENT_JOBS),
    unwatch: (fd: i32): () => android.unwatch(fd),
  }
}
```

### `loop`

```fern
<<loop>>=
// Runs the program `p` from the state `state` until Android destroys the
// activity, and gives the last state.
pub function run[S, M](ctx: android.App, own state: S, p: ui.Program[S, M]): S {
  run_over(ctx, state, p, (own q: painter.Painter): (painter.Painter, Option[(gl.Canvas) => ()]) => (q, None))
}

// As `run`, with the picture `under` below the screen on each frame that
// the GPU draws.
pub function run_over[S, M](ctx: android.App, own state: S, p: ui.Program[S, M], under: (own painter.Painter) => (painter.Painter, Option[(gl.Canvas) => ()])): S {
  let dev = device(ctx, under);
  let first: ui.Shell[S, M] = ui.shell(ui.restored(state, p, dev), system_fonts(ctx, p.fixed), dev);
  let last = android.run(ctx, first, (own s: ui.Shell[S, M], e: android.Event): ui.Shell[S, M] => ui.step(s, p, e), (s: ui.Shell[S, M]): i32 => ui.wait(s, p));
  last.app
}
```
