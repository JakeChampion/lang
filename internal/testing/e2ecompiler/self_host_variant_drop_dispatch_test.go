package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// V has nine variants with a counted field and five with none, in mixed
// order. The tags of an enum are consecutive, so the drop of V finds the
// variant with a table on the tag and no test of one tag. Few has four
// variants with a counted field, so its drop tests each one in turn. Each
// variant of M is the box of a struct. Gap is between the structs, but the
// members of a union get consecutive tags, so the drop of M also has a table.
const variantDropDispatchProg = `enum V {
    N0, A(string), N1(i32), B(string), C(i32[]), N2, D(string, string),
    E(string), F(i32[]), N3(i64), G(string), H(string), I(string), N4,
}

enum Few { P(string), Q(string), R(i32[]), S(string), T }

struct Ma { s: string }
struct Mb { s: string }
struct Gap { s: string }
struct Mc { xs: i32[] }
struct Md { s: string, t: string }
struct Me { s: string }
struct Mf { n: i32 }

enum M { Ma(Ma), Mb(Mb), Mc(Mc), Md(Md), Me(Me), Mf(Mf) }

@noinline function make(k: i32, s: string): V {
    let t = s + "x";
    return match (k % 14) {
        0 => N0, 1 => A(t), 2 => N1(k), 3 => B(t), 4 => C([k, k]), 5 => N2,
        6 => D(t, t + "y"), 7 => E(t), 8 => F([k]), 9 => N3(k as i64),
        10 => G(t), 11 => H(t), 12 => I(t), _ => N4,
    };
}

@noinline function weigh(v: V): i32 {
    return match (v) {
        A(s) => s.len(), B(s) => s.len() + 1, C(xs) => xs.len(), D(a, b) => a.len() + b.len(),
        E(s) => s.len(), F(xs) => xs.len(), G(s) => s.len(), H(s) => s.len(), I(s) => s.len(),
        N1(n) => n % 3, N3(n) => (n % 5i64) as i32, _ => 0,
    };
}

@noinline function few(k: i32, s: string): Few {
    let t = s + "z";
    return match (k % 5) { 0 => P(t), 1 => Q(t), 2 => R([k]), 3 => S(t), _ => T };
}

@noinline function light(v: Few): i32 {
    return match (v) { P(s) => s.len(), Q(s) => s.len(), R(xs) => xs.len(), S(s) => s.len(), T => 0 };
}

@noinline function member(k: i32, s: string): M {
    let t = s + "w";
    return match (k % 6) {
        0 => Ma(Ma { s: t }), 1 => Mb(Mb { s: t + t }), 2 => Mc(Mc { xs: [k] }),
        3 => Md(Md { s: t, t: t }), 4 => Me(Me { s: t }), _ => Mf(Mf { n: k }),
    };
}

@noinline function heft(v: M): i32 {
    return match (v) {
        Ma(m) => m.s.len(), Mb(m) => m.s.len(), Mc(m) => m.xs.len(), Md(m) => m.s.len() + m.t.len(),
        Me(m) => m.s.len(), Mf(m) => m.n % 2,
    };
}

@noinline function gap(k: i32): i32 {
    let g = Gap { s: "g" + k.to_string() };
    return g.s.len() - 2;
}

function main(): i32 {
    let total = 0;
    for k in 0..280 {
        total += weigh(make(k, "ab")) + light(few(k, "c")) + heft(member(k, "d")) + gap(k);
    }
    return if (total == 2138) { 42 } else { 1 };
}
`

func TestSelfHostVariantDropDispatchesOnTheTag(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "dispatch.fern")
	if err := os.WriteFile(src, []byte(variantDropDispatchProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "dispatch.s")
	cmd := exec.Command(h.cli, "-target", "x86-64-linux", "-emit", "asm", "-o", out, src, h.stdlib)
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("emitting: %v\n%s", err, combined)
	}
	asm, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	helper := func(name string) string {
		loc := regexp.MustCompile(`(?m)^__fn___sem_drop_\w*` + name + `\.r:\n`).FindIndex(asm)
		if loc == nil {
			t.Fatalf("no drop helper for %s in the listing", name)
		}
		body := string(asm[loc[1]:])
		if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
			body = body[:end]
		}
		return body
	}
	// A test of the tag is a compare with the tag as an immediate. A tag is
	// 65536 times the index of the shape plus the number of its fields.
	tagTest := regexp.MustCompile(`cmpq \$\d{5,}, %r\w+\n\s+(j\w+)`)
	jumps := func(body string) (below, equal int) {
		for _, m := range tagTest.FindAllStringSubmatch(body, -1) {
			if m[1] == "jae" || m[1] == "jb" {
				below++
			} else {
				equal++
			}
		}
		return below, equal
	}
	if body := helper("V"); !strings.Contains(body, "jmp *%rdx") {
		t.Errorf("the drop of V has no table on the tag:\n%s", body)
	} else if below, equal := jumps(body); below != 0 || equal != 0 {
		t.Errorf("the drop of V has %d tests of the tag order and %d tests of one tag, want 0 and 0:\n%s", below, equal, body)
	}
	if body := helper("M"); !strings.Contains(body, "jmp *%rdx") {
		t.Errorf("the drop of M has no table on the tag:\n%s", body)
	} else if below, equal := jumps(body); below != 0 || equal != 0 {
		t.Errorf("the drop of M has %d tests of the tag order and %d tests of one tag, want 0 and 0:\n%s", below, equal, body)
	}
	if below, equal := jumps(helper("Few")); below != 0 || equal != 4 {
		t.Errorf("the drop of Few has %d tests of the tag order and %d tests of one tag, want 0 and 4:\n%s", below, equal, helper("Few"))
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != 42 {
			t.Errorf("%s: exit %d, want 42", tg.target, got)
		}
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, variantDropDispatchProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != 42 {
			t.Fatalf("%s: exit %d, want 42\n%s", target, code, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "variant-drop-dispatch", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}

// Shape holds itself in Pair, so its drop is a chain loop. Five variants hold
// a counted field and the tags are consecutive, so the loop finds the variant
// with a table on the tag.
const chainDropDispatchProg = `enum Shape {
  Dot,
  Line(string),
  Box(string, string),
  Tri(string[]),
  Ring(i32),
  Tag(string),
  Pair(Shape, string),
  Empty,
}

function make(k: i32): Shape {
  let s = "s" + k.to_string();
  return match (k % 8) {
    0 => Shape.Dot,
    1 => Shape.Line(s),
    2 => Shape.Box(s, s + "b"),
    3 => Shape.Tri([s, s]),
    4 => Shape.Ring(k),
    5 => Shape.Tag(s),
    6 => Shape.Pair(Shape.Line(s), s),
    _ => Shape.Empty,
  };
}

function weight(x: Shape): i32 {
  return match (x) {
    Shape.Dot => 1,
    Shape.Line(a) => a.len(),
    Shape.Box(a, b) => a.len() + b.len(),
    Shape.Tri(xs) => xs.len(),
    Shape.Ring(n) => n % 3,
    Shape.Tag(a) => a.len() + 1,
    Shape.Pair(inner, a) => weight(inner) + a.len(),
    Shape.Empty => 0,
  };
}

function main(): i32 {
  let xs: Shape[] = [];
  for k in 0..40 {
    xs = xs.append(make(k));
  }
  let total = 0;
  for x in xs {
    total += weight(x);
  }
  return total % 256;
}
`

func TestSelfHostChainDropDispatchesOnTheTag(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "chain.fern")
	if err := os.WriteFile(src, []byte(chainDropDispatchProg), 0o644); err != nil {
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
		loc := regexp.MustCompile(`(?m)^__fn___sem_drop_\w*Shape(\.r)?:\n`).FindIndex(asm)
		if loc == nil {
			t.Fatalf("%s: no drop helper for Shape in the listing", target)
		}
		body := string(asm[loc[1]:])
		if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
			body = body[:end]
		}
		if !strings.Contains(body, jump) {
			t.Errorf("%s: the drop of Shape has no table on the tag:\n%s", target, body)
		}
	}
	// The sum of the weights of the 40 shapes.
	const want = 112
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, chainDropDispatchProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "chain-drop-dispatch", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}
