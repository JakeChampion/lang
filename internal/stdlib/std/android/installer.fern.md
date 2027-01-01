# Installation of an app

This module installs an app from its APK files, for an app of `std/android`. An app store, a file manager and an app that builds apps use it.

## Model

The app declares a @jni class that extends `android.content.BroadcastReceiver`. Its `onReceive` calls `received`. `install` registers one object of that class for the process, on a thread of its own. Then it sends the folder of the APKs to that object.

The object copies each APK of the folder to one session of the `PackageInstaller` of Android. A session takes the base APK and the split APKs of one app. The copy of a large app takes time, so it does not run on the loop thread.

Android asks the person, and sends the result to the same object. The loop of the app gets the result as a `Posted` event, and `event` decodes it. `package` then gives the package name of the app, and `open` starts it.

## Contracts

- Call `install`, `package` and `open` on the loop thread. Call `received` in the callback.
- The app needs the permission `REQUEST_INSTALL_PACKAGES`. The first time, Android sends the person to the setting that lets this app install apps.
- `open` needs the query `android.intent.action.MAIN` in the manifest (`queries` in `fern.toml`, or `-apk-query`). Without it, Android 11 and later do not show the new app to this app, and `open` is false.
- The folder has the APKs of one app, and no other APK. Do not change the folder before the result comes.
- An update needs the key that signed the app on the phone. The result is `Conflict` for a different key.
- The module needs API level 26.

Another app cannot use the object. Each action of the object ends with a random token that only this process knows. Android 13 and later also do not export the object.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<the result>>

<<the receiver>>

<<the request>>

<<the session>>

<<the callback>>

<<the installed app>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module installs an app from its APK files.
import "core/cmp";
import "std/android";
import "std/android/installer/bindings";
import "std/filesystem";
import "std/hex";
import "std/jni";
import "std/log";
import "std/rand";
import "std/string";
```

### `the result`

The kind 110 of a `Posted` event belongs to this module.

```fern
<<the result>>=
// The result of an installation. `NoSession` is an end before Android had
// the files, and `Stopped` is a person who said no.
@derive(cmp.Eq)
pub enum Outcome { Installed, Blocked, Stopped, Invalid, Conflict, NoSpace, Incompatible, NoSession, Failed }

const DONE: i32 = 110;

// The argument of the event for `NoSession`. Android has no such status.
const NO_SESSION: i32 = 100;

// The result that the event `e` of the loop tells, or None for each other
// event.
pub function event(e: android.Event): Option[Outcome] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if kind != DONE {
    return None;
  }
  Some(match arg as i32 {
    bindings.PACKAGE_INSTALLER_STATUS_SUCCESS => Installed,
    bindings.PACKAGE_INSTALLER_STATUS_FAILURE_BLOCKED => Blocked,
    bindings.PACKAGE_INSTALLER_STATUS_FAILURE_ABORTED => Stopped,
    bindings.PACKAGE_INSTALLER_STATUS_FAILURE_INVALID => Invalid,
    bindings.PACKAGE_INSTALLER_STATUS_FAILURE_CONFLICT => Conflict,
    bindings.PACKAGE_INSTALLER_STATUS_FAILURE_STORAGE => NoSpace,
    bindings.PACKAGE_INSTALLER_STATUS_FAILURE_INCOMPATIBLE => Incompatible,
    NO_SESSION => NoSession,
    _ => Failed,
  })
}

// What an app can tell the person.
pub function (o: Outcome) text(): string {
  match o {
    Installed => "The app is installed.",
    Blocked => "The phone does not let this app install apps.",
    Stopped => "The installation stopped.",
    Invalid => "The app has an APK that is not correct.",
    Conflict => "The phone has this app from a different source. Remove that app first.",
    NoSpace => "The phone does not have sufficient space for the app.",
    Incompatible => "This phone cannot run the app.",
    NoSession | Failed => "Android did not install the app.",
  }
}
```

### `the receiver`

The module has no variable of its own, so the system properties of the process keep the token and the last package.

```fern
<<the receiver>>=
const TOKEN: string = "dev.fern.android.installer.token";

const PACKAGE: string = "dev.fern.android.installer.package";

const COMMIT: string = "dev.fern.android.installer.COMMIT.";

const STATUS: string = "dev.fern.android.installer.STATUS.";

const FOLDER: string = "folder";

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
      log.warn("installer: " + why.message());
      return None;
    }
  }
}

// The token of the receiver of this process. The first call registers the
// receiver, an object of the class `class`.
function receiver(e: jni.Env, c: bindings.Classes, context: bindings.Context, class: string): Result[string, jni.JavaError] {
  let known = c.system.get_property(e, TOKEN)?;
  if known != "" {
    return Ok(known);
  }
  let token = hex.encode(rand.bytes(16));
  // The loop runs on a native thread, which does not see the classes of
  // the app without its class loader.
  let loaded = c.class_loader.load_class(e, c.context.get_class_loader(e, context)?, class)?;
  let object = c.class.new_instance(e, loaded)?;
  let filter = c.intent_filter.new(e, COMMIT + token)?;
  c.intent_filter.add_action(e, filter, STATUS + token)?;
  let thread = c.handler_thread.new(e, "fern-install")?;
  c.thread.start(e, thread.as_thread())?;
  let handler = c.handler.new(e, c.handler_thread.get_looper(e, thread)?)?;
  // No permission for the sender, and 4 is RECEIVER_NOT_EXPORTED.
  let sig = "(Landroid/content/BroadcastReceiver;Landroid/content/IntentFilter;Ljava/lang/String;Landroid/os/Handler;I)Landroid/content/Intent;";
  let _ = jni.call_object(e, context.object(), "registerReceiver", sig, [jni.Ref(object), jni.Ref(filter.object()), jni.Ref(jni.null()), jni.Ref(handler.object()), jni.Int(4)]);
  jni.check(e)?;
  let _ = c.system.set_property(e, TOKEN, token)?;
  Ok(token)
}

// An intent with `action` that only this app gets.
function own_intent(e: jni.Env, c: bindings.Classes, context: bindings.Context, action: string): Result[bindings.Intent, jni.JavaError] {
  let intent = c.intent.new(e, action)?;
  let _ = c.intent.set_package(e, intent, c.context.get_package_name(e, context)?)?;
  Ok(intent)
}
```

### `the request`

```fern
<<the request>>=
// The application, which lives longer than an activity.
function application(e: jni.Env, c: bindings.Classes, ctx: android.App): Result[bindings.Context, jni.JavaError] {
  c.context.get_application_context(e, unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) })
}

// Installs the app whose APKs are the files of `folder` with the name end
// .apk. `class` is the Java name of the @jni class of the app. It is false
// when the installation did not start, and no event comes then.
pub function install(ctx: android.App, class: string, folder: string): bool {
  let e = android.env(ctx);
  within(e, 32, (c: bindings.Classes): Result[bool, jni.JavaError] => {
    let context = application(e, c, ctx)?;
    let token = receiver(e, c, context, class)?;
    let intent = own_intent(e, c, context, COMMIT + token)?;
    let _ = c.intent.put_extra(e, intent, FOLDER, folder)?;
    c.context.send_broadcast(e, context, intent)?;
    Ok(true)
  }).is_some()
}
```

### `the session`

```fern
<<the session>>=
// The bytes that one call gives to the session.
const PART: i32 = 262144;

// Copies the file `from` to `out`. It is false when the file has no more
// bytes too early, or when the app cannot read it.
function copied(e: jni.Env, c: bindings.Classes, from: Reader, size: i64, out: bindings.OutputStream): Result[bool, jni.JavaError] {
  let chunk = jni.new_byte_array(e, PART);
  jni.check(e)?;
  let left = size;
  while left > 0i64 {
    let Ok(bytes) = from.read_chunk_bytes(PART) else {
      return Ok(false);
    };
    if bytes.len() == 0 {
      return Ok(false);
    }
    jni.set_byte_array_region(e, chunk.object(), 0, bytes);
    jni.check(e)?;
    c.output_stream.write(e, out, chunk.object(), 0, bytes.len())?;
    left -= bytes.len() as i64;
  }
  Ok(true)
}

// Gives the file `path` to the session as the part `name`.
function part(e: jni.Env, c: bindings.Classes, session: bindings.PackageInstaller_Session, path: string, name: string): Result[bool, jni.JavaError] {
  let Ok(info) = filesystem.metadata(path) else {
    return Ok(false);
  };
  let Ok(from) = filesystem.reader(path) else {
    return Ok(false);
  };
  defer { let _ = from.close(); }
  let out = c.package_installer_session.open_write(e, session, name, 0i64, info.size)?;
  let whole = copied(e, c, from, info.size, out);
  if whole.is_ok() {
    c.package_installer_session.fsync(e, session, out)?;
  }
  c.output_stream.close(e, out)?;
  whole
}

// Gives each APK of `folder` to the session.
function parts(e: jni.Env, c: bindings.Classes, session: bindings.PackageInstaller_Session, folder: string): Result[bool, jni.JavaError] {
  let n = 0;
  for name in filesystem.entries(folder).unwrap_or([]) {
    if !name.ends_with(".apk") {
      continue;
    }
    if !part(e, c, session, folder + "/" + name, name)? {
      return Ok(false);
    }
    n += 1;
  }
  Ok(n > 0)
}

// Asks Android to install the session `id`. Its result comes to the
// receiver.
function commit(e: jni.Env, c: bindings.Classes, context: bindings.Context, session: bindings.PackageInstaller_Session, id: i32, token: string): Result[(), jni.JavaError] {
  let intent = own_intent(e, c, context, STATUS + token)?;
  // Android writes the result in the intent, so the intent is mutable.
  let flags = bindings.PENDING_INTENT_FLAG_MUTABLE | bindings.PENDING_INTENT_FLAG_UPDATE_CURRENT;
  let pending = c.pending_intent.get_broadcast(e, context, id, intent, flags)?;
  c.package_installer_session.commit(e, session, c.pending_intent.get_intent_sender(e, pending)?)
}

// Makes the session for the APKs of `folder`, and asks Android to install
// it. It is false when a file is not complete.
function start(e: jni.Env, c: bindings.Classes, context: bindings.Context, folder: string, token: string): Result[bool, jni.JavaError] {
  let installer = c.package_manager.get_package_installer(e, c.context.get_package_manager(e, context)?)?;
  let params = c.package_installer_session_params.new(e, bindings.PACKAGE_INSTALLER_SESSION_PARAMS_MODE_FULL_INSTALL)?;
  let id = c.package_installer.create_session(e, installer, params)?;
  let session = c.package_installer.open_session(e, installer, id)?;
  let given = parts(e, c, session, folder);
  if given.unwrap_or(false) {
    commit(e, c, context, session, id, token)?;
  } else {
    c.package_installer_session.abandon(e, session)?;
  }
  c.package_installer_session.close(e, session)?;
  given
}
```

### `the callback`

```fern
<<the callback>>=
// Starts the screen of Android that asks the person, which `result` has.
function ask(e: jni.Env, c: bindings.Classes, context: bindings.Context, result: bindings.Intent): Result[bool, jni.JavaError] {
  let screen = c.intent.get_parcelable_extra(e, result, bindings.INTENT_EXTRA_INTENT)?;
  if screen.is_null() {
    return Ok(false);
  }
  let intent = unsafe { bindings.intent_from_raw(screen.raw()) };
  let _ = c.intent.add_flags(e, intent, bindings.INTENT_FLAG_ACTIVITY_NEW_TASK)?;
  c.context.start_activity(e, context, intent)?;
  Ok(true)
}

// Does what `intent` asks. The result is the argument of the event for the
// loop, or None when the end of the installation comes later.
function answer(e: jni.Env, c: bindings.Classes, context: bindings.Context, intent: bindings.Intent): Result[Option[i32], jni.JavaError] {
  let token = c.system.get_property(e, TOKEN)?;
  let action = c.intent.get_action(e, intent)?;
  if token == "" || !action.ends_with("." + token) {
    return Ok(None);
  }
  if action == COMMIT + token {
    let started = start(e, c, context, c.intent.get_string_extra(e, intent, FOLDER)?, token)?;
    return Ok(if started { None } else { Some(NO_SESSION) });
  }
  let status = c.intent.get_int_extra(e, intent, bindings.PACKAGE_INSTALLER_EXTRA_STATUS, NO_SESSION)?;
  if status == bindings.PACKAGE_INSTALLER_STATUS_PENDING_USER_ACTION {
    return Ok(if ask(e, c, context, intent)? { None } else { Some(NO_SESSION) });
  }
  let _ = c.system.set_property(e, PACKAGE, c.intent.get_string_extra(e, intent, bindings.PACKAGE_INSTALLER_EXTRA_PACKAGE_NAME)?)?;
  Ok(Some(status))
}

// The onReceive of the receiver, on its thread.
pub function received(e: jni.Env, context: jni.Object, intent: jni.Object): () {
  if intent.is_null() {
    return;
  }
  let told = within(e, 64, (c: bindings.Classes): Result[Option[i32], jni.JavaError] => answer(e, c, unsafe { bindings.context_from_raw(context.raw()) }, unsafe { bindings.intent_from_raw(intent.raw()) }));
  if let Some(status) = told.unwrap_or(Some(NO_SESSION)) {
    let _ = android.tell(e, DONE, status.max(0) as usize);
  }
}
```

### `the installed app`

```fern
<<the installed app>>=
// The package name of the app of the last result, or "" before it.
pub function package(ctx: android.App): string {
  let e = android.env(ctx);
  within(e, 8, (c: bindings.Classes): Result[string, jni.JavaError] => c.system.get_property(e, PACKAGE)).unwrap_or("")
}

// Starts the app `name`. It is false when the phone has no such app with a
// screen, or when the manifest has no query that shows the app.
pub function open(ctx: android.App, name: string): bool {
  let e = android.env(ctx);
  within(e, 16, (c: bindings.Classes): Result[bool, jni.JavaError] => {
    let context = application(e, c, ctx)?;
    let intent = c.package_manager.get_launch_intent_for_package(e, c.context.get_package_manager(e, context)?, name)?;
    if intent.is_null() {
      return Ok(false);
    }
    let _ = c.intent.add_flags(e, intent, bindings.INTENT_FLAG_ACTIVITY_NEW_TASK)?;
    c.context.start_activity(e, context, intent)?;
    Ok(true)
  }).unwrap_or(false)
}
```
