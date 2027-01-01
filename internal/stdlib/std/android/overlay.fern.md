# Android colour overlays

This module draws one colour over the whole screen, above each app, the status bar and the navigation bar. A touch goes through it to the app below.

## Model

An ordinary overlay window of an app cannot do this work. From Android 12, the system blocks a touch that goes through such a window when the window is more than 80% opaque. The window of an accessibility service has no such limit. So this module uses the type `TYPE_ACCESSIBILITY_OVERLAY`, and the app needs an accessibility service.

The app declares a @jni class that extends `android.accessibilityservice.AccessibilityService`. The native `onAccessibilityEvent` and `onInterrupt` of the class can be empty. Two methods call a function of this module:

| Java method | Function |
|---|---|
| `void onServiceConnected()` | `connected` |
| `void onDestroy()` | `destroyed` |

A person turns the service on in the accessibility settings of the phone. Android then binds the service, and it binds the service again after each start of the phone. `connected` adds a window with no colour, and it starts the loop of the app with no activity, or holds the live loop. `destroyed` lets the loop go.

`event` gives the event of this module in an event of the loop. `Ready` carries the `Overlay`, and `show` gives it a colour. A colour with an alpha of 0 hides the window, so the window costs nothing while it has no colour. At `Gone`, the loop calls `close`.

## Contracts

Call `connected` and `destroyed` on the UI thread, in the callback of the service. Call `event`, `show` and `close` on the loop thread. An event `Ready` holds references, so call `event` one time for each event of the loop, and call `close` one time for each `Overlay`.

The window covers the display cutout and the system bars from API level 30. Below it, the system can keep the window out of them.

A screenshot has the colour of the overlay in it.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<the service>>

<<the loop>>

<<the main thread>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module draws one colour over the whole screen from an accessibility
// service.
import "std/android";
import "std/android/handler";
import "std/android/overlay/bindings";
import "std/jni";
import "std/log";
import "std/result";
```

### `events`

`Ready` carries a global reference to the view of the window as its argument.

```fern
<<events>>=
const READY: i32 = 100;

const GONE: i32 = 101;

// The window of the service: a global reference to its view, and the
// handler that gives the view its commands on the main thread.
pub struct Overlay { view: jni.Global, commands: handler.Handler }

// Android turned the service on, or off.
pub enum Event { Ready(Overlay), Gone }

// The event of this module in the event `e` of the loop, or None.
pub function event(ctx: android.App, e: android.Event): Option[Event] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if kind == GONE {
    return Some(Gone);
  }
  if kind != READY {
    return None;
  }
  let env = android.env(ctx);
  let view = unsafe { jni.global_from_raw(arg) };
  match receiver(ctx, env) {
    Ok(h) => {
      return Some(Ready(Overlay { view: view, commands: h }));
    },
    Err(err) => {
      log.warn("overlay: no handler: " + err.message());
      jni.delete_global_ref(env, view);
      return None;
    }
  }
}
```

### `the service`

```fern
<<the service>>=
const WINDOW: string = "window";

// PixelFormat.TRANSLUCENT.
const TRANSLUCENT: i32 = -3;

// The layout of a window over the whole screen that takes no touch and no
// focus.
function layout(e: jni.Env, c: bindings.Classes): Result[bindings.WindowManager_LayoutParams, jni.JavaError] {
  let k = c.window_manager_layout_params;
  let flags = bindings.WINDOW_MANAGER_LAYOUT_PARAMS_FLAG_NOT_FOCUSABLE | bindings.WINDOW_MANAGER_LAYOUT_PARAMS_FLAG_NOT_TOUCHABLE | bindings.WINDOW_MANAGER_LAYOUT_PARAMS_FLAG_LAYOUT_IN_SCREEN | bindings.WINDOW_MANAGER_LAYOUT_PARAMS_FLAG_LAYOUT_NO_LIMITS | bindings.WINDOW_MANAGER_LAYOUT_PARAMS_FLAG_HARDWARE_ACCELERATED;
  let p = k.new(e, bindings.VIEW_GROUP_LAYOUT_PARAMS_MATCH_PARENT, bindings.VIEW_GROUP_LAYOUT_PARAMS_MATCH_PARENT, bindings.WINDOW_MANAGER_LAYOUT_PARAMS_TYPE_ACCESSIBILITY_OVERLAY, flags, TRANSLUCENT)?;
  if k.has_set_fit_insets_types() {
    k.set_fit_insets_types(e, p, 0)?;
    k.set_layout_in_display_cutout_mode(e, p, bindings.WINDOW_MANAGER_LAYOUT_PARAMS_LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS)?;
  }
  Ok(p)
}

// A global reference to the view of a new window of `service`, which shows
// nothing.
function added(e: jni.Env, c: bindings.Classes, service: bindings.Context): Result[jni.Global, jni.JavaError] {
  let view = c.view.new(e, service)?;
  c.view.set_visibility(e, view, bindings.VIEW_GONE)?;
  let windows = c.context.get_system_service(e, service, WINDOW)?;
  c.view_manager.add_view(e, unsafe { bindings.view_manager_from_raw(windows.raw()) }, view, unsafe { bindings.view_group_layout_params_from_raw(layout(e, c)?.raw()) })?;
  let held = jni.new_global_ref(e, view.object());
  if held.is_null() {
    removed(e, c, view)?;
    return Err(jni.JavaError { text: "view reference is null" });
  }
  Ok(held)
}

function removed(e: jni.Env, c: bindings.Classes, view: bindings.View): Result[(), jni.JavaError] {
  let windows = c.context.get_system_service(e, c.view.get_context(e, view)?, WINDOW)?;
  c.view_manager.remove_view(e, unsafe { bindings.view_manager_from_raw(windows.raw()) }, view)
}

// The onServiceConnected of the service. `thread_main` is the entry of the
// loop of the app, as `launch.start` takes it.
pub unsafe function connected(e: jni.Env, service: jni.Object, thread_main: usize): () {
  if android.service_ended(e, service) || !jni.push_local_frame(e, 32) {
    return;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    log.warn("overlay: no classes");
    return;
  };
  defer c.release(e);
  match added(e, c, unsafe { bindings.context_from_raw(service.raw()) }) {
    Ok(view) => {
      android.start_alone(e, service, thread_main, android.HOLDER_OVERLAY);
      if !android.tell(e, READY, view.raw()) {
        let _ = removed(e, c, unsafe { bindings.view_from_raw(view.raw()) });
        jni.delete_global_ref(e, view);
      }
    },
    Err(err) => {
      log.warn("overlay: no window: " + err.message());
    }
  }
}

// The onDestroy of the service: it tells the loop, lets the loop go, and
// calls the onDestroy of Service.
pub function destroyed(e: jni.Env, service: jni.Object): () {
  let sent = android.tell(e, GONE, 0 as usize);
  android.end_service(e, service);
  android.hold_loop(e, android.HOLDER_OVERLAY, false);
  let class = jni.find_class(e, "android/app/Service");
  if jni.check(e).is_err() {
    return;
  }
  let done: usize = jni.call_nonvirtual_void_method_a(e, service, class.borrow(), jni.get_method_id(e, class.borrow(), "onDestroy", "()V"), jni.no_args());
  let checked = jni.check(e).is_ok();
  let dropped: usize = jni.delete_local_class(e, class);
}
```

### `the loop`

```fern
<<the loop>>=
const PAINT: i32 = 1;

const REMOVE: i32 = 2;

// The handler that runs the commands of an overlay on the main thread.
function receiver(ctx: android.App, e: jni.Env): Result[handler.Handler, jni.JavaError] {
  if !jni.push_local_frame(e, 32) {
    return Err(jni.JavaError { text: "no local frame" });
  }
  defer jni.pop_local_frame(e, jni.null());
  made(e, unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) })
}

function made(e: jni.Env, context: bindings.Context): Result[handler.Handler, jni.JavaError] {
  let c = bindings.classes(e)?;
  defer c.release(e);
  let loader = c.context.get_class_loader(e, context)?;
  let callback = c.class.new_instance(e, c.class_loader.load_class(e, loader, "dev.fern.android.Overlay")?)?;
  handler.new(e, callback)
}

// Makes the overlay `o` show `color`, which is 0xAARRGGBB. An alpha of 0
// hides the window. It is false when the command did not go.
pub function show(ctx: android.App, o: Overlay, color: i32): bool {
  o.commands.send(android.env(ctx), PAINT, color, o.view.object())
}

// Removes the window of `o` and deletes its references. Do not use `o`
// after this call.
pub function close(ctx: android.App, o: Overlay): () {
  let e = android.env(ctx);
  let sent = o.commands.send(e, REMOVE, 0, o.view.object());
  o.commands.close(e);
  jni.delete_global_ref(e, o.view);
}
```

### `the main thread`

```fern
<<the main thread>>=
function obeyed(e: jni.Env, msg: jni.Object): Result[(), jni.JavaError] {
  let m = handler.command(e, msg)?;
  let view = unsafe { bindings.view_from_raw(m.obj.raw()) };
  let c = bindings.classes(e)?;
  defer c.release(e);
  if m.what == REMOVE {
    return removed(e, c, view);
  }
  if (m.arg >> 24 & 255) == 0 {
    return c.view.set_visibility(e, view, bindings.VIEW_GONE);
  }
  c.view.set_background_color(e, view, m.arg)?;
  c.view.set_visibility(e, view, bindings.VIEW_VISIBLE)
}

// The handleMessage of the callback, on the main thread. It gives 1, as the
// message needs no other handler.
@jni("dev.fern.android.Overlay implements android.os.Handler$Callback", "boolean handleMessage(android.os.Message)")
pub function handled(e: jni.Env, callback: jni.Object, msg: jni.Object): u8 {
  if !jni.push_local_frame(e, 32) {
    return 1u8;
  }
  defer jni.pop_local_frame(e, jni.null());
  if let Err(err) = obeyed(e, msg) {
    log.warn("overlay: " + err.message());
  }
  1u8
}
```
