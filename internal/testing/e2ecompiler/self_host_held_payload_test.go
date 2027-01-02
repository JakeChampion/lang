package e2ecompiler

import (
	"bytes"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// The callee takes c owned and reads k. The caller reads k out of c, so it
// must keep k alive across the call. Holding k keeps c unique, and the update
// in apply reuses its box. Pinning c instead shares it, and the update copies.
const heldPayloadProg = `import "std/i64";
struct K { id: i64, name: string }
struct C { key: Option[K], total: i64, last: string }

@noinline function (c: C) apply(k: K, n: i64): C {
  if (k.id == 0 as i64) {
    return c;
  }
  return C { ...c, total: c.total + n * k.id };
}

@noinline function (c: C) step(n: i64): C {
  let Some(k) = c.key else {
    return c;
  };
  return c.apply(k, n);
}

function main(): i32 {
  let c: C = C { key: Some(K { id: 7 as i64, name: "k" }), total: 0 as i64, last: "" };
  c = c.step(1 as i64);
  let before: i64 = __heap_alloc_count();
  let i: i32 = 0;
  while (i < 1000) {
    c = c.step(1 as i64);
    i = i + 1;
  }
  let allocs: i64 = __heap_alloc_count() - before;
  if (c.total != 7007 as i64) {
    print("wrong " + c.total.to_string());
    return 1;
  }
  print(allocs.to_string());
  return 0;
}
`

// The same shape through unions of structs. A member has no box but that of
// the union, and each field read out of it is a box of its own.
const heldMemberProg = `import "std/i64";
import "std/process";
struct Lam { body: i32[], tag: string }
struct Num { z: i32 }
enum Ex { Lam(Lam), Num(Num) }
struct Let { name: string, init: Ex }
struct Stop { z: i32 }
enum St { Let(Let), Stop(Stop) }
struct S { stmts: St[], reads: string[][], n: i32, a: i32, b: i32, c: i32 }

@noinline function apply(own s: S, name: string, lam: Lam, at: i32): S {
  if (lam.tag.len() == 0) {
    return s;
  }
  let n = s.n + name.len() + lam.body.len();
  return S { ...s, reads: s.reads.with(at, s.reads[at + 1]), n: n };
}

@noinline function step(own s: S, at: i32): S {
  if let Let(v) = s.stmts[at] {
    if let Lam(lam) = v.init {
      return apply(s, v.name, lam, at);
    }
  }
  return s;
}

function main(): i32 {
  let k = process.arguments().len();
  let stmts: St[] = [];
  let reads: string[][] = [];
  for i in 0..8 {
    stmts = stmts.append(Let(Let { name: f"n{k}", init: Lam(Lam { body: [k, i], tag: f"t{i}" }) }));
    reads = reads.append([f"r{i}"]);
  }
  let s = S { stmts: stmts, reads: reads, n: 0, a: k, b: k, c: k };
  s = step(s, 0);
  let before: i64 = __heap_alloc_count();
  for i in 0..1000 {
    s = step(s, i % 7);
  }
  let allocs: i64 = __heap_alloc_count() - before;
  if (s.n != 4004 || s.reads[0][0] != "r7" || s.stmts.len() != 8) {
    print(f"wrong {s.n} {s.reads[0][0]}");
    return 1;
  }
  print(allocs.to_string());
  return 0;
}
`

// The update of the record is conditional, and a call that keeps its
// argument reads the element that the update replaces. The record is live on
// the other path, so the update reads its list again.
const heldConditionalUpdateProg = `import "std/i64";
import "std/process";
struct F { rows: string[][], n: i32, a: i32, b: i32, c: i32 }

@noinline function merge(into: string[], from: string[]): string[] {
  if (from.len() == 0) {
    return into;
  }
  return from;
}

@noinline function look(f: F, at: i32): i32 {
  return f.rows.len() + at;
}

@noinline function run(own f: F, more: string[], none: string[], k: i32): F {
  for i in 0..k {
    let at = i % 8;
    if (look(f, at) < 0) {
      return f;
    }
    let grown = merge(f.rows[at], if (i % 3 == 0) { more } else { none });
    if (grown.len() > 1) {
      f = F { ...f, rows: f.rows.with(at, grown) };
    }
  }
  return f;
}

function main(): i32 {
  let k = process.arguments().len();
  let rows: string[][] = [];
  for i in 0..8 {
    rows = rows.append([f"r{i}"]);
  }
  let more = [f"m{k}", "m"];
  let none: string[] = [];
  let f = run(F { rows: rows, n: k, a: k, b: k, c: k }, more, none, 1);
  let before: i64 = __heap_alloc_count();
  f = run(f, more, none, 1000);
  let allocs: i64 = __heap_alloc_count() - before;
  let total = 0;
  for row in f.rows {
    total += row.len();
  }
  if (total != 16 || f.rows.len() != 8) {
    print(f"wrong {total}");
    return 1;
  }
  print(allocs.to_string());
  return 0;
}
`

// The result of a call replaces a record, and a field of the record is read
// after the call. The caller holds that field and not the record.
const heldFieldAfterCallProg = `import "std/i64";
import "std/process";
struct S { vals: i32[], names: string[], cur: i32[], a: i32, b: i32, c: i32 }
struct V { s: S, id: i32 }

@noinline function define(s: S, x: i32): V {
  let id = s.vals.len();
  return V { s: S { ...s, vals: s.vals.with(x % 64, id), cur: s.cur.with(x % 64, x) }, id: id };
}

@noinline function note(s: S, name: string, id: i32): S {
  if (name.len() > 3) {
    return S { ...s, a: s.a + id };
  }
  return s;
}

function run(s: S, k: i32): S {
  for i in 0..k {
    let v = define(s, i);
    s = note(v.s, s.names[i % 64], v.id);
  }
  return s;
}

function main(): i32 {
  let vals: i32[] = [];
  let names: string[] = [];
  for i in 0..64 {
    vals = vals.append(i);
    names = names.append(f"n{i}");
  }
  let s = run(S { vals: vals, names: names, cur: vals, a: 0, b: 0, c: process.arguments().len() }, 64);
  let before: i64 = __heap_alloc_count();
  s = run(s, 1000);
  let allocs: i64 = __heap_alloc_count() - before;
  if (s.vals[3] != 64 || s.cur[5] != 965 || s.names[7] != "n7") {
    print(f"wrong {s.vals[3]} {s.cur[5]} {s.names[7]}");
    return 1;
  }
  print(allocs.to_string());
  return 0;
}
`

// The list of an inner record changes on one arm of a branch, and the record is
// built again after the branches join. A call that calls itself gives the outer
// record, so the record is a box and not its fields.
const heldArmUpdateProg = `import "std/process";

import "std/i64";
struct E { a: i32[], n: i32, p: i32, q: i32, r: i32 }
struct Walk { e: E, v: i32, p: i32, q: i32, r: i32 }

@noinline function mark(own w: Walk, v: i32, depth: i32): Walk {
  if depth > 0 {
    let c = mark(w, v, depth - 1);
    return Walk { ...c, v: c.v + 1 };
  }
  Walk { ...w, v: v }
}

@noinline function step(own w: Walk, i: i32): Walk {
  let c = mark(w, i & 3, i & 1);
  let to = (c.e.a[i] & 7) + c.v;
  let swap = c.e.a;
  if to == i {
    to = -1;
  } else {
    swap = swap.with(i, to);
  }
  Walk { ...c, e: E { ...c.e, a: swap, n: to } }
}

function main(): i32 {
  let k = process.arguments().len();
  let a: i32[] = [];
  for i in 0..16 {
    a = a.append(i * k);
  }
  let w = step(Walk { e: E { a: a, n: k, p: k, q: k, r: k }, v: k, p: k, q: k, r: k }, 0);
  let before: i64 = __heap_alloc_count();
  for i in 0..1000 {
    w = step(w, i % 16);
  }
  let allocs: i64 = __heap_alloc_count() - before;
  let total = 0;
  for x in w.e.a {
    total += x;
  }
  if total != 86 || w.e.a.len() != 16 {
    print(f"wrong {total}");
    return 1;
  }
  print(allocs.to_string());
  return 0;
}
`

// heldArmReadProg reads the record again in each arm.
var heldArmReadProg = strings.Replace(heldArmUpdateProg, `    to = -1;
  } else {
    swap = swap.with(i, to);
`, `    to = -1;
    swap = c.e.a;
  } else {
    swap = c.e.a.with(i, to);
`, 1)

// Each arm updates the array of an inner record that it reads again, and the
// record has a string that the update keeps.
const heldEachArmUpdateProg = `import "std/process";

import "std/i64";
struct E { a: i32[], n: i32, s: string }
struct Walk { e: E, v: i32 }

@noinline function step(w: Walk, i: i32): Walk {
  let a = if i % 3 == 0 { w.e.a.with(i, w.e.a[i] + 1) } else { w.e.a.with(i, w.v) };
  Walk { ...w, e: E { ...w.e, a: a } }
}

function main(): i32 {
  let k = process.arguments().len();
  let a: i32[] = [];
  for i in 0..16 {
    a = a.append(i * k);
  }
  let w = step(Walk { e: E { a: a, n: k, s: k.to_string() }, v: k }, 0);
  let before: i64 = __heap_alloc_count();
  for i in 0..1000 {
    w = step(w, i % 16);
  }
  let allocs: i64 = __heap_alloc_count() - before;
  let total = 0;
  for x in w.e.a {
    total += x;
  }
  if total != 431 || w.e.s != "1" {
    print(f"wrong {total}");
    return 1;
  }
  print(allocs.to_string());
  0
}
`

// A function updates one row of a grid that it borrows, and a row that is a
// record with an array.
const heldRowUpdateProg = `import "std/process";

import "std/i64";
struct Row { cells: i32[], n: i32 }

@noinline function put(grid: i32[][], k: i32, i: i32): i32[][] {
  grid.with(k, grid[k].with(i, i + k))
}

@noinline function (rows: Row[]) mark(k: i32, i: i32): Row[] {
  let row = rows[k];
  rows.with(k, Row { ...row, cells: row.cells.with(i, row.n) })
}

function main(): i32 {
  let k = process.arguments().len();
  let grid: i32[][] = [];
  let rows: Row[] = [];
  for i in 0..4 {
    grid = grid.append([k, i, k, i]);
    rows = rows.append(Row { cells: [k, i, k, i], n: i });
  }
  grid = put(grid, 0, 0);
  rows = rows.mark(0, 0);
  let before: i64 = __heap_alloc_count();
  for i in 0..1000 {
    grid = put(grid, i % 4, i / 4 % 4);
    rows = rows.mark(i % 4, i / 4 % 4);
  }
  let allocs: i64 = __heap_alloc_count() - before;
  let total = 0;
  for i in 0..4 {
    for j in 0..4 {
      total = total * 3 + grid[i][j] * 2 + rows[i].cells[j];
    }
  }
  if total != 20178144 {
    print(f"wrong {total}");
    return 1;
  }
  print(allocs.to_string());
  0
}
`

func TestSelfHostHeldPayloadBesideMovedRoot(t *testing.T) {
	cli := buildSelfHostCLI(t)
	leak := regexp.MustCompile(`leakcheck: allocs=(\d+) frees=(\d+) live_bytes=0`)
	for _, tc := range []struct{ name, prog, target string }{
		{"payload", heldPayloadProg, "x86-64-linux"},
		{"payload", heldPayloadProg, "arm64-linux"},
		{"payload", heldPayloadProg, "wasm32-wasi"},
		{"member", heldMemberProg, "x86-64-linux"},
		{"member", heldMemberProg, "arm64-linux"},
		{"member", heldMemberProg, "wasm32-wasi"},
		{"conditional-update", heldConditionalUpdateProg, "x86-64-linux"},
		{"conditional-update", heldConditionalUpdateProg, "arm64-linux"},
		{"conditional-update", heldConditionalUpdateProg, "wasm32-wasi"},
		{"arm-update", heldArmUpdateProg, "x86-64-linux"},
		{"arm-update", heldArmUpdateProg, "arm64-linux"},
		{"arm-update", heldArmUpdateProg, "wasm32-wasi"},
		{"arm-read", heldArmReadProg, "x86-64-linux"},
		{"arm-read", heldArmReadProg, "arm64-linux"},
		{"arm-read", heldArmReadProg, "wasm32-wasi"},
		{"each-arm-update", heldEachArmUpdateProg, "x86-64-linux"},
		{"each-arm-update", heldEachArmUpdateProg, "arm64-linux"},
		{"each-arm-update", heldEachArmUpdateProg, "wasm32-wasi"},
		{"row-update", heldRowUpdateProg, "x86-64-linux"},
		{"row-update", heldRowUpdateProg, "arm64-linux"},
		{"row-update", heldRowUpdateProg, "wasm32-wasi"},
		{"field-after-call", heldFieldAfterCallProg, "x86-64-linux"},
		{"field-after-call", heldFieldAfterCallProg, "arm64-linux"},
		{"field-after-call", heldFieldAfterCallProg, "wasm32-wasi"},
	} {
		t.Run(tc.name+"/"+tc.target, func(t *testing.T) {
			for _, sanitize := range []bool{false, true} {
				var flags []string
				if sanitize {
					flags = append(flags, "-sanitize")
				}
				bin := compileCPUProfile(t, cli, tc.prog, tc.target, "", flags...)
				var cmd *exec.Cmd
				switch tc.target {
				case "x86-64-linux":
					cmd = runX86_64Bin(cli.runner, bin)
				case "arm64-linux":
					_, qemu := arm64Tooling(t)
					cmd = runArm64Bin(qemu, bin)
				default:
					cmd = exec.Command("wasmtime", "run", bin)
				}
				var stdout, stderr bytes.Buffer
				cmd.Stdout, cmd.Stderr = &stdout, &stderr
				if err := cmd.Run(); err != nil {
					t.Fatalf("sanitize=%v: %v: stdout %q; stderr %s", sanitize, err, &stdout, &stderr)
				}
				if !sanitize {
					if got := stdout.String(); got != "0\n" {
						t.Errorf("1000 updates allocate %q, want 0", got)
					}
					continue
				}
				if m := leak.FindStringSubmatch(stderr.String()); len(m) != 3 || m[1] != m[2] {
					t.Fatalf("unbalanced sanitized run: %s", &stderr)
				}
			}
		})
	}
}
