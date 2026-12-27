# Android contacts

This module reads the names of the contacts of the person, for an app of `std/android`.

## Model

Android keeps the contacts in a content provider. Each row of the provider has the name of one contact, as the contact app shows it.

`names` gives the name of each contact. It reads no phone number, no address and no other part of a contact.

## Contracts

The app must declare the permission `READ_CONTACTS` in its manifest, and the person must give it. `allowed` tells if the app has the permission. Use `android.request_permissions` with `PERMISSION` to ask for it.

Call each function on the loop thread. Each one works while the loop has no activity, because the Context of the application also gives the contacts.

`names` gives no name when the app does not have the permission, and when Android refuses the call. It gives at most `MOST` names. The provider is a different process, so a call can take some milliseconds. Do not call `names` for each frame.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<contacts>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads the names of the contacts of the person.
import "std/android";
import "std/android/contacts/bindings";
import "std/jni";
import "std/result";
```

### `contacts`

`content://com.android.contacts/contacts` is `ContactsContract.Contacts.CONTENT_URI`, and `display_name` is its column `DISPLAY_NAME`. The generated wrapper of `getString` deletes the local reference of each name. Thus the number of rows does not change the size of the local frame.

```fern
<<contacts>>=
// The permission that `names` must have.
pub const PERMISSION: string = "android.permission.READ_CONTACTS";

// The most names that `names` gives.
pub const MOST: i32 = 5000;

const CONTACTS: string = "content://com.android.contacts/contacts";

const NAME: string = "display_name";

// The app can read the contacts.
pub function allowed(ctx: usize): boolean {
  return android.has_permission(ctx, PERMISSION);
}

function rows(e: jni.Env, c: bindings.Classes, cursor: bindings.Cursor): Result[string[], jni.JavaError] {
  let out: string[] = [];
  while (out.len() < MOST && c.cursor.move_to_next(e, cursor)?) {
    let name = c.cursor.get_string(e, cursor, 0)?;
    if (name.len() > 0) {
      out = out.append(name);
    }
  }
  return Ok(out);
}

function read(e: jni.Env, c: bindings.Classes, ctx: usize): Result[string[], jni.JavaError] {
  let resolver = c.context.get_content_resolver(e, bindings.Context { ref: android.activity_object(ctx) })?;
  if (resolver.is_null()) {
    return Ok([]);
  }
  let base = c.uri.parse(e, CONTACTS)?;
  let columns = jni.Object { ref: jni.string_array(e, [NAME]).ref };
  jni.check(e)?;
  let cursor = c.content_resolver.query(e, resolver, base, columns, None, jni.Object { ref: 0 as usize }, None)?;
  if (cursor.is_null()) {
    return Ok([]);
  }
  let found = rows(e, c, cursor);
  c.cursor.close(e, cursor)?;
  return found;
}

// The name of each contact, in the order of the provider. A contact with
// no name is not there.
pub function names(ctx: usize): string[] {
  if (!allowed(ctx)) {
    return [];
  }
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return [];
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return [];
  };
  defer c.release(e);
  return read(e, c, ctx).unwrap_or([]);
}
```
