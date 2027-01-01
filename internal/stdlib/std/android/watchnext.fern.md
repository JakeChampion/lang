# The rows of Android TV

This module puts the items of an app on the home screen of Android TV: on the Watch Next row, and on a channel row of the app.

## Model

The home screen of Android TV has a row of the items to watch next. An app adds its programs to the row through the content provider of `android.media.tv`, at `TvContract.WatchNextPrograms`. Each program is one row of that provider.

A channel is a row of the app on the home screen. `add_channel` adds one, with its name and the intent URI of its logo, and gives its ID. Android shows the first channel of an app with no question. The app keeps the ID, and `show_channel` gives the channel its programs in place of the programs before. A channel program goes in `TvContract.PreviewPrograms`, with the ID of its channel. `home_rows` is true on a device that has these rows.

`keep` adds a program that the person watched in part, or changes it.

A `Program` has the ID of the app for the item, its title and its kind. It also has the place in milliseconds where the person stopped, and its length. Last, it has the address of its poster, and the intent URI that opens the item in the app. The app finds its own program again by its ID, in the column `internal_provider_id`, so a second `keep` of one ID changes the program. `drop` takes the program of an ID away, for example when the person watched the item to its end. `app_link` gives the intent URI that opens the activity of the app with one string extra, such as the key of the item to play.

## Contracts

Call each function on the loop thread, with the context that `launch.start` gave the loop. The provider is on Android TV from API level 26. On a phone there is no such provider. Then `keep`, `drop` and `show_channel` change nothing, `keep` and `show_channel` give false, and `add_channel` gives -1. `show_channel` also gives false when the person removed the channel. Then add a new channel.

Declare `com.android.providers.tv.permission.WRITE_EPG_DATA` in the app manifest to publish rows. The provider keeps the programs of each app apart.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<programs>>

<<calls>>

<<channels>>

<<rows>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module puts items on the Watch Next row and on a channel row of
// Android TV.
import "core/cmp";
import "std/android";
import "std/android/watchnext/bindings";
import "std/clock";
import "std/jni";
import "std/number_parse";
import "std/result";
```

### `programs`

The kinds are the values of `TYPE_MOVIE`, `TYPE_TV_SERIES`, `TYPE_TV_SEASON`, `TYPE_TV_EPISODE`, `TYPE_TRACK`, `TYPE_ALBUM` and `TYPE_ARTIST` of `TvContract.PreviewPrograms`. `CONTINUE` is `WATCH_NEXT_TYPE_CONTINUE`, and `POSTER` is `ASPECT_RATIO_2_3`.

```fern
<<programs>>=
// What a program of the home screen is.
@derive(cmp.Eq)
pub enum Kind { Movie, Series, Season, Episode, Track, Album, Artist }

// The TYPE_ value of `TvContract.PreviewPrograms` for `k`.
function kind_code(k: Kind): i32 {
  match k {
    Movie => 0,
    Series => 1,
    Season => 2,
    Episode => 3,
    Track => 7,
    Album => 8,
    Artist => 9,
  }
}

const CONTINUE: i32 = 0;

const POSTER: i32 = 4;

const URI: string = "content://android.media.tv/watch_next_program";

const CHANNELS: string = "content://android.media.tv/channel";

const PREVIEWS: string = "content://android.media.tv/preview_program";

pub struct Program { id: string, title: string, kind: Kind, position_ms: i64, duration_ms: i64, poster: string, link: string }
```

### `calls`

```fern
<<calls>>=
// Adds the program, or changes the program with its ID. False when the
// phone has no Watch Next row.
pub function keep(ctx: android.App, p: Program): bool {
  if android.sdk_version(ctx) < 26 {
    return false;
  }
  let e = android.env(ctx);
  let Some(tv) = open(ctx, e, 64) else {
    return false;
  };
  defer close(e, tv);
  let Some(values) = new_values(e, tv) else {
    return false;
  };
  if !watch_values(e, tv, values, p).is_ok() {
    return false;
  }
  if !delete_watch_programs(e, tv, p.id) {
    return false;
  }
  insert(e, tv, URI, values).is_some()
}

function watch_values(e: jni.Env, tv: Tv, values: bindings.ContentValues, p: Program): Result[(), jni.JavaError] {
  program_text(e, tv, values, p)?;
  put_number(e, tv, values, "type", kind_code(p.kind) as i64)?;
  put_number(e, tv, values, "watch_next_type", CONTINUE as i64)?;
  put_number(e, tv, values, "last_playback_position_millis", p.position_ms)?;
  put_number(e, tv, values, "duration_millis", p.duration_ms)?;
  put_number(e, tv, values, "last_engagement_time_utc_millis", clock.now().unix_millis())?;
  Ok(())
}

function program_text(e: jni.Env, tv: Tv, values: bindings.ContentValues, p: Program): Result[(), jni.JavaError] {
  put_text(e, tv, values, "title", p.title)?;
  put_text(e, tv, values, "internal_provider_id", p.id)?;
  put_text(e, tv, values, "intent_uri", p.link)?;
  if p.poster.len() > 0 {
    put_text(e, tv, values, "poster_art_uri", p.poster)?;
  }
  Ok(())
}

// The intent URI that starts the NativeActivity of the app with the string
// extra `key` set to `value`. The extra must not hold ";".
pub function app_link(ctx: android.App, key: string, value: string): string {
  let e = android.env(ctx);
  let Some(tv) = open(ctx, e, 8) else {
    return "";
  };
  defer close(e, tv);
  let Ok(package) = tv.c.context.get_package_name(e, tv.app) else {
    return "";
  };
  "intent:#Intent;component=" + package + "/android.app.NativeActivity;S." + key + "=" + value + ";end"
}

// Takes the program with the ID `id` away.
pub function drop(ctx: android.App, id: string): () {
  if android.sdk_version(ctx) < 26 {
    return;
  }
  let e = android.env(ctx);
  let Some(tv) = open(ctx, e, 16) else {
    return;
  };
  defer close(e, tv);
  let _ = delete_watch_programs(e, tv, id);
}
```

### `channels`

The ID of a new row is the last segment of its URI. `requestChannelBrowsable` asks Android to show the channel. Android approves the first request of an app with no question.

```fern
<<channels>>=
// Adds a channel row of the app with the name `name`. A tap on its logo
// opens the intent URI `link`. The ID of the channel, or -1.
pub function add_channel(ctx: android.App, name: string, link: string): i64 {
  if !home_rows(ctx) {
    return -1i64;
  }
  let e = android.env(ctx);
  let Some(tv) = open(ctx, e, 32) else {
    return -1i64;
  };
  defer close(e, tv);
  let Some(values) = new_values(e, tv) else {
    return -1i64;
  };
  if !channel_values(e, tv, values, name, link).is_ok() {
    return -1i64;
  }
  let Some(row) = insert(e, tv, CHANNELS, values) else {
    return -1i64;
  };
  let Ok(segment) = tv.c.uri.get_last_path_segment(e, row) else {
    return -1i64;
  };
  let Ok(id) = segment.parse[i64]() else {
    return -1i64;
  };
  let asked = tv.c.tv_contract.request_channel_browsable(e, tv.app, id);
  id
}

function channel_values(e: jni.Env, tv: Tv, values: bindings.ContentValues, name: string, link: string): Result[(), jni.JavaError] {
  put_text(e, tv, values, "type", "TYPE_PREVIEW")?;
  put_text(e, tv, values, "display_name", name)?;
  put_text(e, tv, values, "app_link_intent_uri", link)
}

// Gives the channel `channel` the programs `programs`, in their order, in
// place of its programs before. False when a program does not go in, as
// when the person removed the channel.
pub function show_channel(ctx: android.App, channel: i64, programs: Program[]): bool {
  if !home_rows(ctx) {
    return false;
  }
  let e = android.env(ctx);
  let Some(tv) = open(ctx, e, 16) else {
    return false;
  };
  defer close(e, tv);
  if !delete_uri(e, tv, PREVIEWS + "?channel=" + channel.to_string()) {
    return false;
  }
  for p in programs {
    if !add_program(e, tv, channel, p) {
      return false;
    }
  }
  true
}

// Adds the program `p` to the channel `channel`, in a local frame of its
// own.
function add_program(e: jni.Env, tv: Tv, channel: i64, p: Program): bool {
  if !jni.push_local_frame(e, 32) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Some(values) = new_values(e, tv) else {
    return false;
  };
  if !preview_values(e, tv, values, channel, p).is_ok() {
    return false;
  }
  insert(e, tv, PREVIEWS, values).is_some()
}

function preview_values(e: jni.Env, tv: Tv, values: bindings.ContentValues, channel: i64, p: Program): Result[(), jni.JavaError] {
  put_number(e, tv, values, "channel_id", channel)?;
  put_number(e, tv, values, "type", kind_code(p.kind) as i64)?;
  program_text(e, tv, values, p)?;
  if p.poster.len() > 0 {
    put_number(e, tv, values, "poster_art_aspect_ratio", POSTER as i64)?;
  }
  if p.duration_ms > 0i64 {
    put_number(e, tv, values, "duration_millis", p.duration_ms)?;
  }
  Ok(())
}
```

### `rows`

A device has the rows of Android TV when it has the feature `android.software.leanback`, from API level 26.

Each call goes through the typed wrappers of `std/android/watchnext/bindings`, which `std/jni/bind` wrote from `bindings.spec`. `open` finds the classes, the context of the activity and its content resolver in a local frame, and `close` lets them go.

```fern
<<rows>>=
// True when the device has the rows of the home screen of Android TV.
pub function home_rows(ctx: android.App): bool {
  if android.sdk_version(ctx) < 26 {
    return false;
  }
  let e = android.env(ctx);
  let Some(tv) = open(ctx, e, 8) else {
    return false;
  };
  defer close(e, tv);
  let Ok(manager) = tv.c.context.get_package_manager(e, tv.app) else {
    return false;
  };
  let Ok(has) = tv.c.package_manager.has_system_feature(e, manager, "android.software.leanback") else {
    return false;
  };
  has
}

// The classes of the calls, the context of the activity, and its content
// resolver.
struct Tv { c: bindings.Classes, app: bindings.Context, resolver: bindings.ContentResolver }

// The classes and the resolver, in a new local frame of `refs` references.
// None when Java refuses one of them.
function open(ctx: android.App, e: jni.Env, refs: i32): Option[Tv] {
  if !jni.push_local_frame(e, refs) {
    return None;
  }
  let Ok(c) = bindings.classes(e) else {
    jni.pop_local_frame(e, jni.null());
    return None;
  };
  let app = unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) };
  let Ok(resolver) = c.context.get_content_resolver(e, app) else {
    c.release(e);
    jni.pop_local_frame(e, jni.null());
    return None;
  };
  Some(Tv { c: c, app: app, resolver: resolver })
}

function close(e: jni.Env, tv: Tv): () {
  tv.c.release(e);
  jni.pop_local_frame(e, jni.null());
}

// A new empty ContentValues.
function new_values(e: jni.Env, tv: Tv): Option[bindings.ContentValues] {
  let Ok(values) = tv.c.content_values.new(e) else {
    return None;
  };
  Some(values)
}

// Inserts `values` at the table of the URI `table`. The URI of the new row.
function insert(e: jni.Env, tv: Tv, table: string, values: bindings.ContentValues): Option[bindings.Uri] {
  let Ok(uri) = tv.c.uri.parse(e, table) else {
    return None;
  };
  let Ok(row) = tv.c.content_resolver.insert(e, tv.resolver, uri, values) else {
    return None;
  };
  if row.is_null() {
    return None;
  }
  Some(row)
}

// Apps can delete their rows by URI. The TV provider reserves SQL selections
// for callers with access to all EPG data.
function delete_uri(e: jni.Env, tv: Tv, address: string): bool {
  let Ok(uri) = tv.c.uri.parse(e, address) else {
    return false;
  };
  defer jni.delete_local_ref(e, uri.local());
  tv.c.content_resolver.delete(e, tv.resolver, uri, None, unsafe { jni.object_from_raw(0 as usize) }).is_ok()
}

// Match the app's own Watch Next rows by their internal ID, then delete
// their individual row URIs after the cursor has closed.
function delete_watch_programs(e: jni.Env, tv: Tv, id: string): bool {
  let Some(rows) = watch_rows(e, tv, id) else {
    return false;
  };
  for row in rows {
    if !delete_uri(e, tv, URI + "/" + row.to_string()) {
      return false;
    }
  }
  true
}

function watch_rows(e: jni.Env, tv: Tv, id: string): Option[i64[]] {
  let Ok(package) = tv.c.context.get_package_name(e, tv.app) else {
    return None;
  };
  let Ok(uri) = tv.c.uri.parse(e, URI) else {
    return None;
  };
  let columns = jni.string_array(e, ["_id", "internal_provider_id", "package_name"]);
  if columns.is_null() {
    let cleared = jni.exception_clear(e);
    return None;
  }
  let Ok(cursor) = tv.c.content_resolver.query(e, tv.resolver, uri, columns.object(), None, unsafe { jni.object_from_raw(0 as usize) }, None) else {
    return None;
  };
  if cursor.is_null() {
    return None;
  }
  defer tv.c.cursor.close(e, cursor);
  let rows: i64[] = [];
  while true {
    let Ok(more) = tv.c.cursor.move_to_next(e, cursor) else {
      return None;
    };
    if !more {
      break;
    }
    let Ok(key) = tv.c.cursor.get_string(e, cursor, 1) else {
      return None;
    };
    if key == id {
      let Ok(owner) = tv.c.cursor.get_string(e, cursor, 2) else {
        return None;
      };
      if owner == package {
        let Ok(row) = tv.c.cursor.get_long(e, cursor, 0) else {
          return None;
        };
        rows = rows.append(row);
      }
    }
  }
  Some(rows)
}

function put_text(e: jni.Env, tv: Tv, values: bindings.ContentValues, key: string, value: string): Result[(), jni.JavaError] {
  tv.c.content_values.put_string_string(e, values, key, value)
}

function put_number(e: jni.Env, tv: Tv, values: bindings.ContentValues, key: string, value: i64): Result[(), jni.JavaError] {
  let boxed = tv.c.long.value_of(e, value)?;
  tv.c.content_values.put_string_long(e, values, key, boxed)
}
```
