# Android audio that becomes noisy

This module tells a NativeActivity app of `std/android` when the sound is about to come from the speaker of the phone. For example, the person pulls out the headphones.

## Model

Android sends the broadcast `AUDIO_BECOMING_NOISY` when the sound goes from headphones or a Bluetooth device to the speaker of the phone. A music player stops then, so the sound does not come from the speaker. The app declares a @jni class that extends `android.content.BroadcastReceiver`, with a native `onReceive` that calls `received`.

`start` registers one receiver of that class on the application context of the app. The receiver stays registered after the Destroy of an activity, so an app whose loop lives on with no window gets the broadcast too. `received` sends the broadcast to the live loop of the app with `android.tell`. The loop gives it to the app as a `Posted` event. `event` tells if an event is that broadcast.

## Contracts

Call `start` and `stop` on the loop thread. Call `stop` before the loop ends.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<the receiver>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module tells when the sound of the phone becomes noisy.
import "std/android";
import "std/android/noisy/bindings";
import "std/jni";
```

### `events`

The receiver runs on the main thread of the app. It sends a `Posted` event of kind 34.

```fern
<<events>>=
const NOISY: i32 = 34;

// Whether the event `e` of the loop tells that the sound becomes noisy.
pub function event(e: android.Event): bool {
  let android.Posted(kind, _) = e else {
    return false;
  };
  kind == NOISY
}
```

### `the receiver`

```fern
<<the receiver>>=
// The global references of the application context and the receiver.
pub struct Noisy { context: jni.Global, receiver: jni.Global }

const ACTION: string = "android.media.AUDIO_BECOMING_NOISY";

// The app's receiver has a public no-argument constructor. Load it through
// the app's class loader because the loop runs on a native thread.
function new_receiver(e: jni.Env, c: bindings.Classes, activity: bindings.Context, name: string): Result[bindings.BroadcastReceiver, jni.JavaError] {
  let loader = c.context.get_class_loader(e, activity)?;
  let class = c.class_loader.load_class(e, loader, name)?;
  let instance = c.class.new_instance(e, class)?;
  Ok(unsafe { bindings.broadcast_receiver_from_raw(instance.raw()) })
}

// Registers one receiver of the app's @jni class. A successful registration
// may return a null sticky intent.
pub function start(ctx: android.App, class: string): Option[Noisy] {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return None;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  let activity = unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) };
  let Ok(context) = c.context.get_application_context(e, activity) else {
    return None;
  };
  if context.is_null() {
    return None;
  }
  let Ok(receiver) = new_receiver(e, c, activity, class) else {
    return None;
  };
  let Ok(filter) = c.intent_filter.new(e, ACTION) else {
    return None;
  };
  let app = jni.new_global_ref(e, context.object());
  if app.is_null() {
    let cleared = jni.exception_clear(e);
    return None;
  }
  let kept = jni.new_global_ref(e, receiver.object());
  if kept.is_null() {
    let cleared = jni.exception_clear(e);
    jni.delete_global_ref(e, app);
    return None;
  }
  let Ok(_) = c.context.register_receiver(e, context, receiver, filter) else {
    jni.delete_global_ref(e, kept);
    jni.delete_global_ref(e, app);
    return None;
  };
  Some(Noisy { context: app, receiver: kept })
}

// Unregisters the receiver and releases the references retained by start.
pub function stop(ctx: android.App, n: Noisy): () {
  let e = android.env(ctx);
  defer jni.delete_global_ref(e, n.context);
  defer jni.delete_global_ref(e, n.receiver);
  if !jni.push_local_frame(e, 32) {
    return;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.context_class(e) else {
    return;
  };
  defer c.release(e);
  let removed = c.unregister_receiver(e, unsafe { bindings.context_from_raw(n.context.raw()) }, unsafe { bindings.broadcast_receiver_from_raw(n.receiver.raw()) });
}

// The onReceive of the app's receiver: `env`, `receiver` and `intent` are
// its arguments. It runs on the main thread, and sends the broadcast to the
// loop thread.
pub function received(e: jni.Env, receiver: jni.Object, intent: jni.Object): () {
  let sent = android.tell(e, NOISY, 0 as usize);
}
```
