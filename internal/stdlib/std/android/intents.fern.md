# Android intents

This module gives the intents that start an activity to the loop of an app of `std/android`.

## Model

An intent is the message with which Android, or another app, starts an activity. It has an action, such as `android.intent.action.VIEW`. It can have data, which is a URI, and the MIME type of that data. It can have extras, each with a name.

The intent filters of the app tell Android which intents the app takes. The `[[android.intent_filter]]` tables of `fern.toml` give them to the first activity. The `actions`, `categories` and `data` keys of an `[[android.activity]]` table give one filter to another activity. `docs/PACKAGES.md` has the keys.

`current` gives the intent of the activity in front of the loop. That is the intent that started the activity. An app reads it for values that it can read more than one time, such as an extra that configures the app.

`take` gives the same intent, but only one time. An app does the action of an intent after `take`, such as the action of a shortcut or a file that another app shares. It calls `take` when its loop starts, at each `Resume` event, and at each `Posted(android.FRONT, _)` event. An activity that comes back in front gives the intent that it already gave, so `take` gives `None` for it.

The first activity has the launch mode `singleTask`. If it already runs, Android does not start it again: it calls the `onNewIntent` method of the activity. `NativeActivity` has no native callback for that method. So the app declares a @jni class that extends `android.app.NativeActivity`, and its `onNewIntent` calls `arrived`:

```
@jni("dev.fern.reader.Main extends android.app.NativeActivity", "void onNewIntent(android.content.Intent)")
pub function main_new_intent(env: jni.Env, thiz: jni.Object, intent: jni.Object): () {
  intents.arrived(env, thiz, intent);
}
```

`arrived` makes the intent the intent of the activity, so `current` and `take` give it from then on. It also tells the loop, and `event` is true for that event of the loop. Android calls `onNewIntent` before the `Resume` of the activity, so an app that calls `take` at each `Resume` does not need the event. An `[[android.activity]]` table can name such a class. Then that activity gets its new intents in the same way.

An activity has one intent. When a second intent arrives before the app takes the first one, `take` gives only the second one.

`action`, `data`, `mime`, `extra`, `extra_int` and `extra_uri` read an intent. The extras of an intent are not a list that the app can trust: the app asks for each extra by its name.

`open` opens the content of a URI of the content scheme for reading. The data of a VIEW intent and the stream extra of a SEND intent are such URIs. It gives a file descriptor that the app owns. The app reads it with `process.reader_on` and closes that reader. The sender of the intent gives the app the permission to read the URI, and that permission ends with the activity.

`named` gives the name and the MIME type of the content of such a URI, as its provider tells them. The name is the `_display_name` column of the provider. The module asks the provider with an empty selection and an empty sort order. Each value is "" when the provider does not give it. The provider is a different app, so treat the name and the type as input that is not trusted.

`browse` sends an intent out. It asks Android to show a link, with the action `android.intent.action.VIEW` and the category `android.intent.category.BROWSABLE`. Thus only an activity that declares that a link from a web page is safe for it can take the link. A browser takes each link of the `http` and `https` schemes. `browse` is false when no activity takes the link.

`start` sends an intent with an action, data and extras to a different app, such as the dialer or the clock. It adds no category. Android shows the activity of that app, and the person completes the task there. Some actions need a permission in the manifest: `android.intent.action.SET_ALARM` and `android.intent.action.SET_TIMER` need `com.android.alarm.permission.SET_ALARM`.

`share` also sends an intent out. It asks Android to show the sheet for a share. With that sheet, a person gives a text to a different app, such as a mail app. The intent has the action `android.intent.action.SEND`, the type `text/plain`, and the text as the extra `android.intent.extra.TEXT`. The person chooses the app, or closes the sheet. `share` is false when Android cannot show the sheet.

Two functions read one value and keep no `Intent`. `take_action` takes the intent and gives its action. `current_extra` gives the text of an extra of the intent of the activity in front.

`extra` and `current_extra` read each `CharSequence` of Java. A text that a person selects in a different app can have styles, and `getStringExtra` gives nothing for it.

## Contracts

Call `arrived` on the UI thread, in the `onNewIntent` of the activity. Call each other function on the loop thread.

Each `Intent` holds a global reference until `release`. Call `release` one time for each `Intent` that `current` or `take` gave, and do not use the `Intent` after that.

`take` puts the boolean extra `dev.fern.intents.taken` into the intent that it gives. A sender that puts this extra into its intent hides that intent from `take`.

The sender of an intent can be any app. Treat each value of an intent as input that is not trusted.

Close the file descriptor of `open` one time. Android does not close it.

`browse` does not examine the link. Some links come from input that is not trusted, such as a code that the camera read. Show such a link to the person before the call of `browse`.

`start` does not examine the action, the data or the extras. Do not use an action that does a task with no confirmation of the person, such as `android.intent.action.CALL`, for values from input that is not trusted.

`share` gives the text to the app that the person chooses. Do not call it with a text that the person did not ask to share.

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
pub struct Intent { held: jni.Global }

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
  jni.push_local_frame(e, 16)
}

function end(e: jni.Env): () {
  jni.pop_local_frame(e, jni.null());
}

// The onNewIntent of the activity `activity`: the Java Intent `intent` is
// now the intent of the activity, and the loop gets an event about it.
pub function arrived(e: jni.Env, activity: jni.Object, intent: jni.Object): () {
  if intent.is_null() || !begin(e) {
    return;
  }
  defer end(e);
  if let Ok(c) = bindings.activity_class(e) {
    let kept = c.set_intent(e, unsafe { bindings.activity_from_raw(activity.raw()) }, unsafe { bindings.intent_from_raw(intent.raw()) });
    c.release(e);
  }
  let told = android.tell(e, ARRIVED, 0 as usize);
}
```

### `the loop`

`Intent.getParcelableExtra` gives the `android.net.Uri` of an extra such as `android.intent.extra.STREAM`. Its `toString` is the text of the URI.

```fern
<<the loop>>=
// The event `e` of the loop tells that `arrived` gave an activity a new
// intent.
pub function event(e: android.Event): bool {
  match e {
    android.Posted(kind, _) => kind == ARRIVED,
    _ => false,
  }
}

// The intent of the activity in front of the loop: the intent that started
// it, or the last intent that `arrived` got for it. It is None while the
// loop has no activity.
pub function current(ctx: android.App): Option[Intent] {
  if android.detached(ctx) {
    return None;
  }
  let e = android.env(ctx);
  if !begin(e) {
    return None;
  }
  defer end(e);
  let Ok(c) = bindings.activity_class(e) else {
    return None;
  };
  defer c.release(e);
  let Ok(got) = c.get_intent(e, unsafe { bindings.activity_from_raw(android.activity_object(ctx).raw()) }) else {
    return None;
  };
  if got.is_null() {
    return None;
  }
  let held = jni.new_global_ref(e, got.object());
  if held.is_null() {
    return None;
  }
  Some(Intent { held: held })
}

// The extra with which `take` marks an intent that it gave.
const TAKEN: string = "dev.fern.intents.taken";

// Marks the intent `i`. It is false when `i` already has the mark, or when
// Java refuses the mark.
function mark(ctx: android.App, i: Intent): bool {
  let e = android.env(ctx);
  if !begin(e) {
    return false;
  }
  defer end(e);
  let Ok(c) = bindings.intent_class(e) else {
    return false;
  };
  defer c.release(e);
  let x = unsafe { bindings.intent_from_raw(i.held.raw()) };
  if c.get_boolean_extra(e, x, TAKEN, false).unwrap_or(true) {
    return false;
  }
  c.put_extra_string_boolean(e, x, TAKEN, true).is_ok()
}

// The intent of the activity in front of the loop, one time: the next call
// gives None until the activity in front has another intent.
pub function take(ctx: android.App): Option[Intent] {
  let i = current(ctx)?;
  if mark(ctx, i) {
    return Some(i);
  }
  release(ctx, i);
  None
}

// Takes the intent of the activity in front, and gives its action. It is
// "" when `take` gives no intent, or when the intent has no action.
pub function take_action(ctx: android.App): string {
  let Some(i) = take(ctx) else {
    return "";
  };
  let name = action(ctx, i);
  release(ctx, i);
  name
}

// The text of the extra `name` of the intent of the activity in front, or ""
// when it has none.
pub function current_extra(ctx: android.App, name: string): string {
  let Some(i) = current(ctx) else {
    return "";
  };
  let value = extra(ctx, i, name);
  release(ctx, i);
  value
}

// The string that `read` gets from the intent `i`, or "" when the intent
// has none.
function text_of(ctx: android.App, i: Intent, read: (jni.Env, bindings.IntentClass, bindings.Intent) => Result[string, jni.JavaError]): string {
  let e = android.env(ctx);
  if !begin(e) {
    return "";
  }
  defer end(e);
  let Ok(c) = bindings.intent_class(e) else {
    return "";
  };
  defer c.release(e);
  match read(e, c, unsafe { bindings.intent_from_raw(i.held.raw()) }) {
    Ok(text) => text,
    Err(_) => "",
  }
}

// The action of the intent `i`, such as "android.intent.action.VIEW", or
// "" when it has none.
pub function action(ctx: android.App, i: Intent): string {
  text_of(ctx, i, (e: jni.Env, c: bindings.IntentClass, x: bindings.Intent): Result[string, jni.JavaError] => c.get_action(e, x))
}

// The data of the intent `i` as the text of a URI, such as
// "https://example.com/a" or "content://media/1", or "" when it has none.
pub function data(ctx: android.App, i: Intent): string {
  text_of(ctx, i, (e: jni.Env, c: bindings.IntentClass, x: bindings.Intent): Result[string, jni.JavaError] => c.get_data_string(e, x))
}

// The MIME type that the sender gave the intent `i`, or "" when it gave
// none. An intent with data of the content scheme can have no type here.
pub function mime(ctx: android.App, i: Intent): string {
  text_of(ctx, i, (e: jni.Env, c: bindings.IntentClass, x: bindings.Intent): Result[string, jni.JavaError] => c.get_type(e, x))
}

// The text of the extra `name` of the intent `i`, such as
// "android.intent.extra.TEXT", or "" when it has no text with that name.
pub function extra(ctx: android.App, i: Intent, name: string): string {
  text_of(ctx, i, (e: jni.Env, c: bindings.IntentClass, x: bindings.Intent): Result[string, jni.JavaError] => chars_text(e, c, x, name))
}

// A sender can give a text with styles, which is not a string of Java. Its
// `toString` is the text with no styles.
function chars_text(e: jni.Env, c: bindings.IntentClass, x: bindings.Intent, name: string): Result[string, jni.JavaError] {
  shown_text(e, c.get_char_sequence_extra(e, x, name)?)
}

// The `toString` of the object `got`, or "" for null.
function shown_text(e: jni.Env, got: jni.Object): Result[string, jni.JavaError] {
  if got.is_null() {
    return Ok("");
  }
  let text = jni.call_object(e, got, "toString", "()Ljava/lang/String;", []);
  jni.check(e)?;
  Ok(jni.string_of(e, text.object()))
}

// The URI extra `name` of the intent `i` as text, such as the
// "android.intent.extra.STREAM" of a file that another app shares, or ""
// when it has no such extra.
pub function extra_uri(ctx: android.App, i: Intent, name: string): string {
  text_of(ctx, i, (e: jni.Env, c: bindings.IntentClass, x: bindings.Intent): Result[string, jni.JavaError] => uri_text(e, c, x, name))
}

function uri_text(e: jni.Env, c: bindings.IntentClass, x: bindings.Intent, name: string): Result[string, jni.JavaError] {
  shown_text(e, c.get_parcelable_extra(e, x, name)?.object())
}

// The whole-number extra `name` of the intent `i`, or `otherwise` when it
// has no whole number with that name.
pub function extra_int(ctx: android.App, i: Intent, name: string, otherwise: i32): i32 {
  let e = android.env(ctx);
  if !begin(e) {
    return otherwise;
  }
  defer end(e);
  let Ok(c) = bindings.intent_class(e) else {
    return otherwise;
  };
  defer c.release(e);
  match c.get_int_extra(e, unsafe { bindings.intent_from_raw(i.held.raw()) }, name, otherwise) {
    Ok(n) => n,
    Err(_) => otherwise,
  }
}

// Deletes the reference of the intent `i`. Do not use `i` after this call.
pub function release(ctx: android.App, i: Intent): () {
  jni.delete_global_ref(android.env(ctx), i.held);
}

// A file descriptor that reads the content of the URI `uri`, such as
// "content://downloads/1", or None when the app cannot read it. The app
// owns the descriptor and closes it.
pub function open(ctx: android.App, uri: string): Option[i32] {
  let e = android.env(ctx);
  if uri == "" || android.detached(ctx) || !begin(e) {
    return None;
  }
  defer end(e);
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  match descriptor(e, c, unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) }, uri) {
    Ok(fd) => if fd < 0 { None } else { Some(fd) },
    Err(_) => None,
  }
}

function descriptor(e: jni.Env, c: bindings.Classes, app: bindings.Context, uri: string): Result[i32, jni.JavaError] {
  let resolver = c.context.get_content_resolver(e, app)?;
  let parsed = c.uri.parse(e, uri)?;
  if resolver.is_null() || parsed.is_null() {
    return Ok(-1);
  }
  let file = c.content_resolver.open_file_descriptor(e, resolver, parsed, "r")?;
  if file.is_null() {
    return Ok(-1);
  }
  c.parcel_file_descriptor.detach_fd(e, file)
}

// The name and the MIME type of the content of the URI `uri`, such as
// ("notes.txt", "text/plain"). Each is "" when the provider of the
// content does not give it, or when the app cannot read the content.
pub function named(ctx: android.App, uri: string): (string, string) {
  let e = android.env(ctx);
  if uri == "" || android.detached(ctx) || !begin(e) {
    return ("", "");
  }
  defer end(e);
  let Ok(c) = bindings.classes(e) else {
    return ("", "");
  };
  defer c.release(e);
  let app = unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) };
  (text_or_none(e, display_name(e, c, app, uri)), text_or_none(e, content_type(e, c, app, uri)))
}

// The text of `got`, or "" for an error. No exception stays.
function text_or_none(e: jni.Env, got: Result[string, jni.JavaError]): string {
  match got {
    Ok(text) => text,
    Err(_) => "",
  }
}

function content_type(e: jni.Env, c: bindings.Classes, app: bindings.Context, uri: string): Result[string, jni.JavaError] {
  let resolver = c.context.get_content_resolver(e, app)?;
  let parsed = c.uri.parse(e, uri)?;
  if resolver.is_null() || parsed.is_null() {
    return Ok("");
  }
  c.content_resolver.get_type(e, resolver, parsed)
}

// The column of `OpenableColumns` with the name of a file.
const DISPLAY_NAME: string = "_display_name";

function display_name(e: jni.Env, c: bindings.Classes, app: bindings.Context, uri: string): Result[string, jni.JavaError] {
  let resolver = c.context.get_content_resolver(e, app)?;
  let parsed = c.uri.parse(e, uri)?;
  if resolver.is_null() || parsed.is_null() {
    return Ok("");
  }
  let none = unsafe { jni.object_from_raw(0) };
  let rows = c.content_resolver.query(e, resolver, parsed, none, "", none, "")?;
  if rows.is_null() {
    return Ok("");
  }
  let name = first_name(e, c.cursor, rows);
  let closed = c.cursor.close(e, rows);
  name
}

function first_name(e: jni.Env, c: bindings.CursorClass, rows: bindings.Cursor): Result[string, jni.JavaError] {
  if !c.move_to_first(e, rows)? {
    return Ok("");
  }
  let column = c.get_column_index(e, rows, DISPLAY_NAME)?;
  if column < 0 {
    return Ok("");
  }
  c.get_string(e, rows, column)
}

// Asks Android to show the link `uri`, such as "https://example.com/a", in
// a browser or in an app that takes such links. It is false when no app
// takes the link.
pub function browse(ctx: android.App, uri: string): bool {
  let e = android.env(ctx);
  if uri == "" || android.detached(ctx) || !begin(e) {
    return false;
  }
  defer end(e);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  sent(e, c, unsafe { bindings.activity_from_raw(android.activity_object(ctx).raw()) }, uri).unwrap_or(false)
}

function sent(e: jni.Env, c: bindings.Classes, activity: bindings.Activity, uri: string): Result[bool, jni.JavaError] {
  let parsed = c.uri.parse(e, uri)?;
  if parsed.is_null() {
    return Ok(false);
  }
  let intent = c.intent.new(e, "android.intent.action.VIEW", parsed)?;
  let browsable = c.intent.add_category(e, intent, "android.intent.category.BROWSABLE")?;
  c.activity.start_activity(e, activity, intent)?;
  Ok(true)
}

// A value with a name that an intent carries to the activity that it
// starts: a text, a whole number of 32 bits or of 64 bits, or a boolean.
pub enum Extra { Text(string, string), Whole(string, i32), Long(string, i64), Flag(string, bool) }

// Asks Android to start the activity of a different app that takes the
// action `action`, such as "android.intent.action.DIAL". `uri` is the data
// of the intent, such as "tel:5550100", or "" for no data. The intent
// carries each value of `extras`. It is false when no app takes the
// intent, and when Android does not let the app start it.
pub function start(ctx: android.App, action: string, uri: string, extras: [Extra]): bool {
  let e = android.env(ctx);
  if action == "" || android.detached(ctx) || !begin(e) {
    return false;
  }
  defer end(e);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  asked(e, c, unsafe { bindings.activity_from_raw(android.activity_object(ctx).raw()) }, action, uri, extras).unwrap_or(false)
}

function asked(e: jni.Env, c: bindings.Classes, activity: bindings.Activity, action: string, uri: string, extras: [Extra]): Result[bool, jni.JavaError] {
  let parsed = unsafe { bindings.uri_from_raw(0 as usize) };
  if uri != "" {
    parsed = c.uri.parse(e, uri)?;
    if parsed.is_null() {
      return Ok(false);
    }
  }
  let intent = c.intent.new(e, action, parsed)?;
  for extra in extras {
    let filled = match extra {
      Text(name, value) => c.intent.put_extra_string_string(e, intent, name, value)?,
      Whole(name, value) => c.intent.put_extra_string_int(e, intent, name, value)?,
      Long(name, value) => c.intent.put_extra_string_long(e, intent, name, value)?,
      Flag(name, value) => c.intent.put_extra_string_boolean(e, intent, name, value)?,
    };
  }
  c.activity.start_activity(e, activity, intent)?;
  Ok(true)
}

// Asks Android to show the sheet for the share of the text `text`, so the
// person can choose the app that takes it. It is false for an empty text,
// and when Android cannot show the sheet.
pub function share(ctx: android.App, text: string): bool {
  let e = android.env(ctx);
  if text == "" || android.detached(ctx) || !begin(e) {
    return false;
  }
  defer end(e);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  offered(e, c, unsafe { bindings.activity_from_raw(android.activity_object(ctx).raw()) }, text).unwrap_or(false)
}

function offered(e: jni.Env, c: bindings.Classes, activity: bindings.Activity, text: string): Result[bool, jni.JavaError] {
  let intent = c.intent.new(e, "android.intent.action.SEND", unsafe { bindings.uri_from_raw(0 as usize) })?;
  let typed = c.intent.set_type(e, intent, "text/plain")?;
  let filled = c.intent.put_extra_string_string(e, intent, "android.intent.extra.TEXT", text)?;
  // A null title gives the title of the system.
  let sheet = c.intent.create_chooser(e, intent, unsafe { jni.object_from_raw(0 as usize) })?;
  if sheet.is_null() {
    return Ok(false);
  }
  c.activity.start_activity(e, activity, sheet)?;
  Ok(true)
}
```
