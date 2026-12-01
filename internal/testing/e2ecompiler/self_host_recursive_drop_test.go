package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const recursiveDropSrc = `enum L { Nil, Cons(i32, L) }
enum T { Leaf, Node(T, i32, T) }
@noinline
function build(n: i32): L {
    let l: L = Nil;
    let i: i32 = 0;
    while (i < n) { l = Cons(i, l); i = i + 1; }
    return l;
}
@noinline
function head(l: L): i32 {
    match (l) { Cons(h, t) => { return h; }, Nil => { return 0 - 1; } }
}
@noinline
function mid(t: T): i32 {
    match (t) { Node(a, v, b) => { return v; }, Leaf => { return 0 - 1; } }
}
function main(): i32 {
    let shared: L = build(1000);
    let a: L = Cons(7, shared);
    let b: L = Cons(9, shared);
    let long: L = build(300000);
    let tr: T = Node(Node(Leaf, 1, Leaf), 2, Node(Leaf, 3, Node(Leaf, 4, Leaf)));
    return head(a) + head(b) + head(shared) % 101 + head(long) % 7 + mid(tr);
}
`

const recursiveDropWant = 7 + 9 + 999%101 + 299999%7 + 2

// Each chain is 200,000 levels deep, and no level keeps its deep child last
// in a field that the drop loop of the enum follows: the child is not the last
// element of the array, it is the value of a map, it is a field ahead of an
// array, or a record holds it. The release of each chain must not use a stack
// frame for each level (#18144). The same holds for the wipe of a chain that
// a @secret record holds.
const deepReleaseSrc = `import "core/map";

struct Wrap { items: Tree[], n: i32 }
@secret
struct Vault { root: Tree, key: i32 }
enum Tree {
    Leaf(i32),
    Node(Tree[]),
    Obj(Map[string, Tree]),
    Pair(Tree, Tree[]),
    Box(Wrap),
}
@noinline
function build(n: i32, kind: i32): Tree {
    let t = Tree.Leaf(1);
    let i = 0;
    while (i < n) {
        if (kind == 0) {
            t = Tree.Node([t, Tree.Leaf(0)]);
        } else if (kind == 1) {
            let m: Map[string, Tree] = map_new(1);
            t = Tree.Obj(m.insert("a", t));
        } else if (kind == 2) {
            t = Tree.Pair(t, [Tree.Leaf(0)]);
        } else {
            t = Tree.Box(Wrap { items: [t, Tree.Leaf(0)], n: i });
        }
        i += 1;
    }
    return t;
}
@noinline
function tag(t: Tree): i32 {
    return match (t) {
        Leaf(_) => 0,
        Node(_) => 1,
        Obj(_) => 2,
        Pair(_, _) => 3,
        Box(_) => 4,
    };
}
@noinline
function once(n: i32, kind: i32): i32 {
    let t = build(n, kind);
    return tag(t);
}
@noinline
function twice(n: i32): i32 {
    let shared = build(n, 0);
    let a = Tree.Node([shared, Tree.Leaf(0)]);
    let b = Tree.Node([shared, Tree.Leaf(0)]);
    return tag(a) + tag(b);
}
@noinline
function vault(n: i32, kind: i32): i32 {
    let v = Vault { root: build(n, kind), key: 5 };
    return v.key;
}
function main(): i32 {
    return once(200000, 0) + once(200000, 1) + once(200000, 2) + once(200000, 3) + twice(200000)
        + vault(200000, 0) + vault(200000, 3);
}
`

const deepReleaseWant = 1 + 2 + 3 + 4 + 2 + 5 + 5

type recursiveDropCase struct {
	name string
	src  string
	want int
}

var recursiveDropCases = []recursiveDropCase{
	{"chain", recursiveDropSrc, recursiveDropWant},
	{"deep", deepReleaseSrc, deepReleaseWant},
}

func writeRecursiveDropSrc(t *testing.T, c recursiveDropCase) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "recursive_drop.fern")
	if err := os.WriteFile(path, []byte(c.src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSelfHostRecursiveDropX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, c := range recursiveDropCases {
		src := writeRecursiveDropSrc(t, c)
		for _, mode := range []string{"FERN_LEAKCHECK=1", "FERN_SANITIZE=1"} {
			t.Run(c.name+"/"+strings.TrimSuffix(mode, "=1"), func(t *testing.T) {
				stderr, exit := runWithStdin(t, cli.runner, cli.x86Binary(t, src, mode), nil)
				if exit != c.want || strings.Contains(stderr, "fern-sanitizer:") {
					t.Fatalf("exit = %d, want %d, and the sanitizer silent\n%s", exit, c.want, stderr)
				}
				assertBalancedCensus(t, stderr)
			})
		}
	}
}

func TestSelfHostRecursiveDropArm64(t *testing.T) {
	armgcc, qemu := arm64Tooling(t)
	cli := buildSelfHostCLI(t)
	for _, c := range recursiveDropCases {
		t.Run(c.name, func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, writeRecursiveDropSrc(t, c), "arm64-linux", "FERN_LEAKCHECK=1"))
			if err != nil {
				t.Fatal(err)
			}
			cmd := runArm64Bin(qemu, buildBinArm64(t, armgcc, t.TempDir(), "recursive_drop", string(asm)))
			var eb strings.Builder
			cmd.Stderr = &eb
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != c.want {
				t.Fatalf("exit = %d, want %d\n%s", code, c.want, eb.String())
			}
			assertBalancedCensus(t, eb.String())
		})
	}
}

func TestSelfHostRecursiveDropWasm(t *testing.T) {
	if _, err := exec.LookPath("wasmtime"); err != nil {
		t.Skip("wasmtime not on PATH; skipping wasm recursive drop")
	}
	cli := buildSelfHostCLI(t)
	for _, c := range recursiveDropCases {
		t.Run(c.name, func(t *testing.T) {
			stderr, exit := runWasmCensus(t, cli.emit(t, writeRecursiveDropSrc(t, c), "wasm32-wasi", "FERN_LEAKCHECK=1"))
			if exit != c.want {
				t.Fatalf("exit = %d, want %d\n%s", exit, c.want, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}
