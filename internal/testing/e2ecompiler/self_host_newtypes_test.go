package e2ecompiler

import (
	"strings"
	"testing"
)

// newtypes has structs of one integer field at each place that a value can
// have: a local, a parameter, a result, a field, a payload, a tuple, an array,
// an Option, a cell, a type argument, and a capture of both kinds of closure.
// The last loop allocates one box for each event and one for the program.
const newtypes = `import "core/cmp";
import "std/array";
import "std/bench";
import "std/i64";
import "std/option";

// A newtype of each integer type.
@derive(cmp.Eq, cmp.Display, cmp.Ord)
struct Id { n: i64 }
@derive(cmp.Eq)
struct Port { n: i32 }
@derive(cmp.Eq)
struct Mark { n: u32 }
@derive(cmp.Eq)
struct Word { n: u64 }

// Each of these keeps its box: the key of a map, a value of a dyn type, a
// member of a union, a struct with a finalizer.
@derive(cmp.Eq, cmp.Hash)
struct Key { n: i32 }
struct Named { n: i32 }
struct Left { n: i32 }
struct Right { n: i64 }
enum Side { Left(Left), Right(Right) }

trait Speaks { function (self: Self) speak(): string; }
impl Speaks for Named { function (x: Named) speak(): string { f"named {x.n}" } }

struct Holder { id: Id, last: Option[Id], all: Id[], port: Port, pair: (Id, Port) }
@derive(cmp.Eq)
enum Event { Opened(Id), Moved(Id, string), Closed { id: Id, port: Port }, Quiet }
enum Box[T] { Full(T, i32), Empty }
struct Pair[A, B] { a: A, b: B }

@noinline function next(id: Id): Id { Id { n: id.n + 1i64 } }
@noinline function event(id: Id): Event {
  match id.n % 4i64 {
    0i64 => Opened(id),
    1i64 => Moved(next(id), "x"),
    2i64 => Closed { id: id, port: Port { n: id.n as i32 } },
    _ => Quiet,
  }
}
@noinline function of(e: Event): Option[Id] {
  match e {
    Opened(id) => Some(id),
    Moved(id, _) => Some(id),
    Closed { id, port } => if port.n > 5 { Some(next(id)) } else { Some(id) },
    Quiet => None,
  }
}
@noinline function full[T](v: T): Box[T] { Full(v, 3) }
@noinline function show[T: cmp.Display](b: Box[T]): string {
  match b { Full(v, k) => f"{v}/{k}", Empty => "-" }
}
@noinline function above(ids: Id[], low: Id): Id[] { ids.filter((x: Id): bool => x.n > low.n) }
@noinline function applied(f: (Id) => Id, id: Id): Id { f(id) }
@noinline function adder(by: Id, port: Port): (Id) => Id { (x: Id): Id => Id { n: x.n + by.n + port.n as i64 } }
@noinline function run(own f: once (i64) => Id): Id { f(2i64) }
@noinline function taken(id: Id, port: Port, last: Option[Id], ids: Id[]): Id {
  run(once (k: i64): Id => Id { n: id.n * k + port.n as i64 + last.unwrap_or(id).n + ids.append(id).len() as i64 })
}
@noinline function side(i: i32): Side { if i % 2 == 0 { Left(Left { n: i }) } else { Right(Right { n: i as i64 }) } }
@noinline function weight(s: Side): i64 { match s { Left(l) => l.n as i64, Right(r) => r.n * 2i64 } }
@noinline function dense(p: Port): i32 { match p.n { 0 => 11, 1 => 5, 2 => 23, 3 => 7, 4 => 31, 5 => 2, _ => 1 } }
@noinline function said(x: dyn Speaks): string { x.speak() }

function main(): i32 {
  let h = Holder { id: Id { n: 5i64 }, last: None, all: [], port: Port { n: 2 }, pair: (Id { n: 9i64 }, Port { n: 4 }) };
  for i in 0..12 {
    let got = of(event(h.id));
    h = Holder { ...h, id: next(h.id), last: got, all: match got { Some(id) => h.all.append(id), None() => h.all }, pair: (next(h.pair.0), h.pair.1) };
  }
  eprint(f"{h.id} {h.last.is_some()} {h.all.len()} {h.port.n} {h.pair.0} {h.pair.1.n}");
  eprint(f"{above(h.all, Id { n: 9i64 }).len()} {h.all.contains(Id { n: 6i64 })} {h.all[1] < h.all[2]}");
  let ids = [Id { n: 3i64 }, Id { n: 1i64 }, Id { n: 2i64 }];
  let turned = [Port { n: 1 }, Port { n: 2 }, Port { n: 3 }].swap(0, 2).reverse().concat([h.port]).slice(1, 4);
  eprint(f"{ids.swap(0, 2).swap(1, 1).map((i: Id): string => i.n.to_string()).join(" ")}, {turned.map((p: Port): string => p.n.to_string()).join(" ")}");
  let big = Id { n: 5000000000i64 };
  eprint(f"{applied(adder(big, h.port), h.id)}");
  eprint(f"{taken(big, h.port, None, h.all)} {taken(h.id, h.port, Some(big), [])}");
  let m: Map[Key, Id] = Map { };
  m = m.insert(Key { n: 3 }, big);
  eprint(f"{m.get(Key { n: 3 }).unwrap_or(h.id)} {m.contains(Key { n: 4 })}");
  eprint(f"{show(full(big))} {show(full(7i64))}");
  let p = Pair { a: big, b: Pair { a: Port { n: 1 }, b: [big] } };
  let q = Pair { a: 1i64, b: Pair { a: 1, b: [2i64] } };
  eprint(f"{p.a} {p.b.a.n} {p.b.b[0]} {q.a} {q.b.a} {q.b.b[0]}");
  let cell = cell_new(big);
  cell.set(next(cell.get()));
  eprint(f"{cell.get()} {Mark { n: 4000000000u32 }.n} {Word { n: 18000000000000000000u64 } == Word { n: 1u64 }}");
  eprint(f"{weight(side(4))} {weight(side(5))} {said(Named { n: 8 })} {dense(h.port)} {dense(Port { n: 4 })}");
  let before = bench.alloc_count();
  let id = Id { n: 0i64 };
  let seen = 0i64;
  for i in 0..1000 {
    id = next(id);
    seen += id.n;
    if let Some(x) = of(Opened(id)) { seen += x.n; }
  }
  eprint(f"{seen} {bench.alloc_count() - before}");
  0
}
`

const newtypesWant = `Id { n: 17 } true 9 2 Id { n: 21 } 4
6 true true
2 1 3, 2 3 2
Id { n: 5000000019 }
Id { n: 15000000012 } Id { n: 5000000037 }
Id { n: 5000000000 } false
Id { n: 5000000000 }/3 7/3
Id { n: 5000000000 } 1 Id { n: 5000000000 } 1 1 2
Id { n: 5000000001 } 4000000000 false
4 10 named 8 23 31
1001000 1001
`

// A struct of one integer field is that integer at run time.
func TestSelfHostNewtypes(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, newtypes, target, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0\n%s", code, stderr)
			}
			if !strings.HasPrefix(stderr, newtypesWant) {
				t.Errorf("got:\n%swant:\n%s", stderr, newtypesWant)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}
