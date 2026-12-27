# Android Host Card Emulation

This module gives the commands of an NFC reader to the loop of an app of `std/android`. The loop answers each command, and so the phone is a card for the reader.

## Model

The app declares a @jni class that extends `android.nfc.cardemulation.HostApduService`. `fern -apk` declares that service with the permission and the intent filter of a card, and with the application identifiers of `-apk-aid`. Each native method of the class calls the function of this module for it:

| Java method | Function |
|---|---|
| `byte[] processCommandApdu(byte[], android.os.Bundle)` | `command` |
| `void onDeactivated(int)` | `deactivated` |
| `void onDestroy()` | `destroyed` |

Android binds the service when a reader selects an application identifier of the app. No activity of the app has to run. So `command` starts the loop of the app with no activity, or holds the live loop. `destroyed` lets the loop go, and then it calls the `onDestroy` of the service.

`command` gives the Java null to Android, which then waits for the answer. `event` gives the event of this module in an event of the loop. `Command` carries the `Card` and the bytes of the command. The first command is the selection of the application identifier. The loop answers with `respond`, which gives the bytes of the response to the reader.

`Deactivated` tells that the reader is done with the card. Its `Reason` is `LinkLoss` when the phone left the field of the reader. It is `Deselected` when the reader selected an application of a different service.

A reader waits for a short time only. An answer that comes after about one second is usually too late.

## Contracts

`command`, `deactivated` and `destroyed` run on the main thread, in the native methods of the app. Call each other function on the loop thread.

Each `Command` event holds a global reference to the service. Call `respond` or `release` one time for each `Command` event, and do not use the `Card` after that.

A command of a service after its `onDestroy` sends no event.

The kinds 82 and 83 of `Posted` events belong to this module.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<the service>>

<<the loop>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module gives the commands of an NFC reader to the loop of the app,
// and gives the responses of the loop to the reader.
import "std/android";
import "std/android/hce/bindings";
import "std/hex";
import "std/jni";
import "std/log";
import "std/number_parse";
```

### `events`

The text of a `Command` message has two parts with a space between them. The first part is the global reference to the service, as a decimal number. The second part is the bytes of the command, as hex digits. The argument of a `Deactivated` message is the reason that Android gives.

```fern
<<events>>=
const COMMAND: i32 = 82;

const DEACTIVATED: i32 = 83;

// The card that the reader talks to.
pub struct Card { held: jni.Global }

// `LinkLoss` tells that the phone left the field of the reader.
// `Deselected` tells that the reader selected an application of a different
// service.
pub enum Reason { LinkLoss, Deselected }

// `Command` has a command of the reader. `Deactivated` tells that the
// reader is done with the card.
pub enum Event { Command(Card, u8[]), Deactivated(Reason) }

function command_of(text: string): Option[Event] {
  let parts = text.split(" ");
  if (parts.len() != 2) {
    return None;
  }
  let Ok(held) = parts[0].parse[usize]() else {
    return None;
  };
  let Ok(bytes) = hex.decode(parts[1].to_owned()) else {
    return None;
  };
  return Some(Command(Card { held: jni.Global { ref: held } }, bytes));
}

// The event of this module in the event `e` of the loop, or None.
pub function event(e: android.Event): Option[Event] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if (kind == COMMAND) {
    return command_of(android.taken_text(arg));
  }
  if (kind == DEACTIVATED) {
    return Some(Deactivated(if (arg == 0 as usize) { LinkLoss } else { Deselected }));
  }
  return None;
}
```

### `the service`

A command can be the first call into a new process, so `command` starts the loop. A `Command` event that no loop takes deletes the reference that it made.

```fern
<<the service>>=
// Starts a local frame, or is false when an exception waits or the frame
// cannot start.
function begin(e: jni.Env): boolean {
  if (e.is_null()) {
    return false;
  }
  let pending = jni.exception_occurred(e);
  if (!pending.is_null()) {
    jni.delete_local_ref(e, pending);
    return false;
  }
  if (!jni.push_local_frame(e, 16)) {
    return false;
  }
  return true;
}

function end(e: jni.Env): void {
  jni.pop_local_frame(e, 0 as usize);
}

// The processCommandApdu of the service. `apdu` is the Java byte[] of the
// command, and `thread_main` is the entry of the loop of the app, as
// `launch.start` takes it. It is the Java null always: `respond` gives the
// response to the reader.
pub function command(e: jni.Env, service: usize, apdu: usize, thread_main: usize): usize {
  if (apdu == 0 as usize || android.service_ended(e, service)) {
    return 0 as usize;
  }
  android.start_alone(e, service, thread_main, android.HOLDER_CARD);
  let bytes = jni.byte_array_region(e, apdu, 0, jni.get_array_length(e, apdu));
  if (jni.check(e).is_err()) {
    return 0 as usize;
  }
  let held = jni.new_global_ref(e, service);
  if (!android.tell_text(e, COMMAND, (held.ref as u64).to_string() + " " + hex.encode(bytes))) {
    jni.delete_global_ref(e, held);
  }
  return 0 as usize;
}

// The onDeactivated of the service.
pub function deactivated(e: jni.Env, reason: i32): void {
  let sent = android.tell(e, DEACTIVATED, reason as usize);
}

// The onDestroy of the service: it lets the loop go, and calls the
// onDestroy of HostApduService.
pub function destroyed(e: jni.Env, service: usize): void {
  android.end_service(e, service);
  android.hold_loop(e, android.HOLDER_CARD, false);
  let class = jni.find_class(e, "android/nfc/cardemulation/HostApduService");
  if (jni.check(e).is_err()) {
    return;
  }
  let done: usize = jni.call_nonvirtual_void_method_a(e, service, class.borrow(), jni.get_method_id(e, class.borrow(), "onDestroy", "()V"), 0 as usize);
  let checked = jni.check(e).is_ok();
  let dropped: usize = jni.delete_local_class(e, class);
}
```

### `the loop`

```fern
<<the loop>>=
function sent(e: jni.Env, c: Card, response: [u8]): Result[void, jni.JavaError] {
  let class = bindings.host_apdu_service_class(e)?;
  defer class.release(e);
  let array = jni.new_byte_array(e, response.len());
  jni.check(e)?;
  jni.set_byte_array_region(e, array.ref, 0, response);
  jni.check(e)?;
  return class.send_response_apdu(e, bindings.HostApduService { ref: c.held.ref }, jni.Object { ref: array.ref });
}

// Gives the bytes `response` to the reader as the response to the command
// of `c`, and deletes the reference of `c`. It is false when Android did
// not get the response. Do not use `c` after this call.
pub function respond(ctx: usize, c: Card, response: [u8]): boolean {
  let e = android.env(ctx);
  defer release(ctx, c);
  if (!begin(e)) {
    return false;
  }
  defer end(e);
  if let Err(err) = sent(e, c, response) {
    log.warn("hce: no response: " + err.message());
    return false;
  }
  return true;
}

// Deletes the reference of `c` with no response to its command. Do not use
// `c` after this call.
pub function release(ctx: usize, c: Card): void {
  jni.delete_global_ref(android.env(ctx), c.held);
}
```
