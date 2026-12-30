package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `xs.with(i, T { ...xs[i], f: v })` writes the element in place when the two
// indices are equal: one name, equal constants, equal arithmetic, or equal
// calls of a pure function of scalars. A call that has an effect runs each
// time, and a call on one side of a branch does not give its value to the
// other side.
func TestSelfHostEqualIndexUpdatesInPlace(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(equalIndexMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const equalIndexMain = `import "std/bench";

enum Side { Left, Right }
struct Entry { n: i64, m: i64, log: i32[] }
struct Rack { entries: Entry[], tag: string }
enum Item { Num(i32[]), Word(string), Gap }

function (s: Side) index(): i32 {
  return match (s) { Left => 0, Right => 1 };
}

function wrapped(i: i32): i32 {
  return (i * 3 + 1) % 2;
}

function bumped(e: Entry): i64 {
  return e.n + 1i64;
}

@noinline function named(r: Rack, i: i32): Rack {
  return Rack { ...r, entries: r.entries.with(i, Entry { ...r.entries[i], n: bumped(r.entries[i]) }) };
}

@noinline function constant(r: Rack): Rack {
  return Rack { ...r, entries: r.entries.with(1, Entry { ...r.entries[1], n: bumped(r.entries[1]) }) };
}

@noinline function sum(r: Rack, i: i32): Rack {
  return Rack { ...r, entries: r.entries.with(i + 1, Entry { ...r.entries[i + 1], n: bumped(r.entries[i + 1]) }) };
}

@noinline function called(r: Rack, s: Side): Rack {
  return Rack { ...r, entries: r.entries.with(s.index(), Entry { ...r.entries[s.index()], n: bumped(r.entries[s.index()]) }) };
}

@noinline function of_number(r: Rack, i: i32): Rack {
  return Rack { ...r, entries: r.entries.with(wrapped(i), Entry { ...r.entries[wrapped(i)], n: bumped(r.entries[wrapped(i)]) }) };
}

// The two indices differ, so the element that the update reads stays.
@noinline function moved(r: Rack, i: i32): Rack {
  return Rack { ...r, entries: r.entries.with(i + 1, Entry { ...r.entries[i], n: bumped(r.entries[i + 1]) }) };
}

function counted(hits: Cell[i32], i: i32): i32 {
  hits.set(hits.get() + 1);
  return i;
}

@noinline function branched(s: Side, up: bool): i32 {
  if (up) {
    return s.index() + 10;
  }
  return s.index() + 20;
}

// The guard and the payload read the element at equal constants in two blocks.
@noinline function guarded(items: Item[], wide: bool): i32 {
  let n = 0;
  if let Num(a) = items[0] {
    if let Num(b) = items[0] {
      n += a.len() + b.len();
    }
  }
  if (wide) {
    n += match (items[1]) { Word(w) => w.len(), _ => 0 };
  }
  return n + match (items[1]) { Word(w) => w.len(), Num(a) => a[0], Gap => 0 };
}

function rack(): Rack {
  return Rack { entries: [Entry { n: 0i64, m: 5i64, log: [1] }, Entry { n: 0i64, m: 7i64, log: [2, 3] }], tag: "t" };
}

function in_place(name: string, start: i64, r: Rack): i32 {
  let used = bench.alloc_count() - start;
  if (used > 20i64 || r.entries[0].n + r.entries[1].n != 1000i64 || r.entries[1].log.len() != 2) {
    eprint(name + ": " + used.to_string() + " allocations in 1000 updates");
    return 1;
  }
  return 0;
}

function main(): i32 {
  let bad = 0;
  let r = rack();
  let start = bench.alloc_count();
  for i in 0..1000 { r = named(r, i % 2); }
  bad += in_place("named", start, r);
  r = rack();
  start = bench.alloc_count();
  for _ in 0..1000 { r = constant(r); }
  bad += in_place("constant", start, r);
  r = rack();
  start = bench.alloc_count();
  for i in 0..1000 { r = sum(r, i % 2 - 1); }
  bad += in_place("sum", start, r);
  r = rack();
  start = bench.alloc_count();
  for i in 0..1000 { r = called(r, if (i % 2 == 0) { Left } else { Right }); }
  bad += in_place("called", start, r);
  r = rack();
  start = bench.alloc_count();
  for i in 0..1000 { r = of_number(r, i); }
  bad += in_place("of_number", start, r);

  r = moved(rack(), 0);
  if (r.entries[0].log.len() != 1 || r.entries[1].log.len() != 1 || r.entries[1].m != 5i64) {
    eprint("moved");
    bad += 1;
  }
  let hits = cell_new(0);
  let xs = [4, 5];
  xs = xs.with(counted(hits, 1), xs[counted(hits, 1)] + xs[counted(hits, 1)]);
  if (hits.get() != 3 || xs[1] != 10) {
    eprint("counted " + hits.get().to_string());
    bad += 1;
  }
  if (branched(Right, true) * 100 + branched(Left, false) != 1120) {
    eprint("branched");
    bad += 1;
  }
  let items: Item[] = [Num([1, 2, 3]), Word("four")];
  if (guarded(items, true) != 14 || guarded(items, false) != 10 || guarded([Gap, Num([9])], true) != 9) {
    eprint("guarded");
    bad += 1;
  }
  return bad;
}
`
