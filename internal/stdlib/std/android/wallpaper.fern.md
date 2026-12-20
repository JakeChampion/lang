# Android live wallpapers

This module gives the engines of a live wallpaper to the loop of an app of `std/android`. An engine has a surface that does not come from NativeActivity, and `std/android/gl` draws on it as on a window.

## Model

The app declares two @jni classes. The first one extends `android.service.wallpaper.WallpaperService`. Its native `onCreateEngine` calls `engine`, and its native `onDestroy` calls `service_destroyed`. `fern -apk` declares that service with the permission and the intent filter of a wallpaper.

The second class extends `android.service.wallpaper.WallpaperService$Engine`, which is an inner class. So its head gives the outer service to the constructor:

```
dev.example.Engine(outer android.service.wallpaper.WallpaperService) extends android.service.wallpaper.WallpaperService$Engine implements android.os.Handler$Callback
```

Each native method of the engine class calls the function of this module for it:

| Java method | Function |
|---|---|
| `void onCreate(android.view.SurfaceHolder)` | `created` |
| `void onSurfaceCreated(android.view.SurfaceHolder)` | `surface_created` |
| `void onSurfaceChanged(android.view.SurfaceHolder, int, int, int)` | `surface_changed` |
| `void onSurfaceDestroyed(android.view.SurfaceHolder)` | `surface_destroyed` |
| `void onVisibilityChanged(boolean)` | `visibility` |
| `void onOffsetsChanged(float, float, float, float, int, int)` | `offsets` |
| `void onTouchEvent(android.view.MotionEvent)` | `touched` |
| `void onDestroy()` | `engine_destroyed` |
| `android.app.WallpaperColors onComputeColors()` | `colors` |
| `boolean handleMessage(android.os.Message)` | `message` |

Android binds the service while no activity of the app runs. So `engine` starts the loop of the app with no activity, or holds the live loop. The process has one loop, and each engine sends its events to that loop. `service_destroyed` lets the loop go.

More than one engine can live at one time. The wallpaper picker shows a preview with its own engine while the home screen has another. Each engine has a slot from 0 to 7, and each event names its `Engine`. A ninth engine gets no slot. It is an engine that draws nothing, and the loop gets no event for it.

An engine gets the touches of the home screen only after `touchable` asks for them. Call it in the native `onCreate`, after `created`. `Touched` has the action and the pointers of a touch as `Touch` of `std/android` has them. Each pointer has one place, with the time of the event: an engine does not get the places that Android collected between two events.

`event` gives the event of this module in an event of the loop. `SurfaceCreated` gives the surface of the engine as an `android.Window`. Give that window to `attach` of `std/android/gl`. One canvas can draw each engine in turn: attach it to the window of an engine, draw, present, and attach it to the next window.

`Engines` keeps what the events tell about each engine: whether it is a preview, whether it is visible, its window, its size and its offsets. `after` gives the engines after an event. `drawable` gives the engines that the app draws now: each one that is visible and has a window. An app stops its frames while no engine is drawable.

`set_colors` gives the main colours of an engine to the system, which makes the colours of its theme from them. The app calls it on the loop thread, and again each time the colours change. The loop thread makes the `WallpaperColors` object and sends it to the main thread with `std/android/handler`. There `message` keeps the object for the engine and calls `notifyColorsChanged`, and `colors` gives the object to each `onComputeColors`.

`colors` does not ask the loop. Android calls `onComputeColors` in `notifyColorsChanged`, on the thread of that call, and at other times of its own. A call that waits for the loop cannot be safe on each of them. An engine class that does not implement `android.os.Handler$Callback` has no colours. `WallpaperColors` needs API level 27.

`posted` makes the event of the loop that carries an event of this module. A host test gives such an event to the step of the app, for example with `step_at` of `std/android/testkit`, and then frees it with `release`.

## Contracts

`engine`, `service_destroyed` and the functions of the table above run on the main thread, in the native methods of the app. Each of them but `colors` and `message` waits until the step of the loop returns. Call `event` in that step: the event of the loop carries memory that is valid only until the step returns.

The window of an engine is valid from its `SurfaceCreated` event until the step returns for its `SurfaceDestroyed` event. Detach a canvas from the window in that step.

Call `set_colors` on the loop thread, in a step, for an engine that the loop got `Created` for. Do not call it for an engine after the step of its `Destroyed` event returns.

An event from `posted` holds memory until `release` frees it. Call `release` one time for each such event, after the step that gets it returns.

The kinds 46 to 53 of `Posted` events belong to this module.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<engines>>

<<colours>>

<<the service>>

<<the colours of an engine>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module gives the engines of a live wallpaper to the loop of the app.
import "std/android";
import "std/android/handler";
import "std/ffi";
import "std/jni";
```

### `events`

The argument of each event is the address of a `Note`. The main thread makes the note, and frees it after the step of the loop returns.

```fern
<<events>>=
const CREATED: i32 = 46;

const SURFACE_CREATED: i32 = 47;

const SURFACE_CHANGED: i32 = 48;

const SURFACE_DESTROYED: i32 = 49;

const VISIBLE: i32 = 50;

const MOVED: i32 = 51;

const DESTROYED: i32 = 52;

const TOUCHED: i32 = 53;

// An engine of the wallpaper, by its slot.
pub struct Engine { slot: i32 }

// The place of the home screen among its pages, as onOffsetsChanged of the
// engine gives it. `x` and `y` are from 0 to 1, `x_step` and `y_step` are
// the part of that range for one page, and `x_pixels` and `y_pixels` are
// the distance in pixels that Android asks the wallpaper to move.
pub struct Offsets { x: f32, y: f32, x_step: f32, y_step: f32, x_pixels: i32, y_pixels: i32 }

// `Created` tells whether the engine is the preview of the wallpaper
// picker. `SurfaceChanged` has the width and the height of the surface in
// pixels. `Visible` tells whether a person can see the engine. `Touched`
// has the action of a touch, the index of the pointer of an action 5 or 6,
// and the pointers.
pub enum Event {
  Created(Engine, boolean),
  SurfaceCreated(Engine, android.Window),
  SurfaceChanged(Engine, android.Window, i32, i32),
  SurfaceDestroyed(Engine, android.Window),
  Visible(Engine, boolean),
  Moved(Engine, Offsets),
  Destroyed(Engine),
  Touched(Engine, i32, i32, android.TouchPointer[]),
}

// What an event carries from the main thread to the loop. For Touched,
// `flag` is the action, `width` is the index, `height` is the number of
// pointers, and `points` is the address of one Point for each pointer.
@derive(ffi.CLayout)
struct Note { slot: i32, flag: i32, width: i32, height: i32, window: usize, x: f32, y: f32, x_step: f32, y_step: f32, x_pixels: i32, y_pixels: i32, points: usize }

// A pointer of a touch, with its one place.
@derive(ffi.CLayout)
struct Point { id: i32, tool: i32, x: f32, y: f32, ns: i64 }

function note_of(slot: i32): Note {
  return Note { slot: slot, flag: 0, width: 0, height: 0, window: 0 as usize, x: 0.0 as f32, y: 0.0 as f32, x_step: 0.0 as f32, y_step: 0.0 as f32, x_pixels: 0, y_pixels: 0, points: 0 as usize };
}

// The address of a new block with one Point for each of `pointers`, or 0
// for none.
function points_of(pointers: android.TouchPointer[]): usize {
  if (pointers.len() == 0) {
    return 0 as usize;
  }
  unsafe {
    let size = Point.c_size();
    let at: usize = __alloc(size as i32 * pointers.len());
    for k in 0..pointers.len() {
      let p = pointers[k];
      let place = if (p.samples.len() > 0) { p.samples[p.samples.len() - 1] } else { android.TouchSample { ns: 0i64, x: 0.0 as f32, y: 0.0 as f32 } };
      Point { id: p.id, tool: p.tool, x: place.x, y: place.y, ns: place.ns }.c_store(at + k as usize * size);
    }
    return at;
  }
}

// The pointers of the `n` Points at `at`.
function pointers_of(at: usize, n: i32): android.TouchPointer[] {
  let out: android.TouchPointer[] = [];
  unsafe {
    for k in 0..n {
      let p = Point.c_load(at + k as usize * Point.c_size());
      out = out.append(android.TouchPointer { id: p.id, tool: p.tool, samples: [android.TouchSample { ns: p.ns, x: p.x, y: p.y }] });
    }
  }
  return out;
}

function flag_of(on: boolean): i32 {
  return if (on) { 1 } else { 0 };
}

// The kind and the note of the event `ev`.
function packed(ev: Event): (i32, Note) {
  return match (ev) {
    Created(en, preview) => (CREATED, Note { ...note_of(en.slot), flag: flag_of(preview) }),
    SurfaceCreated(en, w) => (SURFACE_CREATED, Note { ...note_of(en.slot), window: w.ptr }),
    SurfaceChanged(en, w, width, height) => (SURFACE_CHANGED, Note { ...note_of(en.slot), window: w.ptr, width: width, height: height }),
    SurfaceDestroyed(en, w) => (SURFACE_DESTROYED, Note { ...note_of(en.slot), window: w.ptr }),
    Visible(en, on) => (VISIBLE, Note { ...note_of(en.slot), flag: flag_of(on) }),
    Moved(en, o) => (MOVED, Note { ...note_of(en.slot), x: o.x, y: o.y, x_step: o.x_step, y_step: o.y_step, x_pixels: o.x_pixels, y_pixels: o.y_pixels }),
    Destroyed(en) => (DESTROYED, note_of(en.slot)),
    Touched(en, action, index, pointers) => (TOUCHED, Note { ...note_of(en.slot), flag: action, width: index, height: pointers.len(), points: points_of(pointers) }),
  };
}

// The event of the kind `kind` that the note `n` carries.
function unpacked(kind: i32, n: Note): Event {
  let en = Engine { slot: n.slot };
  let w = android.Window { ptr: n.window };
  if (kind == CREATED) {
    return Created(en, n.flag != 0);
  }
  if (kind == SURFACE_CREATED) {
    return SurfaceCreated(en, w);
  }
  if (kind == SURFACE_CHANGED) {
    return SurfaceChanged(en, w, n.width, n.height);
  }
  if (kind == SURFACE_DESTROYED) {
    return SurfaceDestroyed(en, w);
  }
  if (kind == VISIBLE) {
    return Visible(en, n.flag != 0);
  }
  if (kind == MOVED) {
    return Moved(en, Offsets { x: n.x, y: n.y, x_step: n.x_step, y_step: n.y_step, x_pixels: n.x_pixels, y_pixels: n.y_pixels });
  }
  if (kind == TOUCHED) {
    return Touched(en, n.flag, n.width, pointers_of(n.points, n.height));
  }
  return Destroyed(en);
}

// The event of this module in the event `e` of the loop, or None. Call it
// in the step that gets `e`.
pub function event(e: android.Event): Option[Event] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if (kind < CREATED || kind > TOUCHED || arg == 0 as usize) {
    return None;
  }
  unsafe {
    return Some(unpacked(kind, Note.c_load(arg)));
  }
}

// The address of a new note of `n`.
function stored(n: Note): usize {
  unsafe {
    let at: usize = __alloc(Note.c_size() as i32);
    n.c_store(at);
    return at;
  }
}

// The event of the loop that carries `ev`, for a host test. Free it with
// `release`.
pub function posted(ev: Event): android.Event {
  let (kind, n) = packed(ev);
  return android.Posted(kind, stored(n));
}

// Frees the memory of the event `e` of `posted`.
pub function release(e: android.Event): void {
  let android.Posted(kind, arg) = e else {
    return;
  };
  if (kind < CREATED || kind > TOUCHED || arg == 0 as usize) {
    return;
  }
  unsafe {
    let n = Note.c_load(arg);
    if (n.points != 0 as usize) {
      __free(n.points, Point.c_size() as i32 * n.height);
    }
    __free(arg, Note.c_size() as i32);
  }
}
```

### `engines`

```fern
<<engines>>=
// What the events told about one engine. `width` and `height` are 0 until
// the first SurfaceChanged of a surface.
pub struct View { engine: Engine, preview: boolean, visible: boolean, window: Option[android.Window], width: i32, height: i32, offsets: Offsets }

// The engines that live now, in the order of their Created events.
pub struct Engines { views: View[] }

pub function no_engines(): Engines {
  return Engines { views: [] };
}

function new_view(en: Engine, preview: boolean): View {
  return View { engine: en, preview: preview, visible: false, window: None, width: 0, height: 0, offsets: Offsets { x: 0.0 as f32, y: 0.0 as f32, x_step: 0.0 as f32, y_step: 0.0 as f32, x_pixels: 0, y_pixels: 0 } };
}

// The engine of the event `ev`.
pub function engine_of(ev: Event): Engine {
  return match (ev) {
    Created(en, _) => en,
    SurfaceCreated(en, _) => en,
    SurfaceChanged(en, _, _, _) => en,
    SurfaceDestroyed(en, _) => en,
    Visible(en, _) => en,
    Moved(en, _) => en,
    Destroyed(en) => en,
    Touched(en, _, _, _) => en,
  };
}

// The view after the event `ev` of its engine.
function changed(v: View, ev: Event): View {
  return match (ev) {
    Created(_, preview) => View { ...v, preview: preview },
    SurfaceCreated(_, w) => View { ...v, window: Some(w), width: 0, height: 0 },
    SurfaceChanged(_, w, width, height) => View { ...v, window: Some(w), width: width, height: height },
    SurfaceDestroyed(_, _) => View { ...v, window: None, width: 0, height: 0 },
    Visible(_, on) => View { ...v, visible: on },
    Moved(_, o) => View { ...v, offsets: o },
    Destroyed(_) => v,
    Touched(_, _, _, _) => v,
  };
}

// The engines after the event `ev`. Created adds an engine, or starts the
// engine of its slot again. Destroyed takes its engine away. An event of an
// engine that is not there changes nothing.
pub function (es: Engines) after(ev: Event): Engines {
  let en = engine_of(ev);
  let out: View[] = [];
  let found = false;
  for v in es.views {
    if (v.engine.slot != en.slot) {
      out = out.append(v);
    } else if let Created(_, preview) = ev {
      found = true;
      out = out.append(new_view(en, preview));
    } else if let Destroyed(_) = ev {
      found = true;
    } else {
      found = true;
      out = out.append(changed(v, ev));
    }
  }
  if (!found) {
    if let Created(_, preview) = ev {
      out = out.append(new_view(en, preview));
    }
  }
  return Engines { views: out };
}

// The view of the engine `en`, or None when it does not live.
pub function (es: Engines) view(en: Engine): Option[View] {
  for v in es.views {
    if (v.engine.slot == en.slot) {
      return Some(v);
    }
  }
  return None;
}

// The engines that the app draws now: each one that is visible and has a
// window.
pub function (es: Engines) drawable(): View[] {
  let out: View[] = [];
  for v in es.views {
    if (v.visible && v.window.is_some()) {
      out = out.append(v);
    }
  }
  return out;
}
```

### `colours`

```fern
<<colours>>=
// The main colours of a wallpaper. Each one is a pixel word, as `rgb` of
// `std/android/draw` makes it. `dark_text` tells that dark text is clear on
// the wallpaper, and `dark_theme` tells that the wallpaper is dark. Android
// gets those two from API level 31.
pub struct Colors { primary: i32, secondary: Option[i32], tertiary: Option[i32], dark_text: boolean, dark_theme: boolean }

// WallpaperColors.HINT_SUPPORTS_DARK_TEXT and HINT_SUPPORTS_DARK_THEME.
const HINT_DARK_TEXT: i32 = 1;

const HINT_DARK_THEME: i32 = 2;

// The colour of android.graphics.Color for the pixel word `color`: its
// red part and its blue part change places.
pub function argb(color: i32): i32 {
  return color & -16711936 | (color & 255) << 16 | color >> 16 & 255;
}

// The colour hints of WallpaperColors for `c`.
pub function hints(c: Colors): i32 {
  let dark_text = if (c.dark_text) { HINT_DARK_TEXT } else { 0 };
  let dark_theme = if (c.dark_theme) { HINT_DARK_THEME } else { 0 };
  return dark_text | dark_theme;
}
```

### `the service`

The static field `fern` of the engine class holds the table of the engines. Each of its 8 slots has four words. The first two are a global reference to the engine and the window of the engine. The last two are global references to the `Handler` of the engine and to its `WallpaperColors`. Each word is 0 when the engine has none.

Only the main thread writes the table. The loop thread reads the `Handler` of an engine in `set_colors`.

`ANativeWindow_fromSurface` gives a window that the caller holds. `surface_destroyed` lets it go after the step of the loop returns, so the loop does not draw on a window that is gone.

```fern
<<the service>>=
@import("libandroid.so", "ANativeWindow_fromSurface")
function c_window_from_surface(env: usize, surface: usize): usize;

@import("libandroid.so", "ANativeWindow_release")
function c_window_release(window: usize): void;

const SLOTS: i32 = 8;

const SLOT_SIZE: i32 = 32;

const ENGINE_CTOR: string = "(Landroid/service/wallpaper/WallpaperService;)V";

// The table of the engine class `class`, which this call makes when
// `make` is true and the class has none. It is 0 when there is none.
function table_of(e: usize, class: usize, make: boolean): usize {
  let field = jni.get_static_field_id(e, class, "fern", "J");
  if (jni.check(e).is_err()) {
    return 0 as usize;
  }
  let table = jni.get_static_long_field(e, class, field);
  if (table != 0 as usize || !make) {
    return table;
  }
  unsafe {
    table = __alloc(SLOTS * SLOT_SIZE);
    for k in 0..SLOTS * 4 {
      __store_i64(table + (k * 8) as usize, 0i64);
    }
  }
  let set: usize = jni.set_static_long_field(e, class, field, table);
  return table;
}

function ref_at(table: usize, slot: i32): usize {
  unsafe {
    return __load_ptr(table + (slot * SLOT_SIZE) as usize);
  }
}

function window_at(table: usize, slot: i32): usize {
  unsafe {
    return __load_ptr(table + (slot * SLOT_SIZE + 8) as usize);
  }
}

function handler_at(table: usize, slot: i32): usize {
  unsafe {
    return __load_ptr(table + (slot * SLOT_SIZE + 16) as usize);
  }
}

function colors_at(table: usize, slot: i32): usize {
  unsafe {
    return __load_ptr(table + (slot * SLOT_SIZE + 24) as usize);
  }
}

function set_handler(table: usize, slot: i32, ref: usize): void {
  unsafe {
    __store_i64(table + (slot * SLOT_SIZE + 16) as usize, ref as i64);
  }
}

function set_colors_at(table: usize, slot: i32, ref: usize): void {
  unsafe {
    __store_i64(table + (slot * SLOT_SIZE + 24) as usize, ref as i64);
  }
}

function set_slot(table: usize, slot: i32, ref: usize, window: usize): void {
  unsafe {
    __store_i64(table + (slot * SLOT_SIZE) as usize, ref as i64);
    __store_i64(table + (slot * SLOT_SIZE + 8) as usize, window as i64);
  }
}

// The table and the slot of the engine `engine`. The slot is -1 when the
// engine has none.
function place(e: usize, engine: usize): (usize, i32) {
  let class: usize = jni.get_object_class(e, engine);
  let table = table_of(e, class, false);
  let dropped: usize = jni.delete_local_ref(e, class);
  if (table == 0 as usize) {
    return (table, 0 - 1);
  }
  for slot in 0..SLOTS {
    let ref = ref_at(table, slot);
    if (ref != 0 as usize && jni.is_same_object(e, ref, engine) != 0) {
      return (table, slot);
    }
  }
  return (table, 0 - 1);
}

// Sends `ev` to the live loop and waits for its step. It is false when no
// loop took the event.
function send(e: usize, ev: Event): boolean {
  let (kind, n) = packed(ev);
  let at = stored(n);
  let sent = android.tell(e, kind, at);
  release(android.Posted(kind, at));
  return sent;
}

// A global reference to a Handler on the main Looper that gives each
// message to `engine`, or 0 when the engine class does not implement
// android.os.Handler$Callback.
function handler_of(e: usize, engine: usize): usize {
  let callbacks = jni.find_class(e, "android/os/Handler$Callback");
  if (jni.check(e).is_err() || callbacks == 0 as usize) {
    return 0 as usize;
  }
  let takes = jni.is_instance_of(e, engine, callbacks) != 0;
  let dropped: usize = jni.delete_local_ref(e, callbacks);
  if (!takes) {
    return 0 as usize;
  }
  return match (handler.new(e, engine)) {
    Ok(h) => h.ref,
    Err(_) => 0 as usize,
  };
}

// The onCreateEngine of the service: a new engine of the @jni class
// `class_name`, such as "dev.example.Engine". `thread_main` is the entry of
// the loop of the app, as `launch.start` takes it. It gives the engine, or
// 0 when the class cannot make one.
pub function engine(e: usize, service: usize, class_name: string, thread_main: usize): usize {
  android.start_alone(e, service, thread_main, android.HOLDER_WALLPAPER);
  let class: usize = jni.load_class(e, service, class_name);
  if (jni.check(e).is_err() || class == 0 as usize) {
    return 0 as usize;
  }
  let ctor = jni.optional_id(e, jni.get_method_id(e, class, "<init>", ENGINE_CTOR));
  if (ctor == 0 as usize) {
    let dropped: usize = jni.delete_local_ref(e, class);
    return 0 as usize;
  }
  let args: usize = jni.jvalues([service]);
  let made: usize = jni.new_object_a(e, class, ctor, args);
  jni.free_buffer(args);
  if (jni.check(e).is_err() || made == 0 as usize) {
    let dropped: usize = jni.delete_local_ref(e, class);
    return 0 as usize;
  }
  let table = table_of(e, class, true);
  let dropped: usize = jni.delete_local_ref(e, class);
  if (table != 0 as usize) {
    for slot in 0..SLOTS {
      if (ref_at(table, slot) == 0 as usize) {
        set_slot(table, slot, jni.new_global_ref(e, made), 0 as usize);
        set_handler(table, slot, handler_of(e, made));
        return made;
      }
    }
  }
  return made;
}

// The onCreate of the engine. Android tells an engine that it is a preview
// only after it attaches the engine, so this call reads that, and not
// `engine`.
pub function created(e: usize, engine: usize, holder: usize): void {
  let (table, slot) = place(e, engine);
  if (slot < 0) {
    return;
  }
  let class: usize = jni.get_object_class(e, engine);
  let none: usize = jni.jvalue_alloc(0);
  let preview: i32 = jni.call_boolean_method_a(e, engine, jni.get_method_id(e, class, "isPreview", "()Z"), none);
  jni.free_buffer(none);
  let dropped: usize = jni.delete_local_ref(e, class);
  if (jni.check(e).is_err()) {
    preview = 0;
  }
  let sent = send(e, Created(Engine { slot: slot }, preview != 0));
}

// The window of the surface of `holder`, which the caller holds, or 0.
function window_of(e: usize, holder: usize): usize {
  let surface: usize = jni.call_object(e, holder, "getSurface", "()Landroid/view/Surface;", []);
  if (jni.check(e).is_err() || surface == 0 as usize) {
    return 0 as usize;
  }
  let window: usize = c_window_from_surface(e, surface);
  let dropped: usize = jni.delete_local_ref(e, surface);
  return window;
}

// Lets the window of the slot go, after the loop gets its
// SurfaceDestroyed event.
function drop_window(e: usize, table: usize, slot: i32): void {
  let window = window_at(table, slot);
  if (window == 0 as usize) {
    return;
  }
  let sent = send(e, SurfaceDestroyed(Engine { slot: slot }, android.Window { ptr: window }));
  c_window_release(window);
  set_slot(table, slot, ref_at(table, slot), 0 as usize);
}

// The onSurfaceCreated of the engine.
pub function surface_created(e: usize, engine: usize, holder: usize): void {
  let (table, slot) = place(e, engine);
  if (slot < 0) {
    return;
  }
  drop_window(e, table, slot);
  let window = window_of(e, holder);
  if (window == 0 as usize) {
    return;
  }
  set_slot(table, slot, ref_at(table, slot), window);
  let sent = send(e, SurfaceCreated(Engine { slot: slot }, android.Window { ptr: window }));
}

// The onSurfaceChanged of the engine, with the new size of the surface.
pub function surface_changed(e: usize, engine: usize, holder: usize, format: i32, width: i32, height: i32): void {
  let (table, slot) = place(e, engine);
  if (slot < 0 || window_at(table, slot) == 0 as usize) {
    return;
  }
  let sent = send(e, SurfaceChanged(Engine { slot: slot }, android.Window { ptr: window_at(table, slot) }, width, height));
}

// The onSurfaceDestroyed of the engine. It returns after the step of the
// loop for the event, and then the window is gone.
pub function surface_destroyed(e: usize, engine: usize, holder: usize): void {
  let (table, slot) = place(e, engine);
  if (slot < 0) {
    return;
  }
  drop_window(e, table, slot);
}

// The onVisibilityChanged of the engine.
pub function visibility(e: usize, engine: usize, visible: u8): void {
  let (table, slot) = place(e, engine);
  if (slot < 0) {
    return;
  }
  let sent = send(e, Visible(Engine { slot: slot }, visible != 0u8));
}

// The onOffsetsChanged of the engine.
pub function offsets(e: usize, engine: usize, o: Offsets): void {
  let (table, slot) = place(e, engine);
  if (slot < 0) {
    return;
  }
  let sent = send(e, Moved(Engine { slot: slot }, o));
}

// Asks Android for the touches of the home screen, or for none. Call it in
// the onCreate of the engine.
pub function touchable(e: usize, engine: usize, on: boolean): void {
  let asked = jni.call_void(e, engine, "setTouchEventsEnabled", "(Z)V", [if (on) { 1 as usize } else { 0 as usize }]);
}

// The onTouchEvent of the engine, with its MotionEvent. The time of the
// event is on the monotonic clock, as the time of a Touch of the loop is.
pub function touched(e: usize, engine: usize, motion: usize): void {
  let (table, slot) = place(e, engine);
  if (slot < 0) {
    return;
  }
  let class: usize = jni.get_object_class(e, motion);
  let none: usize = jni.jvalue_alloc(0);
  let action: i32 = jni.call_int_method_a(e, motion, jni.get_method_id(e, class, "getActionMasked", "()I"), none);
  let index: i32 = jni.call_int_method_a(e, motion, jni.get_method_id(e, class, "getActionIndex", "()I"), none);
  let count: i32 = jni.call_int_method_a(e, motion, jni.get_method_id(e, class, "getPointerCount", "()I"), none);
  let ms: usize = jni.call_long_method_a(e, motion, jni.get_method_id(e, class, "getEventTime", "()J"), none);
  jni.free_buffer(none);
  let id_of = jni.get_method_id(e, class, "getPointerId", "(I)I");
  let tool_of = jni.get_method_id(e, class, "getToolType", "(I)I");
  let x_of = jni.get_method_id(e, class, "getX", "(I)F");
  let y_of = jni.get_method_id(e, class, "getY", "(I)F");
  let pointers: android.TouchPointer[] = [];
  if (jni.check(e).is_ok()) {
    for k in 0..count {
      let which: usize = jni.jvalues([k as usize]);
      let sample = android.TouchSample { ns: ms as i64 * 1000000i64, x: jni.call_float_method_a(e, motion, x_of, which), y: jni.call_float_method_a(e, motion, y_of, which) };
      pointers = pointers.append(android.TouchPointer { id: jni.call_int_method_a(e, motion, id_of, which), tool: jni.call_int_method_a(e, motion, tool_of, which), samples: [sample] });
      jni.free_buffer(which);
    }
  }
  let dropped: usize = jni.delete_local_ref(e, class);
  if (jni.check(e).is_err() || pointers.len() == 0) {
    return;
  }
  let sent = send(e, Touched(Engine { slot: slot }, action, index, pointers));
}

// The onDestroy of the engine: the loop gets Destroyed, and the slot is
// free for a new engine.
pub function engine_destroyed(e: usize, engine: usize): void {
  let (table, slot) = place(e, engine);
  if (slot < 0) {
    return;
  }
  drop_window(e, table, slot);
  let sent = send(e, Destroyed(Engine { slot: slot }));
  let dropped: usize = jni.delete_global_ref(e, ref_at(table, slot));
  set_slot(table, slot, 0 as usize, 0 as usize);
  handler.Handler { ref: handler_at(table, slot) }.close(e);
  set_handler(table, slot, 0 as usize);
  keep_colors(e, table, slot, 0 as usize);
}

// The onDestroy of the service. It calls the onDestroy of WallpaperService,
// which destroys each engine that lives, and then it lets the loop go.
pub function service_destroyed(e: usize, service: usize): void {
  let class = jni.find_class(e, "android/service/wallpaper/WallpaperService");
  if (jni.check(e).is_ok()) {
    let done: usize = jni.call_nonvirtual_void_method_a(e, service, class, jni.get_method_id(e, class, "onDestroy", "()V"), 0 as usize);
    let checked = jni.check(e).is_ok();
    let dropped: usize = jni.delete_local_ref(e, class);
  }
  android.hold_loop(e, android.HOLDER_WALLPAPER, false);
}
```

### `the colours of an engine`

```fern
<<the colours of an engine>>=
// The command of `set_colors`: its object is the new WallpaperColors.
const COLORS: i32 = 1;

const COLOR_OF: string = "(I)Landroid/graphics/Color;";

const COLORS_CTOR: string = "(Landroid/graphics/Color;Landroid/graphics/Color;Landroid/graphics/Color;)V";

const COLORS_HINTS_CTOR: string = "(Landroid/graphics/Color;Landroid/graphics/Color;Landroid/graphics/Color;I)V";

// The android.graphics.Color of the pixel word `color`, or 0 for None.
function java_color(e: usize, class: usize, value_of: usize, color: Option[i32]): usize {
  let Some(word) = color else {
    return 0 as usize;
  };
  let args: usize = jni.jvalues([argb(word) as usize]);
  let made: usize = jni.call_static_object_method_a(e, class, value_of, args);
  jni.free_buffer(args);
  return made;
}

// The first API level whose WallpaperColors has a public constructor that
// takes the hints.
const HINTS_SDK: i32 = 31;

// A new android.app.WallpaperColors of `c`, or 0 when the device has no
// such class. `hinted` tells that the constructor takes the hints.
function java_colors(e: usize, c: Colors, hinted: boolean): usize {
  let class = jni.find_class(e, "android/app/WallpaperColors");
  if (jni.check(e).is_err() || class == 0 as usize) {
    return 0 as usize;
  }
  let color = jni.find_class(e, "android/graphics/Color");
  if (jni.check(e).is_err() || color == 0 as usize) {
    return 0 as usize;
  }
  let value_of = jni.get_static_method_id(e, color, "valueOf", COLOR_OF);
  let ctor = jni.get_method_id(e, class, "<init>", if (hinted) { COLORS_HINTS_CTOR } else { COLORS_CTOR });
  if (jni.check(e).is_err()) {
    return 0 as usize;
  }
  let primary = java_color(e, color, value_of, Some(c.primary));
  let secondary = java_color(e, color, value_of, c.secondary);
  let tertiary = java_color(e, color, value_of, c.tertiary);
  if (jni.check(e).is_err() || primary == 0 as usize) {
    return 0 as usize;
  }
  let args: usize = jni.jvalues([primary, secondary, tertiary, hints(c) as usize]);
  let made: usize = jni.new_object_a(e, class, ctor, args);
  jni.free_buffer(args);
  if (jni.check(e).is_err()) {
    return 0 as usize;
  }
  return made;
}

// Gives the main colours `c` of the engine `en` to the system, which reads
// them again now. `class_name` is the engine class, as `engine` takes it.
// It is false when the colours did not go: the device is below API level
// 27, or the engine class does not implement android.os.Handler$Callback,
// or the engine is gone. A device below API level 31 gets the colours with
// no hints. Call it on the loop thread.
pub function set_colors(ctx: usize, class_name: string, en: Engine, c: Colors): boolean {
  if (en.slot < 0 || en.slot >= SLOTS) {
    return false;
  }
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 16)) {
    return false;
  }
  let sent = colors_sent(e, android.activity_object(ctx), class_name, en.slot, c, android.sdk_version(ctx) >= HINTS_SDK);
  let popped: usize = jni.pop_local_frame(e, 0 as usize);
  return sent;
}

// Sends a new WallpaperColors of `c` to the Handler of the slot `slot` of
// the engine class `class_name`.
function colors_sent(e: usize, context: usize, class_name: string, slot: i32, c: Colors, hinted: boolean): boolean {
  let class: usize = jni.load_class(e, context, class_name);
  if (jni.check(e).is_err() || class == 0 as usize) {
    return false;
  }
  let table = table_of(e, class, false);
  if (table == 0 as usize) {
    return false;
  }
  let h = handler.Handler { ref: handler_at(table, slot) };
  if (!h.live()) {
    return false;
  }
  let made = java_colors(e, c, hinted);
  return made != 0 as usize && h.send(e, COLORS, 0, made);
}

// Keeps a global reference to the WallpaperColors `colors` for the slot,
// and lets the one before it go. `colors` is 0 for none.
function keep_colors(e: usize, table: usize, slot: i32, colors: usize): void {
  let old = colors_at(table, slot);
  let kept = if (colors == 0 as usize) { colors } else { jni.new_global_ref(e, colors) };
  set_colors_at(table, slot, kept);
  if (old != 0 as usize) {
    let dropped: usize = jni.delete_global_ref(e, old);
  }
}

// The handleMessage of the engine, on the main thread: it keeps the new
// colours of `set_colors`, and tells Android to read them. It gives 1, as
// the message needs no other handler.
pub function message(e: usize, engine: usize, msg: usize): u8 {
  let (table, slot) = place(e, engine);
  if (slot < 0) {
    return 1u8;
  }
  let Ok(m) = handler.command(e, msg) else {
    return 1u8;
  };
  if (m.what == COLORS && m.obj != 0 as usize) {
    keep_colors(e, table, slot, m.obj);
    let told = jni.call_void(e, engine, "notifyColorsChanged", "()V", []);
  }
  let dropped: usize = jni.delete_local_ref(e, m.obj);
  return 1u8;
}

// The onComputeColors of the engine: the colours that `set_colors` gave
// last, or 0, which is null, when the app gave none.
pub function colors(e: usize, engine: usize): usize {
  let (table, slot) = place(e, engine);
  if (slot < 0 || colors_at(table, slot) == 0 as usize) {
    return 0 as usize;
  }
  return jni.new_local_ref(e, colors_at(table, slot));
}
```
