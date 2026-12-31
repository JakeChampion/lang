package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Op has seven variants, so each match on it branches on a table of its tags.
// step reuses the box of its subject in each arm. Few has four variants, so
// small tests each one in turn. The variants of Way hold no field, so a value
// of Way is the index of its variant, and turn branches on a table of it.
const matchTableProg = `import "core/cmp";

enum Op {
    Push(i32), Pop, Add(string), Neg(i32[]), Dup(string, string), Swap(i32), Halt,
}

enum Few { P(string), Q(i32), R(string), S }

@derive(cmp.Eq)
enum Way { North, East, South, West, Up, Down }

@noinline function make(k: i32, s: string): Op {
    let t = s + k.to_string();
    return match (k % 7) {
        0 => Push(k), 1 => Pop, 2 => Add(t), 3 => Neg([k, k]), 4 => Dup(t, t + "d"), 5 => Swap(k), _ => Halt,
    };
}

@noinline function cost(v: Op): i32 {
    return match (v) {
        Push(n) => n % 4, Pop => 1, Add(s) => s.len(), Neg(xs) => xs.len(), Dup(a, b) => a.len() + b.len(),
        Swap(n) => n % 3, Halt => 0,
    };
}

@noinline function step(v: Op): Op {
    return match (v) {
        Push(n) => Push(n + 1), Pop => Halt, Add(s) => Add(s + "!"), Neg(xs) => Neg(xs.append(1)),
        Dup(a, b) => Dup(b, a), Swap(n) => Swap(n * 2), Halt => Pop,
    };
}

@noinline function few(k: i32): Few {
    return match (k % 4) { 0 => P("p" + k.to_string()), 1 => Q(k), 2 => R("r"), _ => S };
}

@noinline function small(v: Few): i32 {
    return match (v) { P(s) => s.len(), Q(n) => n % 2, R(s) => s.len() + 1, S => 3 };
}

@noinline function way(k: i32): Way {
    return match (k % 6) { 0 => North, 1 => East, 2 => South, 3 => West, 4 => Up, _ => Down };
}

@noinline function turn(d: Way): i32 {
    return match (d) { North => 1, East => 2, South => 3, West => 4, Up => 5, Down => 6 };
}

function main(): i32 {
    let total = 0;
    for k in 0..140 {
        total += cost(step(make(k, "q"))) + small(few(k)) + turn(way(k));
        if (way(k) == way(k + 6)) {
            total += 1;
        }
    }
    return total % 256;
}
`

func TestSelfHostMatchBranchesOnATable(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "match.fern")
	if err := os.WriteFile(src, []byte(matchTableProg), 0o644); err != nil {
		t.Fatal(err)
	}
	tables := map[string]string{"x86-64-linux": "jmp *%rdx", "arm64-linux": "br x16"}
	for target, jump := range tables {
		out := filepath.Join(dir, target+".s")
		cmd := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", out, src, h.stdlib)
		if combined, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		body := func(name string) string {
			loc := regexp.MustCompile(`(?m)^__fn_` + name + `:\n`).FindIndex(asm)
			if loc == nil {
				t.Fatalf("%s: no function %s in the listing", target, name)
			}
			b := string(asm[loc[1]:])
			if end := strings.Index(b, ".cfi_endproc"); end >= 0 {
				b = b[:end]
			}
			return b
		}
		for _, name := range []string{"cost", "step"} {
			if b := body(name); !strings.Contains(b, jump) {
				t.Errorf("%s: the match of %s has no table on the tag:\n%s", target, name, b)
			}
		}
		if b := body("turn"); strings.Contains(b, jump) {
			t.Errorf("%s: turn gives one constant for each variant, and it has a jump through a table:\n%s", target, b)
		}
		if b := body("small"); strings.Contains(b, jump) {
			t.Errorf("%s: the match of small on four variants has a table:\n%s", target, b)
		}
	}
	// The sum of the costs over the 140 turns, modulo 256.
	const want = 31
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, matchTableProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "match-table", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}

// Node is a union of seven structs, so a match on it branches on a table of
// the tags of its members. Pad comes between two members in the source, and
// the table of tags must still keep the members together.
const unionMatchTableProg = `struct Lit { n: i32 }
struct Name { s: string }
struct Pad { k: i32 }
struct Sum { a: i32, b: i32 }
struct Neg { v: i32 }
struct Note { s: string }
struct Hole { n: i32 }
struct Pair { a: string, b: string }

enum Node { Lit(Lit), Name(Name), Sum(Sum), Neg(Neg), Note(Note), Hole(Hole), Pair(Pair) }

@noinline function node(k: i32): Node {
    return match (k % 7) {
        0 => Lit(Lit { n: k }), 1 => Name(Name { s: "n" + k.to_string() }), 2 => Sum(Sum { a: k, b: 2 }),
        3 => Neg(Neg { v: k }), 4 => Note(Note { s: "x" }), 5 => Hole(Hole { n: 1 }), _ => Pair(Pair { a: "ab", b: "c" }),
    };
}

@noinline function weigh(v: Node): i32 {
    return match (v) {
        Lit(l) => l.n % 3, Name(n) => n.s.len(), Sum(s) => s.a % 5 + s.b, Neg(g) => g.v % 2, Note(o) => o.s.len() + 1,
        Hole(h) => h.n, Pair(p) => p.a.len() + p.b.len(),
    };
}

function main(): i32 {
    let total = Pad { k: 0 }.k;
    for k in 0..70 {
        total += weigh(node(k));
    }
    return total % 100;
}
`

func TestSelfHostUnionMatchBranchesOnATable(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "union.fern")
	if err := os.WriteFile(src, []byte(unionMatchTableProg), 0o644); err != nil {
		t.Fatal(err)
	}
	tables := map[string]string{"x86-64-linux": "jmp *%rdx", "arm64-linux": "br x16"}
	for target, jump := range tables {
		out := filepath.Join(dir, target+".s")
		cmd := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", out, src, h.stdlib)
		if combined, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		loc := regexp.MustCompile(`(?m)^__fn_weigh:\n`).FindIndex(asm)
		if loc == nil {
			t.Fatalf("%s: no function weigh in the listing", target)
		}
		b := string(asm[loc[1]:])
		if end := strings.Index(b, ".cfi_endproc"); end >= 0 {
			b = b[:end]
		}
		if !strings.Contains(b, jump) {
			t.Errorf("%s: the match of weigh has no table on the tag:\n%s", target, b)
		}
	}
	// The sum of the weights over the 70 nodes, modulo 100.
	const want = 42
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, unionMatchTableProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "union-match-table", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}

// sparseMatchProg has an enum of 300 variants with no field and an enum of 120
// variants, most of them with a field. Each match tests a few of them.
func sparseMatchProg() (string, int) {
	var b strings.Builder
	enum := func(name, prefix string, n int, field func(int) string) {
		fmt.Fprintf(&b, "enum %s {\n", name)
		for i := range n {
			fmt.Fprintf(&b, "  %s%d%s,\n", prefix, i, field(i))
		}
		b.WriteString("}\n\n")
	}
	none := func(int) string { return "" }
	held := func(text string) func(int) string {
		return func(i int) string {
			if i%3 == 0 {
				return ""
			}
			return strings.ReplaceAll(text, "#", strconv.Itoa(i*7))
		}
	}
	enum("Kind", "K", 300, none)
	enum("Box", "B", 120, held("(i32)"))
	pick := func(name, enum, prefix string, tags []int, field func(int) string, value func(int) string) {
		fmt.Fprintf(&b, "@noinline function %s(v: %s): i32 {\n  match v {\n", name, enum)
		for _, i := range tags {
			fmt.Fprintf(&b, "    %s%d%s => %s,\n", prefix, i, field(i), value(i))
		}
		b.WriteString("    _ => work(1),\n  }\n}\n\n")
	}
	b.WriteString("@noinline function work(n: i32): i32 { n * 3 % 101 }\n\n")
	apart := []int{0, 100, 104, 119, 250, 299}
	near := []int{3, 130, 131, 132, 133, 135, 140, 200}
	boxed := []int{0, 5, 6, 7, 8, 9, 14, 60, 61, 100, 119}
	work := func(i int) string { return fmt.Sprintf("work(%d)", i) }
	pick("apart", "Kind", "K", apart, none, work)
	pick("near", "Kind", "K", near, none, work)
	pick("boxed", "Box", "B", boxed, held("(n)"), func(i int) string {
		if i%3 == 0 {
			return work(i)
		}
		return fmt.Sprintf("work(n + %d)", i)
	})
	from := func(name, enum, prefix string, n int, field func(int) string) {
		fmt.Fprintf(&b, "@noinline function %s(i: i32): %s {\n  match i {\n", name, enum)
		for i := range n - 1 {
			fmt.Fprintf(&b, "    %d => %s%d%s,\n", i, prefix, i, field(i))
		}
		fmt.Fprintf(&b, "    _ => %s%d%s,\n  }\n}\n\n", prefix, n-1, field(n-1))
	}
	from("kind", "Kind", "K", 300, none)
	from("box", "Box", "B", 120, held("(#)"))
	b.WriteString(`function main(): i32 {
  let t = 0;
  for i in 0..300 {
    let k = kind(i);
    t = (t * 31 + apart(k) + near(k)) % 1000003;
  }
  for i in 0..120 {
    t = (t * 31 + boxed(box(i))) % 1000003;
  }
  t % 101
}
`)
	cost := func(n int) int { return n * 3 % 101 }
	of := func(tags []int, i, held int) int {
		if slices.Contains(tags, i) {
			return cost(i + held)
		}
		return cost(1)
	}
	t := 0
	for i := range 300 {
		t = (t*31 + of(apart, i, 0) + of(near, i, 0)) % 1000003
	}
	for i := range 120 {
		field := 0
		if i%3 != 0 {
			field = i * 7
		}
		t = (t*31 + of(boxed, i, field)) % 1000003
	}
	return b.String(), t % 101
}

// The code of a match grows with its arms, not with the variants of the enum
// (#22156). apart has no two tags near each other, so it has no table. near
// has one for its tags from 130 to 140, and boxed has one for 0 to 14.
func TestSelfHostSparseMatchHasNoEntryForEachVariant(t *testing.T) {
	prog, want := sparseMatchProg()
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "sparse.fern")
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	tables := map[string]string{"x86-64-linux": "jmp *%rdx", "arm64-linux": "br x16"}
	for target, jump := range tables {
		out := filepath.Join(dir, target+".s")
		cmd := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", out, src, h.stdlib)
		if combined, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for name, table := range map[string]bool{"apart": false, "near": true, "boxed": true} {
			_, b, found := strings.Cut(string(asm), "\n__fn_"+name+":\n")
			if !found {
				t.Fatalf("%s: no function %s in the listing", target, name)
			}
			b, _, _ = strings.Cut(b, ".cfi_endproc")
			if strings.Contains(b, jump) != table {
				t.Errorf("%s: a table in %s: %v, want %v:\n%s", target, name, !table, table, b)
			}
			if lines := strings.Count(b, "\n"); lines > 160 {
				t.Errorf("%s: %s has %d lines for at most 11 arms", target, name, lines)
			}
		}
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, prog, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "sparse-match", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}
