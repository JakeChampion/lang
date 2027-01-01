# A child process and its end

This module names a process, makes a child and waits for its end.

## Model

`std/process` runs programs, and exports these names again. `std/signal` takes a `Pid` as the process to send a signal to. `std/worker` and `std/serve` make children that run no program. These operations have their own module, so that such a module does not reach the files, the environment and the limits that `std/process` uses.

## Contracts

The number of a `Pid` is 1 or more. Thus a caller cannot give the number 0 or a negative number, which the kernel reads as a group or as each process.

An `Exit` is how a process ended: `Exited` with its exit code, or `Killed` with the signal that stopped it. `Dumped` is a stop by a signal that also made a core dump.

A wait fails when the process has no such child. The kernel removes a child without a wait when the caller ignores the signal for the exit of a child.

## Module assembly

```fern
<<*>>=
// This module names a process, makes a child and waits for its end.
import "core/cmp";
import "std/errno";
import "std/signal/names";

// The identifier of a process. Its number is 1 or more.
@derive(cmp.Eq)
pub opaque struct Pid { number: i32 }

// The process with the number `number`, or None when it is not 1 or more.
pub function pid_of(number: i32): Option[Pid] {
  if number > 0 { Some(Pid { number: number }) } else { None }
}

pub function (p: Pid) number(): i32 {
  p.number
}

// How a process ended: with an exit code, by a signal, or by a signal that
// also made a core dump.
@derive(cmp.Eq)
pub enum Exit { Exited(i32), Killed(names.Signal), Dumped(names.Signal) }

// The signal that stopped the process, or None after an exit.
pub function (e: Exit) signal(): Option[names.Signal] {
  match e {
    Exited(_) => None,
    Killed(sig) => Some(sig),
    Dumped(sig) => Some(sig),
  }
}

// The exit code, or 128 and the number of the signal. A shell gives this
// number for a command.
pub function (e: Exit) code(): i32 {
  match e {
    Exited(code) => code,
    Killed(sig) => 128 + sig.number(),
    Dumped(sig) => 128 + sig.number(),
  }
}

// The end that the status word `word` of the kernel tells.
function __exit_of(word: i32): Exit {
  match names.of(word & 127) {
    Some(sig) => if (word & 128) != 0 { Dumped(sig) } else { Killed(sig) },
    None => Exited(word >> 8 & 255),
  }
}

// The error of a wait that gave the negative error number `status`.
function __wait_error(status: i32): IoError {
  if status == -errno.EINTR { Interrupted } else { Other("", "No child processes", -status) }
}

// The process `pid` exists. The caller can have no permission to send a
// signal to it.
pub function is_alive(pid: Pid): bool {
  process_alive(pid.number)
}

// Moves a process to a group. The process is the caller when `member` is None.
// The group is a group with the id of the process when `group` is None.
pub function set_group(member: Option[Pid], group: Option[Pid]): Result[(), IoError] {
  set_process_group(__or_zero(member), __or_zero(group))
}

function __or_zero(pid: Option[Pid]): i32 {
  match pid {
    Some(p) => p.number,
    None => 0,
  }
}

// The side of a `fork` that the program is on. The parent gets the child.
pub enum Forked { InChild, InParent(Pid) }

// Makes a child that is a copy of the caller. The two processes return from
// the call.
pub function fork(): Result[Forked, IoError] {
  let number = proc_fork();
  if number < 0 {
    return Err(Other("", errno.text(-number), -number));
  }
  Ok(if number == 0 { InChild } else { InParent(Pid { number: number }) })
}

// Waits for the child `pid`, and gives its end. A signal that the caller
// catches does not stop the wait.
pub function wait_for(pid: Pid): Result[Exit, IoError] {
  let word = proc_waitpid_status(pid.number);
  while word == -errno.EINTR {
    word = proc_waitpid_status(pid.number);
  }
  if word < 0 { Err(__wait_error(word)) } else { Ok(__exit_of(word)) }
}

// The end of the child `pid`, or None at once when the child runs.
pub function try_wait(pid: Pid): Result[Option[Exit], IoError] {
  let word = proc_waitpid_nohang(pid.number);
  if word == -1 {
    return Ok(None);
  }
  if word < 0 { Err(__wait_error(word)) } else { Ok(Some(__exit_of(word))) }
}

// Waits for the next child that ends, and gives the child and its end. A
// signal that `signal.catch_interrupting` catches stops the wait, and the
// error is then `Interrupted`.
pub function wait_any(): Result[(Pid, Exit), IoError] {
  let word = proc_wait_any();
  if word < 0i64 { Err(__wait_error(word as i32)) } else { Ok(__ended_of(word)) }
}

// The same as `wait_any`, but it gives None at once when each child runs.
pub function try_wait_any(): Result[Option[(Pid, Exit)], IoError] {
  let word = proc_wait_any_nohang();
  if word == 0i64 {
    return Ok(None);
  }
  if word < 0i64 { Err(__wait_error(word as i32)) } else { Ok(Some(__ended_of(word))) }
}

// The kernel gives the child in the high 32 bits, and its status word in the
// low 32 bits.
function __ended_of(word: i64): (Pid, Exit) {
  (Pid { number: (word >> 32) as i32 }, __exit_of((word & 65535i64) as i32))
}
```
