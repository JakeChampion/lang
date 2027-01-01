# Child processes with pipes

This module runs a program as a child process, and collects all of its standard output and its standard error. It also controls a process: its group, its niceness, its limit of open files and its core dumps.

## Model

`run` and `spawn` find the program in the directories of `PATH` when its name has no `/`. The child reads its standard input from a file, or from nothing. `run_with_reader` uses an already-open reader as the child’s standard input. The caller retains the reader and closes it. The parent reads the two pipes of the child with `poll`, so that a child that writes much to its standard error does not block. A program that does not start gives an `IoError`, and the parent knows it from a pipe that the `exec` closes.

`std/pty` starts its child with the same search, the same pipe of the status and the same wait. Those functions are `pub(package)`.

## Contracts

`run` gives the bytes of the standard output and of the standard error, and the exit status: the exit code, or 128 and the number of the signal that stopped the child. It reads the pipes to their end, so the output has no limit of size. `run_with_signal` also returns the terminating signal number, or zero for an ordinary exit. This distinguishes an explicit exit code such as 137 from termination by signal 9. The function needs fork and exec, so it works only on a target with processes.

`spawn` starts a child that runs while the caller writes to its standard input and reads its standard output. The child shares the standard error of the caller. `spawn_in` also gives the child more environment and a directory. `finish` closes the two pipes and waits for the child, and gives the exit status and the terminating signal as `run_with_signal` does. `wait` waits with the pipes open, and `close` then closes them. A write to a child that has closed its standard input raises SIGPIPE unless the caller ignores that signal.

## Executable example

```fern test name=std-process-example
import "std/process";

function main(): i32 {
  // A program that no directory of PATH holds does not start.
  let Err(NotFound(name)) = process.run("no-such-program-of-the-example", [], "") else { return 1; };
  if (name != "no-such-program-of-the-example") { return 2; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module runs a program as a child process, and collects all of its
// standard output and its standard error. It also controls a process: its
// group, its niceness, its limit of open files and its core dumps.
import "std/string";
import "std/errno";

<<the search of the program>>

<<the run>>

<<the child that runs beside the caller>>

<<the control of a process>>
```

### The search of the program

```fern
<<the search of the program>>=
// The output of a child: its standard output, its standard error, and its
// exit status.
pub struct Output { stdout: u8[], stderr: u8[], status: i32 }

// Keep PATH order. An existing file may fail to execute, for example
// when its interpreter is missing. The child then tries the next entry.
pub(package) function program_paths(name: string): Result[string[], IoError] {
  if name == "" {
    return Err(NotFound(name));
  }
  if __memchr(name, 47, 0) >= 0 {
    return Ok([name]);
  }
  let path = match env("PATH") { Some(p) => p, None => "/usr/bin:/bin" };
  let paths: string[] = [];
  for dir in path.split(":") {
    let candidate = (if dir == "" { "." } else { dir }) + "/" + name;
    if paths.len() == 0 {
      if let Err(NotFound(_)) = stat(candidate) {
        continue;
      }
    }
    paths = paths.append(candidate);
  }
  if paths.len() == 0 {
    return Err(NotFound(name));
  }
  Ok(paths)
}

// The error of the step `step` that the child sends with the error number `code`.
function __proc_error(step: string, code: i32, path: string): IoError {
  if step == "exec" && code == errno.ENOENT {
    return NotFound(path);
  }
  if step == "exec" && code == errno.EACCES {
    return PermissionDenied(path);
  }
  Other(step, path, code)
}
```

### The run

The child moves the file to its standard input and the pipes to its standard output and its standard error, and then runs the program. The first argument of the program is `program` as the caller gives it, not the path that the search finds, and the program gets the environment of the caller. When a step of the child fails, the child writes the error number and the name of the step to the pipe of the status. It then exits with 127. The steps of this module are all `exec`. A successful `exec` closes that pipe, so the parent reads no byte from it.

```fern
<<the run>>=
// run runs `program` with the arguments `args`, and gives its output and
// its exit status. The standard input of the child is the file `input`, or
// /dev/null when `input` is "". The argument 0 of the child is `program`.
pub function run(program: string, args: string[], input: string): Result[Output, IoError] {
  let (output, _) = run_with_signal(program, args, input)?;
  Ok(output)
}

pub function run_with_signal(program: string, args: string[], input: string): Result[(Output, i32), IoError] {
  let paths = program_paths(program)?;
  let source = open_reader(if input == "" { "/dev/null" } else { input })?;
  defer source.close();
  __proc_run(paths, program, args, source)
}

pub function run_with_reader(program: string, args: string[], source: Reader): Result[Output, IoError] {
  let (output, _) = __proc_run(program_paths(program)?, program, args, source)?;
  Ok(output)
}

// Set up all three pipes, releasing any already opened if the next fails.
function __proc_pipes(): Result[(Pipe, Pipe, Pipe), IoError] {
  let out = pipe()?;
  match pipe() {
    Err(e) => {
      let _ = out.r.close();
      let _ = out.w.close();
      return Err(e);
    },
    Ok(err) => {
      match pipe() {
        Ok(status) => {
          return Ok((out, err, status));
        },
        Err(e) => {
          let _ = out.r.close();
          let _ = out.w.close();
          let _ = err.r.close();
          let _ = err.w.close();
          return Err(e);
        }
      }
    }
  }
}

function __proc_run(paths: string[], program: string, args: string[], source: Reader): Result[(Output, i32), IoError] {
  let (out, err, status) = __proc_pipes()?;
  defer out.r.close();
  defer err.r.close();
  defer status.r.close();
  let pid = proc_fork();
  if pid == 0 {
    __proc_child(paths, [program].concat(args), environ(), "", source, out.w, Some(err.w), status.w);
  }
  let _ = out.w.close();
  let _ = err.w.close();
  let _ = status.w.close();
  if pid < 0 {
    return Err(Other("fork", program, -pid));
  }
  await_start(pid, status.r, program)?;
  let (stdout, stderr) = __proc_drain(out.r, err.r);
  let (code, signal) = wait_pid(pid);
  Ok((Output { stdout: stdout, stderr: stderr, status: code }, signal))
}

// The child: it moves its streams, and runs the program as `exec_or_fail`
// does. With no `err`, the child keeps the standard error of the parent. It
// does not return.
function __proc_child(paths: string[], argv: string[], envp: string[], dir: string, source: Reader, out: Writer, err: Option[Writer], status: Writer): () {
  let _ = source.dup_onto(0);
  let _ = out.dup_onto(1);
  if let Some(e) = err {
    let _ = e.dup_onto(2);
  }
  exec_or_fail(paths, argv, envp, dir, status);
}

// exec_or_fail runs the program in the child, with the environment `envp`
// and in the directory `dir`. An empty `dir` is the directory of the caller.
// When no path starts, the child sends the error. It does not return.
pub(package) function exec_or_fail(paths: string[], argv: string[], envp: string[], dir: string, status: Writer): () {
  if dir.len() > 0 {
    if let Err(e) = chdir(dir) {
      fail_child(status, "chdir", errno.of(e));
    }
  }
  fail_child(status, "exec", __proc_exec(paths, argv, envp));
}

// environment_with gives the environment of the caller with the entries
// of `more`. Each entry is NAME=value. An entry of `more` replaces the
// entry of the caller with the same name.
pub(package) function environment_with(more: string[]): string[] {
  let out: string[] = [];
  for entry in environ() {
    if !__proc_names(more, entry) {
      out = out.append(entry);
    }
  }
  out.concat(more)
}

// An entry of `entries` has the name of `entry`.
function __proc_names(entries: string[], entry: string): bool {
  let name = entry.split("=")[0] + "=";
  for e in entries {
    if e.starts_with(name) {
      return true;
    }
  }
  false
}

// fail_child sends the step that failed and its error number to the
// parent, and exits with 127. It does not return.
pub(package) function fail_child(status: Writer, step: string, code: i32): () {
  let _ = status.write_bytes([(code & 255) as u8, (code >> 8 & 255) as u8, (code >> 16 & 255) as u8, (code >> 24 & 255) as u8]);
  let _ = status.write(step);
  exit(127);
}

// await_start reads the pipe of the status to its end. It reaps a child
// that sent an error, and gives that error.
pub(package) function await_start(pid: i32, status: Reader, program: string): Result[(), IoError] {
  let failed = __proc_read_all(status);
  if failed.len() < 4 {
    return Ok(());
  }
  wait_pid(pid);
  let code = failed[0] as i32 | failed[1] as i32 << 8 | failed[2] as i32 << 16 | failed[3] as i32 << 24;
  // The child wrote the name of the step from a string of this program.
  Err(__proc_error(unsafe { string_from_bytes_range_unchecked(failed, 4, failed.len()) }, code, program))
}

// A successful exec never returns. Remember a permission error while
// searching, and report other errors (such as a bad executable format)
// immediately.
function __proc_exec(paths: string[], argv: string[], envp: string[]): i32 {
  let denied = false;
  let rc = errno.ENOENT;
  for path in paths {
    rc = -exec_as(path, argv, envp);
    if rc == errno.EACCES {
      denied = true;
    } else if rc != errno.ENOENT && rc != errno.ENOTDIR {
      return rc;
    }
  }
  if denied { errno.EACCES } else { rc }
}

// The bytes of a pipe up to its end.
function __proc_read_all(r: Reader): u8[] {
  let parts: u8[][] = [];
  while true {
    let Ok(chunk) = r.read_chunk_bytes(65536) else {
      break;
    };
    if chunk.len() == 0 {
      break;
    }
    parts = parts.append(chunk);
  }
  __proc_join(parts)
}

function __proc_join(parts: u8[][]): u8[] {
  let n = 0;
  for p in parts {
    n += p.len();
  }
  let out = __alloc_u8(n);
  let at = 0;
  for p in parts {
    for k in 0..p.len() {
      out = out.with(at + k, p[k]);
    }
    at += p.len();
  }
  out
}

// Reads both pipes to their end in the order that their data comes.
function __proc_drain(out: Reader, err: Reader): (u8[], u8[]) {
  let outs: u8[][] = [];
  let errs: u8[][] = [];
  let open = [true, true];
  while open[0] || open[1] {
    let k = __proc_ready(out.fd, err.fd, open);
    let chunk = if k == 0 { __proc_chunk(out) } else { __proc_chunk(err) };
    if chunk.len() == 0 {
      open = open.with(k, false);
    } else if k == 0 {
      outs = outs.append(chunk);
    } else {
      errs = errs.append(chunk);
    }
  }
  (__proc_join(outs), __proc_join(errs))
}

// The pipe to read next: 0 for the standard output and 1 for the standard
// error. `open` says which pipes have not ended.
function __proc_ready(out: i32, err: i32, open: bool[]): i32 {
  if !open[0] || !open[1] {
    return if open[0] { 0 } else { 1 };
  }
  let hit = poll([out, err], -1);
  if hit == 1 { 1 } else { 0 }
}

// The next bytes of a pipe, or none at its end or after an error.
function __proc_chunk(r: Reader): u8[] {
  match r.read_chunk_bytes(65536) {
    Ok(c) => c,
    Err(_) => [],
  }
}

// wait_pid waits for the child `pid`. It gives the exit code, or 128 and
// the number of the signal that stopped the child, and that number or zero.
pub(package) function wait_pid(pid: i32): (i32, i32) {
  let w = proc_waitpid_status(pid);
  while w == -4 {
    w = proc_waitpid_status(pid);
  }
  if w < 0 {
    return (127, 0);
  }
  let signal = w & 127;
  if signal == 0 { (w >> 8 & 255, 0) } else { (128 + signal, signal) }
}

// try_wait_pid gives the exit status of the child `pid` when it stopped,
// and None while it runs. The status is the exit code, or 128 and the
// number of the signal that stopped the child.
pub(package) function try_wait_pid(pid: i32): Option[i32] {
  let status = proc_waitpid_nohang(pid);
  if status == -1 {
    return None;
  }
  Some(if status < 0 { 127 } else { status })
}
```

### The child that runs beside the caller

The pipes close on `exec`, so the child holds only its own ends, and the end of the standard input of the child comes when the caller closes `stdin`.

```fern
<<the child that runs beside the caller>>=
// A child that `spawn` started: the caller writes to `stdin` and reads
// `stdout` while it runs.
pub struct Child { pid: i32, stdin: Writer, stdout: Reader }

// spawn starts `program` with the arguments `args` and pipes to its
// standard input and its standard output. The argument 0 of the child is
// `program`.
pub function spawn(program: string, args: string[]): Result[Child, IoError] {
  spawn_in(program, args, [], "")
}

// spawn_in is `spawn` for a child with more environment that starts in the
// directory `dir`. Each entry of `env` is NAME=value, and it replaces the
// entry of the caller with the same name. An empty `dir` is the directory
// of the caller.
pub function spawn_in(program: string, args: string[], env: string[], dir: string): Result[Child, IoError] {
  let paths = program_paths(program)?;
  let (input, output, status) = __proc_pipes()?;
  let pid = proc_fork();
  if pid == 0 {
    __proc_child(paths, [program].concat(args), environment_with(env), dir, input.r, output.w, None, status.w);
  }
  let _ = input.r.close();
  let _ = output.w.close();
  let _ = status.w.close();
  if pid < 0 {
    let _ = input.w.close();
    let _ = output.r.close();
    let _ = status.r.close();
    return Err(Other("fork", program, -pid));
  }
  let started = await_start(pid, status.r, program);
  let _ = status.r.close();
  if let Err(e) = started {
    let _ = input.w.close();
    let _ = output.r.close();
    return Err(e);
  }
  Ok(Child { pid: pid, stdin: input.w, stdout: output.r })
}

// finish closes the pipes of `c`, waits for it, and gives its exit status
// and the signal that stopped it, or zero.
pub function finish(own c: Child): (i32, i32) {
  let pid = c.pid;
  close(c);
  wait_pid(pid)
}

// wait waits for `c` with its pipes open, and gives the same values as
// `finish`.
pub function wait(c: Child): (i32, i32) {
  wait_pid(c.pid)
}

// close closes the pipes of a child that `wait` gave the status of.
pub function close(own c: Child): () {
  let _ = c.stdin.close();
  let _ = c.stdout.close();
}
```

### The control of a process

A program reaches these builtins only through this module. They are reserved for the standard library (E097).

A shell sends a signal to all processes of a group. A niceness is a number from -20 to 19. A process with a higher number gets less time from the processor.

An Android app that targets API 29 or later cannot call `exec` on a file that it wrote: the kernel gives `EACCES`. The dynamic loader of the system can start such a file, so `exec` and `exec_as` try `/system/bin/linker64 PATH ARGS` when the kernel refuses an executable ELF file. `run`, `spawn` and `std/pty` start their children in the same way. Each executable that Fern builds for Android has the tables that the loader asks for.

A core dump holds the memory of a process. `disable_dumps` calls `prctl(PR_SET_DUMPABLE, 0)` on Linux and Android, and sets the core size limit to zero on macOS.

```fern
<<the control of a process>>=
// A process with the id `pid` exists. The caller can have no permission to
// send a signal to it. A `pid` of zero or less gives false.
pub function is_alive(pid: i32): bool {
  process_alive(pid)
}

// Moves the process `pid` to the group `group`. Zero as `pid` is the
// caller, and zero as `group` is a group with the id of the process.
pub function set_group(pid: i32, group: i32): Result[(), IoError] {
  set_process_group(pid, group)
}

// The niceness of the caller.
pub function niceness(): i32 {
  priority()
}

// A value outside the range of the kernel becomes the nearest limit. Only a
// caller with privileges can decrease its niceness.
pub function set_niceness(value: i32): Result[(), IoError] {
  set_priority(value)
}

// The number of files that the caller can have open at the same time. A
// process without a limit gets the largest `i64`.
pub function max_open_files(): i64 {
  rlimit_nofile()
}

// A `Reader` for the descriptor `fd`, which a different part of the system
// opened: the parent of the process, or an app that gave a file. It reads from
// the current position of the descriptor, and its `close` closes `fd`.
pub function reader_on(fd: i32): Result[Reader, IoError] {
  reader_from_fd(fd)
}

// Makes a child that is a copy of the caller. It gives 0 in the child, the id
// of the child in the caller, or a negative error number.
pub function fork(): i32 {
  proc_fork()
}

// Replaces the caller with the program at `path`, whose argument 0 is `path`.
// It returns only when it fails, with a negative error number.
pub function exec(path: string, args: string[]): i32 {
  exec_as(path, [path].concat(args), environ())
}

// The same as `exec`, with all the arguments in `argv` and the environment in
// `envp`. Argument 0 is `path` when the loader of Android starts the program.
pub function exec_as(path: string, argv: string[], envp: string[]): i32 {
  let rc = proc_exec_as(path, argv, envp);
  if target_os() == "android" && rc == -errno.EACCES && __proc_is_program(path) {
    return proc_exec_as(LOADER, [LOADER, __proc_absolute(path)].concat(argv[1:]), envp);
  }
  rc
}

// The dynamic loader of a 64-bit Android.
const LOADER: string = "/system/bin/linker64";

// An ELF file that the system lets someone run.
function __proc_is_program(path: string): bool {
  let Ok(facts) = stat(path) else {
    return false;
  };
  if !facts.is_file || (facts.mode as i32 & 73) == 0 {
    return false;
  }
  let Ok(file) = open_reader(path) else {
    return false;
  };
  defer file.close();
  let Ok(head) = file.read_chunk_bytes(4) else {
    return false;
  };
  head == [127 as u8, 69, 76, 70]
}

// The loader refuses a relative path.
function __proc_absolute(path: string): string {
  if path.starts_with("/") {
    return path;
  }
  let Ok(here) = getcwd() else {
    return "/proc/self/cwd/" + path;
  };
  here + "/" + path
}

// Waits for the child `pid`, or for any child when `pid` is -1. The exit code,
// 128 and the number of the signal that stopped the child, or a negative error
// number.
pub function wait_code(pid: i32): i32 {
  proc_waitpid(pid)
}

// The same as `wait_code`, but it gives -1 at once when the child runs.
pub function wait_code_now(pid: i32): i32 {
  proc_waitpid_nohang(pid)
}

// Waits for the child `pid` and gives the status word of the kernel, or a
// negative error number.
pub function wait_status(pid: i32): i32 {
  proc_waitpid_status(pid)
}

// Waits for the next child that stops. The id is in the high 32 bits and the
// status word of the kernel is in the low 32 bits. A negative value is an error
// number.
pub function wait_any(): i64 {
  proc_wait_any()
}

// The same as `wait_any`, but it gives 0 at once when each child runs.
pub function wait_any_now(): i64 {
  proc_wait_any_nohang()
}

// Runs `program` with the arguments `args`, writes the text `input` to its
// standard input, and waits for it. The result has its output and its exit
// code as text and a number. The exit code is 127 when the program does not
// start.
pub function run_text(program: string, args: string[], input: string): ProcessResult {
  subprocess(program, args, input)
}

// The environment of the process, one "NAME=value" text for each entry.
pub function environment(): string[] {
  environ()
}

// A new pipe: its reader gives the bytes that its writer takes. The two ends
// close on `exec`.
pub function new_pipe(): Result[Pipe, IoError] {
  pipe()
}

// Replaces the arguments that `args()` gives from now on. A program that runs
// the `main` of a different program in the same process uses it.
pub function set_arguments(argv: string[]): () {
  set_args(argv);
}

// Keeps the caller out of a core dump. True when the kernel accepts it.
pub function disable_dumps(): bool {
  disable_core_dumps()
}
```
