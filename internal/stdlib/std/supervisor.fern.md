# Supervised services

This module keeps a group of services at work.

## Model

`supervisor` makes a group with a `Strategy` and `Limits`. `child` adds a service of `std/worker` with a name. The supervisor starts it, gives it its requests, and starts it again when its worker ends.

`request` puts an input in the queue of a child. The supervisor gives a child one request at a time. `wait`, `wait_for` and `poll` return the next `Notice` of the group.

## Contracts

- A restart runs the start function of the child again, so the new worker has a new state.
- A request that a worker had when it ended is not sent again, because that request can be the cause. The `Ended` notice has its input, and the program decides.
- Each request that waits in the queue of a child stays there and goes to the new worker.
- The first restart in a window waits `first_delay_ms`. Each later one in the window waits two times longer, to `max_delay_ms`. The supervisor does not block during that time.
- When the restarts in a window go above `restarts`, the supervisor stops each child and gives `GaveUp`. Each later event is `GaveUp` too.
- `inspect` only reads. It sends nothing to a worker, so it also answers for a worker that does not.
- On an engine with no processes, a request runs in `request`, and no child ends.

## Executable example

```fern test name=std-supervisor-example
import "std/supervisor";
import "std/worker";

function counter(): own worker.Service {
  return worker.service((): own i32 => 0, (own n: i32, input: u8[], out: worker.Outbox): own i32 => {
    let _ = out.emit([(n + 1) as u8]);
    return n + 1;
  });
}

function main(): i32 {
  let s = supervisor.supervisor(supervisor.OneForOne, supervisor.limits()).child("counter", counter);
  s = s.request("counter", [0 as u8]);
  let (s1, notice) = s.wait();
  s1.close();
  match notice {
    supervisor.Part(name, bytes) => {
      return if name == "counter" && bytes[0] == 1 as u8 { 0 } else { 1 };
    },
    _ => {
      return 2;
    }
  }
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<dependencies>>

<<strategy and limits>>

<<the group>>

<<events>>

<<restart>>

<<inspection>>
```

### `dependencies`

```fern
<<dependencies>>=
// Keeps a group of worker services at work, and tells their condition.
import "std/clock";
import "std/number_parse";
import "std/poll";
import "std/process/child";
import "std/string";
import "std/worker";
```

### `strategy and limits`

```fern
<<strategy and limits>>=
/// The children that start again when the worker of one child ends.
pub enum Strategy {
  /// Only that child.
  OneForOne,
  /// Each child of the group.
  OneForAll,
  /// That child and each child that was added after it.
  RestForOne,
}

/// How often a group can start again, and the wait before each start.
pub struct Limits { restarts: i32, window_ms: i64, first_delay_ms: i64, max_delay_ms: i64 }

/// 5 restarts in 60 seconds, with a wait from 100 ms to 5 seconds.
pub function limits(): Limits {
  Limits { restarts: 5, window_ms: 60000i64, first_delay_ms: 100i64, max_delay_ms: 5000i64 }
}

/// An event of a group. The first value is the name of the child.
pub enum Notice {
  /// A part that the handler gave with `emit`.
  Part(string, u8[]),
  /// The handler returned.
  End(string),
  /// The worker ended, and the supervisor starts the child again.
  Ended(string, Ending),
  /// The group had too many restarts. The value is the end of the last
  /// worker that ended.
  GaveUp(string, Option[child.Exit]),
  /// The group has no event at this time.
  Nothing,
}

/// The end of a worker. `end` is the end of its process, and None when the
/// system did not keep it. `stopped` is
/// true when the supervisor ended it because another child ended. `lost` is
/// the request that the worker had.
pub struct Ending { end: Option[child.Exit], stopped: bool, lost: Option[u8[]] }
```

### `the group`

`services` has the service of each child, at the same index. It is `None` between the end of a worker and the next start of the child. `start_at` is the time of that start. A service owns its pipes, so `swap_at` takes it out of the array for each call that changes it.

```fern
<<the group>>=
struct __Child { name: string, start: () => own worker.Service, start_at: i64, started: i64, at_work: Option[u8[]], queue: u8[][], restarts: i32, last_end: Option[child.Exit] }

/// A group of services that start again when their workers end.
pub struct Supervisor { strategy: Strategy, limits: Limits, children: __Child[], services: Option[worker.Service][], ready: Notice[], ends: i64[], gave_up: Option[(string, Option[child.Exit])], next: i32 }

/// A group with no child.
pub function supervisor(strategy: Strategy, limits: Limits): Supervisor {
  Supervisor { strategy: strategy, limits: limits, children: [], services: [], ready: [], ends: [], gave_up: None, next: 0 }
}

/// Starts a service and adds it to the group. The supervisor calls `start`
/// for each start of the child. The group must not have the name.
pub function (own s: Supervisor) child(name: string, start: () => own worker.Service): Supervisor {
  if __index_of(s, name) >= 0 {
    eprint("supervisor: the group has a child " + name);
    exit(134);
  }
  let c = __Child { name: name, start: start, start_at: 0i64, started: __now(), at_work: None, queue: [], restarts: 0, last_end: None };
  Supervisor { ...s, children: s.children.append(c), services: s.services.append(Some(start())) }
}

/// Puts a request in the queue of the child. The group must have the name.
pub function (own s: Supervisor) request(name: string, input: u8[]): Supervisor {
  let k = __index_of(s, name);
  if k < 0 {
    eprint("supervisor: the group has no child " + name);
    exit(134);
  }
  if s.gave_up.is_some() {
    return s;
  }
  let c = s.children[k];
  __dispatched(Supervisor { ...s, children: s.children.with(k, __Child { ...c, queue: c.queue.append(input) }) }, k)
}

/// Ends each child after the request that it has. The last child ends first.
/// A request in a queue does not run.
pub function (own s: Supervisor) close(): () {
  let services = s.services;
  let k = services.len() - 1;
  while k >= 0 {
    let (taken, rest) = services.swap_at(k, None);
    services = rest;
    if let Some(service) = taken {
      let _ = service.close();
    }
    k -= 1;
  }
}

function __index_of(s: Supervisor, name: string): i32 {
  for k in 0..s.children.len() {
    if s.children[k].name == name {
      return k;
    }
  }
  -1
}

function __now(): i64 {
  clock.monotonic_nanos() / 1000000i64
}

// The group after child `k` got its next request, when it is idle and has
// one.
function __dispatched(own s: Supervisor, k: i32): Supervisor {
  let c = s.children[k];
  if c.at_work.is_some() || c.queue.len() == 0 {
    return s;
  }
  let (taken, services) = s.services.swap_at(k, None);
  let Some(service) = taken else {
    return Supervisor { ...s, services: services };
  };
  let input = c.queue[0];
  let asked = service.request(input);
  let busy = __Child { ...c, at_work: Some(input), queue: c.queue.drop(1) };
  Supervisor { ...s, children: s.children.with(k, busy), services: services.with(k, Some(asked)) }
}
```

### `events`

A wait reads the children in turn. It starts after the child that gave the last event, so a child with many parts does not hold back the others.

```fern
<<events>>=
/// The next event of the group. The call waits for it. When no child has a
/// request and no child waits for its start, it returns `Nothing`.
pub function (own s: Supervisor) wait(): (Supervisor, Notice) {
  while true {
    let (after, notice) = __next(s);
    if !__quiet(notice) || !__at_work(after) {
      return (after, notice);
    }
    __pause(after, -1i64);
    s = after;
  }
}

/// The next event of the group, or `Nothing` after `ms` milliseconds. A
/// program calls it with no request too, so that an idle child whose worker
/// ends starts again.
pub function (own s: Supervisor) wait_for(ms: i32): (Supervisor, Notice) {
  let limit = __now() + ms.max(0) as i64;
  while true {
    let (after, notice) = __next(s);
    let left = limit - __now();
    if !__quiet(notice) || left <= 0i64 {
      return (after, notice);
    }
    __pause(after, left);
    s = after;
  }
}

/// The next event of the group. The call does not wait.
pub function (own s: Supervisor) poll(): (Supervisor, Notice) {
  __next(s)
}

function __quiet(n: Notice): bool {
  match n {
    Nothing => true,
    _ => false,
  }
}

function __at_work(s: Supervisor): bool {
  s.children.any((c: __Child): bool => c.at_work.is_some()) || s.services.any((o: Option[worker.Service]): bool => o.is_none())
}

// Waits until a child has an event or is due to start, for `ms` at most. A
// value below 0 sets no limit.
function __pause(s: Supervisor, ms: i64): () {
  let left = ms;
  let fds: i32[] = [];
  for k in 0..s.children.len() {
    match s.services[k] {
      Some(service) => {
        let fd = service.event_fd();
        if fd >= 0 {
          fds = fds.append(fd);
        }
      },
      None => {
        let due = (s.children[k].start_at - __now()).max(0i64);
        left = if left < 0i64 { due } else { left.min(due) };
      }
    }
  }
  if fds.len() > 0 {
    let _ = poll.wait(fds, left.min(3600000i64) as i32);
  } else if left > 0i64 {
    clock.sleep_millis(left);
  }
}

function __next(own s: Supervisor): (Supervisor, Notice) {
  if s.ready.len() > 0 {
    let notice = s.ready[0];
    return (Supervisor { ...s, ready: s.ready.drop(1) }, notice);
  }
  if let Some((name, end)) = s.gave_up {
    return (s, GaveUp(name, end));
  }
  s = __started(s);
  let n = s.children.len();
  for i in 0..n {
    let k = (s.next + i) % n;
    let (taken, services) = s.services.swap_at(k, None);
    let Some(service) = taken else {
      s = Supervisor { ...s, services: services };
      continue;
    };
    let (after, event) = service.poll();
    let c = s.children[k];
    s = Supervisor { ...s, services: services.with(k, Some(after)) };
    match event {
      worker.Part(bytes) => {
        return (Supervisor { ...s, next: k + 1 }, Part(c.name, bytes));
      },
      worker.End => {
        let children = s.children.with(k, __Child { ...c, at_work: None });
        return (__dispatched(Supervisor { ...s, children: children, next: k + 1 }, k), End(c.name));
      },
      worker.Gone(end) => {
        return __next(__restarted(s, k, end));
      },
      worker.Nothing => {}
    }
  }
  (s, Nothing)
}
```

### `restart`

The delay comes from the number of ends in the window. A group that has no end in a window starts at the first delay again.

```fern
<<restart>>=
// The group after the worker of child `k` ended with `end`.
function __restarted(own s: Supervisor, k: i32, end: Option[child.Exit]): Supervisor {
  let now = __now();
  let name = s.children[k].name;
  let window = s.limits.window_ms;
  let ends = s.ends.filter((t: i64): bool => now - t < window).append(now);
  let over = ends.len() > s.limits.restarts;
  let first = match s.strategy {
    OneForOne => k,
    OneForAll => 0,
    RestForOne => k,
  };
  let last = match s.strategy {
    OneForOne => k,
    OneForAll => s.children.len() - 1,
    RestForOne => s.children.len() - 1,
  };
  if over {
    first = 0;
    last = s.children.len() - 1;
  }
  let at = now + __delay(s.limits, ends.len());
  let children = s.children;
  let services = s.services;
  let ready = s.ready;
  // The last child ends first, because it can use one before it.
  let i = last;
  while i >= first {
    let c = children[i];
    let (taken, rest) = services.swap_at(i, None);
    services = rest;
    if let Some(service) = taken {
      let stopped = service.stop();
      let own_end = if i == k { end } else { stopped };
      ready = ready.append(Ended(c.name, Ending { end: own_end, stopped: i != k, lost: c.at_work }));
      children = children.with(i, __Child { ...c, start_at: at, at_work: None, last_end: own_end });
    }
    i -= 1;
  }
  let gave_up = if over { Some((name, end)) } else { s.gave_up };
  Supervisor { ...s, children: children, services: services, ready: ready, ends: ends, gave_up: gave_up }
}

// The wait before start number `n` of the window.
function __delay(l: Limits, n: i32): i64 {
  let delay = l.first_delay_ms;
  for _ in 1..n {
    delay = (delay * 2i64).min(l.max_delay_ms);
  }
  delay.min(l.max_delay_ms)
}

// The group after the start of each child that is due.
function __started(own s: Supervisor): Supervisor {
  let now = __now();
  for k in 0..s.children.len() {
    let c = s.children[k];
    if s.services[k].is_none() && c.start_at <= now {
      let start = c.start;
      let children = s.children.with(k, __Child { ...c, started: now, restarts: c.restarts + 1 });
      s = __dispatched(Supervisor { ...s, children: children, services: s.services.with(k, Some(start())) }, k);
    }
  }
  s
}
```

### `inspection`

The parent keeps each value but the memory. The memory comes from the `VmRSS` line of `/proc/PID/status`, so a system without that file gives `None`.

```fern
<<inspection>>=
/// What a child does now.
pub enum Condition {
  /// The worker waits for a request.
  Idle,
  /// The worker has a request.
  Busy,
  /// The worker ended, and the supervisor did not start the child again yet.
  Down,
}

/// The condition of one child. `queued` is the number of requests that
/// wait. `last_end` is the end of the last worker that ended, and None when
/// no worker ended or the system did not keep the end. `memory_kib` is the resident memory of the worker. `uptime_ms` is
/// the time since the last start.
pub struct Info { name: string, condition: Condition, pid: Option[child.Pid], queued: i32, restarts: i32, last_end: Option[child.Exit], memory_kib: Option[i64], uptime_ms: i64 }

/// The condition of each child, in the order of the group.
pub function (s: Supervisor) inspect(): Info[] {
  let now = __now();
  let out: Info[] = [];
  for k in 0..s.children.len() {
    out = out.append(__info(s.children[k], s.services[k], now));
  }
  out
}

function __info(c: __Child, held: Option[worker.Service], now: i64): Info {
  let pid: Option[child.Pid] = None;
  let condition = Down;
  let uptime = 0i64;
  if let Some(service) = held {
    pid = service.pid();
    condition = if c.at_work.is_some() { Busy } else { Idle };
    uptime = now - c.started;
  }
  let memory: Option[i64] = None;
  if let Some(p) = pid {
    memory = __resident_kib(p);
  }
  Info { name: c.name, condition: condition, pid: pid, queued: c.queue.len(), restarts: c.restarts, last_end: c.last_end, memory_kib: memory, uptime_ms: uptime }
}

function __resident_kib(pid: child.Pid): Option[i64] {
  let Ok(text) = read_file("/proc/" + pid.number().to_string() + "/status") else {
    return None;
  };
  for line in text.split("\n") {
    if line.starts_with("VmRSS:") {
      let kib: Result[i64, number_parse.ParseNumberError] = line.drop(6).trim().split(" ")[0].parse();
      return kib.ok();
    }
  }
  None
}

/// One line for a log or a status page, such as
/// `db: busy, pid 41, 3 queued, 1 restart, 2048 KiB, up 500 ms`.
pub function (i: Info) to_line(): string {
  let out = i.name + ": " + match i.condition {
    Idle => "idle",
    Busy => "busy",
    Down => "down",
  };
  if let Some(pid) = i.pid {
    out += ", pid " + pid.number().to_string();
  }
  out += ", " + i.queued.to_string() + " queued, " + i.restarts.to_string() + (if i.restarts == 1 { " restart" } else { " restarts" });
  if let Some(kib) = i.memory_kib {
    out += ", " + kib.to_string() + " KiB";
  }
  if let Some(end) = i.last_end {
    out += ", last status " + end.code().to_string();
  }
  out + ", up " + i.uptime_ms.to_string() + " ms"
}
```
