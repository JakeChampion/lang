# Poll

This module waits until one of several sources is ready: a descriptor, a timer or a socket.

## Model

A token is the `i32` that a wait takes. On WASI a token is a `wasi:io` pollable. On the other targets a token is a descriptor. Thus `wait` takes the descriptor of a pipe or a file directly there.

`timer` and `socket` make a `Source`, which holds a token and knows if the token needs a release. `close` releases it.

`std/async` waits for many tasks at the same time and is the usual choice. This module is for a program that has its own loop.

## Contracts

`wait` gives the index of the first ready token. It gives a negative number when the time ends or when the list is empty. It also gives one when the host refuses the wait. A negative `timeout_ms` waits without an end.

Linux, Android and WASI have timer tokens. On the other targets `timer` gives a negative token.

A caller closes each source one time, and does not use its token after that. A `close` of a socket source does not close the socket.

## Executable example

```fern test name=std-poll-example
import "std/poll";

function main(): i32 {
  let soon = poll.timer(1);
  let first = poll.wait([soon.token], 5000);
  let closed = soon.close();
  if (first != 0 || !closed) {
    return 1;
  }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<waiting>>

<<sources>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module waits until one of several sources is ready.
```

### `waiting`

```fern
<<waiting>>=
// The index of the first ready token of `tokens`, or a negative number when
// none is ready after `timeout_ms` milliseconds. A negative time has no end.
pub function wait(tokens: i32[], timeout_ms: i32): i32 {
  return poll(tokens, timeout_ms);
}
```

### `sources`

```fern
<<sources>>=
// One token to wait for. `owned` is true when `close` must release the token.
pub struct Source { token: i32, owned: bool }

// A source that is ready after `ms` milliseconds.
pub function timer(ms: i32): Source {
  if (target_os() == "wasi" || target_os() == "wasi-http") {
    return Source { token: wasm_timer_pollable(ms as i64 * 1000000i64), owned: true };
  } else {
    let fd = timer_fd(ms);
    return Source { token: fd, owned: fd >= 0 };
  }
}

// A source that is ready when the socket `fd` has data or a connection.
pub function socket(fd: i32): Source {
  return Source { token: tcp_pollable(fd), owned: target_os() == "wasi" || target_os() == "wasi-http" };
}

// Releases the token. True when there was nothing to release, or when the host
// released it.
pub function (s: Source) close(): bool {
  if (!s.owned) {
    return true;
  }
  if (target_os() == "wasi" || target_os() == "wasi-http") {
    return wasm_pollable_drop(s.token) == 0;
  } else {
    return tcp_close(unsafe { __socket_from_fd(s.token) }) == 0;
  }
}
```
