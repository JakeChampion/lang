# Android clipboard

This module puts text on the clipboard of the device, and reads the text that the clipboard holds, for an app of `std/android`.

## Model

The clipboard holds one clip for all apps. A clip has a label and a text. The label is for the person, and Android can show it. The text is what a paste gives.

`set_text` replaces the clip. `set_secret` does the same for a text such as a password. From Android 13, the system shows a preview of each new clip, and it hides the text of a secret clip.

`has_text` tells if the clipboard holds a clip with text. It reads only the description of the clip, not the text. `text` gives the text of the first item of the clip. If the item is not text, for example a link or an intent, Android converts it to text.

From Android 12, the system tells the person each time an app reads a clip that came from a different app. So call `has_text` to decide if a paste control is active, and call `text` only when the person asks for a paste.

`about` tells when the clip went on the clipboard and if it is a secret. It reads only the description of the clip. An app that keeps the clips that it saw compares the time with the time of the last clip that it read. Thus it reads each clip one time. It does not keep a secret clip.

`clear` removes the clip. It needs API level 28.

## Contracts

Call each function on the loop thread. Each one works while the loop has no activity, because the Context of the application also gives the clipboard.

From Android 10, only the app that has the input focus, and the current input method, can read the clipboard. For each other app, `has_text` gives `false` and `text` gives `None`. An app has the focus from its `Focus(true)` event to its `Focus(false)` event.

Each function that gives a `boolean` gives `false` when Android refuses the call, or when the call throws.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<the manager>>

<<write>>

<<read>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module puts text on the clipboard of the device and reads it back.
import "std/android";
import "std/android/clipboard/bindings";
import "std/jni";
import "std/option";
import "std/result";
```

### `the manager`

The system service `clipboard` is the `ClipboardManager`. The module looks up the SDK methods through the generated bindings.

```fern
<<the manager>>=
// The MIME type pattern of each kind of text.
const TEXT: string = "text/*";

// The name of the extra that marks a secret clip
// (ClipDescription.EXTRA_IS_SENSITIVE). An Android version before 13 ignores it.
const SENSITIVE: string = "android.content.extra.IS_SENSITIVE";

function context(ctx: usize): bindings.Context {
  return bindings.Context { ref: android.activity_object(ctx) };
}

function manager(e: jni.Env, c: bindings.Classes, ctx: usize): Result[bindings.ClipboardManager, jni.JavaError] {
  let service = c.context.get_system_service(e, context(ctx), "clipboard")?;
  return Ok(bindings.ClipboardManager { ref: service.ref });
}
```

### `write`

A Java `String` is a `CharSequence`, so the label and the text go to `ClipData.newPlainText` as they are. The extras of the description carry the mark of a secret.

```fern
<<write>>=
function put(e: jni.Env, c: bindings.Classes, ctx: usize, label: string, text: string, secret: boolean): Result[boolean, jni.JavaError] {
  let clips = manager(e, c, ctx)?;
  if (clips.is_null()) {
    return Ok(false);
  }
  let name = jni.new_string(e, label);
  jni.check(e)?;
  let body = jni.new_string(e, text);
  jni.check(e)?;
  let clip = c.clip_data.new_plain_text(e, bindings.CharSequence { ref: name.ref }, bindings.CharSequence { ref: body.ref })?;
  if (secret) {
    let extras = c.persistable_bundle.new(e)?;
    c.base_bundle.put_boolean(e, extras.as_base_bundle(), SENSITIVE, true)?;
    let description = c.clip_data.get_description(e, clip)?;
    c.clip_description.set_extras(e, description, extras)?;
  }
  c.clipboard_manager.set_primary_clip(e, clips, clip)?;
  return Ok(true);
}

function write(ctx: usize, label: string, text: string, secret: boolean): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  return put(e, c, ctx, label, text, secret).unwrap_or(false);
}

// Puts `text` on the clipboard in place of the clip that it holds. `label`
// is the name of the clip for the person.
pub function set_text(ctx: usize, label: string, text: string): boolean {
  return write(ctx, label, text, false);
}

// Puts a secret, such as a password, on the clipboard. From Android 13 the
// system does not show its text in the preview of the clip.
pub function set_secret(ctx: usize, label: string, text: string): boolean {
  return write(ctx, label, text, true);
}

function remove(e: jni.Env, c: bindings.Classes, ctx: usize): Result[boolean, jni.JavaError] {
  if (!c.clipboard_manager.has_clear_primary_clip()) {
    return Ok(false);
  }
  let clips = manager(e, c, ctx)?;
  if (clips.is_null()) {
    return Ok(false);
  }
  c.clipboard_manager.clear_primary_clip(e, clips)?;
  return Ok(true);
}

// Removes the clip from the clipboard. It gives `false` before API level 28.
pub function clear(ctx: usize): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  return remove(e, c, ctx).unwrap_or(false);
}
```

### `read`

`getPrimaryClipDescription` and `getPrimaryClip` give `null` when the clipboard is empty, and when the app is not permitted to read it.

```fern
<<read>>=
function described(e: jni.Env, c: bindings.Classes, ctx: usize): Result[boolean, jni.JavaError] {
  let clips = manager(e, c, ctx)?;
  if (clips.is_null()) {
    return Ok(false);
  }
  let description = c.clipboard_manager.get_primary_clip_description(e, clips)?;
  if (description.is_null()) {
    return Ok(false);
  }
  return c.clip_description.has_mime_type(e, description, TEXT);
}

// What the description of a clip tells. `stamp` is the time in
// milliseconds when the clip went on the clipboard. `secret` tells that
// the clip has the mark of a secret, as `set_secret` gives it.
pub struct About { stamp: i64, secret: boolean }

function told(e: jni.Env, c: bindings.Classes, ctx: usize): Result[Option[About], jni.JavaError] {
  let clips = manager(e, c, ctx)?;
  if (clips.is_null()) {
    return Ok(None);
  }
  let description = c.clipboard_manager.get_primary_clip_description(e, clips)?;
  if (description.is_null() || !c.clip_description.has_mime_type(e, description, TEXT)?) {
    return Ok(None);
  }
  let stamp = c.clip_description.get_timestamp(e, description)?;
  let extras = c.clip_description.get_extras(e, description)?;
  if (extras.is_null()) {
    return Ok(Some(About { stamp: stamp, secret: false }));
  }
  return Ok(Some(About { stamp: stamp, secret: c.base_bundle.get_boolean(e, extras.as_base_bundle(), SENSITIVE)? }));
}

// What the clipboard tells about a clip with text, or `None` when it
// holds no such clip or Android refuses the call. The call does not read
// the text.
pub function about(ctx: usize): Option[About] {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return None;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  return told(e, c, ctx).unwrap_or(None);
}

// The clipboard holds a clip with text. The call does not read the text.
pub function has_text(ctx: usize): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  return described(e, c, ctx).unwrap_or(false);
}

function first(e: jni.Env, c: bindings.Classes, ctx: usize): Result[Option[string], jni.JavaError] {
  let clips = manager(e, c, ctx)?;
  if (clips.is_null()) {
    return Ok(None);
  }
  let clip = c.clipboard_manager.get_primary_clip(e, clips)?;
  if (clip.is_null() || c.clip_data.get_item_count(e, clip)? == 0) {
    return Ok(None);
  }
  let item = c.clip_data.get_item_at(e, clip, 0)?;
  let chars = c.clip_data_item.coerce_to_text(e, item, context(ctx))?;
  if (chars.is_null()) {
    return Ok(None);
  }
  return Ok(Some(c.char_sequence.to_string(e, chars)?));
}

// The text of the first item of the clip. It gives `None` when the
// clipboard is empty, and when Android does not let the app read it.
pub function text(ctx: usize): Option[string] {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return None;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  return first(e, c, ctx).unwrap_or(None);
}
```
