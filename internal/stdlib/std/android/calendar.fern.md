# Android calendar

This module reads the events of the calendars of the person, for an app of `std/android`.

## Model

Android keeps the calendars in a content provider. The provider has a table of instances. An event that repeats has one instance for each time that it occurs.

`events` gives each instance that occurs between two times: its title, its place, its start and its end. It gives only the calendars that the person shows in the calendar app. It reads no guest, no note and no other part of an event.

To add an event, start the calendar app with `intents.start` and the action `android.intent.action.INSERT`. The person saves the event there, so the app needs no permission.

## Contracts

The app must declare the permission `READ_CALENDAR` in its manifest, and the person must give it. `allowed` tells if the app has the permission. `ask` shows the dialog of the permission, and it needs an activity.

Call each function on the loop thread. `events` works while the loop has no activity, because the Context of the application also gives the calendar.

The times are in milliseconds after 1970-01-01T00:00:00Z. An event of whole days starts and ends at midnight of UTC, and not at midnight of the time zone of the phone. Thus read its dates in UTC. The result can have an event of whole days that is one day outside the range. The caller must compare its dates.

`events` gives `None` when the app does not have the permission, and when Android refuses the call. It gives at most `MOST` events, with the earliest first. The provider is a different process, so a call can take some milliseconds. Do not call `events` for each frame.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads the events of the calendars of the person.
import "std/android";
import "std/android/calendar/bindings";
import "std/i64";
import "std/jni";
import "std/result";
```

### `events`

`content://com.android.calendar/instances/when` is `CalendarContract.Instances.CONTENT_URI`. The provider reads the range from the two last parts of the path. The columns are `TITLE`, `EVENT_LOCATION`, `BEGIN`, `END` and `ALL_DAY`, and `visible` is `Calendars.VISIBLE`. The generated wrapper of `getString` deletes the local reference of each text. Thus the number of rows does not change the size of the local frame.

```fern
<<events>>=
// The permission that `events` must have.
pub const PERMISSION: string = "android.permission.READ_CALENDAR";

// The most events that `events` gives.
pub const MOST: i32 = 200;

const INSTANCES: string = "content://com.android.calendar/instances/when/";

const COLUMNS: string[] = ["title", "eventLocation", "begin", "end", "allDay"];

// One event: its title or "", its place or "", and its start and its end
// in milliseconds after 1970-01-01T00:00:00Z. An event of whole days
// starts and ends at midnight of UTC.
pub struct Event { title: string, place: string, begin: i64, end: i64, all_day: boolean }

// The app can read the calendar.
pub function allowed(ctx: usize): boolean {
  return android.has_permission(ctx, PERMISSION);
}

// Shows the dialog of the permission. The answer comes with the next
// Resume.
pub function ask(ctx: usize): void {
  if (!android.detached(ctx)) {
    android.request_permissions(ctx, [PERMISSION]);
  }
}

function rows(e: jni.Env, c: bindings.Classes, cursor: bindings.Cursor): Result[Event[], jni.JavaError] {
  let out: Event[] = [];
  while (out.len() < MOST && c.cursor.move_to_next(e, cursor)?) {
    out = out.append(Event { title: c.cursor.get_string(e, cursor, 0)?, place: c.cursor.get_string(e, cursor, 1)?, begin: c.cursor.get_long(e, cursor, 2)?, end: c.cursor.get_long(e, cursor, 3)?, all_day: c.cursor.get_long(e, cursor, 4)? != 0i64 });
  }
  return Ok(out);
}

function read(e: jni.Env, c: bindings.Classes, ctx: usize, from: i64, to: i64): Result[Option[Event[]], jni.JavaError] {
  let resolver = c.context.get_content_resolver(e, bindings.Context { ref: android.activity_object(ctx) })?;
  if (resolver.is_null()) {
    return Ok(None);
  }
  let base = c.uri.parse(e, INSTANCES + from.to_string() + "/" + to.to_string())?;
  let columns = jni.Object { ref: jni.string_array(e, COLUMNS).ref };
  jni.check(e)?;
  let cursor = c.content_resolver.query(e, resolver, base, columns, Some("visible=1"), jni.Object { ref: 0 as usize }, Some("begin ASC"))?;
  if (cursor.is_null()) {
    return Ok(None);
  }
  let found = rows(e, c, cursor);
  c.cursor.close(e, cursor)?;
  return Ok(Some(found?));
}

// The events that occur between the times `from` and `to`.
pub function events(ctx: usize, from: i64, to: i64): Option[Event[]] {
  if (!allowed(ctx)) {
    return None;
  }
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return None;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  return read(e, c, ctx, from, to).unwrap_or(None);
}
```
