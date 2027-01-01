# Android Quick Settings tiles

This module gives the callbacks of a Quick Settings tile to the loop of an app of `std/android`. It also lets the loop change what the tile shows.

## Model

The app declares a @jni class that extends `android.service.quicksettings.TileService`. `fern -apk` declares that service with the permission and the intent filter of a tile. Each native method of the class calls the function of this module for it:

| Java method | Function |
|---|---|
| `void onTileAdded()` | `added` |
| `void onTileRemoved()` | `removed` |
| `void onStartListening()` | `listening` |
| `void onStopListening()` | `stopped` |
| `void onClick()` | `clicked` |
| `void onDestroy()` | `destroyed` |

Android binds the service while no activity of the app runs. So `added`, `removed` and `listening` start the loop of the app with no activity, or hold the live loop. `destroyed` lets the loop go, and then it calls the `onDestroy` of `TileService`.

Android can call `onTileAdded`, `onTileRemoved` or `onStartListening` after the `onDestroy` of the same service, when the message of the callback came first. No second `onDestroy` follows. So a callback of a destroyed service starts no loop and holds no loop. `added` and `removed` still send their event to a live loop. `listening` sends none, because no `Stopped` event can follow it.

`event` gives the event of this module in an event of the loop. Android shows the tile from `Listening` to `Stopped`. `Listening` carries the `Tile`, and `show` gives it a `Look`: a state, a label and a subtitle. The loop can call `show` again at each `Clicked` event, or when the state of the app changes. At `Stopped`, the loop calls `release`.

A tile that is `Active` has the colour of a control that is on. A tile that is `Unavailable` takes no clicks. A label of "" shows the label of the app. The subtitle shows from Android 10, and "" shows none.

`toggled` gives the state after a click on a tile that is on or off.

A tile can also be a button that opens the app. Then the class has only the `onClick` method, and that method calls `open`. `open` closes the panel and starts the first activity of the app with an action. The app reads that action with `std/android/intents`. Such a tile starts no loop, and it shows its label and its icon with no call of `show`.

## Contracts

`added`, `removed`, `listening`, `stopped`, `clicked`, `destroyed` and `open` run on the main thread, in the native methods of the app. Call each other function on the loop thread.

Each `Listening` event holds a global reference to the tile until `release`. Call `release` one time for each `Listening` event, and do not use the `Tile` after that.

The kinds 54 to 58 of `Posted` events belong to this module.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<the service>>

<<the loop>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module gives the callbacks of a Quick Settings tile to the loop of
// the app, and changes what the tile shows.
import "std/android";
import "std/android/tile/bindings";
import "std/jni";
import "std/log";
```

### `events`

`Listening` carries a global reference to the `android.service.quicksettings.Tile` as its argument. Each other event has the argument 0.

```fern
<<events>>=
const ADDED: i32 = 54;

const REMOVED: i32 = 55;

const LISTENING: i32 = 56;

const STOPPED: i32 = 57;

const CLICKED: i32 = 58;

// The tile that Android shows.
pub struct Tile { held: jni.Global }

// `Added` and `Removed` tell that a person put the tile in the Quick
// Settings panel, or took it out. Android shows the tile from `Listening`
// to `Stopped`.
pub enum Event { Added, Removed, Listening(Tile), Stopped, Clicked }

// The event of this module in the event `e` of the loop, or None.
pub function event(e: android.Event): Option[Event] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if kind == ADDED {
    return Some(Added);
  }
  if kind == REMOVED {
    return Some(Removed);
  }
  if kind == LISTENING {
    return Some(Listening(Tile { held: unsafe { jni.global_from_raw(arg) } }));
  }
  if kind == STOPPED {
    return Some(Stopped);
  }
  if kind == CLICKED {
    return Some(Clicked);
  }
  None
}

// A tile that is `Unavailable` takes no clicks. A tile that is `Active` has
// the colour of a control that is on.
pub enum State { Unavailable, Inactive, Active }

// What the tile shows. A label of "" shows the label of the app, and a
// subtitle of "" shows none.
pub struct Look { state: State, label: string, subtitle: string }

// Tile.STATE_UNAVAILABLE, STATE_INACTIVE or STATE_ACTIVE for `s`.
pub function state_code(s: State): i32 {
  match s {
    Unavailable => 0,
    Inactive => 1,
    Active => 2,
  }
}

// The state after a click: `Active` and `Inactive` change places.
pub function toggled(s: State): State {
  match s {
    Unavailable => Unavailable,
    Inactive => Active,
    Active => Inactive,
  }
}
```

### `the service`

A callback can be the first call into a new process. Each callback that can come first starts the loop. A `Listening` event that no loop takes deletes the reference that it made.

```fern
<<the service>>=
// Starts a local frame, or is false when an exception waits or the frame
// cannot start.
function begin(e: jni.Env): bool {
  if e.is_null() {
    return false;
  }
  let pending = jni.exception_occurred(e);
  if !pending.is_null() {
    jni.delete_local_ref(e, pending);
    return false;
  }
  if !jni.push_local_frame(e, 16) {
    return false;
  }
  true
}

function end(e: jni.Env): () {
  jni.pop_local_frame(e, jni.null());
}

// Starts the loop of the app with no activity, or holds the live loop,
// until `destroyed`. It is false for a service after its onDestroy, which
// holds no loop.
function hold(e: jni.Env, service: jni.Object, thread_main: usize): bool {
  if android.service_ended(e, service) {
    return false;
  }
  android.start_alone(e, service, thread_main, android.HOLDER_TILE);
  true
}

// The onTileAdded of the service. `thread_main` is the entry of the loop
// of the app, as `launch.start` takes it.
pub unsafe function added(e: jni.Env, service: jni.Object, thread_main: usize): () {
  let held = hold(e, service, thread_main);
  let sent = android.tell(e, ADDED, 0 as usize);
}

// The onTileRemoved of the service.
pub unsafe function removed(e: jni.Env, service: jni.Object, thread_main: usize): () {
  let held = hold(e, service, thread_main);
  let sent = android.tell(e, REMOVED, 0 as usize);
}

// A global reference to the tile of the service, or 0.
function tile_of(e: jni.Env, service: jni.Object): jni.Global {
  if !begin(e) {
    return unsafe { jni.global_from_raw(0 as usize) };
  }
  defer end(e);
  let Ok(c) = bindings.tile_service_class(e) else {
    return unsafe { jni.global_from_raw(0 as usize) };
  };
  defer c.release(e);
  let Ok(t) = c.get_qs_tile(e, unsafe { bindings.tile_service_from_raw(service.raw()) }) else {
    return unsafe { jni.global_from_raw(0 as usize) };
  };
  if t.is_null() {
    return unsafe { jni.global_from_raw(0 as usize) };
  }
  jni.new_global_ref(e, t.object())
}

// The onStartListening of the service: Android shows the tile.
pub unsafe function listening(e: jni.Env, service: jni.Object, thread_main: usize): () {
  if !hold(e, service, thread_main) {
    return;
  }
  let held = tile_of(e, service);
  if held.is_null() {
    log.warn("tile: the service has no tile");
    return;
  }
  if !android.tell(e, LISTENING, held.raw()) {
    jni.delete_global_ref(e, held);
  }
}

// The onStopListening of the service.
pub function stopped(e: jni.Env): () {
  let sent = android.tell(e, STOPPED, 0 as usize);
}

// The onClick of the service.
pub function clicked(e: jni.Env): () {
  let sent = android.tell(e, CLICKED, 0 as usize);
}

// The onDestroy of the service: it lets the loop go, and calls the
// onDestroy of TileService.
pub function destroyed(e: jni.Env, service: jni.Object): () {
  android.end_service(e, service);
  android.hold_loop(e, android.HOLDER_TILE, false);
  let class = jni.find_class(e, "android/service/quicksettings/TileService");
  if jni.check(e).is_err() {
    return;
  }
  let done: usize = jni.call_nonvirtual_void_method_a(e, service, class.borrow(), jni.get_method_id(e, class.borrow(), "onDestroy", "()V"), jni.no_args());
  let checked = jni.check(e).is_ok();
  let dropped: usize = jni.delete_local_class(e, class);
}
```

Android 14 takes only a `PendingIntent` in `startActivityAndCollapse`. An earlier Android takes only an `Intent`.

```fern
<<the service>>=
// FLAG_IMMUTABLE and FLAG_UPDATE_CURRENT of PendingIntent.
const PENDING_FLAGS: i32 = 201326592;

// The number of the PendingIntent of `open`. std/android/widget uses the
// numbers below it.
const PENDING_OPEN: i32 = 256;

function opened(e: jni.Env, c: bindings.Classes, service: bindings.TileService, action: string): Result[bool, jni.JavaError] {
  let context = service.as_context();
  let manager = c.context.get_package_manager(e, context)?;
  if manager.is_null() {
    return Ok(false);
  }
  let launch = c.package_manager.get_launch_intent_for_package(e, manager, c.context.get_package_name(e, context)?)?;
  if launch.is_null() {
    return Ok(false);
  }
  let intent = c.intent.set_action(e, launch, action)?;
  if !c.tile_service.has_start_activity_and_collapse_pending_intent() {
    c.tile_service.start_activity_and_collapse_intent(e, service, intent)?;
    return Ok(true);
  }
  let pending = c.pending_intent.get_activity(e, context, PENDING_OPEN, intent, PENDING_FLAGS)?;
  c.tile_service.start_activity_and_collapse_pending_intent(e, service, pending)?;
  Ok(true)
}

// Closes the Quick Settings panel, and starts the first activity of the app
// with the action `action`. Call it in the onClick of the service. It is
// false when Android did not start the activity.
pub function open(e: jni.Env, service: jni.Object, action: string): bool {
  if !begin(e) {
    return false;
  }
  defer end(e);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  match opened(e, c, unsafe { bindings.tile_service_from_raw(service.raw()) }, action) {
    Ok(done) => {
      return done;
    },
    Err(err) => {
      log.warn("tile: the app did not open: " + err.message());
      return false;
    }
  }
}
```

### `the loop`

`Tile.setSubtitle` came with API level 29, so `shown` calls it only on a device that has it. For a Java null as the label, Android shows the label of the service. That is the label of the app.

```fern
<<the loop>>=
// Makes the tile `t` show `look`. It is false when Android did not get it.
pub function show(ctx: android.App, t: Tile, look: Look): bool {
  let e = android.env(ctx);
  if !begin(e) {
    return false;
  }
  defer end(e);
  let Ok(c) = bindings.tile_class(e) else {
    return false;
  };
  defer c.release(e);
  if let Err(err) = shown(e, c, t, look) {
    log.warn("tile: no update: " + err.message());
    return false;
  }
  true
}

// A Java string of `text`, or the Java null for "".
function text_or_null(e: jni.Env, text: string): Result[jni.Object, jni.JavaError] {
  if text.len() == 0 {
    return Ok(unsafe { jni.object_from_raw(0 as usize) });
  }
  Ok(unsafe { jni.object_from_raw(jni.checked_string(e, text)?.raw()) })
}

function shown(e: jni.Env, c: bindings.TileClass, t: Tile, look: Look): Result[(), jni.JavaError] {
  let tile = unsafe { bindings.tile_from_raw(t.held.raw()) };
  c.set_state(e, tile, state_code(look.state))?;
  c.set_label(e, tile, text_or_null(e, look.label)?)?;
  if c.has_set_subtitle() {
    c.set_subtitle(e, tile, text_or_null(e, look.subtitle)?)?;
  }
  c.update_tile(e, tile)
}

// Deletes the reference of the tile `t`. Do not use `t` after this call.
pub function release(ctx: android.App, t: Tile): () {
  jni.delete_global_ref(android.env(ctx), t.held);
}
```
