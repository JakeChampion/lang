# The signals of the host

This module is the type that names a signal, and the signals that have a name. It calls no function of the host.

## Model

`std/signal` changes the policy of a signal and sends it, and exports these names again. `std/reactor` takes a `Signal` as the signal to watch. The type has its own module, so that a program that uses a reactor does not reach the operations of `std/signal`.

## Contracts

The number of a `Signal` is 1 or more. `of` gives the `Signal` of a number, and `None` for a number that is no signal of the host. Each public constant has one number on Linux and on Darwin. `sigchld`, `sigcont`, `sigusr1` and `sigusr2` give the signal of the host.

## Module assembly

```fern
<<*>>=
// This module is the type that names a signal.
import "core/cmp";

// A signal of the host. Its number is 1 or more.
@derive(cmp.Eq)
pub opaque struct Signal { number: i32 }

pub const SIGHUP: Signal = Signal { number: 1 };

pub const SIGINT: Signal = Signal { number: 2 };

pub const SIGQUIT: Signal = Signal { number: 3 };

pub const SIGABRT: Signal = Signal { number: 6 };

pub const SIGKILL: Signal = Signal { number: 9 };

pub const SIGPIPE: Signal = Signal { number: 13 };

pub const SIGALRM: Signal = Signal { number: 14 };

pub const SIGTERM: Signal = Signal { number: 15 };

pub const SIGTTIN: Signal = Signal { number: 21 };

pub const SIGTTOU: Signal = Signal { number: 22 };

// The signal for the exit of a child.
pub function sigchld(): Signal {
  __of_host(17, 20)
}

pub function sigcont(): Signal {
  __of_host(18, 19)
}

pub function sigusr1(): Signal {
  __of_host(10, 30)
}

pub function sigusr2(): Signal {
  __of_host(12, 31)
}

// A signal whose number is not the same on each host.
function __of_host(linux: i32, darwin: i32): Signal {
  Signal { number: if target_os() == "darwin" { darwin } else { linux } }
}

// The signal with the number `number`, or None when the host has no such
// signal.
pub function of(number: i32): Option[Signal] {
  let last = if target_os() == "darwin" { 31 } else { 64 };
  if number >= 1 && number <= last { Some(Signal { number: number }) } else { None }
}

pub function (s: Signal) number(): i32 {
  s.number
}
```
