package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// has returns the result of its self call through `||`, and below through
// `&&` in the arm of a value match. far is the same walk with statements.
// probe keeps its list after each walk.
const borrowedWalkProg = `enum List { Nil, Cons(i32, List) }

function has(xs: List, k: i32): bool {
  return match (xs) { Nil => false, Cons(v, rest) => v == k || has(rest, k) };
}

function below(xs: List, k: i32): bool {
  return match (xs) { Nil => true, Cons(v, rest) => v < k && below(rest, k) };
}

function far(xs: List, k: i32, gap: i32): bool {
  match (xs) {
    Nil => {
      return true;
    },
    Cons(v, rest) => {
      if (v == k || v == k + gap || v == k - gap) {
        return false;
      }
      return far(rest, k, gap + 1);
    }
  }
}

@noinline function probe(xs: List, k: i32): i32 {
  let total = 0;
  if (has(xs, k)) {
    total += 1;
  }
  if (below(xs, 100)) {
    total += 2;
  }
  if (far(xs, 500, 1)) {
    total += 4;
  }
  if (has(xs, k + 1000)) {
    total += 8;
  }
  return total;
}

@noinline function build(n: i32): List {
  let xs = Nil;
  for i in 0..n {
    xs = Cons(i, xs);
  }
  return xs;
}

function main(): i32 {
  let xs = build(50);
  let sum = 0;
  for round in 0..6 {
    sum += probe(xs, round * 7);
  }
  return sum;
}
`

// A walk that is a self tail call becomes a loop, also when the result of the
// call returns through the join of `&&` or `||` (ssasem.returned_self_calls).
// The walk is then inlined, and its loop borrows the list that the caller
// keeps (ownership.kept_alive, ssaunits.borrows_entry): probe counts nothing
// and calls no release.
func TestSelfHostWalkOfAKeptListBorrows(t *testing.T) {
	h := selfHostCLIForHost(t)
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "walk.fern")
	if err := os.WriteFile(src, []byte(borrowedWalkProg), 0o644); err != nil {
		t.Fatal(err)
	}
	counts := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)^\s+(addl|subl) \$1, -8\(|call __fn___sem_(release|drop)_|call __fn___fern_box_dec`),
		"arm64-linux":  regexp.MustCompile(`(?m)^\s+stur w\d+, \[x\d+, #-8\]|bl __fn___sem_(release|drop)_|bl __fn___fern_box_dec`),
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		text := string(asm)
		at := strings.Index(text, "\n__fn_probe.r:\n")
		if at < 0 {
			t.Fatalf("%s: no probe in the listing", target)
		}
		body := text[at:]
		if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
			body = body[:end]
		}
		if strings.Contains(body, "__fn_has") || strings.Contains(body, "__fn_below") || strings.Contains(body, "__fn_far") {
			t.Errorf("%s: probe calls a walk, so the walks are not loops in probe:\n%s", target, body)
		}
		if m := counts[target].FindString(body); m != "" {
			t.Errorf("%s: probe counts or releases the list that it keeps (%q):\n%s", target, strings.TrimSpace(m), body)
		}
	}
	// Each of the six rounds finds its key, and the two other walks pass.
	const want = 6 * (1 + 2 + 4)
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, borrowedWalkProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "borrowed-walk", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}

// lookup is a method that calls itself on a part of its receiver. probe keeps
// its scope after each lookup.
const borrowedMethodWalkProg = `struct Scope { outer: Option[Scope], names: string[], values: i32[] }

@noinline function (e: Scope) lookup(name: string): i32 {
  let i = e.names.len() - 1;
  while (i >= 0) {
    if (e.names[i] == name) {
      return e.values[i];
    }
    i -= 1;
  }
  return match (e.outer) { Some(parent) => parent.lookup(name), None => 0 };
}

@noinline function probe(e: Scope, name: string): i32 {
  return e.lookup(name) + e.lookup("c") + e.lookup("none");
}

function main(): i32 {
  let g = Scope { outer: None, names: ["a", "b"], values: [1, 2] };
  let f = Scope { outer: Some(g), names: ["c"], values: [4] };
  let sum = 0;
  for round in 0..3 {
    sum += probe(f, "a") + probe(f, "b");
  }
  return sum;
}
`

// The graph of a method has the bare name of the method, and a call has the
// name of the receiver type before it. The inference finds the row and the
// self calls of a method by the name of the call, so the walk borrows a
// receiver that each caller keeps: lookup counts nothing and calls no
// release.
func TestSelfHostMethodWalkOfAKeptChainBorrows(t *testing.T) {
	counts := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)^\s+(addl|subl) \$1, -8\(|call __fn___sem_(release|drop)_|call __fn___fern_box_dec|call __fn___fern_str_free`),
		"arm64-linux":  regexp.MustCompile(`(?m)^\s+stur w\d+, \[x\d+, #-8\]|bl __fn___sem_(release|drop)_|bl __fn___fern_box_dec|bl __fn___fern_str_free`),
	}
	// Each round reads a (1) and b (2), and c (4) two times.
	checkMethodWalkBorrows(t, borrowedMethodWalkProg, "borrowed-method-walk", counts, 3*(1+2+4+4))
}

// lookup returns a value whose type can hold the scope, as interp.Value can
// hold an Env.
const borrowedHoldingWalkProg = `struct Num { n: i32 }
struct Text { s: string }
struct Clo { s: Scope }
enum Val { Num(Num), Text(Text), Clo(Clo) }

struct Scope { outer: Option[Scope], names: string[], values: Val[] }

@noinline function (e: Scope) lookup(name: string): Val {
  let i = e.names.len() - 1;
  while (i >= 0) {
    if (e.names[i] == name) {
      return e.values[i];
    }
    i -= 1;
  }
  return match (e.outer) { Some(parent) => parent.lookup(name), None => Num(Num { n: 0 }) };
}

function num(v: Val): i32 {
  if let Num(x) = v {
    return x.n;
  }
  return 0;
}

@noinline function probe(e: Scope, name: string): i32 {
  return num(e.lookup(name)) + num(e.lookup("c")) + num(e.lookup("none"));
}

function main(): i32 {
  let g = Scope { outer: None, names: ["a", "b"], values: [Num(Num { n: 1 }), Num(Num { n: 2 })] };
  let f = Scope { outer: Some(g), names: ["c"], values: [Num(Num { n: 4 })] };
  let sum = 0;
  for round in 0..3 {
    sum += probe(f, "a") + probe(f, "b");
  }
  return sum;
}
`

// A self call is not a reason to count a slot, also when the result type can
// hold the parameter (semsource.quiet_slots). lookup retains the value that it
// returns, and it releases no scope.
func TestSelfHostMethodWalkWithAHoldingResultBorrows(t *testing.T) {
	counts := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)call __fn___sem_(release|drop)_|call __fn___fern_box_dec`),
		"arm64-linux":  regexp.MustCompile(`(?m)bl __fn___sem_(release|drop)_|bl __fn___fern_box_dec`),
	}
	checkMethodWalkBorrows(t, borrowedHoldingWalkProg, "borrowed-holding-walk", counts, 3*(1+2+4+4))
}

// lookup is spliced into read. Its last arm builds a V before read takes the
// result apart, and read keeps the scope that slot_named walks.
const borrowedRebuildingWalkProg = `enum V { VI(i32), VS(string) }

struct E { outer: Option[E], names: string[], values: V[] }

@noinline function (e: E) slot_named(name: string): V {
  let i = e.names.len() - 1;
  while (i >= 0) {
    if (e.names[i] == name) {
      return e.values[i];
    }
    i -= 1;
  }
  return match (e.outer) { Some(parent) => parent.slot_named(name), None => VS("undefined: " + name) };
}

function (e: E) lookup(name: string): V {
  return e.slot_named(name);
}

@noinline function read(e: E, name: string): i32 {
  return match (e.lookup(name)) { VI(n) => n, VS(_) => 100 };
}

function main(): i32 {
  let g = E { outer: None, names: ["a"], values: [VI(1)] };
  let f = E { outer: Some(g), names: ["b", "c"], values: [VI(2), VI(4)] };
  let sum = 0;
  for round in 0..3 {
    sum += read(f, "a") + read(f, "c") + read(f, "none");
  }
  return sum - 300;
}
`

// A take-apart supplies a construction only when the construction can run
// after it (ownership.reusable). A parameter is owned for an eager slot only
// while no caller keeps it (ownership.owned_root). So read and the walk borrow
// the scope that each caller keeps.
func TestSelfHostRebuildingWalkOfAKeptChainBorrows(t *testing.T) {
	counts := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`call __fn___sem_(release|drop)_E\.`),
		"arm64-linux":  regexp.MustCompile(`bl __fn___sem_(release|drop)_E\.`),
	}
	h := selfHostCLIForHost(t)
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "walk.fern")
	if err := os.WriteFile(src, []byte(borrowedRebuildingWalkProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		text := string(asm)
		for _, fn := range []string{"read", "E__slot_named"} {
			at := strings.Index(text, "\n__fn_"+fn+".r:\n")
			if at < 0 {
				t.Fatalf("%s: no %s in the listing", target, fn)
			}
			body := text[at:]
			if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
				body = body[:end]
			}
			if m := counts[target].FindString(body); m != "" {
				t.Errorf("%s: %s releases the scope that its caller keeps (%q):\n%s", target, fn, strings.TrimSpace(m), body)
			}
		}
	}
	// Each round reads a (1), c (4) and none (100).
	const want = 3*(1+4+100) - 300
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, borrowedRebuildingWalkProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "borrowed-rebuilding-walk", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}

// subst builds a part of its Sub into the result, and step hands a part of its
// Prog to subst. script keeps the Prog for each command, and main keeps it for
// each round, as sed keeps its program for each line.
const keptPartsProg = `struct Sub { pat: u8[], rep: u8[] }
struct Cmd { op: i32, sub: i32 }
struct Prog { cmds: Cmd[], subs: Sub[] }
struct Run { ps: u8[], n: i32 }

@noinline function subst(p: Prog, own r: Run, s: Sub): Run {
  if (r.ps.len() >= s.pat.len()) {
    return Run { ...r, ps: s.rep, n: r.n + p.cmds.len() };
  }
  return r;
}

@noinline function step(p: Prog, own r: Run, cmd: Cmd): Run {
  if (cmd.op == 2) {
    return subst(p, r, p.subs[cmd.sub]);
  }
  return Run { ...r, n: r.n + cmd.op };
}

@noinline function script(p: Prog, own r0: Run): Run {
  let r = r0;
  for pc in 0..p.cmds.len() {
    r = step(p, r, p.cmds[pc]);
  }
  return r;
}

function main(): i32 {
  let p = Prog { cmds: [Cmd { op: 1, sub: 0 }, Cmd { op: 2, sub: 1 }], subs: [Sub { pat: [1u8], rep: [2u8] }, Sub { pat: [], rep: [3u8, 4u8] }] };
  let r = Run { ps: [5u8], n: 0 };
  for round in 0..5 {
    r = script(p, r);
  }
  return r.n + r.ps.len();
}
`

// A frame counts a parameter that it only reads a part of only while each
// caller gives it a value that dies at the call (ownership.carry_out). Each
// caller here keeps its Prog, so step and script borrow it, and subst borrows
// its Sub: none of them releases one.
func TestSelfHostPartOfAKeptParameterBorrows(t *testing.T) {
	counts := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`call __fn___sem_(release|drop)_(Prog|Sub)\.`),
		"arm64-linux":  regexp.MustCompile(`bl __fn___sem_(release|drop)_(Prog|Sub)\.`),
	}
	h := selfHostCLIForHost(t)
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "parts.fern")
	if err := os.WriteFile(src, []byte(keptPartsProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		text := string(asm)
		for _, fn := range []string{"subst", "step", "script"} {
			at := strings.Index(text, "\n__fn_"+fn+".r:\n")
			if at < 0 {
				t.Fatalf("%s: no %s in the listing", target, fn)
			}
			body := text[at:]
			if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
				body = body[:end]
			}
			if m := counts[target].FindString(body); m != "" {
				t.Errorf("%s: %s releases a parameter that its caller keeps (%q):\n%s", target, fn, strings.TrimSpace(m), body)
			}
		}
	}
	// Each round adds 1 for the first command and 2 for the substitution, and
	// the last substitution leaves two bytes.
	const want = 5*(1+2) + 2
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, keptPartsProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "kept-parts", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}

// checkMethodWalkBorrows requires that Scope.lookup in prog has no match of
// counts, and that prog exits with want and a balanced census.
func checkMethodWalkBorrows(t *testing.T, prog, label string, counts map[string]*regexp.Regexp, want int) {
	t.Helper()
	h := selfHostCLIForHost(t)
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "walk.fern")
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		text := string(asm)
		at := strings.Index(text, "\n__fn_Scope__lookup.r:\n")
		if at < 0 {
			t.Fatalf("%s: no lookup in the listing", target)
		}
		body := text[at:]
		if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
			body = body[:end]
		}
		if m := counts[target].FindString(body); m != "" {
			t.Errorf("%s: lookup counts or releases the scope that its caller keeps (%q):\n%s", target, strings.TrimSpace(m), body)
		}
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, prog, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, label, stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}

// down is a method whose last action is a call of itself.
const tailMethodProg = `struct Step { by: i32 }

@noinline function (s: Step) down(n: i32, acc: i32): i32 {
  if (n <= 0) {
    return acc;
  }
  return s.down(n - s.by, acc + 1);
}

function main(): i32 {
  let one = Step { by: 1 };
  let three = Step { by: 3 };
  return one.down(20, 0) + three.down(20, 0);
}
`

// ssasem.tail_recursion finds the self calls of a method by the name of the
// call, so the method is a loop: its listing has no jump and no call to its
// own entry.
func TestSelfHostTailRecursiveMethodIsALoop(t *testing.T) {
	h := selfHostCLIForHost(t)
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "down.fern")
	if err := os.WriteFile(src, []byte(tailMethodProg), 0o644); err != nil {
		t.Fatal(err)
	}
	self := regexp.MustCompile(`(?m)^\s+(jmp|call|b|bl) __fn_Step__down`)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		text := string(asm)
		at := strings.Index(text, "\n__fn_Step__down.r:\n")
		if at < 0 {
			t.Fatalf("%s: no down in the listing", target)
		}
		body := text[at:]
		if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
			body = body[:end]
		}
		if m := self.FindString(body); m != "" {
			t.Errorf("%s: down reaches its own entry (%q), so it is not a loop:\n%s", target, strings.TrimSpace(m), body)
		}
	}
	// 20 steps by 1, and 7 steps by 3.
	const want = 20 + 7
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
}

// sum and count walk with a cursor in a while loop. after returns its cursor,
// and tails puts the rest of its cursor in a new cell at each step. probe
// owns its list and reads it after the walks. bagged owns a record, and its
// cursor starts at a part of that record. emptied takes its list from a cell
// that each step empties.
const whileWalkProg = `enum List { Nil, Cons(i32, List) }

function sum(xs: List): i32 {
  let cur = xs;
  let total = 0;
  while (true) {
    match (cur) {
      Nil => {
        return total;
      },
      Cons(v, rest) => {
        total += v;
        cur = rest;
      }
    }
  }
  return total;
}

function count(xs: List): i32 {
  let cur = xs;
  let n = 0;
  while (true) {
    match (cur) {
      Nil => {
        return n;
      },
      Cons(_, rest) => {
        n += 1;
        cur = rest;
      }
    }
  }
  return n;
}

// The cells of xs after its first n cells. The cursor leaves the loop.
function after(xs: List, n: i32): List {
  let cur = xs;
  for i in 0..n {
    match (cur) {
      Nil => {},
      Cons(_, rest) => {
        cur = rest;
      }
    }
  }
  return cur;
}

// Each step puts the rest of the cursor in a new cell.
function tails(xs: List): i32 {
  let cur = xs;
  let kept = Nil;
  let n = 0;
  while (true) {
    match (cur) {
      Nil => {
        return n + count(kept);
      },
      Cons(v, rest) => {
        kept = Cons(v, rest);
        n += 1;
        cur = rest;
      }
    }
  }
  return n;
}

function first(xs: List): i32 {
  return match (xs) { Nil => 0, Cons(v, _) => v };
}

@noinline function probe(n: i32): i32 {
  let xs = build(n);
  let total = sum(xs) + count(xs) * 100;
  return total + first(xs);
}

@noinline function mixed(xs: List): i32 {
  let rest = after(xs, 3);
  return sum(rest) + tails(xs) + count(xs);
}

@noinline function gone(n: i32): i32 {
  let rest = after(build(n), 2);
  return sum(rest);
}

struct Bag { items: List, size: i32 }

function bag_sum(b: Bag): i32 {
  let cur = b.items;
  let total = 0;
  while (true) {
    match (cur) {
      Nil => {
        return total;
      },
      Cons(v, rest) => {
        total += v;
        cur = rest;
      }
    }
  }
  return total;
}

@noinline function size_of(b: Bag): i32 {
  return b.size;
}

// The cursor starts at a part of a record that the function owns.
@noinline function bagged(n: i32): i32 {
  let b = Bag { items: build(n), size: n };
  return bag_sum(b) + size_of(b);
}

// Each step empties the cell that the list came from.
@noinline function emptied(n: i32): i32 {
  let c: Cell[List] = cell_new(build(n));
  let first = c.get();
  let cur = first;
  let total = 0;
  while (true) {
    match (cur) {
      Nil => {
        return total + count(first) + count(c.get());
      },
      Cons(v, rest) => {
        total += v;
        cur = rest;
        c.set(Nil);
      }
    }
  }
  return total;
}

@noinline function build(n: i32): List {
  let xs = Nil;
  for i in 0..n {
    xs = Cons(i, xs);
  }
  return xs;
}

function main(): i32 {
  let xs = build(50);
  let ok = 0;
  for round in 0..4 {
    if (probe(50) == 6274) {
      ok += 1;
    }
    if (mixed(xs) == 1182) {
      ok += 2;
    }
  }
  if (gone(10) == 28) {
    ok += 10;
  }
  if (bagged(10) == 55) {
    ok += 10;
  }
  if (emptied(10) == 55) {
    ok += 10;
  }
  return ok;
}
`

// The cursor of a while loop borrows the list that the function keeps
// (ssaunits.borrows_entry). The walks are inlined in probe and in bagged,
// which own the list: they retain nothing. The certifier leaves the unit
// with the list, because nothing spends the cursor (rccertify.spent_phis). A
// cursor that leaves its loop, that goes into a box, or whose list a cell
// held still gets a count: the census is balanced.
func TestSelfHostWhileWalkOfAKeptListBorrows(t *testing.T) {
	h := selfHostCLIForHost(t)
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "walk.fern")
	if err := os.WriteFile(src, []byte(whileWalkProg), 0o644); err != nil {
		t.Fatal(err)
	}
	retains := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)^\s+addl \$1, -8\(`),
		"arm64-linux":  regexp.MustCompile(`(?m)^\s+add w\d+, w\d+, #1\n\s+stur w\d+, \[x\d+, #-8\]`),
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		text := string(asm)
		for _, fn := range []string{"probe", "bagged"} {
			at := strings.Index(text, "\n__fn_"+fn+".r:\n")
			if at < 0 {
				t.Fatalf("%s: no %s in the listing", target, fn)
			}
			body := text[at:]
			if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
				body = body[:end]
			}
			if strings.Contains(body, "__fn_sum") || strings.Contains(body, "__fn_count") || strings.Contains(body, "__fn_bag_sum") {
				t.Errorf("%s: %s calls a walk, so the walk is not a loop in it:\n%s", target, fn, body)
			}
			if m := retains[target].FindString(body); m != "" {
				t.Errorf("%s: %s retains the list that it owns (%q):\n%s", target, fn, strings.TrimSpace(m), body)
			}
		}
	}
	// Four rounds of probe and mixed, and one each of gone, bagged and emptied.
	const want = 4*(1+2) + 10 + 10 + 10
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, whileWalkProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "while-walk", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}
