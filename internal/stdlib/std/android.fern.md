# Android NativeActivity apps

This module runs an Android app with no Java code, through `android.app.NativeActivity`.

## Model

NativeActivity loads the app library and calls its `ANativeActivity_onCreate` export on the UI thread. That export calls `start` of `std/android/launch`, which calls `start` of this module. `start` sets the activity callbacks and starts a loop thread. The callbacks run on the UI thread. Each callback sends an event to the loop thread through a pipe. Then it waits for the reply of the loop thread.

The loop thread runs `run`. `run` keeps the state of the app as an ordinary Fern value. It gives each event to the `step` function of the app. When `timeout` milliseconds go by with no event, it gives `Tick`.

When `timeout` gives 0, `run` gives `Tick` after the event that is ready, if one is. So an app that gives the time that is left to its next Tick gets that Tick while events come all the time.

The two threads take turns in the Fern code of the library: `__fern_busy` is a lock, and a C call gives it back. A thread that waits for the lock gets the next turn, so a loop thread that is busy does not keep the UI thread out.

The app draws the pixels itself: `lock` gives the frame of the window, `std/android/draw` draws rectangles and text on it, and `post` shows it. `request_frame` asks the display for its next frame, and the loop then gives `Vsync` to `step` at that vsync, so an app draws each frame of an animation at the time the display shows it. The window covers the whole screen, and `Insets` gives the parts at its edges that the system bars and the keyboard cover. `asset` reads a file that `fern -apk -apk-asset` put in the APK. `program_path` gives the executable of a program that `fern -apk -apk-program` put in the APK.

Other modules send their own events to the loop thread with `tell`, and the loop gives them to `step` as `Posted` events. `tell` sends to the live loop of the process, which `live_loop` names. `std/android/service` runs a foreground service, `std/android/p2p` uses Wi-Fi Direct, `std/android/focus` asks for the audio focus, and `std/android/noisy` tells when the headphones come out. Each one decodes its `Posted` events. A module whose Java object takes each call on the main thread sends its commands there with `std/android/handler`. An app that uses none of them does not carry their code.

`keep_alive` keeps the loop running after the Destroy of its activity. A music player keeps its loop alive while a track plays: then the loop gives the events of its media session and of its service to `step` with no window. A new activity of the app takes that loop over, and `start` starts no second loop.

An app can have more than one activity: each `[[android.activity]]` table of its `fern.toml` gives one more activity, with its own Java class. All the activities of the process have one loop, and one of them is in front of it. The loop gives `step` the events of the activity in front, and it drops the events of each other activity. The window, the input events, the text field, the insets and the accessibility tree are those of the activity in front, and `finish` ends that activity.

Another activity comes in front in three cases: Android makes a new activity of the app, an activity that is not in front gets its Start or its Resume, or the activity in front gets its Destroy while the loop has another activity. In the last case the newest of the other activities comes in front, and `step` gets no Destroy event. Each time, the loop first gives `WindowDestroyed` for the window that the old activity has. It also lets the input queue of that activity go. Then `step` gets `Posted(FRONT, 0)`, and `activity_name` gives the Java class of the activity that is now in front. An activity can come back in front with the window that it had. Then `WindowCreated` for that window comes after the `FRONT` event. The first activity of a loop gives no `FRONT` event. An activity that takes over a loop with no activity gives one. A loop keeps 8 activities that are not in front, and it finishes an activity that comes after them.

A service of the app can start the loop when no activity runs, such as the media browser that Android Auto binds, the Quick Settings tile of `std/android/tile`, the input method of `std/android/ime`, the card of `std/android/hce`, the VPN of `std/android/vpn`, or the overlay of `std/android/overlay`. `start_alone` starts a loop with no activity, or holds the live loop. The loop gives the events of the service to `step` with no window. `hold_loop` lets the loop go again. Each kind of service holds the loop with its own bit, such as `HOLDER_BROWSE`, so one service does not let go the loop that another one holds. A loop with no activity ends when neither the app nor a service keeps it. The engines of a live wallpaper of `std/android/wallpaper` send their events to that one loop too, and each event names its engine.

When the loop has no activity and the app does not keep it alive, `step` gets a last Destroy event, and `run` returns. Thus Destroy is always the last event of a loop. While the loop has no activity, `activity_object` gives the Application Context, and `detached` is true.

`density`, `screen_dp`, `night_mode`, `rtl_layout`, `font_scale`, `languages` and `battery_saver` read the system through the Context that `activity_object` gives. Thus each one is correct in a loop that never had an activity.

The loop gives two events of the life of the process as `Posted` events. `Posted(CONFIGURATION, 0)` tells that the configuration changed, such as the night mode, the languages, the font scale or the density. The functions above then give the new values. The event comes from the activity in front. While the loop has no activity, it comes from the Application.

Android keeps an activity only at the changes that its manifest names. At each other change, Android destroys the activity and makes it again. `fern -apk` names `keyboardHidden`, `orientation` and `screenSize`, and the `config_changes` key of `fern.toml` names more.

`Posted(MEMORY, level)` tells that the system needs memory, and `level` is one of the `TRIM_` constants. Free the caches that the app can make again. `start` registers one `dev.fern.android.Memory` of `std/android/launch` on the Application for these events, one time for the process.

A module that makes more than one Java object of one listener class can tell their events apart with senders. `add_sender` keeps a number that names an object, such as the audio session of a media player, and gives it a slot from 0 to 7. In a callback, `sender_slot` gives the slot of the number of the object. The module puts that slot in its event. `drop_sender` frees the slot. The loop thread writes the slots, and a callback reads them with atomic loads. Thus neither one waits for a lock.

A lock of the process guards the live loop. `start`, `tell` and the end of a loop with no activity take it, so a new activity does not take over a loop that ends.

The module calls Android SDK methods through `std/android/bindings`, which `jnibind` generates from `bindings.spec`. This includes accessibility events and nodes. The callback classes supplied by the APK are loaded with the activity's class loader and store the native context in their `fern` field.

## Contracts

The context `ctx` that `start` gives to the loop thread is valid until `run` returns. The Destroy handler closes resources that need this context. A `Window` is valid from its `WindowCreated` event until `step` returns for its `WindowDestroyed` event. A `Frame` is valid until `post`.

The loop thread is attached to the JVM from its start until the function of the app returns. So the app can close a canvas after `run` returns. A canvas can hold the last reference to the surface of a window, and Android frees such a surface through JNI.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<C functions>>

<<events>>

<<the UI thread>>

<<the loop thread>>

<<text fields>>

<<back and insets>>

<<accessibility>>

<<windows>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module runs an Android app with no Java code, through NativeActivity.
import "core/cmp";
import "std/android/bindings";
import "std/android/draw";
import "std/android/native_window";
import "std/android/trace";
import "std/clock";
import "std/ffi";
import "std/jni";
import "std/result";
import "std/utf8";
```

### `C functions`

The functions of `libandroid.so` and `libc.so` that the module calls.

```fern
<<C functions>>=
@import("libandroid.so", "ALooper_prepare")
function c_looper_prepare(opts: i32): usize;

@import("libandroid.so", "ALooper_addFd")
function c_looper_add_fd(looper: usize, fd: i32, ident: i32, events: i32, callback: usize, data: usize): i32;

@import("libandroid.so", "ALooper_forThread")
function c_looper_for_thread(): usize;

@import("libandroid.so", "ALooper_removeFd")
function c_looper_remove_fd(looper: usize, fd: i32): i32;

@import("libandroid.so", "ALooper_pollOnce")
function c_looper_poll_once(timeout_ms: i32, out_fd: usize, out_events: usize, out_data: usize): i32;

@import("libandroid.so", "AInputQueue_attachLooper")
function c_queue_attach(queue: usize, looper: usize, ident: i32, callback: usize, data: usize): ();

@import("libandroid.so", "AInputQueue_detachLooper")
function c_queue_detach(queue: usize): ();

@import("libandroid.so", "AInputQueue_getEvent")
function c_queue_get_event(queue: usize, out_event: usize): i32;

@import("libandroid.so", "AInputQueue_preDispatchEvent")
function c_queue_pre_dispatch(queue: usize, event: usize): i32;

@import("libandroid.so", "AInputQueue_finishEvent")
function c_queue_finish_event(queue: usize, event: usize, handled: i32): ();

@import("libandroid.so", "AInputEvent_getType")
function c_event_type(event: usize): i32;

@import("libandroid.so", "AMotionEvent_getAction")
function c_motion_action(event: usize): i32;

@import("libandroid.so", "AMotionEvent_getX")
function c_motion_x(event: usize, pointer: usize): f32;

@import("libandroid.so", "AMotionEvent_getY")
function c_motion_y(event: usize, pointer: usize): f32;

@import("libandroid.so", "AMotionEvent_getEventTime")
function c_motion_time(event: usize): i64;

@import("libandroid.so", "AMotionEvent_getHistorySize")
function c_motion_history_size(event: usize): usize;

@import("libandroid.so", "AMotionEvent_getHistoricalEventTime")
function c_motion_historical_time(event: usize, at: usize): i64;

@import("libandroid.so", "AMotionEvent_getHistoricalX")
function c_motion_historical_x(event: usize, pointer: usize, at: usize): f32;

@import("libandroid.so", "AMotionEvent_getHistoricalY")
function c_motion_historical_y(event: usize, pointer: usize, at: usize): f32;

@import("libandroid.so", "AMotionEvent_getPointerCount")
function c_motion_pointer_count(event: usize): usize;

@import("libandroid.so", "AMotionEvent_getPointerId")
function c_motion_pointer_id(event: usize, pointer: usize): i32;

@import("libandroid.so", "AMotionEvent_getToolType")
function c_motion_tool_type(event: usize, pointer: usize): i32;

@import("libandroid.so", "AKeyEvent_getKeyCode")
function c_key_code(event: usize): i32;

@import("libandroid.so", "AKeyEvent_getAction")
function c_key_action(event: usize): i32;

@import("libandroid.so", "AKeyEvent_getMetaState")
function c_key_meta(event: usize): i32;

@import("libandroid.so", "AInputEvent_getDeviceId")
function c_event_device(event: usize): i32;

@import("libandroid.so", "AInputEvent_getSource")
function c_event_source(event: usize): i32;

@import("libandroid.so", "AKeyEvent_getRepeatCount")
function c_key_repeat(event: usize): i32;

@import("libandroid.so", "AMotionEvent_getButtonState")
function c_motion_buttons(event: usize): i32;

@import("libandroid.so", "AMotionEvent_getMetaState")
function c_motion_meta(event: usize): i32;

@import("libandroid.so", "AMotionEvent_getAxisValue")
function c_motion_axis(event: usize, axis: i32, pointer: usize): f32;

@import("libandroid.so", "AMotionEvent_getHistoricalAxisValue")
function c_motion_historical_axis(event: usize, axis: i32, pointer: usize, at: usize): f32;

@import("libandroid.so", "ANativeWindow_toSurface")
function c_window_to_surface(env: jni.Env, window: usize): usize;

@import("libandroid.so", "ANativeWindow_getWidth")
function c_window_width(window: usize): i32;

@import("libandroid.so", "ANativeWindow_getHeight")
function c_window_height(window: usize): i32;

@import("libandroid.so", "ANativeWindow_setBuffersGeometry")
function c_window_set_geometry(window: usize, width: i32, height: i32, format: i32): i32;

@import("libandroid.so", "ANativeWindow_lock")
function c_window_lock(window: usize, buffer: usize, dirty: usize): i32;

@import("libandroid.so", "ANativeWindow_unlockAndPost")
function c_window_post(window: usize): i32;

@import("libandroid.so", "ANativeActivity_finish")
function c_activity_finish(activity: usize): ();

@import("libandroid.so", "ANativeActivity_setWindowFlags")
function c_activity_window_flags(activity: usize, add: i32, remove: i32): ();

@import("libandroid.so", "ANativeActivity_setWindowFormat")
function c_activity_window_format(activity: usize, format: i32): ();

@import("libandroid.so", "AAssetManager_open")
function c_asset_open(manager: usize, name: usize, mode: i32): usize;

@import("libandroid.so", "AAssetManager_fromJava")
function c_asset_manager_of(env: jni.Env, assets: usize): usize;

@import("libandroid.so", "AAsset_getLength64")
function c_asset_length(asset: usize): i64;

@import("libandroid.so", "AAsset_read")
function c_asset_read(asset: usize, buf: usize, n: usize): i32;

@import("libandroid.so", "AAsset_close")
function c_asset_close(asset: usize): ();

@import("libandroid.so", "AChoreographer_getInstance")
function c_choreographer(): usize;

@import("libandroid.so", "AChoreographer_postFrameCallback")
function c_post_frame(choreographer: usize, callback: usize, data: usize): ();

@import("libc.so", "pipe2")
function c_pipe2(fds: usize, flags: i32): i32;

@import("libc.so", "read")
function c_read(fd: i32, buf: usize, n: usize): i64;

@import("libc.so", "write")
function c_write(fd: i32, buf: usize, n: usize): i64;

@import("libc.so", "close")
function c_close(fd: i32): i32;

@import("libc.so", "pthread_create")
function c_pthread_create(thread: usize, attr: usize, start: usize, arg: usize): i32;

@import("libc.so", "pthread_detach")
function c_pthread_detach(thread: usize): i32;

@import("libc.so", "pthread_mutex_lock")
function c_mutex_lock(mutex: usize): i32;

@import("libc.so", "pthread_mutex_trylock")
function c_mutex_trylock(mutex: usize): i32;

@import("libc.so", "pthread_mutex_unlock")
function c_mutex_unlock(mutex: usize): i32;
```

### `events`

`Touch` has the action of the pointer: 0 down, 1 up, 2 move and 3 cancel, and the place of the first pointer. When more than one finger is on the screen, the action 5 tells that one more finger went down, and the action 6 tells that a finger went up while others stay. `touch_pointers` gives each pointer of the event, and `touch_index` gives the pointer of an action 5 or 6. Android can give one `Touch` event for more than one place of a finger that moves: it collects the places between two frames of the display. `touch_pointers` gives each place with its time, for an app that draws a path or needs the speed of a finger. `unbatched_touch` asks Android for each place at once. While TalkBack explores by touch, a finger on the screen comes as a hover pointer instead: 7 hover move, 9 hover enter and 10 hover exit.

A `Touch` event comes from a device with a place on the screen: a touch screen, a pen, a mouse or a touchpad. A mouse or a pen that moves with no button down gives the hover actions too. The action 8 is a move of a wheel, and the actions 11 and 12 tell that a button went down or up.

Three functions read the `Touch` event of the step that runs. `motion_source` gives its source. `motion_buttons` gives the buttons that are down, and `motion_meta` gives the modifier keys that are down. `motion_axis` gives the values of one axis of a pointer, such as `AXIS_PRESSURE` and `AXIS_TILT` of a pen or `AXIS_VSCROLL` of a wheel. It gives one value for each sample of `touch_pointers`.

A gamepad gives its buttons as `Key` events. Its sticks, its triggers and its D-pad give motion events that have no place on the screen. By default the loop leaves those events to Android, which makes D-pad keys of them. Thus an app that only reads keys works with a gamepad. After `joystick_events`, the loop gives each one as `Joystick` with the number of the device, and `motion_axis` with the pointer 0 reads each axis.

`Key` has the Android key code and the action: 0 down and 1 up. Key code 4 is the back key. The volume keys and the mute key (24, 25 and 164) come as `Key` events too, and then the system changes the volume. After `volume_keys(ctx, true)` the two volume keys are keys of the app: the system does not change the volume. A reader of books turns a page with them. The headset hook and the media keys (79, 85 to 90, 126 and 127) come as `Key` events too, and then the system gives them to the media session that plays.

In the step of a `Key` event, `key_meta` gives the modifier keys that are down. `key_source` and `key_device` tell where the key comes from. `key_repeat` counts the repeats of a key that a person holds. `key_character` gives the character that the key types with a set of modifier keys that the app chooses. For example, a terminal emulator asks for the character with Shift only when Ctrl is down.

From Android 13 the system gives the back key and the back gesture to a callback of the activity, to the input queue, or to both. The loop gives one `Key` down and one `Key` up of key code 4 for each back. The app decides what back does, for example with `finish` or `to_background`.

`Char` follows the `Key` event of a key that goes down and types a character: the code point that the key map of the keyboard gives for the key and its shift state. A hardware keyboard types through these events.

`Access` has the id of an item of the tree of `std/android/access` and the action that an accessibility service, such as TalkBack, did on it: `ACCESS_CLICK` or `ACCESS_LONG_CLICK`.

`Text` has the whole text of the field of `std/android/keyboard` after the keyboard of the system changed it. `TextAction` has the code of the action key of that keyboard, such as `ACTION_GO`.

`Vsync` comes at the vsync after a call to `request_frame`, with the time of the frame on the monotonic clock in nanoseconds. Draw the frame of an animation for that time. A step can call `request_frame` at each time: a call between a vsync and its `Vsync` event asks for the frame after it. Before the step of a `Vsync`, the loop gives the input events that wait, so the frame has the newest places of the fingers. A display with more than one rate can stay at its low rate, and `prefer_fast_display` asks for the mode with the most frames in a second. The step of each `Vsync` is a section named `frame` in the system trace, through `std/android/trace`.

`Insets` has the widths, in pixels, of the parts at the left, top, right and bottom edges of the window that the status bar, the navigation bar and the keyboard cover. It comes after the window shows and each time those parts change, for example when the keyboard opens or the screen turns. When the screen turns, the insets can come before `WindowResized`. The widths do not depend on the size of the window, so the order does not change what the app shows.

Before Android 15, the keyboard counts only for an activity with `android:windowSoftInputMode` set to adjust its size, as `fern -apk` sets it. From Android 15 the window goes under the bars and the keyboard. Then the insets come from the bars, the keyboard and the cutout of the display.

`Ready` has the ident of a source that another module added to the looper of the loop thread, when that source has data. The module reads the data when it gets the event, so the looper does not give the same data again. `std/android/sensors` adds its queue with the ident `IDENT_SENSORS`, and `std/android/camera` adds a pipe with the ident `IDENT_CAMERA`. `std/android/ui` adds the end descriptor of each job with the ident `IDENT_JOBS`.

An app adds a descriptor of its own with `watch`, such as a socket that does not block. While the descriptor has bytes to read, the loop gives `Ready` with the ident that the app gave. So an app with a connection does not need a short `timeout` to read it: it reads when `Ready` comes. The idents from `IDENT_APP` are free for the app. `unwatch` takes the descriptor from the looper. Call it before the descriptor closes.

`Posted` has the kind and the argument of a message that another module sent with `send`. The kinds from 1 to 12, from 24 to 27, 35, 59, 61 and 62 belong to this module. The kinds from 13 to 23 belong to `std/android/service`, `std/android/p2p`, `std/android/focus` and `std/android/player`. The kinds from 28 to 33 belong to `std/android/session`, and kind 34 belongs to `std/android/noisy`. The kinds from 36 to 38 belong to `std/android/location`, and the kinds from 39 to 41 belong to `std/android/browse`. The kinds from 42 to 45 belong to `std/android/speech`, and the kinds from 46 to 53 belong to `std/android/wallpaper`. The kinds from 54 to 58 belong to `std/android/tile`. Kind 59, `FRONT`, tells that another activity of the app is now in front of the loop. Kind 60 belongs to `std/android/intents`. Kind 61, `CONFIGURATION`, tells that the configuration changed, and kind 62, `MEMORY`, tells that the system needs memory. The kinds from 63 to 72 belong to `std/android/ble`. The kinds from 73 to 81 and the kinds -1 and -2 belong to `std/android/ime`. The kinds 82 and 83 belong to `std/android/hce`, and the kinds from 84 to 87 belong to `std/android/nfc`. The kinds from 88 to 97 belong to `std/android/ble/peripheral`. The kinds 98 and 99 belong to `std/android/voice`. The kinds from 100 are free for the app.

```fern
<<events>>=
pub use "std/android/native_window".{Window};

// A `Window` from the ANativeWindow pointer `ptr`. The caller makes sure
// that `ptr` is a live ANativeWindow, or 0.
pub unsafe function window_from_raw(ptr: usize): native_window.Window {
  unsafe { native_window.from_raw(ptr) }
}

// The context of an app: the loop gives it to the function that `start`
// runs, and it is valid until `run` returns.
pub opaque struct App { ptr: usize }

// An `App` from the context pointer `ptr` that the loop thread gave to its
// function. The caller makes sure that `ptr` is that pointer.
pub unsafe function app_from_raw(ptr: usize): App {
  App { ptr: ptr }
}

// The context pointer, for a function of this package.
pub function (a: App) raw(): usize {
  a.ptr
}

pub enum Event {
  Start,
  Resume,
  Pause,
  Stop,
  Destroy,
  Focus(bool),
  WindowCreated(native_window.Window),
  WindowResized(native_window.Window),
  WindowRedraw(native_window.Window),
  WindowDestroyed(native_window.Window),
  Insets(i32, i32, i32, i32),
  Vsync(i64),
  Touch(i32, f32, f32),
  Joystick(i32),
  Key(i32, i32),
  Char(i32),
  Text(string),
  TextAction(i32),
  Access(i32, i32),
  Tick,
  Posted(i32, usize),
  Ready(i32),
}

const START: i32 = 1;

const RESUME: i32 = 2;

const PAUSE: i32 = 3;

const STOP: i32 = 4;

const DESTROY: i32 = 5;

const FOCUS: i32 = 6;

const WINDOW_CREATED: i32 = 7;

const WINDOW_RESIZED: i32 = 8;

const WINDOW_REDRAW: i32 = 9;

const WINDOW_DESTROYED: i32 = 10;

const INPUT_CREATED: i32 = 11;

const INPUT_DESTROYED: i32 = 12;

const INSETS: i32 = 24;

const TEXT: i32 = 25;

const TEXT_ACTION: i32 = 26;

const ACCESS: i32 = 27;

const BACK: i32 = 35;

// The kind of the `Posted` event that tells that another activity of the
// app is now in front of the loop. `activity_name` gives its class.
pub const FRONT: i32 = 59;

// A message with no event. It wakes the loop, which then reads again
// whether it ends.
const WAKE: i32 = 0;

// The kind of the `Posted` event that tells that the configuration
// changed. Its argument is 0.
pub const CONFIGURATION: i32 = 61;

// The kind of the `Posted` event that tells that the system needs memory.
// Its argument is one of the TRIM_ levels.
pub const MEMORY: i32 = 62;

// The levels of ComponentCallbacks2.onTrimMemory. The app runs and the
// device has less memory at each of the three RUNNING levels.
pub const TRIM_RUNNING_MODERATE: i32 = 5;

pub const TRIM_RUNNING_LOW: i32 = 10;

pub const TRIM_RUNNING_CRITICAL: i32 = 15;

// The app shows nothing now.
pub const TRIM_UI_HIDDEN: i32 = 20;

// The app is in the list of processes that Android can end, nearer to its
// end at each of these three levels. The loop gives TRIM_COMPLETE for
// onLowMemory too.
pub const TRIM_BACKGROUND: i32 = 40;

pub const TRIM_MODERATE: i32 = 60;

pub const TRIM_COMPLETE: i32 = 80;

function lifecycle_event(kind: i32): Event {
  if kind == START {
    return Start;
  }
  if kind == RESUME {
    return Resume;
  }
  if kind == PAUSE {
    return Pause;
  }
  if kind == STOP {
    return Stop;
  }
  Destroy
}

function window_event(kind: i32, w: native_window.Window): Event {
  if kind == WINDOW_CREATED {
    return WindowCreated(w);
  }
  if kind == WINDOW_RESIZED {
    return WindowResized(w);
  }
  if kind == WINDOW_REDRAW {
    return WindowRedraw(w);
  }
  WindowDestroyed(w)
}

// The event of a message from the UI thread. For INSETS, `arg` is a Rect of
// the insets on the UI thread, which waits for the reply.
function message_event(kind: i32, arg: usize): Event {
  if kind == FOCUS {
    return Focus(arg != 0 as usize);
  }
  if kind == INSETS {
    unsafe {
      let r = Rect.c_load(arg);
      return Insets(r.left, r.top, r.right, r.bottom);
    }
  }
  if kind >= WINDOW_CREATED && kind <= WINDOW_DESTROYED {
    return window_event(kind, unsafe { native_window.from_raw(arg) });
  }
  if kind == TEXT {
    return Text(taken_text(arg));
  }
  if kind == TEXT_ACTION {
    return TextAction(arg as i32);
  }
  if kind == ACCESS {
    return Access((arg >> 8) as i32, (arg & 255 as usize) as i32);
  }
  if kind > INPUT_DESTROYED || kind < START {
    return Posted(kind, arg);
  }
  lifecycle_event(kind)
}
```

### `the UI thread`

The context block that `start` hangs off `ANativeActivity.instance` is a `Context`. It holds the two pipes, the activity, the thread handle, the function of the app that the loop thread calls, the JNIEnv of the loop thread, the window flags, the time of the last vsync, the frame flags, the Choreographer of the loop thread, and the input event of the `Touch`, `Joystick` or `Key` step that runs. Each thread reads and writes one field at a time, so a write of one thread does not overwrite a field of the other.

Only the UI thread can change the views of the activity. `immersive` sets bit 0 for hidden bars and bit 1 for an explicit request, and sends a request to the UI thread through the pipe of the text fields. The UI thread applies the bits through its JNIEnv, which the activity holds. The focus callback applies them again, because Android shows the bars again while another window has the focus. The window gets the focus after it shows, and again each time the user returns to it. `brightness` goes to the UI thread in the same way, because it changes the attributes of the window. `pip_auto` goes there too: it gives the activity the `PictureInPictureParams` of a video, so Android shows the activity in a small window when the user leaves it. `orientation` goes there too: it calls `setRequestedOrientation` of the activity. `tap` goes there too: it calls `performHapticFeedback` of the decor view. `in_pip` tells whether the activity shows in that window. `translucent` needs no request of this kind: NativeActivity sets the format of its window on the UI thread for a call from each thread.

`NativeActivity` and `Callbacks` have the fields of `ANativeActivity` and `ANativeActivityCallbacks` in `android/native_activity.h`, in their order. `@derive(ffi.CLayout)` gives each field its C offset.

```fern
<<the UI thread>>=
// The context block of an activity, which both threads share.
@derive(ffi.CLayout)
struct Context { message_read: i32, message_write: i32, reply_read: i32, reply_write: i32, activity: usize, thread: usize, env: usize, flags: i32, vsync_ns: i64, frame: i32, choreographer: usize, ui_read: i32, ui_write: i32, field: usize, watcher: usize, quiet: i32, ime: i32, window: usize, queue: usize, seats: usize, entry: usize, tree: usize, back_from: i32, back_ime: i32, sent: i64, kept: i32, app: usize, vm: usize, sdk: i32, input: usize, back_class: usize, insets_class: usize, windowed: i32, senders: usize, held: i32, back_ns: i64 }

// ANativeActivity.
@derive(ffi.CLayout)
struct NativeActivity { callbacks: usize, vm: usize, env: usize, clazz: usize, internal_data_path: usize, external_data_path: usize, sdk_version: i32, instance: usize, asset_manager: usize, obb_path: usize }

// ANativeActivityCallbacks.
@derive(ffi.CLayout)
struct Callbacks { on_start: usize, on_resume: usize, on_save_instance_state: usize, on_pause: usize, on_stop: usize, on_destroy: usize, on_window_focus_changed: usize, on_native_window_created: usize, on_native_window_resized: usize, on_native_window_redraw_needed: usize, on_native_window_destroyed: usize, on_input_queue_created: usize, on_input_queue_destroyed: usize, on_content_rect_changed: usize, on_configuration_changed: usize, on_low_memory: usize }

// ARect of android/rect.h.
@derive(ffi.CLayout)
struct Rect { left: i32, top: i32, right: i32, bottom: i32 }

// A message from the UI thread to the loop thread.
@derive(ffi.CLayout)
struct Message { kind: i32, arg: usize }

// The frame flags: a frame is requested, and a vsync came.
const FRAME_REQUESTED: i32 = 1;

const FRAME_ARRIVED: i32 = 2;

const FLAG_IMMERSIVE: i32 = 1;

const FLAG_IMMERSIVE_SET: i32 = 2;

// The app asked for `Joystick` events.
const FLAG_JOYSTICK: i32 = 4;

// The app handles the volume keys.
const FLAG_VOLUME_KEYS: i32 = 8;

// View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY, FULLSCREEN, HIDE_NAVIGATION,
// LAYOUT_STABLE, LAYOUT_FULLSCREEN and LAYOUT_HIDE_NAVIGATION.
const IMMERSIVE_UI: i32 = 5894;

@callback("on_start")
function on_start_entry(): usize;

@callback("on_resume")
function on_resume_entry(): usize;

@callback("on_pause")
function on_pause_entry(): usize;

@callback("on_stop")
function on_stop_entry(): usize;

@callback("on_destroy")
function on_destroy_entry(): usize;

@callback("on_focus")
function on_focus_entry(): usize;

@callback("on_window_created")
function on_window_created_entry(): usize;

@callback("on_window_resized")
function on_window_resized_entry(): usize;

@callback("on_window_redraw")
function on_window_redraw_entry(): usize;

@callback("on_window_destroyed")
function on_window_destroyed_entry(): usize;

@callback("on_input_created")
function on_input_created_entry(): usize;

@callback("on_input_destroyed")
function on_input_destroyed_entry(): usize;

@callback("on_content_rect")
function on_content_rect_entry(): usize;

@callback("on_configuration")
function on_configuration_entry(): usize;

// The system property that tells that the Application of the process has
// its `Memory` object.
const MEMORY_HOOK: string = "dev.fern.android.memory";

// The system property that names the context of the live loop of the
// process. A component that can outlive the activity, such as a service,
// reads it, so it does not reach a loop that ended.
const LIVE: string = "dev.fern.android.loop";

// The system property that names the lock of the live loop. `start` makes
// the lock on the UI thread at the first start of the process, and it lives
// as long as the process.
const LOCK: string = "dev.fern.android.lock";

// The reply of the loop thread to the Destroy message when it keeps
// running with no activity.
const KEPT_REPLY: i32 = 2;

// Sets the property `key` to `value`, or clears it when `value` is "".
function set_property(e: jni.Env, key: string, value: string): () {
  let Ok(systems) = bindings.system_class(e) else {
    return;
  };
  defer systems.release(e);
  if value.len() == 0 {
    let old = systems.clear_property(e, key);
  } else {
    let old = systems.set_property(e, key, value);
  }
}

// The number in the property `key`, or 0 when it has none.
function number_property(e: jni.Env, key: string): usize {
  let Ok(systems) = bindings.system_class(e) else {
    return 0 as usize;
  };
  defer systems.release(e);
  let Ok(text) = systems.get_property(e, key) else {
    return 0 as usize;
  };
  let v = 0 as usize;
  for c in text.as_bytes() {
    if c < 48u8 || c > 57u8 {
      return 0 as usize;
    }
    v = v * (10 as usize) + (c - 48u8) as usize;
  }
  v
}

// The lock of the live loop, which `start` makes when the process has none.
// A zero pthread mutex is a mutex of the default kind.
function made_lock(e: jni.Env): usize {
  let lock = number_property(e, LOCK);
  if lock != 0 as usize {
    return lock;
  }
  unsafe {
    lock = __alloc(64);
    for i in 0..64 {
      __store_u8(lock + i as usize, 0);
    }
  }
  set_property(e, LOCK, (lock as u64).to_string());
  lock
}

// The context of the loop that runs now, or 0 when there is none. A
// service or a callback reads it, and `tell` sends to it. The loop can end
// after this call, so use `tell` to send it a message.
pub function live_loop(e: jni.Env): usize {
  number_property(e, LIVE)
}

// The ANativeActivity of the live loop, or 0 when there is none: before the
// start, after the last Destroy, or while the loop runs with no activity.
// Call it on the UI thread.
pub function live_activity(e: jni.Env): usize {
  let lock = number_property(e, LOCK);
  if lock == 0 as usize {
    return 0 as usize;
  }
  unsafe {
    let held: i32 = c_mutex_lock(lock);
    let ctx = live_loop(e);
    let activity = 0 as usize;
    if ctx != 0 as usize {
      activity = Context.c_load_activity(ctx);
    }
    let freed: i32 = c_mutex_unlock(lock);
    return activity;
  }
}

// The most senders of a loop.
const SENDERS: i32 = 8;

// Keeps the number `id`, which is not 0, as a sender of events of the loop
// `ctx`, and gives its slot, or -1 when each slot holds one. Call it on the
// loop thread.
pub function add_sender(app: App, id: i64): i32 {
  let ctx = app.ptr;
  if id == 0i64 {
    return -1;
  }
  unsafe {
    let table: usize = Context.c_load_senders(ctx);
    for k in 0..SENDERS {
      if __atomic_load_acquire(table + (k * 8) as usize) == 0i64 {
        __atomic_store_release(table + (k * 8) as usize, id);
        return k;
      }
    }
  }
  -1
}

// Frees the slot `slot` of the senders of the loop `ctx`. Call it on the
// loop thread.
pub function drop_sender(app: App, slot: i32): () {
  let ctx = app.ptr;
  if slot < 0 || slot >= SENDERS {
    return;
  }
  unsafe {
    __atomic_store_release(Context.c_load_senders(ctx) + (slot * 8) as usize, 0i64);
  }
}

// The slot of the sender `id` of the live loop, or -1. Call it on a thread
// other than the loop thread, such as the UI thread in a callback.
pub function sender_slot(e: jni.Env, id: i64): i32 {
  let ctx = live_loop(e);
  if ctx == 0 as usize || id == 0i64 {
    return -1;
  }
  unsafe {
    let table: usize = Context.c_load_senders(ctx);
    for k in 0..SENDERS {
      if __atomic_load_acquire(table + (k * 8) as usize) == id {
        return k;
      }
    }
  }
  -1
}

// Sends the message `kind` with `arg` to the live loop, and waits for its
// reply. It is false when no loop runs. Call it on a thread other than the
// loop thread, such as the UI thread in a callback of a Java class.
pub function tell(e: jni.Env, kind: i32, arg: usize): bool {
  let lock = number_property(e, LOCK);
  if lock == 0 as usize {
    return false;
  }
  unsafe {
    let held: i32 = c_mutex_lock(lock);
    let ctx = live_loop(e);
    let sent = ctx != 0 as usize && deliver(ctx, kind, arg) >= 0;
    let freed: i32 = c_mutex_unlock(lock);
    return sent;
  }
}

// Sends the message `kind` with the text `text` to the live loop, as `tell`
// does. The loop reads the text with `taken_text`. It is false when no
// loop runs.
pub(package) function tell_text(e: jni.Env, kind: i32, text: string): bool {
  let buf = text_buffer(text);
  if tell(e, kind, buf) {
    return true;
  }
  free_bytes(buf);
  false
}

// Keeps the loop running after the Destroy of its activity while `on` is
// true. Then the loop gives its events to the app with no window, and a new
// activity of the app takes it over. When the loop has no activity and `on`
// becomes false, `run` returns. Call it on the loop thread.
pub function keep_alive(app: App, on: bool): () {
  let ctx = app.ptr;
  unsafe {
    Context.c_store_kept(ctx, if on { 1 } else { 0 });
  }
}

// The JNIEnv of the UI thread, which ANativeActivity holds.
function ui_env(activity: usize): jni.Env {
  unsafe {
    return unsafe { jni.env_from_raw(NativeActivity.c_load_env(activity)) };
  }
}

// A new context for `activity`, with its three pipes, or 0 when a pipe
// cannot open.
function new_context(activity: usize): usize {
  unsafe {
    let ctx = new_bare_context(activity, NativeActivity.c_load_vm(activity), NativeActivity.c_load_sdk_version(activity));
    if ctx == 0 as usize {
      return ctx;
    }
    if c_pipe2(ctx + Context.c_offset_ui_read(), UI_PIPE_FLAGS) != 0 {
      free_context(ctx);
      return 0 as usize;
    }
    return ctx;
  }
}

// Frees the block of the context `ctx` and its two tables.
function free_context(ctx: usize): () {
  unsafe {
    __free(Context.c_load_senders(ctx), SENDERS * 8);
    __free(Context.c_load_seats(ctx), SEATS * 8);
    __free(ctx, Context.c_size() as i32);
  }
}

// A new context of the JavaVM `vm` with its message and reply pipes, or 0
// when a pipe cannot open. A loop with no activity has no request pipe of
// the UI thread until an activity takes it over.
function new_bare_context(activity: usize, vm: usize, sdk: i32): usize {
  unsafe {
    let ctx: usize = __alloc(Context.c_size() as i32);
    Context { message_read: 0, message_write: 0, reply_read: 0, reply_write: 0, activity: activity, thread: 0 as usize, env: 0 as usize, flags: 0, vsync_ns: 0i64, frame: 0, choreographer: 0 as usize, ui_read: 0, ui_write: 0, field: 0 as usize, watcher: 0 as usize, quiet: 0, tree: 0 as usize, sent: 0i64, kept: 0, app: 0 as usize, vm: vm, sdk: sdk, input: 0 as usize, back_class: 0 as usize, insets_class: 0 as usize, windowed: 0, senders: __alloc(SENDERS * 8), held: 0, back_ns: 0i64, back_from: 0, ime: 0, back_ime: 0, window: 0 as usize, queue: 0 as usize, seats: __alloc(SEATS * 8), entry: 0 as usize }.c_store(ctx);
    for k in 0..SENDERS {
      __store_i64(Context.c_load_senders(ctx) + (k * 8) as usize, 0i64);
    }
    for k in 0..SEATS {
      __store_ptr(Context.c_load_seats(ctx) + (k * 8) as usize, 0 as usize);
    }
    let ok: i32 = c_pipe2(ctx + Context.c_offset_message_read(), 524288) | c_pipe2(ctx + Context.c_offset_reply_read(), 524288);
    if ok != 0 {
      free_context(ctx);
      return 0 as usize;
    }
    return ctx;
  }
}

// The looper of the UI thread watches the request pipe of `ctx`.
function hook_requests(ctx: usize): () {
  unsafe {
    let watched: i32 = c_looper_add_fd(c_looper_for_thread(), Context.c_load_ui_read(ctx), LOOPER_CALLBACK, 1, on_ui_request_entry(), ctx);
  }
}

// The callbacks of `activity` that send its events to the loop thread of
// `ctx`.
function hook(activity: usize, ctx: usize): () {
  unsafe {
    NativeActivity.c_store_instance(activity, ctx);
    let cb: usize = NativeActivity.c_load_callbacks(activity);
    Callbacks { ...Callbacks.c_load(cb), on_start: on_start_entry(), on_resume: on_resume_entry(), on_pause: on_pause_entry(), on_stop: on_stop_entry(), on_destroy: on_destroy_entry(), on_window_focus_changed: on_focus_entry(), on_native_window_created: on_window_created_entry(), on_native_window_resized: on_window_resized_entry(), on_native_window_redraw_needed: on_window_redraw_entry(), on_native_window_destroyed: on_window_destroyed_entry(), on_input_queue_created: on_input_created_entry(), on_input_queue_destroyed: on_input_destroyed_entry(), on_content_rect_changed: on_content_rect_entry(), on_configuration_changed: on_configuration_entry() }.c_store(cb);
  }
}

// The loop `ctx`, which runs with no activity, takes `activity` over. It is
// false when the request pipe of the activity cannot open.
function taken_over(activity: usize, ctx: usize): bool {
  unsafe {
    if c_pipe2(ctx + Context.c_offset_ui_read(), UI_PIPE_FLAGS) != 0 {
      return false;
    }
  }
  hook_requests(ctx);
  enter_new(activity, ctx);
  true
}

// Puts the new activity `activity` in front of the loop `ctx`, with no
// state of an older activity, and tells the loop.
function enter_new(activity: usize, ctx: usize): () {
  unsafe {
    Context { ...Context.c_load(ctx), activity: activity, field: 0 as usize, watcher: 0 as usize, quiet: 0, tree: 0 as usize, sdk: NativeActivity.c_load_sdk_version(activity), back_class: 0 as usize, insets_class: 0 as usize, windowed: 0, ime: 0, back_ime: 0, window: 0 as usize, queue: 0 as usize }.c_store(ctx);
  }
  hook(activity, ctx);
  hook_views(activity, ctx);
  let told = deliver(ctx, FRONT, 0 as usize);
}

// The most activities of one loop that are not in front.
const SEATS: i32 = 8;

// The seat `k` of the loop `ctx`, or 0. A seat is a copy of the context
// that keeps the fields of an activity while another activity is in front.
// The seats are in the order in which their activities left the front.
function seat(ctx: usize, k: i32): usize {
  unsafe {
    return __load_ptr(Context.c_load_seats(ctx) + (k * 8) as usize);
  }
}

function seat_count(ctx: usize): i32 {
  let n = 0;
  while n < SEATS && seat(ctx, n) != 0 as usize {
    n += 1;
  }
  n
}

// The index of the seat of `activity` in the loop `ctx`, or -1.
function seat_of(ctx: usize, activity: usize): i32 {
  unsafe {
    for k in 0..seat_count(ctx) {
      if Context.c_load_activity(seat(ctx, k)) == activity {
        return k;
      }
    }
  }
  -1
}

// Takes the seat `k` out of the table of the loop `ctx`, and gives it.
function taken_seat(ctx: usize, k: i32): usize {
  let block = seat(ctx, k);
  unsafe {
    let table: usize = Context.c_load_seats(ctx);
    for j in k..SEATS - 1 {
      __store_ptr(table + (j * 8) as usize, seat(ctx, j + 1));
    }
    __store_ptr(table + ((SEATS - 1) * 8) as usize, 0 as usize);
  }
  block
}

// The block that holds the fields of `activity`: its context while it is in
// front, and its seat otherwise. It is 0 for an activity with no loop.
function fields_of(activity: usize): usize {
  unsafe {
    let ctx: usize = NativeActivity.c_load_instance(activity);
    if ctx == 0 as usize || Context.c_load_activity(ctx) == activity {
      return ctx;
    }
    let k = seat_of(ctx, activity);
    if k < 0 {
      return 0 as usize;
    }
    return seat(ctx, k);
  }
}

// Before the activity in front of the loop `ctx` goes out of the front: the
// requests for it that wait are done. The app gets WindowDestroyed for its
// window, and the loop lets its input queue go, as Android does later for an
// activity that it stops.
function quiet_front(ctx: usize): () {
  unsafe {
    let done: i32 = on_ui_request(Context.c_load_ui_read(ctx), 0, ctx);
    let window: usize = Context.c_load_window(ctx);
    if window != 0 as usize {
      let a = deliver(ctx, WINDOW_DESTROYED, window);
    }
    let queue: usize = Context.c_load_queue(ctx);
    if queue != 0 as usize {
      let b = deliver(ctx, INPUT_DESTROYED, queue);
    }
  }
}

// The activity in front of the loop `ctx` goes out of the front, and keeps
// its fields in a new seat. The table has a free seat.
function leave_front(ctx: usize): () {
  quiet_front(ctx);
  unsafe {
    let block: usize = __alloc(Context.c_size() as i32);
    Context.c_load(ctx).c_store(block);
    __store_ptr(Context.c_load_seats(ctx) + (seat_count(ctx) * 8) as usize, block);
  }
}

// The activity of the seat `block`, which is out of the table, comes in
// front of the loop `ctx`. The loop gets FRONT, then the input queue and
// the window that the activity still has.
function enter_seat(ctx: usize, block: usize): () {
  unsafe {
    let s = Context.c_load(block);
    __free(block, Context.c_size() as i32);
    Context { ...Context.c_load(ctx), activity: s.activity, field: s.field, watcher: s.watcher, quiet: s.quiet, tree: s.tree, back_class: s.back_class, insets_class: s.insets_class, windowed: s.windowed, ime: s.ime, back_ime: s.back_ime, window: s.window, queue: s.queue }.c_store(ctx);
    let told = deliver(ctx, FRONT, 0 as usize);
    if s.queue != 0 as usize {
      let a = deliver(ctx, INPUT_CREATED, s.queue);
    }
    if s.window != 0 as usize {
      let b = deliver(ctx, WINDOW_CREATED, s.window);
      if s.insets_class != 0 as usize {
        ask_insets(ui_env(s.activity), unsafe { jni.object_from_raw(NativeActivity.c_load_clazz(s.activity)) });
      }
    }
  }
}

// The new activity `activity` takes the place in front of the loop `ctx`
// from another activity. It is false when the loop has no free seat.
function handed_over(activity: usize, ctx: usize): bool {
  if seat_count(ctx) == SEATS {
    return false;
  }
  leave_front(ctx);
  enter_new(activity, ctx);
  true
}

// An event of `activity`, which is not in front of its loop `ctx`. Start
// and Resume bring the activity to the front, and it is true: the loop gets
// the event. Destroy lets its seat go. The loop gets no other event of an
// activity that is not in front.
function from_behind(activity: usize, ctx: usize, kind: i32): bool {
  let k = seat_of(ctx, activity);
  if k < 0 {
    return false;
  }
  if kind == START || kind == RESUME {
    let block = taken_seat(ctx, k);
    leave_front(ctx);
    enter_seat(ctx, block);
    return true;
  }
  if kind == DESTROY {
    let block = taken_seat(ctx, k);
    unsafe {
      close_views(ui_env(activity), block, ctx, false);
      __free(block, Context.c_size() as i32);
      NativeActivity.c_store_instance(activity, 0 as usize);
    }
  }
  false
}

// The Application Context of `activity`, as a global reference.
function application(e: jni.Env, activity: usize): usize {
  unsafe {
    return application_of(e, NativeActivity.c_load_clazz(activity));
  }
}

// Sets the callbacks of `activity` and starts the loop thread at
// `thread_main`, a C function of one usize argument, such as an @callback
// entry. The loop thread gets the context, which it gives to `run`. Call it
// from ANativeActivity_onCreate. When a loop of the app runs, `activity`
// takes it over or takes the place in front of it, and no new loop starts.
pub(package) function start(activity: usize, thread_main: usize): () {
  let e = ui_env(activity);
  let lock = made_lock(e);
  unsafe {
    let held: i32 = c_mutex_lock(lock);
    let live = live_loop(e);
    if live != 0 as usize {
      let entered = if Context.c_load_activity(live) == 0 as usize { taken_over(activity, live) } else { handed_over(activity, live) };
      if !entered {
        c_activity_finish(activity);
      }
      let freed: i32 = c_mutex_unlock(lock);
      return;
    }
    let ctx: usize = new_context(activity);
    if ctx == 0 as usize {
      let freed: i32 = c_mutex_unlock(lock);
      c_activity_finish(activity);
      return;
    }
    Context.c_store_app(ctx, application(e, activity));
    hook_memory(e, unsafe { jni.object_from_raw(NativeActivity.c_load_clazz(activity)) }, Context.c_load_app(ctx));
    hook_requests(ctx);
    hook(activity, ctx);
    Context.c_store_entry(ctx, thread_main);
    if c_pthread_create(ctx + Context.c_offset_thread(), 0 as usize, loop_thread_entry(), ctx) == 0 {
      let ignored: i32 = c_pthread_detach(Context.c_load_thread(ctx));
    }
    hook_views(activity, ctx);
    set_property(e, LIVE, (ctx as u64).to_string());
    let freed: i32 = c_mutex_unlock(lock);
  }
}

// The bits of `held` in the context: one for each kind of service that
// holds the loop.
pub(package) const HOLDER_BROWSE: i32 = 1;

pub(package) const HOLDER_WALLPAPER: i32 = 2;

pub(package) const HOLDER_TILE: i32 = 4;

pub(package) const HOLDER_IME: i32 = 8;

pub(package) const HOLDER_CARD: i32 = 16;

pub(package) const HOLDER_JOB: i32 = 32;

pub(package) const HOLDER_OVERLAY: i32 = 64;

pub(package) const HOLDER_VPN: i32 = 128;

// Starts a loop with no activity at `thread_main`, for the service
// `service` of the app, such as the media browser that Android Auto binds
// while no activity runs. The loop holds the Application of the service. A
// live loop runs on, and no second loop starts. Either way the service
// holds the loop with the bit `holder` until `hold_loop` lets it go. Call
// it on the UI thread, in a callback of the service.
pub(package) function start_alone(e: jni.Env, service: jni.Object, thread_main: usize, holder: i32): () {
  let lock = made_lock(e);
  unsafe {
    let held: i32 = c_mutex_lock(lock);
    let live = live_loop(e);
    if live != 0 as usize {
      Context.c_store_held(live, Context.c_load_held(live) | holder);
      let freed: i32 = c_mutex_unlock(lock);
      return;
    }
    let ctx: usize = new_bare_context(0 as usize, jni.java_vm(e).raw(), sdk_level(e));
    if ctx == 0 as usize {
      let freed: i32 = c_mutex_unlock(lock);
      return;
    }
    Context.c_store_app(ctx, application_of(e, service.raw()));
    hook_memory(e, service, Context.c_load_app(ctx));
    Context.c_store_held(ctx, holder);
    Context.c_store_entry(ctx, thread_main);
    if c_pthread_create(ctx + Context.c_offset_thread(), 0 as usize, loop_thread_entry(), ctx) == 0 {
      let ignored: i32 = c_pthread_detach(Context.c_load_thread(ctx));
    }
    set_property(e, LIVE, (ctx as u64).to_string());
    let freed: i32 = c_mutex_unlock(lock);
  }
}

// Registers a `Memory` of `std/android/launch` on the Application `app`,
// one time for the process. The class loader of the Context `obj` has the
// class. An APK with no such class gets no MEMORY event.
function hook_memory(e: jni.Env, obj: jni.Object, app: usize): () {
  if app == 0 as usize || number_property(e, MEMORY_HOOK) != 0 as usize {
    return;
  }
  let class = jni.load_class(e, obj, "dev.fern.android.Memory");
  if class.is_null() {
    let cleared: usize = jni.exception_clear(e);
    return;
  }
  let it = new_plain(e, class.borrow());
  let a: usize = jni.delete_local_class(e, class);
  if let Ok(contexts) = bindings.context_class(e) {
    if let Ok(_) = contexts.register_component_callbacks(e, unsafe { bindings.context_from_raw(app) }, it.object()) {
      set_property(e, MEMORY_HOOK, "1");
    }
    contexts.release(e);
  }
  let b: usize = jni.delete_local_ref(e, it);
}

// onTrimMemory of the `Memory` object of the process, on the UI thread.
pub(package) function memory_trimmed(env: jni.Env, level: i32): () {
  let sent = tell(env, MEMORY, level as usize);
}

// onLowMemory of the `Memory` object of the process, on the UI thread.
pub(package) function memory_low(env: jni.Env): () {
  let sent = tell(env, MEMORY, TRIM_COMPLETE as usize);
}

// onConfigurationChanged of the `Memory` object of the process, on the UI
// thread. A loop with an activity gets the change from that activity.
pub(package) function application_configured(env: jni.Env): () {
  let lock = number_property(env, LOCK);
  if lock == 0 as usize {
    return;
  }
  unsafe {
    let held: i32 = c_mutex_lock(lock);
    let ctx = live_loop(env);
    if ctx != 0 as usize && Context.c_load_activity(ctx) == 0 as usize {
      let reply = deliver(ctx, CONFIGURATION, 0 as usize);
    }
    let freed: i32 = c_mutex_unlock(lock);
  }
}

// The system property that lists the services that Android destroyed: a
// weak global reference to each, as a number with a comma after it.
const ENDED: string = "dev.fern.android.ended";

// The weak references of the property ENDED.
function ended_refs(e: jni.Env): usize[] {
  let Ok(systems) = bindings.system_class(e) else {
    return [];
  };
  defer systems.release(e);
  let Ok(text) = systems.get_property(e, ENDED) else {
    return [];
  };
  let out: usize[] = [];
  let v = 0 as usize;
  for c in text.as_bytes() {
    if c == 44u8 {
      out = out.append(v);
      v = 0 as usize;
    } else {
      v = v * (10 as usize) + (c - 48u8) as usize;
    }
  }
  out
}

// Records that Android destroyed the service `service`. It also drops the
// record of each service that the collector took. Call it on the UI
// thread, in the onDestroy of the service.
pub(package) function end_service(e: jni.Env, service: jni.Object): () {
  let text = "";
  for ref in ended_refs(e) {
    if jni.is_same_object(e, unsafe { jni.object_from_raw(ref) }, jni.null()) != 0 {
      jni.delete_weak_global_ref(e, unsafe { jni.weak_global_from_raw(ref) });
    } else {
      text += (ref as u64).to_string() + ",";
    }
  }
  let ref = jni.new_weak_global_ref(e, service);
  if jni.check(e).is_ok() && !ref.is_null() {
    text += (ref.raw() as u64).to_string() + ",";
  }
  set_property(e, ENDED, text);
}

// Android destroyed the service `service`. Android can call a callback of
// a service after its onDestroy, when the message of the callback came
// first. No second onDestroy follows, so such a callback must not hold the
// loop. Call it on the UI thread.
pub(package) function service_ended(e: jni.Env, service: jni.Object): bool {
  for ref in ended_refs(e) {
    if jni.is_same_object(e, unsafe { jni.object_from_raw(ref) }, service) != 0 {
      return true;
    }
  }
  false
}

// Lets the live loop go, or holds it again, for the kind of service with
// the bit `holder`. A loop with no activity that nothing keeps then ends.
// The loop can wait with no timeout, so a release wakes it to read its
// holders again. Call it on the UI thread.
pub(package) function hold_loop(e: jni.Env, holder: i32, on: bool): () {
  let lock = number_property(e, LOCK);
  if lock == 0 as usize {
    return;
  }
  unsafe {
    let held: i32 = c_mutex_lock(lock);
    let live = live_loop(e);
    if live != 0 as usize {
      let bits: i32 = Context.c_load_held(live);
      Context.c_store_held(live, if on { bits | holder } else { bits & ~holder });
      if !on {
        let woke = deliver(live, WAKE, 0 as usize);
      }
    }
    let freed: i32 = c_mutex_unlock(lock);
  }
}

// Ends the local frame of `jni.push_local_frame`.
function end_frame(e: jni.Env): () {
  let _ = jni.pop_local_frame(e, jni.null());
}

// The API level of the device.
function sdk_level(e: jni.Env): i32 {
  let Ok(versions) = bindings.build_version_class(e) else {
    return 0;
  };
  defer versions.release(e);
  match versions.sdk_int(e) {
    Ok(level) => level,
    Err(_) => 0,
  }
}

// A global reference to the Application of the Context `context`, or 0.
function application_of(e: jni.Env, context: usize): usize {
  let Ok(contexts) = bindings.context_class(e) else {
    return 0 as usize;
  };
  defer contexts.release(e);
  let Ok(app) = contexts.get_application_context(e, unsafe { bindings.context_from_raw(context) }) else {
    return 0 as usize;
  };
  if app.is_null() {
    return 0 as usize;
  }
  let global = jni.new_global_ref(e, app.object());
  let local: usize = jni.delete_local_ref(e, app.local());
  global.raw()
}

// Sends the message `kind` with `arg` to the loop of `ctx`, and waits for
// its reply. It gives the reply, or -1 when the loop did not take the
// message. Call it on a thread other than the loop thread.
function deliver(ctx: usize, kind: i32, arg: usize): i32 {
  unsafe {
    let size = Message.c_size();
    let msg: usize = __alloc(size as i32);
    Message { kind: kind, arg: arg }.c_store(msg);
    let reply = 0 - 1;
    let sent: i64 = c_write(Context.c_load_message_write(ctx), msg, size);
    if sent == size as i64 && c_read(Context.c_load_reply_read(ctx), msg, 1 as usize) == 1i64 {
      reply = __load_u8(msg) as i32;
    }
    __free(msg, size as i32);
    return reply;
  }
}

// Sends the event `kind` of the activity `activity` to its loop, on the UI
// thread. The loop gets the events of the activity in front. After the
// Destroy of the activity in front, the newest of the other activities of
// the loop comes in front. With no other activity, the loop ends, or it
// runs on with no activity when the app keeps it alive.
function send(activity: usize, kind: i32, arg: usize): () {
  unsafe {
    let ctx: usize = NativeActivity.c_load_instance(activity);
    if ctx == 0 as usize {
      return;
    }
    if Context.c_load_activity(ctx) != activity && !from_behind(activity, ctx, kind) {
      return;
    }
    let others = seat_count(ctx);
    if kind == DESTROY && others > 0 {
      quiet_front(ctx);
      close_views(ui_env(activity), ctx, ctx, false);
      NativeActivity.c_store_instance(activity, 0 as usize);
      enter_seat(ctx, taken_seat(ctx, others - 1));
      return;
    }
    let reply = deliver(ctx, kind, arg);
    if kind != DESTROY {
      return;
    }
    close_ui(activity, ctx);
    NativeActivity.c_store_instance(activity, 0 as usize);
    if reply == KEPT_REPLY {
      return;
    }
    let e = ui_env(activity);
    let lock = made_lock(e);
    let held: i32 = c_mutex_lock(lock);
    if live_loop(e) == ctx {
      set_property(e, LIVE, "");
    }
    let freed: i32 = c_mutex_unlock(lock);
    let a: i32 = c_close(Context.c_load_message_write(ctx));
    let b: i32 = c_close(Context.c_load_reply_read(ctx));
    let app: usize = Context.c_load_app(ctx);
    if app != 0 as usize {
      jni.delete_global_ref(e, unsafe { jni.global_from_raw(app) });
    }
    free_context(ctx);
  }
}

function on_start(activity: usize): () {
  send(activity, START, 0 as usize);
}

function on_resume(activity: usize): () {
  send(activity, RESUME, 0 as usize);
}

function on_pause(activity: usize): () {
  send(activity, PAUSE, 0 as usize);
}

function on_stop(activity: usize): () {
  send(activity, STOP, 0 as usize);
}

function on_destroy(activity: usize): () {
  send(activity, DESTROY, 0 as usize);
}

function on_configuration(activity: usize): () {
  send(activity, CONFIGURATION, 0 as usize);
}

function on_focus(activity: usize, focused: i32): () {
  if focused != 0 {
    apply_system_bars(activity);
  }
  send(activity, FOCUS, focused as usize);
}

// Applies the requested bar visibility on the UI thread.
function apply_system_bars(activity: usize): () {
  unsafe {
    let ctx: usize = NativeActivity.c_load_instance(activity);
    if ctx == 0 as usize || (Context.c_load_flags(ctx) & FLAG_IMMERSIVE_SET) == 0 {
      return;
    }
    let ui = 0;
    let fullscreen = 0;
    if (Context.c_load_flags(ctx) & FLAG_IMMERSIVE) != 0 {
      ui = IMMERSIVE_UI;
      fullscreen = bindings.WINDOW_MANAGER_LAYOUT_PARAMS_FLAG_FULLSCREEN;
    }
    let e = unsafe { jni.env_from_raw(NativeActivity.c_load_env(activity)) };
    let shown = show_bars(e, unsafe { bindings.activity_from_raw(NativeActivity.c_load_clazz(activity)) }, fullscreen, ui);
  }
}

// The Window of an activity and its decor view, as local references.
struct Decor { window: bindings.Window, view: bindings.View }

function decor_of(e: jni.Env, activity: bindings.Activity): Result[Decor, jni.JavaError] {
  let activities = bindings.activity_class(e)?;
  defer activities.release(e);
  let windows = bindings.window_class(e)?;
  defer windows.release(e);
  let window = activities.get_window(e, activity)?;
  Ok(Decor { window: window, view: windows.get_decor_view(e, window)? })
}

// Sets the fullscreen flag of the window to `fullscreen` and the
// visibility of the system bars to `ui`.
function show_bars(e: jni.Env, activity: bindings.Activity, fullscreen: i32, ui: i32): Result[(), jni.JavaError] {
  if !jni.push_local_frame(e, 8) {
    return Ok(());
  }
  defer end_frame(e);
  let windows = bindings.window_class(e)?;
  defer windows.release(e);
  let views = bindings.view_class(e)?;
  defer views.release(e);
  let decor = decor_of(e, activity)?;
  windows.set_flags(e, decor.window, fullscreen, bindings.WINDOW_MANAGER_LAYOUT_PARAMS_FLAG_FULLSCREEN)?;
  views.set_system_ui_visibility(e, decor.view, ui)
}

// From Android 15 the insets ask again once the window is there, so the
// Insets event comes after WindowCreated.
function on_window_created(activity: usize, window: usize): () {
  send(activity, WINDOW_CREATED, window);
  unsafe {
    let own = fields_of(activity);
    if own != 0 as usize {
      Context.c_store_window(own, window);
      Context.c_store_windowed(own, 1);
      if own == NativeActivity.c_load_instance(activity) && Context.c_load_insets_class(own) != 0 as usize {
        ask_insets(ui_env(activity), unsafe { jni.object_from_raw(NativeActivity.c_load_clazz(activity)) });
      }
    }
  }
}

function on_window_resized(activity: usize, window: usize): () {
  send(activity, WINDOW_RESIZED, window);
}

function on_window_redraw(activity: usize, window: usize): () {
  send(activity, WINDOW_REDRAW, window);
}

function on_window_destroyed(activity: usize, window: usize): () {
  let own = fields_of(activity);
  if own == 0 as usize {
    return;
  }
  unsafe {
    Context.c_store_windowed(own, 0);
  }
  send(activity, WINDOW_DESTROYED, window);
  unsafe {
    Context.c_store_window(own, 0 as usize);
  }
}

function on_input_created(activity: usize, queue: usize): () {
  send(activity, INPUT_CREATED, queue);
  let own = fields_of(activity);
  if own != 0 as usize {
    unsafe {
      Context.c_store_queue(own, queue);
    }
  }
}

function on_input_destroyed(activity: usize, queue: usize): () {
  let own = fields_of(activity);
  if own == 0 as usize {
    return;
  }
  send(activity, INPUT_DESTROYED, queue);
  unsafe {
    Context.c_store_queue(own, 0 as usize);
  }
}

// From Android 15 the content view covers the whole window, and the insets
// listener sends the insets instead.
function on_content_rect(activity: usize, rect: usize): () {
  unsafe {
    let ctx: usize = NativeActivity.c_load_instance(activity);
    if ctx == 0 as usize || Context.c_load_insets_class(ctx) != 0 as usize {
      return;
    }
    let Ok((w, h)) = decor_size(ui_env(activity), unsafe { bindings.activity_from_raw(NativeActivity.c_load_clazz(activity)) }) else {
      return;
    };
    if w <= 0 || h <= 0 {
      return;
    }
    let r = Rect.c_load(rect);
    deliver_insets(ctx, Rect { left: r.left.max(0), top: r.top.max(0), right: (w - r.right).max(0), bottom: (h - r.bottom).max(0) });
  }
}
```

### `the loop thread`

The looper of the loop thread has two sources: the message pipe, as ident 1, and the input queue, as ident 2. `ALooper_pollOnce` returns -3 when the timeout goes by. A negative timeout waits with no limit.

```fern
<<the loop thread>>=
const IDENT_MESSAGE: i32 = 1;

const IDENT_INPUT: i32 = 2;

// The first ident of a source that another module adds to the looper of
// the loop thread. std/android/sensors uses IDENT_SENSORS,
// std/android/camera uses IDENT_CAMERA, and std/android/ui uses IDENT_JOBS.
const IDENT_READY: i32 = 3;

pub const IDENT_SENSORS: i32 = 3;

pub const IDENT_CAMERA: i32 = 4;

// The ident of the end descriptor of a job of std/android/ui.
pub const IDENT_JOBS: i32 = 5;

// The first ident that an app can give to `watch`.
pub const IDENT_APP: i32 = 16;

// Adds the descriptor `fd` to the looper of the loop thread. While `fd` has
// bytes to read, the loop gives `Ready(ident)`. A call for a descriptor that
// the looper has changes its ident. It is false when `ident` is less than
// `IDENT_APP` or the looper refuses the descriptor. Call it on the loop
// thread, in a step.
pub function watch(fd: i32, ident: i32): bool {
  if ident < IDENT_APP {
    return false;
  }
  watch_as(fd, ident)
}

// As `watch`, for the module that owns the ident `ident`.
pub function watch_as(fd: i32, ident: i32): bool {
  if fd < 0 {
    return false;
  }
  unsafe {
    let added: i32 = c_looper_add_fd(c_looper_for_thread(), fd, ident, 1, 0 as usize, 0 as usize);
    return added == 1;
  }
}

// Takes the descriptor `fd` from the looper of the loop thread. Call it on
// the loop thread before the descriptor closes.
pub function unwatch(fd: i32): () {
  if fd < 0 {
    return;
  }
  unsafe {
    let removed: i32 = c_looper_remove_fd(c_looper_for_thread(), fd);
  }
}

const POLL_TIMEOUT: i32 = 0 - 3;

@callback("on_vsync")
function on_vsync_entry(): usize;

// The frame callback of the Choreographer, on the loop thread inside
// ALooper_pollOnce. `data` is the context.
function on_vsync(nanos: i64, data: usize): () {
  unsafe {
    Context.c_store_vsync_ns(data, nanos);
    Context.c_store_frame(data, Context.c_load_frame(data) & ~FRAME_REQUESTED | FRAME_ARRIVED);
  }
}

// Asks for a Vsync event at the next vsync. A second call before that
// vsync asks for no other. A call between a vsync and its Vsync event asks
// for the vsync after it, and the event still comes. Call it on the loop
// thread.
pub function request_frame(app: App): () {
  let ctx = app.ptr;
  unsafe {
    if (Context.c_load_frame(ctx) & FRAME_REQUESTED) != 0 {
      return;
    }
    let choreographer: usize = Context.c_load_choreographer(ctx);
    if choreographer == 0 as usize {
      choreographer = c_choreographer();
      Context.c_store_choreographer(ctx, choreographer);
    }
    if choreographer == 0 as usize {
      return;
    }
    // A vsync that came stays: its Vsync event is not lost when a step asks
    // for the next frame before the loop gives that event.
    Context.c_store_frame(ctx, Context.c_load_frame(ctx) | FRAME_REQUESTED);
    c_post_frame(choreographer, on_vsync_entry(), ctx);
  }
}

// The Vsync event of a vsync that came, which clears it.
function frame_event(ctx: usize): Option[Event] {
  unsafe {
    if (Context.c_load_frame(ctx) & FRAME_ARRIVED) == 0 {
      return None;
    }
    Context.c_store_frame(ctx, Context.c_load_frame(ctx) & ~FRAME_ARRIVED);
    return Some(Vsync(Context.c_load_vsync_ns(ctx)));
  }
}

// `alone` tells that the loop ended with no activity, so it frees its
// context itself.
struct Loop { ctx: usize, looper: usize, queue: usize, done: bool, alone: bool }

// The app keeps the loop alive, or a service of the app holds it.
// During a Destroy event, it tells that the loop runs on after it.
pub function kept(app: App): bool {
  let ctx = app.ptr;
  unsafe {
    return Context.c_load_kept(ctx) != 0 || Context.c_load_held(ctx) != 0;
  }
}

// The loop after it ends, when it has no activity and the app does not keep
// it alive. It ends only when it gets the lock, so no new activity takes it
// over at the same time. Then it is no longer the live loop.
function ended_alone(lp: Loop): Loop {
  if !detached(App { ptr: lp.ctx }) || kept(App { ptr: lp.ctx }) {
    return lp;
  }
  let e = env(App { ptr: lp.ctx });
  let lock = number_property(e, LOCK);
  unsafe {
    if lock == 0 as usize || c_mutex_trylock(lock) != 0 {
      return lp;
    }
    let out = lp;
    if detached(App { ptr: lp.ctx }) && !kept(App { ptr: lp.ctx }) {
      if live_loop(e) == lp.ctx {
        set_property(e, LIVE, "");
      }
      out = Loop { ...lp, done: true, alone: true };
    }
    let freed: i32 = c_mutex_unlock(lock);
    return out;
  }
}

// The state after the frame callback, which can run in the same poll as
// another source. The input events that are ready go to the app before the
// frame, so the frame has the newest place of each finger.
function framed[S](lp: Loop, own state: S, step: (own S, Event) => S): S {
  // The event is taken first: a step of an input event can ask for the
  // next frame, which sets the frame flags again.
  let Some(e) = frame_event(lp.ctx) else {
    return state;
  };
  state = input(lp, state, step);
  trace.begin("frame");
  state = step(state, e);
  trace.end();
  state
}

// The loop after the Destroy message, and the reply to it. The loop ends,
// or it runs on with no activity when the app keeps it alive.
function destroyed(lp: Loop): (Loop, i32) {
  unsafe {
    if kept(App { ptr: lp.ctx }) {
      Context.c_store_activity(lp.ctx, 0 as usize);
      return (lp, KEPT_REPLY);
    }
    let closed: i32 = c_close(Context.c_load_message_read(lp.ctx));
    return (Loop { ...lp, done: true }, 1);
  }
}

// Closes the pipes of the context of a loop that ended with no activity,
// and frees it.
function free_alone(ctx: usize): () {
  unsafe {
    for fd in [Context.c_load_message_read(ctx), Context.c_load_message_write(ctx), Context.c_load_reply_read(ctx), Context.c_load_reply_write(ctx)] {
      let closed: i32 = c_close(fd);
    }
    let app: usize = Context.c_load_app(ctx);
    if app != 0 as usize {
      jni.delete_global_ref(env(App { ptr: ctx }), unsafe { jni.global_from_raw(app) });
    }
    free_context(ctx);
  }
}

// Runs the loop of the app on the loop thread, from the context that `start`
// gave to it. `step` takes the state with each event and gives the next
// state, so the state can hold values that `step` must consume. `timeout`
// gives the milliseconds to wait for the next event before a Tick. It
// returns the last state after the Destroy event.
pub function run[S](app: App, own state: S, step: (own S, Event) => S, timeout: (S) => i32): S {
  let ctx = app.ptr;
  let lp = Loop { ctx: ctx, looper: c_looper_prepare(1), queue: 0 as usize, done: false, alone: false };
  unsafe {
    let added: i32 = c_looper_add_fd(lp.looper, Context.c_load_message_read(ctx), IDENT_MESSAGE, 1, 0 as usize, 0 as usize);
  }
  while !lp.done {
    let ending = detached(app) && !kept(app);
    let wait: i32 = if ending { 0 } else { timeout(state) };
    let ident: i32 = c_looper_poll_once(wait, 0 as usize, 0 as usize, 0 as usize);
    if ident == IDENT_MESSAGE {
      let (next_lp, next_state) = message(lp, state, step);
      lp = next_lp;
      state = next_state;
    } else if ident == IDENT_INPUT {
      state = input(lp, state, step);
    } else if ident >= IDENT_READY {
      state = step(state, Ready(ident));
    }
    // The UI thread frees the context after the final Destroy reply.
    if !lp.done {
      // A due Tick also runs when another event was ready at the poll.
      if ident == POLL_TIMEOUT || wait == 0 {
        state = step(state, Tick);
      }
      state = framed(lp, state, step);
      lp = ended_alone(lp);
    }
  }
  // A loop that ends with no activity gives the app its last Destroy event
  // while the context is valid.
  if lp.alone {
    state = step(state, Destroy);
    free_alone(ctx);
  }
  state
}

// A place of a pointer, and its time on the monotonic clock in nanoseconds.
pub struct TouchSample { ns: i64, x: f32, y: f32 }

// A finger, a pen or a mouse of a `Touch` event. `id` is the number that
// the pointer keeps from the time it goes down to the time it goes up.
// `tool` is 1 for a finger, 2 for a pen, 3 for a mouse and 4 for an eraser.
// `samples` has the places of the pointer from the oldest: the places that
// Android collected since the event before it, and then the place of the
// event.
pub struct TouchPointer { id: i32, tool: i32, samples: TouchSample[] }

// A pointer of a touch that a Java class got, with its one place.
@derive(ffi.CLayout)
struct Point { id: i32, tool: i32, x: f32, y: f32, ns: i64 }

// The address of a new block with one Point for each of `pointers`, or 0
// for none. `free_points` frees it.
pub(package) function points_of(pointers: TouchPointer[]): usize {
  if pointers.len() == 0 {
    return 0 as usize;
  }
  unsafe {
    let size = Point.c_size();
    let at: usize = __alloc(size as i32 * pointers.len());
    for k in 0..pointers.len() {
      let p = pointers[k];
      let place = if p.samples.len() > 0 { p.samples[p.samples.len() - 1] } else { TouchSample { ns: 0i64, x: 0.0 as f32, y: 0.0 as f32 } };
      Point { id: p.id, tool: p.tool, x: place.x, y: place.y, ns: place.ns }.c_store(at + k as usize * size);
    }
    return at;
  }
}

// The pointers of the `n` Points at `at`.
pub(package) function pointers_of(at: usize, n: i32): TouchPointer[] {
  let out: TouchPointer[] = [];
  unsafe {
    for k in 0..n {
      let p = Point.c_load(at + k as usize * Point.c_size());
      out = out.append(TouchPointer { id: p.id, tool: p.tool, samples: [TouchSample { ns: p.ns, x: p.x, y: p.y }] });
    }
  }
  out
}

// Frees the block of `n` Points at `at`, or does nothing for 0.
pub(package) function free_points(at: usize, n: i32): () {
  if at != 0 as usize {
    unsafe {
      __free(at, Point.c_size() as i32 * n);
    }
  }
}

// The touch of the android.view.MotionEvent `motion`: its action, the
// index of the pointer of an action 5 or 6, and the pointers. Each pointer
// has one place, with the time of the event on the monotonic clock. It is
// None when the event has no pointer or a call throws.
pub(package) function motion_touch(e: jni.Env, motion: jni.Object): Option[(i32, i32, TouchPointer[])] {
  let class = jni.get_object_class(e, motion);
  let none = jni.jvalue_alloc(0);
  let action: i32 = jni.call_int_method_a(e, motion, jni.get_method_id(e, class.borrow(), "getActionMasked", "()I"), none);
  let index: i32 = jni.call_int_method_a(e, motion, jni.get_method_id(e, class.borrow(), "getActionIndex", "()I"), none);
  let count: i32 = jni.call_int_method_a(e, motion, jni.get_method_id(e, class.borrow(), "getPointerCount", "()I"), none);
  let ms: usize = jni.call_long_method_a(e, motion, jni.get_method_id(e, class.borrow(), "getEventTime", "()J"), none);
  jni.free_args(none);
  let id_of = jni.get_method_id(e, class.borrow(), "getPointerId", "(I)I");
  let tool_of = jni.get_method_id(e, class.borrow(), "getToolType", "(I)I");
  let x_of = jni.get_method_id(e, class.borrow(), "getX", "(I)F");
  let y_of = jni.get_method_id(e, class.borrow(), "getY", "(I)F");
  let pointers: TouchPointer[] = [];
  if jni.check(e).is_ok() {
    for k in 0..count {
      let which = jni.jvalues([k as usize]);
      let sample = TouchSample { ns: ms as i64 * 1000000i64, x: jni.call_float_method_a(e, motion, x_of, which), y: jni.call_float_method_a(e, motion, y_of, which) };
      pointers = pointers.append(TouchPointer { id: jni.call_int_method_a(e, motion, id_of, which), tool: jni.call_int_method_a(e, motion, tool_of, which), samples: [sample] });
      jni.free_args(which);
    }
  }
  let dropped: usize = jni.delete_local_class(e, class);
  if jni.check(e).is_err() || pointers.len() == 0 {
    return None;
  }
  Some((action, index, pointers))
}

// The pointers of the `Touch` event of the step that runs now. It is empty
// outside the step of a `Touch` event. Call it on the loop thread.
pub function touch_pointers(app: App): TouchPointer[] {
  let ctx = app.ptr;
  let out: TouchPointer[] = [];
  unsafe {
    let ev: usize = motion_of(ctx);
    if ev == 0 as usize {
      return out;
    }
    let count = c_motion_pointer_count(ev) as i32;
    let history = c_motion_history_size(ev) as i32;
    for p in 0..count {
      let at = p as usize;
      let samples: TouchSample[] = [];
      for i in 0..history {
        samples = samples.append(TouchSample { ns: c_motion_historical_time(ev, i as usize), x: c_motion_historical_x(ev, at, i as usize), y: c_motion_historical_y(ev, at, i as usize) });
      }
      samples = samples.append(TouchSample { ns: c_motion_time(ev), x: c_motion_x(ev, at), y: c_motion_y(ev, at) });
      out = out.append(TouchPointer { id: c_motion_pointer_id(ev, at), tool: c_motion_tool_type(ev, at), samples: samples });
    }
  }
  out
}

// The index in `touch_pointers` of the pointer that the `Touch` event of
// the step that runs now is about: the pointer that went down for the
// action 5, or that went up for the action 6. It is 0 for each other
// action, and outside the step of a `Touch` event.
pub function touch_index(app: App): i32 {
  let ctx = app.ptr;
  unsafe {
    let ev: usize = motion_of(ctx);
    if ev == 0 as usize {
      return 0;
    }
    return c_motion_action(ev) >> 8 & 255;
  }
}

const EVENT_KEY: i32 = 1;

const EVENT_MOTION: i32 = 2;

// The input event of the step that runs now when it has the type `kind`,
// or 0.
function input_of(ctx: usize, kind: i32): usize {
  unsafe {
    let ev: usize = Context.c_load_input(ctx);
    if ev == 0 as usize || c_event_type(ev) != kind {
      return 0 as usize;
    }
    return ev;
  }
}

// The motion event of the `Touch` or `Joystick` step that runs now, or 0.
function motion_of(ctx: usize): usize {
  input_of(ctx, EVENT_MOTION)
}

// The bits of a source that tell its class: a pointer has a place on the
// screen, and a joystick has axes only.
const SOURCE_CLASS_POINTER: i32 = 2;

const SOURCE_CLASS_JOYSTICK: i32 = 16;

// The sources of an input event. A source is a set of bits, and one device
// can have more than one: test a source `s` with `(s & SOURCE_MOUSE) ==
// SOURCE_MOUSE`.
pub const SOURCE_KEYBOARD: i32 = 257;

pub const SOURCE_DPAD: i32 = 513;

pub const SOURCE_GAMEPAD: i32 = 1025;

pub const SOURCE_TOUCHSCREEN: i32 = 4098;

pub const SOURCE_MOUSE: i32 = 8194;

pub const SOURCE_STYLUS: i32 = 16386;

pub const SOURCE_JOYSTICK: i32 = 16777232;

// The axes of a motion event. PRESSURE is from 0 to 1 for a pen. SIZE is
// the part of the screen that a finger covers. ORIENTATION is the angle of
// a pen in radians, 0 for a pen that points up the screen, and TILT is its
// angle from the line that stands on the screen. DISTANCE is that of a pen
// that hovers. VSCROLL and HSCROLL are the steps of a wheel in an event
// with the action 8. X, Y, Z and RZ are the two sticks of a gamepad, from
// -1 to 1. HAT_X and HAT_Y are its D-pad, and LTRIGGER and RTRIGGER are its
// triggers, from 0 to 1.
pub const AXIS_X: i32 = 0;

pub const AXIS_Y: i32 = 1;

pub const AXIS_PRESSURE: i32 = 2;

pub const AXIS_SIZE: i32 = 3;

pub const AXIS_ORIENTATION: i32 = 8;

pub const AXIS_VSCROLL: i32 = 9;

pub const AXIS_HSCROLL: i32 = 10;

pub const AXIS_Z: i32 = 11;

pub const AXIS_RX: i32 = 12;

pub const AXIS_RY: i32 = 13;

pub const AXIS_RZ: i32 = 14;

pub const AXIS_HAT_X: i32 = 15;

pub const AXIS_HAT_Y: i32 = 16;

pub const AXIS_LTRIGGER: i32 = 17;

pub const AXIS_RTRIGGER: i32 = 18;

pub const AXIS_DISTANCE: i32 = 24;

pub const AXIS_TILT: i32 = 25;

// The buttons of `motion_buttons`: the three buttons of a mouse, its back
// and forward buttons, and the two buttons of a pen.
pub const BUTTON_PRIMARY: i32 = 1;

pub const BUTTON_SECONDARY: i32 = 2;

pub const BUTTON_TERTIARY: i32 = 4;

pub const BUTTON_BACK: i32 = 8;

pub const BUTTON_FORWARD: i32 = 16;

pub const BUTTON_STYLUS_PRIMARY: i32 = 32;

pub const BUTTON_STYLUS_SECONDARY: i32 = 64;

// The keys of `motion_meta` and `key_meta` that are down.
pub const META_SHIFT: i32 = 1;

pub const META_ALT: i32 = 2;

pub const META_CTRL: i32 = 4096;

pub const META_META: i32 = 65536;

// The source of the `Touch` or `Joystick` event of the step that runs now.
// It is 0 outside such a step. Call it on the loop thread.
pub function motion_source(app: App): i32 {
  let ctx = app.ptr;
  let ev = motion_of(ctx);
  if ev == 0 as usize {
    return 0;
  }
  unsafe {
    return c_event_source(ev);
  }
}

// The number of the device of the `Touch` or `Joystick` event of the step
// that runs now. It is 0 outside such a step.
pub function motion_device(app: App): i32 {
  let ctx = app.ptr;
  let ev = motion_of(ctx);
  if ev == 0 as usize {
    return 0;
  }
  unsafe {
    return c_event_device(ev);
  }
}

// The BUTTON_ bits of the buttons that are down in the `Touch` event of the
// step that runs now. It is 0 outside such a step.
pub function motion_buttons(app: App): i32 {
  let ctx = app.ptr;
  let ev = motion_of(ctx);
  if ev == 0 as usize {
    return 0;
  }
  unsafe {
    return c_motion_buttons(ev);
  }
}

// The META_ bits of the keys that are down in the `Touch` or `Joystick`
// event of the step that runs now. It is 0 outside such a step.
pub function motion_meta(app: App): i32 {
  let ctx = app.ptr;
  let ev = motion_of(ctx);
  if ev == 0 as usize {
    return 0;
  }
  unsafe {
    return c_motion_meta(ev);
  }
}

// The values of the axis `axis` of the pointer with the index `pointer` in
// the `Touch` or `Joystick` event of the step that runs now, from the
// oldest. They go with the samples of `touch_pointers`: the last one is
// the value of the event. A `Joystick` event has the one pointer 0. It is
// empty outside such a step and for a pointer that the event does not have.
// An axis that the device does not have gives 0.
pub function motion_axis(app: App, pointer: i32, axis: i32): f32[] {
  let ctx = app.ptr;
  let out: f32[] = [];
  let ev = motion_of(ctx);
  if ev == 0 as usize {
    return out;
  }
  unsafe {
    if pointer < 0 || pointer >= c_motion_pointer_count(ev) as i32 {
      return out;
    }
    let at = pointer as usize;
    for i in 0..c_motion_history_size(ev) as i32 {
      out = out.append(c_motion_historical_axis(ev, axis, at, i as usize));
    }
    return out.append(c_motion_axis(ev, axis, at));
  }
}

// With `on`, the loop gives a `Joystick` event for each move of a stick, a
// trigger or the D-pad of a gamepad. Without it, the loop leaves those
// events to Android, which makes D-pad keys of the left stick and of the
// D-pad. Call it on the loop thread.
pub function joystick_events(app: App, on: bool): () {
  let ctx = app.ptr;
  unsafe {
    let flags: i32 = Context.c_load_flags(ctx);
    Context.c_store_flags(ctx, if on { flags | FLAG_JOYSTICK } else { flags & ~FLAG_JOYSTICK });
  }
}

// With `on`, the app handles the volume up key and the volume down key
// (24 and 25): the system does not change the volume after their `Key`
// events. Without it, the system changes the volume. Call it on the loop
// thread.
pub function volume_keys(app: App, on: bool): () {
  let ctx = app.ptr;
  unsafe {
    let flags: i32 = Context.c_load_flags(ctx);
    Context.c_store_flags(ctx, if on { flags | FLAG_VOLUME_KEYS } else { flags & ~FLAG_VOLUME_KEYS });
  }
}

// The META_ bits of the keys that are down in the `Key` event of the step
// that runs now. It is 0 outside such a step. Call it on the loop thread.
pub function key_meta(app: App): i32 {
  let ctx = app.ptr;
  let ev = input_of(ctx, EVENT_KEY);
  if ev == 0 as usize {
    return 0;
  }
  unsafe {
    return c_key_meta(ev);
  }
}

// The source of the `Key` event of the step that runs now, such as
// SOURCE_KEYBOARD or SOURCE_GAMEPAD. It is 0 outside such a step.
pub function key_source(app: App): i32 {
  let ctx = app.ptr;
  let ev = input_of(ctx, EVENT_KEY);
  if ev == 0 as usize {
    return 0;
  }
  unsafe {
    return c_event_source(ev);
  }
}

// The number of the device of the `Key` event of the step that runs now.
// It is 0 outside such a step.
pub function key_device(app: App): i32 {
  let ctx = app.ptr;
  let ev = input_of(ctx, EVENT_KEY);
  if ev == 0 as usize {
    return 0;
  }
  unsafe {
    return c_event_device(ev);
  }
}

// The number of times that the key of the `Key` event of the step that
// runs now repeated: 0 for the first down of a key that a person holds.
// It is 0 outside such a step.
pub function key_repeat(app: App): i32 {
  let ctx = app.ptr;
  let ev = input_of(ctx, EVENT_KEY);
  if ev == 0 as usize {
    return 0;
  }
  unsafe {
    return c_key_repeat(ev);
  }
}

// The character that the key of the `Key` event of the step that runs now
// types with the META_ bits `meta` on its keyboard. It is 0 for a key that
// types no character, for a dead key, and outside such a step.
pub function key_character(app: App, meta: i32): i32 {
  let ctx = app.ptr;
  let ev = input_of(ctx, EVENT_KEY);
  if ev == 0 as usize {
    return 0;
  }
  unsafe {
    let c = key_char(ctx, c_event_device(ev), c_key_code(ev), meta);
    return if c > 0 { c } else { 0 };
  }
}

// Reads one message from the UI thread, handles it, and replies.
function message[S](lp: Loop, own state: S, step: (own S, Event) => S): (Loop, S) {
  unsafe {
    let size = Message.c_size();
    let msg: usize = __alloc(size as i32);
    let got: i64 = c_read(Context.c_load_message_read(lp.ctx), msg, size);
    let m = Message.c_load(msg);
    let kind: i32 = m.kind;
    let arg: usize = m.arg;
    if got != size as i64 {
      kind = 0;
    }
    if kind == INPUT_CREATED {
      c_queue_attach(arg, lp.looper, IDENT_INPUT, 0 as usize, 0 as usize);
      lp = Loop { ...lp, queue: arg };
    } else if kind == INPUT_DESTROYED {
      c_queue_detach(arg);
      lp = Loop { ...lp, queue: 0 as usize };
    } else if kind == BACK {
      if new_back(lp.ctx, BACK_FROM_CALLBACK, clock.monotonic_nanos()) {
        state = step(state, Key(KEY_BACK, 0));
        state = step(state, Key(KEY_BACK, 1));
      }
    } else if kind != 0 {
      state = step(state, message_event(kind, arg));
    }
    let reply = 1;
    if kind == DESTROY {
      let (after, answer) = destroyed(lp);
      lp = after;
      reply = answer;
    }
    let ends = lp.done;
    let reply_fd: i32 = Context.c_load_reply_write(lp.ctx);
    if ends {
      Context.c_store_reply_write(lp.ctx, 0 - 1);
    }
    __store_u8(msg, reply);
    let sent: i64 = c_write(reply_fd, msg, 1 as usize);
    if ends {
      let closed_reply: i32 = c_close(reply_fd);
    }
    __free(msg, size as i32);
    return (lp, state);
  }
}

// Gives each pending input event to `step`.
function input[S](lp: Loop, own state: S, step: (own S, Event) => S): S {
  if lp.queue == 0 as usize {
    return state;
  }
  unsafe {
    let slot: usize = __alloc(8);
    while c_queue_get_event(lp.queue, slot) >= 0 {
      let ev: usize = __load_ptr(slot);
      if c_queue_pre_dispatch(lp.queue, ev) == 0 {
        let kind: i32 = c_event_type(ev);
        let handled = 0;
        Context.c_store_input(lp.ctx, ev);
        if kind == EVENT_MOTION && (c_event_source(ev) & SOURCE_CLASS_POINTER) != 0 {
          let action: i32 = c_motion_action(ev) & 255;
          let x: f32 = c_motion_x(ev, 0 as usize);
          let y: f32 = c_motion_y(ev, 0 as usize);
          hover(lp.ctx, action, x as i32, y as i32);
          state = step(state, Touch(action, x, y));
          handled = 1;
        } else if kind == EVENT_MOTION {
          // Android makes D-pad keys of a joystick event that the app did
          // not handle.
          if (c_event_source(ev) & SOURCE_CLASS_JOYSTICK) != 0 && (Context.c_load_flags(lp.ctx) & FLAG_JOYSTICK) != 0 {
            state = step(state, Joystick(c_event_device(ev)));
            handled = 1;
          }
        } else if kind == EVENT_KEY && back_by_callback(lp.ctx, c_key_code(ev)) {
          if queue_back(lp.ctx, c_key_action(ev), clock.monotonic_nanos()) {
            state = step(state, Key(KEY_BACK, 0));
            state = step(state, Key(KEY_BACK, 1));
          }
          handled = 1;
        } else if kind == EVENT_KEY {
          let code: i32 = c_key_code(ev);
          let action: i32 = c_key_action(ev);
          state = step(state, Key(code, action));
          if action == 0 && !system_key(code) {
            let c: i32 = key_char(lp.ctx, c_event_device(ev), code, c_key_meta(ev));
            if c > 0 {
              state = step(state, Char(c));
            }
          }
          if !left_to_system(lp.ctx, code) {
            handled = 1;
          }
        }
        Context.c_store_input(lp.ctx, 0 as usize);
        c_queue_finish_event(lp.queue, ev, handled);
      }
    }
    __free(slot, 8);
  }
  state
}

// True for the back key while the activity has a back callback. Android
// then gives a back to the callback, to the input queue, or to both.
function back_by_callback(ctx: usize, code: i32): bool {
  unsafe {
    return code == KEY_BACK && Context.c_load_back_class(ctx) != 0 as usize;
  }
}

// Where a back comes from.
const BACK_FROM_CALLBACK: i32 = 1;

const BACK_FROM_QUEUE: i32 = 2;

// The longest time between the two reports of one press of the back key.
const BACK_PAIR_NS: i64 = 300000000i64;

// True when the back key of the input queue, with the action `action` at
// the time `now`, is a press for the app. The keyboard of the system takes
// a back that comes while it shows, and the input queue gives that key too.
function queue_back(ctx: usize, action: i32, now: i64): bool {
  unsafe {
    let shows = Context.c_load_ime(ctx) != 0;
    if action == 0 {
      Context.c_store_back_ime(ctx, if shows { 1 } else { 0 });
      return false;
    }
    if action != 1 {
      return false;
    }
    let taken = shows || Context.c_load_back_ime(ctx) != 0;
    Context.c_store_back_ime(ctx, 0);
    return !taken && new_back(ctx, BACK_FROM_QUEUE, now);
  }
}

// True when the back that came from `from` at the time `now` is a new
// press. It is false for the second report of a press, which comes from the
// other source soon after the first.
function new_back(ctx: usize, from: i32, now: i64): bool {
  unsafe {
    let last: i64 = Context.c_load_back_ns(ctx);
    let other = Context.c_load_back_from(ctx) != from;
    if last != 0i64 && other && now - last < BACK_PAIR_NS {
      return false;
    }
    Context.c_store_back_ns(ctx, now);
    Context.c_store_back_from(ctx, from);
    return true;
  }
}

// The character that key `code` types with the shift state `meta` on the
// keyboard `device`, or 0 when it types none. KeyCharacterMap.get sets the
// top bit for a dead key, which types nothing alone.
function key_char(ctx: usize, device: i32, code: i32, meta: i32): i32 {
  let e = env(App { ptr: ctx });
  if !jni.push_local_frame(e, 8) {
    return 0;
  }
  defer end_frame(e);
  let Ok(maps) = bindings.key_character_map_class(e) else {
    return 0;
  };
  defer maps.release(e);
  let Ok(map) = maps.load(e, device) else {
    return 0;
  };
  if map.is_null() {
    return 0;
  }
  match maps.get(e, map, code, meta) {
    Ok(c) => c,
    Err(_) => 0,
  }
}

// The keys that the system handles after the app: the volume keys, the
// mute key, the headset hook, and the media keys from play/pause (85) to
// fast forward (90), play (126), pause (127), record (130), audio track
// (222), and skip and step (272 to 275). The system gives a media key to
// the media session that plays.
// True for a key that the system handles after the step of the app. A
// volume key is not such a key after `volume_keys`.
function left_to_system(ctx: usize, code: i32): bool {
  unsafe {
    if (code == 24 || code == 25) && (Context.c_load_flags(ctx) & FLAG_VOLUME_KEYS) != 0 {
      return false;
    }
  }
  system_key(code)
}

function system_key(code: i32): bool {
  code == 24 || code == 25 || code == 164 || code == 79 || code >= 85 && code <= 90 || code == 126 || code == 127 || code == 130 || code == 222 || code >= 272 && code <= 275
}

// JNIInvokeInterface of jni.h, the functions of a JavaVM.
@derive(ffi.CLayout)
struct InvokeInterface { reserved0: usize, reserved1: usize, reserved2: usize, destroy_java_vm: usize, attach_current_thread: usize, detach_current_thread: usize, get_env: usize, attach_current_thread_as_daemon: usize }

// Attaches the loop thread to the JVM of the activity, and keeps its
// JNIEnv in the context.
function attach(ctx: usize): usize {
  unsafe {
    let vm: usize = Context.c_load_vm(ctx);
    let attach_fn: usize = InvokeInterface.c_load_attach_current_thread(__load_ptr(vm));
    let ignored: usize = __c_call3(attach_fn, vm, ctx + Context.c_offset_env(), 0 as usize);
    return vm;
  }
}

function detach(vm: usize): () {
  unsafe {
    let detach_fn: usize = InvokeInterface.c_load_detach_current_thread(__load_ptr(vm));
    let ignored: usize = __c_call1(detach_fn, vm);
  }
}

@callback("loop_thread")
function loop_thread_entry(): usize;

// The start function of the loop thread. The thread is attached to the JVM
// while the function of the app runs, also after `run` frees the context.
function loop_thread(ctx: usize): usize {
  unsafe {
    let vm: usize = attach(ctx);
    let ignored: usize = __c_call1(Context.c_load_entry(ctx), ctx);
    detach(vm);
  }
  0 as usize
}

// The JNIEnv of the loop thread. It is valid on the loop thread until the
// function of the app returns.
pub function env(app: App): jni.Env {
  let ctx = app.ptr;
  unsafe {
    return unsafe { jni.env_from_raw(Context.c_load_env(ctx)) };
  }
}

// The global reference of the NativeActivity object.
pub function activity_object(app: App): jni.Object {
  unsafe {
    return jni.object_from_raw(activity_ref(app.ptr));
  }
}

function activity_ref(ctx: usize): usize {
  unsafe {
    let activity: usize = Context.c_load_activity(ctx);
    if activity == 0 as usize {
      return Context.c_load_app(ctx);
    }
    return NativeActivity.c_load_clazz(activity);
  }
}

// The name of the Java class of the activity in front of the loop, such as
// "android.app.NativeActivity", or "" while the loop has no activity. An
// app with more than one activity reads it at a `Posted(FRONT, _)` event.
// Call it on the loop thread.
pub function activity_name(app: App): string {
  let ctx = app.ptr;
  if detached(app) {
    return "";
  }
  let e = env(app);
  if !jni.push_local_frame(e, 4) {
    return "";
  }
  defer end_frame(e);
  let class = jni.get_object_class(e, unsafe { jni.object_from_raw(activity_ref(ctx)) });
  let name = jni.call_object(e, class.object(), "getName", "()Ljava/lang/String;", []);
  if name.is_null() {
    return "";
  }
  jni.string_of(e, name.object())
}

// The loop runs now with no activity, after a Destroy that `keep_alive`
// kept it through. Then `activity_object` gives the Application Context.
pub function detached(app: App): bool {
  let ctx = app.ptr;
  unsafe {
    return Context.c_load_activity(ctx) == 0 as usize;
  }
}

// The action of the Java Intent `intent`.
pub function intent_action(e: jni.Env, intent: jni.Object): string {
  let Ok(intents) = bindings.intent_class(e) else {
    return "";
  };
  defer intents.release(e);
  match intents.get_action(e, unsafe { bindings.intent_from_raw(intent.raw()) }) {
    Ok(action) => action,
    Err(_) => "",
  }
}

// The API level of the device.
pub function sdk_version(app: App): i32 {
  let ctx = app.ptr;
  unsafe {
    return Context.c_load_sdk(ctx);
  }
}

// The directory of the private files of the app, or "" when the activity
// gives none. Other apps cannot read the files in it. Android can back up these files
// or transfer them to a new device. Keep secrets in
// `no_backup_dir`.
pub function data_dir(app: App): string {
  let ctx = app.ptr;
  if detached(app) {
    return files_dir(ctx);
  }
  let bytes: u8[] = [];
  unsafe {
    let path: usize = NativeActivity.c_load_internal_data_path(Context.c_load_activity(ctx));
    if path == 0 as usize {
      return "";
    }
    let i = 0;
    while i < 4096 && __load_u8(path + i as usize) != 0 {
      bytes = bytes.append(__load_u8(path + i as usize) as u8);
      i += 1;
    }
  }
  utf8.from_bytes_lossy(bytes)
}

// The directory of the private files of the app that Android does not copy
// to a backup or to a new device, or "" when there is none. Keep keys here.
// Call it on the loop thread.
pub function no_backup_dir(app: App): string {
  let ctx = app.ptr;
  context_dir(ctx, NoBackup)
}

// The directory for files that the app can make again, such as images from
// the network, or "". Android deletes files in it when storage runs low,
// and does not back it up.
pub function cache_dir(app: App): string {
  let ctx = app.ptr;
  context_dir(ctx, Cache)
}

// The path of the executable of the program `name` that `fern -apk` put in
// the APK with `-apk-program`, or "" when the Context gives no directory.
// Android extracts the program at install, and the app can start that file
// with `std/process` or `std/pty`. An app cannot start a file that it wrote
// to its own directories. Call it on the loop thread.
pub function program_path(app: App, name: string): string {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return "";
  }
  defer end_frame(e);
  let Ok(contexts) = bindings.context_class(e) else {
    return "";
  };
  defer contexts.release(e);
  let Ok(infos) = bindings.application_info_class(e) else {
    return "";
  };
  defer infos.release(e);
  let Ok(info) = contexts.get_application_info(e, unsafe { bindings.context_from_raw(activity_ref(ctx)) }) else {
    return "";
  };
  if info.is_null() {
    return "";
  }
  match infos.native_library_dir(e, info) {
    Ok(dir) => if dir.len() == 0 { "" } else { dir + "/lib" + name + ".so" },
    Err(_) => "",
  }
}

// A directory of the app that a Context gives.
enum AppDir { NoBackup, Cache, Files }

// The absolute path of the directory `which` of the app, or "" when the
// Context throws or gives none.
function context_dir(ctx: usize, which: AppDir): string {
  let e = env(App { ptr: ctx });
  if !jni.push_local_frame(e, 8) {
    return "";
  }
  defer end_frame(e);
  let Ok(contexts) = bindings.context_class(e) else {
    return "";
  };
  defer contexts.release(e);
  let Ok(files) = bindings.file_class(e) else {
    return "";
  };
  defer files.release(e);
  let context = unsafe { bindings.context_from_raw(activity_ref(ctx)) };
  let got = match which {
    NoBackup => contexts.get_no_backup_files_dir(e, context),
    Cache => contexts.get_cache_dir(e, context),
    Files => contexts.get_files_dir(e, context),
  };
  let Ok(dir) = got else {
    return "";
  };
  if dir.is_null() {
    return "";
  }
  match files.get_absolute_path(e, dir) {
    Ok(path) => path,
    Err(_) => "",
  }
}

// The app has permission `name`, such as "android.permission.RECORD_AUDIO".
// Call it on the loop thread.
pub function has_permission(app: App, name: string): bool {
  let ctx = app.ptr;
  let e = env(app);
  let Ok(contexts) = bindings.context_class(e) else {
    return false;
  };
  defer contexts.release(e);
  match contexts.check_self_permission(e, unsafe { bindings.context_from_raw(activity_ref(ctx)) }, name) {
    Ok(granted) => granted == bindings.PACKAGE_MANAGER_PERMISSION_GRANTED,
    Err(_) => false,
  }
}

// Asks the user for the permissions `names`. The activity pauses while the
// dialog shows, so check has_permission again at the next Resume. A loop
// with no activity shows no dialog. Call it on the loop thread.
pub function request_permissions(app: App, names: string[]): () {
  let ctx = app.ptr;
  if detached(app) {
    return;
  }
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return;
  }
  defer end_frame(e);
  let Ok(activities) = bindings.activity_class(e) else {
    return;
  };
  defer activities.release(e);
  let array = jni.string_array(e, names);
  let asked = activities.request_permissions(e, unsafe { bindings.activity_from_raw(activity_ref(ctx)) }, array.object(), 1);
}

// Asks the activity in front to finish. The Destroy event follows, or a
// `Posted(FRONT, _)` event when the loop has another activity.
pub function finish(app: App): () {
  let ctx = app.ptr;
  if detached(app) {
    return;
  }
  unsafe {
    c_activity_finish(Context.c_load_activity(ctx));
  }
}

// The directory of the private files of the Application Context.
function files_dir(ctx: usize): string {
  context_dir(ctx, Files)
}

// Keeps the screen on while the window shows, or stops that.
pub function keep_screen_on(app: App, on: bool): () {
  let ctx = app.ptr;
  if detached(app) {
    return;
  }
  unsafe {
    let activity: usize = Context.c_load_activity(ctx);
    if on {
      c_activity_window_flags(activity, 128, 0);
    } else {
      c_activity_window_flags(activity, 0, 128);
    }
  }
}

// WINDOW_FORMAT_RGBA_8888, a window format with an alpha.
const FORMAT_TRANSLUCENT: i32 = 1;

// WINDOW_FORMAT_RGB_565, the window format that NativeActivity starts with.
const FORMAT_OPAQUE: i32 = 4;

// Makes the window translucent, or opaque again. The thing behind a
// translucent window shows through each pixel that the app draws with an
// alpha below 1. In an app with `home` set, that thing is the wallpaper of
// the system. Android makes a new surface for the window, so the
// WindowDestroyed and WindowCreated events follow.
pub function translucent(app: App, on: bool): () {
  let ctx = app.ptr;
  if detached(app) {
    return;
  }
  unsafe {
    let activity: usize = Context.c_load_activity(ctx);
    if on {
      c_activity_window_format(activity, FORMAT_TRANSLUCENT);
    } else {
      c_activity_window_format(activity, FORMAT_OPAQUE);
    }
  }
}

// Hides the status bar and the navigation bar, or shows them again. A
// swipe from the edge shows hidden bars for a short time.
pub function immersive(app: App, on: bool): () {
  let ctx = app.ptr;
  unsafe {
    let flags: i32 = Context.c_load_flags(ctx) | FLAG_IMMERSIVE_SET;
    if on {
      Context.c_store_flags(ctx, flags | FLAG_IMMERSIVE);
    } else {
      Context.c_store_flags(ctx, flags & ~FLAG_IMMERSIVE);
    }
  }
  ui_request(ctx, UiRequest { op: SYSTEM_BARS, a: 0, b: 0, data: 0 as usize });
}

// Android collects the places of a finger that moves, and gives them to
// the app at the next frame of the display. With `on`, Android gives each
// place to the app at once, so a frame has places that are not one frame
// old. Android 11 and later do this. On Android 10, the call does nothing.
pub function unbatched_touch(app: App, on: bool): () {
  let ctx = app.ptr;
  let a = 0;
  if on {
    a = 1;
  }
  ui_request(ctx, UiRequest { op: TOUCH_AT_ONCE, a: a, b: 0, data: 0 as usize });
}

// Does the request of `unbatched_touch` on the UI thread.
function touch_at_once(ctx: usize, on: bool): () {
  unsafe {
    if Context.c_load_sdk(ctx) < 30 {
      return;
    }
    let activity: usize = Context.c_load_activity(ctx);
    let e = unsafe { jni.env_from_raw(NativeActivity.c_load_env(activity)) };
    // SOURCE_CLASS_POINTER is touch screens, pens and mice.
    let source = if on { bindings.INPUT_DEVICE_SOURCE_CLASS_POINTER } else { 0 };
    let asked = dispatch_at_once(e, unsafe { bindings.activity_from_raw(NativeActivity.c_load_clazz(activity)) }, source);
  }
}

function dispatch_at_once(e: jni.Env, activity: bindings.Activity, source: i32): Result[(), jni.JavaError] {
  if !jni.push_local_frame(e, 8) {
    return Ok(());
  }
  defer end_frame(e);
  let views = bindings.view_class(e)?;
  defer views.release(e);
  let decor = decor_of(e, activity)?;
  views.request_unbuffered_dispatch(e, decor.view, source)
}

// Makes the phone give the short vibration of a key. The phone gives none
// when the person has the vibration of touches off. It needs no permission.
pub function tap(app: App): () {
  let ctx = app.ptr;
  ui_request(ctx, UiRequest { op: TAP, a: 0, b: 0, data: 0 as usize });
}

// HapticFeedbackConstants.KEYBOARD_TAP.
const KEYBOARD_TAP: i32 = 3;

// Does the request of `tap` on the UI thread.
function tapped(ctx: usize): () {
  unsafe {
    let activity: usize = Context.c_load_activity(ctx);
    let e = unsafe { jni.env_from_raw(NativeActivity.c_load_env(activity)) };
    let felt = haptic(e, unsafe { bindings.activity_from_raw(NativeActivity.c_load_clazz(activity)) });
  }
}

function haptic(e: jni.Env, activity: bindings.Activity): Result[bool, jni.JavaError] {
  if !jni.push_local_frame(e, 8) {
    return Ok(false);
  }
  defer end_frame(e);
  let views = bindings.view_class(e)?;
  defer views.release(e);
  let decor = decor_of(e, activity)?;
  views.perform_haptic_feedback(e, decor.view, KEYBOARD_TAP)
}

// Asks Android for the mode of the display with the most refreshes in a
// second, at the size that the display has now, while the window shows.
// Without it, a display with more than one rate can stay at its low rate.
pub function prefer_fast_display(app: App): () {
  let ctx = app.ptr;
  ui_request(ctx, UiRequest { op: FAST_DISPLAY, a: 0, b: 0, data: 0 as usize });
}

// Does the request of `prefer_fast_display` on the UI thread.
function fast_display(activity: usize): () {
  unsafe {
    let e = unsafe { jni.env_from_raw(NativeActivity.c_load_env(activity)) };
    let obj = unsafe { bindings.activity_from_raw(NativeActivity.c_load_clazz(activity)) };
    if !jni.push_local_frame(e, 16) {
      return;
    }
    defer end_frame(e);
    let Ok(modes) = bindings.display_mode_class(e) else {
      return;
    };
    defer modes.release(e);
    let asked = match fastest_mode(e, modes, obj) {
      Ok(best) => prefer_mode(e, obj, best),
      Err(err) => Err(err),
    };
  }
}

// The size, the rate and the ID of a mode of a display.
struct ModeFacts { width: i32, height: i32, rate: f32, id: i32 }

function mode_facts(e: jni.Env, modes: bindings.Display_ModeClass, mode: bindings.Display_Mode): Result[ModeFacts, jni.JavaError] {
  let width = modes.get_physical_width(e, mode)?;
  let height = modes.get_physical_height(e, mode)?;
  let rate = modes.get_refresh_rate(e, mode)?;
  Ok(ModeFacts { width: width, height: height, rate: rate, id: modes.get_mode_id(e, mode)? })
}

// The ID of the mode of the display of `activity` with the most refreshes
// in a second, at the size that the display has now.
function fastest_mode(e: jni.Env, modes: bindings.Display_ModeClass, activity: bindings.Activity): Result[i32, jni.JavaError] {
  let activities = bindings.activity_class(e)?;
  defer activities.release(e);
  let managers = bindings.window_manager_class(e)?;
  defer managers.release(e);
  let displays = bindings.display_class(e)?;
  defer displays.release(e);
  let display = managers.get_default_display(e, activities.get_window_manager(e, activity)?)?;
  let now = mode_facts(e, modes, displays.get_mode(e, display)?)?;
  let all = displays.get_supported_modes(e, display)?;
  let best = now.id;
  let rate = now.rate;
  for i in 0..jni.get_array_length(e, all) {
    let mode = unsafe { bindings.display_mode_from_raw(jni.get_object_array_element(e, all, i).raw()) };
    let facts = mode_facts(e, modes, mode)?;
    if facts.width == now.width && facts.height == now.height && facts.rate > rate + 0.5 as f32 {
      rate = facts.rate;
      best = facts.id;
    }
    let dropped: usize = jni.delete_local_ref(e, mode.local());
  }
  Ok(best)
}

// Asks the window of `activity` for the display mode with the ID `mode`.
function prefer_mode(e: jni.Env, activity: bindings.Activity, mode: i32): Result[(), jni.JavaError] {
  let activities = bindings.activity_class(e)?;
  defer activities.release(e);
  let windows = bindings.window_class(e)?;
  defer windows.release(e);
  let params = bindings.window_manager_layout_params_class(e)?;
  defer params.release(e);
  let window = activities.get_window(e, activity)?;
  let attrs = windows.get_attributes(e, window)?;
  params.set_preferred_display_mode_id(e, attrs, mode)?;
  windows.set_attributes(e, window, attrs)
}

// The audio stream that the volume keys change while the window shows, as
// an android.media.AudioManager stream: 3 music, 4 alarm and 5 notification.
pub function volume_stream(app: App, stream: i32): () {
  let ctx = app.ptr;
  let e = env(app);
  let Ok(activities) = bindings.activity_class(e) else {
    return;
  };
  defer activities.release(e);
  let set = activities.set_volume_control_stream(e, unsafe { bindings.activity_from_raw(activity_ref(ctx)) }, stream);
}

// Sets the brightness of the window while it shows, from 0.0 to 1.0. A
// negative level gives the window the brightness of the system again.
pub function brightness(app: App, level: f32): () {
  let ctx = app.ptr;
  let permille = -1;
  if level >= 0.0 {
    permille = ((level * 1000.0) as i32).min(1000);
  }
  ui_request(ctx, UiRequest { op: BRIGHTNESS, a: permille, b: 0, data: 0 as usize });
}

// Lets Android put the activity in a picture-in-picture window when the
// user leaves it, with the shape of a `w` by `h` video, or stops that for
// `on` false. Android does so from version 12 (API 31), and the APK needs
// the `pip` key of its [android] table. Android 8 to 11 keep only the
// shape.
pub function pip_auto(app: App, on: bool, w: i32, h: i32): () {
  let ctx = app.ptr;
  let op = PIP_OFF;
  if on {
    op = PIP_ON;
  }
  ui_request(ctx, UiRequest { op: op, a: w, b: h, data: 0 as usize });
}

// Turns the activity to `which`. ORIENTATION_LANDSCAPE and
// ORIENTATION_PORTRAIT keep that shape in each direction of the device.
// ORIENTATION_ANY follows the device and the setting of the user again.
pub function orientation(app: App, which: i32): () {
  let ctx = app.ptr;
  ui_request(ctx, UiRequest { op: ORIENTATION, a: which, b: 0, data: 0 as usize });
}

// Does the request of `orientation` on the UI thread.
function apply_orientation(ctx: usize, which: i32): () {
  unsafe {
    let activity: usize = Context.c_load_activity(ctx);
    let e = unsafe { jni.env_from_raw(NativeActivity.c_load_env(activity)) };
    let Ok(activities) = bindings.activity_class(e) else {
      return;
    };
    defer activities.release(e);
    let set = activities.set_requested_orientation(e, unsafe { bindings.activity_from_raw(NativeActivity.c_load_clazz(activity)) }, which);
  }
}

// True while the activity shows in a picture-in-picture window.
pub function in_pip(app: App): bool {
  let ctx = app.ptr;
  if sdk_version(app) < 26 {
    return false;
  }
  let e = env(app);
  unsafe {
    let activity: usize = Context.c_load_activity(ctx);
    let Ok(activities) = bindings.activity_class(e) else {
      return false;
    };
    defer activities.release(e);
    if !activities.has_is_in_picture_in_picture_mode() {
      return false;
    }
    return match activities.is_in_picture_in_picture_mode(e, unsafe { bindings.activity_from_raw(NativeActivity.c_load_clazz(activity)) }) {
      Ok(on) => on,
      Err(_) => false,
    };
  }
}

// The brightness of the screen that the user set for the system, from 0.0
// to 1.0: Settings.System.SCREEN_BRIGHTNESS over 255. Call it on the loop
// thread.
pub function system_brightness(app: App): f32 {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return 0.5f32;
  }
  defer end_frame(e);
  let Ok(contexts) = bindings.context_class(e) else {
    return 0.5f32;
  };
  defer contexts.release(e);
  let Ok(settings) = bindings.settings_system_class(e) else {
    return 0.5f32;
  };
  defer settings.release(e);
  let Ok(resolver) = contexts.get_content_resolver(e, unsafe { bindings.context_from_raw(activity_ref(ctx)) }) else {
    return 0.5f32;
  };
  if resolver.is_null() {
    return 0.5f32;
  }
  // 128 is the level when the system has no setting.
  let level = match settings.get_int(e, resolver, bindings.SETTINGS_SYSTEM_SCREEN_BRIGHTNESS, 128) {
    Ok(got) => got,
    Err(_) => 128,
  };
  level.max(0).min(255) as f32 / 255.0f32
}

// The volume of the music stream, and its greatest value. Call it on the
// loop thread.
pub function volume(app: App): (i32, i32) {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return (0, 0);
  }
  defer end_frame(e);
  let Ok(managers) = bindings.audio_manager_class(e) else {
    return (0, 0);
  };
  defer managers.release(e);
  let Some(am) = audio_manager(e, unsafe { jni.object_from_raw(activity_ref(ctx)) }) else {
    return (0, 0);
  };
  let level = match managers.get_stream_volume(e, am, bindings.AUDIO_MANAGER_STREAM_MUSIC) { Ok(v) => v, Err(_) => 0 };
  let max = match managers.get_stream_max_volume(e, am, bindings.AUDIO_MANAGER_STREAM_MUSIC) { Ok(v) => v, Err(_) => 0 };
  (level, max)
}

// Sets the volume of the music stream, from 0 to the greatest value that
// `volume` gives. The system shows no volume panel. Call it on the loop
// thread.
pub function set_volume(app: App, level: i32): () {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return;
  }
  defer end_frame(e);
  let Ok(managers) = bindings.audio_manager_class(e) else {
    return;
  };
  defer managers.release(e);
  let Some(am) = audio_manager(e, unsafe { jni.object_from_raw(activity_ref(ctx)) }) else {
    return;
  };
  let set = managers.set_stream_volume(e, am, bindings.AUDIO_MANAGER_STREAM_MUSIC, level.max(0), 0);
}

// The AudioManager of the activity `obj` as a local reference, or None.
function audio_manager(e: jni.Env, obj: jni.Object): Option[bindings.AudioManager] {
  let Ok(contexts) = bindings.context_class(e) else {
    return None;
  };
  defer contexts.release(e);
  let Ok(am) = contexts.get_system_service(e, unsafe { bindings.context_from_raw(obj.raw()) }, bindings.CONTEXT_AUDIO_SERVICE) else {
    return None;
  };
  if am.is_null() {
    return None;
  }
  Some(unsafe { bindings.audio_manager_from_raw(am.raw()) })
}

// The offset of the local time of the device from UTC, in milliseconds, at
// `unix_ms`. It comes from java.util.TimeZone, so it follows the time zone
// and the zone data of the device. Call it on the loop thread.
pub function utc_offset_ms(app: App, unix_ms: i64): i32 {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return 0;
  }
  defer end_frame(e);
  let Ok(zones) = bindings.time_zone_class(e) else {
    return 0;
  };
  defer zones.release(e);
  let Ok(zone) = zones.get_default(e) else {
    return 0;
  };
  if zone.is_null() {
    return 0;
  }
  match zones.get_offset(e, zone, unix_ms) {
    Ok(offset) => offset,
    Err(_) => 0,
  }
}

// The asset manager of the app, or 0. With no activity, it is the manager
// of the Application Context, which lives as long as the process.
function asset_manager(ctx: usize): usize {
  unsafe {
    if !detached(App { ptr: ctx }) {
      return NativeActivity.c_load_asset_manager(Context.c_load_activity(ctx));
    }
    let app = activity_ref(ctx);
    let e = env(App { ptr: ctx });
    if app == 0 as usize || !jni.push_local_frame(e, 4) {
      return 0 as usize;
    }
    defer end_frame(e);
    let assets = jni.call_object(e, unsafe { jni.object_from_raw(app) }, "getAssets", "()Landroid/content/res/AssetManager;", []);
    if assets.is_null() {
      return 0 as usize;
    }
    return c_asset_manager_of(e, assets.raw());
  }
}

// The file `name` under assets/ in the APK, or None when the APK has no
// such file. It reads the file with or without an activity. Call it on
// the loop thread.
pub function asset(app: App, name: string): Option[u8[]] {
  let ctx = app.ptr;
  unsafe {
    let manager: usize = asset_manager(ctx);
    if manager == 0 as usize {
      return None;
    }
    let path: usize = jni.cstr(name);
    // AASSET_MODE_BUFFER
    let a: usize = c_asset_open(manager, path, 3);
    jni.free_buffer(path);
    if a == 0 as usize {
      return None;
    }
    let n: i64 = c_asset_length(a);
    if n < 0i64 || n > 268435456i64 {
      c_asset_close(a);
      return None;
    }
    let size = n as i32;
    let buf: usize = __alloc(size + 1);
    let got = 0;
    while got < size {
      let r: i32 = c_asset_read(a, buf + got as usize, (size - got) as usize);
      if r <= 0 {
        break;
      }
      got += r;
    }
    c_asset_close(a);
    let out: u8[] = [];
    for i in 0..got {
      out = out.append(__load_u8(buf + i as usize) as u8);
    }
    __free(buf, size + 1);
    if got < size {
      return None;
    }
    return Some(out);
  }
}

// The density of the screen in dots per inch: 160 is one pixel for each
// density-independent pixel.
pub function density(app: App): i32 {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return 160;
  }
  defer end_frame(e);
  let Ok(dpi) = configured_density(e, unsafe { bindings.context_from_raw(activity_ref(ctx)) }) else {
    return 160;
  };
  if dpi <= 0 {
    return 160;
  }
  dpi
}

// The layout is right to left: the language of the person is written right
// to left, or the developer options force it.
pub function rtl_layout(app: App): bool {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return false;
  }
  defer end_frame(e);
  let Ok(direction) = configured_direction(e, unsafe { bindings.context_from_raw(activity_ref(ctx)) }) else {
    return false;
  };
  direction == bindings.VIEW_LAYOUT_DIRECTION_RTL
}

// The scale of the text of the system, which the person sets as the font
// size: 1 is the default, and 1.3 makes text 30% larger. Multiply a size
// in sp by the scale and by the pixels of one dp.
pub function font_scale(app: App): f64 {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return 1.0;
  }
  defer end_frame(e);
  let Ok(scale) = configured_scale(e, unsafe { bindings.context_from_raw(activity_ref(ctx)) }) else {
    return 1.0;
  };
  if scale <= 0.0 as f32 {
    return 1.0;
  }
  scale as f64
}

// The Configuration of the resources of `context`, and its class. Release
// the class before the local frame ends.
struct Configured { class: bindings.ConfigurationClass, config: bindings.Configuration }

function configured(e: jni.Env, context: bindings.Context): Result[Configured, jni.JavaError] {
  let contexts = bindings.context_class(e)?;
  defer contexts.release(e);
  let resources = bindings.resources_class(e)?;
  defer resources.release(e);
  let config = resources.get_configuration(e, contexts.get_resources(e, context)?)?;
  Ok(Configured { class: bindings.configuration_class(e)?, config: config })
}

function configured_density(e: jni.Env, context: bindings.Context): Result[i32, jni.JavaError] {
  let c = configured(e, context)?;
  defer c.class.release(e);
  c.class.density_dpi(e, c.config)
}

function configured_direction(e: jni.Env, context: bindings.Context): Result[i32, jni.JavaError] {
  let c = configured(e, context)?;
  defer c.class.release(e);
  c.class.get_layout_direction(e, c.config)
}

function configured_scale(e: jni.Env, context: bindings.Context): Result[f32, jni.JavaError] {
  let c = configured(e, context)?;
  defer c.class.release(e);
  c.class.font_scale(e, c.config)
}

function configured_ui_mode(e: jni.Env, context: bindings.Context): Result[i32, jni.JavaError] {
  let c = configured(e, context)?;
  defer c.class.release(e);
  c.class.ui_mode(e, c.config)
}

function configured_tags(e: jni.Env, context: bindings.Context): Result[string, jni.JavaError] {
  let c = configured(e, context)?;
  defer c.class.release(e);
  let lists = bindings.locale_list_class(e)?;
  defer lists.release(e);
  lists.to_language_tags(e, c.class.get_locales(e, c.config)?)
}

function configured_screen(e: jni.Env, context: bindings.Context): Result[(i32, i32), jni.JavaError] {
  let c = configured(e, context)?;
  defer c.class.release(e);
  Ok((c.class.screen_width_dp(e, c.config)?, c.class.screen_height_dp(e, c.config)?))
}

// The width and the height in dp of the part of the screen that an app can
// use, or 0 and 0 when the system gives none.
pub function screen_dp(app: App): (i32, i32) {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return (0, 0);
  }
  defer end_frame(e);
  configured_screen(e, unsafe { bindings.context_from_raw(activity_ref(ctx)) }).unwrap_or((0, 0))
}

// The system uses the dark theme. Android starts an activity again when the
// theme changes, unless its manifest handles the change of uiMode itself.
pub function night_mode(app: App): bool {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return false;
  }
  defer end_frame(e);
  let Ok(mode) = configured_ui_mode(e, unsafe { bindings.context_from_raw(activity_ref(ctx)) }) else {
    return false;
  };
  (mode & bindings.CONFIGURATION_UI_MODE_NIGHT_MASK) == bindings.CONFIGURATION_UI_MODE_NIGHT_YES
}

// The battery saver of the system is on. An app draws at a low rate, or
// does less work, while it is on.
pub function battery_saver(app: App): bool {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return false;
  }
  defer end_frame(e);
  let Ok(saving) = power_save_mode(e, unsafe { bindings.context_from_raw(activity_ref(ctx)) }) else {
    return false;
  };
  saving
}

function power_save_mode(e: jni.Env, context: bindings.Context): Result[bool, jni.JavaError] {
  let contexts = bindings.context_class(e)?;
  defer contexts.release(e);
  let pm = contexts.get_system_service(e, context, bindings.CONTEXT_POWER_SERVICE)?;
  if pm.is_null() {
    return Ok(false);
  }
  let managers = bindings.power_manager_class(e)?;
  defer managers.release(e);
  managers.is_power_save_mode(e, unsafe { bindings.power_manager_from_raw(pm.raw()) })
}

// The languages of the person, the first one the best, as tags of BCP 47
// such as "en-US". `std/i18n` chooses the texts of a language from them.
pub function languages(app: App): string[] {
  let ctx = app.ptr;
  let e = env(app);
  if !jni.push_local_frame(e, 8) {
    return [];
  }
  defer end_frame(e);
  let Ok(text) = configured_tags(e, unsafe { bindings.context_from_raw(activity_ref(ctx)) }) else {
    return [];
  };
  if text.len() == 0 {
    return [];
  }
  text.split(",")
}

// Moves the task of the activity behind the other apps, as the home key
// does. The activity and its foreground service keep running.
pub function to_background(app: App): () {
  let ctx = app.ptr;
  if detached(app) {
    return;
  }
  let e = env(app);
  let Ok(activities) = bindings.activity_class(e) else {
    return;
  };
  defer activities.release(e);
  let moved = activities.move_task_to_back(e, unsafe { bindings.activity_from_raw(activity_ref(ctx)) }, true);
}
```

### `text fields`

`std/android/keyboard` shows the keyboard of the system for a text field. This section holds the parts of that field that use the context of the activity. The keyboard types into a hidden `EditText` that this section adds to the window. Only the UI thread can change a view. So the loop thread writes each request to a pipe that the looper of the UI thread watches. The callback of that looper does the work on the UI thread.

The class `dev.fern.android.TextField` of `std/android/keyboard` watches the field. It calls `text_changed` after each change and `text_action` for the action key. Each one sends a message to the loop thread. A change that a request makes does not come back as a `Text` event.

```fern
<<text fields>>=
// O_CLOEXEC and O_NONBLOCK: the UI thread reads requests until none is left.
const UI_PIPE_FLAGS: i32 = 526336;

// ALOOPER_POLL_CALLBACK: the looper calls the callback of the fd.
const LOOPER_CALLBACK: i32 = -2;

const FIELD_SHOW: i32 = 1;

const FIELD_SET: i32 = 2;

const FIELD_HIDE: i32 = 3;

// The request of `immersive`: apply the bar visibility now.
const SYSTEM_BARS: i32 = 7;

// The request of `unbatched_touch`: `a` is 1 for on.
const TOUCH_AT_ONCE: i32 = 8;

// The request of `prefer_fast_display`.
const FAST_DISPLAY: i32 = 9;

// The request of `brightness`: `a` is the level in thousandths, or -1.
const BRIGHTNESS: i32 = 10;

// The requests of `pip_auto`, for on and for off: `a` and `b` are the
// width and the height of the video.
const PIP_ON: i32 = 11;

const PIP_OFF: i32 = 12;

// The request of `orientation`: `a` is a value of
// ActivityInfo.SCREEN_ORIENTATION_.
const ORIENTATION: i32 = 13;

// The request of `tap`.
const TAP: i32 = 14;

// ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED, SENSOR_LANDSCAPE and
// SENSOR_PORTRAIT.
pub const ORIENTATION_ANY: i32 = -1;

pub const ORIENTATION_LANDSCAPE: i32 = 6;

pub const ORIENTATION_PORTRAIT: i32 = 7;

// InputType.TYPE_CLASS_TEXT: text with the suggestions of the keyboard.
pub const INPUT_TEXT: i32 = 1;

// InputType.TYPE_CLASS_TEXT | TYPE_TEXT_FLAG_MULTI_LINE: text of more than
// one line. The enter key of the keyboard starts a new line.
pub const INPUT_LINES: i32 = 131073;

// InputType.TYPE_CLASS_TEXT | TYPE_TEXT_FLAG_NO_SUGGESTIONS: text with no
// suggestions, such as a host name.
pub const INPUT_PLAIN: i32 = 524289;

// InputType.TYPE_CLASS_TEXT | TYPE_TEXT_VARIATION_PASSWORD: a password.
// The keyboard gives no suggestions, and it does not learn the text.
pub const INPUT_PASSWORD: i32 = 129;

// EditorInfo.IME_ACTION_GO: the action key goes to the result.
pub const ACTION_GO: i32 = 2;

// EditorInfo.IME_ACTION_SEARCH: the action key starts a search.
pub const ACTION_SEARCH: i32 = 3;

// EditorInfo.IME_ACTION_DONE: the action key ends the typing.
pub const ACTION_DONE: i32 = 6;

// EditorInfo.IME_FLAG_NO_EXTRACT_UI: the keyboard does not cover the app
// with a full-screen editor in landscape.
const NO_EXTRACT_UI: i32 = 268435456;

// A request from the loop thread to the UI thread: an op, two numbers, and a
// buffer from bytes_buffer or 0. The UI thread frees the buffer unless the op
// keeps it.
@derive(ffi.CLayout)
struct UiRequest { op: i32, a: i32, b: i32, data: usize }

// Asks the UI thread to show the field with `text`, the input type `input`
// and the action key `action`.
pub(package) function show_field(ctx: usize, text: string, input: i32, action: i32): () {
  ui_request(ctx, UiRequest { op: FIELD_SHOW, a: input, b: action, data: text_buffer(text) });
}

// Asks the UI thread to give the field the text `text`, with the cursor at
// its end.
pub(package) function set_field(ctx: usize, text: string): () {
  ui_request(ctx, UiRequest { op: FIELD_SET, a: 0, b: 0, data: text_buffer(text) });
}

// Asks the UI thread to give the field the text `text`, with the cursor
// before the UTF-16 code unit `cursor`.
pub(package) function set_field_at(ctx: usize, text: string, cursor: i32): () {
  ui_request(ctx, UiRequest { op: FIELD_SET, a: 0, b: cursor.max(0) + 1, data: text_buffer(text) });
}

// Asks the UI thread to hide the keyboard and take the focus from the field.
pub(package) function hide_field(ctx: usize): () {
  ui_request(ctx, UiRequest { op: FIELD_HIDE, a: 0, b: 0, data: 0 as usize });
}

function ui_request(ctx: usize, r: UiRequest): () {
  unsafe {
    if Context.c_load_ui_write(ctx) < 0 {
      if r.data != 0 as usize {
        free_bytes(r.data);
      }
      return;
    }
    let req: usize = __alloc(UiRequest.c_size() as i32);
    r.c_store(req);
    let slot: usize = __alloc(8);
    __store_ptr(slot, req);
    let sent: i64 = c_write(Context.c_load_ui_write(ctx), slot, 8 as usize);
    __free(slot, 8);
    if sent != 8i64 {
      free_request(req);
    }
  }
}

function free_request(req: usize): () {
  unsafe {
    let data: usize = UiRequest.c_load_data(req);
    if data != 0 as usize {
      free_bytes(data);
    }
    __free(req, UiRequest.c_size() as i32);
  }
}

@callback("on_ui_request")
function on_ui_request_entry(): usize;

// The callback of the looper of the UI thread: it does each request in the
// pipe. `data` is the context.
function on_ui_request(fd: i32, events: i32, data: usize): i32 {
  unsafe {
    let slot: usize = __alloc(8);
    while c_read(fd, slot, 8 as usize) == 8i64 {
      let req: usize = __load_ptr(slot);
      if do_request(data, UiRequest.c_load(req)) {
        UiRequest.c_store_data(req, 0 as usize);
      }
      free_request(req);
    }
    __free(slot, 8);
  }
  1
}

// Does the request `r` on the UI thread. It is true when the request keeps
// its buffer.
function do_request(ctx: usize, r: UiRequest): bool {
  if r.op == SYSTEM_BARS {
    unsafe {
      apply_system_bars(Context.c_load_activity(ctx));
    }
    return false;
  }
  if r.op == TOUCH_AT_ONCE {
    touch_at_once(ctx, r.a != 0);
    return false;
  }
  if r.op == FAST_DISPLAY {
    unsafe {
      fast_display(Context.c_load_activity(ctx));
    }
    return false;
  }
  if r.op == BRIGHTNESS {
    apply_brightness(ctx, r.a);
    return false;
  }
  if r.op == PIP_ON || r.op == PIP_OFF {
    apply_pip(ctx, r.op == PIP_ON, r.a, r.b);
    return false;
  }
  if r.op == ORIENTATION {
    apply_orientation(ctx, r.a);
    return false;
  }
  if r.op == TAP {
    tapped(ctx);
    return false;
  }
  if r.op > FIELD_HIDE {
    return access_request(ctx, r);
  }
  field_request(ctx, r);
  false
}

// Sets WindowManager.LayoutParams.screenBrightness to `permille` / 1000, or
// to BRIGHTNESS_OVERRIDE_NONE for a negative `permille`.
function apply_brightness(ctx: usize, permille: i32): () {
  let level = bindings.WINDOW_MANAGER_LAYOUT_PARAMS_BRIGHTNESS_OVERRIDE_NONE;
  if permille >= 0 {
    level = permille as f32 / 1000.0f32;
  }
  unsafe {
    let activity: usize = Context.c_load_activity(ctx);
    let e = unsafe { jni.env_from_raw(NativeActivity.c_load_env(activity)) };
    let lit = light_window(e, unsafe { bindings.activity_from_raw(NativeActivity.c_load_clazz(activity)) }, level);
  }
}

function light_window(e: jni.Env, activity: bindings.Activity, level: f32): Result[(), jni.JavaError] {
  if !jni.push_local_frame(e, 8) {
    return Ok(());
  }
  defer end_frame(e);
  let activities = bindings.activity_class(e)?;
  defer activities.release(e);
  let windows = bindings.window_class(e)?;
  defer windows.release(e);
  let params = bindings.window_manager_layout_params_class(e)?;
  defer params.release(e);
  let window = activities.get_window(e, activity)?;
  if window.is_null() {
    return Ok(());
  }
  let attrs = windows.get_attributes(e, window)?;
  if attrs.is_null() {
    return Ok(());
  }
  params.set_screen_brightness(e, attrs, level)?;
  windows.set_attributes(e, window, attrs)
}

// Activity.setPictureInPictureParams with the shape of a w by h video,
// held to the shapes that Android takes (from 1 by 2.39 to 2.39 by 1), and
// with setAutoEnterEnabled from API 31.
function apply_pip(ctx: usize, on: bool, w: i32, h: i32): () {
  if sdk_version(App { ptr: ctx }) < 26 {
    return;
  }
  let width = w.max(1);
  let height = h.max(1);
  if width * 100 > height * 239 {
    width = height * 239 / 100;
  }
  if height * 100 > width * 239 {
    height = width * 239 / 100;
  }
  unsafe {
    let activity: usize = Context.c_load_activity(ctx);
    let e = unsafe { jni.env_from_raw(NativeActivity.c_load_env(activity)) };
    let shaped = shape_pip(e, unsafe { bindings.activity_from_raw(NativeActivity.c_load_clazz(activity)) }, on, sdk_version(App { ptr: ctx }) >= 31, width, height);
  }
}

// Gives `activity` the picture-in-picture shape of `width` by `height`.
// With `auto`, it also sets if Android starts the mode when the app goes
// to the background.
function shape_pip(e: jni.Env, activity: bindings.Activity, on: bool, auto: bool, width: i32, height: i32): Result[(), jni.JavaError] {
  if !jni.push_local_frame(e, 8) {
    return Ok(());
  }
  defer end_frame(e);
  let builders = bindings.picture_in_picture_params_builder_class(e)?;
  defer builders.release(e);
  let rationals = bindings.rational_class(e)?;
  defer rationals.release(e);
  let activities = bindings.activity_class(e)?;
  defer activities.release(e);
  let builder = builders.new(e)?;
  let shaped = builders.set_aspect_ratio(e, builder, rationals.new(e, width, height)?)?;
  if auto && builders.has_set_auto_enter_enabled() {
    let entered = builders.set_auto_enter_enabled(e, builder, on)?;
  }
  let params = builders.build(e, builder)?;
  if params.is_null() {
    return Ok(());
  }
  activities.set_picture_in_picture_params(e, activity, params)
}

function field_request(ctx: usize, r: UiRequest): () {
  unsafe {
    let activity: usize = Context.c_load_activity(ctx);
    let e = unsafe { jni.env_from_raw(NativeActivity.c_load_env(activity)) };
    let obj: usize = NativeActivity.c_load_clazz(activity);
    if Context.c_load_field(ctx) == 0 as usize {
      Context.c_store_field(ctx, new_field(ctx, e, unsafe { jni.object_from_raw(obj) }));
    }
    let field: usize = Context.c_load_field(ctx);
    if field == 0 as usize {
      return;
    }
    if r.op == FIELD_SHOW {
      // TYPE_TEXT_FLAG_MULTI_LINE is 131072.
      let kind = set_field_kind(e, unsafe { bindings.text_view_from_raw(field) }, (r.a >> 17 & 1) == 0, r.a, r.b | NO_EXTRACT_UI);
    }
    if r.data != 0 as usize {
      let cursor = -1;
      if r.op == FIELD_SET {
        cursor = r.b - 1;
      }
      field_text(ctx, e, field, text_of_buffer(r.data), cursor);
    }
    if r.op == FIELD_SHOW {
      let shown = show_input(e, unsafe { bindings.activity_from_raw(obj) }, unsafe { bindings.view_from_raw(field) });
    } else if r.op == FIELD_HIDE {
      let hidden = hide_input(e, unsafe { bindings.activity_from_raw(obj) }, unsafe { bindings.view_from_raw(field) });
    }
  }
}

// Sets the field to one line or to more, with the input type `kind` and the
// IME options `options`.
function set_field_kind(e: jni.Env, field: bindings.TextView, one_line: bool, kind: i32, options: i32): Result[(), jni.JavaError] {
  let texts = bindings.text_view_class(e)?;
  defer texts.release(e);
  texts.set_single_line(e, field, one_line)?;
  texts.set_input_type(e, field, kind)?;
  texts.set_ime_options(e, field, options)
}

// Gives the focus to the field and shows the keyboard on it.
function show_input(e: jni.Env, activity: bindings.Activity, field: bindings.View): Result[(), jni.JavaError] {
  if !jni.push_local_frame(e, 8) {
    return Err(jni.JavaError { text: "no local frame" });
  }
  defer end_frame(e);
  let views = bindings.view_class(e)?;
  defer views.release(e);
  let managers = bindings.input_method_manager_class(e)?;
  defer managers.release(e);
  let focused = views.request_focus(e, field)?;
  let shown = managers.show_soft_input(e, input_methods(e, activity)?, field, 0)?;
  Ok(())
}

// Hides the keyboard of the window of the field, and takes the focus from the
// field.
function hide_input(e: jni.Env, activity: bindings.Activity, field: bindings.View): Result[(), jni.JavaError] {
  if !jni.push_local_frame(e, 8) {
    return Err(jni.JavaError { text: "no local frame" });
  }
  defer end_frame(e);
  let views = bindings.view_class(e)?;
  defer views.release(e);
  let managers = bindings.input_method_manager_class(e)?;
  defer managers.release(e);
  let hidden = managers.hide_soft_input_from_window(e, input_methods(e, activity)?, views.get_window_token(e, field)?, 0)?;
  views.clear_focus(e, field)
}

// The InputMethodManager of the activity `activity`.
function input_methods(e: jni.Env, activity: bindings.Activity): Result[bindings.InputMethodManager, jni.JavaError] {
  let contexts = bindings.context_class(e)?;
  defer contexts.release(e);
  let service = contexts.get_system_service(e, unsafe { bindings.context_from_raw(activity.raw()) }, bindings.CONTEXT_INPUT_METHOD_SERVICE)?;
  if service.is_null() {
    return Err(jni.JavaError { text: "no input method service" });
  }
  Ok(unsafe { bindings.input_method_manager_from_raw(service.raw()) })
}

// The hidden EditText of the activity, as a global reference, or 0. It is one
// pixel, and NativeActivity draws no view, so it shows nothing.
function new_field(ctx: usize, e: jni.Env, obj: jni.Object): usize {
  if !jni.push_local_frame(e, 16) {
    return 0 as usize;
  }
  defer end_frame(e);
  match made_field(ctx, e, unsafe { bindings.activity_from_raw(obj.raw()) }) {
    Ok(field) => field,
    Err(_) => 0 as usize,
  }
}

function made_field(ctx: usize, e: jni.Env, activity: bindings.Activity): Result[usize, jni.JavaError] {
  let edits = bindings.edit_text_class(e)?;
  defer edits.release(e);
  let texts = bindings.text_view_class(e)?;
  defer texts.release(e);
  let params = bindings.view_group_layout_params_class(e)?;
  defer params.release(e);
  let activities = bindings.activity_class(e)?;
  defer activities.release(e);
  let edit = edits.new(e, unsafe { bindings.context_from_raw(activity.raw()) })?;
  let text = unsafe { bindings.text_view_from_raw(edit.raw()) };
  texts.set_single_line(e, text, true)?;
  activities.add_content_view(e, activity, unsafe { bindings.view_from_raw(edit.raw()) }, params.new(e, 1, 1)?)?;
  let (watcher, class) = context_object(e, activity.object(), "dev.fern.android.TextField", ctx);
  if class.is_null() {
    return Err(jni.JavaError { text: "the APK has no dev.fern.android.TextField" });
  }
  unsafe {
    Context.c_store_watcher(ctx, class.raw());
  }
  texts.add_text_changed_listener(e, text, unsafe { bindings.text_watcher_from_raw(watcher.raw()) })?;
  texts.set_on_editor_action_listener(e, text, unsafe { bindings.text_view_on_editor_action_listener_from_raw(watcher.raw()) })?;
  Ok(jni.new_global_ref(e, edit.object()).raw())
}

// Gives the field the text `text` with the cursor before the UTF-16 code
// unit `cursor`, or at the end of the text for a cursor below 0. The field
// does not report a change that it makes.
function field_text(ctx: usize, e: jni.Env, field: usize, text: string, cursor: i32): () {
  unsafe {
    Context.c_store_quiet(ctx, 1);
  }
  if jni.push_local_frame(e, 8) {
    let set = set_field_text(e, unsafe { bindings.edit_text_from_raw(field) }, text, cursor);
    end_frame(e);
  }
  unsafe {
    Context.c_store_quiet(ctx, 0);
  }
}

function set_field_text(e: jni.Env, field: bindings.EditText, text: string, cursor: i32): Result[(), jni.JavaError] {
  let edits = bindings.edit_text_class(e)?;
  defer edits.release(e);
  let texts = bindings.text_view_class(e)?;
  defer texts.release(e);
  let view = unsafe { bindings.text_view_from_raw(field.raw()) };
  let s = unsafe { bindings.char_sequence_from_raw(jni.new_string(e, text).raw()) };
  let replaced = false;
  if cursor >= 0 {
    replaced = match replaced_text(e, edits, texts, field, s) {
      Ok(done) => done,
      Err(_) => false,
    };
  }
  if !replaced {
    texts.set_text(e, view, s)?;
  }
  let n = texts.length(e, view)?;
  let at = if cursor >= 0 && cursor < n { cursor } else { n };
  edits.set_selection(e, field, at)
}

// Puts `s` in the Editable of the field, which the keyboard keeps during a
// key repeat. It tells whether the Editable took the text.
function replaced_text(e: jni.Env, edits: bindings.EditTextClass, texts: bindings.TextViewClass, field: bindings.EditText, s: bindings.CharSequence): Result[bool, jni.JavaError] {
  let editable = edits.get_text(e, field)?;
  if editable.raw() == 0 as usize {
    return Ok(false);
  }
  let editables = bindings.editable_class(e)?;
  defer editables.release(e);
  let before = texts.length(e, unsafe { bindings.text_view_from_raw(field.raw()) })?;
  let updated = editables.replace(e, editable, 0, before, s)?;
  Ok(updated.raw() != 0 as usize)
}

// Ends the requests on Destroy, on the UI thread: it stops the looper watching
// the pipe, frees the requests that wait in it, closes it, and releases the
// views of the requests.
function close_ui(activity: usize, ctx: usize): () {
  unsafe {
    let read: i32 = Context.c_load_ui_read(ctx);
    let removed: i32 = c_looper_remove_fd(c_looper_for_thread(), read);
    let slot: usize = __alloc(8);
    while c_read(read, slot, 8 as usize) == 8i64 {
      free_request(__load_ptr(slot));
    }
    __free(slot, 8);
    let a: i32 = c_close(read);
    let b: i32 = c_close(Context.c_load_ui_write(ctx));
    Context.c_store_ui_read(ctx, 0 - 1);
    Context.c_store_ui_write(ctx, 0 - 1);
    close_views(ui_env(activity), ctx, ctx, true);
    Context.c_store_back_class(ctx, 0 as usize);
    Context.c_store_insets_class(ctx, 0 as usize);
  }
}

// Releases the views and the classes of one activity of the loop `ctx`,
// whose fields are in `own`: the context, or the seat of the activity.
// `last` tells that the loop has no other activity.
function close_views(e: jni.Env, own: usize, ctx: usize, last: bool): () {
  unsafe {
    let field: usize = Context.c_load_field(own);
    if field != 0 as usize {
      jni.delete_global_ref(e, unsafe { jni.global_from_raw(field) });
    }
    release_class(e, unsafe { jni.global_class_from_raw(Context.c_load_watcher(own)) }, ctx, last);
    release_class(e, unsafe { jni.global_class_from_raw(Context.c_load_back_class(own)) }, ctx, last);
    release_class(e, unsafe { jni.global_class_from_raw(Context.c_load_insets_class(own)) }, ctx, last);
    close_access(e, own, ctx, last);
  }
}

// Releases the global reference `held` of a class with a static `fern`
// field. For the last activity of the loop `ctx`, it clears that field when
// it still holds `ctx`: the objects of the other activities of a loop read
// the same field.
function release_class(e: jni.Env, held: jni.GlobalClass, ctx: usize, last: bool): () {
  if held.is_null() {
    return;
  }
  let class = held.borrow();
  let id = jni.get_static_field_id(e, class, "fern", "J");
  if last && jni.get_static_long_field(e, class, id) == ctx {
    let f: usize = jni.set_static_long_field(e, class, id, 0 as usize);
  }
  jni.delete_global_class(e, held);
}

// The context of the activity, which the class of `thiz` keeps in its static
// field `fern`.
function static_context(env: jni.Env, thiz: jni.Object): usize {
  let class = jni.get_object_class(env, thiz);
  let ctx = jni.get_static_long_field(env, class.borrow(), jni.get_static_field_id(env, class.borrow(), "fern", "J"));
  let a: usize = jni.delete_local_class(env, class);
  ctx
}

// After a change of the text of the field, on the UI thread: the loop thread
// gets the whole text.
pub(package) function text_changed(env: jni.Env, thiz: jni.Object, editable: jni.Object): () {
  let ctx = static_context(env, thiz);
  if ctx == 0 as usize {
    return;
  }
  unsafe {
    if Context.c_load_quiet(ctx) != 0 {
      return;
    }
    let Ok(sequences) = bindings.char_sequence_class(env) else {
      return;
    };
    defer sequences.release(env);
    let Ok(text) = sequences.to_string(env, unsafe { bindings.char_sequence_from_raw(editable.raw()) }) else {
      return;
    };
    let got = deliver(ctx, TEXT, text_buffer(text));
  }
}

// The action key of the keyboard, on the UI thread. It is true when the loop
// thread gets the action.
pub(package) function text_action(env: jni.Env, thiz: jni.Object, action: i32): bool {
  let ctx = static_context(env, thiz);
  if ctx == 0 as usize {
    return false;
  }
  unsafe {
    let got = deliver(ctx, TEXT_ACTION, action as usize);
  }
  true
}

// A heap copy of `text` for another thread: its length, then its bytes.
pub(package) function text_buffer(text: string): usize {
  bytes_buffer(text.as_bytes())
}

// A heap copy of `b` for another thread: its length, then its bytes.
function bytes_buffer(b: [u8]): usize {
  unsafe {
    let buf: usize = __alloc(4 + b.len());
    __store_i32(buf, b.len());
    __memcpy(buf + 4 as usize, __bytes_data(b), b.len());
    return buf;
  }
}

function free_bytes(buf: usize): () {
  unsafe {
    __free(buf, 4 + __load_i32(buf));
  }
}

// The text of a buffer from text_buffer, which it frees.
pub(package) function taken_text(buf: usize): string {
  let text = text_of_buffer(buf);
  free_bytes(buf);
  text
}

function text_of_buffer(buf: usize): string {
  let b: u8[] = [];
  unsafe {
    let n: i32 = __load_i32(buf);
    for k in 0..n {
      b = b.append(__load_u8(buf + (4 + k) as usize) as u8);
    }
  }
  unsafe { string_from_bytes_unchecked(b) }
}
```

### `back and insets`

An app that targets Android 16 does not get the back key as a key event from Android 13. The system gives it to the `OnBackInvokedCallback` of the activity, and the manifest of `fern -apk` asks for that from Android 13. `hook_views` registers the class `dev.fern.android.Back` of `std/android/launch` as that callback. Its callback calls `back_invoked`, which sends `BACK` to the loop thread. On Android 16 the input queue still gives the back key too, and a key of the keyboard that hides itself comes there also. So while the callback is registered, the loop drops the back key of the input queue and marks it handled.

From Android 15 the window of an app that targets API 35 or later goes under the system bars, the keyboard and the display cutout. The content view of NativeActivity then covers the whole window, and so does its content rectangle. `hook_views` sets the class `dev.fern.android.Insets` of `std/android/launch` as the listener of the insets of the decor view. Its callback calls `insets_applied`, which sends the insets of the system bars, the keyboard and the cutout as `INSETS`. `on_content_rect` then sends nothing. The listener then calls the method of the view, so the view handles the insets as before.

The first insets come before the window, so `insets_applied` sends nothing while the activity has no window. After `WindowCreated`, `on_window_created` asks for the insets again.

Before Android 15, `on_content_rect` gets the edges of the content view, after the layout of the view. It sends the insets between those edges and the edges of the decor view, which covers the window.

`hook_views` runs on the UI thread after the loop thread starts, because a callback waits for the reply of the loop thread.

```fern
<<back and insets>>=
// Android API levels.
const SDK_BACK_CALLBACK: i32 = 33;

const SDK_EDGE_TO_EDGE: i32 = 35;

const KEY_BACK: i32 = 4;

// OnBackInvokedDispatcher.PRIORITY_DEFAULT.
const BACK_PRIORITY: i32 = 0;

// The back callback and the insets listener of `activity`, on the UI thread.
function hook_views(activity: usize, ctx: usize): () {
  unsafe {
    let sdk: i32 = Context.c_load_sdk(ctx);
    let e = ui_env(activity);
    let obj: usize = NativeActivity.c_load_clazz(activity);
    if sdk >= SDK_BACK_CALLBACK {
      Context.c_store_back_class(ctx, back_callback(e, unsafe { jni.object_from_raw(obj) }, ctx));
    }
    if sdk >= SDK_EDGE_TO_EDGE {
      Context.c_store_insets_class(ctx, insets_listener(e, unsafe { jni.object_from_raw(obj) }, ctx));
    }
  }
}

// A new object of the class `name`, whose static field `fern` gets `ctx`,
// and a global reference to its class. Both are null when the class is not in
// the APK.
function context_object(e: jni.Env, obj: jni.Object, name: string, ctx: usize): (jni.Local, jni.GlobalClass) {
  let class = jni.load_class(e, obj, name);
  if class.is_null() {
    let cleared: usize = jni.exception_clear(e);
    return (unsafe { jni.local_from_raw(0 as usize) }, unsafe { jni.global_class_from_raw(0 as usize) });
  }
  let it = new_plain(e, class.borrow());
  let set: usize = jni.set_static_long_field(e, class.borrow(), jni.get_static_field_id(e, class.borrow(), "fern", "J"), ctx);
  let global = jni.new_global_class(e, class.borrow());
  let a: usize = jni.delete_local_class(e, class);
  (it, global)
}

// Registers a `Back` as the back callback of the activity `obj`. It gives
// the global reference to the class, or 0.
function back_callback(e: jni.Env, obj: jni.Object, ctx: usize): usize {
  let (callback, class) = context_object(e, obj, "dev.fern.android.Back", ctx);
  if class.is_null() {
    return 0 as usize;
  }
  let registered = register_back(e, unsafe { bindings.activity_from_raw(obj.raw()) }, unsafe { bindings.on_back_invoked_callback_from_raw(callback.raw()) });
  let d: usize = jni.delete_local_ref(e, callback);
  let Ok(_) = registered else {
    jni.delete_global_class(e, class);
    return 0 as usize;
  };
  class.raw()
}

function register_back(e: jni.Env, activity: bindings.Activity, callback: bindings.OnBackInvokedCallback): Result[(), jni.JavaError] {
  if !jni.push_local_frame(e, 4) {
    return Err(jni.JavaError { text: "no local frame" });
  }
  defer end_frame(e);
  let activities = bindings.activity_class(e)?;
  defer activities.release(e);
  let dispatchers = bindings.on_back_invoked_dispatcher_class(e)?;
  defer dispatchers.release(e);
  let dispatcher = activities.get_on_back_invoked_dispatcher(e, activity)?;
  dispatchers.register_on_back_invoked_callback(e, dispatcher, BACK_PRIORITY, callback)
}

// Sets an `Insets` as the insets listener of the decor view of the activity
// `obj`. It gives the global reference to the class, or 0.
function insets_listener(e: jni.Env, obj: jni.Object, ctx: usize): usize {
  let (listener, class) = context_object(e, obj, "dev.fern.android.Insets", ctx);
  if class.is_null() {
    return 0 as usize;
  }
  let set = listen_insets(e, unsafe { bindings.activity_from_raw(obj.raw()) }, unsafe { bindings.view_on_apply_window_insets_listener_from_raw(listener.raw()) });
  let d: usize = jni.delete_local_ref(e, listener);
  let Ok(_) = set else {
    jni.delete_global_class(e, class);
    return 0 as usize;
  };
  class.raw()
}

function listen_insets(e: jni.Env, activity: bindings.Activity, listener: bindings.View_OnApplyWindowInsetsListener): Result[(), jni.JavaError] {
  if !jni.push_local_frame(e, 8) {
    return Err(jni.JavaError { text: "no local frame" });
  }
  defer end_frame(e);
  let decor = decor_of(e, activity)?;
  let views = bindings.view_class(e)?;
  defer views.release(e);
  views.set_on_apply_window_insets_listener(e, decor.view, listener)
}

// The back callback, on the UI thread.
pub(package) function back_invoked(env: jni.Env, thiz: jni.Object): () {
  let ctx = static_context(env, thiz);
  if ctx != 0 as usize {
    let got = deliver(ctx, BACK, 0 as usize);
  }
}

// The insets listener of the decor view `view`, on the UI thread. It gives
// the insets that the view gives back.
pub(package) function insets_applied(env: jni.Env, thiz: jni.Object, view: jni.Object, insets: jni.Object): usize {
  let ctx = static_context(env, thiz);
  if ctx != 0 as usize && front_view(env, ctx, view) {
    send_insets(env, ctx, insets);
  }
  match view_insets(env, unsafe { bindings.view_from_raw(view.raw()) }, unsafe { bindings.window_insets_from_raw(insets.raw()) }) {
    Ok(out) => if out.raw() == 0 as usize { insets.raw() } else { out.raw() },
    Err(_) => insets.raw(),
  }
}

// True when `view` is the decor view of the activity in front of the loop
// `ctx`. The listener of each activity of a loop reads the same context.
function front_view(e: jni.Env, ctx: usize, view: jni.Object): bool {
  if seat_count(ctx) == 0 {
    return true;
  }
  if detached(App { ptr: ctx }) || !jni.push_local_frame(e, 8) {
    return false;
  }
  defer end_frame(e);
  let Ok(decor) = decor_of(e, unsafe { bindings.activity_from_raw(activity_ref(ctx)) }) else {
    return false;
  };
  jni.is_same_object(e, view, decor.view.object()) != 0
}

// What the method of the view `view` makes of `insets`, as a local reference
// for the listener to give back.
function view_insets(e: jni.Env, view: bindings.View, insets: bindings.WindowInsets): Result[bindings.WindowInsets, jni.JavaError] {
  let views = bindings.view_class(e)?;
  defer views.release(e);
  views.on_apply_window_insets(e, view, insets)
}

// Asks the decor view of the activity `obj` for its insets again.
function ask_insets(e: jni.Env, obj: jni.Object): () {
  let asked = request_insets(e, unsafe { bindings.activity_from_raw(obj.raw()) });
}

function request_insets(e: jni.Env, activity: bindings.Activity): Result[(), jni.JavaError] {
  if !jni.push_local_frame(e, 8) {
    return Err(jni.JavaError { text: "no local frame" });
  }
  defer end_frame(e);
  let decor = decor_of(e, activity)?;
  let views = bindings.view_class(e)?;
  defer views.release(e);
  views.request_apply_insets(e, decor.view)
}

// Keeps whether the keyboard of the system shows in `insets`. Then it sends
// the insets of the bars, the keyboard and the cutout to the loop thread,
// while the activity has a window.
function send_insets(e: jni.Env, ctx: usize, insets: jni.Object): () {
  let Ok(seen) = seen_insets(e, unsafe { bindings.window_insets_from_raw(insets.raw()) }) else {
    return;
  };
  unsafe {
    Context.c_store_ime(ctx, if seen.ime { 1 } else { 0 });
    if Context.c_load_windowed(ctx) == 0 {
      return;
    }
  }
  deliver_insets(ctx, seen.edges);
}

// Whether the keyboard shows in a WindowInsets, and the insets of the bars,
// the keyboard and the cutout.
struct Seen { ime: bool, edges: Rect }

function seen_insets(e: jni.Env, insets: bindings.WindowInsets): Result[Seen, jni.JavaError] {
  if !jni.push_local_frame(e, 4) {
    return Err(jni.JavaError { text: "no local frame" });
  }
  defer end_frame(e);
  let types = bindings.window_insets_type_class(e)?;
  defer types.release(e);
  let all = bindings.window_insets_class(e)?;
  defer all.release(e);
  let sides = bindings.insets_class(e)?;
  defer sides.release(e);
  let ime = types.ime(e)?;
  let shows = all.is_visible(e, insets, ime)?;
  let edges = all.get_insets(e, insets, types.system_bars(e)? | ime | types.display_cutout(e)?)?;
  let r = Rect { left: sides.left(e, edges)?, top: sides.top(e, edges)?, right: sides.right(e, edges)?, bottom: sides.bottom(e, edges)? };
  Ok(Seen { ime: shows, edges: r })
}

// Sends the insets `r` to the loop thread, and waits for its reply.
function deliver_insets(ctx: usize, r: Rect): () {
  unsafe {
    let at: usize = __alloc(Rect.c_size() as i32);
    r.c_store(at);
    let got = deliver(ctx, INSETS, at);
    __free(at, Rect.c_size() as i32);
  }
}

// The width and the height of the decor view of the activity `activity`.
function decor_size(e: jni.Env, activity: bindings.Activity): Result[(i32, i32), jni.JavaError] {
  if !jni.push_local_frame(e, 8) {
    return Err(jni.JavaError { text: "no local frame" });
  }
  defer end_frame(e);
  let decor = decor_of(e, activity)?;
  let views = bindings.view_class(e)?;
  defer views.release(e);
  Ok((views.get_width(e, decor.view)?, views.get_height(e, decor.view)?))
}
```

### `accessibility`

An accessibility service, such as TalkBack, reads the views of a window. A NativeActivity draws its own pixels, so the service finds no view to read. `std/android/access` gives the service a tree of items. The app gives each item an id, a rectangle in the pixels of the window, a text, and the actions that the item takes.

A `Tree` is the block of one view that holds a tree. The context of an activity has one, and so has the view of an input method (`std/android/ime/access`). The first tree of an activity adds a plain `View` that covers the window. That view has a delegate, the class `dev.fern.android.AccessDelegate`, which gives the service a provider, `dev.fern.android.AccessTree`. The provider makes a node for each item from the last tree.

The loop thread sends each tree as a request to the UI thread, through the pipe of the text fields. It sends a tree only when the bytes of the tree change. A hover pointer, which TalkBack makes when it explores by touch, also goes to the UI thread. The item under the pointer gets the hover event that moves the focus of the service. A click or a long click of the service comes to the loop thread as an `Access` event.

```fern
<<accessibility>>=
const ACCESS_TREE: i32 = 4;

const ACCESS_HOVER: i32 = 5;

const ACCESS_EXIT: i32 = 6;

// AccessibilityNodeProvider.HOST_VIEW_ID: the node of the view itself.
const HOST_ID: i32 = -1;

// No item. The id of an item is 0 or more.
const NO_ITEM: i32 = -2;

// AccessibilityNodeInfo.ACTION_CLICK: the item does something on a tap.
pub const ACCESS_CLICK: i32 = 16;

// AccessibilityNodeInfo.ACTION_LONG_CLICK: the item does something on a
// long press.
pub const ACCESS_LONG_CLICK: i32 = 32;

const ACTION_ACCESSIBILITY_FOCUS: i32 = 64;

const ACTION_CLEAR_ACCESSIBILITY_FOCUS: i32 = 128;

// AccessibilityNodeProvider.findFocus: FOCUS_ACCESSIBILITY.
const FOCUS_ACCESSIBILITY: i32 = 2;

// The AccessibilityEvent types.
const EVENT_CLICKED: i32 = 1;

const EVENT_LONG_CLICKED: i32 = 2;

const EVENT_HOVER_ENTER: i32 = 128;

const EVENT_HOVER_EXIT: i32 = 256;

const EVENT_CONTENT_CHANGED: i32 = 2048;

const EVENT_FOCUSED: i32 = 32768;

const EVENT_FOCUS_CLEARED: i32 = 65536;

// The item is a key of a keyboard. TalkBack can type such a key when the
// finger goes up, as its settings tell.
pub const ACCESS_KEY: i32 = 256;

// An item of the tree: its id, its rectangle in the pixels of the window,
// the text that the service reads, and its actions, a sum of ACCESS_CLICK,
// ACCESS_LONG_CLICK and ACCESS_KEY.
@derive(cmp.Eq)
pub struct AccessItem { id: i32, x: i32, y: i32, w: i32, h: i32, text: string, actions: i32 }

// One view with a tree. `owner` is the Java context of the view, and `items`
// is the buffer of the last items. With `inside`, the places of the items are
// in the pixels of the view, and not of the window.
@derive(ffi.CLayout)
struct Tree { owner: usize, host: usize, provider: usize, delegate_class: usize, tree_class: usize, items: usize, hovered: i32, focused: i32, inside: i32 }

// The bytes of each item: its id, x, y, w, h and actions, and the length of
// its text, then its text.
const ITEM_HEAD: i32 = 28;

// The bytes of the tree `items`.
function tree_bytes(items: AccessItem[]): u8[] {
  let b: u8[] = [];
  b = put_i32(b, items.len());
  for it in items {
    for v in [it.id, it.x, it.y, it.w, it.h, it.actions, it.text.len()] {
      b = put_i32(b, v);
    }
    b = b.concat(it.text.as_bytes());
  }
  b
}

// Sends the tree `items` to the UI thread when it differs from the last
// tree. Call it on the loop thread.
pub(package) function publish_tree(ctx: usize, items: AccessItem[]): () {
  let b = tree_bytes(items);
  let hash = fnv(b);
  unsafe {
    if Context.c_load_sent(ctx) == hash {
      return;
    }
    Context.c_store_sent(ctx, hash);
  }
  ui_request(ctx, UiRequest { op: ACCESS_TREE, a: 0, b: 0, data: bytes_buffer(b) });
}

function put_i32(b: u8[], v: i32): u8[] {
  let out = b;
  for k in 0..4 {
    out = out.append((v >> 8 * k & 255) as u8);
  }
  out
}

// The FNV-1a hash of `b`. It is never 0, the hash of no tree.
function fnv(b: u8[]): i64 {
  let h = -3750763034362895579i64;
  for c in b {
    h = (h ^ c as i64) * 1099511628211i64;
  }
  if h == 0i64 {
    return 1i64;
  }
  h
}

// Sends a hover pointer of the loop thread to the UI thread, once a tree is
// sent.
function hover(ctx: usize, action: i32, x: i32, y: i32): () {
  unsafe {
    if Context.c_load_sent(ctx) == 0i64 {
      return;
    }
  }
  if action == 7 || action == 9 {
    ui_request(ctx, UiRequest { op: ACCESS_HOVER, a: x, b: y, data: 0 as usize });
  } else if action == 10 {
    ui_request(ctx, UiRequest { op: ACCESS_EXIT, a: 0, b: 0, data: 0 as usize });
  }
}

struct Item { id: i32, x: i32, y: i32, w: i32, h: i32, actions: i32, text: string }

function tree_count(tree: usize): i32 {
  unsafe {
    return __load_i32(tree + 4 as usize);
  }
}

// The offset of each item in the buffer of a tree.
function item_offsets(tree: usize): i32[] {
  let out: i32[] = [];
  if tree == 0 as usize {
    return out;
  }
  let off = 8;
  unsafe {
    for k in 0..tree_count(tree) {
      out = out.append(off);
      off += ITEM_HEAD + __load_i32(tree + (off + 24) as usize);
    }
  }
  out
}

function item_at(tree: usize, off: i32): Item {
  unsafe {
    let p: usize = tree + off as usize;
    let n: i32 = __load_i32(p + 24 as usize);
    let b: u8[] = [];
    for k in 0..n {
      b = b.append(__load_u8(p + (ITEM_HEAD + k) as usize) as u8);
    }
    return Item { id: __load_i32(p), x: __load_i32(p + 4 as usize), y: __load_i32(p + 8 as usize), w: __load_i32(p + 12 as usize), h: __load_i32(p + 16 as usize), actions: __load_i32(p + 20 as usize), text: string_from_bytes_unchecked(b) };
  }
}

// The offset of the item `id` in the tree, or -1.
function item_offset(tree: usize, id: i32): i32 {
  for off in item_offsets(tree) {
    unsafe {
      if __load_i32(tree + off as usize) == id {
        return off;
      }
    }
  }
  -1
}

// The id of the last item whose rectangle holds (x, y), or NO_ITEM.
function item_under(tree: usize, x: i32, y: i32): i32 {
  let found = NO_ITEM;
  for off in item_offsets(tree) {
    let it = item_at(tree, off);
    if x >= it.x && x < it.x + it.w && y >= it.y && y < it.y + it.h {
      found = it.id;
    }
  }
  found
}

// Does a tree or hover request on the UI thread. It is true when it keeps
// the buffer of the request.
function access_request(ctx: usize, r: UiRequest): bool {
  unsafe {
    let activity: usize = Context.c_load_activity(ctx);
    let e = unsafe { jni.env_from_raw(NativeActivity.c_load_env(activity)) };
    if r.op == ACCESS_TREE && Context.c_load_tree(ctx) == 0 as usize {
      new_access_host(ctx, e, unsafe { jni.object_from_raw(NativeActivity.c_load_clazz(activity)) });
    }
    let at: usize = Context.c_load_tree(ctx);
    if at == 0 as usize {
      return false;
    }
    if r.op == ACCESS_TREE {
      store_items(at, e, r.data);
      return true;
    }
    if r.op == ACCESS_HOVER {
      hover_tree(at, e, r.a, r.b);
    } else {
      hover_item(at, e, NO_ITEM);
    }
    return false;
  }
}

// A new tree for the view `host`, a global reference, with no items. `owner`
// is its Java context, and `provider` is a global reference to the object
// that gives the nodes. The view keeps the owner.
pub(package) function new_tree(owner: usize, host: jni.Global, provider: jni.Global, inside: bool): usize {
  unsafe {
    let at: usize = __alloc(Tree.c_size() as i32);
    Tree { owner: owner, host: host.raw(), provider: provider.raw(), delegate_class: 0 as usize, tree_class: 0 as usize, items: 0 as usize, hovered: NO_ITEM, focused: NO_ITEM, inside: if inside { 1 } else { 0 } }.c_store(at);
    return at;
  }
}

// Frees the tree `at` and its items, and deletes its references to the view
// and to the provider.
pub(package) function free_tree(e: jni.Env, at: usize): () {
  unsafe {
    for r in [Tree.c_load_host(at), Tree.c_load_provider(at)] {
      if r != 0 as usize {
        jni.delete_global_ref(e, unsafe { jni.global_from_raw(r) });
      }
    }
    let items: usize = Tree.c_load_items(at);
    if items != 0 as usize {
      free_bytes(items);
    }
    __free(at, Tree.c_size() as i32);
  }
}

// Gives the tree `at` the items `items`, on the UI thread.
pub(package) function set_tree(e: jni.Env, at: usize, items: AccessItem[]): () {
  store_items(at, e, bytes_buffer(tree_bytes(items)));
}

// Moves the hover of the tree `at` to the item at the place x and y.
pub(package) function hover_tree(at: usize, e: jni.Env, x: i32, y: i32): () {
  unsafe {
    hover_item(at, e, item_under(Tree.c_load_items(at), x, y));
  }
}

// Ends the hover of the tree `at`.
pub(package) function leave_tree(at: usize, e: jni.Env): () {
  hover_item(at, e, NO_ITEM);
}

// Keeps the items `items` in place of the last items. The focus and the
// hover end on an item that is not in the new ones.
function store_items(at: usize, e: jni.Env, items: usize): () {
  unsafe {
    let old: usize = Tree.c_load_items(at);
    if old != 0 as usize {
      free_bytes(old);
    }
    Tree.c_store_items(at, items);
    if item_offset(items, Tree.c_load_focused(at)) < 0 {
      Tree.c_store_focused(at, NO_ITEM);
    }
    if item_offset(items, Tree.c_load_hovered(at)) < 0 {
      Tree.c_store_hovered(at, NO_ITEM);
    }
    let _ = notify_tree_changed(e, unsafe { bindings.view_from_raw(Tree.c_load_host(at)) });
  }
}

function notify_tree_changed(e: jni.Env, host: bindings.View): Result[(), jni.JavaError] {
  if !jni.push_local_frame(e, 8) {
    return Ok(());
  }
  defer end_frame(e);
  let views = bindings.view_class(e)?;
  defer views.release(e);
  views.send_accessibility_event(e, host, EVENT_CONTENT_CHANGED)
}

// Moves the hover to the item `id`, or NO_ITEM, with the exit and the enter
// events.
function hover_item(at: usize, e: jni.Env, id: i32): () {
  unsafe {
    let was: i32 = Tree.c_load_hovered(at);
    if id == was {
      return;
    }
    if was != NO_ITEM {
      send_item_event(at, e, was, EVENT_HOVER_EXIT);
    }
    if id != NO_ITEM {
      send_item_event(at, e, id, EVENT_HOVER_ENTER);
    }
    Tree.c_store_hovered(at, id);
  }
}

// Adds the view that holds the tree, with its delegate and its provider.
function new_access_host(ctx: usize, e: jni.Env, obj: jni.Object): () {
  if !jni.push_local_frame(e, 16) {
    return;
  }
  defer end_frame(e);
  let _ = install_access_host(ctx, e, unsafe { bindings.activity_from_raw(obj.raw()) });
}

function install_access_host(ctx: usize, e: jni.Env, activity: bindings.Activity): Result[(), jni.JavaError] {
  let views = bindings.view_class(e)?;
  defer views.release(e);
  let view = views.new(e, activity.as_context())?;
  if view.is_null() {
    return Err(jni.JavaError { text: "cannot create the accessibility host view" });
  }
  let params = bindings.view_group_layout_params_class(e)?;
  defer params.release(e);
  // ViewGroup.LayoutParams.MATCH_PARENT in both directions.
  let lp = params.new(e, -1, -1)?;
  views.set_important_for_accessibility(e, view, 1)?;
  let activities = bindings.activity_class(e)?;
  defer activities.release(e);
  activities.add_content_view(e, activity, view, lp)?;
  let delegate_class = jni.load_class(e, activity.object(), "dev.fern.android.AccessDelegate");
  let tree_class = jni.load_class(e, activity.object(), "dev.fern.android.AccessTree");
  if !delegate_class.is_null() && !tree_class.is_null() {
    let delegate = new_plain(e, delegate_class.borrow());
    let provider = new_plain(e, tree_class.borrow());
    for class in [delegate_class, tree_class] {
      let set: usize = jni.set_static_long_field(e, class.borrow(), jni.get_static_field_id(e, class.borrow(), "fern", "J"), ctx);
    }
    views.set_accessibility_delegate(e, view, unsafe { bindings.view_accessibility_delegate_from_raw(delegate.raw()) })?;
    let at = new_tree(activity.raw(), jni.new_global_ref(e, view.object()), jni.new_global_ref(e, provider.object()), false);
    unsafe {
      Tree.c_store_delegate_class(at, jni.new_global_class(e, delegate_class.borrow()).raw());
      Tree.c_store_tree_class(at, jni.new_global_class(e, tree_class.borrow()).raw());
      Context.c_store_tree(ctx, at);
    }
  }
  let cleared: usize = jni.exception_clear(e);
  Ok(())
}

// A new object of `class` from its constructor with no arguments.
function new_plain(e: jni.Env, class: jni.Class): jni.Local {
  let none = jni.jvalue_alloc(0);
  let obj = jni.new_object_a(e, class, jni.get_method_id(e, class, "<init>", "()V"), none);
  jni.free_args(none);
  obj
}

// The class name that tells the service the role of an item.
function item_class(it: Item): string {
  if (it.actions & ACCESS_CLICK) != 0 {
    return "android.widget.Button";
  }
  "android.widget.TextView"
}

// Sends the accessibility event `kind` for the item `id` from the view that
// holds the tree.
function send_item_event(at: usize, e: jni.Env, id: i32, kind: i32): () {
  let _ = dispatch_item_event(at, e, id, kind);
}

function dispatch_item_event(at: usize, e: jni.Env, id: i32, kind: i32): Result[(), jni.JavaError] {
  if !jni.push_local_frame(e, 16) {
    return Ok(());
  }
  defer end_frame(e);
  let events = bindings.accessibility_event_class(e)?;
  defer events.release(e);
  let ev = events.obtain(e, kind)?;
  if ev.is_null() {
    return Ok(());
  }
  let record = ev.as_accessibility_record();
  let records = bindings.accessibility_record_class(e)?;
  defer records.release(e);
  events.set_package_name(e, ev, access_package(e, at)?)?;
  unsafe {
    let tree = Tree.c_load_items(at);
    let off = item_offset(tree, id);
    if off >= 0 {
      let it = item_at(tree, off);
      set_event_text(e, records, record, it)?;
    }
    let host = unsafe { bindings.view_from_raw(Tree.c_load_host(at)) };
    records.set_enabled(e, record, true)?;
    records.set_source(e, record, host, id)?;
    return send_to_parent(e, host, ev);
  }
}

function set_event_text(e: jni.Env, records: bindings.AccessibilityRecordClass, record: bindings.AccessibilityRecord, it: Item): Result[(), jni.JavaError] {
  records.set_class_name(e, record, unsafe { bindings.char_sequence_from_raw(jni.checked_string(e, item_class(it))?.raw()) })?;
  let list = records.get_text(e, record)?;
  let lists = bindings.list_class(e)?;
  defer lists.release(e);
  let _ = lists.add(e, list, unsafe { jni.object_from_raw(jni.checked_string(e, it.text)?.raw()) })?;
  Ok(())
}

function send_to_parent(e: jni.Env, host: bindings.View, ev: bindings.AccessibilityEvent): Result[(), jni.JavaError] {
  let views = bindings.view_class(e)?;
  defer views.release(e);
  let parent = views.get_parent(e, host)?;
  if !parent.is_null() {
    let parents = bindings.view_parent_class(e)?;
    defer parents.release(e);
    let _ = parents.request_send_accessibility_event(e, parent, host, ev)?;
  }
  Ok(())
}

// The tree of the class of `thiz`, or 0.
function static_tree(env: jni.Env, thiz: jni.Object): usize {
  let ctx = static_context(env, thiz);
  if ctx == 0 as usize {
    return 0 as usize;
  }
  unsafe {
    return Context.c_load_tree(ctx);
  }
}

// The provider of the view that holds the tree, for the delegate.
pub(package) function access_provider(env: jni.Env, thiz: jni.Object): usize {
  tree_provider(static_tree(env, thiz), env).raw()
}

// The provider of the tree `at` as a local reference, or null.
pub(package) function tree_provider(at: usize, env: jni.Env): jni.Local {
  if at == 0 as usize {
    return unsafe { jni.local_from_raw(0 as usize) };
  }
  unsafe {
    return jni.new_local_ref(env, unsafe { jni.object_from_raw(Tree.c_load_provider(at)) });
  }
}

pub(package) function access_node(env: jni.Env, thiz: jni.Object, id: i32): usize {
  item_node(static_tree(env, thiz), env, id).raw()
}

pub(package) function access_focus(env: jni.Env, thiz: jni.Object, kind: i32): usize {
  focused_node(static_tree(env, thiz), env, kind).raw()
}

// The node of the tree `at` that has the focus of the service, or null.
pub(package) function focused_node(at: usize, env: jni.Env, kind: i32): jni.Local {
  if at == 0 as usize || kind != FOCUS_ACCESSIBILITY {
    return unsafe { jni.local_from_raw(0 as usize) };
  }
  unsafe {
    let id: i32 = Tree.c_load_focused(at);
    if id == NO_ITEM {
      return unsafe { jni.local_from_raw(0 as usize) };
    }
    return item_node(at, env, id);
  }
}

// The node of the item `id` of the tree `at`, or of the view that holds the
// tree for HOST_ID, as a local reference, or null.
pub(package) function item_node(at: usize, e: jni.Env, id: i32): jni.Local {
  if at == 0 as usize || !jni.push_local_frame(e, 16) {
    return unsafe { jni.local_from_raw(0 as usize) };
  }
  let result = build_access_node(at, e, id).unwrap_or(0 as usize);
  jni.pop_local_frame(e, unsafe { jni.object_from_raw(result) })
}

function build_access_node(at: usize, e: jni.Env, id: i32): Result[usize, jni.JavaError] {
  unsafe {
    let host = unsafe { bindings.view_from_raw(Tree.c_load_host(at)) };
    let tree = Tree.c_load_items(at);
    let nodes = bindings.accessibility_node_info_class(e)?;
    defer nodes.release(e);
    let views = bindings.view_class(e)?;
    defer views.release(e);
    if id == HOST_ID {
      return host_node(e, host, tree, nodes, views);
    }
    let off = item_offset(tree, id);
    if off < 0 {
      return Ok(0 as usize);
    }
    let it = item_at(tree, off);
    let info = nodes.obtain_view_int(e, host, id)?;
    if info.is_null() {
      return Ok(0 as usize);
    }
    set_node_text(e, at, host, nodes, info, it)?;
    set_node_bounds(e, it, Tree.c_load_inside(at) != 0, views, host, nodes, info)?;
    set_node_actions(e, nodes, info, it.actions, Tree.c_load_focused(at) == id)?;
    return Ok(info.raw());
  }
}

function host_node(e: jni.Env, host: bindings.View, tree: usize, nodes: bindings.AccessibilityNodeInfoClass, views: bindings.ViewClass): Result[usize, jni.JavaError] {
  unsafe {
    let info = nodes.obtain_view(e, host)?;
    if info.is_null() {
      return Ok(0 as usize);
    }
    views.on_initialize_accessibility_node_info(e, host, info)?;
    for off in item_offsets(tree) {
      nodes.add_child(e, info, host, __load_i32(tree + off as usize))?;
    }
    return Ok(info.raw());
  }
}

function access_package(e: jni.Env, at: usize): Result[bindings.CharSequence, jni.JavaError] {
  let contexts = bindings.context_class(e)?;
  defer contexts.release(e);
  let owner: usize = unsafe { Tree.c_load_owner(at) };
  let package = contexts.get_package_name(e, unsafe { bindings.context_from_raw(owner) })?;
  Ok(unsafe { bindings.char_sequence_from_raw(jni.checked_string(e, package)?.raw()) })
}

function set_node_text(e: jni.Env, at: usize, host: bindings.View, nodes: bindings.AccessibilityNodeInfoClass, info: bindings.AccessibilityNodeInfo, it: Item): Result[(), jni.JavaError] {
  nodes.set_parent(e, info, host)?;
  nodes.set_package_name(e, info, access_package(e, at)?)?;
  nodes.set_class_name(e, info, unsafe { bindings.char_sequence_from_raw(jni.checked_string(e, item_class(it))?.raw()) })?;
  nodes.set_text(e, info, unsafe { bindings.char_sequence_from_raw(jni.checked_string(e, it.text)?.raw()) })?;
  nodes.set_visible_to_user(e, info, true)?;
  nodes.set_enabled(e, info, true)
}

function set_node_actions(e: jni.Env, nodes: bindings.AccessibilityNodeInfoClass, info: bindings.AccessibilityNodeInfo, actions: i32, focused: bool): Result[(), jni.JavaError] {
  if (actions & ACCESS_CLICK) != 0 {
    nodes.add_action(e, info, ACCESS_CLICK)?;
    nodes.set_clickable(e, info, true)?;
  }
  if (actions & ACCESS_LONG_CLICK) != 0 {
    nodes.add_action(e, info, ACCESS_LONG_CLICK)?;
    nodes.set_long_clickable(e, info, true)?;
  }
  // Android 10 and later have the method.
  if (actions & ACCESS_KEY) != 0 && nodes.has_set_text_entry_key() {
    nodes.set_text_entry_key(e, info, true)?;
  }
  if focused {
    nodes.set_accessibility_focused(e, info, true)?;
    nodes.add_action(e, info, ACTION_CLEAR_ACCESSIBILITY_FOCUS)?;
  } else {
    nodes.add_action(e, info, ACTION_ACCESSIBILITY_FOCUS)?;
  }
  Ok(())
}

// The places of the items of an activity are in its window. Its view starts
// below the status bar, so the two rectangles of a node use different
// offsets.
function set_node_bounds(e: jni.Env, it: Item, inside: bool, views: bindings.ViewClass, host: bindings.View, nodes: bindings.AccessibilityNodeInfoClass, info: bindings.AccessibilityNodeInfo): Result[(), jni.JavaError] {
  let rects = bindings.rect_class(e)?;
  defer rects.release(e);
  let rect = rects.new(e, it.x, it.y, it.x + it.w, it.y + it.h)?;
  let place = unsafe { jni.object_from_raw(jni.new_int_array(e, 2).raw()) };
  jni.check(e)?;
  if rect.is_null() || place.raw() == 0 as usize {
    return Err(jni.JavaError { text: "cannot allocate accessibility bounds" });
  }
  if !inside {
    views.get_location_in_window(e, host, place)?;
    let from = jni.int_array_region(e, place, 0, 2);
    jni.check(e)?;
    rects.offset(e, rect, -from[0], -from[1])?;
  }
  views.get_location_on_screen(e, host, place)?;
  let screen = jni.int_array_region(e, place, 0, 2);
  jni.check(e)?;
  nodes.set_bounds_in_parent(e, info, rect)?;
  rects.offset(e, rect, screen[0], screen[1])?;
  nodes.set_bounds_in_screen(e, info, rect)
}

// The action `action` of the service on the item `id`. It is true when the
// item takes the action. A click comes to the loop thread.
pub(package) function access_action(env: jni.Env, thiz: jni.Object, id: i32, action: i32, args: usize): bool {
  let ctx = static_context(env, thiz);
  let at = static_tree(env, thiz);
  if !tree_clicks(at, id, action) {
    return tree_action(at, env, id, action, args);
  }
  unsafe {
    let got = deliver(ctx, ACCESS, id as usize << 8 | action as usize);
  }
  tree_clicked(at, env, id, action);
  true
}

// Whether `action` is a click or a long click that the item `id` of the tree
// `at` takes. The caller gives it to the loop thread, and then calls
// `tree_clicked`.
pub(package) function tree_clicks(at: usize, id: i32, action: i32): bool {
  if at == 0 as usize || action != ACCESS_CLICK && action != ACCESS_LONG_CLICK {
    return false;
  }
  unsafe {
    let items: usize = Tree.c_load_items(at);
    let off = item_offset(items, id);
    return off >= 0 && (item_at(items, off).actions & action) != 0;
  }
}

// Tells the service that the item `id` took the click `action`.
pub(package) function tree_clicked(at: usize, env: jni.Env, id: i32, action: i32): () {
  send_item_event(at, env, id, if action == ACCESS_LONG_CLICK { EVENT_LONG_CLICKED } else { EVENT_CLICKED });
}

// An action of the service on the tree `at` that is not a click of an item.
pub(package) function tree_action(at: usize, env: jni.Env, id: i32, action: i32, args: usize): bool {
  if at == 0 as usize {
    return false;
  }
  unsafe {
    if id == HOST_ID {
      let host = unsafe { bindings.view_from_raw(Tree.c_load_host(at)) };
      return host_access_action(env, host, action, unsafe { bindings.bundle_from_raw(args) }).unwrap_or(false);
    }
    if item_offset(Tree.c_load_items(at), id) < 0 {
      return false;
    }
  }
  if action == ACTION_ACCESSIBILITY_FOCUS || action == ACTION_CLEAR_ACCESSIBILITY_FOCUS {
    return focus_action(at, env, id, action == ACTION_ACCESSIBILITY_FOCUS);
  }
  false
}

function host_access_action(e: jni.Env, host: bindings.View, action: i32, args: bindings.Bundle): Result[bool, jni.JavaError] {
  if host.is_null() || !jni.push_local_frame(e, 8) {
    return Ok(false);
  }
  defer end_frame(e);
  let views = bindings.view_class(e)?;
  defer views.release(e);
  views.perform_accessibility_action(e, host, action, args)
}

// Gives the accessibility focus to the item `id`, or takes it away. It is
// false when the focus does not change.
function focus_action(at: usize, env: jni.Env, id: i32, take: bool): bool {
  unsafe {
    let focused: i32 = Tree.c_load_focused(at);
    if focused == id == take {
      return false;
    }
    if !take {
      Tree.c_store_focused(at, NO_ITEM);
      send_item_event(at, env, id, EVENT_FOCUS_CLEARED);
      return true;
    }
    Tree.c_store_focused(at, id);
    if focused != NO_ITEM {
      send_item_event(at, env, focused, EVENT_FOCUS_CLEARED);
    }
    send_item_event(at, env, id, EVENT_FOCUSED);
    return true;
  }
}

// Releases the view that holds the tree, and the tree, of the activity
// whose fields are in `own`. `ctx` and `last` are those of `close_views`.
function close_access(e: jni.Env, own: usize, ctx: usize, last: bool): () {
  unsafe {
    let at: usize = Context.c_load_tree(own);
    if at == 0 as usize {
      return;
    }
    release_class(e, unsafe { jni.global_class_from_raw(Tree.c_load_delegate_class(at)) }, ctx, last);
    release_class(e, unsafe { jni.global_class_from_raw(Tree.c_load_tree_class(at)) }, ctx, last);
    free_tree(e, at);
  }
}
```

### `windows`

`ANativeWindow_Buffer` has the width at 0, the height at 4, the stride in pixels at 8, and the pixels at 16. It is 48 bytes. `std/android/draw` draws on the frame of a locked window, and this module re-exports its `Frame` and `rgb`.

The first `lock` connects the app to the window as its producer of pixels, and the window keeps one producer at a time. So a media player, such as `std/android/player`, can show its frames on the window only after `release_cpu`. The app can lock the window again only after the player gives the window up.

The NDK has no function for `release_cpu`: it calls the `perform` entry of `struct ANativeWindow`, at 152 on LP64, with `NATIVE_WINDOW_API_DISCONNECT` (14) and `NATIVE_WINDOW_API_CPU` (2). The entry is part of the ABI between the platform and its graphics drivers, and the magic number at 0 is checked first. `surface` gives the Java `Surface` of the window, which a player takes.

```fern
<<windows>>=
pub use "std/android/draw".{Frame, rgb};

pub function (w: native_window.Window) width(): i32 {
  c_window_width(w.raw())
}

pub function (w: native_window.Window) height(): i32 {
  c_window_height(w.raw())
}

// Locks the pixels of the window for drawing. The frame has width 0 when
// the window cannot give its pixels.
pub function (w: native_window.Window) lock(): draw.Frame {
  unsafe {
    let set: i32 = c_window_set_geometry(w.raw(), 0, 0, 1);
    let buffer: usize = __alloc(WindowBuffer.c_size() as i32);
    if c_window_lock(w.raw(), buffer, 0 as usize) != 0 {
      __free(buffer, WindowBuffer.c_size() as i32);
      return unsafe { draw.frame_from_raw(w.raw(), 0 as usize, 0 as usize, 0, 0, 0) };
    }
    let b = WindowBuffer.c_load(buffer);
    return unsafe { draw.frame_from_raw(w.raw(), buffer, b.bits, b.width, b.height, b.stride) };
  }
}

// ANativeWindow_Buffer of android/native_window.h.
@derive(ffi.CLayout)
struct WindowBuffer { width: i32, height: i32, stride: i32, format: i32, bits: usize, reserved0: u32, reserved1: u32, reserved2: u32, reserved3: u32, reserved4: u32, reserved5: u32 }

// The start of struct ANativeWindow of the platform's system/window.h, to its
// perform function.
@derive(ffi.CLayout)
struct NativeWindow { magic: i32, version: i32, reserved0: usize, reserved1: usize, reserved2: usize, reserved3: usize, inc_ref: usize, dec_ref: usize, flags: u32, min_swap_interval: i32, max_swap_interval: i32, xdpi: f32, ydpi: f32, oem0: usize, oem1: usize, oem2: usize, oem3: usize, set_swap_interval: usize, dequeue_buffer: usize, lock_buffer: usize, queue_buffer: usize, query: usize, perform: usize }

// The magic number of struct ANativeWindow: '_wnd'.
const WINDOW_MAGIC: i32 = 1601662564;

const API_DISCONNECT: i32 = 14;

const API_CPU: i32 = 2;

// Gives the window up as the target of `lock`, so that another producer can
// connect to it. The next `lock` connects again. It is false when the
// window refuses, for example when no lock connected it.
pub function (w: native_window.Window) release_cpu(): bool {
  unsafe {
    if NativeWindow.c_load_magic(w.raw()) != WINDOW_MAGIC {
      return false;
    }
    let perform: usize = NativeWindow.c_load_perform(w.raw());
    return __c_call3(perform, w.raw(), API_DISCONNECT as usize, API_CPU as usize) as i32 == 0;
  }
}

// A local reference to the Java Surface of the window, for the JNIEnv `e`
// of the calling thread. It needs API level 26.
pub function (w: native_window.Window) surface(e: jni.Env): jni.Local {
  unsafe { jni.local_from_raw(c_window_to_surface(e, w.raw())) }
}

// Shows the pixels of the frame and unlocks its window.
pub function post(f: draw.Frame): () {
  if f.buffer() == 0 as usize {
    return;
  }
  let posted: i32 = c_window_post(f.window());
  unsafe {
    __free(f.buffer(), WindowBuffer.c_size() as i32);
  }
}
```
