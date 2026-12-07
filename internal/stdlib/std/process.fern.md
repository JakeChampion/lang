# Child processes with pipes

This module runs a program as a child process, and collects all of its standard output and its standard error.

## Model

`run` and `spawn` find the program in the directories of `PATH` when its name has no `/`. The child reads its standard input from a file, or from nothing. `run_with_reader` uses an already-open reader as the child’s standard input. The caller retains the reader and closes it. The parent reads the two pipes of the child with `poll`, so that a child that writes much to its standard error does not block. A program that does not start gives an `IoError`, and the parent knows it from a pipe that the `exec` closes.

## Contracts

`run` gives the bytes of the standard output and of the standard error, and the exit status: the exit code, or 128 and the number of the signal that stopped the child. It reads the pipes to their end, so the output has no limit of size. `run_with_signal` also returns the terminating signal number, or zero for an ordinary exit. This distinguishes an explicit exit code such as 137 from termination by signal 9. The function needs fork and exec, so it works only on a target with processes.

`spawn` starts a child that runs while the caller writes to its standard input and reads its standard output. The child shares the standard error of the caller. `finish` closes the two pipes and waits for the child, and gives the exit status and the terminating signal as `run_with_signal` does. `wait` waits with the pipes open, and `close` then closes them. A write to a child that has closed its standard input raises SIGPIPE unless the caller ignores that signal.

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
// standard output and its standard error.
import "std/string";
import "std/errno";

<<the search of the program>>

<<the run>>

<<the child that runs beside the caller>>
```

### The search of the program

```fern
<<the search of the program>>=
// The output of a child: its standard output, its standard error, and its
// exit status.
pub struct Output { stdout: u8[], stderr: u8[], status: i32 }

// Keep PATH order. An existing file may fail to execute, for example
// when its interpreter is missing. The child then tries the next entry.
function __proc_paths(name: string): Result[string[], IoError] {
  if (name == "") {
    return Err(NotFound(name));
  }
  if (__memchr(name, 47, 0) >= 0) {
    return Ok([name]);
  }
  let path = match (env("PATH")) { Some(p) => p, None => "/usr/bin:/bin" };
  let paths: string[] = [];
  for dir in path.split(":") {
    let candidate = (if (dir == "") { "." } else { dir }) + "/" + name;
    if (paths.len() == 0) {
      if let Err(NotFound(_)) = stat(candidate) {
        continue;
      }
    }
    paths = paths.append(candidate);
  }
  if (paths.len() == 0) {
    return Err(NotFound(name));
  }
  return Ok(paths);
}

// The error of the number `errno` that the child sends when its exec fails.
function __proc_error(errno: i32, path: string): IoError {
  return match (errno) {
    2 => NotFound(path),
    13 => PermissionDenied(path),
    _ => Other("exec", path, errno),
  };
}
```

### The run

The child moves the file to its standard input and the pipes to its standard output and its standard error, and then runs the program. The first argument of the program is `program` as the caller gives it, not the path that the search finds, and the program gets the environment of the caller. When `exec` fails, the child writes the error number to the pipe of the status, and it exits with 127. A successful `exec` closes that pipe, so the parent reads no byte from it.

```fern
<<the run>>=
// run runs `program` with the arguments `args`, and gives its output and
// its exit status. The standard input of the child is the file `input`, or
// /dev/null when `input` is "". The argument 0 of the child is `program`.
pub function run(program: string, args: string[], input: string): Result[Output, IoError] {
  let (output, _) = run_with_signal(program, args, input)?;
  return Ok(output);
}

pub function run_with_signal(program: string, args: string[], input: string): Result[(Output, i32), IoError] {
  let paths = __proc_paths(program)?;
  let source = open_reader(if (input == "") { "/dev/null" } else { input })?;
  defer source.close();
  return __proc_run(paths, program, args, source);
}

pub function run_with_reader(program: string, args: string[], source: Reader): Result[Output, IoError] {
  let (output, _) = __proc_run(__proc_paths(program)?, program, args, source)?;
  return Ok(output);
}

// Set up all three pipes, releasing any already opened if the next fails.
function __proc_pipes(): Result[(Pipe, Pipe, Pipe), IoError] {
  let out = pipe()?;
  match (pipe()) {
    Err(e) => {
      out.r.close();
      out.w.close();
      return Err(e);
    },
    Ok(err) => {
      match (pipe()) {
        Ok(status) => {
          return Ok((out, err, status));
        },
        Err(e) => {
          out.r.close();
          out.w.close();
          err.r.close();
          err.w.close();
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
  if (pid == 0) {
    __proc_child(paths, [program].concat(args), source, out.w, Some(err.w), status.w);
  }
  let _ = out.w.close();
  let _ = err.w.close();
  let _ = status.w.close();
  if (pid < 0) {
    return Err(Other("fork", program, -pid));
  }
  let failed = __proc_read_all(status.r);
  if (failed.len() >= 4) {
    __proc_wait(pid);
    return Err(__proc_error(failed[0] as i32 | failed[1] as i32 << 8 | failed[2] as i32 << 16 | failed[3] as i32 << 24, program));
  }
  let (stdout, stderr) = __proc_drain(out.r, err.r);
  let (code, signal) = __proc_wait(pid);
  return Ok((Output { stdout: stdout, stderr: stderr, status: code }, signal));
}

// The child: it moves its streams, and runs the program. With no `err`,
// the child keeps the standard error of the parent. It does not return.
function __proc_child(paths: string[], argv: string[], source: Reader, out: Writer, err: Option[Writer], status: Writer): void {
  let _ = source.dup_onto(0);
  let _ = out.dup_onto(1);
  if let Some(e) = err {
    let _ = e.dup_onto(2);
  }
  let rc = __proc_exec(paths, argv);
  let _ = status.write_bytes([(rc & 255) as u8, (rc >> 8 & 255) as u8, (rc >> 16 & 255) as u8, (rc >> 24 & 255) as u8]);
  exit(127);
}

// A successful exec never returns. Remember a permission error while
// searching, and report other errors (such as a bad executable format)
// immediately.
function __proc_exec(paths: string[], argv: string[]): i32 {
  let envp = environ();
  let denied = false;
  let rc = errno.ENOENT;
  for path in paths {
    rc = -proc_exec_as(path, argv, envp);
    if (rc == errno.EACCES) {
      denied = true;
    } else if (rc != errno.ENOENT && rc != errno.ENOTDIR) {
      return rc;
    }
  }
  return if (denied) { errno.EACCES } else { rc };
}

// The bytes of a pipe up to its end.
function __proc_read_all(r: Reader): u8[] {
  let parts: u8[][] = [];
  while (true) {
    let Ok(chunk) = r.read_chunk_bytes(65536) else {
      break;
    };
    if (chunk.len() == 0) {
      break;
    }
    parts = parts.append(chunk);
  }
  return __proc_join(parts);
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
  return out;
}

// Reads both pipes to their end in the order that their data comes.
function __proc_drain(out: Reader, err: Reader): (u8[], u8[]) {
  let outs: u8[][] = [];
  let errs: u8[][] = [];
  let open = [true, true];
  while (open[0] || open[1]) {
    let k = __proc_ready(out.fd, err.fd, open);
    let chunk = if (k == 0) { __proc_chunk(out) } else { __proc_chunk(err) };
    if (chunk.len() == 0) {
      open = open.with(k, false);
    } else if (k == 0) {
      outs = outs.append(chunk);
    } else {
      errs = errs.append(chunk);
    }
  }
  return (__proc_join(outs), __proc_join(errs));
}

// The pipe to read next: 0 for the standard output and 1 for the standard
// error. `open` says which pipes have not ended.
function __proc_ready(out: i32, err: i32, open: boolean[]): i32 {
  if (!open[0] || !open[1]) {
    return if (open[0]) { 0 } else { 1 };
  }
  let hit = poll([out, err], -1);
  return if (hit == 1) { 1 } else { 0 };
}

// The next bytes of a pipe, or none at its end or after an error.
function __proc_chunk(r: Reader): u8[] {
  return match (r.read_chunk_bytes(65536)) {
    Ok(c) => c,
    Err(_) => [],
  };
}

// Waits for the child, and gives its exit code, or 128 and the number of
// the signal that stopped it.
function __proc_wait(pid: i32): (i32, i32) {
  let w = proc_waitpid_status(pid);
  while (w == -4) {
    w = proc_waitpid_status(pid);
  }
  if (w < 0) {
    return (127, 0);
  }
  let signal = w & 127;
  return if (signal == 0) { (w >> 8 & 255, 0) } else { (128 + signal, signal) };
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
  let paths = __proc_paths(program)?;
  let (input, output, status) = __proc_pipes()?;
  let pid = proc_fork();
  if (pid == 0) {
    __proc_child(paths, [program].concat(args), input.r, output.w, None, status.w);
  }
  let _ = input.r.close();
  let _ = output.w.close();
  let _ = status.w.close();
  if (pid < 0) {
    let _ = input.w.close();
    let _ = output.r.close();
    let _ = status.r.close();
    return Err(Other("fork", program, -pid));
  }
  let failed = __proc_read_all(status.r);
  let _ = status.r.close();
  if (failed.len() >= 4) {
    let _ = input.w.close();
    let _ = output.r.close();
    __proc_wait(pid);
    return Err(__proc_error(failed[0] as i32 | failed[1] as i32 << 8 | failed[2] as i32 << 16 | failed[3] as i32 << 24, program));
  }
  return Ok(Child { pid: pid, stdin: input.w, stdout: output.r });
}

// finish closes the pipes of `c`, waits for it, and gives its exit status
// and the signal that stopped it, or zero.
pub function finish(own c: Child): (i32, i32) {
  let pid = c.pid;
  close(c);
  return __proc_wait(pid);
}

// wait waits for `c` with its pipes open, and gives the same values as
// `finish`.
pub function wait(c: Child): (i32, i32) {
  return __proc_wait(c.pid);
}

// close closes the pipes of a child that `wait` gave the status of.
pub function close(own c: Child): void {
  let _ = c.stdin.close();
  let _ = c.stdout.close();
}
```
