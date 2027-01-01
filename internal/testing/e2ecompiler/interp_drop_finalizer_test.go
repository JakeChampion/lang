package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// interpDropCases have the lines that both interpreters print, in order: each
// finalizer runs when the call, the iteration or the block that owns its value
// ends.
var interpDropCases = []dropCase{
	{"cells", `import "core/mem";
import "core/map";
import "std/i32";
struct W { n: i32 }
impl mem.Drop for W { function (self: Self) drop(): () { print(f"drop {self.n}"); } }
struct Box { c: Cell[W] }
function main(): i32 { let b = Box { c: cell_new(W { n: 1 }) }; b.c.set(W { n: 2 }); print("set"); let old = b.c.replace(W { n: 3 }); print(f"old {old.n}"); print(f"now {b.c.get().n}"); 0 }`, "set\nold 2\nnow 3\ndrop 3\ndrop 2\ndrop 1"},
	{"closures", `import "core/mem";
import "core/map";
import "std/i32";
struct W { n: i32 }
impl mem.Drop for W { function (self: Self) drop(): () { print(f"drop {self.n}"); } }
function mk(w: W): () => i32 { () => w.n }
function main(): i32 { let f = mk(W { n: 1 }); print(f"{f()}"); let g = mk(W { n: 2 }); { let t = W { n: 3 }; print(f"{t.n}"); } print(f"{g()} {f()}"); 0 }`, "1\n3\ndrop 3\n2 1\ndrop 2\ndrop 1"},
	{"loops-break-and-defer", `import "core/mem";
import "core/map";
import "std/i32";
struct W { n: i32 }
impl mem.Drop for W { function (self: Self) drop(): () { print(f"drop {self.n}"); } }
function main(): i32 { for i in 0..5 { let w = W { n: i }; if i == 1 { continue; } if i == 3 { break; } print(f"iter {w.n}"); } defer print("deferred"); let z = W { n: 8 }; defer print(f"z {z.n}"); print("end"); 0 }`, "iter 0\ndrop 0\ndrop 1\niter 2\ndrop 2\ndrop 3\nend\nz 8\ndeferred\ndrop 8"},
	{"finalizer-makes-values", `import "core/mem";
import "core/map";
import "std/i32";
struct W { n: i32 }
impl mem.Drop for W { function (self: Self) drop(): () { print(f"drop {self.n}"); } }
struct O { w: W, k: i32 }
impl mem.Drop for O { function (self: Self) drop(): () { print(f"drop O {self.k} of {self.w.n}"); let t = W { n: 100 }; print(f"in {t.n}"); } }
function main(): i32 { let o = O { w: W { n: 1 }, k: 5 }; print(f"{o.k}"); let keep = (O { w: W { n: 2 }, k: 6 }).w; print(f"keep {keep.n}"); 0 }`, "5\nkeep 2\ndrop O 6 of 2\nin 100\ndrop 100\ndrop O 5 of 1\nin 100\ndrop 100\ndrop 2\ndrop 1"},
	{"early-return", `import "core/mem";
import "core/map";
import "std/i32";
struct W { n: i32 }
impl mem.Drop for W { function (self: Self) drop(): () { print(f"drop {self.n}"); } }
function two(ok: bool): Result[i32, string] { let w = W { n: 1 }; let r: Result[i32, string] = if ok { Ok(2) } else { Err("no") }; let v = r?; print(f"v {v} {w.n}"); Ok(v) }
function main(): i32 { match two(true) { Ok(v) => { print(f"ok {v}"); }, Err(e) => { print(e); } } match two(false) { Ok(v) => { print(f"ok {v}"); }, Err(e) => { print(e); } } 0 }`, "v 2 1\ndrop 1\nok 2\ndrop 1\nno"},
	{"struct-update-and-overwrite", `import "core/mem";
import "core/map";
import "std/i32";
struct W { n: i32 }
impl mem.Drop for W { function (self: Self) drop(): () { print(f"drop {self.n}"); } }
struct P { a: i32, b: i32 }
impl mem.Drop for P { function (self: Self) drop(): () { print(f"drop P {self.a} {self.b}"); } }
function main(): i32 { let p = P { a: 1, b: 2 }; let q = P { ...p, b: 3 }; print(f"{q.a} {q.b}"); let w = W { n: 9 }; let i = 0; while i < 2 { w = W { n: i }; print(f"it {i}"); i += 1; } print("end"); 0 }`, "1 3\nit 0\nit 1\nend\ndrop 1\ndrop 0\ndrop 9\ndrop P 1 3\ndrop P 1 2"},
	{"older-dead-value-holds-a-newer-one", `import "core/mem";
struct W { n: i32 }
impl mem.Drop for W { function (self: Self) drop(): () { print(f"drop {self.n}"); } }
struct H { c: Cell[W] }
impl mem.Drop for H {
  function (self: Self) drop(): () {
    let inner = W { n: 100 };
    print(f"drop H {self.c.get().n} {inner.n}");
  }
}
function fill(h: H): () { h.c.set(W { n: 2 }); }
function main(): i32 {
  let h = H { c: cell_new(W { n: 1 }) };
  fill(h);
  print("filled");
  0
}
`, "filled\ndrop H 2 100\ndrop 100\ndrop 1\ndrop 2"},
	{"exit-runs-no-finalizer", `import "core/mem";
struct W { n: i32 }
impl mem.Drop for W { function (self: Self) drop(): () { print(f"drop {self.n}"); } }
function main(): i32 {
  let w = W { n: 1 };
  print("held");
  if w.n == 1 { exit(0); }
  print(f"{w.n}");
  0
}
`, "held"},
	{"closure-captures", `import "core/mem";
struct W { f: () => i32, n: i32 }
impl mem.Drop for W { function (self: Self) drop(): () { let f = self.f; print(f"drop {self.n} {f()}"); } }
trait Named { function name(): string; }
impl Named for i32 { function name(): string { "i32" } }
function named[T: Named](n: i32): W { W { f: () => T.name().len() + n, n: n } }
function main(): i32 {
  let ws: W[] = [];
  for i in 0..3 { let v = i * 10; ws = ws.append(W { f: () => v + i, n: i }); }
  let a = named[i32](4);
  print(f"{ws.len()} {a.n}");
  0
}
`, "3 4\ndrop 4 7\ndrop 2 22\ndrop 1 11\ndrop 0 0"},
	{"gathered-tasks", `import "std/async";
import "std/option";
function main(): i32 {
  let fs: async.Future[i32][] = [];
  for i in 0..3 {
    let v = i;
    fs = fs.append(async.spawn((): i32 => { v }));
  }
  print(f"{async.block_on(async.gather(fs)).is_some()}");
  0
}
`, "true"},
}

func TestInterpretersRunEachFinalizerOnce(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, in := range []struct {
		name string
		cmd  func(src string) *exec.Cmd
	}{
		{"self-host", func(src string) *exec.Cmd { return runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib) }},
		{"oracle", func(src string) *exec.Cmd { return exec.Command(oracle, "-interp", src) }},
	} {
		check := func(cases []dropCase, norm func(string) string) {
			for _, tc := range cases {
				t.Run(in.name+"/"+tc.name, func(t *testing.T) {
					src := filepath.Join(t.TempDir(), "main.fern")
					if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
						t.Fatal(err)
					}
					out, stderr, code := runInterpCLI(t, in.cmd(src), "")
					if code != 0 || norm(out) != norm(tc.lines+"\n") {
						t.Errorf("exit %d; lines %q, want %q; stderr %s", code, out, tc.lines, stderr)
					}
				})
			}
		}
		check(dropFinalizerCases, sortedLines)
		check(dropOrderCases, sortedLines)
		check(interpDropCases, func(s string) string { return s })
	}
}
