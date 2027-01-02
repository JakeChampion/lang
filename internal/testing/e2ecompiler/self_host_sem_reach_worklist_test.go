package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Each test below is false on the first turn and true later. semreach walks
// a block again only when a value from another block, a phi input or an
// edge into it changes. In two_stage, the phi of b keeps the constant 0
// until the block after the test walks again with a = 1. A missed walk
// folds a live test to false and drops the arm, so the exit code changes.
const semReachWorklistMain = `function late_flag(n: i32): i32 {
  let flag = 0;
  let total = 0;
  let i = 0;
  while (i < n) {
    if (flag == 1) {
      total += 100;
    }
    flag = 1;
    total += 1;
    i += 1;
  }
  return total;
}

function seed(n: i32): i32 {
  return n - n + 2;
}

function cut_call(n: i32): i32 {
  let k = 0;
  let out = 0;
  for i in 0..n {
    if (k == 2) {
      out += 10;
    }
    k = seed(i);
  }
  return out;
}

function two_stage(n: i32): i32 {
  let a = 0;
  let b = 0;
  let out = 0;
  let i = 0;
  while (i < n) {
    if (b == 2) {
      out += 100;
    }
    b = a + a;
    a = 1;
    i += 1;
  }
  return out;
}

function main(): i32 {
  return late_flag(3) - 200 + cut_call(3) + two_stage(4) - 200;
}
`

func TestSelfHostSemReachWalksAgainAfterABackEdge(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(semReachWorklistMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if _, code := cli.exitOfFile(t, path, target, nil); code != 23 {
			t.Errorf("%s: exit %d, want 23", target, code)
		}
	}
}

// A call of a callee that did not return yet cuts its block. When the callee
// gives its first result, the walk of the caller goes on from that call.
// `pick` returns a value that a different block joins, and `seven` returns
// before the first walk of `pick`, so no edge into the block of the return
// is new when `one` returns. The walk that goes on must thus publish the
// result of `pick` again. `chain` is cut three
// times in one block. `grow` gets a second result after its first result
// was 1. A stale result folds a live test in main and changes the exit code.
const semReachGoesOnMain = `@noinline function id(n: i32): i32 {
  return n;
}

@noinline function one(): i32 {
  return 1;
}

@noinline function seven(): i32 {
  return 7;
}

@noinline function pick(c: bool): i32 {
  let x = 0;
  if (c) {
    x = one();
  }
  if (c) {
    seven();
  }
  return x;
}

@noinline function a1(): i32 {
  return 1;
}

@noinline function a2(): i32 {
  return 2;
}

@noinline function a3(): i32 {
  return 3;
}

@noinline function chain(): i32 {
  return a1() + a2() * 10 + a3() * 100;
}

@noinline function late(): i32 {
  return 5;
}

@noinline function grow(k: i32): i32 {
  if (k > 3) {
    return late();
  }
  return 1;
}

function main(): i32 {
  let out = seven() - 7;
  if (pick(id(1) == 1) == 0) {
    out += 100;
  }
  if (chain() == 321) {
    out += 1;
  }
  if (grow(id(4)) == 1) {
    out += 50;
  }
  if (grow(id(0)) == 1) {
    out += 2;
  }
  return out;
}
`

func TestSelfHostSemReachGoesOnFromACutCall(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(semReachGoesOnMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if _, code := cli.exitOfFile(t, path, target, nil); code != 3 {
			t.Errorf("%s: exit %d, want 3", target, code)
		}
	}
}

// A call that takes a record cuts its block until a function makes a record
// of that type. The walk then goes on from that call. In `mixed`, the block
// is cut at `take_a` and at `take_b`, and the values after each cut decide
// the tests. `loops` reads the length of an array of records that has no
// record on the first turn. `never` has a call that waits for a record that
// only a later function makes. A walk that goes on from a wrong place folds a
// live test and changes the exit code.
const semReachRecordWaitMain = `struct A { n: i32 }
struct B { n: i32 }
struct C { n: i32 }

@noinline function take_a(a: A): i32 {
  return a.n;
}

@noinline function take_b(b: B): i32 {
  return b.n + 1;
}

@noinline function take_c(c: C): i32 {
  return c.n;
}

@noinline function mixed(): i32 {
  let flag = 0;
  let x = take_a(A { n: 4 });
  if (x == 4) {
    flag = 1;
  }
  let y = take_b(B { n: 6 });
  if (flag == 1 && y == 7) {
    return 1;
  }
  return 100;
}

@noinline function loops(n: i32): i32 {
  let cs: C[] = [];
  let out = 0;
  for i in 0..n {
    if (cs.len() > 0) {
      out += take_c(cs[0]);
    }
    cs = cs.append(C { n: 2 });
  }
  return out;
}

@noinline function never(cs: C[]): i32 {
  if (cs.len() == 0) {
    return 0;
  }
  return take_c(cs[0]) + 50;
}

function main(): i32 {
  return never([]) + mixed() + loops(3);
}
`

func TestSelfHostSemReachGoesOnFromARecordThatWasNotMade(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(semReachRecordWaitMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if _, code := cli.exitOfFile(t, path, target, nil); code != 5 {
			t.Errorf("%s: exit %d, want 5", target, code)
		}
	}
}

// A fact that a block read changes after the walk of the function, and only
// that block walks again. `kind` tests an enum before a call builds its first
// variant, and the next call builds the second one. `Never` gets no variant.
// `level` reads a field that gets its second value later, and `count` the
// length of an array whose first record is built later.
const semReachLateFactsMain = `import "std/i32";
import "std/process";
enum Shape { Dot, Line(i32), Box(i32) }
enum Never { Red(i32), Blue(i32) }
struct Knob { level: i32 }
struct Row { n: i32 }

@noinline function kind(s: Shape): i32 {
  return match (s) { Dot => 1, Line(n) => 10 + n, Box(n) => 20 + n };
}

@noinline function level(k: Knob): i32 {
  return if (k.level == 3) { 100 } else { 200 };
}

@noinline function count(rows: Row[]): i32 {
  return if (rows.len() == 0) { 1000 } else { 2000 };
}

@noinline function shade(xs: Never[]): i32 {
  let t = 5;
  for c in xs {
    t = t + match (c) { Red(r) => r, Blue(b) => b + 1 };
  }
  return t;
}

@noinline function line(k: i32): Shape { return Line(k); }
@noinline function boxed(k: i32): Shape { return Box(k); }
@noinline function low(): Knob { return Knob { level: 3 }; }
@noinline function high(): Knob { return Knob { level: 4 }; }
@noinline function rows(k: i32): Row[] { return if (k > 0) { [Row { n: k }] } else { [] }; }

function main(): i32 {
  let one = process.arguments().len().min(1);
  let total = shade([]) + count([]) + level(low()) + kind(line(one));
  total = total + kind(boxed(one)) + level(high()) + count(rows(one));
  return if (total == 5 + 1000 + 100 + 11 + 21 + 200 + 2000) { 0 } else { 1 };
}
`

func TestSelfHostSemReachReadsAFactThatChangesLate(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(semReachLateFactsMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if _, code := cli.exitOfFile(t, path, target, nil); code != 0 {
			t.Errorf("%s: exit %d, want 0", target, code)
		}
	}
}
