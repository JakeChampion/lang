package e2ecompiler

import (
	"strings"
	"testing"
)

// laidVariants builds, in each round, one box for each variant and for each
// string that is not a constant, and nothing for the identifiers, the points
// and the Options in them. Whole.at is used whole, and so stays a box. Reply
// has one field at most in each variant, so it returns in words.
const laidVariants = `import "core/cmp";
import "std/bench";
import "std/i64";

@derive(cmp.Eq)
struct Id { n: i64 }

struct Point { x: i32, y: f64 }

@derive(cmp.Eq)
enum Event { Opened(Id, string), Moved { id: Id, by: i32, done: bool, open: bool }, Closed(Id, Option[i64]), Quiet }

enum Shape { Dot(Point, Id), Line(Point, Point), Bare }

enum Reply { Named(Id), Placed(Point), Silent }

enum Box[T] { Full(Id, T), Empty }

enum Whole { At(Point, i32), Nowhere }

@noinline function event(i: i64): Event {
  if i % 4i64 == 0i64 {
    return Opened(Id { n: i }, "open");
  }
  if i % 4i64 == 1i64 {
    return Moved { id: Id { n: i }, by: 3, done: i % 8i64 == 1i64, open: true };
  }
  if i % 4i64 == 2i64 {
    return Closed(Id { n: i }, if i % 8i64 == 2i64 { None } else { Some(i) });
  }
  Quiet
}

@noinline function id_of(e: Event): i64 {
  match e {
    Opened(id, _) => id.n,
    Moved { id, .. } => id.n,
    Closed(id, _) => id.n,
    Quiet => 0i64,
  }
}

@noinline function weight(e: Event): i64 {
  match e {
    Opened(id, s) => id.n + s.len() as i64,
    Moved { id, by, done, open } => id.n + by as i64 + (if done { 100i64 } else { 0i64 }) + (if open { 1i64 } else { 0i64 }),
    Closed(id, Some(code)) => id.n + code,
    Closed(id, None()) => id.n + 7i64,
    Quiet => 1i64,
  }
}

@noinline function moved_on(e: Event): Event {
  match e {
    Opened(id, s) => Opened(Id { n: id.n + 1i64 }, s),
    Closed(id, code) => Closed(id, code),
    _ => e,
  }
}

@noinline function shape(i: i32): Shape {
  let p = Point { x: i, y: i as f64 };
  if i % 3 == 0 {
    return Dot(p, Id { n: i as i64 });
  }
  if i % 3 == 1 {
    return Line(p, Point { x: 1, y: 2.0 });
  }
  Bare
}

@noinline function area(s: Shape): i64 {
  match s {
    Dot(p, id) => p.x as i64 + id.n,
    Line(a, b) => (a.y * b.y) as i64 + b.x as i64,
    Bare => 0i64,
  }
}

@noinline function reply(i: i32): Reply {
  if i % 3 == 0 {
    return Named(Id { n: i as i64 });
  }
  if i % 3 == 1 {
    return Placed(Point { x: i, y: 0.5 });
  }
  Silent
}

@noinline function read(r: Reply): i64 {
  match r {
    Named(id) => id.n,
    Placed(p) => p.x as i64,
    Silent => 0i64,
  }
}

@noinline function full[T](i: i64, v: T): Box[T] {
  Full(Id { n: i }, v)
}

@noinline function key[T](b: Box[T]): i64 {
  match b {
    Full(id, _) => id.n,
    Empty => 0i64,
  }
}

@noinline function points(w: Whole): Point[] {
  match w {
    At(p, _) => [p],
    Nowhere => [],
  }
}

function main(): i32 {
  let n = 0i64;
  let a0 = bench.alloc_count();
  for i in 0..1000 {
    n += weight(moved_on(event(i as i64)));
    n += area(shape(i));
  }
  let events = bench.alloc_count() - a0;
  let kept: Event[] = [];
  for i in 0..100 {
    kept = kept.append(event(i as i64));
  }
  let same = 0;
  for i in 0..100 {
    n += id_of(kept[i]);
    if kept[i] == event(i as i64) && kept[i] != event(i as i64 + 4i64) {
      same += 1;
    }
  }
  for i in 0..30 {
    n += read(reply(i)) + key(full(i as i64, "text")) + key(full(i as i64, [i]));
    n += points(At(Point { x: i, y: 1.5 }, i))[0].x as i64;
  }
  print(f"{n} {same} {events}");
  if n != 1124468i64 || same != 75 {
    return 1;
  }
  if events > 1920i64 { 2 } else { 0 }
}
`

// An array of records of numbers has no box for an element, also when a field
// is a record of numbers itself.
const flatLaidRecords = `import "std/bench";
import "std/i64";

struct Id { n: i64 }

struct Req { id: Id, size: i32 }

@noinline function filled(n: i32): Req[] {
  let out: Req[] = [];
  for i in 0..n {
    out = out.append(Req { id: Id { n: i as i64 }, size: i });
  }
  out
}

@noinline function find(rs: Req[], id: Id): i32 {
  for i in 0..rs.len() {
    if rs[i].id.n == id.n {
      return rs[i].size;
    }
  }
  -1
}

function main(): i32 {
  let a0 = bench.alloc_count();
  let rs = filled(1000);
  let allocated = bench.alloc_count() - a0;
  rs = rs.with(5, Req { ...rs[5], size: 77 });
  let total = 0i64;
  for r in rs {
    total += r.id.n + r.size as i64;
  }
  print(f"{find(rs, Id { n: 5i64 })} {find(rs, Id { n: 999i64 })} {total} {allocated}");
  if find(rs, Id { n: 5i64 }) != 77 || find(rs, Id { n: 999i64 }) != 999 || total != 999072i64 {
    return 1;
  }
  if allocated > 20i64 { 2 } else { 0 }
}
`

func TestSelfHostLaidVariants(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct{ name, src string }{
		{"variants", laidVariants},
		{"flat", flatLaidRecords},
	} {
		for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
			t.Run(tc.name+"/"+target, func(t *testing.T) {
				stderr, code := cli.exitOf(t, tc.src, target, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
				if code != 0 {
					t.Errorf("exit %d, want 0 (1: a wrong value, 2: a field was boxed)\n%s", code, stderr)
				}
				if !strings.Contains(stderr, "live_bytes=0") {
					t.Errorf("%q, want every block freed", stderr)
				}
			})
		}
	}
}
