# Commands for the main thread and for a thread of work

This module sends commands from the loop thread to the main thread of an Android app, for a NativeActivity app of `std/android`. It can also send them to a thread of its own.

## Model

Some Java objects take each call on the thread of one `Looper`. A `SpeechRecognizer` takes each call on the main thread, and an ExoPlayer takes each call on the thread that made it. The loop thread of `std/android` is not the main thread, so it does not call such an object.

A `Handler` on the main `Looper` moves the calls. The loop thread sends a command to the `Handler` as an `android.os.Message`. The main thread runs the commands in their order.

The module that owns the Java object declares a @jni class that implements `android.os.Handler$Callback`. `new` makes a `Handler` that gives each message to one object of that class. The native `handleMessage` of the class runs on the main thread. It reads the command with `command`, and calls the Java object.

A command has a number `what`, one number `arg` and one object `obj`. The owner module decides what each `what` does.

The main thread sends each result to the loop thread with `android.tell`. The loop gives the result to the app as a `Posted` event.

Some Java calls wait for a device, such as an exchange with an NFC tag. Such a call must not stop the loop thread or the main thread. `on_thread` makes a `Handler` on the `Looper` of a new thread, and that thread runs the native `handleMessage`. `end_thread` ends the thread.

## Contracts

Call `new`, `send` and `close` on the loop thread, with the JNIEnv of that thread. Call `command` on the thread of the `Handler`, in the native `handleMessage`, with the JNIEnv of that call.

`send` does not wait for the main thread. A command can fail on the main thread with no answer to the loop thread.

A message holds its object until the main thread ran its command. Thus the caller of `send` can delete its own reference to the object after the call.

`close` deletes the reference of the loop thread. The commands that wait on the main thread still run after it.

Call `on_thread` and `end_thread` on the loop thread. `end_thread` is for a `Handler` of `on_thread` only. The commands that wait on the thread run before it ends.

The object that `command` gives is a local reference of the thread of the `Handler`.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<the handler>>

<<the handler thread>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module sends commands from the loop thread to the main thread, or
// to a thread of its own.
import "std/android/handler/bindings";
import "std/jni";
import "std/result";
```

### `the handler`

```fern
<<the handler>>=
// A global reference to a Handler on the main Looper, or 0.
pub struct Handler { held: jni.Global }

pub function (h: Handler) live(): boolean {
  return !h.held.is_null();
}

// A Handler on the main Looper that gives each message to `callback`, an
// object of a @jni class that implements android.os.Handler$Callback.
pub function new(e: jni.Env, callback: usize): Result[Handler, jni.JavaError] {
  let loopers = bindings.looper_class(e)?;
  defer loopers.release(e);
  let main = loopers.get_main_looper(e)?;
  defer jni.delete_local_ref(e, main.local());
  return kept(e, main, callback);
}

// Sends the command `what` with the number `arg` and the object `obj` to
// the thread of `h`. It is false when the command did not go.
pub function (h: Handler) send(e: jni.Env, what: i32, arg: i32, obj: usize): boolean {
  if (!h.live()) {
    return false;
  }
  let Ok(handlers) = bindings.handler_class(e) else {
    return false;
  };
  defer handlers.release(e);
  let Ok(messages) = bindings.message_class(e) else {
    return false;
  };
  defer messages.release(e);
  let Ok(msg) = handlers.obtain_message(e, bindings.Handler { ref: h.held.ref }, what, arg, 0, jni.Object { ref: obj }) else {
    return false;
  };
  defer jni.delete_local_ref(e, msg.local());
  return messages.send_to_target(e, msg).is_ok();
}

// Deletes the reference of the loop thread. Do not use `h` after this call.
pub function (h: Handler) close(e: jni.Env): void {
  if (h.live()) {
    jni.delete_global_ref(e, h.held);
  }
}

// A global reference to a new Handler on `looper` that gives each message
// to `callback`.
function kept(e: jni.Env, looper: bindings.Looper, callback: usize): Result[Handler, jni.JavaError] {
  let handlers = bindings.handler_class(e)?;
  defer handlers.release(e);
  let made = handlers.new(e, looper, jni.Object { ref: callback })?;
  defer jni.delete_local_ref(e, made.local());
  let held = jni.new_global_ref(e, made.ref);
  if (held.is_null()) {
    jni.check(e)?;
    return Err(jni.JavaError { text: "handler reference is null" });
  }
  return Ok(Handler { held: held });
}

// A Handler on the Looper of a new thread with the name `name`. It gives
// each message to `callback`, an object of a @jni class that implements
// android.os.Handler$Callback. The native handleMessage runs on the new
// thread, so it can wait for a device.
pub function on_thread(e: jni.Env, name: string, callback: usize): Result[Handler, jni.JavaError] {
  let threads = bindings.handler_thread_class(e)?;
  defer threads.release(e);
  let starters = bindings.thread_class(e)?;
  defer starters.release(e);
  let thread = threads.new(e, name)?;
  defer jni.delete_local_ref(e, thread.local());
  starters.start(e, thread.as_thread())?;
  let looper = threads.get_looper(e, thread)?;
  defer jni.delete_local_ref(e, looper.local());
  return kept(e, looper, callback);
}

function quit(e: jni.Env, h: Handler): Result[void, jni.JavaError] {
  let handlers = bindings.handler_class(e)?;
  defer handlers.release(e);
  let loopers = bindings.looper_class(e)?;
  defer loopers.release(e);
  let looper = handlers.get_looper(e, bindings.Handler { ref: h.held.ref })?;
  defer jni.delete_local_ref(e, looper.local());
  return loopers.quit_safely(e, looper);
}

// Ends the thread of `h`, a Handler of `on_thread`, after the commands
// that wait on it, and deletes the reference of the loop thread. Do not
// use `h` after this call.
pub function (h: Handler) end_thread(e: jni.Env): void {
  if (!h.live()) {
    return;
  }
  let ended = quit(e, h).is_ok();
  h.close(e);
}
```

### `the handler thread`

```fern
<<the handler thread>>=
// One command: its number, its argument and a local reference to its
// object, or null.
pub struct Command { what: i32, arg: i32, obj: jni.Local }

// The command of `msg`, the android.os.Message of a native handleMessage.
pub function command(e: jni.Env, msg: usize): Result[Command, jni.JavaError] {
  let messages = bindings.message_class(e)?;
  defer messages.release(e);
  let m = bindings.Message { ref: msg };
  let what = messages.what(e, m)?;
  let arg = messages.arg1(e, m)?;
  let obj = messages.obj(e, m)?;
  return Ok(Command { what: what, arg: arg, obj: obj.local() });
}
```
