package e2ecompiler

import (
	"bytes"
	"os/exec"
	"testing"
)

// `added` makes a record from an element of a list, with a new `calls`, and
// appends it to the same list. The list keeps the element, so `calls` cannot
// be taken out of it. The read of the list must then move past the loop, or
// each append copies its list.
const growBesideElementProg = `import "std/i32";
import "std/process";

struct Calls { list: i32[], names: string[] }
struct Graph { blocks: i32[][], name: string, nvals: i32 }
struct Fn { graph: Graph, calls: Calls, xs: i32[], ys: i32[], a1: i32[], a2: i32[], a3: i32[], a4: i32[], n: i32 }
struct Lists { funcs: Fn[], names: string[], ids: i32[], more: bool[], from: i32[] }
struct Round { lists: Lists, ok: bool[], base: i32, kept: string[], ix: Calls, left: i32[] }
struct Added { r: Round, at: i32, name: string }

function (self: Calls) plus(q: i32): Calls {
  if self.list.len() > 2 {
    return self;
  }
  Calls { ...self, list: self.list.append(q) }
}

@noinline function added(own r: Round, i: i32, name: string): Added {
  let g = r.lists.funcs[i % 3];
  if g.graph.nvals > 100000 {
    return Added { r: r, at: -1, name: name };
  }
  let calls = g.calls;
  for q in 0..i % 5 {
    calls = calls.plus(q);
  }
  let made = Fn { ...g, calls: calls };
  let at = r.lists.funcs.len();
  let lists = Lists { funcs: r.lists.funcs.append(made), names: r.lists.names.append(name), ids: r.lists.ids.append(i), more: r.lists.more.append(true), from: r.lists.from.append(i) };
  Added { r: Round { ...r, lists: lists, ok: r.ok.append(true) }, at: at, name: name }
}

function main(): i32 {
  let n = 2000 + process.arguments().len();
  let f = Fn { graph: Graph { blocks: [[1]], name: "a", nvals: n }, calls: Calls { list: [1], names: [] }, xs: [1], ys: [2], a1: [1], a2: [1], a3: [1], a4: [1], n: 1 };
  let r = Round { lists: Lists { funcs: [f, f, f], names: [], ids: [n], more: [], from: [] }, ok: [], base: 3, kept: [], ix: f.calls, left: [] };
  let before = __arr_push_shared_bytes();
  let ats = 0;
  for i in 0..n {
    let a = added(r, i, "f");
    ats += a.at;
    r = a.r;
  }
  print("copied " + (__arr_push_shared_bytes() - before).to_string());
  let sum = ats;
  for g in r.lists.funcs {
    sum += g.n + g.calls.list.len();
  }
  print("sum " + sum.to_string() + " " + (r.lists.ids.len() + r.ok.len()).to_string());
  return 0;
}
`

func TestSelfHostGrowBesideElement(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			for _, sanitize := range []bool{false, true} {
				var flags []string
				if sanitize {
					flags = append(flags, "-sanitize")
				}
				bin := compileCPUProfile(t, cli, growBesideElementProg, target, "", flags...)
				var cmd *exec.Cmd
				switch target {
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
				if want := "copied 0\nsum 2013811 4003\n"; stdout.String() != want {
					t.Errorf("sanitize=%v: printed %q, want %q", sanitize, stdout.String(), want)
				}
			}
		})
	}
}
