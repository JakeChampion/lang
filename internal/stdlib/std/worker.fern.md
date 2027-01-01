# Share-nothing workers

This module runs a closure as a worker and joins its result.

## Model

A worker owns its heap. A value crosses the worker boundary only by copy: the captures of the closure at `spawn`, and the result at `join`.
Both checkers admit only a send-safe value at the boundary (E100). A send-safe value is a scalar, a string, or a struct, enum, array, tuple or map of send-safe values.
A `Cell`, a function value, a `dyn` value, a view, a handle, a `@must_consume` value and a value with a `drop` are not send-safe.

A type parameter is send-safe when its bound names `Send`. The bound holds for every send-safe type argument (E021 otherwise).

Fern values are immutable, so a copied tree and a shared tree cannot be told apart by any accepted program. The copy is unobservable.

On Linux, Android and macOS a worker is a process. `spawn` maps a shared region and forks. The child adopts the region as its heap, runs the body, copies the result into the region, and exits. `join` waits for the child, copies the result into the parent heap, and removes the region.

Every other engine runs the worker on the `Inline` scheduler, which runs the body at `spawn`. That is one of the schedules a process can produce.

`spawn_on` runs a worker on a scheduler the program names, and `std/sim` is one: its seeded turns interleave the workers that park on its clock. The design is `docs/MULTICORE-RESEARCH.md`, and the shipped surface is `docs/WORKERS.md`.

## Contracts

`spawn` takes a `send` closure and returns a `Worker`. `spawn_on` takes a `Scheduler` and the closure.

A `Worker` is `@must_consume`: a program joins every worker it spawns (E067).
`join` consumes the worker and returns its result. A second join is refused (E051).
`outcome` is `join` for a worker that can end with no result: it returns `Joined` with the result, or `Ended` with the exit status.
`poll` never waits. It consumes the worker and returns `Finished` with the result, or `Running` with the worker, which the caller polls or joins later.
`end_fd` gives the worker back with a descriptor that an event loop can watch in place of a timed `poll`. The descriptor reports a hangup when the process of the worker ends. The worker owns the descriptor, and the call that takes the result closes it. It is -1 for a worker with no process, and when the kernel refused the pipe. Such a worker needs a timed `poll`.
`pid` gives the worker back with its process. It is `None` for a worker that ran in the process of the program.
`stop` ends a worker whose result the program does not need.
`wait_any` takes a list of workers and waits until one of them finishes. It returns the index of that worker in the list, its result, and the other workers in their order. A process worker wakes the call when it ends, so the call does not poll. The list must not be empty.
`pool` starts a set of workers that run one handler from bytes to bytes. Each worker of a pool is a process that stays up between inputs, so an input costs a copy through a pipe and not a fork. `submit` gives an input to an idle worker and returns a ticket, `wait_pool` returns the ticket and the output of the next input that finished, and `close` ends the workers, and a worker of a pool also ends with the program. On an engine with no processes, `submit` runs the handler before it returns.
`divide` divides the work items `0..count` between workers and the caller, and returns the result of each of them. Each item goes to the next worker that is free, so an item can take more time than another. A worker with a large item gives a part of it to a worker that is free with `offer`, and a worker without items takes such a part with `take`. On an engine with no processes, the caller does each item. `divide_outcomes` is `divide` for work that can exit: each result is an `Outcome`.
`service` starts one worker that keeps a state between requests. Its handler gives parts to the parent with `emit`, and the parent reads them with `poll`, `wait` or `wait_for` before the request ends. `cancel` asks the handler to stop, and `stop` ends the process. A service whose worker ends gives `Gone` with the end of the process, and the program goes on.
A worker that exits with a signal or without a result stops the program with exit 134. A call of `exit` in a worker body is such a worker. A body on the `Inline` scheduler runs in the process of the program, and the program stops the same way: `exit_status` gives each `exit` the status 134 while such a body runs. A native program takes that path when the kernel refuses the fork.
A process worker ends when its parent ends: it gets SIGTERM. On Linux and Android the kernel sends it. macOS has no such signal, so a watchdog process sends it. The watchdog waits for the exit of the parent or of the worker, with kqueue.

`parallel` says whether `spawn` runs a worker beside its caller. When it is false, `spawn` runs the body before it returns. A program that divides timed work between workers can then run that work in one worker. A fork that the kernel refuses still runs the body inline.

## Executable example

```fern test name=std-worker-example
import "std/worker";

function main(): i32 {
  let n = 20;
  let w = worker.spawn((): i32 => n + 1);
  if (w.join() != 21) { return 1; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<16 dependencies>>

<<2 pub struct Worker[T]>>

<<12 pub trait Send>>

<<3 pub function spawn[T: Send](send body: () => T): Worker[T]>>

<<15 pub function parallel(): bool>>

<<4 function __spawn_process[T: Send](own body: () => T): Worker[T]>>

<<14 function __stat_pid(of_parent: bool): i32>>

<<20 pub function (own w: Worker[T: Send]) outcome(): Outcome[T]>>

<<5 pub function (own w: Worker[T: Send]) join(): T>>

<<6 function __join_process[T: Send](own w: Worker[T], end: Option[child.Exit]): Outcome[T]>>

<<13 pub function (own w: Worker[T: Send]) poll(): Polled[T]>>

<<22 pub function (own w: Worker[T]) end_fd(): (Worker[T], i32)>>

<<23 pub function (own w: Worker[T]) pid(): (Worker[T], Option[child.Pid])>>

<<24 pub function (own w: Worker[T: Send]) stop(): ()>>

<<17 pub function wait_any[T: Send](own ws: Worker[T][]): Waited[T]>>

<<18 pub function pool(n: i32, send handler: (u8[]) => u8[]): Pool>>

<<21 pub function divide[T: Send](threads: i32, count: i32, send body: (Share) => T): T[]>>

<<19 pub function service[S](send start: () => own S, send handle: (own S, u8[], Outbox) => own S): Service>>

<<7 function __wait_worker(pid: child.Pid): Option[child.Exit]>>

<<8 function __adopt_region[T](root: usize): Option[T]>>

<<9 function __unmap_region(region: i64, size: i64, reaped: bool): ()>>

<<10 pub trait Scheduler>>

<<11 pub function spawn_on[T: Send](s: Scheduler, send body: () => T): Worker[T]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module runs a closure as a worker and joins its result.
//
// A value crosses the worker boundary only by copy, and only a send-safe
// value is admitted (E100). On Linux, Android and macOS a worker is a process that
// writes its result into a shared region. Every other engine runs the worker
// on a scheduler, and the default scheduler runs it inline.
```

### `2 pub struct Worker[T]`

A worker on a scheduler holds the scheduler and its index there. A process worker holds the `Pid` of its process and the region that process writes its result into. It also holds the read end of the pipe that reports the end of the process. The type is `@must_consume`, so a spawned worker is always joined.

```fern
<<2 pub struct Worker[T]>>=
/// A worker whose result `join` returns. Every worker is joined (E067).
@must_consume
pub opaque struct Worker[T] { sched: Option[dyn Scheduler], index: i32, pid: Option[child.Pid], region: i64, size: i64, ended: i32 }
```

### `3 pub function spawn[T: Send](send body: () => T): Worker[T]`

Runs `body` as a worker. The closure's captures cross the worker boundary, so they must be send-safe (E100). Its result crosses too, so `T` has the `Send` bound. A native Linux, Android or macOS program runs the worker as a process. Every other engine runs the body on the `Inline` scheduler before `spawn` returns. The interpreters map no region, so they take the inline path of `__spawn_process`.

```fern
<<3 pub function spawn[T: Send](send body: () => T): Worker[T]>>=
/// Runs `body` as a worker and returns the handle that `join` takes.
pub function spawn[T: Send](send body: () => T): Worker[T] {
  // The child makes no call into a C library or into the Java runtime of an
  // app. The test of target_os folds, so wasm keeps no process path.
  if target_os() == "linux" || target_os() == "android" || target_os() == "darwin" {
    return __spawn_process(body);
  }
  __spawn_on(inline(), body)
}
```

### `15 pub function parallel(): bool`

A worker runs beside its caller on the engines that `spawn` gives a process. The interpreters map no region, so the test maps a small region and removes it again.

```fern
<<15 pub function parallel(): bool>>=
/// Whether `spawn` runs a worker beside its caller. When it is false, `spawn` runs the body before it returns.
pub function parallel(): bool {
  if target_os() == "linux" || target_os() == "android" || target_os() == "darwin" {
    let size = 65536i64;
    let region = 0i64;
    unsafe {
      region = __worker_region(size);
    }
    if region > 0i64 {
      __unmap_region(region, size, false);
      return true;
    }
  }
  false
}
```

### `4 function __spawn_process[T: Send](own body: () => T): Worker[T]`

The parent makes a pipe before the fork and closes the write end after it. Thus only the process of the worker holds a write end. The read end reports a hangup when that process ends. A worker that the parent starts later gets a copy of the read end only.

The region is a shared anonymous mapping that the fork inherits at the same address. Its header holds the result address and the leak-check counters. The child runs the body in its private heap. It adopts the shared region only for the result copy. A fork that the kernel refuses runs the body inline.

The child copies its result, because a box the body built can point at a box the parent owns. The copy is wrapped in `Some`, so a scalar result crosses as a box too. The heap adoption clears the free lists before the copy. Thus every copied box lies inside the shared region. The child exits through `__worker_exit`, so neither the leak census nor the parent's at-exit work runs twice.

```fern
<<4 function __spawn_process[T: Send](own body: () => T): Worker[T]>>=
function __spawn_process[T: Send](own body: () => T): Worker[T] {
  match __fork_worker(body) {
    Some(w) => {
      return w;
    },
    None => {
      return __spawn_on(inline(), body);
    }
  }
}

// A process that runs `body`, or None when the kernel refuses the region or
// the fork.
function __fork_worker[T: Send](body: () => T): Option[Worker[T]] {
  let size = 4294967296i64;
  let region = 0i64;
  unsafe {
    region = __worker_region(size);
  }
  if region <= 0i64 {
    return None;
  }
  let parent = __stat_pid(false);
  let (ended, open) = __end_pipe();
  let forked = child.fork();
  if let Ok(child.InChild) = forked {
    __run_worker(region, size, parent, body);
  }
  let Ok(child.InParent(pid)) = forked else {
    __close_end(ended);
    __close_end(open);
    __unmap_region(region, size, false);
    return None;
  };
  __close_end(open);
  Some(Worker { sched: None, index: 0, pid: Some(pid), region: region, size: size, ended: ended })
}

// Runs `body` in the worker, leaves its result in the region, and ends the
// process.
function __run_worker[T: Send](region: i64, size: i64, parent: i32, body: () => T): () {
  unsafe {
    if __orphaned(parent) {
      __worker_exit(region, 0 as usize);
    }
    let out = body();
    __heap_adopt(region + 64i64, region + size);
    let root = __send_root(__send_copy(Some(out)));
    __worker_exit(region, root);
  }
}

// Links the worker that calls this to its parent `parent`, and tells whether
// the parent ended before the link. The worker ends when its parent ends, so
// no worker runs detached: Linux sends the signal, and on macOS a watchdog
// process sends it. `parent` is not positive when the host does not tell it.
function __orphaned(parent: i32): bool {
  let link = reactor.Reactor { token: -1 }.watch_parent();
  if let Err(e) = link {
    if errno.of(e) == errno.ESRCH {
      return true;
    }
  }
  let now = __stat_pid(true);
  parent > 0 && now > 0 && now != parent
}

// The two descriptors of a new pipe, the read end first, or -1 for each
// when the kernel refuses the pipe.
function __end_pipe(): (i32, i32) {
  match pipe() {
    Ok(p) => {
      return (p.r.fd, p.w.fd);
    },
    Err(_) => {
      return (-1, -1);
    }
  }
}

function __close_end(fd: i32): () {
  if fd >= 0 {
    unsafe {
      __fd_close(fd);
    }
  }
}
```

### `14 function __stat_pid(of_parent: bool): i32`

`/proc/self/stat` starts with the pid, the command name in parentheses, the state and the pid of the parent. The command name can hold a space or a parenthesis, so the fields after it start at the last `)`. The answer is 0 when the file cannot be read, and for a field that an emulator leaves at 0.

```fern
<<14 function __stat_pid(of_parent: bool): i32>>=
function __stat_pid(of_parent: bool): i32 {
  let stat = "";
  match read_file("/proc/self/stat") {
    Ok(text) => {
      stat = text;
    },
    Err(_) => {
      return 0;
    }
  }
  if !of_parent {
    return __number_at(stat, 0);
  }
  let close = -1;
  for i in 0..stat.len() {
    if stat[i] == b')' {
      close = i;
    }
  }
  if close < 0 {
    return 0;
  }
  // After the name: a space, the state letter and a space.
  __number_at(stat, close + 4)
}

// The decimal number that starts at `at`, or 0.
function __number_at(text: string, at: i32): i32 {
  let n = 0;
  let i = at;
  while i >= 0 && i < text.len() && text[i] >= b'0' && text[i] <= b'9' {
    n = n * 10 + (text[i] - b'0') as i32;
    i += 1;
  }
  n
}
```

### `5 pub function (own w: Worker[T: Send]) join(): T`

Waits for the worker and returns its result. The call consumes the worker. A worker on a scheduler runs the scheduler until its result is there. A process worker returns a copy in the parent heap after the parent removes the shared region.

```fern
<<5 pub function (own w: Worker[T: Send]) join(): T>>=
/// Returns the worker's result. The worker is consumed.
pub function (own w: Worker[T: Send]) join(): T {
  match w.sched {
    Some(s) => {
      let out: T = __join_scheduled(s, w.index);
      return out;
    },
    None => {}
  }
  if target_os() == "linux" || target_os() == "android" || target_os() == "darwin" {
    if let Some(pid) = w.pid {
      return __result(__join_process(w, __wait_worker(pid)));
    }
  }
  eprint("worker: a worker without a scheduler on this target");
  exit(134);
}

function __join_scheduled[T](s: dyn Scheduler, index: i32): T {
  let got: Option[T] = __adopt_region(s.finish(index));
  match got {
    Some(x) => {
      return x;
    },
    None => {
      eprint("worker: the worker wrote no result");
      exit(134);
    }
  }
}
```

### `6 function __join_process[T: Send](own w: Worker[T], end: Option[child.Exit]): Outcome[T]`

Copies the result of a process that ended into the parent heap. The system can lose the end of a process, and `end` is then `None`. The region tells in that case whether the process wrote its result. The original tree leaves the worker region through bulk reclamation. It never enters the parent's free lists. Only a native Linux, Android or macOS program reaches this function.

```fern
<<6 function __join_process[T: Send](own w: Worker[T], end: Option[child.Exit]): Outcome[T]>>=
function __join_process[T: Send](own w: Worker[T], end: Option[child.Exit]): Outcome[T] {
  __close_end(w.ended);
  if let Some(e) = end {
    if e.code() != 0 {
      __unmap_region(w.region, w.size, false);
      return Ended(end);
    }
  }
  unsafe {
    let root: usize = __worker_reap(w.region);
    if root == 0 {
      __unmap_region(w.region, w.size, false);
      return Ended(end);
    }
    let v: Option[T] = __adopt_region(root);
    let copied: Option[T] = __send_copy(v);
    __send_root(v);
    __unmap_region(w.region, w.size, true);
    match copied {
      Some(x) => Joined(x),
      None => Ended(end),
    }
  }
}

// The result of a worker that must have one.
function __result[T](o: Outcome[T]): T {
  match o {
    Joined(x) => {
      return x;
    },
    Ended(end) => {
      eprint("worker: the worker " + match end {
        Some(e) => "exited with status " + e.code().to_string() + " and no result",
        None => "ended with no result",
      });
      exit(134);
    }
  }
}
```

### `20 pub function (own w: Worker[T: Send]) outcome(): Outcome[T]`

`join` stops the program when the worker ended with no result. A program that gives work to a worker which can report an error and exit needs the status of that exit instead. The worker already wrote its message, so the program can stop with the same status.

```fern
<<20 pub function (own w: Worker[T: Send]) outcome(): Outcome[T]>>=
/// How a worker ended: with a result, or with no result and the end of its
/// process. The end is None when the system did not keep it, because the
/// program ignores the signal of a child or waited for each child.
pub enum Outcome[T] { Joined(T), Ended(Option[child.Exit]) }

/// The exit status for a program that stops because its worker ended with no
/// result.
pub function end_status(end: Option[child.Exit]): i32 {
  match end {
    Some(e) => e.code(),
    None => 134,
  }
}

/// Waits for the worker and returns its result, or the end of a worker that
/// has no result. The worker is consumed.
pub function (own w: Worker[T: Send]) outcome(): Outcome[T] {
  if target_os() == "linux" || target_os() == "android" || target_os() == "darwin" {
    if let Some(pid) = w.pid {
      return __join_process(w, __wait_worker(pid));
    }
  }
  Joined(w.join())
}
```

### `13 pub function (own w: Worker[T: Send]) poll(): Polled[T]`

An event loop cannot wait in `join`, so it polls. A process worker that still runs comes back as `Running`. A worker on a scheduler has no process, and `poll` joins it: the scheduler has no state that tells a running worker from a finished one.

```fern
<<13 pub function (own w: Worker[T: Send]) poll(): Polled[T]>>=
/// A worker that `poll` found finished, with its result, or still running.
pub enum Polled[T] { Finished(T), Running(Worker[T]) }

/// Returns `Finished` with the result of a finished worker, or `Running` with
/// the worker. It does not wait. The call consumes the worker.
pub function (own w: Worker[T: Send]) poll(): Polled[T] {
  if target_os() == "linux" || target_os() == "android" || target_os() == "darwin" {
    if let Some(pid) = w.pid {
      return match child.try_wait(pid) {
        Ok(None()) => Running(w),
        Ok(Some(end)) => Finished(__result(__join_process(w, Some(end)))),
        Err(_) => Finished(__result(__join_process(w, None))),
      };
    }
  }
  Finished(w.join())
}
```

### `22 pub function (own w: Worker[T]) end_fd(): (Worker[T], i32)`

A `Worker` is `@must_consume`, so each call takes it. The call gives the worker back with the descriptor.

An event loop that watches this descriptor needs no timer for the worker. The kernel closes the write end of the pipe when the process ends, a short time before `poll` can find the exit status. Thus a `poll` immediately after the hangup can give `Running`, and the loop then watches the descriptor again.

```fern
<<22 pub function (own w: Worker[T]) end_fd(): (Worker[T], i32)>>=
/// The worker, and a descriptor that reports a hangup when the process of
/// the worker ends, or -1 for a worker with no such descriptor. The worker
/// owns it: `join`, `outcome` and a `poll` that gives `Finished` close it.
pub function (own w: Worker[T]) end_fd(): (Worker[T], i32) {
  let fd = w.ended;
  (w, fd)
}
```

### `23 pub function (own w: Worker[T]) pid(): (Worker[T], Option[child.Pid])`

```fern
<<23 pub function (own w: Worker[T]) pid(): (Worker[T], Option[child.Pid])>>=
/// The worker, and its process. None for a worker that ran in
/// the process of the program.
pub function (own w: Worker[T]) pid(): (Worker[T], Option[child.Pid]) {
  let pid = w.pid;
  (w, pid)
}
```

### `16 dependencies`

`wait_any` sleeps on the exit signal of a child with the driver of `std/async`.

```fern
<<16 dependencies>>=
import "std/async";
import "std/errno";
import "std/process/child";
import "std/reactor";
import "std/result";
import "std/signal";
```

### `24 pub function (own w: Worker[T: Send]) stop(): ()`

A caller that no longer needs the result of a worker stops it. The workers that this worker started end with it. A worker with no process has its result when `spawn` returns, or is on a scheduler, and `stop` joins it.

```fern
<<24 pub function (own w: Worker[T: Send]) stop(): ()>>=
/// Ends the worker, and drops its result. The worker is consumed.
pub function (own w: Worker[T: Send]) stop(): () {
  if target_os() == "linux" || target_os() == "android" || target_os() == "darwin" {
    if let Some(pid) = w.pid {
      let _ = signal.send(pid, signal.SIGKILL);
      let _ = __wait_worker(pid);
      __close_end(w.ended);
      __unmap_region(w.region, w.size, false);
      return;
    }
  }
  let _ = w.join();
}
```

### `17 pub function wait_any[T: Send](own ws: Worker[T][]): Waited[T]`

A program that keeps more workers than it joins at one time gets the first one that finishes. Each scan polls the workers in their order and stops at the first one that finished. The others stay as they are, so a later call returns them.

When no worker finished, the call watches the exit signal of a child, scans again, and then waits for the signal. The watch starts before the second scan, so a worker that ends after that scan leaves the signal pending, and the wait returns. A signal of another child only starts one more scan. The system sends no signal for a child to a program that ignores it, so the call gives the signal its default action during the wait. Where the driver cannot watch the signal, the call joins the first worker. On the `Inline` scheduler each worker has finished at `spawn`, so the first scan finds one.

```fern
<<17 pub function wait_any[T: Send](own ws: Worker[T][]): Waited[T]>>=
/// The worker that `wait_any` found finished: its index in the list, its
/// result, and the other workers of the list in their order.
pub struct Waited[T] { index: i32, value: T, rest: Worker[T][] }

/// Waits until one of `ws` finishes, and returns its index, its result and
/// the other workers. The list must not be empty.
pub function wait_any[T: Send](own ws: Worker[T][]): Waited[T] {
  if ws.len() == 0 {
    eprint("worker: wait_any of no workers");
    exit(134);
  }
  let (found, value, rest) = __scan(ws);
  if found >= 0 {
    return __waited(found, value, rest);
  }
  if target_os() == "linux" || target_os() == "android" || target_os() == "darwin" {
    let drv = async.real_driver();
    let sig = signal.sigchld();
    let ignored = signal.stop_ignoring(sig);
    if drv.watch_signal(sig).is_ok() {
      let (f, v, r) = __wait_signal(drv, rest);
      drv.unwatch_signal(sig);
      drv.close();
      if ignored {
        let _ = signal.ignore(sig);
      }
      return __waited(f, v, r);
    }
    drv.close();
    if ignored {
      let _ = signal.ignore(sig);
    }
  }
  __join_first(rest)
}

function __waited[T](found: i32, own value: Option[T], own rest: Worker[T][]): Waited[T] {
  let Some(v) = value else {
    exit(134);
  };
  Waited { index: found, value: v, rest: rest }
}

// Scans, and waits for the signal between two scans, until one worker
// finished. Each wait ends at the exit of a child.
function __wait_signal[T: Send](drv: async.RealDriver, own ws: Worker[T][]): (i32, Option[T], Worker[T][]) {
  let (found, value, rest) = __scan(ws);
  if found >= 0 {
    return (found, value, rest);
  }
  let _ = drv.wait(1, None);
  __wait_signal(drv, rest)
}

// Polls the workers in their order up to the first one that finished: its
// index or -1, its result, and the other workers.
function __scan[T: Send](own ws: Worker[T][]): (i32, Option[T], Worker[T][]) {
  let rest: Worker[T][] = [];
  let found = -1;
  let value: Option[T] = None;
  let k = 0;
  for w in ws {
    if found >= 0 {
      rest = rest.append(w);
    } else {
      match w.poll() {
        Finished(v) => {
          found = k;
          value = Some(v);
        },
        Running(still) => {
          rest = rest.append(still);
        }
      }
    }
    k += 1;
  }
  (found, value, rest)
}

function __join_first[T: Send](own ws: Worker[T][]): Waited[T] {
  let rest: Worker[T][] = [];
  let value: Option[T] = None;
  for w in ws {
    if value.is_none() {
      value = Some(w.join());
    } else {
      rest = rest.append(w);
    }
  }
  let Some(v) = value else {
    exit(134);
  };
  Waited { index: 0, value: v, rest: rest }
}
```

### `18 pub function pool(n: i32, send handler: (u8[]) => u8[]): Pool`

A pool keeps one pipe to each worker and one pipe back. A message on a pipe is its length in 8 bytes, little-endian, and then its bytes. A worker reads an input, runs the handler, and writes the output. A length of -1 is the end message, and the worker ends when it reads it.

A worker that starts later inherits a copy of each pipe of the parent. So the input pipe of a worker can stay open after the parent closes it, and `close` cannot use the end of the pipe. It sends the end message. Then it reads the output pipe to its end, because the worker can wait there to write its last output. Only the worker has the write end of that pipe. A worker also ends when its parent ends, as a worker of `spawn` does.

The parent gives an input only to an idle worker, and a worker writes its output only after it has read all of its input. So the parent cannot wait on a worker that waits on the parent.

```fern
<<18 pub function pool(n: i32, send handler: (u8[]) => u8[]): Pool>>=
/// Workers that run one handler from bytes to bytes. Each input that
/// `submit` gives gets a ticket, and `wait_pool` returns its output. A
/// worker of a pool ends at `close`, or when the program ends.
pub struct Pool { pids: child.Pid[], tos: Writer[], froms: Reader[], busy: Option[Ticket][], next: i32, handler: (u8[]) => u8[], done_tickets: Ticket[], done: u8[][] }

/// The name of one input of a pool. `number` is 0 for the first input that
/// `submit` takes, and 1 more for each input after it.
pub struct Ticket { number: i32 }

/// Starts `n` workers that run `handler`. On an engine with no processes,
/// the pool has no worker and `submit` runs the handler itself.
pub function pool(n: i32, send handler: (u8[]) => u8[]): Pool {
  let p = Pool { pids: [], tos: [], froms: [], busy: [], next: 0, handler: handler, done_tickets: [], done: [] };
  if !(target_os() == "linux" || target_os() == "android" || target_os() == "darwin") {
    return p;
  }
  for k in 0..n {
    let handler = p.handler;
    match __pool_spawn((from: Reader, to: Writer): () => __pool_serve(from, to, handler)) {
      Some(slot) => {
        p = Pool { ...p, pids: p.pids.append(slot.pid), tos: p.tos.append(slot.to), froms: p.froms.append(slot.from), busy: p.busy.append(None) };
      },
      None => {
        return p;
      }
    }
  }
  p
}

struct __Slot { pid: child.Pid, to: Writer, from: Reader }

// A new worker process that runs `serve` on its two pipes.
function __pool_spawn(serve: (Reader, Writer) => ()): Option[__Slot] {
  match pipe() {
    Ok(job) => {
      match pipe() {
        Ok(res) => {
          return __pool_fork(job.r, job.w, res.r, res.w, serve);
        },
        Err(_) => {
          let _ = job.r.close();
          let _ = job.w.close();
          return None;
        }
      }
    },
    Err(_) => {
      return None;
    }
  }
}

// The worker reads `jr` and writes `rw`. The parent keeps `jw` and `rr`.
function __pool_fork(own jr: Reader, own jw: Writer, own rr: Reader, own rw: Writer, serve: (Reader, Writer) => ()): Option[__Slot] {
  let region = 0i64;
  unsafe {
    region = __worker_region(4096i64);
  }
  let parent = __stat_pid(false);
  let forked = if region > 0i64 { child.fork() } else { Err(Unsupported) };
  if let Ok(child.InChild) = forked {
    unsafe {
      __fd_close(jw.fd);
      __fd_close(rr.fd);
    }
    if !__orphaned(parent) {
      serve(jr, rw);
    }
    unsafe {
      __worker_exit(region, 0 as usize);
    }
    return None;
  }
  if region > 0i64 {
    __unmap_region(region, 4096i64, false);
  }
  let _ = jr.close();
  let _ = rw.close();
  let Ok(child.InParent(pid)) = forked else {
    let _ = jw.close();
    let _ = rr.close();
    return None;
  };
  Some(__Slot { pid: pid, to: jw, from: rr })
}

// The loop of a worker of a pool: an input, the handler, an output, until
// the end message.
function __pool_serve(from: Reader, to: Writer, handler: (u8[]) => u8[]): () {
  while true {
    let Some(input) = __pool_read(from) else {
      return;
    };
    if !__pool_write(to, handler(input)) {
      return;
    }
  }
}

/// The number of workers of the pool that have no input. A pool with no
/// worker is always idle.
pub function (p: Pool) idle(): i32 {
  if p.pids.len() == 0 {
    return 1;
  }
  let n = 0;
  for t in p.busy {
    if t.is_none() {
      n += 1;
    }
  }
  n
}

/// The number of inputs that the pool has and that `wait_pool` has not
/// returned.
pub function (p: Pool) pending(): i32 {
  let n = p.done.len();
  for t in p.busy {
    if t.is_some() {
      n += 1;
    }
  }
  n
}

/// Gives `input` to an idle worker and returns the pool and the ticket of
/// the input. The pool must have an idle worker.
pub function submit(own p: Pool, own input: u8[]): (Pool, Ticket) {
  let ticket = Ticket { number: p.next };
  if p.pids.len() == 0 {
    let out = p.handler(input);
    return (Pool { ...p, next: ticket.number + 1, done_tickets: p.done_tickets.append(ticket), done: p.done.append(out) }, ticket);
  }
  for k in 0..p.busy.len() {
    if p.busy[k].is_none() {
      if !__pool_write(p.tos[k], input) {
        eprint("worker: a worker of a pool ended");
        exit(134);
      }
      return (Pool { ...p, next: ticket.number + 1, busy: p.busy.with(k, Some(ticket)) }, ticket);
    }
  }
  eprint("worker: submit to a pool with no idle worker");
  exit(134);
}

/// Waits until an input of the pool finishes, and returns the pool, the
/// ticket of the input and its output. The pool must have an input.
pub function wait_pool(own p: Pool): (Pool, Ticket, u8[]) {
  if p.done.len() > 0 {
    let out = p.done[0];
    let ticket = p.done_tickets[0];
    return (Pool { ...p, done_tickets: p.done_tickets.drop(1), done: p.done.drop(1) }, ticket, out);
  }
  let fds: i32[] = [];
  let slots: (i32, Ticket)[] = [];
  for k in 0..p.busy.len() {
    if let Some(ticket) = p.busy[k] {
      fds = fds.append(p.froms[k].fd);
      slots = slots.append((k, ticket));
    }
  }
  if fds.len() == 0 {
    eprint("worker: wait_pool of a pool with no input");
    exit(134);
  }
  let hit = poll(fds, -1);
  while hit < 0 {
    hit = poll(fds, -1);
  }
  let (k, ticket) = slots[hit];
  let Some(out) = __pool_read(p.froms[k]) else {
    eprint("worker: a worker of a pool ended");
    exit(134);
  };
  (Pool { ...p, busy: p.busy.with(k, None) }, ticket, out)
}

/// Ends the workers of the pool and waits for each of them.
pub function close(own p: Pool): () {
  for w in p.tos {
    let _ = __pool_head(w, -1i64);
    let _ = w.close();
  }
  for r in p.froms {
    __pool_drain(r);
    let _ = r.close();
  }
  for pid in p.pids {
    let _ = __wait_worker(pid);
  }
}

// Reads the output pipe of a worker to its end, which is the exit of the
// worker.
function __pool_drain(r: Reader): () {
  while __pool_read(r).is_some() {}
}

// A message of the pipe `fd`: its length in 8 bytes, then its bytes. None
// at the end message and at the end of the pipe.
function __pool_read(r: Reader): Option[u8[]] {
  let n = __pool_number(r)?;
  if n < 0i64 { None } else { __pool_read_n(r, n as i32) }
}

// The number that `__pool_head` wrote.
function __pool_number(r: Reader): Option[i64] {
  let head = __pool_read_n(r, 8)?;
  let n = 0i64;
  for k in 0..8 {
    n |= head[k] as i64 << (8 * k) as i64;
  }
  Some(n)
}

// A read asks for at most the 64 KiB of a pipe. A read allocates a box of the
// size it asks for, and a larger request on each short read would leave a box
// of each large size class on the free lists.
function __pool_chunk(n: i32): i32 {
  if n > 65536 {
    return 65536;
  }
  n
}

function __pool_read_n(r: Reader, n: i32): Option[u8[]] {
  if n == 0 {
    return Some([]);
  }
  let Ok(first) = r.read_chunk_bytes(__pool_chunk(n)) else {
    return None;
  };
  if first.len() == n {
    return Some(first);
  }
  if first.len() == 0 {
    return None;
  }
  let got = first.len();
  let out = __bytes_into(__alloc_u8(n), 0, first, 0, got);
  while got < n {
    let Ok(chunk) = r.read_chunk_bytes(__pool_chunk(n - got)) else {
      return None;
    };
    if chunk.len() == 0 {
      return None;
    }
    out = __bytes_into(out, got, chunk, 0, chunk.len());
    got += chunk.len();
  }
  Some(out)
}

function __pool_write(w: Writer, bytes: u8[]): bool {
  __pool_head(w, bytes.len() as i64) && w.write_bytes(bytes).is_ok()
}

// The length `n` of a message, or -1 for the end message.
function __pool_head(w: Writer, n: i64): bool {
  let head: u8[] = [];
  for k in 0..8 {
    head = head.append((n >> (8 * k) as i64 & 255i64) as u8);
  }
  w.write_bytes(head).is_ok()
}
```

### `21 pub function divide[T: Send](threads: i32, count: i32, send body: (Share) => T): T[]`

A program cannot know which item takes the most time, so the workers take the items as they go. The caller writes a ticket for each item to a pipe and closes its end. Each worker reads the next ticket, and a read of a pipe gives a ticket to one reader only. A ticket stands for more than one item when there are many items, so that all the tickets fit in the smallest pipe and the caller cannot wait on it.

One item can still take more time than all the others. So a worker can give a part of its item to a second pipe with `offer`. Each part is a record of one size, because the write and the read of such a record are not divided. The write does not wait: when no worker is free, the pipe fills, and the worker keeps its work.

A worker that calls `take` closes its end of the second pipe for writing, so it makes no more offers. When each worker has done this, the pipe is at its end, and `take` gives `None` to all. No worker waits for a part that cannot come.

When the kernel refuses a fork, the workers that started and the caller do all the items.

```fern
<<21 pub function divide[T: Send](threads: i32, count: i32, send body: (Share) => T): T[]>>=
/// The items of `divide` that one worker takes, and the parts that workers
/// give to each other.
pub struct Share { tickets: Option[Reader], parts: Option[__Link], step: i32, count: i32, at: Cell[i32], end: Cell[i32], gives: Cell[bool] }

/// The bytes that one offer can hold.
pub const OFFER_BYTES: i32 = 510;

const __OFFER_RECORD: i32 = 512;

const __TICKETS: i32 = 2048;

/// The next item that no worker has, or None when each item has a worker.
pub function (s: Share) next(): Option[i32] {
  let at = s.at.get();
  if at < s.end.get() {
    s.at.set(at + 1);
    return Some(at);
  }
  let Some(r) = s.tickets else {
    return None;
  };
  let Ok(ticket) = r.read_chunk_bytes(2) else {
    return None;
  };
  if ticket.len() < 2 {
    return None;
  }
  let first = (ticket[0] as i32 | ticket[1] as i32 << 8) * s.step;
  s.at.set(first + 1);
  s.end.set((first + s.step).min(s.count));
  Some(first)
}

/// Gives `part` to a worker that has no items. Returns false when the caller
/// must do the part itself: too many parts wait, the part is longer than
/// `OFFER_BYTES`, or the caller has called `take`.
pub function (s: Share) offer(part: u8[]): bool {
  let n = part.len();
  if !s.gives.get() || n > OFFER_BYTES {
    return false;
  }
  let Some(l) = s.parts else {
    return false;
  };
  let record = __bytes_into(__alloc_u8(__OFFER_RECORD), 2, part, 0, n);
  record = record.with(0, (n & 255) as u8).with(1, (n >> 8) as u8);
  l.to.write_bytes(record).is_ok()
}

/// The next part that a worker gave, or None when no part can come. It waits
/// while a worker can still make an offer. After the first call, the caller
/// makes no offers, so call it when `next` gives None.
pub function (s: Share) take(): Option[u8[]] {
  let Some(l) = s.parts else {
    return None;
  };
  s.__stop_offers();
  let Ok(record) = l.from.read_chunk_bytes(__OFFER_RECORD) else {
    return None;
  };
  if record.len() < __OFFER_RECORD {
    return None;
  }
  let n = record[0] as i32 | record[1] as i32 << 8;
  Some(__bytes_into(__alloc_u8(n), 0, record, 2, n))
}

function (s: Share) __stop_offers(): () {
  if let Some(l) = s.parts {
    if s.gives.get() {
      s.gives.set(false);
      unsafe {
        __fd_close(l.to.fd);
      }
    }
  }
}

/// Runs `body` in at most `threads` processes, of which one is the caller,
/// and returns the result of each. Each `body` takes items of `0..count` from
/// its `Share` until there are none. The results have no order that a program
/// can use.
pub function divide[T: Send](threads: i32, count: i32, send body: (Share) => T): T[] {
  let out: T[] = [];
  for o in divide_outcomes(threads, count, body) {
    out = out.append(__result(o));
  }
  out
}

/// `divide` for a `body` that can end its process: a worker that exits gives
/// `Ended` with its end, and the items that it did have no result.
pub function divide_outcomes[T: Send](threads: i32, count: i32, send body: (Share) => T): Outcome[T][] {
  let n = threads.min(count);
  if target_os() == "linux" || target_os() == "android" || target_os() == "darwin" {
    if n > 1 {
      if let Some(s) = __shared(count) {
        return __divide_from(n - 1, s, body);
      }
    }
  }
  [Joined(body(Share { tickets: None, parts: None, step: 1, count: count, at: cell_new(0), end: cell_new(count), gives: cell_new(false) }))]
}

// The tickets of `count` items in a pipe, and a pipe for the offers. None
// on an engine with no processes.
function __shared(count: i32): Option[Share] {
  if !parallel() {
    return None;
  }
  let Ok(tickets) = pipe() else {
    return None;
  };
  let Ok(parts) = pipe() else {
    let _ = tickets.r.close();
    let _ = tickets.w.close();
    return None;
  };
  let step = (count + __TICKETS - 1) / __TICKETS;
  let bytes: u8[] = [];
  for k in 0..(count + step - 1) / step {
    bytes = bytes.append((k & 255) as u8).append((k >> 8) as u8);
  }
  let wrote = tickets.w.write_bytes(bytes);
  let _ = tickets.w.close();
  if wrote.is_err() || parts.w.set_nonblocking(true).is_err() {
    let _ = tickets.r.close();
    let _ = parts.r.close();
    let _ = parts.w.close();
    return None;
  }
  Some(Share {
    tickets: Some(tickets.r), parts: Some(__Link { to: parts.w, from: parts.r }), step: step, count: count, at: cell_new(0), end: cell_new(0),
    gives: cell_new(true),
  })
}

// Starts `more` workers and runs `body` in the caller after the last one.
function __divide_from[T: Send](more: i32, s: Share, body: (Share) => T): Outcome[T][] {
  if more > 0 {
    if let Some(w) = __fork_worker((): T => body(s)) {
      let rest = __divide_from(more - 1, s, body);
      return rest.append(w.outcome());
    }
  }
  let own_result = body(s);
  s.__stop_offers();
  unsafe {
    if let Some(r) = s.tickets {
      __fd_close(r.fd);
    }
    if let Some(l) = s.parts {
      __fd_close(l.from.fd);
    }
  }
  [Joined(own_result)]
}
```

### `19 pub function service[S](send start: () => own S, send handle: (own S, u8[], Outbox) => own S): Service`

A service is one worker process that keeps a state. `start` makes the state one time, in the worker. For each request the worker runs `handle` with the state, the request and an outbox, and keeps the state that `handle` returns. The handler owns the state, so it can change a large state with no copy. The state does not cross to the parent.

The handler gives parts of its work to the parent with `emit`. The parent reads the events of a request in their order: each part, then `End`. The parent sends a request only when the service has no request at work.

A message from the parent is a request (the byte 1, then its bytes) or a cancel (the byte 0). A message from the worker is a part (the byte 1, then its bytes) or the end of a request (the byte 0). The parent sends a cancel only before it reads the end of the request, and it sends the next request after that. So the worker reads each cancel before the next request, and a cancel that comes after the handler returned does not stop a later request. `cancelled` only looks at the pipe, and the loop of the worker reads the cancel after the handler returned.

A note comes through a third pipe, so a handler that reads no notes still sees each cancel. A note starts with the number of its request. The worker drops a note of an earlier request, which came after its handler returned.

When the worker ends before the end of a request, the parent reads the end of its pipe. The parent then waits for the process and keeps its end. Each later read gives `Gone` with that end.

```fern
<<19 pub function service[S](send start: () => own S, send handle: (own S, u8[], Outbox) => own S): Service>>=
/// One event of a service, as its parent reads it.
pub enum Event {
  /// A part that the handler gave with `emit`.
  Part(u8[]),
  /// The handler returned. The service can take a new request.
  End,
  /// The service has no event at this time.
  Nothing,
  /// The worker ended. The value is the end of its process, as in `Outcome`.
  Gone(Option[child.Exit]),
}

struct __Link { to: Writer, from: Reader }

/// What the handler of a service uses to give parts to the parent.
pub struct Outbox { link: Option[__Link], stop: Cell[bool], kept: Cell[u8[][]], notes: Option[Reader], turn: i32 }

/// Gives `part` to the parent. Returns false when the handler must stop:
/// the parent asked for a cancel, or the parent is not there.
pub function (o: Outbox) emit(part: u8[]): bool {
  match o.link {
    Some(l) => {
      let one: u8[] = [1 as u8];
      if !__pool_write(l.to, one.concat(part)) {
        o.stop.set(true);
        return false;
      }
      return !o.cancelled();
    },
    None => {
      o.kept.set(o.kept.get().append(part));
      return true;
    }
  }
}

/// True when the handler must stop. The call does not wait.
pub function (o: Outbox) cancelled(): bool {
  if o.stop.get() {
    return true;
  }
  let Some(l) = o.link else {
    return false;
  };
  if poll([l.from.fd], 0) < 0 {
    return false;
  }
  // The parent sends no request while this one is at work. So the pipe has
  // a cancel, or it is at its end. The message stays there, so that `stop_fd`
  // stays readable.
  o.stop.set(true);
  true
}

/// The descriptor that becomes readable when the handler must stop, for a
/// handler that waits on other descriptors. It stays readable until the
/// handler returns, and `cancelled` then tells it. It is -1 on an engine with
/// no processes.
pub function (o: Outbox) stop_fd(): i32 {
  match o.link {
    Some(l) => l.from.fd,
    None => -1,
  }
}

/// The notes that the parent gave with `tell` and that the handler did not
/// read yet, in their order. The call does not wait.
pub function (o: Outbox) told(): u8[][] {
  let out: u8[][] = [];
  let Some(r) = o.notes else {
    return out;
  };
  while poll([r.fd], 0) >= 0 {
    let turn = __pool_number(r);
    let Some(note) = __pool_read(r) else {
      return out;
    };
    if turn.unwrap_or(-1i64) == o.turn as i64 {
      out = out.append(note);
    }
  }
  out
}

/// The descriptor that becomes readable when the handler has a note, for a
/// handler that waits on other descriptors. `told` then gives it. It is -1
/// on an engine with no processes.
pub function (o: Outbox) note_fd(): i32 {
  match o.notes {
    Some(r) => r.fd,
    None => -1,
  }
}

/// One worker that keeps a state and serves one request at a time. The
/// worker ends at `close` or `stop`, or when the program ends.
pub struct Service { slot: Option[__Slot], busy: bool, gone: Option[Option[child.Exit]], inline: Option[__Inline], ready: Event[], notes: Option[Writer], turn: i32 }

// The next request on an engine with no processes. The closure owns the
// state, so the type of a service does not name it.
struct __Inline { run: once (u8[], Outbox) => __Inline }

struct __ServiceBody[S] { start: () => own S, handle: (own S, u8[], Outbox) => own S }

/// Starts a worker that runs `start` one time and then `handle` for each
/// request. On an engine with no processes, `start` runs before `service`
/// returns, and a request runs `handle` before `request` returns.
pub function service[S](send start: () => own S, send handle: (own S, u8[], Outbox) => own S): Service {
  let fns = __ServiceBody { start: start, handle: handle };
  if target_os() == "linux" || target_os() == "android" || target_os() == "darwin" {
    if let Ok(notes) = pipe() {
      let (r, w) = (notes.r, notes.w);
      let slot = __pool_spawn((from: Reader, to: Writer): () => {
        unsafe {
          __fd_close(w.fd);
        }
        __service_serve(from, to, r, fns.start, fns.handle)
      });
      unsafe {
        __fd_close(r.fd);
      }
      if slot.is_some() {
        return Service { slot: slot, busy: false, gone: None, inline: None, ready: [], notes: Some(w), turn: 0 };
      }
      unsafe {
        __fd_close(w.fd);
      }
    }
  }
  let first = fns.start;
  Service { slot: None, busy: false, gone: None, inline: Some(__inline_of(first(), fns.handle)), ready: [], notes: None, turn: 0 }
}

function __inline_of[S](own state: S, handle: (own S, u8[], Outbox) => own S): __Inline {
  __Inline { run: once (input: u8[], box: Outbox): __Inline => __inline_of(handle(state, input, box), handle) }
}

// The loop of the worker of a service, until the end message.
function __service_serve[S](from: Reader, to: Writer, notes: Reader, start: () => own S, handle: (own S, u8[], Outbox) => own S): () {
  let state = start();
  let end: u8[] = [0 as u8];
  let turn = 0;
  while true {
    let Some(message) = __pool_read(from) else {
      return;
    };
    // A cancel of the request before this one.
    if message.len() == 0 || message[0] == 0 as u8 {
      continue;
    }
    let none: u8[][] = [];
    turn += 1;
    let box = Outbox { link: Some(__Link { to: to, from: from }), stop: cell_new(false), kept: cell_new(none), notes: Some(notes), turn: turn };
    state = handle(state, message.drop(1), box);
    if !__pool_write(to, end) {
      return;
    }
  }
}

/// True from a request to the read of its `End`.
pub function (s: Service) busy(): bool {
  s.busy
}

/// The process of the worker. None on an engine with no
/// processes, and after the worker ended.
pub function (s: Service) pid(): Option[child.Pid] {
  match s.slot {
    Some(slot) => Some(slot.pid),
    None => None,
  }
}

/// The descriptor that becomes readable when the service has an event, for
/// a wait on many services. It is -1 on an engine with no processes, and
/// after the worker ended.
pub function (s: Service) event_fd(): i32 {
  match s.slot {
    Some(slot) => slot.from.fd,
    None => -1,
  }
}

/// Gives `input` to the worker as a request. The service must not be busy.
/// When the worker is gone, the next event is `Gone`.
pub function (own s: Service) request(input: u8[]): Service {
  if s.busy {
    eprint("worker: a request to a service that is busy");
    exit(134);
  }
  if s.gone.is_some() {
    return s;
  }
  let Some(slot) = s.slot else {
    return __service_inline(s, input);
  };
  let one: u8[] = [1 as u8];
  if !__pool_write(slot.to, one.concat(input)) {
    return __service_reaped(s);
  }
  Service { ...s, busy: true, turn: s.turn + 1 }
}

// A request on an engine with no processes: the handler runs here, and
// its parts wait in `ready`.
function __service_inline(own s: Service, input: u8[]): Service {
  let gone = s.gone;
  let ready = s.ready;
  let Some(inline) = s.inline else {
    return Service { slot: None, busy: false, gone: gone, inline: None, ready: ready, notes: None, turn: 0 };
  };
  let none: u8[][] = [];
  let box = Outbox { link: None, stop: cell_new(false), kept: cell_new(none), notes: None, turn: 0 };
  let run = inline.run;
  let after = run(input, box);
  for part in box.kept.get() {
    ready = ready.append(Part(part));
  }
  Service { slot: None, busy: true, gone: gone, inline: Some(after), ready: ready.append(End), notes: None, turn: 0 }
}

// The service after its worker ended: no pipes, and the end of the
// process.
function __service_reaped(own s: Service): Service {
  let ready = s.ready;
  if let Some(w) = s.notes {
    unsafe {
      __fd_close(w.fd);
    }
  }
  // The last use of `s`, so the pipes of the slot are owned here.
  let Some(slot) = s.slot else {
    return Service { slot: None, busy: false, gone: Some(None), inline: None, ready: ready, notes: None, turn: 0 };
  };
  let _ = slot.to.close();
  let _ = slot.from.close();
  Service { slot: None, busy: false, gone: Some(__wait_worker(slot.pid)), inline: None, ready: ready, notes: None, turn: 0 }
}

/// Asks the handler to stop the request. The handler sees it at its next
/// `emit` or `cancelled`. The parent still reads the events of the request
/// to its `End`. A cancel of a service that is not busy does nothing.
pub function (own s: Service) cancel(): Service {
  if !s.busy {
    return s;
  }
  let Some(slot) = s.slot else {
    return s;
  };
  let zero: u8[] = [0 as u8];
  if !__pool_write(slot.to, zero) {
    return __service_reaped(s);
  }
  s
}

/// Gives `note` to the handler at work, which reads it with `told`. It does
/// nothing when the service is not busy, and on an engine with no
/// processes. The call waits while the handler leaves 64 KB of notes unread.
pub function (s: Service) tell(note: u8[]): () {
  if s.busy {
    if let Some(w) = s.notes {
      // The next event tells that the worker ended.
      let _ = __pool_head(w, s.turn as i64) && __pool_write(w, note);
    }
  }
}

/// The next event of the service. The call does not wait: with no event to
/// read, it returns `Nothing`.
pub function (own s: Service) poll(): (Service, Event) {
  __service_event(s, 0)
}

/// The next event of the service. The call waits for it. A service that is
/// not busy has no event to wait for, and the call returns `Nothing`, or
/// `Gone` when its worker ended.
pub function (own s: Service) wait(): (Service, Event) {
  __service_event(s, -1)
}

/// The next event of the service. The call waits `ms` milliseconds for it
/// at most, and then returns `Nothing`. A signal can end the wait early.
pub function (own s: Service) wait_for(ms: i32): (Service, Event) {
  __service_event(s, ms.max(0))
}

// True when the pipe `fd` has a message or is at its end. A timeout below
// 0 waits for that, and a signal does not end the wait.
function __service_readable(fd: i32, timeout: i32): bool {
  let hit = poll([fd], timeout);
  while hit < 0 && timeout < 0 {
    hit = poll([fd], timeout);
  }
  hit >= 0
}

function __service_event(own s: Service, timeout: i32): (Service, Event) {
  match s.gone {
    Some(end) => {
      return (s, Gone(end));
    },
    None => {}
  }
  if !s.busy {
    // The pipe of an idle worker is readable only when the worker ended.
    if let Some(slot) = s.slot {
      if __service_readable(slot.from.fd, 0) {
        let after = __service_reaped(s);
        return (after, Gone(after.gone.unwrap_or(None)));
      }
    }
    return (s, Nothing);
  }
  let Some(slot) = s.slot else {
    let event = s.ready[0];
    return (Service { ...s, busy: s.ready.len() > 1, ready: s.ready.drop(1) }, event);
  };
  if !__service_readable(slot.from.fd, timeout) {
    return (s, Nothing);
  }
  let Some(message) = __pool_read(slot.from) else {
    let after = __service_reaped(s);
    return (after, Gone(after.gone.unwrap_or(None)));
  };
  if message.len() > 0 && message[0] == 1 as u8 {
    return (s, Part(message.drop(1)));
  }
  (Service { ...s, busy: false }, End)
}

/// Ends the worker after the request that it has, and waits for it.
/// Returns the end of its process, as in `Outcome`. On an engine with no
/// processes, that is `Exited(0)`.
pub function (own s: Service) close(): Option[child.Exit] {
  __service_end(s, false)
}

/// Stops the worker at once, and waits for it. Use it for a worker that
/// does not answer. Returns the end of its process.
pub function (own s: Service) stop(): Option[child.Exit] {
  __service_end(s, true)
}

function __service_end(own s: Service, kill: bool): Option[child.Exit] {
  if let Some(w) = s.notes {
    unsafe {
      __fd_close(w.fd);
    }
  }
  let Some(slot) = s.slot else {
    return s.gone.unwrap_or(Some(child.Exited(0)));
  };
  if kill {
    let _ = signal.send(slot.pid, signal.SIGKILL);
  } else {
    let _ = __pool_head(slot.to, -1i64);
    __pool_drain(slot.from);
  }
  let _ = slot.to.close();
  let _ = slot.from.close();
  __wait_worker(slot.pid)
}
```

### `7 function __wait_worker(pid: child.Pid): Option[child.Exit]`

The end of the process, or `None` when the system did not keep it.

```fern
<<7 function __wait_worker(pid: child.Pid): Option[child.Exit]>>=
function __wait_worker(pid: child.Pid): Option[child.Exit] {
  child.wait_for(pid).ok()
}
```

### `8 function __adopt_region[T](root: usize): Option[T]`

Takes the root as a value. The call is what makes the value an owner the caller can give away.

```fern
<<8 function __adopt_region[T](root: usize): Option[T]>>=
function __adopt_region[T](root: usize): Option[T] {
  unsafe {
    let v: Option[T] = __send_adopt(root);
    return v;
  }
}
```


### `9 function __unmap_region(region: i64, size: i64, reaped: bool): ()`

Removes the region before a fallback, failure, or completed join. A completed join imports the child counters first. Only a successful removal records the reclamation of the live child allocations.

```fern
<<9 function __unmap_region(region: i64, size: i64, reaped: bool): ()>>=
function __unmap_region(region: i64, size: i64, reaped: bool): () {
  unsafe {
    let rc = __worker_unmap(region, size, reaped);
    if rc != 0 {
      eprint("worker: cannot remove the worker region: " + rc.to_string());
      exit(134);
    }
  }
}
```

### `10 pub trait Scheduler`

A scheduler runs worker bodies and keeps their results. A body reaches it as a thunk that gives up its result and returns the root, so one scheduler holds workers of every result type. The `Inline` scheduler runs each body at `spawn`, and `std/sim` interleaves the bodies that park on its clock.

```fern
<<10 pub trait Scheduler>>=
/// Runs worker bodies and keeps their results until each is joined.
pub trait Scheduler {
  /// Starts `run` as a worker and returns its index.
  function (self: Self) admit(run: () => usize): i32;
  /// Runs the workers until worker `index` has its result, and returns its root.
  function (self: Self) finish(index: i32): usize;
}

/// The scheduler of an engine without threads: a body runs at `spawn`.
pub struct Inline { roots: Cell[i64[]] }

pub function inline(): Inline {
  let none: i64[] = [];
  Inline { roots: cell_new(none) }
}

// exit_status gives the status that an `exit` ends the program with. The
// compiler puts each `exit` of a program that has this module through it.
// While a worker body runs in the process of the program, an `exit` is a
// worker that ended with no result, as it is for a worker process.
pub function exit_status(code: i32): i32 {
  unsafe {
    if __task_inline(0) == 0 {
      return code;
    }
  }
  eprint("worker: the worker exited with status " + code.to_string() + " and no result");
  134
}

impl Scheduler for Inline {
  function (self: Inline) admit(run: () => usize): i32 {
    unsafe {
      __task_inline(1);
    }
    let root: usize = run();
    unsafe {
      __task_inline(-1);
    }
    let roots: i64[] = self.roots.get();
    self.roots.set(roots.append(root as i64));
    roots.len()
  }
  function (self: Inline) finish(index: i32): usize {
    self.roots.get()[index] as usize
  }
}
```

### `11 pub function spawn_on[T: Send](s: Scheduler, send body: () => T): Worker[T]`

Runs `body` as a worker of scheduler `s`. The thunk the scheduler gets wraps the result in `Some`, so a scalar result crosses as a box too.

```fern
<<11 pub function spawn_on[T: Send](s: Scheduler, send body: () => T): Worker[T]>>=
/// Runs `body` as a worker of `s`, and returns the handle that `join` takes.
pub function spawn_on[T: Send](s: dyn Scheduler, send body: () => T): Worker[T] {
  __spawn_on(s, body)
}

function __spawn_on[T: Send](s: dyn Scheduler, own body: () => T): Worker[T] {
  let run: () => usize = (): usize => {
    unsafe {
      return __send_root(Some(body()));
    }
  };
  let index = s.admit(run);
  Worker { sched: Some(s), index: index, pid: None, region: 0i64, size: 0i64, ended: -1 }
}
```

### `12 pub trait Send`

The marker of a send-safe type. No impl declares it: a type satisfies the bound when every part of it is send-safe, and the checker refuses an `impl Send` (E021). A generic function writes `[T: Send]` to send a value of its type parameter.

```fern
<<12 pub trait Send>>=
/// Satisfied by every send-safe type. Bound a type parameter by it to send a value of that type.
pub trait Send {}
```
