# Android folders

This module lets the person choose a folder or a file of the phone, for an app of `std/android`. It reads the files of that folder.

## Model

The picker of Android shows the folders of the storage and of the apps that keep documents. `pick` shows it. The person chooses a folder, and the app can then read each file below it. The app needs no permission in its manifest.

The result comes to `onActivityResult` of the activity. Give it to `picked`, which keeps the right to read the folder after a restart of the phone. The loop then gets an event, and `event` gives the address of the folder. Keep that address: the app can use it at a later start, until it calls `drop` or the person takes the right back.

`pick_file` shows the picker of files. Its result goes the same way, and `event` then gives the address of one file. `open` of `std/android/intents` opens that address.

`files` gives the files of the folder and of the folders in it. Each file has the time of its last change, so that an app reads only the files that changed. `open` gives a descriptor of one file.

## Contracts

Call `pick`, `pick_file`, `event`, `files`, `open` and `drop` on the loop thread, and call `picked` in `onActivityResult`, on the UI thread. `pick`, `pick_file` and `open` need an activity. `files` and `drop` also work while the loop has no activity.

`files` gives `None` when the app has no right to the folder, and when one folder of it fails. Thus a missing file in a result is a file that the person deleted, and not an error. It gives at most `MOST` files, and it goes at most `DEEPEST` folders down. An app that keeps documents can be a different process or a server, so a call can take a long time. Do not call `files` for each frame.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<the choice>>

<<the files>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads the files of a folder that the person chose.
import "std/android";
import "std/android/folder/bindings";
import "std/android/intents";
import "std/jni";
import "std/log";
import "std/result";
```

### `the choice`

```fern
<<the choice>>=
// The kind of the event with the address of the folder or of the file.
const CHOSEN: i32 = 103;

// Activity.RESULT_OK.
const DONE: i32 = -1;

// Intent.FLAG_GRANT_READ_URI_PERMISSION, and the same flag with
// FLAG_GRANT_PERSISTABLE_URI_PERMISSION.
const READ: i32 = 1;

const READ_AND_KEEP: i32 = 65;

// Runs `body` with the classes of this module, in a frame of `refs` local
// references. It gives None after an error of Java.
function within[T](e: jni.Env, refs: i32, body: (bindings.Classes) => Result[T, jni.JavaError]): Option[T] {
  if !jni.push_local_frame(e, refs) {
    return None;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  match body(c) {
    Ok(value) => {
      return Some(value);
    },
    Err(why) => {
      log.warn("folder: " + why.message());
      return None;
    }
  }
}

// Shows the picker of folders. The result comes to onActivityResult of
// the activity with the request code `request`. It is false when Android
// shows no picker.
pub function pick(ctx: android.App, request: i32): bool {
  asked(ctx, request, "android.intent.action.OPEN_DOCUMENT_TREE", "")
}

// Shows the picker of files, for one file of the MIME type `mime`, such as
// "text/plain" or "*/*". The result comes as that of `pick`.
pub function pick_file(ctx: android.App, mime: string, request: i32): bool {
  asked(ctx, request, "android.intent.action.OPEN_DOCUMENT", mime)
}

function asked(ctx: android.App, request: i32, action: string, mime: string): bool {
  if android.detached(ctx) {
    return false;
  }
  let e = android.env(ctx);
  within(e, 16, (c: bindings.Classes): Result[bool, jni.JavaError] => {
    let intent = c.intent.new(e, action)?;
    c.intent.add_flags(e, intent, READ_AND_KEEP)?;
    if mime != "" {
      c.intent.add_category(e, intent, "android.intent.category.OPENABLE")?;
      c.intent.set_type(e, intent, mime)?;
    }
    c.activity.start_activity_for_result(e, unsafe { bindings.activity_from_raw(android.activity_object(ctx).raw()) }, intent, request)?;
    Ok(true)
  }).unwrap_or(false)
}

function resolver_of(e: jni.Env, c: bindings.Classes, context: usize): Result[bindings.ContentResolver, jni.JavaError] {
  c.context.get_content_resolver(e, unsafe { bindings.context_from_raw(context) })
}

// The result `result` with the Intent `data` that onActivityResult of
// `activity` got for the request of `pick` or `pick_file`. It keeps the
// right to read the folder or the file, and sends its address to the loop. A person who chose nothing
// gives no event.
pub function picked(e: jni.Env, activity: jni.Object, result: i32, data: jni.Object): () {
  if result != DONE || data.is_null() {
    return;
  }
  let address = within(e, 16, (c: bindings.Classes): Result[string, jni.JavaError] => {
    let uri = c.intent.get_data(e, unsafe { bindings.intent_from_raw(data.raw()) })?;
    if uri.is_null() {
      return Ok("");
    }
    c.content_resolver.take_persistable_uri_permission(e, resolver_of(e, c, activity.raw())?, uri, READ)?;
    c.uri.to_string(e, uri)
  }).unwrap_or("");
  if address != "" {
    let sent = android.tell_text(e, CHOSEN, address);
  }
}

// The address of the folder or of the file in the event `e` of the loop, or None for a
// different event.
pub function event(e: android.Event): Option[string] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if kind == CHOSEN { Some(android.taken_text(arg)) } else { None }
}

// Gives the right to read `folder` back to Android. It can be the address
// of a file.
pub function drop(ctx: android.App, folder: string): () {
  let e = android.env(ctx);
  let done = within(e, 16, (c: bindings.Classes): Result[(), jni.JavaError] => c.content_resolver.release_persistable_uri_permission(e, resolver_of(e, c, android.activity_object(ctx).raw())?, c.uri.parse(e, folder)?, READ));
}
```

### `the files`

The columns are those of `DocumentsContract.Document`. A provider can give no size and no time of a change, and `getLong` then gives 0. Each folder has its own frame of local references.

```fern
<<the files>>=
// The most files that `files` gives.
pub const MOST: i32 = 1000;

// The most folders between the folder that the person chose and a file.
pub const DEEPEST: i32 = 8;

const COLUMNS: string[] = ["document_id", "_display_name", "mime_type", "_size", "last_modified"];

const FOLDER: string = "vnd.android.document/directory";

// A file: its number for `open`, its name with the folders before it, its
// MIME type, its size in bytes, and the time of its last change in
// milliseconds after 1970-01-01T00:00:00Z. The size or the time is 0 when
// Android does not know it.
pub struct File { id: string, name: string, mime: string, size: i64, changed: i64 }

function rows(e: jni.Env, c: bindings.Classes, cursor: bindings.Cursor, before: string, most: i32): Result[File[], jni.JavaError] {
  let out: File[] = [];
  while out.len() < most && c.cursor.move_to_next(e, cursor)? {
    out = out.append(File { id: c.cursor.get_string(e, cursor, 0)?, name: before + c.cursor.get_string(e, cursor, 1)?, mime: c.cursor.get_string(e, cursor, 2)?, size: c.cursor.get_long(e, cursor, 3)?, changed: c.cursor.get_long(e, cursor, 4)? });
  }
  Ok(out)
}

// The files and the folders in the folder with the number `id`, or in the
// folder that the person chose for "".
function children(ctx: android.App, folder: string, id: string, before: string, most: i32): Option[File[]] {
  let e = android.env(ctx);
  let found = within(e, 32, (c: bindings.Classes): Result[Option[File[]], jni.JavaError] => {
    let resolver = resolver_of(e, c, android.activity_object(ctx).raw())?;
    let tree = c.uri.parse(e, folder)?;
    let from = if id == "" { c.documents_contract.get_tree_document_id(e, tree)? } else { id };
    let list = c.documents_contract.build_child_documents_uri_using_tree(e, tree, from)?;
    let columns = unsafe { jni.object_from_raw(jni.string_array(e, COLUMNS).raw()) };
    jni.check(e)?;
    let none = unsafe { jni.object_from_raw(0 as usize) };
    let cursor = c.content_resolver.query(e, resolver, list, columns, None, none, None)?;
    if cursor.is_null() {
      return Ok(None);
    }
    let read = rows(e, c, cursor, before, most);
    c.cursor.close(e, cursor)?;
    Ok(Some(read?))
  });
  found.unwrap_or(None)
}

// The files of `folder`, an address that `event` gave, and of the folders
// in it.
pub function files(ctx: android.App, folder: string): Option[File[]] {
  let out: File[] = [];
  let level = [("", "")];
  let depth = 0;
  while level.len() > 0 && depth <= DEEPEST {
    let next: (string, string)[] = [];
    for (id, before) in level {
      for f in children(ctx, folder, id, before, MOST)? {
        if f.mime == FOLDER {
          next = next.append((f.id, f.name + "/"));
        } else if out.len() < MOST {
          out = out.append(f);
        }
      }
      if out.len() >= MOST {
        return Some(out);
      }
    }
    level = next;
    depth += 1;
  }
  Some(out)
}

// A descriptor to read the file with the number `id` of `folder`, or None
// when Android does not open it. The caller closes the descriptor.
pub function open(ctx: android.App, folder: string, id: string): Option[i32] {
  let e = android.env(ctx);
  let address = within(e, 16, (c: bindings.Classes): Result[string, jni.JavaError] => c.uri.to_string(e, c.documents_contract.build_document_uri_using_tree(e, c.uri.parse(e, folder)?, id)?))?;
  intents.open(ctx, address)
}
```
