# Android intents

This module gives the intents that start an activity to the loop of an app of `std/android`.

## Model

An intent is the message with which Android, or another app, starts an activity. It has an action, such as `android.intent.action.VIEW`. It can have data, which is a URI, and the MIME type of that data. It can have extras, each with a name.

The intent filters of the app tell Android which intents the app takes. The `[[android.intent_filter]]` tables of `fern.toml` give them to the first activity. The `actions`, `categories` and `data` keys of an `[[android.activity]]` table give one filter to another activity. `docs/PACKAGES.md` has the keys.

`current` gives the intent of the activity in front of the loop. That is the intent that started the activity. An app reads it when its loop starts, and at each `Posted(android.FRONT, _)` event.

The first activity has the launch mode `singleTask`. If it already runs, Android does not start it again: it calls the `onNewIntent` method of the activity. `NativeActivity` has no native callback for that method. So the app declares a @jni class that extends `android.app.NativeActivity`, and its `onNewIntent` calls `arrived`:

```
@jni("dev.fern.reader.Main extends android.app.NativeActivity", "void onNewIntent(android.content.Intent)")
pub function main_new_intent(env: usize, thiz: usize, intent: usize): void {
  intents.arrived(env, thiz, intent);
}
```

`arrived` makes the intent the intent of the activity, so `current` gives it from then on. It also sends the intent to the loop, and `event` gives it in an event of the loop. An `[[android.activity]]` table can name such a class. Then that activity gets its new intents in the same way.

`action`, `data`, `mime`, `extra`, `extra_int` and `extra_uri` read an intent. The extras of an intent are not a list that the app can trust: the app asks for each extra by its name.

## Contracts

Call `arrived` on the UI thread, in the `onNewIntent` of the activity. Call each other function on the loop thread.

Each `Intent` holds a global reference until `release`. Call `release` one time for each `Intent` that `current` or `event` gave, and do not use the `Intent` after that. When no loop takes the intent of `arrived`, the module deletes the reference.

The sender of an intent can be any app. Treat each value of an intent as input that is not trusted.

Kind 60 of `Posted` events belongs to this module.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<the activity>>

<<the loop>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module gives the intents that start an activity to the loop of the
// app.
import "std/android";
import "std/android/intents/bindings";
import "std/jni";
```

### `the activity`

An exception that waits on the thread stops each JNI call, so `begin` refuses it.

```fern
<<the activity>>=
const ARRIVED: i32 = 60;

// An intent that started an activity of the app.
pub struct Intent { held: usize }

// Starts a local frame, or is false when an exception waits or the frame
// cannot start.
function begin(e: usize): boolean {
  if (e == 0 as usize) {
    return false;
  }
  let pending = jni.exception_occurred(e);
  if (pending != 0 as usize) {
    jni.delete_local_ref(e, pending);
    return false;
  }
  return jni.push_local_frame(e, 16);
}

function end(e: usize): void {
  jni.pop_local_frame(e, 0 as usize);
}

// The onNewIntent of the activity `activity`: the Java Intent `intent` is
// now the intent of the activity, and the loop gets it in an event.
pub function arrived(e: usize, activity: usize, intent: usize): void {
  if (intent == 0 as usize || !begin(e)) {
    return;
  }
  defer end(e);
  if let Ok(c) = bindings.activity_class(e) {
    let kept = c.set_intent(e, bindings.Activity { ref: activity }, bindings.Intent { ref: intent });
    c.release(e);
  }
  let held = jni.new_global_ref(e, intent);
  if (held != 0 as usize && !android.tell(e, ARRIVED, held)) {
    let dropped: usize = jni.delete_global_ref(e, held);
  }
}
```

### `the loop`

`Intent.getParcelableExtra` gives the `android.net.Uri` of an extra such as `android.intent.extra.STREAM`. Its `toString` is the text of the URI.

```fern
<<the loop>>=
// The intent that `arrived` sent, when the event `e` of the loop has one.
pub function event(e: android.Event): Option[Intent] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if (kind != ARRIVED) {
    return None;
  }
  return Some(Intent { held: arg });
}

// The intent of the activity in front of the loop: the intent that started
// it, or the last intent that `arrived` got for it. It is None while the
// loop has no activity.
pub function current(ctx: usize): Option[Intent] {
  if (android.detached(ctx)) {
    return None;
  }
  let e = android.env(ctx);
  if (!begin(e)) {
    return None;
  }
  defer end(e);
  let Ok(c) = bindings.activity_class(e) else {
    return None;
  };
  defer c.release(e);
  let Ok(got) = c.get_intent(e, bindings.Activity { ref: android.activity_object(ctx) }) else {
    return None;
  };
  if (got.is_null()) {
    return None;
  }
  let held = jni.new_global_ref(e, got.ref);
  if (held == 0 as usize) {
    return None;
  }
  return Some(Intent { held: held });
}

// The string that `read` gets from the intent `i`, or "" when the intent
// has none.
function text_of(ctx: usize, i: Intent, read: (usize, bindings.IntentClass, bindings.Intent) => Result[string, jni.JavaError]): string {
  let e = android.env(ctx);
  if (!begin(e)) {
    return "";
  }
  defer end(e);
  let Ok(c) = bindings.intent_class(e) else {
    return "";
  };
  defer c.release(e);
  return match (read(e, c, bindings.Intent { ref: i.held })) {
    Ok(text) => text,
    Err(_) => "",
  };
}

// The action of the intent `i`, such as "android.intent.action.VIEW", or
// "" when it has none.
pub function action(ctx: usize, i: Intent): string {
  return text_of(ctx, i, (e: usize, c: bindings.IntentClass, x: bindings.Intent): Result[string, jni.JavaError] => c.get_action(e, x));
}

// The data of the intent `i` as the text of a URI, such as
// "https://example.com/a" or "content://media/1", or "" when it has none.
pub function data(ctx: usize, i: Intent): string {
  return text_of(ctx, i, (e: usize, c: bindings.IntentClass, x: bindings.Intent): Result[string, jni.JavaError] => c.get_data_string(e, x));
}

// The MIME type that the sender gave the intent `i`, or "" when it gave
// none. An intent with data of the content scheme can have no type here.
pub function mime(ctx: usize, i: Intent): string {
  return text_of(ctx, i, (e: usize, c: bindings.IntentClass, x: bindings.Intent): Result[string, jni.JavaError] => c.get_type(e, x));
}

// The string extra `name` of the intent `i`, such as
// "android.intent.extra.TEXT", or "" when it has no string with that name.
pub function extra(ctx: usize, i: Intent, name: string): string {
  return text_of(ctx, i, (e: usize, c: bindings.IntentClass, x: bindings.Intent): Result[string, jni.JavaError] => c.get_string_extra(e, x, name));
}

// The URI extra `name` of the intent `i` as text, such as the
// "android.intent.extra.STREAM" of a file that another app shares, or ""
// when it has no such extra.
pub function extra_uri(ctx: usize, i: Intent, name: string): string {
  return text_of(ctx, i, (e: usize, c: bindings.IntentClass, x: bindings.Intent): Result[string, jni.JavaError] => uri_text(e, c, x, name));
}

function uri_text(e: usize, c: bindings.IntentClass, x: bindings.Intent, name: string): Result[string, jni.JavaError] {
  let got = c.get_parcelable_extra(e, x, name)?;
  if (got.is_null()) {
    return Ok("");
  }
  let text = jni.call_object(e, got.ref, "toString", "()Ljava/lang/String;", []);
  jni.check(e)?;
  return Ok(jni.string_of(e, text));
}

// The whole-number extra `name` of the intent `i`, or `otherwise` when it
// has no whole number with that name.
pub function extra_int(ctx: usize, i: Intent, name: string, otherwise: i32): i32 {
  let e = android.env(ctx);
  if (!begin(e)) {
    return otherwise;
  }
  defer end(e);
  let Ok(c) = bindings.intent_class(e) else {
    return otherwise;
  };
  defer c.release(e);
  return match (c.get_int_extra(e, bindings.Intent { ref: i.held }, name, otherwise)) {
    Ok(n) => n,
    Err(_) => otherwise,
  };
}

// Deletes the reference of the intent `i`. Do not use `i` after this call.
pub function release(ctx: usize, i: Intent): void {
  let dropped: usize = jni.delete_global_ref(android.env(ctx), i.held);
}
```
