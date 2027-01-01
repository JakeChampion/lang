# Android input methods

This module gives the callbacks of an input method, which is a keyboard, to the loop of an app of `std/android`. It gives the loop a surface for the keys, and it lets the loop change the text of the editor that has the focus.

## Model

The app declares two @jni classes. The first one extends `android.inputmethodservice.InputMethodService` and implements `android.os.Handler$Callback`. `fern -apk` declares that service with the permission and the intent filter of an input method. Each native method of the service class calls the function of this module for it:

| Java method | Function |
|---|---|
| `android.view.View onCreateInputView()` | `input_view` |
| `void onStartInputView(android.view.inputmethod.EditorInfo, boolean)` | `started` |
| `void onFinishInputView(boolean)` | `finished` |
| `boolean handleMessage(android.os.Message)` | `message` |
| `void onConfigurationChanged(android.content.res.Configuration)` | `configured` |
| `void onUpdateSelection(int, int, int, int, int, int)` | `selected` |
| `void onDestroy()` | `destroyed` |

The second class is the view of the keys. It extends `android.view.SurfaceView`, and it takes a context in its constructor:

```
dev.example.Board(android.content.Context) extends android.view.SurfaceView implements android.view.SurfaceHolder$Callback
```

| Java method | Function |
|---|---|
| `void surfaceCreated(android.view.SurfaceHolder)` | `surface_created` |
| `void surfaceChanged(android.view.SurfaceHolder, int, int, int)` | `surface_changed` |
| `void surfaceDestroyed(android.view.SurfaceHolder)` | `surface_destroyed` |
| `void onMeasure(int, int)` | `measured` |
| `android.view.WindowInsets onApplyWindowInsets(android.view.WindowInsets)` | `insets` |
| `boolean onTouchEvent(android.view.MotionEvent)` | `touched` |

Android binds the service while no activity of the app runs. So `input_view` starts the loop of the app with no activity, or holds the live loop. `destroyed` lets the loop go. A process has one input method service at a time.

`input_view` makes the view, with the height that the app gives in dp. The width is the width of the screen. `SurfaceCreated` gives the surface of the view as an `android.Window`. Give that window to `attach` of `std/android/gl`. `Touched` has the action and the pointers of a touch on the view as `Touch` of `std/android` has them, with one place for each pointer.

A system bar can cover the bottom of the window of an input method. Then the view is higher by the height of that bar, and `Inset` gives that height in pixels. Draw the keys above it, and fill the part below with the background.

`Started` comes when Android shows the keys for an editor. Its `Editor` has the `inputType` and the `imeOptions` of the `EditorInfo`. `Finished` comes when the keys go.

`Selected` comes when the selection of the editor changes. It has the start and the end of the new selection, in UTF-16 code units from the start of the text. The two numbers are equal when the editor has a cursor and no selected text. The event also comes for a change that the input method made, such as a `commit`. A service that does not declare `onUpdateSelection` gets no such event.

The loop changes the text of the editor with the functions of this list. Each one sends a command to the main thread through `std/android/handler`, because an input method calls its `InputConnection` there. The main thread runs the commands in their order.

- `commit` puts text at the cursor. The text replaces the composing text, when the editor has one.
- `compose` makes text the composing text. That is provisional text, which the next `compose` or `commit` replaces.
- `finish` makes the composing text stay as it is.
- `delete` removes characters before and after the cursor. It counts UTF-16 code units.
- `replace` changes the text before the composing text, and the composing text stays on the screen.
- `erase` removes the selected text, or else the whole character before the cursor, also an emoji of some code points. It is the Delete key of a keyboard.
- `act` does an action of the editor, such as the search or the send of its Enter key. The `action` of an `Editor` gives the action that the editor wants, or `None` when its Enter key makes a new line.
- `key` sends the editor a press and a release of a key, such as a key that moves the cursor.
- `tap` makes the phone give the short vibration of a key. The phone gives none when the person has the vibration of touches off. It needs no permission.
- `resize` gives the view of the keys a new height in dp. The view asks for a new layout, and the loop then gets `SurfaceChanged`.
- `light_bar` tells Android that the view is light below the keys, or dark. The buttons of the system there then have a color that is clear on it. Android 10 and earlier ignore it.
- `ask_before` asks for the text before the cursor. The answer comes as a `Before` event.

`hide` closes the keys.

`posted` makes the event of the loop that carries an event of this module. A host test gives such an event to the step of the app, and then frees it with `release`.

## Contracts

`input_view`, `started`, `finished`, `selected`, `configured`, `destroyed`, `message` and the functions of the view run on the main thread, in the native methods of the app. Each of them but `configured`, `message`, `measured` and `insets` waits until the step of the loop returns.

`Acted` needs the class of `std/android/ime/access`, which has its contracts.

Call `event` one time for each `Posted` event, in the step that gets it. `event` frees the text of a `Before` event. The memory of each other event is valid only until the step returns.

The window is valid from its `SurfaceCreated` event until the step returns for its `SurfaceDestroyed` event. Detach a canvas from the window in that step.

Call `commit`, `compose`, `finish`, `delete`, `replace`, `erase`, `key`, `tap`, `sound`, `resize`, `light_bar`, `act`, `ask_before` and `hide` on the loop thread, in a step. Do not call them after the step of the `Destroyed` event returns. Each one is true when the command went to the main thread. A command does nothing while no editor has the focus, but `ask_before` then gives `Before("")`.

`delete` takes at most 32767 characters on each side.

The editor changes its text for `commit`, `compose`, `finish`, `delete`, `replace` and `erase` before it answers a later `ask_before`. It handles the key of `key` at a later time. Thus an `ask_before` after `key` can give the text from before the key. A keyboard does not use `key` to change a text that it reads. When a key moves the cursor, the `Selected` event tells that the editor handled it.

`replace` makes the old text and the composing text one composing region, and then it gives the region its new text. Thus the screen never shows the text without its composing part. An editor that does not tell the place of its cursor gets the change in four steps.

`erase` removes one grapheme cluster of Unicode, of at most 64 UTF-16 code units. When the editor gives no text before the cursor, `erase` sends it the Delete key. Thus an editor with no text, such as a terminal, gets the key. An editor with the cursor at the start of its text also gets it.

An event from `posted` holds memory until `release` frees it, or until `event` takes a `Before` event. Call `release` one time for each other event, after the step that gets it returns.

The kinds 73 to 81 and the kinds -1 and -2 of `Posted` events belong to this module.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<the table>>

<<the service>>

<<the view>>

<<the main thread>>

<<the loop>>

<<accessibility>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module gives the callbacks of an input method to the loop of the
// app, and changes the text of the editor that has the focus.
import "core/cmp";
import "std/android";
import "std/android/handler";
import "std/array";
import "std/ffi";
import "std/jni";
import "std/number_parse";
import "std/result";
import "std/string";
import "std/unicode";
```

### `events`

The argument of `Started`, of the surface events, of `Touched` and of `Selected` is the address of a `Note`. The main thread makes the note, and frees it after the step of the loop returns. The argument of `Before` is a buffer of `android.text_buffer`.

```fern
<<events>>=
const STARTED: i32 = 73;

const FINISHED: i32 = 74;

const SURFACE_CREATED: i32 = 75;

const SURFACE_CHANGED: i32 = 76;

const SURFACE_DESTROYED: i32 = 77;

const TOUCHED: i32 = 78;

const BEFORE: i32 = 79;

const DESTROYED: i32 = 80;

const INSET: i32 = 81;

const ACTED: i32 = -1;

const SELECTED: i32 = -2;

// The editor that the keys are for. `input_type` is the inputType of its
// EditorInfo and `options` is its imeOptions. `restarting` tells that the
// same editor starts its input again.
pub struct Editor { input_type: i32, options: i32, restarting: bool }

// What the Enter key of an editor does when it makes no new line.
@derive(cmp.Eq)
pub enum Action { Go, Search, Send, Next, Done, Previous }

// The IME_ACTION_ value of `EditorInfo` for `a`.
function action_code(a: Action): i32 {
  match a {
    Go => 2,
    Search => 3,
    Send => 4,
    Next => 5,
    Done => 6,
    Previous => 7,
  }
}

function action_of(code: i32): Option[Action] {
  match code {
    2 => Some(Go),
    3 => Some(Search),
    4 => Some(Send),
    5 => Some(Next),
    6 => Some(Done),
    7 => Some(Previous),
    _ => None,
  }
}

// The action that the Enter key of the editor does, for `act`, or None
// when the Enter key makes a new line.
pub function (ed: Editor) action(): Option[Action] {
  // IME_FLAG_NO_ENTER_ACTION
  if (ed.options & 1073741824) != 0 {
    return None;
  }
  action_of(ed.options & 255)
}

// `SurfaceChanged` has the width and the height of the surface in pixels.
// `Touched` has the action of a touch, the index of the pointer of an
// action 5 or 6, and the pointers. `Before` has the text before the
// cursor, as `ask_before` asked for it. `Inset` has the height in pixels
// of the bottom part of the view that a system bar covers. `Acted` has the
// id of an item of `std/android/ime/access` and the action of an
// accessibility service on it, `android.ACCESS_CLICK` or
// `android.ACCESS_LONG_CLICK`. `Selected` has the start and the end of the
// selection of the editor in UTF-16 code units.
pub enum Event {
  Started(Editor),
  Finished,
  SurfaceCreated(android.Window),
  SurfaceChanged(android.Window, i32, i32),
  SurfaceDestroyed(android.Window),
  Touched(i32, i32, android.TouchPointer[]),
  Before(string),
  Destroyed,
  Inset(i32),
  Acted(i32, i32),
  Selected(i32, i32),
}

// What an event carries from the main thread to the loop. For Started,
// `flag` tells that the input starts again, `width` is the inputType and
// `height` is the imeOptions. For Touched, `flag` is the action, `width`
// is the index, `height` is the number of pointers, and `points` is the
// address of one point for each pointer. For Selected, `width` is the
// start and `height` is the end.
@derive(ffi.CLayout)
struct Note { flag: i32, width: i32, height: i32, window: usize, points: usize }

function note_of(flag: i32, width: i32, height: i32): Note {
  Note { flag: flag, width: width, height: height, window: 0 as usize, points: 0 as usize }
}

// The address of a new note of `n`.
function stored(n: Note): usize {
  unsafe {
    let at: usize = __alloc(Note.c_size() as i32);
    n.c_store(at);
    return at;
  }
}

// The kind and the argument of the event `ev`.
function packed(ev: Event): (i32, usize) {
  match ev {
    Started(ed) => (STARTED, stored(note_of(if ed.restarting { 1 } else { 0 }, ed.input_type, ed.options))),
    Finished => (FINISHED, 0 as usize),
    SurfaceCreated(w) => (SURFACE_CREATED, stored(Note { ...note_of(0, 0, 0), window: w.raw() })),
    SurfaceChanged(w, width, height) => (SURFACE_CHANGED, stored(Note { ...note_of(0, width, height), window: w.raw() })),
    SurfaceDestroyed(w) => (SURFACE_DESTROYED, stored(Note { ...note_of(0, 0, 0), window: w.raw() })),
    Touched(action, index, pointers) => (TOUCHED, stored(Note { ...note_of(action, index, pointers.len()), points: android.points_of(pointers) })),
    Before(text) => (BEFORE, android.text_buffer(text)),
    Destroyed => (DESTROYED, 0 as usize),
    Inset(bottom) => (INSET, bottom as usize),
    Acted(id, action) => (ACTED, id as usize << 8 | action as usize),
    Selected(start, end) => (SELECTED, stored(note_of(0, start, end))),
  }
}

// The event of the kind `kind` that the note `n` carries.
function unpacked(kind: i32, n: Note): Event {
  let w = unsafe { android.window_from_raw(n.window) };
  if kind == STARTED {
    return Started(Editor { input_type: n.width, options: n.height, restarting: n.flag != 0 });
  }
  if kind == SURFACE_CREATED {
    return SurfaceCreated(w);
  }
  if kind == SURFACE_CHANGED {
    return SurfaceChanged(w, n.width, n.height);
  }
  if kind == SURFACE_DESTROYED {
    return SurfaceDestroyed(w);
  }
  if kind == SELECTED {
    return Selected(n.width, n.height);
  }
  Touched(n.flag, n.width, android.pointers_of(n.points, n.height))
}

// True for the kinds whose argument is a note.
function noted(kind: i32): bool {
  kind == STARTED || kind == SELECTED || kind >= SURFACE_CREATED && kind <= TOUCHED
}

// The event of this module in the event `e` of the loop, or None. Call it
// one time, in the step that gets `e`.
pub function event(e: android.Event): Option[Event] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if kind == FINISHED {
    return Some(Finished);
  }
  if kind == DESTROYED {
    return Some(Destroyed);
  }
  if kind == INSET {
    return Some(Inset(arg as i32));
  }
  if kind == ACTED {
    return Some(Acted((arg >> 8) as i32, (arg & 255 as usize) as i32));
  }
  if kind == BEFORE && arg != 0 as usize {
    return Some(Before(android.taken_text(arg)));
  }
  if !noted(kind) || arg == 0 as usize {
    return None;
  }
  unsafe {
    return Some(unpacked(kind, Note.c_load(arg)));
  }
}

// The event of the loop that carries `ev`, for a host test. Free it with
// `release`, but not a `Before` event that `event` took.
pub function posted(ev: Event): android.Event {
  let (kind, arg) = packed(ev);
  android.Posted(kind, arg)
}

// Frees the memory of the event `e` of `posted`.
pub function release(e: android.Event): () {
  let android.Posted(kind, arg) = e else {
    return;
  };
  if !noted(kind) || arg == 0 as usize {
    return;
  }
  unsafe {
    let n = Note.c_load(arg);
    android.free_points(n.points, n.height);
    __free(arg, Note.c_size() as i32);
  }
}
```

### `the table`

The static field `fern` of the service class holds the address of a table of eight words. The view class holds the same address. The first three words are global references: to the service, to its `Handler` and to the view. The next two words are the window of the view and the height of the keys in dp.

The next word is the height of the system bar that covers the bottom of the view. The next word is the tree of `std/android/ime/access`. The last word is 1 when the loop has the height of the system bar for this view.

A word is 0 when the service has none. Only the main thread writes the table. The loop thread reads the `Handler` when it sends a command.

```fern
<<the table>>=
const SERVICE: i32 = 0;

const HANDLER: i32 = 1;

const VIEW: i32 = 2;

const WINDOW: i32 = 3;

const HEIGHT: i32 = 4;

const BELOW: i32 = 5;

const TREE: i32 = 6;

const TOLD: i32 = 7;

const WORDS: i32 = 8;

// The table of the class `class`, which this call makes when `make` is
// true and the class has none. It is 0 when there is none.
function table_of(e: jni.Env, class: jni.Class, make: bool): usize {
  let field = jni.get_static_field_id(e, class, "fern", "J");
  if jni.check(e).is_err() {
    return 0 as usize;
  }
  let table = jni.get_static_long_field(e, class, field);
  if table != 0 as usize || !make {
    return table;
  }
  unsafe {
    table = __alloc(WORDS * 8);
    for k in 0..WORDS {
      __store_i64(table + (k * 8) as usize, 0i64);
    }
  }
  let set: usize = jni.set_static_long_field(e, class, field, table);
  table
}

// The table of the class of the object `obj`, or 0.
function table_from(e: jni.Env, obj: jni.Object): usize {
  let class = jni.get_object_class(e, obj);
  let table = table_of(e, class.borrow(), false);
  let dropped: usize = jni.delete_local_class(e, class);
  table
}

// The object whose global reference is word `k` of `table`. This module put
// the reference there, and it is live while the table has it.
function object_at(table: usize, k: i32): jni.Object {
  unsafe { jni.object_from_raw(word(table, k)) }
}

function word(table: usize, k: i32): usize {
  unsafe {
    return __load_ptr(table + (k * 8) as usize);
  }
}

function set_word(table: usize, k: i32, value: usize): () {
  unsafe {
    __store_i64(table + (k * 8) as usize, value as i64);
  }
}

// Deletes the global reference of the word `k`, and makes the word 0.
function drop_ref(e: jni.Env, table: usize, k: i32): () {
  let ref = word(table, k);
  if ref != 0 as usize {
    jni.delete_global_ref(e, unsafe { jni.global_from_raw(ref) });
    set_word(table, k, 0 as usize);
  }
}

// Sends `ev` to the live loop and waits for its step. It is false when no
// loop took the event.
function send(e: jni.Env, ev: Event): bool {
  let (kind, arg) = packed(ev);
  let sent = android.tell(e, kind, arg);
  if kind == BEFORE {
    if !sent {
      let dropped = android.taken_text(arg);
    }
    return sent;
  }
  release(android.Posted(kind, arg));
  sent
}
```

### `the service`

`ANativeWindow_fromSurface` gives a window that the caller holds. `drop_window` lets it go after the step of the loop returns, so the loop does not draw on a window that is gone.

At a new size of the screen, Android gives the window of the keys a new surface. In the emulator of Android 16, that surface often stays hidden: Android reports that the keys show, and the screen does not have them. A touch on the editor does not bring them back.

So `configured` hides the window for a moment when the new size settled, and then shows it again. Android then makes the next surface visible. A service with no `Handler` does not do this.

Android can ask for a new view while the old one lives, for example when the language of the phone changes. Then the old view goes, and its surface callbacks do nothing.

```fern
<<the service>>=
@import("libandroid.so", "ANativeWindow_fromSurface")
function c_window_from_surface(env: jni.Env, surface: usize): usize;

@import("libandroid.so", "ANativeWindow_release")
function c_window_release(window: usize): ();

const VIEW_CTOR: string = "(Landroid/content/Context;)V";

const SERVICE_CLASS: string = "android/inputmethodservice/InputMethodService";

// A global reference to a Handler on the main Looper that gives each
// message to `service`, or 0 when the service class does not implement
// android.os.Handler$Callback.
function handler_of(e: jni.Env, service: jni.Object): usize {
  let callbacks = jni.find_class(e, "android/os/Handler$Callback");
  if jni.check(e).is_err() || callbacks.is_null() {
    return 0 as usize;
  }
  let takes = jni.is_instance_of(e, service, callbacks.borrow()) != 0;
  let dropped: usize = jni.delete_local_class(e, callbacks);
  if !takes {
    return 0 as usize;
  }
  match handler.new(e, service) {
    Ok(h) => h.held.raw(),
    Err(_) => 0 as usize,
  }
}

// The number of pixels of one dp on the display of `service`.
function density(e: jni.Env, service: jni.Object): f32 {
  let resources = jni.call_object(e, service, "getResources", "()Landroid/content/res/Resources;", []);
  if jni.check(e).is_err() || resources.is_null() {
    return 1.0 as f32;
  }
  let metrics = jni.call_object(e, resources.object(), "getDisplayMetrics", "()Landroid/util/DisplayMetrics;", []);
  let a: usize = jni.delete_local_ref(e, resources);
  if jni.check(e).is_err() || metrics.is_null() {
    return 1.0 as f32;
  }
  let class = jni.get_object_class(e, metrics.object());
  let field = jni.get_field_id(e, class.borrow(), "density", "F");
  let b: usize = jni.delete_local_class(e, class);
  if jni.check(e).is_err() {
    return 1.0 as f32;
  }
  let got = jni.get_float_field(e, metrics.object(), field);
  let c: usize = jni.delete_local_ref(e, metrics);
  got
}

// Lets the window of the view go, after the loop gets its
// SurfaceDestroyed event.
function drop_window(e: jni.Env, table: usize): () {
  let window = word(table, WINDOW);
  if window == 0 as usize {
    return;
  }
  let sent = send(e, SurfaceDestroyed(unsafe { android.window_from_raw(window) }));
  c_window_release(window);
  set_word(table, WINDOW, 0 as usize);
}

// A new view of the @jni class `class_name`, such as "dev.example.Board",
// or null when the class cannot make one.
function view_of(e: jni.Env, service: jni.Object, class_name: string, table: usize): jni.Local {
  let class = jni.load_class(e, service, class_name);
  if jni.check(e).is_err() || class.is_null() {
    return unsafe { jni.local_from_raw(0 as usize) };
  }
  let ctor = jni.optional_method_id(e, class.borrow(), "<init>", VIEW_CTOR);
  let field = jni.optional_static_field_id(e, class.borrow(), "fern", "J");
  let (Some(ctor), Some(field)) = (ctor, field) else {
    let dropped: usize = jni.delete_local_class(e, class);
    return unsafe { jni.local_from_raw(0 as usize) };
  };
  let set: usize = jni.set_static_long_field(e, class.borrow(), field, table);
  let args = jni.jvalues([service.raw()]);
  let made = jni.new_object_a(e, class.borrow(), ctor, args);
  jni.free_args(args);
  let dropped: usize = jni.delete_local_class(e, class);
  if jni.check(e).is_err() {
    return unsafe { jni.local_from_raw(0 as usize) };
  }
  made
}

// The onCreateInputView of the service: a new view of the @jni class
// `view_class`, `height_dp` dp high. `thread_main` is the entry of the loop
// of the app, as `launch.start` takes it. It gives the view, or 0, which
// is null, when the class cannot make one.
pub unsafe function input_view(e: jni.Env, service: jni.Object, view_class: string, height_dp: i32, thread_main: usize): usize {
  android.start_alone(e, service, thread_main, android.HOLDER_IME);
  let class = jni.get_object_class(e, service);
  let table = table_of(e, class.borrow(), true);
  let dropped: usize = jni.delete_local_class(e, class);
  if table == 0 as usize {
    return 0 as usize;
  }
  if word(table, SERVICE) == 0 as usize {
    set_word(table, SERVICE, jni.new_global_ref(e, service).raw());
    set_word(table, HANDLER, handler_of(e, service));
  }
  let made = view_of(e, service, view_class, table);
  if made.is_null() {
    return 0 as usize;
  }
  drop_window(e, table);
  drop_tree(e, table);
  drop_ref(e, table, VIEW);
  set_word(table, VIEW, jni.new_global_ref(e, made.object()).raw());
  set_word(table, HEIGHT, height_dp as usize);
  set_word(table, TOLD, 0 as usize);
  let holder = jni.call_object(e, made.object(), "getHolder", "()Landroid/view/SurfaceHolder;", []);
  if jni.check(e).is_ok() && !holder.is_null() {
    let added = jni.call_void(e, holder.object(), "addCallback", "(Landroid/view/SurfaceHolder$Callback;)V", [made.raw()]);
    let gone: usize = jni.delete_local_ref(e, holder);
  }
  made.raw()
}

// The number of the int field `name` of `obj`, or 0.
function int_field(e: jni.Env, obj: jni.Object, name: string): i32 {
  let class = jni.get_object_class(e, obj);
  let field = jni.get_field_id(e, class.borrow(), name, "I");
  let dropped: usize = jni.delete_local_class(e, class);
  if jni.check(e).is_err() {
    return 0;
  }
  jni.get_int_field(e, obj, field)
}

// The onStartInputView of the service, with its EditorInfo.
pub function started(e: jni.Env, service: jni.Object, info: jni.Object, restarting: u8): () {
  let ed = Editor { input_type: 0, options: 0, restarting: restarting != 0u8 };
  if !info.is_null() {
    ed = Editor { ...ed, input_type: int_field(e, info, "inputType"), options: int_field(e, info, "imeOptions") };
  }
  let sent = send(e, Started(ed));
}

// The onFinishInputView of the service.
pub function finished(e: jni.Env): () {
  let sent = send(e, Finished);
}

// The onUpdateSelection of the service, with its six positions.
pub function selected(e: jni.Env, service: jni.Object, was_start: i32, was_end: i32, start: i32, end: i32, composing_start: i32, composing_end: i32): () {
  call_super(e, service, "onUpdateSelection", "(IIIIII)V", [was_start as usize, was_end as usize, start as usize, end as usize, composing_start as usize, composing_end as usize]);
  let sent = send(e, Selected(start, end));
}

// The time from the last new configuration until the window hides, and
// the time until it shows again, in milliseconds.
const SETTLED: i32 = 500;

const HIDDEN: i32 = 100;

// The onConfigurationChanged of the service, with the new Configuration.
pub function configured(e: jni.Env, service: jni.Object, config: jni.Object): () {
  call_super(e, service, "onConfigurationChanged", "(Landroid/content/res/Configuration;)V", [config.raw()]);
  later(e, service, CONCEAL, SETTLED);
}

// Calls the void method `name` of InputMethodService on `service`.
function call_super(e: jni.Env, service: jni.Object, name: string, sig: string, values: usize[]): () {
  let class = jni.find_class(e, SERVICE_CLASS);
  if jni.check(e).is_err() {
    return;
  }
  let args = jni.jvalues(values);
  let done: usize = jni.call_nonvirtual_void_method_a(e, service, class.borrow(), jni.get_method_id(e, class.borrow(), name, sig), args);
  jni.free_args(args);
  let checked = jni.check(e).is_ok();
  let dropped: usize = jni.delete_local_class(e, class);
}

// Sends the command `what` to the Handler of the service after `wait`
// milliseconds, in the place of the same command that waits.
function later(e: jni.Env, service: jni.Object, what: i32, wait: i32): () {
  let table = table_from(e, service);
  if table == 0 as usize || word(table, HANDLER) == 0 as usize {
    return;
  }
  let removed = jni.call_void(e, object_at(table, HANDLER), "removeMessages", "(I)V", [what as usize]);
  let sent = call_flag(e, object_at(table, HANDLER), "sendEmptyMessageDelayed", "(IJ)Z", [what as usize, wait as usize]);
}

// The onDestroy of the service: the loop gets Destroyed, the references of
// the table go, the onDestroy of InputMethodService runs, and the loop is
// free to end.
pub function destroyed(e: jni.Env, service: jni.Object): () {
  let table = table_from(e, service);
  if table != 0 as usize {
    drop_window(e, table);
    let sent = send(e, Destroyed);
    drop_tree(e, table);
    drop_ref(e, table, VIEW);
    drop_ref(e, table, HANDLER);
    drop_ref(e, table, SERVICE);
  }
  call_super(e, service, "onDestroy", "()V", []);
  android.hold_loop(e, android.HOLDER_IME, false);
}
```

### `the view`

A size of `onMeasure` has its mode in its two high bits. The view takes the width that its parent gives, and the height of `input_view` at the density of the display at that time.

```fern
<<the view>>=
const SIZE_MASK: i32 = 0x3fffffff;

// The table of the view `view`, or 0 when `view` is not the view that
// `input_view` made last.
function table_for(e: jni.Env, view: jni.Object): usize {
  let table = table_from(e, view);
  if table == 0 as usize || word(table, VIEW) == 0 as usize {
    return 0 as usize;
  }
  if jni.is_same_object(e, object_at(table, VIEW), view) == 0 {
    return 0 as usize;
  }
  table
}

// The window of the surface of `holder`, which the caller holds, or 0.
function window_of(e: jni.Env, holder: jni.Object): usize {
  let surface = jni.call_object(e, holder, "getSurface", "()Landroid/view/Surface;", []);
  if jni.check(e).is_err() || surface.is_null() {
    return 0 as usize;
  }
  let window: usize = c_window_from_surface(e, surface.raw());
  let dropped: usize = jni.delete_local_ref(e, surface);
  window
}

// The surfaceCreated of the view.
pub function surface_created(e: jni.Env, view: jni.Object, holder: jni.Object): () {
  let table = table_for(e, view);
  if table == 0 as usize {
    return;
  }
  drop_window(e, table);
  let window = window_of(e, holder);
  if window == 0 as usize {
    return;
  }
  set_word(table, WINDOW, window);
  let sent = send(e, SurfaceCreated(unsafe { android.window_from_raw(window) }));
}

// The surfaceChanged of the view, with the new size of the surface.
pub function surface_changed(e: jni.Env, view: jni.Object, holder: jni.Object, format: i32, width: i32, height: i32): () {
  let table = table_for(e, view);
  if table == 0 as usize || word(table, WINDOW) == 0 as usize {
    return;
  }
  let sent = send(e, SurfaceChanged(unsafe { android.window_from_raw(word(table, WINDOW)) }, width, height));
}

// The surfaceDestroyed of the view. It returns after the step of the loop
// for the event, and then the window is gone.
pub function surface_destroyed(e: jni.Env, view: jni.Object, holder: jni.Object): () {
  let table = table_for(e, view);
  if table != 0 as usize {
    drop_window(e, table);
  }
}

// The onMeasure of the view.
pub function measured(e: jni.Env, view: jni.Object, width_spec: i32, height_spec: i32): () {
  let table = table_from(e, view);
  let height = 0 as usize;
  if table != 0 as usize && word(table, SERVICE) != 0 as usize {
    let keys = (word(table, HEIGHT) as i32) as f32 * density(e, object_at(table, SERVICE));
    height = (keys as i32) as usize + word(table, BELOW);
  }
  let set = jni.call_void(e, view, "setMeasuredDimension", "(II)V", [(width_spec & SIZE_MASK) as usize, height]);
}

// The onApplyWindowInsets of the view, with its WindowInsets. It gives the
// same insets. When the height of the system bar at the bottom changes,
// the view gets a new height and the loop gets `Inset`. The loop also gets
// it for each new view, because the table lives longer than the loop.
pub function insets(e: jni.Env, view: jni.Object, given: jni.Object): usize {
  let table = table_for(e, view);
  if table == 0 as usize || given.is_null() {
    return given.raw();
  }
  let class = jni.get_object_class(e, given);
  let none = jni.jvalue_alloc(0);
  let bottom: i32 = jni.call_int_method_a(e, given, jni.get_method_id(e, class.borrow(), "getSystemWindowInsetBottom", "()I"), none);
  jni.free_args(none);
  let dropped: usize = jni.delete_local_class(e, class);
  if jni.check(e).is_err() || bottom < 0 {
    return given.raw();
  }
  let changed = bottom as usize != word(table, BELOW);
  if !changed && word(table, TOLD) != 0 as usize {
    return given.raw();
  }
  if changed {
    set_word(table, BELOW, bottom as usize);
    // Android ignores a request for a layout in the layout that gives the insets.
    later(e, object_at(table, SERVICE), LAYOUT, 0);
  }
  set_word(table, TOLD, if send(e, Inset(bottom)) { 1 as usize } else { 0 as usize });
  given.raw()
}

// The onTouchEvent of the view, with its MotionEvent. It gives 1: the view
// takes each touch.
pub function touched(e: jni.Env, view: jni.Object, motion: jni.Object): u8 {
  if table_for(e, view) == 0 as usize {
    return 1u8;
  }
  if let Some((action, index, pointers)) = android.motion_touch(e, motion) {
    let sent = send(e, Touched(action, index, pointers));
  }
  1u8
}
```

### `the main thread`

`message` runs on the main thread, in the native `handleMessage` of the service. The object of `COMMIT` and of `COMPOSE` is the text as a Java string. The number of `DELETE` has two counts. The count before the cursor is in its high 16 bits, and the count after the cursor is in its low 16 bits.

The number of `BEFORE` is the most characters to give. The object of `ITEMS` is the items of the tree for an accessibility service, as `tree_text` gives them. The object of `REPLACE` is a line of numbers, as `replace` makes it, and then the new text. The number of `EDIT` is the id of a command of the menu of the editor, for `performContextMenuAction`. The number of `KEY` is the key code, and the service sends that key with `sendDownUpKeyEvents`.

The text of `commitText` and of `setComposingText` goes with the cursor position 1, which puts the cursor after the text.

```fern
<<the main thread>>=
const COMMIT: i32 = 1;

const COMPOSE: i32 = 2;

const FINISH: i32 = 3;

const DELETE: i32 = 4;

const ASK_BEFORE: i32 = 5;

const HIDE: i32 = 6;

const ACT: i32 = 7;

const KEY: i32 = 8;

const TAP: i32 = 9;

const RESIZE: i32 = 10;

const EDIT: i32 = 11;

const CONCEAL: i32 = 12;

const REVEAL: i32 = 13;

const SOUND: i32 = 14;

const BAR: i32 = 15;

const LAYOUT: i32 = 16;

const ITEMS: i32 = 17;

const ERASE: i32 = 18;

const REPLACE: i32 = 19;

// The most UTF-16 code units before the cursor that `erase` reads.
const ERASE_UNITS: i32 = 64;

// KeyEvent.KEYCODE_DEL.
const KEY_DELETE: i32 = 67;

// WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS.
const LIGHT_BAR: i32 = 16;

// View.VISIBLE and View.INVISIBLE.
const VISIBLE: i32 = 0;

const INVISIBLE: i32 = 4;

// HapticFeedbackConstants.KEYBOARD_TAP.
const KEYBOARD_TAP: i32 = 3;

const CONNECTION: string = "()Landroid/view/inputmethod/InputConnection;";

const SET_TEXT: string = "(Ljava/lang/CharSequence;I)Z";

// Calls the boolean method `name` of `obj`. It is false when the method
// gives false or throws.
function call_flag(e: jni.Env, obj: jni.Object, name: string, sig: string, values: usize[]): bool {
  let args = jni.jvalues(values);
  let class = jni.get_object_class(e, obj);
  let got: i32 = jni.call_boolean_method_a(e, obj, jni.get_method_id(e, class.borrow(), name, sig), args);
  jni.free_args(args);
  let dropped: usize = jni.delete_local_class(e, class);
  jni.check(e).is_ok() && got != 0
}

// The text of the CharSequence `seq`, or "" for null and after a throw.
function text_of(e: jni.Env, seq: jni.Local): string {
  if jni.check(e).is_err() || seq.is_null() {
    return "";
  }
  let text = jni.call_object(e, seq.object(), "toString", "()Ljava/lang/String;", []);
  if jni.check(e).is_err() || text.is_null() {
    return "";
  }
  jni.string_of(e, text.object())
}

// The text before the cursor of the editor of `ic`, at most `n`
// characters, or "".
function text_before(e: jni.Env, ic: jni.Object, n: i32): string {
  text_of(e, jni.call_object(e, ic, "getTextBeforeCursor", "(II)Ljava/lang/CharSequence;", [n as usize, 0 as usize]))
}

// The number of UTF-16 code units of the last character of `text`: its
// last grapheme cluster. It is 0 for "".
pub function last_units(text: string): i32 {
  let start = 0;
  let at = 0;
  while at < text.len() {
    start = at;
    at = unicode.grapheme_end(text, at).unwrap_or(at).max(at + 1);
  }
  units(text, start)
}

// The number of UTF-16 code units of `text` from the byte `start`.
function units(text: string, start: i32): i32 {
  let b = text.as_bytes();
  let n = 0;
  for k in start..b.len() {
    n += if b[k] >= 240u8 { 2 } else if b[k] >= 128u8 && b[k] < 192u8 { 0 } else { 1 };
  }
  n
}

// Removes the selected text of the editor of `ic`, or else the last
// character before its cursor. Each call is in the order of the commands,
// so the next `ask_before` gets the text after it. The editor gets the
// Delete key when it gives no text before the cursor.
function erase_one(e: jni.Env, service: jni.Object, ic: jni.Local): () {
  if ic.is_null() || erased_text(e, ic.object()) {
    return;
  }
  let pressed = jni.call_void(e, service, "sendDownUpKeyEvents", "(I)V", [KEY_DELETE as usize]);
}

// Tells if the editor of `ic` gave a selection or a character to remove.
function erased_text(e: jni.Env, ic: jni.Object): bool {
  let selected = text_of(e, jni.call_object(e, ic, "getSelectedText", "(I)Ljava/lang/CharSequence;", [0 as usize]));
  if selected.len() > 0 {
    let kept = call_flag(e, ic, "finishComposingText", "()Z", []);
    return call_flag(e, ic, "commitText", SET_TEXT, [jni.new_string(e, "").raw(), 1 as usize]);
  }
  let n = last_units(text_before(e, ic, ERASE_UNITS));
  n > 0 && call_flag(e, ic, "deleteSurroundingText", "(II)Z", [n as usize, 0 as usize])
}

// The cursor of the editor of `ic`, in UTF-16 code units from the start of
// its text. It is -1 when the editor does not tell it or has a selection.
function cursor_of(e: jni.Env, ic: jni.Object): i32 {
  let class = jni.find_class(e, "android/view/inputmethod/ExtractedTextRequest");
  if jni.check(e).is_err() || class.is_null() {
    return -1;
  }
  let none = jni.jvalue_alloc(0);
  let request = jni.new_object_a(e, class.borrow(), jni.get_method_id(e, class.borrow(), "<init>", "()V"), none);
  jni.free_args(none);
  if jni.check(e).is_err() || request.is_null() {
    return -1;
  }
  let got = jni.call_object(e, ic, "getExtractedText", "(Landroid/view/inputmethod/ExtractedTextRequest;I)Landroid/view/inputmethod/ExtractedText;", [request.raw(), 0 as usize]);
  if jni.check(e).is_err() || got.is_null() {
    return -1;
  }
  let of = jni.get_object_class(e, got.object());
  let place = (name: string): i32 => jni.get_int_field(e, got.object(), jni.get_field_id(e, of.borrow(), name, "I"));
  let start = place("selectionStart");
  let same = start == place("selectionEnd");
  let from = place("startOffset");
  if jni.check(e).is_ok() && same && start >= 0 && from >= 0 { from + start } else { -1 }
}

// Does the change `order` of `replace` in the editor of `ic`.
function replace_text(e: jni.Env, ic: jni.Object, order: string): () {
  let Some(end) = order.index_of("\n") else {
    return;
  };
  let (head, rest) = order.split_at(end);
  let numbers = head.split(" ").map((s: string): i32 => s.parse[i32]().unwrap_or(0));
  if numbers.len() != 3 {
    return;
  }
  let whole = rest.split_at(1).1;
  let (stays, live) = whole.split_at(numbers[2]);
  let begun = call_flag(e, ic, "beginBatchEdit", "()Z", []);
  let at = cursor_of(e, ic) - numbers[0] - numbers[1];
  if at >= 0 && call_flag(e, ic, "setComposingRegion", "(II)Z", [at as usize, (at + numbers[0] + numbers[1]) as usize]) {
    let put = call_flag(e, ic, "setComposingText", SET_TEXT, [jni.new_string(e, whole).raw(), 1 as usize]);
    let mid = at + units(stays, 0);
    if live.len() > 0 {
      let marked = call_flag(e, ic, "setComposingRegion", "(II)Z", [mid as usize, (mid + units(live, 0)) as usize]);
    } else {
      let kept = call_flag(e, ic, "finishComposingText", "()Z", []);
    }
  } else {
    let cleared = call_flag(e, ic, "commitText", SET_TEXT, [jni.new_string(e, "").raw(), 1 as usize]);
    let gone = call_flag(e, ic, "deleteSurroundingText", "(II)Z", [numbers[0] as usize, 0 as usize]);
    let put = call_flag(e, ic, "commitText", SET_TEXT, [jni.new_string(e, stays).raw(), 1 as usize]);
    if live.len() > 0 {
      let back = call_flag(e, ic, "setComposingText", SET_TEXT, [jni.new_string(e, live).raw(), 1 as usize]);
    }
  }
  let ended = call_flag(e, ic, "endBatchEdit", "()Z", []);
}

// The Window of `service`, or null.
function service_window(e: jni.Env, service: jni.Object): jni.Local {
  let dialog = jni.call_object(e, service, "getWindow", "()Landroid/app/Dialog;", []);
  if jni.check(e).is_err() || dialog.is_null() {
    return unsafe { jni.local_from_raw(0 as usize) };
  }
  let window = jni.call_object(e, dialog.object(), "getWindow", "()Landroid/view/Window;", []);
  if jni.check(e).is_err() { unsafe { jni.local_from_raw(0 as usize) } } else { window }
}

// Asks for a new layout of the view of the keys.
function lay_out(e: jni.Env, service: jni.Object): () {
  let table = table_from(e, service);
  if table != 0 as usize && word(table, VIEW) != 0 as usize {
    let asked = jni.call_void(e, object_at(table, VIEW), "requestLayout", "()V", []);
  }
}

// Tells Android whether the window of `service` is light below the keys.
// Android 10 and earlier do not have the class.
function shade(e: jni.Env, service: jni.Object, light: bool): () {
  let class = jni.find_class(e, "android/view/WindowInsetsController");
  if jni.check(e).is_err() || class.is_null() {
    return;
  }
  let window = service_window(e, service);
  if window.is_null() {
    return;
  }
  let bars = jni.call_object(e, window.object(), "getInsetsController", "()Landroid/view/WindowInsetsController;", []);
  if jni.check(e).is_err() || bars.is_null() {
    return;
  }
  let set = jni.call_void(e, bars.object(), "setSystemBarsAppearance", "(II)V", [(if light { LIGHT_BAR } else { 0 }) as usize, LIGHT_BAR as usize]);
}

// The view that has the whole window of `service`, or null.
function decor(e: jni.Env, service: jni.Object): jni.Local {
  let window = service_window(e, service);
  if window.is_null() {
    return unsafe { jni.local_from_raw(0 as usize) };
  }
  let view = jni.call_object(e, window.object(), "getDecorView", "()Landroid/view/View;", []);
  if jni.check(e).is_err() { unsafe { jni.local_from_raw(0 as usize) } } else { view }
}

// Gives the window of `service` the visibility `to`. It is false when the
// visibility is not `from`, as when Android hid the window itself.
function turn(e: jni.Env, service: jni.Object, from: i32, to: i32): bool {
  let view = decor(e, service);
  if view.is_null() {
    return false;
  }
  let class = jni.get_object_class(e, view.object());
  let none = jni.jvalue_alloc(0);
  let now: i32 = jni.call_int_method_a(e, view.object(), jni.get_method_id(e, class.borrow(), "getVisibility", "()I"), none);
  jni.free_args(none);
  if jni.check(e).is_err() || now != from {
    return false;
  }
  jni.call_void(e, view.object(), "setVisibility", "(I)V", [to as usize])
}

// The volume of a sound effect that the phone selects.
const SYSTEM_VOLUME: f32 = -1.0f32;

// Runs the command `m` of the service.
function run(e: jni.Env, service: jni.Object, m: handler.Command): () {
  if m.what == CONCEAL {
    if turn(e, service, VISIBLE, INVISIBLE) {
      later(e, service, REVEAL, HIDDEN);
    }
    return;
  }
  if m.what == REVEAL {
    let shown = turn(e, service, INVISIBLE, VISIBLE);
    return;
  }
  if m.what == HIDE {
    let hidden = jni.call_void(e, service, "requestHideSelf", "(I)V", [0 as usize]);
    return;
  }
  if m.what == LAYOUT {
    lay_out(e, service);
    return;
  }
  if m.what == ITEMS {
    give_items(e, table_from(e, service), jni.string_of(e, m.obj.object()));
    return;
  }
  if m.what == BAR {
    shade(e, service, m.arg != 0);
    return;
  }
  if m.what == KEY {
    let pressed = jni.call_void(e, service, "sendDownUpKeyEvents", "(I)V", [m.arg as usize]);
    return;
  }
  if m.what == TAP {
    let table = table_from(e, service);
    if table != 0 as usize && word(table, VIEW) != 0 as usize {
      let felt = call_flag(e, object_at(table, VIEW), "performHapticFeedback", "(I)Z", [KEYBOARD_TAP as usize]);
    }
    return;
  }
  if m.what == SOUND {
    let manager = jni.call_object(e, service, "getSystemService", "(Ljava/lang/String;)Ljava/lang/Object;", [jni.new_string(e, "audio").raw()]);
    if jni.check(e).is_ok() && !manager.is_null() {
      let played = jni.call_void(e, manager.object(), "playSoundEffect", "(IF)V", [m.arg as usize, f32_bits(SYSTEM_VOLUME) as usize]);
    }
    return;
  }
  if m.what == RESIZE {
    let table = table_from(e, service);
    if table != 0 as usize && word(table, VIEW) != 0 as usize {
      set_word(table, HEIGHT, m.arg as usize);
      lay_out(e, service);
    }
    return;
  }
  let ic = jni.call_object(e, service, "getCurrentInputConnection", CONNECTION, []);
  if jni.check(e).is_err() {
    ic = unsafe { jni.local_from_raw(0 as usize) };
  }
  if m.what == ASK_BEFORE {
    let sent = send(e, Before(if ic.is_null() { "" } else { text_before(e, ic.object(), m.arg) }));
    return;
  }
  if m.what == ERASE {
    erase_one(e, service, ic);
    return;
  }
  if m.what == REPLACE && !ic.is_null() && !m.obj.is_null() {
    replace_text(e, ic.object(), jni.string_of(e, m.obj.object()));
    return;
  }
  if !ic.is_null() {
    change_field(e, ic.object(), m);
  }
}

// Runs a command that changes the text field of the input connection `ic`.
function change_field(e: jni.Env, ic: jni.Object, m: handler.Command): () {
  if m.what == COMMIT && !m.obj.is_null() {
    let done = call_flag(e, ic, "commitText", SET_TEXT, [m.obj.raw(), 1 as usize]);
  } else if m.what == COMPOSE && !m.obj.is_null() {
    let done = call_flag(e, ic, "setComposingText", SET_TEXT, [m.obj.raw(), 1 as usize]);
  } else if m.what == FINISH {
    let done = call_flag(e, ic, "finishComposingText", "()Z", []);
  } else if m.what == DELETE {
    let done = call_flag(e, ic, "deleteSurroundingText", "(II)Z", [(m.arg >> 16) as usize, (m.arg & 0xffff) as usize]);
  } else if m.what == ACT {
    let done = call_flag(e, ic, "performEditorAction", "(I)Z", [m.arg as usize]);
  } else if m.what == EDIT {
    let done = call_flag(e, ic, "performContextMenuAction", "(I)Z", [m.arg as usize]);
  }
}

// The handleMessage of the service, on the main thread: it runs one
// command of the loop. It gives 1, as the message needs no other handler.
pub function message(e: jni.Env, service: jni.Object, msg: jni.Object): u8 {
  if !jni.push_local_frame(e, 16) {
    return 1u8;
  }
  defer jni.pop_local_frame(e, jni.null());
  if let Ok(m) = handler.command(e, msg) {
    run(e, service, m);
  }
  1u8
}
```

### `the loop`

```fern
<<the loop>>=
const MOST: i32 = 32767;

// Sends the command `what` with the number `arg` and the text `text` to
// the Handler of the service class `class_name`. `texted` tells that the
// command has a text.
function command(ctx: android.App, class_name: string, what: i32, arg: i32, texted: bool, text: string): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 16) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  let class = jni.load_class(e, android.activity_object(ctx), class_name);
  if jni.check(e).is_err() || class.is_null() {
    return false;
  }
  let table = table_of(e, class.borrow(), false);
  if table == 0 as usize {
    return false;
  }
  let h = handler.Handler { held: unsafe { jni.global_from_raw(word(table, HANDLER)) } };
  if !h.live() {
    return false;
  }
  let obj = unsafe { jni.local_from_raw(0 as usize) };
  if texted {
    obj = jni.new_string(e, text);
    if jni.check(e).is_err() || obj.is_null() {
      return false;
    }
  }
  h.send(e, what, arg, obj.object())
}

// Puts `text` at the cursor of the editor, in the place of the composing
// text when the editor has one. `class_name` is the service class, such as
// "dev.example.Keys".
pub function commit(ctx: android.App, class_name: string, text: string): bool {
  command(ctx, class_name, COMMIT, 0, true, text)
}

// Makes `text` the composing text of the editor.
pub function compose(ctx: android.App, class_name: string, text: string): bool {
  command(ctx, class_name, COMPOSE, 0, true, text)
}

// Makes the composing text of the editor stay as it is.
pub function finish(ctx: android.App, class_name: string): bool {
  command(ctx, class_name, FINISH, 0, false, "")
}

// Removes `before` characters before the cursor and `after` characters
// after it.
pub function delete(ctx: android.App, class_name: string, before: i32, after: i32): bool {
  command(ctx, class_name, DELETE, before.max(0).min(MOST) << 16 | after.max(0).min(MOST), false, "")
}

// Removes the composing text of `live` characters and the `before`
// characters before it. Then `text` goes in as text that stays, and
// `composed` as the composing text after it. The counts are of UTF-16 code
// units. The screen shows the change in one step.
pub function replace(ctx: android.App, class_name: string, before: i32, live: i32, text: string, composed: string): bool {
  let head = [before.max(0), live.max(0), text.len()].map((n: i32): string => n.to_string()).join(" ");
  command(ctx, class_name, REPLACE, 0, true, head + "\n" + text + composed)
}

// Removes the selection of the editor, or else the whole character before
// the cursor: an emoji of some code points goes as one. `delete` counts
// UTF-16 code units, so it can cut such a character.
pub function erase(ctx: android.App, class_name: string): bool {
  command(ctx, class_name, ERASE, 0, false, "")
}

// Sends the editor a press and a release of the key with the Android key
// code `code`. The editor moves its cursor or changes its text at a later
// time, so an `ask_before` after `key` can give the text from before the
// key.
pub function key(ctx: android.App, class_name: string, code: i32): bool {
  command(ctx, class_name, KEY, code, false, "")
}

// Makes the phone give the short vibration of a key of a keyboard. The
// phone gives none when the person has the vibration of touches off.
pub function tap(ctx: android.App, class_name: string): bool {
  command(ctx, class_name, TAP, 0, false, "")
}

// The sound of a key of a keyboard.
@derive(cmp.Eq)
pub enum Sound { KeySound, SpaceSound, DeleteSound, EnterSound }

// The FX_KEYPRESS_ value of `AudioManager` for `s`.
function effect_of(s: Sound): i32 {
  match s {
    KeySound => 5,
    SpaceSound => 6,
    DeleteSound => 7,
    EnterSound => 8,
  }
}

// Plays the sound `s` of a key of a keyboard, also when the person has the
// sound of touches off. An app thus gives its own setting.
pub function sound(ctx: android.App, class_name: string, s: Sound): bool {
  command(ctx, class_name, SOUND, effect_of(s), false, "")
}

// Gives the view of the keys the height `height_dp` in dp. The loop gets
// `SurfaceChanged` when the view has its new size.
pub function resize(ctx: android.App, class_name: string, height_dp: i32): bool {
  command(ctx, class_name, RESIZE, height_dp.max(1), false, "")
}

// A command of the menu of an editor.
@derive(cmp.Eq)
pub enum Edit { SelectAll, Cut, Copy, Paste, Undo, Redo }

// The value of `android.R.id` for `c`.
function menu_id(c: Edit): i32 {
  match c {
    SelectAll => 16908319,
    Cut => 16908320,
    Copy => 16908321,
    Paste => 16908322,
    Undo => 16908338,
    Redo => 16908339,
  }
}

// Makes the editor do the command `c` of its menu.
pub function edit(ctx: android.App, class_name: string, c: Edit): bool {
  command(ctx, class_name, EDIT, menu_id(c), false, "")
}

// Does the action `a` of the editor, as its `action` gives it.
pub function act(ctx: android.App, class_name: string, a: Action): bool {
  command(ctx, class_name, ACT, action_code(a), false, "")
}

// Asks for the text before the cursor, at most `n` characters. The answer
// comes as a Before event.
pub function ask_before(ctx: android.App, class_name: string, n: i32): bool {
  command(ctx, class_name, ASK_BEFORE, n.max(0), false, "")
}

// Tells Android that the view is light below the keys, or dark. The
// buttons of the system there then have a color that is clear on it.
pub function light_bar(ctx: android.App, class_name: string, light: bool): bool {
  command(ctx, class_name, BAR, if light { 1 } else { 0 }, false, "")
}

// Closes the keys.
pub function hide(ctx: android.App, class_name: string): bool {
  command(ctx, class_name, HIDE, 0, false, "")
}
```

### `accessibility`

`std/android/ime/access` gives an accessibility service the tree of the keys, and it uses these functions. The loop sends the items as one text through the `Handler`. The main thread keeps them in a tree of `std/android`, which the first items make. The class of the object that gives the nodes holds the address of the table, as the view class does.

```fern
<<accessibility>>=
const FIELD: string = "\x1f";

const RECORD: string = "\x1e";

const NODES_CLASS: string = "dev.fern.android.KeyTree";

// The items `items` as one text, and `tree_items` reads that text.
pub(package) function tree_text(items: android.AccessItem[]): string {
  let out: string[] = [];
  for it in items {
    let numbers = [it.id, it.x, it.y, it.w, it.h, it.actions].map((n: i32): string => n.to_string());
    out = out.append(numbers.append(it.text).join(FIELD));
  }
  out.join(RECORD)
}

pub(package) function tree_items(text: string): android.AccessItem[] {
  let out: android.AccessItem[] = [];
  for line in text.split(RECORD) {
    let parts = line.split(FIELD);
    if parts.len() != 7 {
      continue;
    }
    let n = parts.take(6).map((p: string): i32 => p.parse[i32]().unwrap_or(0));
    out = out.append(android.AccessItem { id: n[0], x: n[1], y: n[2], w: n[3], h: n[4], text: parts[6].to_owned(), actions: n[5] });
  }
  out
}

pub(package) function send_items(ctx: android.App, class_name: string, items: android.AccessItem[]): bool {
  command(ctx, class_name, ITEMS, 0, true, tree_text(items))
}

// Gives the tree of the keys the items of `text`. The first items make the
// tree, when the app has the class that gives the nodes.
function give_items(e: jni.Env, table: usize, text: string): () {
  if table == 0 as usize || word(table, VIEW) == 0 as usize {
    return;
  }
  if word(table, TREE) == 0 as usize {
    let class = jni.load_class(e, object_at(table, SERVICE), NODES_CLASS);
    if jni.check(e).is_err() || class.is_null() {
      return;
    }
    let set: usize = jni.set_static_long_field(e, class.borrow(), jni.get_static_field_id(e, class.borrow(), "fern", "J"), table);
    let none = jni.jvalue_alloc(0);
    let nodes = jni.new_object_a(e, class.borrow(), jni.get_method_id(e, class.borrow(), "<init>", "()V"), none);
    jni.free_args(none);
    if jni.check(e).is_err() || nodes.is_null() {
      return;
    }
    set_word(table, TREE, android.new_tree(word(table, SERVICE), jni.new_global_ref(e, object_at(table, VIEW)), jni.new_global_ref(e, nodes.object()), true));
  }
  android.set_tree(e, word(table, TREE), tree_items(text));
}

function drop_tree(e: jni.Env, table: usize): () {
  if word(table, TREE) != 0 as usize {
    android.free_tree(e, word(table, TREE));
    set_word(table, TREE, 0 as usize);
  }
}

// The tree of the class of `obj`, the view or the object that gives the
// nodes, or 0.
pub(package) function tree_of(e: jni.Env, obj: jni.Object): usize {
  let table = table_from(e, obj);
  if table == 0 as usize { 0 as usize } else { word(table, TREE) }
}

// The onHoverEvent of the view `view`. An accessibility service sends the
// finger that explores the keys as a pointer that hovers.
pub(package) function hovered(e: jni.Env, view: jni.Object, motion: jni.Object): bool {
  let at = tree_of(e, view);
  let Some((action, _, pointers)) = android.motion_touch(e, motion) else {
    return false;
  };
  if at == 0 as usize || pointers.len() == 0 {
    return false;
  }
  // 7 is ACTION_HOVER_MOVE, 9 is ACTION_HOVER_ENTER, and 10 is
  // ACTION_HOVER_EXIT.
  if action == 10 {
    android.leave_tree(at, e);
  } else if action == 7 || action == 9 {
    let p = pointers[0].samples[0];
    android.hover_tree(at, e, p.x as i32, p.y as i32);
  }
  true
}

// The action `action` of the service on the item `id`. A click goes to the
// loop as `Acted`.
pub(package) function acted(e: jni.Env, nodes: jni.Object, id: i32, action: i32, args: usize): bool {
  let at = tree_of(e, nodes);
  if !android.tree_clicks(at, id, action) {
    return android.tree_action(at, e, id, action, args);
  }
  // The step of the loop can end the view, and its tree.
  android.tree_clicked(at, e, id, action);
  send(e, Acted(id, action))
}
```
