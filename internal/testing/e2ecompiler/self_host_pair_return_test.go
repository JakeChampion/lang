package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pairReturnProg = `import "std/bench";

enum Three { A(string), B, C(i32) }
struct Box2 { n: i32, s: string }

@noinline function pick(n: i32, s: string): Three {
  if (n % 3 == 0) {
    return A(s);
  }
  if (n % 3 == 1) {
    return B;
  }
  return C(n * 2);
}

@noinline function kept_pick(n: i32, s: string): Three {
  if (n % 3 == 0) {
    return A(s);
  }
  if (n % 3 == 1) {
    return B;
  }
  return C(n * 2);
}

@noinline function through(t: Three): Three {
  return t;
}

@noinline function opt(n: i32, s: string): Option[string] {
  if (n % 2 == 0) {
    return Some(s);
  }
  return None;
}

@noinline function res(n: i32, b: Box2): Result[Box2, i32] {
  if (n % 2 == 0) {
    return Ok(b);
  }
  return Err(n);
}

@noinline function fwd(n: i32, b: Box2): Result[Box2, i32] {
  return res(n + 1, b);
}

// Called once and not @noinline, so it is spliced into main and its body is
// left dead: the return that hands res's variant on whole must not keep res
// boxed.
function fwd_once(n: i32, b: Box2): Result[Box2, i32] {
  return res(n + 2, b);
}

function depth(n: i32): Option[i32] {
  if (n == 0) {
    return Some(0);
  }
  match (depth(n - 1)) {
    Some(d) => {
      return Some(d + 1);
    },
    None => {
      return None;
    }
  }
}

@noinline function valued(n: i32): Option[i32] {
  if (n > 0) {
    return Some(n);
  }
  return None;
}

@noinline function wide(n: i32): Option[i64] {
  if (n > 0) {
    return Some(n as i64 * 4000000000 as i64);
  }
  return None;
}

function score(t: Three): i32 {
  match (t) {
    A(x) => {
      return x.len();
    },
    B => {
      return 100;
    },
    C(k) => {
      return k;
    }
  }
}

function main(): i32 {
  let s: string = "hey" + "".to_string();
  let b: Box2 = Box2 { n: 7, s: s };
  let total: i32 = 0;
  let i: i32 = 0;
  let a0: i64 = bench.alloc_count();
  while (i < 12) {
    match (pick(i, s)) {
      A(x) => {
        total = total + x.len();
      },
      B => {
        total = total + 100;
      },
      C(k) => {
        total = total + k;
      }
    }
    match (opt(i, s)) {
      Some(x) => {
        total = total + x.len();
      },
      None => {
        total = total + 1000;
      }
    }
    match (fwd(i, b)) {
      Ok(x) => {
        total = total + x.n + x.s.len();
      },
      Err(e) => {
        total = total + e * 10000;
      }
    }
    match (fwd_once(i, b)) {
      Ok(x) => {
        total = total + x.n;
      },
      Err(e) => {
        total = total + e * 100;
      }
    }
    match (depth(i)) {
      Some(d) => {
        total = total + d;
      },
      None => {}
    }
    i = i + 1;
  }
  let a1: i64 = bench.alloc_count();
  match (through(kept_pick(5, s))) {
    C(k) => {
      total = total + k;
    },
    _ => {}
  }
  let kept: Three[] = [];
  i = 0;
  while (i < 4) {
    kept = kept.append(kept_pick(i, s));
    i = i + 1;
  }
  let f: (i32) => Option[i32] = valued;
  match (f(5)) {
    Some(v) => {
      total = total + v;
    },
    None => {}
  }
  match (wide(3)) {
    Some(w) => {
      total = total + (w / 1000000000 as i64) as i32;
    },
    None => {}
  }
  for t in kept {
    total = total + score(t);
  }
  print(total.to_string());
  if (total != 371587) {
    return 1;
  }
  if (a1 != a0) {
    return 2;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairTupleProg = `import "std/bench";

struct Box2 { n: i32, s: string }

// A pair built at the return.
@noinline function pair(n: i32, b: Box2): (Box2, bool) {
  return (b, n % 2 == 0);
}

// A pair returned from another paired call.
@noinline function pair_fwd(n: i32, b: Box2): (Box2, bool) {
  return pair(n + 1, b);
}

// A pair whose return is a join of two constructions, so the callee
// projects it rather than reading a construction.
@noinline function picked(n: i32, b: Box2): (Box2, bool) {
  let p: (Box2, bool) = (b, false);
  if (n % 2 == 0) {
    p = (b, true);
  }
  return p;
}

// A scalar first and a reference second.
@noinline function scalar_first(n: i32, s: string): (i32, string) {
  if (n % 2 == 0) {
    return (n, s);
  }
  return (0 - n, s);
}

// A first element no word holds on every target: it is the result itself.
@noinline function wide_first(n: i32, b: Box2): (u64, Box2) {
  return (n as u64 * 4000000000 as u64, b);
}

@noinline function float_first(n: i32, s: string): (f64, string) {
  return (n as f64 * 0.5, s);
}

// Only the second element is read.
@noinline function second_only(n: i32, s: string): (string, i32) {
  return (s, n * 3);
}

// Kept whole by a caller, which builds it again from the returned words.
@noinline function kept_pair(n: i32, s: string): (i32, string) {
  return (n, s);
}

// Three scalar elements return in scalar lanes.
@noinline function triple(n: i32): (i32, i32, i32) {
  return (n, n + 1, n + 2);
}

// A second element wider than a word returns in scalar lanes.
@noinline function wide_second(n: i32): (i32, i64) {
  return (n, n as i64 * 4000000000 as i64);
}

function main(): i32 {
  let s: string = "hey" + "".to_string();
  let b: Box2 = Box2 { n: 7, s: s };
  let total: i32 = 0;
  let i: i32 = 0;
  let a0: i64 = bench.alloc_count();
  while (i < 12) {
    let p: (Box2, bool) = pair_fwd(i, b);
    total = total + p.0.n;
    if (p.1) {
      total = total + 1;
    }
    let k: (Box2, bool) = picked(i, b);
    total = total + k.0.s.len();
    if (k.1) {
      total = total + 10;
    }
    let q: (i32, string) = scalar_first(i, s);
    total = total + q.0 + q.1.len();
    total = total + second_only(i, s).1;
    let wf: (u64, Box2) = wide_first(i, b);
    total = total + (wf.0 / 1000000000 as u64) as i32 + wf.1.n;
    let ff: (f64, string) = float_first(i, s);
    total = total + (ff.0 * 2.0) as i32 + ff.1.len();
    i = i + 1;
  }
  let a1: i64 = bench.alloc_count();
  let kept: (i32, string)[] = [];
  i = 0;
  while (i < 4) {
    kept = kept.append(kept_pair(i, s));
    i = i + 1;
  }
  for t in kept {
    total = total + t.0 + t.1.len();
  }
  let tr: (i32, i32, i32) = triple(5);
  total = total + tr.0 + tr.1 + tr.2;
  let w: (i32, i64) = wide_second(3);
  total = total + w.0 + (w.1 / 1000000000 as i64) as i32;
  print(total.to_string());
  if (total != 915) {
    return 1;
  }
  if (a1 != a0) {
    return 2;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

// The caller can park, and the callees cannot. body pauses between each call
// and the first read of its enum element.
const pairSuspendAreaProg = `import "std/async";
import "std/bench";
import "std/clock";
import "std/time";

struct Work { buf: i32[], n: i32 }
struct Totals { a: i32, b: i32, c: i32, d: i32, e: i32 }

@noinline function event(own w: Work, k: i32): (Work, Option[i32], bool) {
  if k % 3 == 0 { return (w, None, false); }
  (Work { ...w, n: w.n + 1 }, Some(k), k % 7 == 0)
}
@noinline function step(own w: Work, k: i32): (Work, Result[i32, i32], bool) {
  if k % 5 == 0 { return (w, Err(k), false); }
  if k % 11 == 0 { return (w, Err(0 - k), true); }
  (Work { ...w, n: w.n + 2 }, Ok(k * 2), k % 7 == 0)
}
@noinline function totals(k: i32): Totals { Totals { a: k, b: k + 1, c: k + 2, d: k + 3, e: k + 4 } }

@noinline function pause(on: bool): () {
  if on {
    let none: i32[] = [];
    let _ = async.wait_any(none, Some(clock.instant().add(time.duration_micros(1))));
  }
}

// The pause comes between each call and the first read of its enum element.
@noinline function body(own w: Work, n: i32, on: bool): (Work, i32) {
  let sum = 0;
  for k in 0..n {
    let (w1, o, b) = event(w, k);
    w = w1;
    pause(on);
    sum += match o { Some(v) => v, None => 1 } + (if b { 3 } else { 0 });
    let t = totals(sum);
    let (w2, r, last) = step(w, k);
    w = w2;
    pause(on && k % 2 == 0);
    sum += match r { Ok(v) => v, Err(e) => e * 3 };
    if last { sum += t.a - t.e + w.n; }
  }
  sum += w.n;
  (w, sum)
}

function fresh(): Work { Work { buf: [1, 2], n: 0 } }

// A task that can park and does not: none of the calls makes a box.
function quiet(): i32 {
  let a = bench.alloc_count();
  let (w, x) = body(fresh(), 10, false);
  let b = bench.alloc_count();
  let (w2, y) = body(w, 400, false);
  let c = bench.alloc_count();
  if c - b > b - a { return 0 - 2; }
  x + y + w2.buf[1]
}

function parked(n: i32): i32 {
  let (w, x) = body(fresh(), n, true);
  x + w.buf[1]
}

function main(): i32 {
  let first = async.spawn((): i32 => parked(60));
  let second = async.spawn((): i32 => parked(91));
  let third = async.spawn((): i32 => quiet());
  let q = async.block_on(third).unwrap_or(0);
  let x = async.block_on(first).unwrap_or(0);
  let y = async.block_on(second).unwrap_or(0);
  if q == 0 - 2 { return 2; }
  if q != 232450 || x != 5350 || y != 11736 { return 1; }
  if __rc_underflow_count() != 0 { return 99; }
  0
}
`

const pairSuspendProg = `import "std/time";
import "std/clock";
import "std/async";
import "std/bench";

struct Box2 { n: i32, s: string }

// Parks on a bound alone when asked, then returns a pair.
@noinline function parked_pair(n: i32, b: Box2, park: bool): (Box2, bool) {
  let k: i32 = n;
  if (park) {
    let none: i32[] = [];
    if let async.Wake.TimedOut = async.wait_any(none, Some(clock.instant().add(time.duration_millis(1)))) {
      k = k - 1;
    }
    k = k + 2;
  }
  return (b, k % 2 == 0);
}

// Parks when asked, then returns a Result.
@noinline function parked_res(n: i32, b: Box2, park: bool): Result[Box2, i32] {
  let k: i32 = n;
  if (park) {
    let none: i32[] = [];
    if let async.Wake.TimedOut = async.wait_any(none, Some(clock.instant().add(time.duration_millis(1)))) {
      k = k - 1;
    }
    k = k + 2;
  }
  if (k % 2 == 0) {
    return Ok(b);
  }
  return Err(k);
}

// Calls through a value, so it counts as able to park once the program has
// a parking closure in it.
@noinline function via(n: i32, f: (i32) => i32, b: Box2): (Box2, bool) {
  return (b, f(n) % 2 == 0);
}

function half(n: i32): i32 {
  return n / 2;
}

function body(b: Box2): i32 {
  let total: i32 = 0;
  let f: (i32) => i32 = half;
  let i: i32 = 0;
  let a0: i64 = bench.alloc_count();
  while (i < 12) {
    let p: (Box2, bool) = parked_pair(i, b, false);
    total = total + p.0.n;
    if (p.1) {
      total = total + 1;
    }
    match (parked_res(i, b, false)) {
      Ok(x) => {
        total = total + x.n + x.s.len();
      },
      Err(e) => {
        total = total + e * 100;
      }
    }
    let v: (Box2, bool) = via(i, f, b);
    total = total + v.0.n;
    if (v.1) {
      total = total + 1;
    }
    i = i + 1;
  }
  let a1: i64 = bench.alloc_count();
  if (a1 != a0) {
    return 0 - 2;
  }
  let q: (Box2, bool) = parked_pair(3, b, true);
  total = total + q.0.s.len();
  if (q.1) {
    total = total + 1000;
  }
  match (parked_res(4, b, true)) {
    Ok(x) => {
      total = total + x.n * 10000;
    },
    Err(e) => {
      total = total + e * 10000;
    }
  }
  return total;
}

function drive(t: async.Task[i32]): i32 {
  let st: async.TaskStatus[i32] = async.task_start(t);
  let parks: i32 = 0;
  while (true) {
    match (st) {
      Done(v) => {
        if (parks != 2) {
          return 0 - 3;
        }
        return v;
      },
      Suspended(w) => {
        parks = parks + 1;
        st = async.task_resume(t, async.wait_any(w.set, w.until));
      }
    }
  }
  return 0 - 4;
}

function main(): i32 {
  let s: string = "hey" + "".to_string();
  let b: Box2 = Box2 { n: 7, s: s };
  let t: async.Task[i32] = async.task_new(() => body(b));
  let total: i32 = drive(t);
  print(total.to_string());
  if (total == 0 - 2) {
    return 2;
  }
  if (total != 54843) {
    return 1;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairMethodProg = `import "std/bench";

enum Got { Chunk(string), Empty, Late }

trait Source {
  function (self: Self) next(n: i32): Result[Got, i32];
}

struct Feed { s: string, k: i32 }

impl Source for Feed {
  @noinline function (self: Feed) next(n: i32): Result[Got, i32] {
    if (n % 4 == 3) {
      return Err(n);
    }
    if (n % 4 == 2) {
      return Ok(Empty);
    }
    return Ok(Chunk(self.s));
  }
}

// A trait reached through a dyn value: the dispatch calls each
// implementation with the boxed result, so they stay unpaired.
trait Peer {
  function (self: Self) next(n: i32): Result[Got, i32];
}

struct Other { s: string }

impl Peer for Other {
  function (self: Other) next(n: i32): Result[Got, i32] {
    if (n % 2 == 0) {
      return Ok(Late);
    }
    return Ok(Chunk(self.s));
  }
}

@noinline function (f: Feed) peek(n: i32): Option[string] {
  if (n % 2 == 0) {
    return Some(f.s);
  }
  return None;
}

function take[T: Source](src: T, n: i32): i32 {
  match (src.next(n)) {
    Ok(Chunk(s)) => {
      return s.len();
    },
    Ok(Empty()) => {
      return 100;
    },
    Ok(Late()) => {
      return 1000;
    },
    Err(e) => {
      return e * 10000;
    }
  }
  return 0;
}

function through(d: dyn Peer, n: i32): i32 {
  match (d.next(n)) {
    Ok(Chunk(s)) => {
      return s.len();
    },
    Ok(Late()) => {
      return 7;
    },
    _ => {
      return 0;
    }
  }
  return 0;
}

function main(): i32 {
  let f: Feed = Feed { s: "hey" + "".to_string(), k: 1 };
  let total: i32 = 0;
  let i: i32 = 0;
  let a0: i64 = bench.alloc_count();
  while (i < 12) {
    total = total + take(f, i);
    match (f.peek(i)) {
      Some(s) => {
        total = total + s.len();
      },
      None => {
        total = total + 1;
      }
    }
    i = i + 1;
  }
  let allocated: i64 = bench.alloc_count() - a0;
  let o: Other = Other { s: "abcd" + "".to_string() };
  total = total + through(o, 0) + through(o, 1);
  print(total.to_string() + " " + allocated.to_string());
  if (total != 210353) {
    return 1;
  }
  if (allocated != 6) {
    return 2;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairLanesProg = `import "std/bench";

enum Step { Go((i32, i64, i32)), Stop, Skip(f64) }

@noinline function wide(n: i32): Option[i64] {
  if (n % 4 == 3) {
    return None;
  }
  return Some(n as i64 * 4000000000 as i64);
}

@noinline function forward(n: i32): Option[i64] {
  return wide(n + 1);
}

@noinline function held(n: i32): Option[i64] {
  let r: Option[i64] = None;
  if (n % 2 == 0) {
    r = Some(n as i64 + 9000000000 as i64);
  }
  return r;
}

@noinline function half(n: i32): Option[f64] {
  if (n % 5 == 0) {
    return None;
  }
  return Some(n as f64 / 2.0);
}

@noinline function find(xs: i64[], want: i64): Option[(i32, i64)] {
  let i: i32 = 0;
  while (i < xs.len()) {
    if (xs[i] == want) {
      return Some((i, xs[i] * 3000000000 as i64));
    }
    i = i + 1;
  }
  return None;
}

@noinline function decode(buf: [u8], at: i32): Result[(i64, i32), i32] {
  if (at >= buf.len()) {
    return Err(1);
  }
  let v: i64 = buf[at] as i64;
  if (v > 200) {
    return Err(2);
  }
  return Ok((v * 3000000000 as i64, at + 1));
}

@noinline function step(n: i32): Step {
  if (n % 3 == 0) {
    return Go((n, n as i64 * 5000000000 as i64, 0 - n));
  }
  if (n % 3 == 1) {
    return Stop;
  }
  return Skip(n as f64 * 0.25);
}

function main(): i32 {
  let xs: i64[] = [5 as i64, 6 as i64, 7 as i64];
  let buf: u8[] = [3 as u8, 250 as u8, 7 as u8];
  let total: i64 = 0;
  let i: i32 = 0;
  let a0: i64 = bench.alloc_count();
  while (i < 12) {
    match (wide(i)) {
      Some(w) => {
        total = total + w;
      },
      None => {
        total = total + 1;
      }
    }
    match (forward(i)) {
      Some(w) => {
        total = total + w / 2;
      },
      None => {}
    }
    match (held(i)) {
      Some(w) => {
        total = total + w;
      },
      None => {
        total = total + 3;
      }
    }
    match (half(i)) {
      Some(h) => {
        total = total + (h * 4.0) as i64;
      },
      None => {}
    }
    match (find(xs, (i % 4 + 5) as i64)) {
      Some(p) => {
        total = total + p.1 + p.0 as i64;
      },
      None => {
        total = total + 11;
      }
    }
    match (decode(buf, i % 4)) {
      Ok(r) => {
        total = total + r.0 + r.1 as i64;
      },
      Err(e) => {
        total = total + e as i64 * 100;
      }
    }
    match (step(i)) {
      Go(g) => {
        total = total + g.1 + (g.0 * g.2) as i64;
      },
      Stop => {
        total = total + 7;
      },
      Skip(f) => {
        total = total + (f * 8.0) as i64;
      }
    }
    i = i + 1;
  }
  let allocated: i64 = bench.alloc_count() - a0;
  print(total.to_string() + " " + allocated.to_string());
  if (total != 690000001061 as i64) {
    return 1;
  }
  if (allocated != 0) {
    return 2;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

// The one caller that keeps a result whole does not run in the loop. The
// returns of `at` and `joined` with no payload build no box, so the other
// callers still get the words.
const pairEmptyReturnProg = `import "std/bench";

@noinline function at(xs: i32[], want: i32): Option[i32] {
  for i in 0..xs.len() {
    if xs[i] == want {
      return Some(i);
    }
  }
  None
}

@noinline function joined(n: i32): Option[i32] {
  if n % 3 == 0 { None } else { Some(n * 2) }
}

@noinline function kept(xs: i32[], want: i32): (i32[], Option[i32], Option[i32]) {
  let found = at(xs, want);
  let twice = joined(want);
  (xs, found, twice)
}

function main(): i32 {
  let xs = [5, 6, 7];
  let total = 0;
  let a0 = bench.alloc_count();
  for i in 0..30 {
    if let Some(k) = at(xs, 4 + i % 5) {
      total += k;
    }
    total += match joined(i) {
      Some(n) => n,
      None => 100,
    };
  }
  let allocated = bench.alloc_count() - a0;
  for want in 4..8 {
    let (same, found, twice) = kept(xs, want);
    total += same.len();
    if let Some(k) = found {
      total += 1000 * (k + 1);
    }
    if let Some(n) = twice {
      total += 10000 * n;
    }
  }
  print(total.to_string() + " " + allocated.to_string());
  if total != 327630 {
    return 1;
  }
  if allocated != 0 {
    return 2;
  }
  if __rc_underflow_count() != 0 {
    return 99;
  }
  0
}
`

// kept and joined give an enum element that a call builds, so a caller that takes
// the tuple apart makes no box. The other functions give an element that keeps
// its box, or that the caller holds.
const pairElementCallProg = `import "std/bench";
import "std/option";

struct Row { id: i32, name: string }

struct Log { ids: i32[], rows: Row[], note: Option[i32] }

enum Fault { Missing(i32), Busy }

@noinline
function (s: Log) find(id: i32): Option[i32] {
  for i in 0..s.ids.len() {
    if s.ids[i] == id {
      return Some(i * 10);
    }
  }
  None
}

@noinline
function (s: Log) made(id: i32): Result[Row, Fault] {
  if id > 3 {
    return Err(Busy);
  }
  if id == 3 {
    return Err(Missing(id));
  }
  Ok(Row { id: id, name: s.rows[0].name })
}

@noinline
function (s: Log) stored(id: i32): Option[Row] {
  if id < s.rows.len() { Some(s.rows[id]) } else { None }
}

@noinline
function passed(s: Log, o: Option[i32]): Option[i32] {
  if s.ids.len() > 9 { None } else { o }
}

// The element comes from a call.
@noinline
function (s: Log) kept(id: i32): (Log, Option[i32]) {
  if id > 5 {
    return (s, None);
  }
  let f = s.find(id);
  (s, f)
}

// The element is the join of a call and a construction.
@noinline
function (s: Log) joined(id: i32): (Log, Option[i32], i32) {
  let f = if id % 2 == 0 { s.find(id) } else { Some(id) };
  (s, f, id)
}

@noinline
function (s: Log) fetched(id: i32): (Log, Result[Row, Fault]) {
  (s, s.made(id))
}

@noinline
function (s: Log) looked(id: i32): (Log, Option[Row]) {
  (s, s.stored(id))
}

@noinline
function (s: Log) through(id: i32): (Log, Option[i32]) {
  (s, passed(s, Some(id)))
}

@noinline
function (s: Log) deep(n: i32): (Log, Option[i32]) {
  if n > 3 {
    let (t, o) = s.deep(n - 1);
    return (t, o);
  }
  (s, s.find(n))
}

// The element and its payload stay whole.
@noinline
function hold(s: Log, id: i32): (Option[i32][], Row[]) {
  let (_a, o) = s.kept(id);
  let (_b, r) = s.looked(id);
  let rows: Row[] = [];
  if let Some(w) = r {
    rows = rows.append(w);
  }
  ([o], rows)
}

function main(): i32 {
  let s = Log { ids: [1, 2, 3], rows: [Row { id: 7, name: "seven" }, Row { id: 8, name: "eight" }], note: Some(4) };
  let total = 0;
  let a = bench.alloc_count();
  for i in 0..40 {
    let (t, o) = s.kept(i % 7);
    if let Some(v) = o {
      total += v + t.ids.len();
    }
  }
  let b = bench.alloc_count();
  for i in 0..40 {
    let (t, o, k) = s.joined(i % 7);
    total += match o { Some(v) => v + k, None => t.ids.len() };
  }
  let c = bench.alloc_count();
  for i in 0..40 {
    let (t, r) = s.fetched(i % 5);
    total += match r {
      Ok(w) => w.id + w.name.len(),
      Err(Missing(n)) => n * 100,
      Err(Busy()) => t.ids.len(),
    };
  }
  for i in 0..40 {
    let (_t, r) = s.looked(i % 4);
    if let Some(w) = r {
      total += w.id;
    }
  }
  for i in 0..40 {
    let (_t, o) = s.through(i);
    total += o.unwrap_or(0);
  }
  let f = bench.alloc_count();
  for i in 0..40 {
    let (_t, o) = s.deep(i % 6);
    total += o.unwrap_or(1);
  }
  let g = bench.alloc_count();
  for i in 0..40 {
    let (os, rows) = hold(s, i % 7);
    total += os[0].unwrap_or(2) + rows.len();
  }
  let h = bench.alloc_count();
  let held = f - c > 0 && h - g > 0;
  print(total.to_string() + ": " + (b - a).to_string() + " " + (c - b).to_string());
  if total != 4646 || !held {
    return 1;
  }
  if b - a != 0 || c - b != 0 {
    return 2;
  }
  if __rc_underflow_count() != 0 {
    return 99;
  }
  0
}
`

// send gives its batch back with the result of a call. flushed does not read
// that result, and checked reads it after it changes the record. The batch comes
// out of the wide record in both, so send keeps its buffers.
const pairElementLateProg = `import "std/bench";
import "std/i32";

struct Batch { addrs: u8[], bytes: u8[], lens: i32[], messages: i32 }

struct Limit { most: i32 }

struct Queue { limit: Option[Limit], out: Batch, sent: i32, name: string, keys: u8[], paths: i32[], peers: i32[], serials: i32[], versions: i64[] }

@noinline
function taken(b: Batch, limit: i32): Result[i32, string] {
  if b.messages > limit {
    return Err("over " + limit.to_string());
  }
  Ok(b.bytes.len())
}

// Gives the batch back empty, with its buffers.
@noinline
function (b: Batch) send(limit: i32): (Batch, Result[i32, string]) {
  if b.messages == 0 {
    return (b, Ok(0));
  }
  let r = taken(b, limit);
  (Batch { addrs: b.addrs.truncate(0), bytes: b.bytes.truncate(0), lens: b.lens.truncate(0), messages: 0 }, r)
}

@noinline
function filled(own q: Queue, n: i32): Queue {
  let b = q.out;
  Queue { ...q, out: Batch { addrs: b.addrs.append(7), bytes: b.bytes.append(n as u8), lens: b.lens.append(n), messages: b.messages + 1 } }
}

struct Conns { quic: Queue, fds: i32[], open: i32, slots: u8[], offs: i32[], served: i32[], queued: i32[], rates: i32[] }

// The caller does not read the result of the send.
@noinline
function flushed(own c: Conns): Conns {
  let q = c.quic;
  if q.out.messages == 0 {
    return c;
  }
  let Some(limit) = q.limit else {
    return c;
  };
  let r = q.out.send(limit.most);
  Conns { ...c, quic: Queue { ...q, out: r.0 } }
}

// The caller reads the result after it changes the record.
function checked(own c: Conns): Conns {
  let q = c.quic;
  if q.out.messages == 0 {
    return c;
  }
  let (out, r) = q.out.send(1);
  c = Conns { ...c, quic: Queue { ...q, out: out } };
  if let Ok(n) = r {
    c = Conns { ...c, open: c.open + n };
  }
  c
}

@noinline
function queued(own c: Conns, n: i32): Conns {
  Conns { ...c, quic: filled(c.quic, n) }
}

function main(): i32 {
  let c = Conns { quic: Queue { limit: Some(Limit { most: 9 }), out: Batch { addrs: [], bytes: [], lens: [], messages: 0 }, sent: 0, name: "q", keys: [1], paths: [2], peers: [3], serials: [4], versions: [5] }, fds: [3], open: 1, slots: [1], offs: [2], served: [3], queued: [4], rates: [5] };
  let count = 0;
  for i in 0..50 {
    c = queued(c, i);
    let a = bench.alloc_count();
    c = flushed(c);
    count += bench.alloc_count() - a;
    c = queued(c, i);
    a = bench.alloc_count();
    c = checked(c);
    count += bench.alloc_count() - a;
  }
  c = checked(queued(queued(c, 1), 2));
  let open = c.open;
  let (out, r) = queued(c, 5).quic.out.send(4);
  let n = match r {
    Ok(k) => k,
    Err(e) => e.len() * 100,
  };
  print(open.to_string() + " " + n.to_string() + " " + out.messages.to_string() + ": " + count.to_string());
  if open != 51 || n != 1 || out.bytes.len() != 0 {
    return 1;
  }
  if count != 0 {
    return 2;
  }
  if __rc_underflow_count() != 0 {
    return 99;
  }
  0
}
`

const pairSplitProg = `import "std/bench";

struct Sealed { record: u8[], next: string }
struct Mixed { n: i32, s: string }
struct Run { server: string, out: u8[] }

enum Step { Go(Run), Wait(Sealed), Done(i32) }
enum Fault { Bad(i32) }
enum Wrapped { Inner(Fault), Odd(string) }

@noinline function seal(n: i32, buf: u8[], s: string): Result[Sealed, string] {
  if (n % 5 == 4) {
    return Err(s);
  }
  return Ok(Sealed { record: buf, next: s });
}

@noinline function pair(n: i32, s: string): Result[(string, i32), i32] {
  if (n % 3 == 2) {
    return Err(n);
  }
  return Ok((s, n * 2));
}

// The payload is a parameter, so the callee reads its fields out.
@noinline function mixed(n: i32, m: Mixed): Option[Mixed] {
  if (n % 2 == 1) {
    return None;
  }
  return Some(m);
}

@noinline function fwd(n: i32, buf: u8[], s: string): Result[Sealed, string] {
  return seal(n + 1, buf, s);
}

@noinline function step(server: string, out: u8[], n: i32): Result[Run, string] {
  if (n > 1000) {
    return Err(server);
  }
  return Ok(Run { server: server, out: out });
}

// A payload carried round a loop, as std/tls's __server_drain does.
@noinline function drain(s: string, o: u8[], k: i32): Result[Run, string] {
  let r: Run = step(s, o, 0)?;
  let i: i32 = 0;
  while (i < k) {
    r = step(r.server, r.out, i)?;
    i = i + 1;
  }
  return Ok(Run { server: r.server, out: r.out });
}

// Named like Sealed's field, which must not count as a use of the function.
@noinline function next(n: i32, s: string, buf: u8[]): Step {
  if (n % 3 == 0) {
    return Go(Run { server: s, out: buf });
  }
  if (n % 3 == 1) {
    return Wait(Sealed { record: buf, next: s });
  }
  return Done(n);
}

// Called only where a caller keeps the payload, so it keeps one word.
@noinline function kept(n: i32, s: string): Result[Mixed, i32] {
  if (n < 0) {
    return Err(n);
  }
  return Ok(Mixed { n: n, s: s });
}

// An instance of a generic re-wraps its argument's payload.
function wrap[T](r: Result[T, Fault]): Result[T, Wrapped] {
  match (r) {
    Ok(v) => {
      return Ok(v);
    },
    Err(e) => {
      return Err(Inner(e));
    }
  }
  return Err(Odd("unreachable"));
}

@noinline function built(n: i32, buf: u8[]): Result[Sealed, Fault] {
  if (n > 2) {
    return Err(Bad(n));
  }
  return Ok(Sealed { record: buf, next: "x" + "".to_string() });
}

function main(): i32 {
  let s: string = "hey" + "".to_string();
  let buf: u8[] = [1 as u8, 2 as u8, 3 as u8];
  let m: Mixed = Mixed { n: 7, s: s };
  let total: i32 = 0;
  let i: i32 = 0;
  let a0: i64 = bench.alloc_count();
  while (i < 20) {
    match (seal(i, buf, s)) {
      Ok(x) => {
        total = total + x.record.len() + x.next.len();
      },
      Err(e) => {
        total = total + e.len() * 10;
      }
    }
    match (pair(i, s)) {
      Ok(p) => {
        total = total + p.0.len() + p.1;
      },
      Err(e) => {
        total = total + e * 100;
      }
    }
    match (mixed(i, m)) {
      Some(x) => {
        total = total + x.n + x.s.len();
      },
      None => {
        total = total + 1;
      }
    }
    match (fwd(i, buf, s)) {
      Ok(x) => {
        total = total + x.record.len();
      },
      Err(e) => {
        total = total + e.len();
      }
    }
    match (drain(s, buf, i % 4)) {
      Ok(r) => {
        total = total + r.server.len() + r.out.len();
      },
      Err(e) => {
        total = total + e.len();
      }
    }
    match (next(i, s, buf)) {
      Go(r) => {
        total = total + r.server.len() * 1000;
      },
      Wait(w) => {
        total = total + w.record.len() * 10000;
      },
      Done(d) => {
        total = total + d;
      }
    }
    i = i + 1;
  }
  let allocated: i64 = bench.alloc_count() - a0;
  let held: Mixed[] = [];
  i = 0;
  while (i < 3) {
    match (kept(i, s)) {
      Ok(x) => {
        held = held.append(x);
      },
      Err(_) => {}
    }
    match (wrap(built(i, buf))) {
      Ok(x) => {
        total = total + x.record.len() + x.next.len();
      },
      Err(_) => {
        total = total + 50;
      }
    }
    i = i + 1;
  }
  for h in held {
    total = total + h.n + h.s.len();
  }
  print(total.to_string() + " " + allocated.to_string());
  if (total != 237595) {
    return 1;
  }
  if (allocated != 0) {
    return 2;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

// A wrapper that returns its split callee's payload whole is split too, so
// neither builds the pair.
const pairForwardProg = `import "std/bench";

enum Fail { Bad(string), Short }

@noinline function read(buf: u8[], at: i32): Result[(string, i32), Fail] {
  if (at >= buf.len()) {
    return Err(Short);
  }
  if (buf[at] == 0) {
    return Err(Bad("zero"));
  }
  return Ok(("abc", at + buf[at] as i32));
}

// The wrapper hands the callee's payload on whole, as qpack.__sec_str does.
@noinline function forward(buf: u8[], at: i32): Result[(string, i32), Fail] {
  match (read(buf, at)) {
    Ok(r) => {
      return Ok(r);
    },
    Err(e) => {
      return Err(e);
    }
  }
}

function main(): i32 {
  let buf: u8[] = [1 as u8, 2 as u8, 0 as u8, 3 as u8];
  let total: i32 = 0;
  let a0: i64 = bench.alloc_count();
  let i: i32 = 0;
  while (i < 20) {
    match (forward(buf, i % 5)) {
      Ok(p) => {
        total = total + p.0.len() + p.1;
      },
      Err(Bad(why)) => {
        total = total + why.len() * 100;
      },
      Err(Short()) => {
        total = total + 1000;
      }
    }
    i = i + 1;
  }
  let allocated: i64 = bench.alloc_count() - a0;
  print(total.to_string() + " " + allocated.to_string());
  if (total != 5676) {
    return 1;
  }
  if (allocated != 0) {
    return 2;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

// A small helper that only takes a Result apart is spliced into each of its
// callers, so the callee that made the Result returns it in two words and
// the loop builds no Result.
const pairUnpackedProg = `import "std/bench";

enum Fail { Full(string), Closed }

struct Sink { held: i32[], cap: i32 }

@noinline function flush(s: Sink): Result[Sink, Fail] {
  if (s.cap == 0) {
    return Err(Closed);
  }
  return Ok(Sink { held: [], cap: s.cap });
}

// Returns its argument on the fast path and a callee's result on the other,
// as io_buffered's BufWriter.settle does.
@noinline function settle(s: Sink): Result[Sink, Fail] {
  if (s.held.len() < s.cap) {
    return Ok(s);
  }
  return flush(s);
}

function kept(r: Result[Sink, Fail]): Result[Sink, Fail] {
  if let Ok(s) = r {
    if (s.cap < 0) {
      return Err(Full("negative"));
    }
  }
  return r;
}

// Takes the Result apart and nothing else, with three callers.
function or_die(r: Result[Sink, Fail]): Sink {
  match (kept(r)) {
    Ok(s) => {
      return s;
    },
    Err(e) => {
      exit(3);
    }
  }
  return Sink { held: [], cap: 0 };
}

@noinline function step(s: Sink): Sink {
  return or_die(settle(s));
}

@noinline function drain(s: Sink): Sink {
  return or_die(flush(s));
}

@noinline function close(s: Sink): Sink {
  return or_die(Ok(Sink { held: s.held, cap: 0 }));
}

function main(): i32 {
  let s: Sink = Sink { held: [1, 2], cap: 4 };
  let total: i32 = 0;
  let a0: i64 = bench.alloc_count();
  let i: i32 = 0;
  while (i < 20) {
    s = step(s);
    total = total + s.cap + s.held.len();
    i = i + 1;
  }
  let allocated: i64 = bench.alloc_count() - a0;
  s = drain(s);
  total = total + s.cap + s.held.len();
  s = close(s);
  total = total + s.cap + s.held.len();
  print(total.to_string() + " " + allocated.to_string());
  if (total != 124) {
    return 1;
  }
  if (allocated != 0) {
    return 2;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

// A 64-bit payload, alone or as either part of a split pair, beside an
// error that holds a string: it goes back in its slot's 64-bit lane.
const pairWideProg = `import "std/bench";

enum Fail { Bad(string), Short }

// A 64-bit part goes back in its slot's lane beside the error's word.
@noinline function first_wide(buf: u8[], at: i32): Result[(i64, i32), Fail] {
  if (at >= buf.len()) {
    return Err(Short);
  }
  if (buf[at] == 0) {
    return Err(Bad("zero"));
  }
  return Ok((buf[at] as i64 << 40, at + 1));
}

@noinline function second_wide(buf: u8[], at: i32): Result[(string, i64), Fail] {
  if (at >= buf.len()) {
    return Err(Short);
  }
  return Ok(("ab", 0 - (buf[at] as i64 << 33)));
}

// A 64-bit payload alone goes back in the first lane.
@noinline function single(buf: u8[], at: i32): Result[i64, Fail] {
  if (at >= buf.len()) {
    return Err(Short);
  }
  return Ok(buf[at] as i64 << 36);
}

@noinline function forward(buf: u8[], at: i32): Result[(i64, i32), Fail] {
  match (first_wide(buf, at)) {
    Ok(r) => {
      return Ok(r);
    },
    Err(e) => {
      return Err(e);
    }
  }
}

function main(): i32 {
  let buf: u8[] = [1 as u8, 2 as u8, 0 as u8, 3 as u8];
  let total: i64 = 0;
  let a0: i64 = bench.alloc_count();
  let i: i32 = 0;
  while (i < 20) {
    match (forward(buf, i % 5)) {
      Ok(p) => {
        total = total + (p.0 >> 40) * 1000 + p.1 as i64;
      },
      Err(Bad(why)) => {
        total = total + why.len() as i64 * 100000;
      },
      Err(Short()) => {
        total = total + 7;
      }
    }
    match (second_wide(buf, i % 5)) {
      Ok(p) => {
        total = total + p.0.len() as i64 - (p.1 >> 33);
      },
      Err(_) => {
        total = total + 9;
      }
    }
    match (single(buf, i % 5)) {
      Ok(v) => {
        total = total + (v >> 36) * 3;
      },
      Err(_) => {
        total = total + 11;
      }
    }
    i = i + 1;
  }
  let allocated: i64 = bench.alloc_count() - a0;
  print(total.to_string() + " " + allocated.to_string());
  if (total != 1624264) {
    return 1;
  }
  if (allocated != 0) {
    return 2;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairTailPhiProg = `import "std/bench";

@noinline function leaf_pair(xs: string[]): (bool, string[]) {
  return (xs.len() > 0, xs);
}

@noinline function tail_pair(n: i32, xs: string[]): (bool, string[]) {
  if (n > 0) { return tail_pair(n - 1, xs); }
  return leaf_pair(xs);
}

@noinline function kept_tail_pair(n: i32, xs: string[]): (bool, string[]) {
  if (n > 0) { return kept_tail_pair(n - 1, xs); }
  return (xs.len() > 0, xs);
}

function main(): i32 {
  let xs: string[] = ["held"];
  let f: (i32, string[]) => (bool, string[]) = kept_tail_pair;
  let before: i64 = bench.alloc_count();
  for i in 0..50 {
    let (yes, next) = tail_pair(i % 7, xs);
    let (kept_yes, kept_next) = f(i % 5, xs);
    if (!yes || !kept_yes || next.len() != 1 || kept_next.len() != 1
      || next[0] != "held" || kept_next[0] != "held") { return 1; }
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 0i64) { return 2; }
  if (__rc_underflow_count() != 0) { return 99; }
  return 0;
}
`

const pairRecordProg = `import "std/bench";

struct Box { n: i32, s: string }
struct First { b: Box, yes: bool }
struct Last { n: i32, s: string }
struct Both { xs: string[], s: string }
struct Wide { n: i64, s: string }

@noinline function make(n: i32, b: Box): First {
  return First { b: b, yes: n % 2 == 0 };
}

@noinline function forward(n: i32, b: Box): First {
  return make(n + 1, b);
}

@noinline function picked(n: i32, b: Box): First {
  let r: First = First { b: b, yes: false };
  if (n % 2 == 0) { r = First { b: b, yes: true }; }
  return r;
}

@noinline function tail(n: i32, b: Box): First {
  if (n > 0) { return tail(n - 1, b); }
  return make(0, b);
}

@noinline function borrowed(r: First): First { return r; }

@noinline function last(n: i32, s: string): Last {
  return Last { n: n * 3, s: s };
}

@noinline function both(xs: string[], s: string): Both {
  return Both { xs: xs, s: s };
}

@noinline function wide(n: i32, s: string): Wide {
  return Wide { n: n as i64 * 4000000000i64, s: s };
}

@noinline function kept(n: i32, b: Box): First {
  return First { b: b, yes: n % 2 == 0 };
}

@noinline function whole(n: i32, b: Box): First {
  return First { b: b, yes: n % 2 == 0 };
}

@noinline function consume(r: First): i32 {
  let c: First = borrowed(r);
  if (c.yes) { return c.b.n + 1; }
  return c.b.n;
}

function main(): i32 {
  let s: string = "held";
  let xs: string[] = [s];
  let b: Box = Box { n: 7, s: s };
  let r: First = First { b: b, yes: true };
  let f: (i32, Box) => First = kept;
  let before: i64 = bench.alloc_count();
  for i in 0..50 {
    let a: First = forward(i, b);
    let p: First = picked(i, b);
    let t: First = tail(i % 7, b);
    let q: First = borrowed(r);
    let l: Last = last(i, s);
    let refs: Both = both(xs, s);
    let w: Wide = wide(i, s);
    let k: First = f(i, b);
    if (a.b.n != 7 || a.b.s != s || a.yes != (i % 2 != 0)
      || p.yes != (i % 2 == 0) || !t.yes || !q.yes || q.b.n != 7
      || l.n != i * 3 || l.s != s || refs.xs[0] != s || refs.s != s
      || w.n != i as i64 * 4000000000i64 || w.s != s
      || k.b.s != s || k.yes != (i % 2 == 0)) { return 1; }
    let expected: i32 = 7;
    if (i % 2 == 0) { expected = 8; }
    if (consume(whole(i, b)) != expected) { return 1; }
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 100i64) { return 2; }
  if (b.n != 7 || b.s != s || xs[0] != s || r.b.s != s) { return 3; }
  if (__rc_underflow_count() != 0) { return 99; }
  return 0;
}
`

const pairTupleRecordProg = `import "std/bench";

struct Bits { at: i32, bit: i32, bad: bool }

// The fields of Bits return in three lanes beside the u64.
@noinline function take(own b: Bits): (Bits, u64) {
  return (Bits { at: b.at + 1, bit: b.bit, bad: b.bad }, 1u64);
}

// Each return builds the record.
@noinline function step(own b: Bits, up: bool): (Bits, u64) {
  if (up) {
    return (Bits { at: b.at + 1, bit: b.bit, bad: false }, 1u64);
  }
  return (Bits { at: b.at - 1, bit: b.bit + 1, bad: true }, 4u64);
}

// The callee keeps its parameter whole, so the loop reuses one box.
@noinline function update(own b: Bits): (Bits, u64) {
  return (Bits { ...b, at: b.at + 1 }, 2u64);
}

// The callee returns a box that it does not build.
@noinline function pick(a: Bits[], i: i32): (Bits, u64) {
  return (a[i], 3u64);
}

function main(): i32 {
  let a: Bits[] = [];
  for i in 0..10 {
    a = a.append(Bits { at: i, bit: 1, bad: false });
  }
  let b = Bits { at: 0, bit: 3, bad: false };
  let c = Bits { at: 0, bit: 0, bad: false };
  let u = Bits { at: a.len() - 10, bit: 5, bad: true };
  let total: u64 = 0u64;
  let before: i64 = bench.alloc_count();
  for i in 0..100 {
    let (nb, n) = take(b);
    b = nb;
    let (nc, m) = step(c, i % 3 != 0);
    c = nc;
    let (nu, k) = update(u);
    u = nu;
    let (x, q) = pick(a, i % 10);
    if (b.at != i + 1 || b.bit != 3 || b.bad || x.at != i % 10 || x.bit != 1 || u.bit != 5 || !u.bad) {
      return 1;
    }
    total = total + n + m + k + q;
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 0i64) {
    return 2;
  }
  if (c.at != 32 || c.bit != 34 || !c.bad || u.at != 100 || total != 802u64) {
    return 1;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairTupleRecordAnyProg = `import "std/bench";

struct Bits { at: i32, bit: i32, bad: bool }

// The record is the second element.
@noinline function second(own b: Bits): (u64, Bits) {
  return (1u64, Bits { at: b.at + 1, bit: b.bit, bad: b.bad });
}

// The tuple is two words, and the record is the first element.
@noinline function narrow(own b: Bits): (Bits, i32) {
  return (Bits { at: b.at + 1, bit: b.bit, bad: b.bad }, 1);
}

// Each return builds the record.
@noinline function step(own b: Bits, up: bool): (bool, Bits) {
  if (up) {
    return (true, Bits { at: b.at + 1, bit: b.bit, bad: false });
  }
  return (false, Bits { at: b.at - 1, bit: b.bit + 1, bad: true });
}

// The callee keeps its parameter whole.
@noinline function update(own b: Bits): (i32, Bits) {
  return (2, Bits { ...b, at: b.at + 1 });
}

// The callee returns a record that it does not build.
@noinline function pick(a: Bits[], i: i32): (Bits, i32) {
  return (a[i], 3);
}

@noinline function constant(): (u64, Bits) {
  return (4u64, Bits { at: 7, bit: 8, bad: true });
}

function main(): i32 {
  let a: Bits[] = [];
  for i in 0..10 {
    a = a.append(Bits { at: i, bit: 1, bad: false });
  }
  let b = Bits { at: 0, bit: 3, bad: false };
  let c = Bits { at: 0, bit: 3, bad: false };
  let d = Bits { at: 0, bit: 0, bad: false };
  let u = Bits { at: a.len() - 10, bit: 5, bad: true };
  let kept: Bits[] = [];
  let total: u64 = 0u64;
  let before: i64 = bench.alloc_count();
  for i in 0..100 {
    let (n, nb) = second(b);
    b = nb;
    let (nc, m) = narrow(c);
    c = nc;
    let (up, nd) = step(d, i % 3 != 0);
    d = nd;
    let (k, nu) = update(u);
    u = nu;
    let (x, q) = pick(a, i % 10);
    let (r, y) = constant();
    if (b.at != i + 1 || c.at != i + 1 || c.bit != 3 || up != (i % 3 != 0) || x.at != i % 10 || x.bit != 1 || u.bit != 5 || !u.bad || y.at != 7 || !y.bad) {
      return 1;
    }
    total = total + n + (m + k + q) as u64 + r;
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 0i64) {
    return 2;
  }
  let (_, z) = second(b);
  kept = kept.append(z);
  if (d.at != 32 || d.bit != 34 || !d.bad || u.at != 100 || total != 1100u64 || kept[0].at != 101) {
    return 1;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairTupleRecordReferenceProg = `import "std/bench";

struct Bits { at: i32, bit: i32, bad: bool }
struct Pt { x: i32, y: i32 }

// The record is the second element, beside a string.
@noinline function tagged(s: string, own b: Bits): (string, Bits) {
  return (s, Bits { at: b.at + 1, bit: b.bit, bad: b.bad });
}

// Each return builds the record and gives a different string.
@noinline function named(own b: Bits, up: bool): (string, Bits) {
  if (up) {
    return ("up", Bits { at: b.at + 1, bit: b.bit, bad: false });
  }
  return ("down", Bits { at: b.at - 1, bit: b.bit + 1, bad: true });
}

// The callee returns a record that it does not build.
@noinline function pick(a: Bits[], i: i32): (string, Bits) {
  return ("p", a[i]);
}

// The first element is an array.
@noinline function moved(xs: u8[], own p: Pt): (u8[], Pt) {
  return (xs, Pt { x: p.x + 1, y: p.y });
}

// The record is first, so the string is in a later lane.
@noinline function later(s: string, own p: Pt): (Pt, string) {
  return (Pt { x: p.x + 1, y: p.y }, s);
}

function main(): i32 {
  let a: Bits[] = [];
  for i in 0..10 {
    a = a.append(Bits { at: i, bit: 1, bad: false });
  }
  let b = Bits { at: 0, bit: 3, bad: false };
  let c = Bits { at: 0, bit: 0, bad: false };
  let p = Pt { x: 0, y: 2 };
  let xs: u8[] = [1 as u8, 2 as u8];
  let s = "x";
  let total = 0;
  let before: i64 = bench.alloc_count();
  for i in 0..100 {
    let (t, nb) = tagged(s, b);
    b = nb;
    s = t;
    let (u, nc) = named(c, i % 3 != 0);
    c = nc;
    let (v, x) = pick(a, i % 10);
    let (ys, np) = moved(xs, p);
    p = np;
    xs = ys;
    if (b.at != i + 1 || b.bit != 3 || x.at != i % 10 || p.x != i + 1 || p.y != 2 || xs.len() != 2 || s != "x" || v != "p") {
      return 1;
    }
    total = total + u.len();
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 0i64) {
    return 2;
  }
  let (q, w) = later("w", p);
  if (c.at != 32 || c.bit != 34 || !c.bad || total != 268 || q.x != 101 || w != "w") {
    return 1;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairTupleRecordAfterProg = `import "std/bench";

struct Bits { at: i32, bit: i32, bad: bool }
struct Pt { x: i32, y: i32 }

// The string is in the lane after the fields.
@noinline function later(s: string, own p: Pt): (Pt, string) {
  return (Pt { x: p.x + 1, y: p.y }, s);
}

// The array is in the lane after the fields.
@noinline function bits_then(xs: u8[], own b: Bits): (Bits, u8[]) {
  return (Bits { at: b.at + 1, bit: b.bit, bad: b.bad }, xs);
}

// The first record splits, and the second is a reference lane.
@noinline function both(own p: Pt, q: Bits): (Pt, Bits) {
  return (Pt { x: p.x + 1, y: p.y }, q);
}

// The record is between a scalar and a string.
@noinline function middle(s: string, own p: Pt, n: i32): (i32, Pt, string) {
  return (n, Pt { x: p.x + 1, y: p.y }, s);
}

function main(): i32 {
  let p = Pt { x: 0, y: 2 };
  let b = Bits { at: 0, bit: 3, bad: false };
  let q = Bits { at: 5, bit: 6, bad: true };
  let xs: u8[] = [1 as u8, 2 as u8];
  let s = "x";
  let total = 0;
  let before: i64 = bench.alloc_count();
  for i in 0..100 {
    let (np, t) = later(s, p);
    p = np;
    s = t;
    let (nb, ys) = bits_then(xs, b);
    b = nb;
    xs = ys;
    let (mp, nq) = both(p, q);
    p = mp;
    q = nq;
    let (n, lp, u) = middle(s, p, i);
    p = lp;
    s = u;
    total = total + n;
    if (p.x != 3 * (i + 1) || p.y != 2 || b.at != i + 1 || b.bit != 3 || q.at != 5 || !q.bad || s != "x" || xs.len() != 2) {
      return 1;
    }
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 0i64) {
    return 2;
  }
  if (total != 4950) {
    return 1;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairTupleRecordsProg = `import "std/bench";

struct Pt { x: i32, y: i32 }
struct Wide { w: i64, z: i32 }
struct One { n: i32 }

// Each record is two fields, so the two records fill the four lanes.
@noinline function two(i: i32): (Pt, Pt) {
  return (Pt { x: i, y: i + 1 }, Pt { x: i + 2, y: i + 3 });
}

// The records have different types, and one field is 64 bits.
@noinline function mixed(i: i32): (Wide, Pt) {
  return (Wide { w: i as i64 + 4000000000i64, z: 1 }, Pt { x: i + 2, y: i + 3 });
}

// A scalar is between the records.
@noinline function around(i: i32): (One, i32, Pt) {
  return (One { n: i }, i * 2, Pt { x: i + 1, y: i + 2 });
}

// Each return builds the two records.
@noinline function either(i: i32, up: bool): (Pt, Pt) {
  if (up) {
    return (Pt { x: i, y: 1 }, Pt { x: 2, y: i });
  }
  return (Pt { x: 3, y: i }, Pt { x: i, y: 4 });
}

// The callee holds a One that it does not build, so only the Pt splits.
@noinline function held(own o: One, i: i32): (One, Pt) {
  let n = o.n;
  return (o, Pt { x: i, y: n });
}

// The three records need five lanes, so the last record stays a reference.
@noinline function three(i: i32, own p: Wide): (One, Pt, Wide) {
  return (One { n: i }, Pt { x: i, y: i }, p);
}

function main(): i32 {
  let o = One { n: 9 };
  let p = Wide { w: 7i64, z: 8 };
  let kept: Pt[] = [];
  let total: i64 = 0i64;
  let before: i64 = bench.alloc_count();
  for i in 0..100 {
    let (a, b) = two(i);
    let (w, c) = mixed(i);
    let (n, m, d) = around(i);
    let (e, g) = either(i, i % 2 == 0);
    let (no, h) = held(o, i);
    o = no;
    let (q, r, np) = three(i, p);
    p = np;
    if (a.x != i || a.y != i + 1 || b.x != i + 2 || b.y != i + 3 || w.z != 1 || c.x != i + 2 || n.n != i || m != i * 2 || d.y != i + 2) {
      return 1;
    }
    if (e.x + e.y != i + (if (i % 2 == 0) { 1 } else { 3 }) || g.x + g.y != i + (if (i % 2 == 0) { 2 } else { 4 }) || h.x != i || h.y != 9 || o.n != 9 || q.n != i || r.x != i || p.w != 7i64 || p.z != 8) {
      return 1;
    }
    total = total + w.w + (c.y + d.x) as i64;
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 0i64) {
    return 2;
  }
  let (s, t) = two(50);
  kept = kept.append(s).append(t);
  if (total != 400000015250i64 || kept[0].y != 51 || kept[1].x != 52) {
    return 1;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairTupleWideProg = `import "std/bench";

struct Pt { x: i32, y: i32 }
struct Bits { at: i32, bit: i32, bad: bool }
struct Five { a: i32, b: i32, c: i64, d: i32, e: i32 }

// The two records and the scalar need five words.
@noinline function five(i: i32): (Pt, Pt, i32) {
  return (Pt { x: i, y: i + 1 }, Pt { x: i + 2, y: i + 3 }, i * 2);
}

// One record of three fields and two words of 64 bits.
@noinline function bits(i: i32): (Bits, u64, u64) {
  return (Bits { at: i, bit: i + 1, bad: i % 2 == 0 }, i as u64 + 5u64, 7u64);
}

// A tuple of two elements, where the record has five fields.
@noinline function wide(i: i32): (Five, i32) {
  return (Five { a: i, b: 2, c: i as i64 + 4000000000i64, d: 4, e: i + 5 }, i + 6);
}

// A reference travels in the area with its count.
@noinline function named(i: i32, s: string): (Pt, Bits, string) {
  return (Pt { x: i, y: 1 }, Bits { at: 2, bit: i, bad: false }, s);
}

// Each return builds the records.
@noinline function either(i: i32, up: bool): (Pt, Bits) {
  if (up) {
    return (Pt { x: i, y: 1 }, Bits { at: 2, bit: i, bad: true });
  }
  return (Pt { x: 3, y: i }, Bits { at: i, bit: 4, bad: false });
}

// The callee holds a Bits that it does not build, so only the Pt records split.
@noinline function held(own b: Bits, i: i32): (Bits, Pt, Pt) {
  let at = b.at;
  let bit = b.bit;
  return (b, Pt { x: i, y: at }, Pt { x: bit, y: i });
}

// A callee that calls itself has no area. It returns in the lanes.
@noinline function down(n: i32): (Pt, Pt, i32) {
  if (n == 0) {
    return (Pt { x: 0, y: 0 }, Pt { x: 0, y: 0 }, 0);
  }
  let (a, b, k) = down(n - 1);
  return (Pt { x: a.x + 1, y: a.y + 2 }, Pt { x: b.x + 3, y: b.y + 4 }, k + n);
}

@noinline function flip(i: i32): (Pt, Pt, i32) {
  return (Pt { x: i + 2, y: i + 3 }, Pt { x: i, y: i + 1 }, i * 3);
}

// The caller of the result cannot see which function it calls.
@noinline function pick(n: i32): (i32) => (Pt, Pt, i32) {
  if (n % 2 == 0) {
    return five_value;
  }
  return flip;
}

@noinline function five_value(i: i32): (Pt, Pt, i32) {
  return (Pt { x: i, y: i + 1 }, Pt { x: i + 2, y: i + 3 }, i * 2);
}

@noinline function through(n: i32, f: (i32) => (Pt, Pt, i32)): i32 {
  let total: i32 = 0;
  for i in 0..n {
    let (a, b, k) = f(i);
    total = total + a.x * 2 + b.y + k;
  }
  return total;
}

// The caller keeps the tuple whole, so the callee keeps the box.
@noinline function whole(i: i32): (Pt, Pt, i32) {
  return (Pt { x: i, y: i + 1 }, Pt { x: i + 2, y: i + 3 }, i * 2);
}

function main(): i32 {
  let state = Bits { at: 7, bit: 8, bad: false };
  let name = "n".repeat(3);
  let total: i64 = 0i64;
  let before: i64 = bench.alloc_count();
  for i in 0..100 {
    let (a, b, n) = five(i);
    let (s, u, v) = bits(i);
    let (w, m) = wide(i);
    let (p, q, r) = named(i, name);
    let (e, g) = either(i, i % 2 == 0);
    let (ns, h, j) = held(state, i);
    state = ns;
    if (a.x != i || a.y != i + 1 || b.x != i + 2 || b.y != i + 3 || n != i * 2) {
      return 1;
    }
    if (s.at != i || s.bit != i + 1 || s.bad != (i % 2 == 0) || u != i as u64 + 5u64 || v != 7u64) {
      return 1;
    }
    if (w.a != i || w.b != 2 || w.c != i as i64 + 4000000000i64 || w.d != 4 || w.e != i + 5 || m != i + 6) {
      return 1;
    }
    if (p.x != i || p.y != 1 || q.at != 2 || q.bit != i || q.bad || r.len() != 3) {
      return 1;
    }
    if (e.x + e.y != i + (if (i % 2 == 0) { 1 } else { 3 }) || g.at + g.bit != i + (if (i % 2 == 0) { 2 } else { 4 }) || g.bad != (i % 2 == 0)) {
      return 1;
    }
    if (h.x != i || h.y != 7 || j.x != 8 || j.y != i || state.at != 7 || state.bit != 8) {
      return 1;
    }
    total = total + w.c + (a.x + b.y + s.bit) as i64;
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 0i64) {
    return 2;
  }
  let (da, db, dk) = down(10);
  if (da.x != 10 || da.y != 20 || db.x != 30 || db.y != 40 || dk != 55) {
    return 1;
  }
  if (through(4, pick(0)) != 42 || through(4, pick(1)) != 56) {
    return 1;
  }
  let kept: (Pt, Pt, i32)[] = [];
  kept = kept.append(whole(5));
  let ps: Pt[] = [];
  let (ka, kb, kn) = five(50);
  ps = ps.append(ka).append(kb);
  if (kept[0].1.x != 7 || kept[0].2 != 10 || ps[0].y != 51 || ps[1].x != 52 || kn != 100) {
    return 1;
  }
  if (total != 400000020200i64) {
    return 1;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairTupleRecordCountedProg = `import "std/bench";
import "std/string";

struct Fmt { rate: i32, ch: i32 }
struct Frame { format: Fmt, frames: i32, read: i32, samples: i32[], name: string }
struct Work { a: i64[], b: i64[] }

// The record has a nested record and two references. Each return builds it,
// so the area takes it apart, and the references travel with their counts.
@noinline function step(own out: i32[], own w: Work, n: i32, s: string): (Work, Frame) {
  let o = out.with(0, n);
  return (w, Frame { format: Fmt { rate: 44100, ch: 2 }, frames: n, read: n + 1, samples: o, name: s });
}

// The caller keeps the Frame whole.
@noinline function kept(own out: i32[], own w: Work, n: i32, s: string): (Work, Frame) {
  return (w, Frame { format: Fmt { rate: 44100, ch: 2 }, frames: n, read: n + 1, samples: out.with(0, n), name: s });
}

// The callee holds a Frame that it does not build, so the Frame keeps its box.
@noinline function again(own f: Frame, n: i32): (i32, Frame) {
  return (n, f);
}

function main(): i32 {
  let w = Work { a: [1, 2], b: [3] };
  // A copy of the literal, so the first update of the loop does not copy it.
  let buf: i32[] = [0, 0, 0, 0].with(0, 0);
  let name = "f".repeat(4);
  let total = 0;
  let before: i64 = bench.alloc_count();
  for i in 0..100 {
    let (kept, f) = step(buf, w, i, name);
    w = kept;
    if (f.format.rate != 44100 || f.format.ch != 2 || f.frames != i || f.read != i + 1 || f.samples[0] != i || f.name.len() != 4) {
      return 1;
    }
    total += f.frames + f.read;
    buf = f.samples;
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 0i64) {
    return 2;
  }
  let (last, whole) = kept(buf, w, 7, name);
  let frames: Frame[] = [];
  frames = frames.append(whole);
  if (frames[0].samples[0] != 7 || frames[0].format.ch != 2 || last.a.len() != 2 || total != 10000) {
    return 1;
  }
  let (n, held) = again(Frame { format: Fmt { rate: 1, ch: 1 }, frames: 2, read: 8, samples: [5], name: name }, 3);
  if (held.read != 8 || held.samples[0] != 5 || n != 3) {
    return 1;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairTupleRecordFlatProg = `import "std/bench";

struct Pt { x: i32, y: i32 }
struct Wide { w: i64, z: i32 }

// semflat lays out Pt[] flat, so the read gives the fields with no box.
@noinline function pn(a: Pt[], i: i32): (Pt, i32) {
  return (a[i], 3);
}

// The slots of Wide[] are 64 bits.
@noinline function wn(a: Wide[], i: i32): (Wide, i32) {
  return (a[i], 5);
}

// One branch reads the array, and the other builds the record.
@noinline function either(a: Pt[], i: i32, up: bool): (string, Pt) {
  if (up) {
    return ("a", a[i]);
  }
  return ("b", Pt { x: 0 - i, y: 9 });
}

function main(): i32 {
  let a: Pt[] = [];
  let ws: Wide[] = [];
  for i in 0..10 {
    a = a.append(Pt { x: i, y: 1 });
    ws = ws.append(Wide { w: (i as i64) * 4294967296i64, z: i });
  }
  let total = 0i64;
  let before: i64 = bench.alloc_count();
  for i in 0..100 {
    let (x, t) = pn(a, i % 10);
    let (w, u) = wn(ws, i % 10);
    let (s, y) = either(a, i % 10, i % 3 != 0);
    if (x.x != i % 10 || x.y != 1 || t != 3 || w.w != ((i % 10) as i64) * 4294967296i64 || w.z != i % 10 || u != 5) {
      return 1;
    }
    if (i % 3 != 0 && (s != "a" || y.x != i % 10 || y.y != 1) || i % 3 == 0 && (s != "b" || y.x != 0 - i % 10 || y.y != 9)) {
      return 1;
    }
    total = total + (x.x + y.x) as i64 + w.w;
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 0i64) {
    return 2;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairRecordGuardsProg = `import "core/mem";
import "std/bench";

struct Watched { p: usize, s: string }
struct View { v: [u8], n: i32 }

impl mem.Drop for Watched {
  function (self: Self) drop(): () {
    unsafe { __store_i64(self.p, __load_i64(self.p) + 1i64); }
  }
}

@noinline function watched(p: usize, s: string): Watched {
  return Watched { p: p, s: s };
}

@noinline function view(v: [u8], n: i32): View {
  return View { v: v, n: n };
}

function main(): i32 {
  let counter: i64[] = __alloc_i64(1);
  let p: usize = 0 as usize;
  unsafe {
    p = (counter as usize) + 8;
    __store_i64(p, 0i64);
  }
  let xs: u8[] = [7u8, 8u8];
  let before: i64 = bench.alloc_count();
  for i in 0..50 {
    let w: Watched = watched(p, "held");
    let v: View = view(xs, i);
    if (w.s != "held" || v.n != i || v.v[0] != 7u8 || v.v[1] != 8u8) { return 1; }
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 100i64) { return 2; }
  unsafe { if (__load_i64(p) != 50i64 || counter.len() != 1) { return 3; } }
  if (__rc_underflow_count() != 0) { return 99; }
  return 0;
}
`

const pairRecordHeapAliasProg = `import "std/bench";
import "std/process";

struct Last { n: i32, s: string }
struct Both { a: string[], b: string[] }

@noinline function last(n: i32, s: string): Last {
  return Last { n: n, s: s };
}

@noinline function both(xs: string[]): Both {
  return Both { a: xs, b: xs };
}

function main(): i32 {
  let s: string = "held" + process.arguments()[0];
  let xs: string[] = [s];
  let before: i64 = bench.alloc_count();
  for i in 0..50 {
    let l: Last = last(i, s);
    let refs: Both = both(xs);
    if (l.n != i || l.s != s || refs.a[0] != s || refs.b[0] != s) { return 1; }
  }
  let allocated: i64 = bench.alloc_count() - before;
  print(allocated.to_string());
  if (allocated != 0i64) { return 2; }
  if (xs[0] != s || s.len() <= 4) { return 3; }
  if (__rc_underflow_count() != 0) { return 99; }
  return 0;
}
`

// time.timeout_millis only takes its Option apart, so it is spliced into
// async.wait_any. It joins only after its own callees are spliced into it:
// a copy made sooner leaves wait_any calling Duration.add with the result
// whole, so add builds a Duration box at each wait.
const pairUnpackedCalleesProg = `import "std/async";
import "std/bench";
import "std/clock";
import "std/time";

function main(): i32 {
  let t: Option[time.Instant] = Some(clock.instant().add(time.duration_millis(1)));
  let total: i32 = 0;
  let a0: i64 = bench.alloc_count();
  for i in 0..20 {
    if let async.Wake.TimedOut = async.wait_any([], t) {
      total = total - 1;
    }
  }
  let allocated: i64 = bench.alloc_count() - a0;
  print(total.to_string() + " " + allocated.to_string());
  if (total != 0 - 20) {
    return 1;
  }
  if (allocated != 0) {
    return 2;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  return 0;
}
`

const pairValueProg = `import "std/bench";
import "std/process";

struct Box2 { n: i32, s: string }

@noinline function sum(x: i32, y: i32): (i32, i32) {
  return (x + y, x - y);
}

@noinline function swap(x: i32, y: i32): (i32, i32) {
  return (y, x);
}

// The caller of the result cannot see which function it calls.
@noinline function pick(n: i32): (i32, i32) => (i32, i32) {
  if (n % 2 == 0) {
    return sum;
  }
  return swap;
}

@noinline function scalars(n: i32, f: (i32, i32) => (i32, i32)): i32 {
  let total: i32 = 0;
  for i in 0..n {
    let (a, b) = f(i, 1);
    total = total + a * 2 + b;
  }
  return total;
}

@noinline function kept(b: Box2, c: Box2): (Box2, Box2, bool) {
  return (b, c, false);
}

@noinline function swapped(b: Box2, c: Box2): (Box2, Box2, bool) {
  return (c, b, true);
}

@noinline function pick_boxes(n: i32): (Box2, Box2) => (Box2, Box2, bool) {
  if (n % 2 == 0) {
    return kept;
  }
  return swapped;
}

// A tuple of two references and a flag, as the visitor of a tree walk returns.
@noinline function boxes(n: i32, f: (Box2, Box2) => (Box2, Box2, bool), b: Box2, c: Box2): i32 {
  let total: i32 = 0;
  for i in 0..n {
    let (x, y, changed) = f(b, c);
    total = total + x.n * 2 + y.n;
    if (changed) {
      total = total + 100;
    }
  }
  return total;
}

@noinline function rotate(a: Box2, b: Box2, c: Box2): (Box2, Box2, Box2) {
  return (b, c, a);
}

@noinline function same(a: Box2, b: Box2, c: Box2): (Box2, Box2, Box2) {
  return (a, b, c);
}

@noinline function pick_three(n: i32): (Box2, Box2, Box2) => (Box2, Box2, Box2) {
  if (n % 2 == 0) {
    return rotate;
  }
  return same;
}

@noinline function threes(n: i32, f: (Box2, Box2, Box2) => (Box2, Box2, Box2), a: Box2, b: Box2, c: Box2): i32 {
  let total: i32 = 0;
  for i in 0..n {
    let (x, y, z) = f(a, b, c);
    total = total + x.n * 100 + y.n * 10 + z.n;
  }
  return total;
}

@noinline function lanes_a(x: i64, y: f64): (i64, f64, i32) {
  return (x * 3 as i64, y / 2.0, 7);
}

@noinline function lanes_b(x: i64, y: f64): (i64, f64, i32) {
  return (x - 1 as i64, y + 0.5, 9);
}

@noinline function pick_lanes(n: i32): (i64, f64) => (i64, f64, i32) {
  if (n % 2 == 0) {
    return lanes_a;
  }
  return lanes_b;
}

@noinline function lanes(n: i32, f: (i64, f64) => (i64, f64, i32)): i32 {
  let x: i64 = 1 as i64;
  let y: f64 = 64.0;
  let total: i32 = 0;
  for i in 0..n {
    let (a, b, c) = f(x, y);
    x = a % 1000 as i64;
    y = b;
    total = total + c;
  }
  return total + x as i32 + y as i32;
}

@noinline function text_first(s: string, n: i32): (string, i32) {
  return (s, n + 1);
}

@noinline function text_same(s: string, n: i32): (string, i32) {
  return (s, n);
}

@noinline function pick_text(n: i32): (string, i32) => (string, i32) {
  if (n % 2 == 0) {
    return text_first;
  }
  return text_same;
}

@noinline function texts(n: i32, f: (string, i32) => (string, i32), s: string): i32 {
  let total: i32 = 0;
  for i in 0..n {
    let (t, k) = f(s, i);
    total = total + t.len() + k;
  }
  return total;
}

// Each lambda holds a capture, and the caller keeps each result whole.
@noinline function pick_capture(n: i32, b: Box2): (i32) => (i32, Box2) {
  if (n % 2 == 0) {
    return (x: i32) => (x + b.n, b);
  }
  return (x: i32) => (x - b.n, b);
}

@noinline function wholes(n: i32, f: (i32) => (i32, Box2)): i32 {
  let all: (i32, Box2)[] = [];
  for i in 0..n {
    all = all.append(f(i));
  }
  let total: i32 = 0;
  for p in all {
    total = total + p.0 + p.1.n;
  }
  return total;
}

@noinline function step_add(acc: (i32, i32), i: i32): (i32, i32) {
  return (acc.0 + i, acc.1 + 1);
}

@noinline function step_sub(acc: (i32, i32), i: i32): (i32, i32) {
  return (acc.0 - i, acc.1 + 1);
}

@noinline function pick_step(n: i32): ((i32, i32), i32) => (i32, i32) {
  if (n % 2 == 0) {
    return step_add;
  }
  return step_sub;
}

// The result goes back in whole as the next argument.
@noinline function folded(n: i32, f: ((i32, i32), i32) => (i32, i32)): i32 {
  let acc: (i32, i32) = (0, 0);
  for i in 0..n {
    acc = f(acc, i);
  }
  return acc.0 * 100 + acc.1;
}

// A function that returns the result of a call through a function value.
@noinline function relay(f: (i32, i32) => (i32, i32), x: i32): (i32, i32) {
  return f(x, 2);
}

@noinline function relayed(n: i32, f: (i32, i32) => (i32, i32)): i32 {
  let total: i32 = 0;
  for i in 0..n {
    let (a, b) = relay(f, i);
    total = total + a + b * 3;
  }
  return total;
}

struct Visitor { visit: (i32, i32) => (i32, i32), bias: i32 }

@noinline function through_field(v: Visitor, n: i32): i32 {
  let total: i32 = 0;
  for i in 0..n {
    let (a, b) = v.visit(i, v.bias);
    total = total + a - b;
  }
  return total;
}

function main(): i32 {
  let odd: i32 = process.arguments().len() % 2;
  let even: i32 = odd + 1;
  let s: string = "hey" + "".to_string();
  let b: Box2 = Box2 { n: 3, s: s };
  let c: Box2 = Box2 { n: 4, s: s };
  let d: Box2 = Box2 { n: 5, s: s };
  let f_even = pick(even);
  let f_odd = pick(odd);
  let g_even = pick_boxes(even);
  let g_odd = pick_boxes(odd);
  let h_even = pick_three(even);
  let h_odd = pick_three(odd);
  let l_even = pick_lanes(even);
  let l_odd = pick_lanes(odd);
  let t_even = pick_text(even);
  let t_odd = pick_text(odd);
  let a0: i64 = bench.alloc_count();
  let total: i32 = scalars(100, f_even) + scalars(100, f_odd);
  total = total + boxes(100, g_even, b, c) + boxes(100, g_odd, b, c);
  total = total + threes(100, h_even, b, c, d) + threes(100, h_odd, b, c, d);
  total = total + lanes(10, l_even) + lanes(10, l_odd);
  total = total + texts(100, t_even, s) + texts(100, t_odd, s);
  total = total + relayed(100, f_even) + relayed(100, f_odd);
  total = total + through_field(Visitor { visit: f_even, bias: 2 }, 100) + through_field(Visitor { visit: f_odd, bias: 2 }, 100);
  let allocated: i64 = bench.alloc_count() - a0;
  let rest: i32 = wholes(10, pick_capture(even, b)) + wholes(10, pick_capture(odd, b));
  rest = rest + folded(10, pick_step(even)) + folded(10, pick_step(odd));
  print(total.to_string() + " " + rest.to_string() + " " + allocated.to_string());
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  if (total != 152969 || rest != 170) {
    return 1;
  }
  if (allocated != 0) {
    return 2;
  }
  return 0;
}
`

const pairValueOutsideProg = `import "core/map";
import "std/array";
import "std/async";
import "std/process";
import "std/time";
import "std/clock";

struct Box2 { n: i32, s: string }

@noinline function turned(x: (i32, i32)): (i32, i32) {
  return (x.1, x.0 + 1);
}

@noinline function doubled(x: (i32, i32)): (i32, i32) {
  return (x.0 * 2, x.1);
}

@noinline function pick(n: i32): ((i32, i32)) => (i32, i32) {
  if (n % 2 == 0) {
    return turned;
  }
  return doubled;
}

// The loop of map is not one of the bodies that call a function value.
@noinline function mapped(xs: (i32, i32)[], f: ((i32, i32)) => (i32, i32)): i32 {
  let total: i32 = 0;
  for y in xs.map(f) {
    total = total * 10 + y.0 + y.1;
  }
  return total;
}

@noinline function pairs(n: i32): (i32, i32)[] {
  let out: (i32, i32)[] = [];
  for i in 0..n {
    out = out.append((i, i + 1));
  }
  return out;
}

// The receiver of map ends here, so the lowering can run the map in place.
@noinline function in_place(n: i32, f: ((i32, i32)) => (i32, i32)): i32 {
  let total: i32 = 0;
  for y in pairs(n).map(f) {
    total = total * 10 + y.0 + y.1;
  }
  return total;
}

@noinline function parked(b: Box2, park: bool): (Box2, i32) {
  if (park) {
    let none: i32[] = [];
    if let async.Wake.TimedOut = async.wait_any(none, Some(clock.instant().add(time.duration_millis(1)))) {
      return (b, 1);
    }
  }
  return (b, 2);
}

@noinline function ready(b: Box2, park: bool): (Box2, i32) {
  return (b, 3);
}

@noinline function pick_park(n: i32): (Box2, bool) => (Box2, i32) {
  if (n % 2 == 0) {
    return parked;
  }
  return ready;
}

// The second call parks inside the function value.
@noinline function across_park(b: Box2, f: (Box2, bool) => (Box2, i32)): i32 {
  let total: i32 = 0;
  for i in 0..3 {
    let (x, k) = f(b, i == 1);
    total = total * 10 + k + x.n;
  }
  return total;
}

// The task runs this closure and keeps its tuple whole.
@noinline function task_pair(b: Box2): (Box2, i32) {
  let none: i32[] = [];
  if let async.Wake.TimedOut = async.wait_any(none, Some(clock.instant().add(time.duration_millis(1)))) {
    return (b, 5);
  }
  return (b, 6);
}

function drive[T](t: async.Task[T]): T {
  let st: async.TaskStatus[T] = async.task_start(t);
  while (true) {
    match (st) {
      Done(v) => {
        return v;
      },
      Suspended(w) => {
        st = async.task_resume(t, async.wait_any(w.set, w.until));
      }
    }
  }
}

function main(): i32 {
  let odd: i32 = process.arguments().len() % 2;
  let even: i32 = odd + 1;
  let s: string = "hey" + "".to_string();
  let b: Box2 = Box2 { n: 3, s: s };
  let xs: (i32, i32)[] = [(1, 2), (3, 4), (5, 6)];
  let total: i32 = mapped(xs, pick(even)) + mapped(xs, pick(odd)) + in_place(3, pick(even)) + in_place(3, pick(odd));
  let t: async.Task[(Box2, i32)] = async.task_new(() => task_pair(b));
  let (kept, k) = drive(t);
  total = total + (kept.n + k) * 10000;
  let parks: async.Task[i32] = async.task_new(() => across_park(b, pick_park(even)));
  let none: async.Task[i32] = async.task_new(() => across_park(b, pick_park(odd)));
  let rest: i32 = drive(parks) + drive(none);
  let m: Map[string, ((i32, i32)) => (i32, i32)] = map_new(0);
  m = m.insert("a", turned);
  m = m.insert("b", doubled);
  let g = m.get_or("a", doubled);
  let (q, r) = g((7, 8));
  rest = rest + (q * 10 + r) * 10000;
  print(total.to_string() + " " + rest.to_string());
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  if (total != 81401 || rest != 881211) {
    return 1;
  }
  return 0;
}
`

func TestSelfHostPairReturn(t *testing.T) {
	cli := buildSelfHostCLI(t)
	progs := []struct{ name, src string }{{"variant", pairReturnProg}, {"pair", pairTupleProg}, {"suspend", pairSuspendProg}, {"suspend-area", pairSuspendAreaProg}, {"method", pairMethodProg}, {"lanes", pairLanesProg}, {"empty-return", pairEmptyReturnProg}, {"element-call", pairElementCallProg}, {"element-late", pairElementLateProg}, {"split", pairSplitProg}, {"forward", pairForwardProg}, {"wide", pairWideProg}, {"tail-phi", pairTailPhiProg}, {"record", pairRecordProg}, {"record-guards", pairRecordGuardsProg}, {"tuple-record", pairTupleRecordProg}, {"tuple-record-any", pairTupleRecordAnyProg}, {"tuple-record-reference", pairTupleRecordReferenceProg}, {"tuple-record-after", pairTupleRecordAfterProg}, {"tuple-records", pairTupleRecordsProg}, {"tuple-wide", pairTupleWideProg}, {"tuple-record-counted", pairTupleRecordCountedProg}, {"tuple-record-flat", pairTupleRecordFlatProg}, {"record-heap-alias", pairRecordHeapAliasProg}, {"unpacked", pairUnpackedProg}, {"unpacked-callees", pairUnpackedCalleesProg}, {"value", pairValueProg}, {"value-outside", pairValueOutsideProg}}
	for _, prog := range progs {
		for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
			t.Run(prog.name+"/"+target, func(t *testing.T) {
				var stderr string
				var code int
				if target == "wasm32-wasi" && (prog.name == "suspend" || prog.name == "suspend-area" || prog.name == "unpacked-callees" || prog.name == "value-outside") {
					src := filepath.Join(t.TempDir(), "main.fern")
					if err := os.WriteFile(src, []byte(prog.src), 0o644); err != nil {
						t.Fatal(err)
					}
					stderr, code = runWasmCensus(t, cli.wasmComponent(t, src, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1"))
				} else {
					stderr, code = cli.exitOf(t, prog.src, target, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
				}
				if code != 0 {
					t.Errorf("exit %d, want 0 (1: a wrong value, 2: the loop allocated, 99: a count went under)\n%s", code, stderr)
				}
				if !strings.Contains(stderr, "live_bytes=0") {
					t.Errorf("%q, want every block freed", stderr)
				}
			})
		}
	}
}
