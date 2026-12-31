# Android thermal status

This module reads the thermal status of an Android device. An app that does heavy work reads it, and does less work before the system slows the device.

## Model

Android gives the heat of the device as one of seven levels, from `Normal` to `Shutdown`. `status` reads the level through the `AThermal` functions of the NDK. It takes the context that `std/android` gives to the main function of an app. `name` gives a level as a word, for a log or for the screen.

The system slows the processor and the screen from the level `Severe`. An app can thus do less work at `Moderate`.

## Contracts

The `AThermal` functions came in API level 30. On an older version, and when the system gives no status, `status` gives `Normal`.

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
import "core/cmp";
import "std/android";
```

### `C functions`

The three functions came in API level 30, so each import is weak, and `status` reads the API level before it calls them.

```fern
<<C functions>>=
@import("libandroid.so", "AThermal_acquireManager", weak)
function c_acquire(): usize;

@import("libandroid.so", "AThermal_releaseManager", weak)
function c_release(manager: usize): ();

@import("libandroid.so", "AThermal_getCurrentThermalStatus", weak)
function c_status(manager: usize): i32;
```

### `levels`

The variants have the order of `AThermalStatus`, whose numbers start at 0. `level_of` is the level for such a number.

```fern
<<levels>>=
@derive(cmp.Eq, cmp.Ord)
pub enum Level {
  // The device is not hot.
  Normal,
  // The device is warm. The system does not slow it.
  Light,
  // The device is hot. The system slows it a little, and a person does not
  // see that.
  Moderate,
  // The system slows the device, and a person sees that.
  Severe,
  // The system does all that it can to make the device cool.
  Critical,
  // Parts of the device stop.
  Emergency,
  // The device stops.
  Shutdown,
}

// The word for the level `level`.
pub function name(level: Level): string {
  return match level {
    Normal => "none",
    Light => "light",
    Moderate => "moderate",
    Severe => "severe",
    Critical => "critical",
    Emergency => "emergency",
    Shutdown => "shutdown",
  };
}

// The level for a number of `AThermalStatus`. It is Normal for a number that
// is not a level, such as the -1 of an error.
pub function level_of(number: i32): Level {
  return match number {
    1 => Light,
    2 => Moderate,
    3 => Severe,
    4 => Critical,
    5 => Emergency,
    6 => Shutdown,
    _ => Normal,
  };
}
```

### `status`

```fern
<<status>>=
// The thermal status of the device. `ctx` is the context of the app.
pub function status(ctx: usize): Level {
  if android.sdk_version(ctx) < 30 {
    return Normal;
  }
  let manager = c_acquire();
  if manager == 0 as usize {
    return Normal;
  }
  let got = c_status(manager);
  c_release(manager);
  return level_of(got);
}
```
