package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each update keeps a field or gives it a new value, so the field read and the
// new value join. The fields are an Option of a number, an Option of a record
// and a record. `chain` joins through an inner arm, `last` through a loop, and
// `either` takes the two arms from two fields. A round makes two boxes: an
// update reuses the box of an item that has no other holder.
const laidJoins = `import "std/bench";

struct At { sec: i64, nsec: i32 }

struct Item { size: Option[i64], seen: Option[At], at: At, n: i32 }

@noinline
function start(i: i32): Item {
  Item { size: None, seen: None, at: At { sec: i as i64, nsec: 1 }, n: i }
}

@noinline
function set(t: Item, fin: bool, v: i64): Item {
  let size = if fin { Some(v) } else { t.size };
  let seen = if v % 3 == 0 { Some(At { sec: v, nsec: t.n }) } else { t.seen };
  let at = if fin { At { sec: v + 1, nsec: 2 } } else { t.at };
  Item { ...t, size: size, seen: seen, at: at }
}

@noinline
function chain(t: Item, k: i32): Item {
  let size = if k % 4 == 0 { None } else if k % 4 == 1 { Some(k as i64) } else { t.size };
  Item { ...t, size: size }
}

@noinline
function either(a: Item, b: Item, k: bool): Item {
  let seen = if k { a.seen } else { b.seen };
  let at = if k { a.at } else { b.at };
  Item { ...a, seen: seen, at: at, n: a.n + 1 }
}

@noinline
function last(items: Item[]): i64 {
  let best: Option[i64] = None;
  for t in items {
    if t.n % 2 == 0 {
      best = t.size;
    }
  }
  if let Some(v) = best { v } else { -1 }
}

@noinline
function sum(t: Item): i64 {
  let n = t.at.sec * 3 + t.at.nsec as i64 + t.n as i64;
  if let Some(v) = t.size {
    n += v * 5;
  }
  if let Some(at) = t.seen {
    n += at.sec * 7 + at.nsec as i64 * 11;
  }
  n
}

function main(): i32 {
  let total = 0i64;
  let before = bench.alloc_count();
  for i in 0..1000 {
    let a = start(i);
    let b = chain(set(a, i % 2 == 0, i as i64), i);
    total += sum(b) * 31 + sum(either(a, b, i % 5 == 0));
  }
  let made = bench.alloc_count() - before;
  let items: Item[] = [];
  for i in 0..7 {
    items = items.append(set(start(i), i != 5, i as i64 * 10));
  }
  eprint(f"{total} {last(items)} {last([])} {items.map(sum).sum()}");
  if made > 2000 {
    eprint(f"{made} allocations");
    return 2;
  }
  0
}
`

const laidJoinsWant = "198242688 60 -1 2076\n"

func TestSelfHostLaidJoins(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, laidJoins, target, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (2: a field was boxed)\n%s", code, stderr)
			}
			if !strings.HasPrefix(stderr, laidJoinsWant) {
				t.Errorf("got:\n%swant:\n%s", stderr, laidJoinsWant)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

// held is spliced into claim, where its match joins the fields of the two arms.
// Nothing but that join and the body of held reads the Options whole, so they
// stay laid out in the box of State. first and at join the fields of two records.
// pick joins a field with a value that is not a field, so Loose.v stays a box.
const laidFieldJoins = `import "std/bench";
import "std/option";

enum Role { Control, Encoder, Decoder }

struct Mark { sec: i64, size: i32 }

struct State { control: Option[i64], encoder: Option[i64], decoder: Option[i64], mark: Mark, closed: i32, seen: i32[] }

struct Loose { v: Option[i64], n: i32 }

function (s: State) held(r: Role): Option[i64] {
  match r {
    Control => s.control,
    Encoder => s.encoder,
    Decoder => s.decoder,
  }
}

@noinline function (own s: State) claim(id: i64, r: Role): State {
  if s.held(r).is_some() {
    return State { ...s, closed: s.closed + 1 };
  }
  match r {
    Control => State { ...s, control: Some(id) },
    Encoder => State { ...s, encoder: Some(id) },
    Decoder => State { ...s, decoder: Some(id) },
  }
}

@noinline function first(a: State, b: State, left: bool): i64 {
  let o = if left { a.control } else { b.encoder };
  match o {
    Some(n) => n,
    None => 0 as i64 - 1,
  }
}

@noinline function at(a: State, b: State, left: bool): i64 {
  let m = if left { a.mark } else { b.mark };
  m.sec * 10 + m.size as i64
}

@noinline function pick(l: Loose, other: Option[i64]): i64 {
  let o = if l.n > 1 { l.v } else { other };
  o.unwrap_or(5 as i64)
}

@noinline function role(i: i32): Role {
  match i % 3 {
    0 => Control,
    1 => Encoder,
    _ => Decoder,
  }
}

@noinline function fresh(i: i64): State {
  State { control: None, encoder: None, decoder: None, mark: Mark { sec: i, size: 3 }, closed: 0, seen: [] }
}

function main(): i32 {
  let a = fresh(1 as i64);
  let b = fresh(2 as i64);
  let n: i64 = 0;
  let a0 = bench.alloc_count();
  for i in 0..1000 {
    a = a.claim(i as i64, role(i));
    b = b.claim(i as i64 + 7, role(i + 1));
    n = n + first(a, b, i % 2 == 0) + at(a, b, i % 2 == 1);
    let c = fresh(i as i64).claim(i as i64, role(i)).claim(i as i64, role(i));
    n = n + c.closed as i64 + first(c, c, i % 2 == 0);
  }
  let allocated = bench.alloc_count() - a0;
  n = n + pick(Loose { v: Some(4 as i64), n: 2 }, None) + pick(Loose { v: None, n: 1 }, Some(9 as i64));
  print(n.to_string() + " " + a.closed.to_string() + " " + b.closed.to_string() + " " + allocated.to_string());
  if n != 188346 || a.closed != 997 || b.closed != 997 {
    return 1;
  }
  if allocated > 1000 {
    return 2;
  }
  return 0;
}
`

func TestSelfHostLaidJoinsOfFields(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(laidFieldJoins), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value, 2: a field was boxed)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}
