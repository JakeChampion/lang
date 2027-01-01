# Android media files

This module finds an audio file of the MediaStore of the phone, and changes its bytes, for a NativeActivity app of `std/android`. It also puts a new file in the shared storage of the phone, and gives a new file to the share sheet.

## Model

Android lets an app change only its own files and the files that the person gives it. An audio file of another app has a content URI in the MediaStore. `audio_uri` finds that URI from the path of the file.

`ask_write` shows the dialog of the system that asks the person to let the app change the file. The app does not get the answer of the dialog. It tries the write again when its activity comes back, and the write works when the person said yes.

`write` writes all the bytes of the file through the content resolver. It writes a part of 1 MiB at a time, so the Java heap holds only one part.

`save` puts a new file in a folder of the shared storage, such as `Download/Sensors/`. The app needs no permission for a file that it adds. The first part of the folder selects the collection of the MediaStore:

| First part of the folder | Collection |
|---|---|
| `Download` | Downloads |
| `Pictures`, `DCIM` | Images |
| `Movies` | Video |
| `Music`, `Podcasts`, `Ringtones`, `Alarms`, `Notifications`, `Audiobooks`, `Recordings` | Audio |
| Each other folder, such as `Documents` | Files |

When the bytes do not all get to the file, `save` removes the file. The person thus sees no file with a part of the bytes.

`share` saves the file in the same way. Then it opens the share sheet of Android, and the person picks the app that gets the file. The app that gets the file can read only that file.

`ask_write` needs API level 30. The other functions need API level 29.

## Contracts

Call each function on the loop thread, while the activity is valid. `context` is the activity, or another Context of the app. Each function gives 0 or false when Android has no such file or does not let the app do it, and clears the Java exception.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<media>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module finds an audio file of the MediaStore and changes its bytes.
// It also puts a new file in the shared storage and in the share sheet.
import "std/android";
import "std/jni";
import "std/android/media/bindings";
import "std/result";
```

### `media`

The query matches the column `_data`, which has the path of the file.

```fern
<<media>>=
// The bytes of one part of `write`.
const PART: i32 = 1048576;

// The request code of the dialog of `ask_write`.
const ASK_CODE: i32 = 7301;

function resolver_of(e: jni.Env, c: bindings.Classes, context: bindings.Context): Result[bindings.ContentResolver, jni.JavaError] {
  let resolver = c.context.get_content_resolver(e, context)?;
  if (resolver.is_null()) {
    return Err(jni.JavaError { text: "content resolver unavailable" });
  }
  return Ok(resolver);
}

function first_id(e: jni.Env, c: bindings.Classes, cursor: bindings.Cursor): Result[i64, jni.JavaError] {
  let found = c.cursor.move_to_first(e, cursor)?;
  if (!found) {
    return Ok(-1i64);
  }
  return c.cursor.get_long(e, cursor, 0);
}

function string_array(e: jni.Env, value: string): Result[jni.Object, jni.JavaError] {
  let text = jni.checked_string(e, value)?;
  let class = jni.get_object_class(e, text.object());
  jni.check(e)?;
  let array = jni.new_object_array(e, 1, class.borrow(), text.object());
  jni.check(e)?;
  return Ok(array.object());
}

function query_id(e: jni.Env, c: bindings.Classes, resolver: bindings.ContentResolver, base: bindings.Uri, path: string): Result[i64, jni.JavaError] {
  let columns = string_array(e, "_id")?;
  let paths = string_array(e, path)?;
  let cursor = c.content_resolver.query(e, resolver, base, columns, "_data=?", paths, None)?;
  if (cursor.is_null()) {
    return Ok(-1i64);
  }
  let result = first_id(e, c, cursor);
  c.cursor.close(e, cursor)?;
  return result;
}

function locate(e: jni.Env, c: bindings.Classes, resolver: bindings.ContentResolver, path: string): Result[bindings.Uri, jni.JavaError] {
  let base = c.media_store_audio_media.get_content_uri(e, "external")?;
  if (!base.is_null()) {
    let id = query_id(e, c, resolver, base, path)?;
    if (id >= 0i64) {
      return c.content_uris.with_appended_id(e, base, id);
    }
  }
  return Ok(unsafe { bindings.uri_from_raw(0 as usize) });
}

function lookup(e: jni.Env, context: jni.Object, path: string): Result[usize, jni.JavaError] {
  let c = bindings.classes(e)?;
  defer c.release(e);
  let resolver = resolver_of(e, c, unsafe { bindings.context_from_raw(context.raw()) })?;
  let uri = locate(e, c, resolver, path)?;
  return Ok(uri.raw());
}

// Returns a local reference in the caller's frame.
pub function audio_uri(e: jni.Env, context: jni.Object, path: string): jni.Local {
  if (!jni.push_local_frame(e, 48)) {
    return unsafe { jni.local_from_raw(0 as usize) };
  }
  return jni.pop_local_frame(e, unsafe { jni.object_from_raw(lookup(e, context, path).unwrap_or(0 as usize)) });
}

function request(e: jni.Env, c: bindings.Classes, activity: bindings.Activity, resolver: bindings.ContentResolver, uri: bindings.Uri): Result[bool, jni.JavaError] {
  let list = c.collections.singleton_list(e, uri.object())?;
  let pending = c.media_store.create_write_request(e, resolver, list.as_collection())?;
  if (pending.is_null()) {
    return Ok(false);
  }
  let sender = c.pending_intent.get_intent_sender(e, pending)?;
  if (sender.is_null()) {
    return Ok(false);
  }
  c.activity.start_intent_sender_for_result(e, activity, sender, ASK_CODE, unsafe { bindings.intent_from_raw(0 as usize) }, 0, 0, 0)?;
  return Ok(true);
}

function ask(e: jni.Env, activity: bindings.Activity, path: string): Result[bool, jni.JavaError] {
  let c = bindings.classes(e)?;
  defer c.release(e);
  let resolver = resolver_of(e, c, activity.as_context())?;
  let uri = locate(e, c, resolver, path)?;
  if (uri.is_null()) {
    return Ok(false);
  }
  return request(e, c, activity, resolver, uri);
}

pub function ask_write(ctx: android.App, path: string): bool {
  if (android.sdk_version(ctx) < 30) {
    return false;
  }
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 48)) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  return ask(e, unsafe { bindings.activity_from_raw(android.activity_object(ctx).raw()) }, path).unwrap_or(false);
}

function write_parts(e: jni.Env, c: bindings.Classes, out: bindings.OutputStream, bytes: [u8]): Result[bool, jni.JavaError] {
  let chunk = jni.new_byte_array(e, bytes.len().min(PART).max(1));
  jni.check(e)?;
  if (chunk.is_null()) {
    return Ok(false);
  }
  let at = 0;
  while (at < bytes.len()) {
    let size = (bytes.len() - at).min(PART);
    jni.set_byte_array_region(e, chunk.object(), 0, bytes[at:at + size]);
    jni.check(e)?;
    c.output_stream.write(e, out, chunk.object(), 0, size)?;
    at += size;
  }
  return Ok(true);
}

function replace(e: jni.Env, context: bindings.Context, path: string, bytes: [u8]): Result[bool, jni.JavaError] {
  let c = bindings.classes(e)?;
  defer c.release(e);
  let resolver = resolver_of(e, c, context)?;
  let uri = locate(e, c, resolver, path)?;
  if (uri.is_null()) {
    return Ok(false);
  }
  let out = c.content_resolver.open_output_stream(e, resolver, uri, "wt")?;
  if (out.is_null()) {
    return Ok(false);
  }
  let result = write_parts(e, c, out, bytes);
  c.output_stream.close(e, out)?;
  return result;
}

pub function write(e: jni.Env, context: jni.Object, path: string, bytes: [u8]): bool {
  if (!jni.push_local_frame(e, 48)) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  return replace(e, unsafe { bindings.context_from_raw(context.raw()) }, path, bytes).unwrap_or(false);
}

<<new files>>
```

### `new files`

The MediaStore refuses a file in a folder that its collection does not hold, so the folder selects the collection.

```fern
<<new files>>=
const AUDIO_FOLDERS: string[] = ["Music", "Podcasts", "Ringtones", "Alarms", "Notifications", "Audiobooks", "Recordings"];

// The collection of the MediaStore that holds the folder `dir`.
function collection(e: jni.Env, c: bindings.Classes, dir: string): Result[bindings.Uri, jni.JavaError] {
  let top = dir.split("/")[0];
  if top == "Download" {
    return c.media_store_downloads.get_content_uri(e, "external");
  }
  if top == "Pictures" || top == "DCIM" {
    return c.media_store_images_media.get_content_uri(e, "external");
  }
  if top == "Movies" {
    return c.media_store_video_media.get_content_uri(e, "external");
  }
  if AUDIO_FOLDERS.contains(top) {
    return c.media_store_audio_media.get_content_uri(e, "external");
  }
  c.media_store_files.get_content_uri(e, "external")
}

function fill(e: jni.Env, c: bindings.Classes, resolver: bindings.ContentResolver, uri: bindings.Uri, bytes: [u8]): Result[bool, jni.JavaError] {
  let out = c.content_resolver.open_output_stream(e, resolver, uri, "w")?;
  if out.is_null() {
    return Ok(false);
  }
  let result = write_parts(e, c, out, bytes);
  c.output_stream.close(e, out)?;
  result
}

// Gives the content URI of the new file, or a null URI when Android does not
// take the file.
function insert(e: jni.Env, c: bindings.Classes, resolver: bindings.ContentResolver, name: string, mime: string, dir: string, bytes: [u8]): Result[bindings.Uri, jni.JavaError] {
  let none = unsafe { bindings.uri_from_raw(0 as usize) };
  let base = collection(e, c, dir)?;
  if base.is_null() {
    return Ok(none);
  }
  let values = c.content_values.new(e)?;
  c.content_values.put(e, values, "_display_name", name)?;
  c.content_values.put(e, values, "mime_type", mime)?;
  c.content_values.put(e, values, "relative_path", dir)?;
  let uri = c.content_resolver.insert(e, resolver, base, values)?;
  if uri.is_null() {
    return Ok(none);
  }
  if fill(e, c, resolver, uri, bytes).unwrap_or(false) {
    return Ok(uri);
  }
  let removed = c.content_resolver.delete(e, resolver, uri, None, unsafe { jni.object_from_raw(0 as usize) })?;
  Ok(none)
}

function add(e: jni.Env, context: bindings.Context, name: string, mime: string, dir: string, bytes: [u8]): Result[bool, jni.JavaError] {
  let c = bindings.classes(e)?;
  defer c.release(e);
  let resolver = resolver_of(e, c, context)?;
  let uri = insert(e, c, resolver, name, mime, dir, bytes)?;
  Ok(!uri.is_null())
}

pub function save(e: jni.Env, context: jni.Object, name: string, mime: string, dir: string, bytes: [u8]): bool {
  if !jni.push_local_frame(e, 48) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  add(e, unsafe { bindings.context_from_raw(context.raw()) }, name, mime, dir, bytes).unwrap_or(false)
}

function send(e: jni.Env, activity: bindings.Activity, name: string, mime: string, dir: string, bytes: [u8]): Result[bool, jni.JavaError] {
  let c = bindings.classes(e)?;
  defer c.release(e);
  let resolver = resolver_of(e, c, activity.as_context())?;
  let uri = insert(e, c, resolver, name, mime, dir, bytes)?;
  if uri.is_null() {
    return Ok(false);
  }
  let intent = c.intent.new(e, "android.intent.action.SEND")?;
  let typed = c.intent.set_type(e, intent, mime)?;
  let filled = c.intent.put_extra(e, intent, "android.intent.extra.STREAM", uri.as_parcelable())?;
  let flagged = c.intent.add_flags(e, intent, bindings.INTENT_FLAG_GRANT_READ_URI_PERMISSION)?;
  let chooser = c.intent.create_chooser(e, intent, unsafe { bindings.char_sequence_from_raw(0 as usize) })?;
  if chooser.is_null() {
    return Ok(false);
  }
  c.activity.start_activity(e, activity, chooser)?;
  Ok(true)
}

pub function share(ctx: android.App, name: string, mime: string, dir: string, bytes: [u8]): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 48) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  send(e, unsafe { bindings.activity_from_raw(android.activity_object(ctx).raw()) }, name, mime, dir, bytes).unwrap_or(false)
}
```
