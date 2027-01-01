# Process signal policy

This module configures process signals and reports caught signals.

## Model

A `Signal` is one signal of the host. A `Set` is a mask of signals. Signal helpers install an ignore, default, or catch policy. Poll helpers report signals that the runtime has caught.

## Contracts

These operations change process state. `of` gives the `Signal` of a number, and `None` for a number that is no signal of the host. Zero is no signal, so `probe` is the operation that asks whether a process can get one. Each public constant has one number on Linux and on Darwin. `sigchld`, `sigcont`, `sigusr1` and `sigusr2` give the signal of the host.

A change of policy fails for a signal that the host does not let a process change. The error has the error number of the host.

A program reaches the signal builtins only through this module. The `signal_*` builtins are reserved for the standard library (E097).

## Executable example

```fern test name=std-signal-example
import "std/option";
import "std/signal";

function main(): i32 {
  // Zero is no signal, and a signal keeps the number that names it.
  if signal.of(0).is_some() || signal.of(15) != Some(signal.SIGTERM) {
    return 1;
  }
  let both = signal.set_of([signal.SIGINT, signal.SIGTERM]);
  let one = both.minus(signal.set_of([signal.SIGINT]));
  if !one.has(signal.SIGTERM) || one.has(signal.SIGINT) { 2 } else { 0 }
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
// This module configures process signals and reports caught signals.

import "core/cmp";
import "std/process/child";
import "std/signal/names";
pub use "std/signal/names".{Signal, SIGHUP, SIGINT, SIGQUIT, SIGABRT, SIGKILL, SIGPIPE, SIGALRM, SIGTERM, SIGTTIN, SIGTTOU, sigchld, sigcont, sigusr1, sigusr2, of};

<<the policy of a signal>>

<<the delivery of a signal>>

<<the sets of signals>>
```

### The policy of a signal

```fern
<<the policy of a signal>>=
pub function ignore(sig: names.Signal): Result[(), IoError] {
  __outcome(signal_ignore(sig.number()))
}

pub function default(sig: names.Signal): Result[(), IoError] {
  __outcome(signal_default(sig.number()))
}

pub function catch(sig: names.Signal): Result[(), IoError] {
  __outcome(signal_catch(sig.number()))
}

pub function catch_interrupting(sig: names.Signal): Result[(), IoError] {
  __outcome(signal_catch_interrupting(sig.number()))
}

// Gives `sig` its default action when the program ignores it, and tells
// whether the program ignored it. The system sends no `sigchld`, and keeps no
// end of a child, for a program that ignores that signal.
pub function stop_ignoring(sig: names.Signal): bool {
  if disposition(sig) != Some(Ignored) {
    return false;
  }
  match default(sig) {
    Ok(_) => true,
    Err(_) => false,
  }
}

// The error number for a signal that has no policy to change.
const EINVAL: i32 = 22;

// The outcome of a status that is 0, or the negative of an error number.
function __outcome(status: i32): Result[(), IoError] {
  if status >= 0 {
    return Ok(());
  }
  let what = if status == -EINVAL { "Invalid argument" } else { "Operation not supported" };
  Err(Other("signal", what, -status))
}

// What the process does with a signal: the action of the system, nothing, or a
// record for `taken`.
@derive(cmp.Eq)
pub enum Disposition { Default, Ignored, Caught }

// The disposition of `sig`, or None for a signal that the host does not have.
pub function disposition(sig: names.Signal): Option[Disposition] {
  match signal_disposition(sig.number()) {
    0 => Some(Default),
    1 => Some(Ignored),
    2 => Some(Caught),
    _ => None,
  }
}
```

### The delivery of a signal

`probe` uses the number zero of the host. The host then does the checks of a send, and sends nothing.

```fern
<<the delivery of a signal>>=
// Sends `sig` to the caller.
pub function raise(sig: names.Signal): Result[(), IoError] {
  __outcome(signal_raise(sig.number()))
}

// The processes that a signal goes to: one process, each process of the group
// of the caller, each process of a group, or each process that the caller can
// send a signal to.
pub enum Target { One(child.Pid), OwnGroup, Group(child.Pid), Everyone }

// The target that the number `number` is for the kernel and for the `kill`
// command. None for the smallest `i32`, which has no positive number.
pub function target_of(number: i32): Option[Target] {
  if number == 0 {
    return Some(OwnGroup);
  }
  if number == -1 {
    return Some(Everyone);
  }
  if let Some(pid) = child.pid_of(number) {
    return Some(One(pid));
  }
  let Some(group) = child.pid_of(-number) else {
    return None;
  };
  Some(Group(group))
}

function __target_number(to: Target): i32 {
  match to {
    One(pid) => pid.number(),
    OwnGroup => 0,
    Group(pid) => -pid.number(),
    Everyone => -1,
  }
}

// Sends `sig` to the process `pid`.
pub function send(pid: child.Pid, sig: names.Signal): Result[(), IoError] {
  signal_send(pid.number(), sig.number())
}

// Sends `sig` to the processes `to`.
pub function send_to(to: Target, sig: names.Signal): Result[(), IoError] {
  signal_send(__target_number(to), sig.number())
}

// Asks whether the caller can send a signal to the processes `to`.
pub function probe(to: Target): Result[(), IoError] {
  signal_send(__target_number(to), 0)
}

// Whether the process caught `sig` after the last call for it.
pub function taken(sig: names.Signal): bool {
  signal_taken(sig.number())
}
```

### The sets of signals

```fern
<<the sets of signals>>=
// A mask of signals.
@derive(cmp.Eq)
pub opaque struct Set { bits: i64 }

pub function set_of(signals: [names.Signal]): Set {
  let bits: i64 = 0;
  for s in signals {
    bits |= __bit(s);
  }
  Set { bits: bits }
}

function __bit(sig: names.Signal): i64 {
  1 as i64 << (sig.number() - 1) as i64
}

pub function (s: Set) has(sig: names.Signal): bool {
  (s.bits & __bit(sig)) != 0
}

pub function (s: Set) plus(other: Set): Set {
  Set { bits: s.bits | other.bits }
}

pub function (s: Set) minus(other: Set): Set {
  Set { bits: s.bits & ~other.bits }
}

pub function (s: Set) is_empty(): bool {
  s.bits == 0
}

const HOW_BLOCK: i32 = 0;

const HOW_UNBLOCK: i32 = 1;

const HOW_SETMASK: i32 = 2;

// The signals that the process blocks.
pub function blocked(): Set {
  block(Set { bits: 0 })
}

// Blocks the signals of `s`. This operation and the next two give the set
// before the change.
pub function block(s: Set): Set {
  Set { bits: signal_mask(HOW_BLOCK, s.bits) }
}

pub function unblock(s: Set): Set {
  Set { bits: signal_mask(HOW_UNBLOCK, s.bits) }
}

pub function set_blocked(s: Set): Set {
  Set { bits: signal_mask(HOW_SETMASK, s.bits) }
}
```
