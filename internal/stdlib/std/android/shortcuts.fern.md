# Android launcher shortcuts

This module gives an app its shortcuts in the launcher, for a NativeActivity app of `std/android`.

## Model

A long press on the icon of an app shows its shortcuts. A shortcut has an id, a label, and an action. A tap on it starts the activity of the app with an intent that has that action.

`set` gives the launcher the shortcuts of the app. They stay until the next `set`, also while the app does not run.

`take_action` of `std/android/intents` gives the action of the intent that started the activity, one time. An activity that the icon of the app started has the action `android.intent.action.MAIN`. An app calls `take_action` when it starts and at each Resume event, and it does the action of each intent one time.

`set` needs API level 25. `pin` needs API level 26. The launcher can ask the user to confirm the pin.

## Contracts

Call each function on the loop thread, while the activity is valid. An action has the name of the package of the app before it, such as `dev.fern.tune.SHUFFLE`. A launcher shows at most four shortcuts of an app.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<shortcuts>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module gives an app its shortcuts in the launcher.
import "std/android";
import "std/android/shortcuts/bindings";
import "std/result";
import "std/jni";
```

### `shortcuts`

The intent of a shortcut names the activity of the app as its component. The module looks up the SDK methods through the generated bindings. Each shortcut gets a JNI local frame. The list keeps its objects after each local frame ends.

```fern
<<shortcuts>>=
// A shortcut: the id that the launcher knows it by, the label that the
// person sees, and the action of the intent that it starts the app with.
pub struct Shortcut { id: string, label: string, action: string }

function build_item(e: jni.Env, c: bindings.Classes, activity: bindings.Activity, item: Shortcut): Result[bindings.ShortcutInfo, jni.JavaError] {
  let intent = c.intent.new(e, item.action)?;
  let component = c.activity.get_component_name(e, activity)?;
  let aimed = c.intent.set_component(e, intent, component)?;
  let builder = c.shortcut_info_builder.new(e, activity.as_context(), item.id)?;
  let label = jni.new_string(e, item.label);
  jni.check(e)?;
  let labeled = c.shortcut_info_builder.set_short_label(e, builder, unsafe { jni.object_from_raw(label.raw()) })?;
  let pointed = c.shortcut_info_builder.set_intent(e, labeled, aimed)?;
  c.shortcut_info_builder.build(e, pointed)
}

function append_item(e: jni.Env, c: bindings.Classes, activity: bindings.Activity, list: bindings.ArrayList, item: Shortcut): Result[bool, jni.JavaError] {
  if !jni.push_local_frame(e, 32) {
    return Ok(false);
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let shortcut = build_item(e, c, activity, item)?;
  c.array_list.add(e, list, shortcut.object())
}

// Gives the launcher the shortcuts in place of those it has.
pub function set(ctx: usize, items: Shortcut[]): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  let activity = unsafe { bindings.activity_from_raw(android.activity_object(ctx)) };
  let Ok(service) = c.context.get_system_service(e, activity.as_context(), "shortcut") else {
    return false;
  };
  if service.raw() == 0 as usize {
    return false;
  }
  let Ok(list) = c.array_list.new(e) else {
    return false;
  };
  for item in items {
    if !append_item(e, c, activity, list, item).unwrap_or(false) {
      return false;
    }
  }
  c.shortcut_manager.set_dynamic_shortcuts(e, unsafe { bindings.shortcut_manager_from_raw(service.raw()) }, list.as_list()).unwrap_or(false)
}

// Asks the launcher to pin a shortcut to the home screen.
pub function pin(ctx: usize, item: Shortcut): bool {
  if android.detached(ctx) {
    return false;
  }
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  let activity = unsafe { bindings.activity_from_raw(android.activity_object(ctx)) };
  let Ok(service) = c.context.get_system_service(e, activity.as_context(), "shortcut") else {
    return false;
  };
  if service.raw() == 0 as usize {
    return false;
  }
  let Ok(info) = build_item(e, c, activity, item) else {
    return false;
  };
  c.shortcut_manager.request_pin_shortcut(e, unsafe { bindings.shortcut_manager_from_raw(service.raw()) }, info, unsafe { jni.object_from_raw(0 as usize) }).unwrap_or(false)
}
```
