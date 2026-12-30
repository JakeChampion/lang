# Reactor

This module keeps a set of descriptors between waits, and reports the ones that are ready.

## Model

A `Reactor` is a set that the host keeps: epoll on Linux and Android, kqueue on macOS, and a table of `wasi:io` pollables on WASI. A program adds a descriptor one time and then waits as many times as it needs.

`std/async` waits for many tasks at the same time and is the usual choice. `std/poll` waits for a short list one time. This module is for a program that has its own loop.

## Contracts

An interest is 1 for readable, 2 for writable, or 3 for both. `wait` writes pairs of a descriptor and its readiness into `events`. The readiness has bit 1 for readable, bit 2 for writable and bit 4 for an error or a hang-up. The list must have space for one pair or more.

Each operation gives a negative error number when the host refuses it. `open` gives a reactor with a negative `token` then.

A host can report a descriptor that is not ready. Thus a reader reads until the read gives `EAGAIN`. A `close` of a socket also removes it from each reactor that watches it.

A signal is ready as the pair of its negative number and 1. WASI has no signals and refuses the signal operations.

## Executable example

```fern test name=std-reactor-example
import "std/reactor";

function main(): i32 {
  let set = reactor.open();
  let events = [0, 0];
  let ready = set.wait(events, 1);
  let closed = set.close();
  if (set.token < 0 || ready != 0 || closed != 0) {
    return 1;
  }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<the set>>

<<signals>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module keeps a set of descriptors and reports the ones that are ready.
```

### `the set`

```fern
<<the set>>=
// A set of watched descriptors. `token` is negative when the host refused it.
pub struct Reactor { token: i32 }

// A new empty set.
pub function open(): Reactor {
  return Reactor { token: reactor_new() };
}

// Watches `fd`: `interest` is 1 for readable, 2 for writable, 3 for both. A
// second call changes the interest. 0, or a negative error number.
pub function (r: Reactor) watch(fd: i32, interest: i32): i32 {
  return reactor_ctl(r.token, 1, fd, interest);
}

// Stops the watch of `fd`. 0, or a negative error number.
pub function (r: Reactor) unwatch(fd: i32): i32 {
  return reactor_ctl(r.token, 2, fd, 0);
}

// Waits until a descriptor is ready and writes pairs of a descriptor and its
// readiness into `events`. The number of pairs, 0 when `timeout_ms`
// milliseconds end first, or a negative error number. A negative time has no
// end.
pub function (r: Reactor) wait(events: i32[], timeout_ms: i32): i32 {
  return reactor_wait(r.token, events, timeout_ms);
}

// Releases the set. The descriptors stay open.
pub function (r: Reactor) close(): i32 {
  return reactor_ctl(r.token, 3, 0, 0);
}
```

### `signals`

```fern
<<signals>>=
// Watches the signal `sig`. The descriptor that `unwatch_signal` takes, or a
// negative error number.
pub function (r: Reactor) watch_signal(sig: i32): i32 {
  return reactor_ctl(r.token, 4, sig, 0);
}

// Stops the watch of the signal `sig`. `fd` is the value from `watch_signal`.
pub function (r: Reactor) unwatch_signal(sig: i32, fd: i32): i32 {
  return reactor_ctl(r.token, 5, sig, fd);
}

// Sends the exit of the parent process to this process as the signal 15.
pub function (r: Reactor) watch_parent(): i32 {
  return reactor_ctl(r.token, 6, 0, 0);
}
```
