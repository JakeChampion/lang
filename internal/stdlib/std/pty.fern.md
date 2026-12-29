# Child processes on a pseudo-terminal

This module opens a pseudo-terminal, and runs a program as a child that has it as its terminal.

## Model

A pseudo-terminal has a master and a slave. The slave is a terminal: a program on it has a window size, line settings and job control. The master is the other side. The bytes that the caller writes to it are the keys of the terminal. The bytes that the caller reads from it are the output of the program.

`open` gives a `Pty`. Its `r` and its `w` are the two directions of the master. They are two descriptors of one open file, so each one closes alone. Its `slave` is the slave. Each descriptor closes on `exec`.

`start` runs a program on the slave of a `Pty`. The child makes a new session and takes the slave as its controlling terminal. The slave is its standard input, its standard output and its standard error. Thus the interrupt key gives the child `SIGINT`, and a change of the window size gives it `SIGWINCH`. `spawn` opens a pseudo-terminal of a given size and starts a program on it.

The search for the program, the report of a child that does not start, and the wait are the functions of `std/process`.

## Contracts

`start` and `spawn` find the program in the directories of `PATH` when its name has no `/`. The argument 0 of the child is `program`, and the child gets the environment of the caller. A program that does not start gives an `IoError`: `NotFound` or `PermissionDenied` for the program, or `Other` with the step that failed (`fork`, `session` or `exec`) and its error number. `spawn` searches for the program before it opens the pseudo-terminal.

`spawn_in` gives the child more environment and a directory. Each entry of its `env` is `NAME=value`, and it replaces the entry of the caller with the same name. The child starts in the directory `dir`, or in the directory of the caller when `dir` is empty. A directory that the child cannot enter gives `Other` with the step `chdir`. The search for the program uses the `PATH` of the caller.

`start` takes the three descriptors of the `Pty`. It closes the slave in the caller, and it closes the master when the program does not start.

`read` gives the next bytes of the output, and no bytes at its end. The end comes when each process that holds the slave closed it. Linux reports the end as an input/output error and Darwin reports it as an empty read, and `read` gives no bytes for each of them. `poll` on `output.fd` tells when `read` does not block.

`resize` sets the window size, and the terminal sends `SIGWINCH` to the foreground process group of the child. `size` reads the window size.

`wait` waits for the child with the master open, and gives its exit status and the terminating signal as `std/process` does. A child that writes more than the terminal holds blocks until the caller reads, so read the output to its end before `wait`.

`finish` closes the master and then waits. The close hangs up the terminal, so a child that still runs gets `SIGHUP`. A child that reads its terminal can see the end of the input before the signal, and can then exit with its own status. A program can close its terminal a moment before it exits. Thus, after the end of the output, use `wait` and then `close` to get the exit status of the program.

`try_wait` does not wait. It gives no status while the child runs, so an event loop calls it again later. After it gives a status, call `close` and not `wait` or `finish`.

The module needs fork, exec and a terminal, so it works only on a target with processes: Linux, Android and Darwin.

## Executable example

```fern test name=std-pty-example
import "std/pty";

function main(): i32 {
  // A program that no directory of PATH holds does not start.
  let Err(NotFound(name)) = pty.spawn("no-such-program-of-the-example", [], 24, 80) else { return 1; };
  if (name != "no-such-program-of-the-example") { return 2; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module opens a pseudo-terminal, and runs a program as a child that
// has it as its terminal.
import "std/process";

<<the pseudo-terminal>>

<<the start of the child>>

<<the terminal of the child>>
```

### The pseudo-terminal

```fern
<<the pseudo-terminal>>=
// open opens a pseudo-terminal: the two directions of its master, and its
// slave.
pub function open(): Result[Pty, IoError] {
  return pty_open();
}

// new_session makes the process the leader of a new session, with the
// terminal of `fd` as its controlling terminal. It gives 0, or the negated
// error number of the host.
pub function new_session(fd: i32): i32 {
  return proc_new_session(fd);
}

function __pty_close(own p: Pty): void {
  let _ = p.r.close();
  let _ = p.w.close();
  let _ = p.slave.close();
}
```

### The start of the child

The child moves the slave to its three standard descriptors, and then starts the session on descriptor 0. The caller can have a closed standard descriptor. The pipe of the status then gets that number, and the move of the slave closes the pipe in the child. Thus the parent makes pipes until the write end is not a standard descriptor.

```fern
<<the start of the child>>=
// A child that runs on a pseudo-terminal: the caller writes its keys to
// `input` and reads its output from `output`.
pub struct Child { pid: i32, input: Writer, output: Reader }

// spawn opens a pseudo-terminal of `rows` rows and `cols` columns, and
// starts `program` with the arguments `args` on it.
pub function spawn(program: string, args: string[], rows: i32, cols: i32): Result[Child, IoError] {
  let paths = process.program_paths(program)?;
  let p = open()?;
  if let Err(e) = p.r.set_window_size(rows, cols) {
    __pty_close(p);
    return Err(e);
  }
  return __pty_start(p, paths, program, args, environ(), "");
}

// spawn_in is `spawn` for a child with more environment that starts in
// the directory `dir`. Each entry of `env` is NAME=value, and it replaces
// the entry of the caller with the same name. An empty `dir` is the
// directory of the caller.
pub function spawn_in(program: string, args: string[], env: string[], dir: string, rows: i32, cols: i32): Result[Child, IoError] {
  let paths = process.program_paths(program)?;
  let p = open()?;
  if let Err(e) = p.r.set_window_size(rows, cols) {
    __pty_close(p);
    return Err(e);
  }
  return __pty_start(p, paths, program, args, process.environment_with(env), dir);
}

// start starts `program` with the arguments `args` on the slave of `p`.
pub function start(own p: Pty, program: string, args: string[]): Result[Child, IoError] {
  match (process.program_paths(program)) {
    Ok(paths) => {
      return __pty_start(p, paths, program, args, environ(), "");
    },
    Err(e) => {
      __pty_close(p);
      return Err(e);
    }
  }
}

function __pty_start(own p: Pty, paths: string[], program: string, args: string[], envp: string[], dir: string): Result[Child, IoError] {
  let forked = __pty_fork(p.slave, paths, program, [program].concat(args), envp, dir);
  let _ = p.slave.close();
  match (forked) {
    Ok(pid) => {
      return Ok(Child { pid: pid, input: p.w, output: p.r });
    },
    Err(e) => {
      let _ = p.r.close();
      let _ = p.w.close();
      return Err(e);
    }
  }
}

// The process identifier of a child that runs the program on `slave`.
function __pty_fork(slave: Reader, paths: string[], program: string, argv: string[], envp: string[], dir: string): Result[i32, IoError] {
  let status = __pty_status_pipe()?;
  let pid = proc_fork();
  if (pid == 0) {
    __pty_child(slave, paths, argv, envp, dir, status.w);
  }
  let _ = status.w.close();
  let started: Result[void, IoError] = if (pid < 0) { Err(Other("fork", program, -pid)) } else { process.await_start(pid, status.r, program) };
  let _ = status.r.close();
  started?;
  return Ok(pid);
}

// A pipe whose write end is not a standard descriptor.
function __pty_status_pipe(): Result[Pipe, IoError] {
  let p = pipe()?;
  if (p.w.fd > 2) {
    return Ok(p);
  }
  let next = __pty_status_pipe();
  let _ = p.r.close();
  let _ = p.w.close();
  return next;
}

// The child: it takes the slave as its terminal, and runs the program. It
// does not return.
function __pty_child(slave: Reader, paths: string[], argv: string[], envp: string[], dir: string, status: Writer): void {
  let _ = slave.dup_onto(0);
  let _ = slave.dup_onto(1);
  let _ = slave.dup_onto(2);
  let rc = new_session(0);
  if (rc < 0) {
    process.fail_child(status, "session", -rc);
  }
  process.exec_in_or_fail(paths, argv, envp, dir, status);
}
```

### The terminal of the child

```fern
<<the terminal of the child>>=
// read gives the next bytes of the output of `c`, at most `max` of them,
// and no bytes at the end of the output.
pub function read(c: Child, max: i32): u8[] {
  while (true) {
    match (c.output.read_chunk_bytes(max)) {
      Ok(chunk) => {
        return chunk;
      },
      Err(Interrupted()) => {
        continue;
      },
      Err(_) => {
        break;
      }
    }
  }
  return [];
}

// resize sets the window size of the terminal of `c`.
pub function resize(c: Child, rows: i32, cols: i32): Result[void, IoError] {
  return c.output.set_window_size(rows, cols);
}

// size gives the window size of the terminal of `c`.
pub function size(c: Child): Result[WinSize, IoError] {
  return c.output.window_size();
}

// wait waits for `c` with its terminal open, and gives its exit status and
// the signal that stopped it, or zero.
pub function wait(c: Child): (i32, i32) {
  return process.wait_pid(c.pid);
}

// try_wait gives the exit status of `c` when it stopped, and None while it
// runs. The status is the exit code, or 128 and the number of the signal
// that stopped the child. After a status, `close` the terminal: `wait` and
// `finish` have no child to wait for.
pub function try_wait(c: Child): Option[i32] {
  return process.try_wait_pid(c.pid);
}

// finish closes the terminal of `c`, waits for it, and gives the same
// values as `wait`.
pub function finish(own c: Child): (i32, i32) {
  let pid = c.pid;
  close(c);
  return process.wait_pid(pid);
}

// close closes the terminal of a child that `wait` gave the status of.
pub function close(own c: Child): void {
  let _ = c.input.close();
  let _ = c.output.close();
}
```
