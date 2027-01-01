# Wall and monotonic clocks

This module reads the clocks.

## Model

`now` reads the wall clock as a `time.Timestamp`. `instant` reads the monotonic clock as an `Instant`, which never goes back and suits deadlines and elapsed time.

`unix_nanos`, `unix_millis` and `monotonic_nanos` give the same readings as one `i64`. `resolution_nanos` gives the resolution of the monotonic clock. `set` sets the wall clock. `sleep_millis` and `sleep_nanos` stop the caller for a time.

In a task, `sleep_millis` and `sleep_nanos` park the task, and the other tasks of its scheduler run during the wait. A cancelled task does not wait. `async.task_cancelled` tells a task that it is cancelled.

A program reaches the host clock only through this module. The `now_ns`, `now_unix_ms`, `monotonic_ns`, `clock_resolution`, `clock_set`, `sleep_ms` and `sleep_ns` builtins are reserved for the standard library (E097).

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
import "std/async/park";
import "std/time";
```

### `2 pub function now(): time.Timestamp`

```fern
<<2 pub function now(): time.Timestamp>>=
pub function now(): time.Timestamp {
  time.timestamp_from_unix_millis(now_unix_ms())
}

pub function instant(): time.Instant {
  let d = time.duration_nanos(monotonic_ns());
  time.Instant { sec: d.sec, nsec: d.nsec }
}

// The monotonic time since `start`.
pub function elapsed(start: time.Instant): time.Duration {
  instant().since(start)
}

// The wall clock in nanoseconds since the Unix epoch.
pub function unix_nanos(): i64 {
  now_ns()
}

// The wall clock in milliseconds since the Unix epoch.
pub function unix_millis(): i64 {
  now_unix_ms()
}

// The monotonic clock in nanoseconds from an unspecified origin.
pub function monotonic_nanos(): i64 {
  monotonic_ns()
}

// The resolution of the monotonic clock in nanoseconds.
pub function resolution_nanos(): i64 {
  clock_resolution()
}

// Sets the wall clock to `sec` seconds and `nsec` nanoseconds since the Unix epoch.
pub function set(sec: i64, nsec: i64): Result[(), IoError] {
  clock_set(sec, nsec)
}

// Stops the caller for at least `ms` milliseconds. A task parks, so the other
// tasks of its scheduler run during the wait.
pub function sleep_millis(ms: i64): () {
  if park.in_task() {
    park_for(time.duration_millis(ms));
    return;
  }
  sleep_ms(ms);
}

// Stops the caller for at least `ns` nanoseconds. A task parks, as for
// `sleep_millis`.
pub function sleep_nanos(ns: i64): () {
  if park.in_task() {
    park_for(time.duration_nanos(ns));
    return;
  }
  sleep_ns(ns);
}

function park_for(d: time.Duration): () {
  let _ = park.park_until(instant().add(d));
}
```
