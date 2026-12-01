package e2ecompiler

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Each loop builds data of depth 200,000, and no function of the program
// recurses. The child that holds the depth is not the last child of its node:
// it is the first element of an array, a value of a map, a field of a record
// in an array, a field of a tuple, or the payload of an Option. A @secret
// record, a closure that holds a closure and a dyn value that holds a dyn
// value drop through other helpers (#18157). A list of lists drops in loops
// only, and a list whose element holds the list does not. The release of
// each one must use a stack that does not grow with the depth.
const deepReleaseProg = `import "core/map";

enum Tree {
  Leaf(i32),
  Node(Tree[]),
  Obj(Map[string, Tree]),
}

function tree(n: i32, obj: boolean): Tree {
  let t = Tree.Leaf(1);
  let i = 0;
  while (i < n) {
    if (obj) {
      let m: Map[string, Tree] = map_new(1);
      t = Tree.Obj(m.insert("a", t));
    } else {
      t = Tree.Node([t, Tree.Leaf(0)]);
    }
    i += 1;
  }
  return t;
}

function tag(t: Tree): i32 {
  return match (t) {
    Leaf(_) => 0,
    Node(_) => 1,
    Obj(_) => 2,
  };
}

struct Rec { kids: Rec[], name: string }

function rec(n: i32): Rec {
  let r = Rec { kids: [], name: "leaf" };
  let i = 0;
  while (i < n) {
    r = Rec { kids: [r, Rec { kids: [], name: "x" }], name: "n" };
    i += 1;
  }
  return r;
}

enum A { Stop, Next(B, i32) }

struct B { a: A[], pad: string }

function mutual(n: i32): A {
  let a = A.Stop;
  let i = 0;
  while (i < n) {
    a = A.Next(B { a: [a, A.Stop], pad: "p" }, i);
    i += 1;
  }
  return a;
}

enum Mixed { End(i32), Both(Mixed, Mixed[]), Pair((Mixed, string)) }

function mixed(n: i32): Mixed {
  let m = Mixed.End(1);
  let i = 0;
  while (i < n) {
    if (i % 3 == 0) {
      m = Mixed.Both(m, [Mixed.End(2), Mixed.End(3)]);
    } else if (i % 3 == 1) {
      m = Mixed.Pair((m, "s"));
    } else {
      m = Mixed.Both(Mixed.End(4), [m, Mixed.End(5)]);
    }
    i += 1;
  }
  return m;
}

enum Opt { Nil, Wrap(Option[Opt], string) }

function opt(n: i32): Opt {
  let o = Opt.Nil;
  let i = 0;
  while (i < n) {
    o = Opt.Wrap(Some(o), "w");
    i += 1;
  }
  return o;
}

enum Keyed { K(i32), M(Map[i32, Keyed], Keyed[]) }

function keyed(n: i32): Keyed {
  let t = Keyed.K(0);
  let i = 0;
  while (i < n) {
    let m: Map[i32, Keyed] = map_new(1);
    t = Keyed.M(m.insert(i, t), [Keyed.K(1)]);
    i += 1;
  }
  return t;
}

@secret
struct Key { bytes: u8[], next: Key[] }

function keys(n: i32): Key {
  let k = Key { bytes: [1u8], next: [] };
  let i = 0;
  while (i < n) {
    k = Key { bytes: [2u8], next: [k, Key { bytes: [3u8], next: [] }] };
    i += 1;
  }
  return k;
}

enum Node { Tip(i64), Fork(Node[], i64), Twin(Node, Node[]) }

@secret
struct Vault { root: Node, pin: i64 }

function grow(n: i32): Node {
  let t = Node.Tip(1i64);
  let i = 0;
  while (i < n) {
    if (i % 2 == 0) {
      t = Node.Fork([t, Node.Tip(2i64)], 3i64);
    } else {
      t = Node.Twin(t, [Node.Tip(4i64)]);
    }
    i += 1;
  }
  return t;
}

function chain(n: i32): () => i32 {
  let f: () => i32 = () => 1;
  let i = 0;
  while (i < n) {
    let g = f;
    f = () => g() + 0;
    i += 1;
  }
  return f;
}

trait Shape { function (self: Self) area(): i32; }

struct Crate { inner: dyn Shape[], n: i32 }

struct Dot { n: i32, tag: string }

impl Shape for Crate { function (self: Self) area(): i32 { return self.n; } }

impl Shape for Dot { function (self: Self) area(): i32 { return self.n; } }

function nest(n: i32): dyn Shape {
  let s: dyn Shape = Dot { n: 1, tag: "d" };
  let i = 0;
  while (i < n) {
    s = Crate { inner: [s, Dot { n: 2, tag: "e" }], n: i };
    i += 1;
  }
  return s;
}

function held(n: i32): i32 {
  let f = chain(n);
  return n;
}

enum Row { RowEnd, RowCell(i32, Row) }

enum Rows { RowsEnd, RowsCell(Row, Rows) }

function rows(n: i32): Rows {
  let long = Row.RowEnd;
  let rs = Rows.RowsEnd;
  let i = 0;
  while (i < n) {
    long = Row.RowCell(i, long);
    rs = Rows.RowsCell(Row.RowCell(i, Row.RowEnd), rs);
    i += 1;
  }
  return Rows.RowsCell(long, rs);
}

enum Kids { NoKid, Kid(Fam, Kids) }

enum Fam { One(i32), Many(Kids) }

function fam(n: i32): Fam {
  let f = Fam.One(1);
  let i = 0;
  while (i < n) {
    f = Fam.Many(Kids.Kid(f, Kids.Kid(Fam.One(2), Kids.NoKid)));
    i += 1;
  }
  return f;
}

function main(): i32 {
  let n = 200000;
  print(tag(tree(n, false)).to_string());
  print(tag(tree(n, true)).to_string());
  print(rec(n).name);
  print(match (mutual(n)) { Stop => 0, Next(_, k) => k }.to_string());
  print(match (mixed(n)) { End(_) => 0, Both(_, _) => 1, Pair(_) => 2 }.to_string());
  print(match (opt(n)) { Nil => 0, Wrap(_, _) => 1 }.to_string());
  print(match (keyed(n)) { K(_) => 0, M(_, _) => 1 }.to_string());
  print(keys(n).next.len().to_string());
  print(Vault { root: grow(n), pin: 7i64 }.pin.to_string());
  print(held(n).to_string());
  print(nest(n).area().to_string());
  print(match (rows(n)) { RowsEnd => 0, RowsCell(_, _) => 1 }.to_string());
  print(match (fam(n)) { One(_) => 0, Many(_) => 1 }.to_string());
  return 0;
}
`

const deepReleaseWant = "1\n2\nn\n199999\n2\n1\n1\n2\n7\n200000\n199999\n1\n1\n"

func deepReleaseRun(t *testing.T, label string, argv []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s: %v\n%s", label, err, stderr.String())
	}
	if stdout.String() != deepReleaseWant {
		t.Errorf("%s: stdout %q, want %q", label, stdout.String(), deepReleaseWant)
	}
	var allocs, frees, live int64
	summary := leakSummaryLine(stderr.String())
	if _, err := fmtSscan(summary, &allocs, &frees, &live); err != nil {
		t.Fatalf("%s: no leak census on stderr: %q", label, stderr.String())
	}
	if allocs == 0 || allocs != frees || live != 0 {
		t.Errorf("%s: %s, want a balanced census", label, summary)
	}
}

// The release of deep data traps on wasm32 with `call stack exhausted` when
// each level of the data uses a frame (#18144, #18157).
func TestSelfHostDeepDataReleasesOnABoundedStack(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "deep.fern")
	if err := os.WriteFile(src, []byte(deepReleaseProg), 0o644); err != nil {
		t.Fatal(err)
	}
	compile := func(target, out string) {
		t.Helper()
		cmd := exec.Command(h.cli, "-target", target, "-o", out, src, h.stdlib)
		cmd.Env = append(os.Environ(), "FERN_LEAKCHECK=1")
		if combined, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", target, err, combined)
		}
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		compile(tg.target, bin)
		deepReleaseRun(t, tg.target, append(append([]string{}, tg.runner...), bin))
	}
	wasmtime, err := exec.LookPath("wasmtime")
	if err != nil {
		t.Skip("wasmtime not on PATH; skipping the wasm32 half")
	}
	wasm := filepath.Join(dir, "deep.wasm")
	compile("wasm32-wasi", wasm)
	deepReleaseRun(t, "wasm32-wasi", []string{wasmtime, wasm})
}

// A list drops in the loop of its chain drop, so its release has a depth of
// one frame. A type that holds only such lists needs no depth count, and its
// program needs none of the helpers of the list of late boxes (#18180).
const listOfListsProg = `enum Row { RowEnd, RowCell(i32, Row) }

enum Rows { RowsEnd, RowsCell(Row, Rows) }

function rows(n: i32): Rows {
  let rs = Rows.RowsEnd;
  let i = 0;
  while (i < n) {
    rs = Rows.RowsCell(Row.RowCell(i, Row.RowEnd), rs);
    i += 1;
  }
  return rs;
}

function main(): i32 {
  return match (rows(3)) { RowsEnd => 1, RowsCell(_, _) => 0 };
}
`

func TestSelfHostAListOfListsHasNoDepthCount(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "rows.fern")
	if err := os.WriteFile(src, []byte(listOfListsProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tg := range h.targets {
		out := filepath.Join(dir, tg.target+".s")
		cmd := exec.Command(h.cli, "-target", tg.target, "-emit", "asm", "-o", out, src, h.stdlib)
		if combined, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", tg.target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(asm), "__sem_drop_Rows") {
			t.Fatalf("%s: the assembly has no drop helper of Rows", tg.target)
		}
		for _, name := range []string{"$late", "__sem_late_run", "__sem_late_push", "__fern_drop_state"} {
			if strings.Contains(string(asm), name) {
				t.Errorf("%s: the assembly of a list of lists has %s", tg.target, name)
			}
		}
	}
}
