# Notifications

This module shows the notifications of an app in the status bar and in the notification panel.

## Model

A notification goes to a channel. The person sets the sound, the vibration and the importance of each channel in the settings of the app. `channel` makes a channel, or changes its name, with the importance that the app suggests. Make each channel before the first notification on it.

`post` shows the notification `n`, or changes the notification with the same ID. A tap on it opens the app, unless `open` is false. With an `action`, the intent of the tap has that action, which the app reads with `std/android/intents`.

A notification can have up to three buttons. A tap on a button sends the action of the button to the class `service`, a @jni class of the app that extends `android.app.Service`. The native `onStartCommand` of the class reads the action with `taken` of `std/android/service`. No activity opens.

The person can open the notification to read a long text. `progress` from 0 to 100 shows a progress bar, and -1 shows none. An `ongoing` notification stays until the app cancels it. `cancel` takes the notification with an ID away.

From Android 13 an app shows notifications only with the permission `POST_NOTIFICATIONS`. Declare it with `-apk-permission POST_NOTIFICATIONS` or in the `[android]` table. `allowed` tells whether the app can show notifications now, and `ask` shows the dialog of that permission.

## Contracts

Call each function on the loop thread, with the context that `launch.start` gave the loop. Channels need API level 26. Below it, `channel` does nothing, and `post` uses no channel.

`post` gives false and shows nothing when `allowed` is false or Android rejects the notification. The person can turn the notifications of an app off at each time, so `allowed` can change while the app runs.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<notes>>

<<calls>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module shows the notifications of an app.
import "core/cmp";
import "std/android";
import "std/jni";
import "std/android/notify/bindings";
import "std/result";
```

### `notes`

```fern
<<notes>>=
// The importance of a channel: no icon in the status bar, no sound, the
// default sound, and a pop-up with the sound.
@derive(cmp.Eq)
pub enum Importance { Min, Low, Default, High }

// The IMPORTANCE_ value of `NotificationManager` for `i`.
function importance_code(i: Importance): i32 {
  match i {
    Min => 1,
    Low => 2,
    Default => 3,
    High => 4,
  }
}

pub struct Channel { id: string, name: string, importance: Importance }

// A notification. `icon` is the resource ID of a drawable for the status
// bar, or 0 for the icon of information of the system. `action` is the
// action of the intent of a tap, or "" for the usual start of the app. The
// buttons send their actions to the Java class `service`.
pub struct Note { id: i32, channel: string, title: string, text: string, progress: i32, ongoing: bool, open: bool, action: string, icon: i32, buttons: Button[], service: string }

// A button with the text `label`.
pub struct Button { label: string, action: string }

// A notification on `channel` with no progress bar. A tap on it opens the
// app, and the person can take it away.
pub function note(id: i32, channel: string, title: string, text: string): Note {
  Note { id: id, channel: channel, title: title, text: text, progress: -1, ongoing: false, open: true, action: "", icon: 0, buttons: [], service: "" }
}

// android.R.drawable.ic_dialog_info.
const INFO_ICON: i32 = 17301659;

pub const PERMISSION: string = "android.permission.POST_NOTIFICATIONS";
```

### `calls`

```fern
<<calls>>=
function activity(ctx: usize): bindings.Context {
  unsafe { bindings.context_from_raw(android.activity_object(ctx)) }
}

function manager(e: jni.Env, obj: bindings.Context): Result[bindings.NotificationManager, jni.JavaError] {
  let c = bindings.context_class(e)?;
  defer c.release(e);
  let service = c.get_system_service(e, obj, "notification")?;
  if service.raw() == 0 as usize {
    return Err(jni.JavaError { text: "notification service unavailable" });
  }
  Ok(unsafe { bindings.notification_manager_from_raw(service.raw()) })
}

function create_channel(e: jni.Env, obj: bindings.Context, channel: Channel): Result[(), jni.JavaError] {
  let service = manager(e, obj)?;
  let c = bindings.notification_channel_class(e)?;
  defer c.release(e);
  let name = jni.checked_string(e, channel.name)?;
  let made = c.new(e, channel.id, unsafe { jni.object_from_raw(name.raw()) }, importance_code(channel.importance))?;
  let m = bindings.notification_manager_class(e)?;
  defer m.release(e);
  m.create_notification_channel(e, service, made)
}

pub function channel(ctx: usize, c: Channel): () {
  if android.sdk_version(ctx) < 26 {
    return;
  }
  let e = android.env(ctx);
  if jni.push_local_frame(e, 48) {
    defer jni.pop_local_frame(e, 0 as usize);
    let _ = create_channel(e, activity(ctx), c);
  }
}

function permission(ctx: usize): bool {
  android.sdk_version(ctx) < 33 || android.has_permission(ctx, PERMISSION)
}

function enabled(e: jni.Env, obj: bindings.Context): Result[bool, jni.JavaError] {
  let service = manager(e, obj)?;
  let m = bindings.notification_manager_class(e)?;
  defer m.release(e);
  m.are_notifications_enabled(e, service)
}

pub function allowed(ctx: usize): bool {
  let e = android.env(ctx);
  if !permission(ctx) || !jni.push_local_frame(e, 48) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  enabled(e, activity(ctx)).unwrap_or(false)
}

// Requests permission from Android 13 onwards. The answer comes with the next Resume.
pub function ask(ctx: usize): () {
  if !permission(ctx) {
    android.request_permissions(ctx, [PERMISSION]);
  }
}

function open_intent(e: jni.Env, obj: bindings.Context, action: string): Result[bindings.PendingIntent, jni.JavaError] {
  let c = bindings.context_class(e)?;
  defer c.release(e);
  let packages = c.get_package_manager(e, obj)?;
  if packages.is_null() {
    return Err(jni.JavaError { text: "package manager unavailable" });
  }
  let name = c.get_package_name(e, obj)?;
  let pm = bindings.package_manager_class(e)?;
  defer pm.release(e);
  let launch = pm.get_launch_intent_for_package(e, packages, name)?;
  if launch.is_null() {
    return Ok(unsafe { bindings.pending_intent_from_raw(0 as usize) });
  }
  if action != "" {
    let intents = bindings.intent_class(e)?;
    defer intents.release(e);
    intents.set_action(e, launch, action)?;
  }
  let pending = bindings.pending_intent_class(e)?;
  defer pending.release(e);
  pending.get_activity(e, obj, 0, launch, PENDING_FLAGS)
}

// FLAG_IMMUTABLE and FLAG_UPDATE_CURRENT of PendingIntent.
const PENDING_FLAGS: i32 = 201326592;

function add_buttons(e: jni.Env, obj: bindings.Context, c: bindings.Notification_BuilderClass, builder: bindings.Notification_Builder, n: Note): Result[(), jni.JavaError] {
  let contexts = bindings.context_class(e)?;
  defer contexts.release(e);
  let intents = bindings.intent_class(e)?;
  defer intents.release(e);
  let pending = bindings.pending_intent_class(e)?;
  defer pending.release(e);
  let package = contexts.get_package_name(e, obj)?;
  for b in n.buttons {
    let intent = intents.set_class_name(e, intents.new(e, b.action)?, package, n.service)?;
    let label = jni.checked_string(e, b.label)?;
    c.add_action(e, builder, 0, unsafe { jni.object_from_raw(label.raw()) }, pending.get_service(e, obj, 0, intent, PENDING_FLAGS)?)?;
  }
  Ok(())
}

function set_content(e: jni.Env, c: bindings.Notification_BuilderClass, builder: bindings.Notification_Builder, n: Note): Result[(), jni.JavaError] {
  let icon = if n.icon != 0 { n.icon } else { INFO_ICON };
  c.set_small_icon(e, builder, icon)?;
  let title = jni.checked_string(e, n.title)?;
  c.set_content_title(e, builder, unsafe { jni.object_from_raw(title.raw()) })?;
  let text = jni.checked_string(e, n.text)?;
  c.set_content_text(e, builder, unsafe { jni.object_from_raw(text.raw()) })?;
  let styles = bindings.notification_big_text_style_class(e)?;
  defer styles.release(e);
  let style = styles.big_text(e, styles.new(e)?, unsafe { jni.object_from_raw(text.raw()) })?;
  c.set_style(e, builder, style.as_notification_style())?;
  c.set_ongoing(e, builder, n.ongoing)?;
  c.set_auto_cancel(e, builder, !n.ongoing)?;
  Ok(())
}

function built(ctx: usize, e: jni.Env, obj: bindings.Context, n: Note): Result[bindings.Notification, jni.JavaError] {
  let c = bindings.notification_builder_class(e)?;
  defer c.release(e);
  let made = if android.sdk_version(ctx) < 26 { c.new_context(e, obj) } else { c.new_context_string(e, obj, n.channel) };
  let builder = made?;
  set_content(e, c, builder, n)?;
  if n.progress >= 0 {
    c.set_progress(e, builder, 100, n.progress.min(100), false)?;
  }
  if n.open {
    let pending = open_intent(e, obj, n.action)?;
    c.set_content_intent(e, builder, pending)?;
  }
  if n.buttons.len() > 0 {
    add_buttons(e, obj, c, builder, n)?;
  }
  c.build(e, builder)
}

function publish(ctx: usize, e: jni.Env, n: Note): Result[bool, jni.JavaError] {
  let obj = activity(ctx);
  let service = manager(e, obj)?;
  let m = bindings.notification_manager_class(e)?;
  defer m.release(e);
  let on = m.are_notifications_enabled(e, service)?;
  if !on {
    return Ok(false);
  }
  let note = built(ctx, e, obj, n)?;
  m.notify(e, service, n.id, note)?;
  Ok(true)
}

pub function post(ctx: usize, n: Note): bool {
  let e = android.env(ctx);
  if !permission(ctx) || !jni.push_local_frame(e, 48) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  publish(ctx, e, n).unwrap_or(false)
}

function remove(e: jni.Env, obj: bindings.Context, id: i32): Result[(), jni.JavaError] {
  let service = manager(e, obj)?;
  let m = bindings.notification_manager_class(e)?;
  defer m.release(e);
  m.cancel(e, service, id)
}

pub function cancel(ctx: usize, id: i32): () {
  let e = android.env(ctx);
  if jni.push_local_frame(e, 48) {
    defer jni.pop_local_frame(e, 0 as usize);
    let _ = remove(e, activity(ctx), id);
  }
}
```
