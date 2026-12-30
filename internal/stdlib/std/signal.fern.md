# Process signal policy

This module configures process signals and reports caught signals.

## Model

Signal helpers install an ignore, default, or catch policy. Poll helpers report signals that the runtime has caught.

## Contracts

These operations change process state. A signal number is the number of the host. Each public constant has one number on Linux and on Darwin, and `sigchld()` gives the number of the host.

A change of policy fails for a number that is no signal, and for a signal that the host does not let a process change. The error has the error number of the host.

A program reaches the signal builtins only through this module. The `signal_*` builtins are reserved for the standard library (E097).

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<2 pub const SIGINT: i32>>

<<3 pub function ignore(sig: i32): Result[(), IoError]>>

<<4 pub enum Disposition>>

<<5 pub function disposition(sig: i32): Option[Disposition]>>

<<6 const HOW_BLOCK: i32>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module configures process signals and reports caught signals.

import "core/cmp";
```

### `2 pub const SIGINT: i32`

```fern
<<2 pub const SIGINT: i32>>=
pub const SIGINT: i32 = 2;

pub const SIGPIPE: i32 = 13;

pub const SIGHUP: i32 = 1;

pub const SIGQUIT: i32 = 3;

pub const SIGTERM: i32 = 15;

// The signal for the exit of a child. Its number is not the same on each host.
pub function sigchld(): i32 {
  if target_os() == "darwin" {
    return 20;
  }
  return 17;
}
```

### `3 pub function ignore(sig: i32): Result[(), IoError]`

```fern
<<3 pub function ignore(sig: i32): Result[(), IoError]>>=
pub function ignore(sig: i32): Result[(), IoError] {
  return __outcome(signal_ignore(sig));
}

pub function default(sig: i32): Result[(), IoError] {
  return __outcome(signal_default(sig));
}

pub function catch(sig: i32): Result[(), IoError] {
  return __outcome(signal_catch(sig));
}

pub function catch_interrupting(sig: i32): Result[(), IoError] {
  return __outcome(signal_catch_interrupting(sig));
}

pub function raise(sig: i32): Result[(), IoError] {
  return __outcome(signal_raise(sig));
}

// The error number for a signal that has no policy to change.
const EINVAL: i32 = 22;

// The outcome of a status that is 0, or the negative of an error number.
function __outcome(status: i32): Result[(), IoError] {
  if status >= 0 {
    return Ok(());
  }
  let what = if status == -EINVAL { "Invalid argument" } else { "Operation not supported" };
  return Err(Other("signal", what, -status));
}

// Sends `sig` to the process `pid`.
pub function send(pid: i32, sig: i32): Result[(), IoError] {
  return signal_send(pid, sig);
}

pub function taken(sig: i32): bool {
  return signal_taken(sig);
}

pub function blocked(): i64 {
  return signal_mask(HOW_BLOCK, 0 as i64);
}

pub function block(mask: i64): i64 {
  return signal_mask(HOW_BLOCK, mask);
}

pub function unblock(mask: i64): i64 {
  return signal_mask(HOW_UNBLOCK, mask);
}

pub function set_blocked(mask: i64): i64 {
  return signal_mask(HOW_SETMASK, mask);
}

pub function bit(sig: i32): i64 {
  return 1 as i64 << (sig - 1) as i64;
}
```

### `4 pub enum Disposition`

```fern
<<4 pub enum Disposition>>=
// What the process does with a signal: the action of the system, nothing, or a
// record for `taken`.
@derive(cmp.Eq)
pub enum Disposition { Default, Ignored, Caught }
```

### `5 pub function disposition(sig: i32): Option[Disposition]`

```fern
<<5 pub function disposition(sig: i32): Option[Disposition]>>=
// The disposition of `sig`, or None for a signal that the host does not have.
pub function disposition(sig: i32): Option[Disposition] {
  return match signal_disposition(sig) {
    0 => Some(Default),
    1 => Some(Ignored),
    2 => Some(Caught),
    _ => None,
  };
}
```

### `6 const HOW_BLOCK: i32`

```fern
<<6 const HOW_BLOCK: i32>>=
const HOW_BLOCK: i32 = 0;

const HOW_UNBLOCK: i32 = 1;

const HOW_SETMASK: i32 = 2;
```
