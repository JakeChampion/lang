# Android photos

This module reads the photos and the videos of the phone, for an app of `std/android`. It also shares them, and it moves them to the trash.

## Model

Android keeps a row for each photo and each video in the MediaStore, a content provider. `open` starts to read the rows, with the newest first. `read` gives the next part of them, so an app can show the first photos while it reads the others. `close` ends the reading.

An `Item` is one row. It has no pixels. A file of the path `path` has them, and an app with the permissions can read that file. `thumbnail` gives a small picture of a photo or of a video. Android makes it, keeps it in a file, and turns it the right way up. It reads each format of the phone, HEIC and AVIF included.

`generation` is a number that changes when a row changes. An app keeps the number of its last reading. After each Resume it compares the numbers, and it reads the rows again when they differ.

`trash` asks the person if the photos can go to the trash. Android shows the dialog and moves the files, so the app needs no permission to write. Android deletes the files after 30 days. The app sees the answer in `generation` at the next Resume.

## Contracts

The app must declare these permissions in its manifest: `READ_MEDIA_IMAGES`, `READ_MEDIA_VIDEO` and `READ_MEDIA_VISUAL_USER_SELECTED`, and `READ_EXTERNAL_STORAGE` for Android 12 and earlier. From Android 14, the person can give the app only some photos. `access` then gives `Part`, and `ask` shows the dialog again to change them. The answer to `ask` comes with the next Resume.

The module needs API level 30. Call each function on the loop thread. The provider is a different process, so a call can take some milliseconds, and `thumbnail` can take longer. Do not call `thumbnail` for many items in one frame.

`open` gives `None` with no access, and when Android refuses the call. The caller must close each `Reader`. `read` gives `None` when Android refuses, and an empty list after the last row.

A `taken` time is in milliseconds after 1970-01-01T00:00:00Z. A file with no such time gives the time of its last change. `width` and `height` are the numbers of the MediaStore, and they can be 0.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<items>>

<<permissions>>

<<reading>>

<<thumbnails>>

<<sharing and trash>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads, shares and removes the photos and the videos of the
// phone.
import "std/android";
import "std/android/draw";
import "std/android/photos/bindings";
import "std/i32";
import "std/i64";
import "std/jni";
import "std/option";
import "std/result";
import "std/string";
```

### `items`

`content://media/external/file` is `MediaStore.Files.getContentUri("external")`. Its table has photos and videos together, which gives one order for both. The content URI of a photo and the content URI of a video have different paths. The dialog of the trash accepts only those two.

```fern
<<items>>=
pub enum Kind { Photo, Video }

// One photo or video. `taken` is in milliseconds, `size` is in bytes, and
// `length` is the time of a video in milliseconds.
pub struct Item { id: i64, kind: Kind, path: string, mime: string, taken: i64, width: i32, height: i32, size: i64, length: i64 }

pub function (i: Item) uri(): string {
  let table = match i.kind {
    Photo => "images",
    Video => "video",
  };
  "content://media/external/" + table + "/media/" + i.id.to_string()
}

pub function (i: Item) is_video(): bool {
  match i.kind {
    Photo => false,
    Video => true,
  }
}

// The name of the file.
pub function (i: Item) name(): string {
  let parts = i.path.split("/");
  parts[parts.len() - 1]
}

// The directory of the file.
pub function (i: Item) folder(): string {
  let parts = i.path.split("/");
  parts.take(parts.len() - 1).join("/")
}
```

### `permissions`

```fern
<<permissions>>=
const IMAGES: string = "android.permission.READ_MEDIA_IMAGES";

const VIDEOS: string = "android.permission.READ_MEDIA_VIDEO";

const SELECTED: string = "android.permission.READ_MEDIA_VISUAL_USER_SELECTED";

const STORAGE: string = "android.permission.READ_EXTERNAL_STORAGE";

// `Part` is for photos without videos, for videos without photos, and for
// the photos that the person chose.
pub enum Access { All, Part, Nothing }

pub function access(ctx: android.App): Access {
  if android.sdk_version(ctx) < 33 {
    return if android.has_permission(ctx, STORAGE) { All } else { Nothing };
  }
  let images = android.has_permission(ctx, IMAGES);
  let videos = android.has_permission(ctx, VIDEOS);
  if images && videos {
    All
  } else if images || videos || android.has_permission(ctx, SELECTED) {
    Part
  } else {
    Nothing
  }
}

const PLACES: string = "android.permission.ACCESS_MEDIA_LOCATION";

// True when Android gives the EXIF data of a photo with its place. If not, a
// read of the file gives zeros there.
pub function places(ctx: android.App): bool {
  android.sdk_version(ctx) < 29 || android.has_permission(ctx, PLACES)
}

// Shows the dialog of the permission for the places of the photos. The
// manifest must have ACCESS_MEDIA_LOCATION.
pub function ask_places(ctx: android.App): () {
  android.request_permissions(ctx, [PLACES]);
}

// Shows the dialog of the permissions.
pub function ask(ctx: android.App): () {
  let sdk = android.sdk_version(ctx);
  let names = if sdk < 33 { [STORAGE] } else if sdk < 34 { [IMAGES, VIDEOS] } else { [IMAGES, VIDEOS, SELECTED] };
  android.request_permissions(ctx, names);
}
```

### `reading`

The cursor stays open between two calls of `read`, in a global reference. Android refuses an expression in the order of the rows. Thus the order is by `datetaken`, and the rows with no such time are the last ones. The generated wrapper of `getString` deletes the local reference of each text. Thus the number of rows does not change the size of the local frame.

```fern
<<reading>>=
const FILES: string = "content://media/external/file";

const COLUMNS: string[] = ["_id", "media_type", "_data", "mime_type", "datetaken", "date_modified", "width", "height", "_size", "duration"];

const NEWEST: string = "datetaken DESC, _id DESC";

// The rows that `read` has not given.
pub struct Reader { cursor: jni.Global }

function context(ctx: android.App): bindings.Context {
  unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) }
}

function cursor_of(r: Reader): bindings.Cursor {
  unsafe { bindings.cursor_from_raw(r.cursor.raw()) }
}

// `body` with the classes, in a local frame. A Java exception and a frame
// that Android refuses give `None`.
function with_java[T](ctx: android.App, body: (jni.Env, bindings.Classes) => Result[T, jni.JavaError]): Option[T] {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return None;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  body(e, c).ok()
}

function query(e: jni.Env, c: bindings.Classes, ctx: android.App): Result[Option[Reader], jni.JavaError] {
  let resolver = c.context.get_content_resolver(e, context(ctx))?;
  if resolver.is_null() {
    return Ok(None);
  }
  let files = c.uri.parse(e, FILES)?;
  let columns = unsafe { jni.object_from_raw(jni.string_array(e, COLUMNS).raw()) };
  jni.check(e)?;
  let cursor = c.content_resolver.query(e, resolver, files, columns, Some("media_type=1 OR media_type=3"), unsafe { jni.object_from_raw(0 as usize) }, Some(NEWEST))?;
  if cursor.is_null() {
    return Ok(None);
  }
  Ok(Some(Reader { cursor: jni.new_global_ref(e, cursor.object()) }))
}

// Starts to read the photos and the videos.
pub function open(ctx: android.App): Option[Reader] {
  match access(ctx) {
    Nothing => None,
    All | Part => with_java(ctx, (e: jni.Env, c: bindings.Classes): Result[Option[Reader], jni.JavaError] => query(e, c, ctx)).unwrap_or(None),
  }
}

function row(e: jni.Env, c: bindings.CursorClass, cursor: bindings.Cursor): Result[Item, jni.JavaError] {
  let taken = c.get_long(e, cursor, 4)?;
  let changed = c.get_long(e, cursor, 5)?;
  Ok(Item {
    id: c.get_long(e, cursor, 0)?,
    kind: if c.get_long(e, cursor, 1)? == 3i64 { Video } else { Photo },
    path: c.get_string(e, cursor, 2)?,
    mime: c.get_string(e, cursor, 3)?,
    taken: if taken > 0i64 { taken } else { changed * 1000i64 },
    width: c.get_long(e, cursor, 6)? as i32,
    height: c.get_long(e, cursor, 7)? as i32,
    size: c.get_long(e, cursor, 8)?,
    length: c.get_long(e, cursor, 9)?,
  })
}

// The next `most` items of `r`, or fewer at the end.
pub function read(ctx: android.App, r: Reader, most: i32): Option[Item[]] {
  with_java(ctx, (e: jni.Env, c: bindings.Classes): Result[Item[], jni.JavaError] => {
    let out: Item[] = [];
    while out.len() < most && c.cursor.move_to_next(e, cursor_of(r))? {
      out = out.append(row(e, c.cursor, cursor_of(r))?);
    }
    Ok(out)
  })
}

// Ends the reading. Do not use `r` after the call.
pub function close(ctx: android.App, r: Reader): () {
  let closed = with_java(ctx, (e: jni.Env, c: bindings.Classes): Result[(), jni.JavaError] => c.cursor.close(e, cursor_of(r)));
  let ignored = jni.delete_global_ref(android.env(ctx), r.cursor);
}

// The number of the last change of the MediaStore, or -1.
pub function generation(ctx: android.App): i64 {
  with_java(ctx, (e: jni.Env, c: bindings.Classes): Result[i64, jni.JavaError] => c.media_store.get_generation(e, context(ctx), "external")).unwrap_or(-1i64)
}
```

### `thumbnails`

`loadThumbnail` gives a bitmap in the memory of the app, so `getPixels` can read it.

```fern
<<thumbnails>>=
function small(e: jni.Env, c: bindings.Classes, ctx: android.App, i: Item, w: i32, h: i32): Result[Option[draw.Image], jni.JavaError] {
  let resolver = c.context.get_content_resolver(e, context(ctx))?;
  if resolver.is_null() {
    return Ok(None);
  }
  let uri = c.uri.parse(e, i.uri())?;
  let size = c.size.new(e, w, h)?;
  let bitmap = c.content_resolver.load_thumbnail(e, resolver, uri, size, unsafe { bindings.cancellation_signal_from_raw(0 as usize) })?;
  if bitmap.is_null() {
    return Ok(None);
  }
  let wide = c.bitmap.get_width(e, bitmap)?;
  let high = c.bitmap.get_height(e, bitmap)?;
  let ints = jni.new_int_array(e, wide * high);
  jni.check(e)?;
  c.bitmap.get_pixels(e, bitmap, ints.object(), 0, wide, 0, 0, wide, high)?;
  let argb = jni.int_array_region(e, ints.object(), 0, wide * high);
  jni.check(e)?;
  Ok(Some(draw.image_of_argb(wide, high, argb)))
}

// A small picture of `i`, at most about w by h pixels, with its shape kept
// and its top up.
pub function thumbnail(ctx: android.App, i: Item, w: i32, h: i32): Option[draw.Image] {
  with_java(ctx, (e: jni.Env, c: bindings.Classes): Result[Option[draw.Image], jni.JavaError] => small(e, c, ctx, i, w, h)).unwrap_or(None)
}
```

### `sharing and trash`

An `Intent` with one item has the action `SEND` and a URI. With more items, it has the action `SEND_MULTIPLE` and a list of URIs.

```fern
<<sharing and trash>>=
// The MIME type for all of `items`.
function mime_of(items: Item[]): string {
  if items.len() == 1 {
    return items[0].mime;
  }
  let videos = items.filter((i: Item): bool => i.is_video()).len();
  if videos == 0 { "image/*" } else if videos == items.len() { "video/*" } else { "*/*" }
}

function uris(e: jni.Env, c: bindings.Classes, items: Item[]): Result[bindings.ArrayList, jni.JavaError] {
  let list = c.array_list.new(e)?;
  for i in items {
    let uri = c.uri.parse(e, i.uri())?;
    c.array_list.add(e, list, uri.object())?;
    let ignored = jni.delete_local_ref(e, uri.local());
  }
  Ok(list)
}

function sent(e: jni.Env, c: bindings.Classes, items: Item[]): Result[bindings.Intent, jni.JavaError] {
  if items.len() == 1 {
    let intent = c.intent.new(e, "android.intent.action.SEND")?;
    let uri = c.uri.parse(e, items[0].uri())?;
    let ignored = c.intent.put_extra(e, intent, "android.intent.extra.STREAM", uri.as_parcelable())?;
    return Ok(intent);
  }
  let intent = c.intent.new(e, "android.intent.action.SEND_MULTIPLE")?;
  let ignored = c.intent.put_parcelable_array_list_extra(e, intent, "android.intent.extra.STREAM", uris(e, c, items)?)?;
  Ok(intent)
}

function start(e: jni.Env, c: bindings.Classes, ctx: android.App, intent: bindings.Intent): Result[(), jni.JavaError] {
  let flagged = c.intent.add_flags(e, intent, bindings.INTENT_FLAG_GRANT_READ_URI_PERMISSION)?;
  let chooser = c.intent.create_chooser(e, intent, unsafe { bindings.char_sequence_from_raw(0 as usize) })?;
  c.activity.start_activity(e, activity(ctx), chooser)
}

function activity(ctx: android.App): bindings.Activity {
  unsafe { bindings.activity_from_raw(android.activity_object(ctx).raw()) }
}

// Shows the apps that can take `items`, and gives them to the one that the
// person chooses. False when there is no item, and when Android refuses.
pub function share(ctx: android.App, items: Item[]): bool {
  if items.len() == 0 || android.detached(ctx) {
    return false;
  }
  with_java(ctx, (e: jni.Env, c: bindings.Classes): Result[(), jni.JavaError] => {
    let intent = sent(e, c, items)?;
    let typed = c.intent.set_type(e, intent, mime_of(items))?;
    start(e, c, ctx, intent)
  }).is_some()
}

// Shows `i` in the app that the person chooses, for example a video player.
pub function show(ctx: android.App, i: Item): bool {
  if android.detached(ctx) {
    return false;
  }
  with_java(ctx, (e: jni.Env, c: bindings.Classes): Result[(), jni.JavaError] => {
    let intent = c.intent.new(e, "android.intent.action.VIEW")?;
    let uri = c.uri.parse(e, i.uri())?;
    let typed = c.intent.set_data_and_type(e, intent, uri, i.mime)?;
    start(e, c, ctx, intent)
  }).is_some()
}

function request(e: jni.Env, c: bindings.Classes, ctx: android.App, items: Item[]): Result[bool, jni.JavaError] {
  let resolver = c.context.get_content_resolver(e, context(ctx))?;
  if resolver.is_null() || !c.media_store.has_create_trash_request() {
    return Ok(false);
  }
  let asked = c.media_store.create_trash_request(e, resolver, uris(e, c, items)?.as_collection(), true)?;
  if asked.is_null() {
    return Ok(false);
  }
  let sender = c.pending_intent.get_intent_sender(e, asked)?;
  c.activity.start_intent_sender_for_result(e, activity(ctx), sender, 0, unsafe { bindings.intent_from_raw(0 as usize) }, 0, 0, 0)?;
  Ok(true)
}

// Shows the dialog that asks if `items` can go to the trash. False when
// there is no item, and when Android shows no dialog.
pub function trash(ctx: android.App, items: Item[]): bool {
  if items.len() == 0 || android.detached(ctx) {
    return false;
  }
  with_java(ctx, (e: jni.Env, c: bindings.Classes): Result[bool, jni.JavaError] => request(e, c, ctx, items)).unwrap_or(false)
}
```
