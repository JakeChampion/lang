# Android vibrator

This module runs the vibration motor of the phone, for an app of `std/android`.

## Model

`vibrate` runs the motor for a time in milliseconds, and `stop` ends the vibration. A new `vibrate` replaces the one that runs. Thus a game that holds the motor calls `vibrate` again before its time ends.

`std/android.tap` gives the short vibration of a key instead. The person can turn that one off for all apps, and it needs no permission.

## Contracts

The app needs the permission `VIBRATE`. Android gives it with no question to the person. Without it, `vibrate` gives `false`.

Call each function on the loop thread. Call `stop` at each Pause, because the motor does not stop with the app on each version of Android.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<the motor>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module runs the vibration motor of the phone.
import "std/android";
import "std/android/vibrator/bindings";
import "std/jni";
import "std/result";
```

### `the motor`

The system service `vibrator` is the `Vibrator` of the phone. `Vibrator.vibrate` with a time is in each version of Android. A time of 0 stops the motor here.

```fern
<<the motor>>=
function asked(e: jni.Env, ctx: android.App, ms: i64): Result[bool, jni.JavaError] {
  let c = bindings.classes(e)?;
  defer c.release(e);
  let context = unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) };
  let service = c.context.get_system_service(e, context, "vibrator")?;
  let motor = unsafe { bindings.vibrator_from_raw(service.raw()) };
  if motor.is_null() || !c.vibrator.has_vibrator(e, motor)? {
    return Ok(false);
  }
  if ms > 0i64 {
    c.vibrator.vibrate(e, motor, ms)?;
  } else {
    c.vibrator.cancel(e, motor)?;
  }
  Ok(true)
}

// Runs the motor for `ms` milliseconds. It gives `false` for a phone with no
// motor, and for an app without the permission.
pub function vibrate(ctx: android.App, ms: i32): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 16) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  asked(e, ctx, ms as i64).unwrap_or(false)
}

// Stops the motor.
pub function stop(ctx: android.App): () {
  let stopped = vibrate(ctx, 0);
}
```
