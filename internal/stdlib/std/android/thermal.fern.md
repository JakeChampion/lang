# Android thermal status

This module reads the thermal status of an Android device. An app that does heavy work reads it, and does less work before the system slows the device.

## Model

Android gives the heat of the device as one of seven levels, from `NONE` to `SHUTDOWN`. `status` reads the level through the `AThermal` functions of the NDK. It takes the context that `std/android` gives to the main function of an app. `name` gives a level as a word, for a log or for the screen.

The system slows the processor and the screen from the level `SEVERE`. An app can thus do less work at `MODERATE`.

## Contracts

The `AThermal` functions came in API level 30. On an older version, and when the system gives no status, `status` gives `NONE`.

Each call of `status` gets the thermal manager of the system and releases it. Call it at most a few times each second.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<C functions>>

<<levels>>

<<status>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads the thermal status of an Android device.
import "std/android";
```

### `C functions`

The three functions came in API level 30, so each import is weak, and `status` reads the API level before it calls them.

```fern
<<C functions>>=
@import("libandroid.so", "AThermal_acquireManager", weak)
function c_acquire(): usize;

@import("libandroid.so", "AThermal_releaseManager", weak)
function c_release(manager: usize): void;

@import("libandroid.so", "AThermal_getCurrentThermalStatus", weak)
function c_status(manager: usize): i32;
```

### `levels`

The numbers are those of `AThermalStatus`.

```fern
<<levels>>=
// The device is not hot.
pub const NONE: i32 = 0;

// The device is warm. The system does not slow it.
pub const LIGHT: i32 = 1;

// The device is hot. The system slows it a little, and a person does not
// see that.
pub const MODERATE: i32 = 2;

// The system slows the device, and a person sees that.
pub const SEVERE: i32 = 3;

// The system does all that it can to make the device cool.
pub const CRITICAL: i32 = 4;

// Parts of the device stop.
pub const EMERGENCY: i32 = 5;

// The device stops.
pub const SHUTDOWN: i32 = 6;

// The word for the level `level`, or "unknown" for a number that is not a
// level.
pub function name(level: i32): string {
  let names = ["none", "light", "moderate", "severe", "critical", "emergency", "shutdown"];
  return if (level >= 0 && level < names.len()) { names[level] } else { "unknown" };
}
```

### `status`

```fern
<<status>>=
// The thermal status of the device, from NONE to SHUTDOWN. `ctx` is the
// context of the app.
pub function status(ctx: usize): i32 {
  if (android.sdk_version(ctx) < 30) {
    return NONE;
  }
  let manager = c_acquire();
  if (manager == 0 as usize) {
    return NONE;
  }
  let got = c_status(manager);
  c_release(manager);
  return if (got >= NONE && got <= SHUTDOWN) { got } else { NONE };
}
```
