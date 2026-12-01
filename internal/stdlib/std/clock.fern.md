# Wall and monotonic clocks

This module reads the clocks.

## Model

`now` reads the wall clock as a `time.Timestamp`. `instant` reads the monotonic clock as an `Instant`, which never goes back and suits deadlines and elapsed time.

`unix_nanos`, `unix_millis` and `monotonic_nanos` give the same readings as one `i64`. A program reaches the host clock only through this module: the `now_ns`, `now_unix_ms` and `monotonic_ns` builtins are reserved for the standard library (E097).

## Contracts

The wall clock can move backwards when the host sets it. The monotonic clock cannot, and only the difference between two of its readings has a meaning.
These functions are the only part of the time library that reaches the host's clock, so a module that only computes with time imports `std/time` alone.

## Executable example

```fern test name=std-clock-example
import "std/clock";
import "std/time";

function main(): i32 {
  let start = clock.instant();
  if (clock.elapsed(start).is_negative()) { return 1; }
  if (clock.now().sec < 1700000000) { return 2; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<dependencies 1>>

<<2 pub function now(): time.Timestamp>>
```

### `dependencies 1`

```fern
<<dependencies 1>>=
// This module reads the wall clock and the monotonic clock.
import "std/time";
```

### `2 pub function now(): time.Timestamp`

```fern
<<2 pub function now(): time.Timestamp>>=
pub function now(): time.Timestamp {
  return time.timestamp_from_unix_millis(now_unix_ms());
}

pub function instant(): time.Instant {
  let d = time.duration_nanos(monotonic_ns());
  return time.Instant { sec: d.sec, nsec: d.nsec };
}

// The monotonic time since `start`.
pub function elapsed(start: time.Instant): time.Duration {
  return instant().since(start);
}

// The wall clock in nanoseconds since the Unix epoch.
pub function unix_nanos(): i64 {
  return now_ns();
}

// The wall clock in milliseconds since the Unix epoch.
pub function unix_millis(): i64 {
  return now_unix_ms();
}

// The monotonic clock in nanoseconds from an unspecified origin.
pub function monotonic_nanos(): i64 {
  return monotonic_ns();
}
```
