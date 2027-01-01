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

<<the interest>>

<<the set>>

<<signals>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module keeps a set of descriptors and reports the ones that are ready.

import "core/cmp";
import "std/errno";
import "std/signal/names";
```

### `the interest`

```fern
<<the interest>>=
// What a watch waits for on a descriptor.
@derive(cmp.Eq)
pub struct Interest { bits: i32 }

// The descriptor has bytes to read, or a connection to accept.
pub const READ: Interest = Interest { bits: 1 };

// The descriptor takes bytes.
pub const WRITE: Interest = Interest { bits: 2 };

// On Linux, the kernel wakes only one of the processes that watch the
// descriptor. The first watch of a descriptor sets this. A later watch of the
// same descriptor with it is an error.
pub const EXCLUSIVE: Interest = Interest { bits: 4 };

// A driver on io_uring reads the bytes before the program asks for them.
// The other drivers ignore this.
pub const AHEAD: Interest = Interest { bits: 8 };

// The watch ends after its first event.
pub const ONESHOT: Interest = Interest { bits: 16 };

// An interest in what `i` and `other` wait for.
pub function (i: Interest) with(other: Interest): Interest {
  Interest { bits: i.bits | other.bits }
}
```

### `the set`

```fern
<<the set>>=
// A set of watched descriptors. `token` is negative when the host refused it.
pub struct Reactor { token: i32 }

// A new empty set.
pub function open(): Reactor {
  Reactor { token: reactor_new() }
}

// Watches `fd`. A second call changes the interest.
pub function (r: Reactor) watch(fd: i32, interest: Interest): Result[(), IoError] {
  errno.done(reactor_ctl(r.token, 1, fd, interest.bits))
}

// Stops the watch of `fd`.
pub function (r: Reactor) unwatch(fd: i32): Result[(), IoError] {
  errno.done(reactor_ctl(r.token, 2, fd, 0))
}

// Waits until a descriptor is ready and writes pairs of a descriptor and its
// readiness into `events`. The number of pairs, 0 when `timeout_ms`
// milliseconds end first, or a negative error number. A negative time has no
// end.
pub function (r: Reactor) wait(events: i32[], timeout_ms: i32): i32 {
  reactor_wait(r.token, events, timeout_ms)
}

// Releases the set. The descriptors stay open.
pub function (r: Reactor) close(): i32 {
  reactor_ctl(r.token, 3, 0, 0)
}
```

### `signals`

```fern
<<signals>>=
// The watch of a signal. `fd` is the descriptor that reports the signal.
pub struct SignalWatch { sig: names.Signal, fd: i32 }

// Watches the signal `sig`.
pub function (r: Reactor) watch_signal(sig: names.Signal): Result[SignalWatch, IoError] {
  let fd = reactor_ctl(r.token, 4, sig.number(), 0);
  errno.done(fd)?;
  Ok(SignalWatch { sig: sig, fd: fd })
}

// Stops the watch of a signal.
pub function (r: Reactor) unwatch_signal(w: SignalWatch): Result[(), IoError] {
  errno.done(reactor_ctl(r.token, 5, w.sig.number(), w.fd))
}

// Sends the exit of the parent process to this process as the signal 15. The
// error number is `errno.ESRCH` when the parent ended before the call.
pub function (r: Reactor) watch_parent(): Result[(), IoError] {
  errno.done(reactor_ctl(r.token, 6, 0, 0))
}
```
