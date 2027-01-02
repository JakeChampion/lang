package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostCheckValueBlockPosition(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	decls := "enum Bx[T] { Full(T), Empty }\nfunction get(b: Bx[i32]): i32 { return 0; }\n"
	cases := []struct{ name, body string }{
		{"if", "function f(c: bool, n: i64): i32 { return get(if (c) { Full(n) } else { Full(1) }); }\n"},
		{"if-literal-first", "function f(c: bool, n: i64): i32 { return get(if (c) { Full(1) } else { Full(n) }); }\n"},
		{"match", "function f(k: i32, n: i64): i32 { return get(match (k) { 0 => Full(n), _ => Full(1) }); }\n"},
		{"block", "function f(n: i64): i32 { return get({ let m: i64 = n; Full(m) }); }\n"},
	}
	lead := regexp.MustCompile(`(?m)^[^\s:]+:(\d+):(\d+): error\[E036\]`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "prog.fern")
			if err := os.WriteFile(p, []byte(decls+tc.body+"function main(): i32 { return 0; }\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			goOut, _ := exec.Command(oracle, "-check", p).CombinedOutput()
			shOut, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
			want := lead.FindStringSubmatch(string(goOut))
			if want == nil {
				t.Fatalf("the Go checker drew no positioned E036\n%s", goOut)
			}
			got := lead.FindStringSubmatch(string(shOut))
			if got == nil || got[1] != want[1] || got[2] != want[2] {
				t.Errorf("self-host E036 not at the Go checker's %s:%s\n--- Go ---\n%s--- self-host ---\n%s", want[1], want[2], goOut, shOut)
			}
		})
	}
}

func TestSelfHostCheckLiteralMatchArmPosition(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	lead := regexp.MustCompile(`(?m)^[^\s:]+:(\d+):(\d+): error\[E031\]`)
	for _, arms := range []string{
		"0 => 1,\n    _ => \"bad\",",
		"0..3 => 1,\n    _ => \"bad\",",
		"0 when k > 0 => 1,\n    _ => \"bad\",",
	} {
		t.Run(arms, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "prog.fern")
			src := "function f(k: i32): () {\n  let x = match (k) {\n    " + arms + "\n  };\n}\nfunction main(): i32 { return 0; }\n"
			if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			goOut, _ := exec.Command(oracle, "-check", p).CombinedOutput()
			shOut, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
			want := lead.FindStringSubmatch(string(goOut))
			got := lead.FindStringSubmatch(string(shOut))
			if want == nil || got == nil || got[1] != want[1] || got[2] != want[2] {
				t.Errorf("E031 positions differ\n--- Go ---\n%s--- self-host ---\n%s", goOut, shOut)
			}
		})
	}
}

// Each `if` of a chain is a join of its own, so each gives its own E031 at its
// own `if` (#20809).
func TestSelfHostCheckIfChainPositions(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	lead := regexp.MustCompile(`(?m)^[^\s:]+:\d+:\d+: error\[E031\].*$`)
	for _, line := range []string{
		"let a = if (c) { Box { v: 3 as u8 } } else if (c) { Box { v: 1 as u8 } } else { Box { v: 2 as i64 } };",
		"let a = if (c) { Box { v: 3 as i64 } } else if (c) { Box { v: 1 as u8 } } else { Box { v: \"s\" } };",
		"let a = if (c) { Box { v: 3 } } else if (c) { Box { v: 1 as u8 } } else if (c) { Box { v: 4 as u8 } } else { Box { v: 2 as i64 } };",
		"let a = if (c) { 3 as u8 } else if (c) { 1 as u8 } else { \"s\" };",
		"let a = if (c) { 3 as u8 } else if (c) { \"t\" } else { 2 as u8 };",
		"let a = if (c) { \"q\" } else if (c) { 1 as u8 } else { 2 as u8 };",
		"let a = if (c) { Box { v: 3 as u8 } } else { match (k) { 1 => Box { v: 1 as u8 }, _ => Box { v: 2 as i64 } } };",
		"let a = if (c) { 1 as u8 } else { if (c) { 2 as u8 } else { \"s\" } };",
	} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "prog.fern")
			src := "struct Box[T] {\n  v: T,\n}\nfunction f(c: bool, k: i32): () {\n  " + line + "\n}\nfunction main(): i32 { return 0; }\n"
			if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			goOut, _ := exec.Command(oracle, "-check", p).CombinedOutput()
			shOut, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
			want := lead.FindAllString(string(goOut), -1)
			got := lead.FindAllString(string(shOut), -1)
			if len(want) == 0 || strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("E031 diagnostics differ\n--- Go ---\n%s--- self-host ---\n%s", goOut, shOut)
			}
		})
	}
}

func TestSelfHostCheckGenericCallPosition(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	lead := regexp.MustCompile(`(?m)^[^\s:]+:(\d+):(\d+): error\[E040\]: (.+)$`)
	for _, src := range []string{
		"import \"std/array\";\nfunction main(): i32 { let xs = [1]; let ys = xs.map[i32, i32, i32]((n: i32): i32 => n); return 0; }\n",
		"function id[T](x: T): T { return x; }\nfunction main(): i32 { return id[i32, i32](1); }\n",
	} {
		p := filepath.Join(t.TempDir(), "prog.fern")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		goOut, _ := exec.Command(oracle, "-check", p).CombinedOutput()
		shOut, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
		want := lead.FindStringSubmatch(string(goOut))
		got := lead.FindStringSubmatch(string(shOut))
		if want == nil || got == nil || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
			t.Errorf("E040 positions or messages differ\n--- Go ---\n%s--- self-host ---\n%s", goOut, shOut)
		}
	}
}

func TestSelfHostCheckFStringToStringPosition(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	lead := regexp.MustCompile(`(?m)^[^\s:]+:(\d+):(\d+): error\[E038\]: (.+)$`)
	p := filepath.Join(t.TempDir(), "prog.fern")
	src := "struct P { x: i32 }\n\nfunction main(): i32 {\n  let p = P { x: 7 };\n  let s = f\"p = {p}\";\n  return 0;\n}\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	goOut, _ := exec.Command(oracle, "-check", p).CombinedOutput()
	shOut, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
	want := lead.FindStringSubmatch(string(goOut))
	got := lead.FindStringSubmatch(string(shOut))
	if want == nil || got == nil || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Errorf("E038 positions or messages differ\n--- Go ---\n%s--- self-host ---\n%s", goOut, shOut)
	}
}

// A value block is an argument of a call or has a declared type. The two
// checkers must give the same diagnostics for it, and none for a block that
// is correct.
func TestSelfHostCheckValueBlockDestinationAgreesWithGo(t *testing.T) {
	const split = "match (x) { 0 => Box { v: 1 as u8 }, _ => Box { v: 2 as i64 } }"
	linesAgreeWithGo(t, valueBlockBefore, valueBlockAfter, []string{
		"g(match (x) { 0 => Box { v: 3 }, _ => Box { v: 1 as u8 } });",
		"g(match (x) { 0 => Box { v: 1 as u8 }, _ => Box { v: 3 } });",
		"g(match (x) { 0 => Box { v: 3 }, 1 => Box { v: 1 as u8 }, _ => Box { v: 2 as u8 } });",
		"let z = r(match (x) { 0 => Box { v: 3 }, _ => Box { v: 1 as u8 } });",
		"g(match (x) { 0 => Box { v: 1 as u8 }, _ => Box { v: 2 as i64 } });",
		"id(match (x) { 0 => Box { v: 1 as u8 }, _ => Box { v: 2 as i64 } });",
		"g(" + valueBlockOpen + ");",
		"g(if (c) { Box { v: 3 } } else if (c) { Box { v: 1 as u8 } } else { Box { v: 2 as i64 } });",
		"k(" + valueBlockOpen + ");",
		"let a: Box[u8] = " + valueBlockOpen + ";",
		"let a: Box[u8] = match (x) { 0 => Box { v: 3 }, _ => Box { v: 2 as i64 } };",
		"let t = (" + split + ", 1);",
		"let t = ((" + split + ", 1), 2);",
		"let t = [(" + split + ", 1)];",
		"let t = W { b: " + split + " };",
		"let t = (match (x) { 0 => Box { v: 3 }, _ => Box { v: 1 as u8 } }, 1);",
		"let t = W { b: match (x) { 0 => Box { v: 3 }, _ => Box { v: 1 as u8 } } };",
		"let t = (if (c) { Box { v: 1 as u8 } } else { Box { v: 2 as i64 } }, 1);",
		"let t: (Box[u8], i32) = (" + split + ", 1);",
		"let t: W[u8] = W { b: " + split + " };",
		"let t = W[u8] { b: " + split + " };",
		"let t = V { b: " + split + " };",
		"let t: Box[u8][] = [" + split + "];",
		"let t: (V, i32) = (V { b: " + split + " }, 2);",
	})
}

const valueBlockOpen = "match (x) { 0 => Box { v: 3 }, 1 => Box { v: 1 as u8 }, _ => Box { v: 2 as i64 } }"

const valueBlockBefore = "struct Box[T] {\n  v: T,\n}\nstruct W[T] {\n  b: Box[T],\n}\nstruct V {\n  b: Box[u8],\n}\nfunction g[T](b: Box[T]): () {}\nfunction id[T](b: T): () {}\nfunction r[T](b: Box[T]): Box[T] { return b; }\nfunction k(b: Box[u8]): () {}\nfunction f(c: bool, x: i32): () {\n  "

const valueBlockAfter = "\n}\nfunction h(x: i32): Box[u8] {\n  return " + valueBlockOpen + ";\n}\nfunction main(): i32 { return 0; }\n"

// linesAgreeWithGo checks that the two checkers give the same diagnostics,
// at the same positions, for the program before + line + after of each line.
func linesAgreeWithGo(t *testing.T, before, after string, lines []string) {
	lead := regexp.MustCompile(`(?m)^[^\s:]+:\d+:\d+: error\[E\d+\].*$`)
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, line := range lines {
		t.Run(line, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "prog.fern")
			if err := os.WriteFile(p, []byte(before+line+after), 0o644); err != nil {
				t.Fatal(err)
			}
			goOut, _ := exec.Command(oracle, "-check", p).CombinedOutput()
			shOut, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
			if strings.Contains(string(goOut), "error[P") {
				t.Fatalf("the program does not parse, so no check ran\n%s", goOut)
			}
			want := lead.FindAllString(string(goOut), -1)
			got := lead.FindAllString(string(shOut), -1)
			if strings.Contains(string(shOut), "error: internal: ") {
				t.Errorf("the compiler gives an internal error\n%s", shOut)
			}
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("diagnostics differ\n--- Go ---\n%s--- self-host ---\n%s", goOut, shOut)
			}
		})
	}
}

// An element of an array literal does not join the first element. The E034
// names the type of an integer literal as written, and not the float type
// that the declared type of the array gives it.
func TestSelfHostCheckArrayElementLabelAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, "function main(): i32 {\n  ", "\n  return 0;\n}\n", []string{
		"let ts: f32[] = [true, 1];",
		"let ts: f64[] = [true, 1];",
		"let ts: f32[] = [true, 1 + 2];",
		"let ts: f32[] = [true, 1, 2.5];",
		"let ts: f32[] = [\"a\", 1, 2];",
		"let ts: f32[][] = [[true, 1]];",
		"let ts: i64[] = [true, 1];",
		"let ts: f32[] = [1, true, 2];",
		"let ts: f32[] = [1.5, true, 1];",
		"let ts = [true, 1];",
	})
}

// A tuple element of an array literal does not fit the declared type. The
// label of the value names a number literal part as written. A typed part
// takes the part of the declared type only when it widens with no loss.
func TestSelfHostCheckArrayOfTuplesLabelAgreesWithGo(t *testing.T) {
	before := "struct W { a: (u8, bool)[] }\nfunction h(a: (u8, bool)[]): () {}\nfunction main(): i32 { return 0; }\nfunction f(p: i32, q: u8): (u8, bool)[] {\n  let ts2: (u8, bool)[] = [];\n  "
	linesAgreeWithGo(t, before, "\n  return ts2;\n}\n", []string{
		"let ts: (f32, f32)[] = [(true, 1.0)];",
		"let ts: (f32, f32)[] = [(true, 1)];",
		"let ts: (f32, f32)[][] = [[(true, 1.0)]];",
		"let ts: (bool, f32)[] = [(1, 1.0)];",
		"let ts: (f32, f32)[] = [(true, 1.0), (1, 1)];",
		"let ts: (u8, bool)[] = [(1, 2), (3, 4)];",
		"let ts: ((u8, bool), i32)[] = [((1, 2), 3)];",
		"let ts: ((f32, bool)[], i32) = ([(1.5, 2)], 3);",
		"let ts: (i64, bool)[] = [(1, 2)];",
		"let ts: (i64, bool)[] = [(p, 2)];",
		"let ts: (i64, bool)[] = [(1 as u8, 2)];",
		"let ts: (u8, bool)[] = [(q, 2)];",
		"let ts: (f64, bool)[] = [(1.5, 2)];",
		"let ts: (u8, bool) = (1, 2);",
		"h([(1, 2)]);",
		"ts2 = [(1, 2)];",
		"return [(1, 2)];",
		"let w = W { a: [(1, 2)] };",
	})
}

// An element of an array literal does not join a composite first element.
// The E034 names the first element with its number literals at the declared
// type, when the first element can take that type.
func TestSelfHostCheckArrayAnchorLabelAgreesWithGo(t *testing.T) {
	before := "function h2(a: u8[][]): () {}\nfunction main(): i32 { return 0; }\nfunction f(p: i32, q: u8): () {\n  "
	linesAgreeWithGo(t, before, "\n}\n", []string{
		"let ts: u8[][] = [[1], [true]];",
		"let ts: f32[][] = [[1], [true]];",
		"let ts: u8[][] = [[1, 2], [3], [true]];",
		"let ts: u8[][][] = [[[1]], [[true]]];",
		"let ts: (u8, i32)[] = [(1, 2), true];",
		"let ts: u8[][] = [[p], [true]];",
		"let ts: i64[][] = [[p], [true]];",
		"let ts: u8[][] = [[1], [true], [2]];",
		"let ts: u8[][] = [[1], [\"a\"], [true]];",
		"let ts: u8[][] = [[1.5], [true]];",
		"let ts: (f32, f32)[] = [(true, 1.0), (1, 1)];",
		"let ts: u8[] = [1, true];",
		"h2([[1], [true]]);",
		"let ts: u8[][] = [[5], [p], [true]];",
		"let ts: (u8, i32)[] = [(5, 6), (p, p), true];",
		"let ts: (u8, i32)[] = [(5, 6), (q, p), true];",
	})
}

// A generic call beside a float literal keeps its integer literals open (#20896).
func TestSelfHostCheckGenericCallBesideFloatAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\nstruct W[T] {\n  b: Box[T],\n  c: T,\n}\nstruct V[T] {\n  b: Box[T],\n}\nfunction idt[T](v: T): T { return v; }\nfunction mk[T](v: T): Box[T] { return Box { v: v }; }\nfunction g2(b: Box[f64]): () {}\nfunction g[T](b: Box[T]): () {}\nfunction gg[T](b: Box[T], c: T): () {}\nfunction main(): i32 {\n  let c = true;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let b: Box[f64] = idt(Box { v: 2 });",
		"g2(idt(Box { v: 2 }));",
		"let t = W { b: idt(Box { v: 2 }), c: 2.5 };",
		"let t = W { b: Box { v: 2 }, c: 2.5 };",
		"let t: W[f64] = W { b: idt(Box { v: 2 }), c: 2.5 };",
		"gg(idt(Box { v: 2 }), 2.5);",
		"gg(Box { v: 2 }, 2.5);",
		"let t = if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } };",
		"g(if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } });",
		"g2(if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } });",
		"let t = V { b: if (c) { Box { v: 2 } } else { Box { v: 2.5 } } };",
		"let t: V[f64] = V { b: if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } } };",
		"let t = [idt(Box { v: 2 }), Box { v: 2.5 }];",
		"let t = (idt(Box { v: 2 }), 1) == (Box { v: 2.5 }, 1);",
		"gg(mk(2), 2.5);",
		"gg(idt(Box { v: 2 }), idt(2.5));",
		"gg(idt(Box { v: 2 }), 3);",
		"let x: f64 = 1.5; gg(idt(Box { v: 2 }), x);",
		"let t = W { b: mk(2), c: 2.5 };",
		"let t = W { b: idt(Box { v: 2 }), c: 3 };",
		"let x: f64 = 1.5; let t = W { b: idt(Box { v: 2 }), c: x };",
		"let x: u8 = 1; let t = W { b: idt(Box { v: 2 }), c: x };",
		"let x: u8 = 1; gg(idt(Box { v: 2 }), x);",
		"let t = W { b: idt(Box { v: 2.5 }), c: 3 };",
		"gg(idt(Box { v: 2.5 }), 3);",
		"let t = V { b: if (c) { Box { v: 2.5 } } else { idt(Box { v: 2 }) } };",
		"g(if (c) { Box { v: 2.5 } } else { idt(Box { v: 2 }) });",
		"let t = [mk(2), Box { v: 2.5 }];",
		"let t = if (c) { mk(2) } else { Box { v: 2.5 } };",
		"let t = [mk(2), mk(2.5)];",
		"let t = (mk(2), 1) == (mk(2.5), 1);",
		"let t = [idt(2), 2.5];",
		"let t = W { b: Box { v: idt(2) }, c: 2.5 };",
		"let t = W { b: mk(2.5), c: 2.5 }; let u: W[f32] = t;",
		"let n = 2; let t = W { b: mk(2), c: 2.5 }; let m: i32 = n;",
	})
}

// An integer literal local keeps its integer type through a generic call
// beside a float (#20916, #20905). The value that brings the float has the
// diagnostic, and the type names are the written ones.
// The call of a literal has the type of the local in the call beside it.
func TestSelfHostLiteralCallBesideALiteralLocalCallRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, `struct Box[T] {
  v: T,
}

function mk[T](v: T): Box[T] {
  return Box { v: v };
}

function main(): i32 {
  let n = 2;
  let a = [mk(n), mk(300)];
  let m: i64 = n;
  let total: i64 = m;
  for b in a {
    total = total + b.v;
  }
  if (total != 304) {
    return 1;
  }
  return 0;
}
`)
}

// The call of a literal has the type of the typed call after it.
func TestSelfHostLiteralCallBeforeATypedCallRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, `struct Box[T] {
  v: T,
}

function mk[T](v: T): Box[T] {
  return Box { v: v };
}

function hr[T](a: T, b: T): T {
  return a;
}

function main(): i32 {
  let u: u8 = 200;
  let b = [mk(3), mk(u)];
  let total: u8 = 0;
  for x in b {
    total = total + x.v;
  }
  if (total != 203) {
    return 1;
  }
  let f: f32 = 1.5;
  let c = [mk(3), mk(f)];
  let sum: f32 = c[0].v + c[1].v;
  if (sum != 4.5) {
    return 2;
  }
  let d = if (u == 200) { mk(55) } else { mk(u) };
  let e: u8 = d.v + u;
  if (e != 255) {
    return 3;
  }
  let m = match (u) { 200 => mk(5), _ => mk(u) };
  let k: u8 = m.v + u;
  if (k != 205) {
    return 4;
  }
  let h = hr(mk(7), mk(u));
  let j: u8 = h.v + u;
  if (j != 207) {
    return 5;
  }
  let p = hr(mk(u), mk(7));
  let q: u8 = p.v + 7;
  if (q != 207) {
    return 6;
  }
  return 0;
}
`)
}

func TestSelfHostCheckLiteralLocalThroughGenericCallAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\nstruct W[T] {\n  b: Box[T],\n  c: T,\n}\n" +
		"function mk[T](v: T): Box[T] { return Box { v: v }; }\n" +
		"function gg[T](b: Box[T], c: T): () {}\n" +
		"function hr[T](a: T, b: T): T { return a; }\n" +
		"function main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let n = 2; let t = W { b: mk(n), c: 2.5 };",
		"let n = 2; let t = W { b: mk(n + 1), c: 2.5 };",
		"let n = 2; let m = n; let t = W { b: mk(m), c: 2.5 };",
		"let n = 2; let t = W { b: mk(n), c: 2.5 }; let m: i32 = n;",
		"let n = 2; let t = W { b: mk(mk(n).v), c: 2.5 };",
		// A typed float beside the local or beside the call.
		"let n = 2; let x: f32 = 1.5; gg(mk(n), x);",
		"let n = 2; let x: f32 = 1.5; let p = hr(n, x);",
		"let n = 2; let x: f32 = 1.5; let p = hr(n, x); let g: bool = p;",
		"let n = 2; let p = hr(mk(n).v, 2.5);",
		// Two calls at one type parameter.
		"let n = 2; let p = hr(mk(n), mk(2.5));",
		"let n = 2; let p = hr(mk(n), mk(2.5)); let m: u8 = n;",
		"let n = 2; let p = hr(mk(2.5), mk(n));",
		"let n = 2; let x: f32 = 1.5; let p = hr(mk(n), mk(x));",
		"let n = 2; let p = hr((mk(n), 1), (mk(2.5), 1));",
		"let n = 2; let p = hr([mk(n)], [mk(2.5)]);",
		// The values of a join.
		"let n = 2; let a = [mk(2.5), mk(n)];",
		"let n = 2; let a = [[mk(n)], [mk(2.5)]];",
		"let n = 2; let a = if (n == 2) { mk(n) } else { mk(2.5) };",
		"let n = 2; let a = if (n == 2) { mk(n) } else { mk(2.5) }; let g: bool = a;",
		"let n = 2; let a = if (n == 2) { mk(2.5) } else { mk(n) }; let g: bool = a;",
		"let n = 2; let a = match (n) { 1 => mk(n), _ => mk(2.5) };",
		"let n = 2; let a = match (n) { 1 => mk(n), _ => mk(2.5) }; let g: bool = a;",
		"let n = 2; let a = match (n) { 1 => mk(2.5), 2 => mk(1.5), _ => mk(n) }; let g: bool = a;",
		"let n = 2; let a = [mk(n), mk(2.5)];",
		"let n = 2; let a = [mk(n), mk(2.5)]; let m: u8 = n;",
		"let n = 2; let a = [mk(2.5), mk(n)]; let m: u8 = n;",
		"let n = 2; let a = [mk(n), mk(2.5), mk(3)];",
		// A value that does not join has one diagnostic.
		"let u: u8 = 1; let a = [(mk(u), 1), (mk(2.5), 1)];",
		"let n = 2; let a = [(mk(n), 1), (mk(2.5), 1)];",
		"let u: u8 = 1; let a = if (u == 1) { (mk(u), 1) } else { (mk(2.5), 1) };",
		"let n = 2; let a = if (n == 2) { (mk(n), 1) } else { (mk(2.5), 1) };",
		"let m: i32 = 2; let a = match (m) { 1 => mk(m), _ => mk(2.5) }; let g: bool = a;",
		"let m: i32 = 2; let a = [mk(m), mk(2.5), mk(3)]; let g: bool = a;",
		"let u: u8 = 1; let a = [u, \"s\", 300];",
		// A call of a literal follows the local of the call beside it.
		"let n = 2; let a = [mk(n), mk(3)]; let m: u8 = n;",
		"let n = 2; let a = [mk(3), mk(n)]; let m: u8 = n;",
		"let n = 2; let a = [mk(n), mk(3)]; let m: i64 = n;",
		"let n = 2; let a = [mk(n), mk(300)]; let m: u8 = n;",
		"let n = 2; let a = [mk(n), mk(3)]; let m: u8 = n; let g: bool = a;",
		"let u: u8 = 1; let a = [mk(u), mk(3)]; let g: bool = a;",
		"let u: u8 = 1; let a = [(mk(u), 1), (mk(3), 1)]; let g: bool = a;",
		"let x: f32 = 1.0; let a = [mk(x), mk(3.5)]; let g: bool = a;",
		// A call of a literal takes the type of the typed value after it.
		"let u: u8 = 1; let b = [mk(3), mk(u)]; let g: bool = b;",
		"let u: u8 = 1; let b = [mk(3), mk(4), mk(u)]; let g: bool = b;",
		"let u: u8 = 1; let b = [mk(3), Box { v: u }]; let g: bool = b;",
		"let u: u8 = 1; let b = [mk(300), mk(u)];",
		"let x: f32 = 1.0; let b = [mk(3), mk(x)]; let g: bool = b;",
		"let u: u8 = 1; let b = [mk(2.5), mk(u)];",
		"let n = 2; let a = [(mk(n), 1), (mk(3), 1)]; let m: u8 = n;",
		"let n = 2; let a = [(mk(n), 1), (mk(3), 1)]; let m: u8 = n; let g: bool = a;",
		"let u: u8 = 1; let b = if (u == 1) { mk(3) } else { mk(u) }; let g: bool = b;",
		"let u: u8 = 1; let b = match (u) { 1 => mk(3), _ => mk(u) }; let g: bool = b;",
		"let u: u8 = 1; let b = match (u) { 1 => mk(3), 2 => mk(4), _ => mk(u) }; let g: bool = b;",
		"let u: u8 = 1; let b = if (u == 1) { mk(300) } else { mk(u) };",
		"let x: f32 = 1.0; let b = if (x == 1.0) { mk(3) } else { mk(x) }; let g: bool = b;",
		"let u: u8 = 1; let b = if (u == 1) { mk(2.5) } else { mk(u) };",
		"let u: u8 = 1; let b = hr(mk(3), mk(u)); let g: bool = b;",
		"let u: u8 = 1; let b = hr(mk(u), mk(3)); let g: bool = b;",
		"let u: u8 = 1; let b = hr(mk(300), mk(u));",
		"let u: u8 = 1; let b = hr(mk(u), mk(300));",
		"let u: u8 = 1; let b = hr(mk(2.5), mk(u));",
		"let u: u8 = 1; let b = hr(mk(u), mk(2.5));",
		"let x: f32 = 1.0; let b = hr(mk(3), mk(x)); let g: bool = b;",
		"let u: u8 = 1; gg(mk(3), u); gg(mk(300), u);",
		"let u: u8 = 1; gg(mk(2.5), u);",
		"let b: Box[u8] = mk(2.5);",
		"let n = 2; let a = [mk(n), mk(2.5)]; let m: u8 = n; let g: bool = a;",
		"let n = 2; let a = [[mk(n)], [mk(2.5)]]; let m: u8 = n; let g: bool = a;",
		"let n = 2; let a = [mk(2.5), mk(n)]; let m: u8 = n; let g: bool = a;",
		// A tuple that does not join keeps its integer literal part.
		"let u: u8 = 1; let a = [(u, 1), (2.5, 2.5)]; let g: bool = a;",
		"let u: u8 = 1; let a = [(2.5, 2.5), (u, 1)]; let g: bool = a;",
		"let u: u8 = 1; let a = [(mk(u), 1), (mk(2.5), 2.5)]; let g: bool = a;",
		"let u: u8 = 1; let a = [([u], 1), ([2.5], 2.5)]; let g: bool = a;",
		"let u: u8 = 1; let a = [(Box { v: u }, 1), (Box { v: 2.5 }, 2.5)]; let g: bool = a;",
		"let u: u8 = 1; let a = [Some((u, 1)), Some((2.5, 2.5))]; let g: bool = a;",
		"let n = 2; let a = [(mk(n), 1), (mk(2.5), 2.5)]; let g: bool = a;",
		"let n = 2; let a = [(mk(n), 1), (mk(2.5), 2.5)]; let m: u8 = n; let g: bool = a;",
		"let u: u8 = 1; let a = if (u == 2) { (u, 1) } else { (2.5, 2.5) }; let g: bool = a;",
		"let u: u8 = 1; let a = if (u == 2) { (2.5, 2.5) } else { (u, 1) }; let g: bool = a;",
		"let u: u8 = 1; let a = match (u) { 1 => (u, 1), _ => (2.5, 2.5) }; let g: bool = a;",
		"let n = 2; let a = if (n == 2) { (mk(n), 1) } else { (mk(2.5), 2.5) }; let g: bool = a;",
		"let n = 2; let a = match (n) { 2 => (mk(n), 1), _ => (mk(2.5), 2.5) }; let g: bool = a;",
		// The typed part joins, so the literal part takes the float.
		"let u: u8 = 1; let a = [(u, 1), (3, 2.5)]; let g: bool = a;",
		"let u: u8 = 1; let a = if (u == 2) { (u, 1) } else { (3, 2.5) }; let g: bool = a;",
		// Integers only, a float local, and literals only have no diagnostic.
		"let n = 2; let p = hr(mk(n), mk(3)); let m: u8 = n;",
		"let n = 2; let a = if (n == 2) { mk(n) } else { mk(3) }; let m: u8 = n;",
		"let n = 2.0; let a = [mk(n), mk(2.5)]; let b = if (n == 2.0) { mk(n) } else { mk(2.5) }; let p = hr(mk(n), mk(2.5));",
		"let a = [mk(2), mk(2.5)]; let b = if (true) { mk(2) } else { mk(2.5) }; let p = hr(mk(2), mk(2.5));",
	})
}

// Only the type parameter that a literal binds takes the type of the typed
// call after it.
func TestSelfHostCheckLiteralCallOfTwoParametersAgreesWithGo(t *testing.T) {
	before := "struct Pair[A, B] {\n  a: A,\n  b: B,\n}\n" +
		"function mk2[A, B](a: A, b: B): Pair[A, B] { return Pair { a: a, b: b }; }\n" +
		"function main(): i32 {\n  let u: u8 = 1; let w: u16 = 2;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let p = [mk2(u, 3), mk2(u, w)]; let g: bool = p;",
		"let q = [mk2(u, 3), mk2(w, w)];",
		"let r = [mk2(3, 4), mk2(u, w)]; let g: bool = r;",
		"let r = [mk2(3, 2.5), mk2(u, w)];",
	})
}

// An integer literal takes the float type of the other operand, but not from
// a float literal.
func TestSelfHostCheckIntegerLiteralBesideFloatOperandAgreesWithGo(t *testing.T) {
	before := "import \"core/cmp\";\n" +
		"@derive(cmp.Eq)\n" +
		"struct P[T] { v: T }\n" +
		"function idt[T](a: T): T { a }\n" +
		"function box[T](v: T): P[T] { P { v: v } }\n" +
		"function mk(): P[f64] { P { v: 2.5 } }\n" +
		"function main(): i32 {\n" +
		"  let df: f64 = 2.5;\n" +
		"  let lf = 2.5;\n" +
		"  let dp: P[f64] = P { v: 2.5 };\n" +
		"  let lp = P { v: 2.5 };\n" +
		"  let dt: (f64, i32) = (2.5, 1);\n" +
		"  let lt = (2.5, 1);\n" +
		"  let dop: Option[f64] = Some(2.5);\n" +
		"  let lop = Some(2.5);\n"
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let t = P { v: 2 } == dp;",
		"let t = P { v: 2 } == mk();",
		"let t = P { v: 2 } == lp;",
		"let t = lp == P { v: 2 };",
		"let t = P { v: 2 } == P { v: 2.5 };",
		"let t = P { v: 2.5 } == P { v: 2 };",
		"let t = P { v: 2 } == P { v: df };",
		"let t = P { v: 2 } == idt(P { v: 2.5 });",
		"let t = (P { v: 2 }, 1) == (dp, 1);",
		"let t = (P { v: 2 }, 1) == (lp, 1);",
		"let t = (P { v: 2 }, 1) == (P { v: 2.5 }, 1);",
		"let t = (P { v: 2.5 }, 1) == (P { v: 2 }, 1);",
		"let t = (idt(P { v: 2 }), 1) == (P { v: 2.5 }, 1);",
		"let t = P { v: (2, 1) } == P { v: (2.5, 1) };",
		"let t = P { v: P { v: 2 } } == P { v: P { v: 2.5 } };",
		"let t = P { v: 2 } == P { v: lf };",
		"let t = (P { v: 2 }, 1) == (P { v: lf }, 1);",
		"let t = (P { v: 2 }, 2.5) == (dp, 2.5);",
		"let t = (P { v: 2 }, 2.5) == (P { v: df }, 2.5);",
		"let t = Some(P { v: 2 }) == Some(P { v: 2.5 });",
		"let t = Some(P { v: 2 }) == Some(dp);",
		"let t = Some(P { v: 2 }) == Some(lp);",
		"let t = P { v: Some(2) } == P { v: Some(2.5) };",
		"let t = P { v: [2] } == P { v: [2.5] };",
		"let t = P { v: 2 } == P { v: 2.5 + df };",
		"let t = P { v: 2 } == P { v: -2.5 };",
		"let t = (2, P { v: 2 }) == (df, P { v: 2.5 });",
		"let t = P { v: 2 } < P { v: 2.5 };",
		"let t = (P { v: 2 }, 1) == (idt(P { v: 2.5 }), 1);",
		"let t = P { v: 2 } == if df > 1.0 { P { v: 2.5 } } else { P { v: 3.5 } };",
		"let t = box(2) == box(2.5);",
		"let t = (box(2), 1) == (box(2.5), 1);",
		"let t = (box(2.5), 1) == (box(2), 1);",
		"let t = (P { v: 2 }, 1) == (box(2.5), 1);",
		"let t = P { v: 2 } == box(df);",
		"let t = P { v: 2 } == box(idt(2.5));",
		"let t = Some(box(2)) == Some(box(2.5));",
		"let a = box(2.5); let t = P { v: 2 } == a;",
		"let a = idt(P { v: 2.5 }); let t = P { v: 2 } == a;",
		"let a = Some(box(2.5)); let t = Some(P { v: 2 }) == a;",
		"let t = [P { v: 2 }] == [P { v: 2.5 }];",
		"let t = [P { v: 2.5 }] == [P { v: 2 }];",
		"let t = [(P { v: 2 }, 1)] == [(P { v: 2.5 }, 1)];",
		"let t = [[P { v: 2 }]] == [[P { v: 2.5 }]];",
		"let t = [P { v: 2 }] == [P { v: df }];",
		"let t = [2, 3] == [2, 2.5];",
		"let t = [2, 3] == [2, df];",
	})
}

// Two composite literals compare at the wider type. A literal beside a typed
// value takes the type of that value.
func TestSelfHostCheckTwoCompositeLiteralsCompareAgreesWithGo(t *testing.T) {
	before := "import \"core/cmp\";\n@derive(cmp.Eq)\nstruct P[T] { v: T }\nfunction main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let t = Some(2) == Some(5000000000);",
		"let t = Some(5000000000) == Some(2);",
		"let t = (Some(2), 1) == (Some(5000000000), 1);",
		"let t = (Some(5000000000), 1) == (Some(2), 1);",
		"let t = (2, 1) == (5000000000, 1);",
		"let t = [Some(2)] == [Some(5000000000)];",
		"let t = P { v: Some(2) } == P { v: Some(5000000000) };",
		"let o: Option[i32] = Some(1); let t = o == Some(5000000000);",
		"let o: Option[i32] = Some(1); let t = Some(5000000000) == o;",
		"let o: Option[i64] = Some(1); let t = Some(5000000000) == o;",
		"let t = (Some(2), Some(5000000000)) == (Some(5000000000), Some(2));",
		"let t = (2, 5000000000) == (5000000000, 2);",
		"let t = Some((2, 1)) != Some((5000000000, 1));",
		"let t = Some(300) == Some(5);",
		"let t = Some(5000000000) == Some(6000000000);",
		"let w: i32 = 1; let t = (w, 1) == (5000000000, 1);",
		"let w: i32 = 1; let t = (5000000000, 1) == (w, 1);",
		"let u: u8 = 1; let t = Some(u) == Some(300);",
		"let u: u8 = 1; let t = Some(300) == Some(u);",
		"let u: u8 = 1; let t = (Some(u), 1) == (Some(300), 1);",
		"let u: u8 = 1; let t = [u] == [300];",
		"let u: u8 = 1; let t = Some([u, 2]) == Some([300, 2]);",
		"let u: u8 = 1; let t = Some((u, 1)) == Some((30, 1));",
		"let u: i16 = 1; let t = Some(u) != Some(-40000);",
		"let u: f32 = 1.5; let t = Some(u) == Some(2.5);",
	})
}

// A generic call that only literals bind joins with the literal that it is
// compared with. An open composite local does the same.
func TestSelfHostCheckOpenCallComparedWithALiteralAgreesWithGo(t *testing.T) {
	before := "import \"core/cmp\";\nimport \"std/option\";\nfunction ident[T](a: T): T { a }\nfunction two[T](a: T, b: T): T { a }\nfunction pr3[T](a: T, b: T): T { a }\nstruct Bx[A] { v: A, k: i32 }\nfunction main(): i32 {\n  let f = true;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let r = ident(2) == 5000000000;",
		"let r = ident((f, 2)) == (true, 5000000000);",
		"let r = (true, 5000000000) == ident((f, 2));",
		"let r = ident([2]) == [5000000000];",
		"let r = ident(Some(2)) == Some(5000000000);",
		"let r = two((f, 2), (f, 3)) == (true, 5000000000);",
		"let r = ident((true, 2)) == ident((true, 5000000000));",
		"let r = ident((f, 2)) < (true, 5000000000);",
		"let r = ident((f, 2)) == (true, 2);",
		"let x: i64 = 5; let r = ident((f, 2)) == (true, x);",
		"let x: i64 = 5; let r = ident((2, f)) == (x, true);",
		"let x: i64 = 5; let r = ident((f, 2)) != (f, x);",
		"let x: i64 = 5; let r = (x, true) == ident((2, f));",
		"let x: i64 = 5; let t = (true, x); let r = ident((f, 2)) == t;",
		"let x: i64 = 5; let k: u8 = 2; let r = ident((k, 2)) == (k, x);",
		"let x: i64 = 5; let k: u8 = 2; let r = ident((k, 2)) == (x, x);",
		"let y: f64 = 5.0; let r = ident((f, 2)) == (true, y);",
		"let y: f64 = 5.0; let r = ident((f, 2.5)) == (true, y);",
		"let x: u8 = 5; let r = ident((f, 300)) == (true, x);",
		"let r = ident((f, 2)) == (true, 2.5);",
		"let k = 2; let r = ident((f, k)) == (true, 5000000000);",
		"let k: i32 = 2; let r = ident((f, k)) == (true, 5000000000);",
		"let u: u8 = 3; let r = ident((u, 2)) == (300, 2);",
		"let x: i64 = 5; let r = ident((f, 2)) == (true, x);",
		"let t = ident((f, 2)); let r = t == (true, 5000000000);",
		"let t = (f, 2); let r = t == (true, 5000000000);",
		"let t = (f, 2); let r = (true, 5000000000) == t;",
		"let t = Some(2); let r = t == Some(5000000000);",
		"let t = [2]; let r = t == [5000000000];",
		"let t = (f, 2); let r = t == (true, 2.5);",
		"let t = (f, 2); let u: (bool, u8) = (true, 2); let r = t == u;",
		"let t = (f, 300); let u: (bool, u8) = (true, 2); let r = t == u;",
		"let a = [ident((f, 2)), (true, 5000000000)];",
		"let a = [(true, 5000000000), ident((f, 2))];",
		"let a = [ident([2]), [5000000000]];",
		"let a = [ident(Some(2)), Some(5000000000)];",
		"let a = [ident((true, 2)), ident((true, 5000000000))];",
		"let a = [ident((2, 1)), (5, 1)]; let r = a[0].1 + 5000000000;",
		"let u: u8 = 3; let a = [ident((u, 2)), (3, 5000000000)];",
		"let u: u8 = 3; let a = [ident((u, 2)), (300, 2)];",
		"let a = (ident((2, 1)), 1); let r = a.0.0 + 5000000000;",
		"let a = (ident([2]), ident(Some(3))); let r = a.0[0] + 5000000000;",
		"let a = (1, ident((f, 2))); let b: (i32, (bool, u8)) = a;",
		"let a = (1, ident((f, 300))); let b: (i32, (bool, u8)) = a;",
		"let a = [(ident((2, 1)), 1)]; let r = a[0].0.0 + 5000000000;",
		"let a = Bx { v: ident((2, 1)), k: 1 }; let r = a.v.0 + 5000000000;",
		"let a = (ident((2, 1)), 2.5);",
		"let a = (ident((2, 2.5)), 1);",
		"let a = two((ident((2, 1)), 1), ((5000000000, 1), 1));",
		"let a = (ident(two((2, 1), (3, 1))), 1); let r = a.0.0 + 5000000000;",
		"let k: u8 = 2; let a = (ident((k, 1)), 1); let r = a.0.0 + 5000000000;",
		"let k: u8 = 2; let a = (ident((k, 1)), 1); let r = a.0.1 + 5000000000;",
		"let r = pr3(ident(2), 3) == 2.0;",
	})
}

// A literal takes the float type of a local on the other side of a
// comparison, and a generic call that only literals bind acts as a literal.
func TestSelfHostCheckLiteralReadUnderAnOperatorAgreesWithGo(t *testing.T) {
	before := "import \"std/process\";\n\nstruct Two[T] { a: T, b: T }\nfunction pr[T](a: T, b: T): T { a }\nfunction fl(a: f64): f64 { a }\nfunction wide(a: i64): i64 { a }\nfunction narrow(a: u8): u8 { a }\nfunction main(): i32 {\n  let c = process.arguments().len() > 5;\n  let k: i32 = 2;\n  let x = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let z: f64 = [2, 3][0] + 1;",
		"let z: f64 = -[2, 3][0];",
		"let z: f64 = [[2, 3][0] + 1][0];",
		"let z: f64 = [-[2, 3][0]][0];",
		"let z: f64 = -[-[2, 3][0]][0];",
		"let z: f64 = [-[-[2, 3][0]][0]][0];",
		"let z: f64 = [-[2, 3][0] + 1][0];",
		"let z: f64 = ([2, 3][0] + 1, 4).0;",
		"let z: f64 = (-[2, 3][0], 4).0;",
		"let z: f64 = [(-[2, 3][0], 4).0][0];",
		"let z: f64 = [[2, 3][0] * 2][0] + 1;",
		"let z: f64 = [-[2][0]][0];",
		"let z: f32 = [-[-[2, 3][0]][0]][0];",
		"let z: f64 = [-[-[2.5, 3][0]][0]][0];",
		"let z: f64 = [([-[2, 3][0]][0], 1).0 + 1][0];",
		"let z: f64 = (-(-[2, 3][0], 4).0, 1).0;",
		"let z: f64 = [if c { -[2, 3][0] } else { [4][0] + 1 }][0];",
		"let z: f64 = [if c { [2, 3][0] } else { 5 }][0];",
		"let z: f64 = [-[if c { 2 } else { 3 }][0]][0];",
		"let z: f64 = [-[-[2, 3][0]][0]][0] + [[2, 3][1] * 2][0];",
		"let a: f64[] = [[-[2, 3][0]][0], -[[4][0] + 1][0]];",
		"let z: f64 = Two { a: -[2, 3][0], b: 1 }.a;",
		"let z: f64 = Two { a: [-[2, 3][0]][0] + 1, b: 1 }.a;",
		"let z: i64 = [-[-[2, 3][0]][0]][0];",
		"let z: i64 = [[[2, 3][0] % 2][0]][0];",
		"let z: i64 = [-[-[2, 3][0]][0]][0] + wide(1);",
		"let z: i64 = [[k, 3][0] * 2][0] + 1;",
		"let z: u8 = -[2, 3][0];",
		"let z: u8 = [-[2, 3][0]][0];",
		"let z: u8 = -[-[2, 3][0]][0];",
		"let z: u8 = [-[-[2, 3][0]][0]][0];",
		"let z: u8 = [[2, 3][0] * 2][0] + 1;",
		"let z: u8 = [[2, 3][0] + 1][0];",
		"let z: u8 = [[200, 3][0] + 100][0];",
		"let z: i16 = [[2, 3][0] * 2][0] + 1;",
		"let z: u64 = [[2, 3][0] + 1][0];",
		"let z = [-[-[2, 3][0]][0]][0];",
		"let z = [[2, 3][0] * 2][0] + 1;",
		"let z = [-[-[2.5, 3][0]][0]][0];",
		"let m: u16 = 7; let z = m + [[2, 3][0] * 2][0];",
		"let z = fl([2, 3][0]);",
		"let z = fl(-[2, 3][0]);",
		"let z = fl([2, 3][0] + 1);",
		"let z = fl([-[2, 3][0]][0]);",
		"let z = fl([[2, 3][0] + 1][0]);",
		"let z = fl([-[-[2, 3][0]][0]][0]);",
		"let z = fl([[2, 3][0] * 2][0] + 1);",
		"let z = fl(-(2, 3).0);",
		"let z: f64 = fl(-[2, 3][0]) + 1;",
		"let z = wide(-[2, 3][0]);",
		"let z = wide([-[-[2, 3][0]][0]][0]);",
		"let z = narrow([2, 3][0] + 1);",
		"let z = narrow(-[2, 3][0]);",
		"let z = pr(-[2, 3][0], 2.5);",
		"let z = pr([-[2, 3][0]][0], 2.5);",
		"let z = pr([-[-[2, 3][0]][0]][0], 2.5);",
		"let z = pr(2.5, [2, 3][0] + 1);",
		"let z = pr(2.5, [[2, 3][0] * 2][0] + 1);",
		"let t = Two { a: -[2, 3][0], b: 2.5 };",
		"let t = Two { a: [-[2, 3][0]][0], b: 2.5 };",
		"let t = Two { a: [-[-[2, 3][0]][0]][0], b: 2.5 };",
		"let z: f64 = [2, 3][0] % 2;",
		"let z: f64 = -([2, 3][0] % 2);",
		"let z: f64 = ([2, 3][0] % 2, 1).0;",
		"let z: f64 = [2, 3][0] & 2;",
		"let z: f64 = [[[2, 3][0] % 2][0]][0];",
		"let z: f64 = [if c { [2, 3][0] % 2 } else { 5 }][0];",
		"let z: f64 = [-[k][0]][0];",
		"let z: f64 = [-[-[k, 3][0]][0]][0];",
		"let z: f64 = [-[x][0]][0];",
		"let z: f64 = [[2.5, 3][0] * 2][0] + 1;",
		"let z: f64 = [[2, 3][0] + 1.5][0];",
		"let z: u8 = [[300, 3][0]][0];",
		"let z = [-[-[2, 3][0]][0]][0] == 2.0;",
		"let z = [[2, 3][0] * 2][0] + 1 < 2.5;",
		"let z = [-[-[2, 3][0]][0]][0] + 2.5;",
		"let z = 2.5 * [[2, 3][0] * 2][0];",
	})
}

// An operator with a float read on one side and an integer literal on the
// other is E009 in an argument of a generic call also.
func TestSelfHostCheckFloatReadBesideAnIntegerLiteralAgreesWithGo(t *testing.T) {
	before := "function pr[T](a: T, b: T): T { a }\nfunction one[T](a: T): T { a }\nfunction fl(a: f64): f64 { a }\nfunction main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let z = pr(2.5, [2.5, 3][0] + 1);",
		"let z = pr(2.5, -[2.5, 3][0] + 1);",
		"let z = pr(2.5, [[2.5, 3][0]][0] + 1);",
		"let z = pr([2.5, 3][0] + 1, 2.5);",
		"let z = pr(2.5, [2.5, 3][0] + [2, 3][0]);",
		"let z = pr(2.5, [-[2.5, 3][0]][0] + 1);",
		"let z = one([2.5, 3][0] + 1);",
		"let z = one([2.5, 3][0] * 2.0);",
		"let z = one([2, 3][0] + 1);",
		"let z = pr(2.5, [2, 3][0] + 1);",
		"let z = one(if true { [2.5, 3][0] } else { 1 });",
		"let z = one(if true { 2.5 } else { 1 });",
		"let z = one(2.5 + 1);",
		"let z = pr(2.5, (2.5, 3).0 + 1);",
		"let z = pr(2.5, [2, 3][0] + 1.5);",
		"let z = one(1 + [2.5, 3][0] * 2);",
		"let z = one(-([2.5, 3][0] + 1));",
		"let z = one([[2.5, 3][0] + 1][0]);",
		"let x = 2.5; let z = one(x + 1);",
		"let x = 2.5; let z = pr(2.5, x + 1);",
		"let x = 2.5; let z = one([x, 3][0] + 1);",
		"let x = 1; let z = one([2.5, 3][0] + x);",
		"let z = one((if true { 2.5 } else { 1 }) + 1);",
		"let z = one((if true { 2 } else { 1 }) + 1.5);",
		"let z = one((if true { 2 } else { 1 }) + 1);",
		"let z = pr(1.5, (if true { 2 } else { 1 }) + 1);",
		"let z = one(fl(1.0) + 1);",
		"let z = one(one(2.5) + 1);",
		"let z = one(one(2) + 1.5);",
		"let z = pr(2.5, one(2) + 1);",
		"let z = one([2.5, 3][0] + 1.5);",
		"let z = one([2.5, 3][0] - [1.5, 2][1]);",
		"let z = one(([2.5, 3][0] + 1.5) * 2);",
		"let z = pr(1, [2, 3][0] + 1);",
		"let z: f32 = pr(2.5, [2.5, 3][0] + 1);",
		"let z = one(-[2.5, 3][0]) + 1;",
		"let z = [one([2.5, 3][0] + 1)];",
		"let z = pr(2.5f32, [2.5, 3][0] + 1);",
		"let z = pr(2.5, [2.5, 3][0] + 1f64);",
	})
}

func TestSelfHostCheckLiteralBesideALocalAgreesWithGo(t *testing.T) {
	before := "import \"core/cmp\";\n" +
		"@derive(cmp.Eq)\n" +
		"struct P[T] { v: T }\n" +
		"@derive(cmp.Eq)\n" +
		"struct Two[T] { a: T, b: T }\n" +
		"function idt[T](a: T): T { a }\n" +
		"function box[T](v: T): P[T] { P { v: v } }\n" +
		"function mk(): P[f64] { P { v: 2.5 } }\n" +
		"function main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = (2, 1); let b = (2.5, 1); let t = a == b;",
		"let a = (2, 1); let t = (2, 1) == a; let b: (i64, i32) = a;",
		"let a = (2, 1); let t = (2.5, 1) == a;",
		"let a = (2.5, 1); let b = a; let t = (2, 1) == b;",
		"let a = (2.5, 1); let t = (2, 1) == (a.0, 1); let b: (f32, i32) = a;",
		"let a = (2.5, 1); let t = (2, 1) == a;",
		"let a = (2.5, 1); let t = (2, 1) == a; let b: (f32, i32) = a;",
		"let a = (2.5, 1); let t = (2.5, 1) == a; let b: (f32, i32) = a;",
		"let a = (2.5, 1); let t = a == (2, 1);",
		"let a = 2.5; let t = (2, 1) == (a, 1);",
		"let a = 2.5; let t = (2, 1) == (a, 1); let b: f32 = a;",
		"let a = 2.5; let t = 2 == a;",
		"let a = 2.5; let t = 2 == a; let b: f32 = a;",
		"let a = 2.5; let t = 2.5 == a; let b: f32 = a;",
		"let a = 2.5; let t = Some(2) == Some(a);",
		"let a = 2.5; let t = Some(2) == Some(a); let b: f32 = a;",
		"let a = 2.5; let t = [2] == [a];",
		"let a = P { v: 2 }; let b = P { v: 2.5 }; let t = a == b;",
		"let a = P { v: 2 }; let t = P { v: 2.5 } == a;",
		"let a = P { v: 2.5 }; let b = a; let t = P { v: 2 } == b;",
		"let a = P { v: 2.5 }; let t = P { v: 2 } == a;",
		"let a = P { v: 2.5 }; let t = P { v: 2 } == a; let b: P[f32] = a;",
		"let a = Some(2); let t = Some(2.5) == a;",
		"let a = Some(2); let t = Some(5000000000) == a; let b: Option[i64] = a;",
		"let a = Some(2.5); let b = a; let t = Some(2) == b;",
		"let a = Some(2.5); let t = Some(2) == a;",
		"let a = Some(2.5); let t = Some(2) == a; let b: Option[f32] = a;",
		"let a = Some(2.5); let t = Some(2.5) == a; let b: Option[f32] = a;",
		"let a = Some(2.5); let t = Some(9007199254740993) == a;",
		"let a = Two { a: 1, b: 2.5 }; let t = Two { a: 1, b: 2 } == a;",
		"let a = [2.5]; let b = a; let t = [2] == b;",
		"let a = [2.5]; let t = [2.5] == a; let b: f32[] = a;",
		"let a = [2.5]; let t = [2] == a;",
		"let a = [2.5]; let t = [2] == a; let b: f32[] = a;",
		"let a: (f64, i32) = (2.5, 1); let t = (2, 1) == a;",
		"let a: Option[f64] = Some(2.5); let t = Some(2) == a;",
		"let a: P[f64] = P { v: 2.5 }; let t = P { v: 2 } == a;",
		"let d: P[f64] = P { v: 2.5 }; let t = (P { v: 2 }, 1) == (d, 1);",
		"let d: P[f64] = P { v: 2.5 }; let t = (box(2), 1) == (d, 1);",
		"let d: P[f64] = P { v: 2.5 }; let t = (idt(P { v: 2 }), 1) == (d, 1);",
		"let d: P[f64] = P { v: 2.5 }; let t = Some(idt(P { v: 2 })) == Some(d);",
		"let d: P[f64] = P { v: 2.5 }; let t = [idt(P { v: 2 })] == [d];",
		"let d: P[f64] = P { v: 2.5 }; let t = box(2) == d;",
		"let d: P[f64] = P { v: 2.5 }; let t = idt(P { v: 2 }) == d;",
		"let d: f64 = 2.5; let t = (idt(2), 1) == (d, 1);",
		"let d: f64 = 2.5; let t = Some(idt(2)) == Some(d);",
		"let d: f64 = 2.5; let t = [idt(2)] == [d];",
		"let d: f64 = 2.5; let t = idt(2) == d;",
		"let d: i64 = 2; let t = (idt(P { v: 2 }), 1) == (P { v: d }, 1);",
		"let d: i64 = 2; let t = idt(P { v: 2 }) == P { v: d };",
		"let t = (2, 1) == (2.5, 1);",
		"let t = (P { v: 2 }, 1) == (box(2.5), 1);",
		"let t = (if true { (2.5, 1) } else { (3.5, 1) }) == (2, 1);",
		"let t = 2 == idt(2.5);",
		"let t = P { v: 2 } == box(2.5);",
		"let t = P { v: 2 } == mk();",
		"let t = Some(2) == Some(2.5);",
		"let t = Some(2.5) == Some(2);",
		"let t = Some(300) == Some(idt(2));",
		"let t = [2] == [2.5];",
		"let t = box(2.5) == P { v: 2 };",
		"let t = idt(2.5) == 2;",
		"let t = idt(P { v: 2.5 }) == P { v: 2 };",
		"let u: u8 = 1; let t = (P { v: u }, 1) == (box(300), 1);",
		"let u: u8 = 1; let t = (P { v: u }, 1) == (idt(P { v: 300 }), 1);",
		"let u: u8 = 1; let t = (u, 1) == (idt(300), 1);",
		"let u: u8 = 1; let t = P { v: u } == box(300);",
		"let u: u8 = 1; let w: i64 = 2; let t = (Some((u, 1)), 1) == (Some((3, w)), 1);",
		"let u: u8 = 1; let w: i64 = 2; let t = (u, 1) == (3, w);",
		"let u: u8 = 1; let w: i64 = 2; let t = P { v: (u, 1) } == P { v: (3, w) };",
		"let u: u8 = 1; let w: i64 = 2; let t = Some((u, 1)) == Some((3, w));",
		"let u: u8 = 1; let w: i64 = 2; let t = Some(Some((u, 1))) == Some(Some((3, w)));",
		"let u: u8 = 1; let w: i64 = 2; let t = Some([(u, 1)]) == Some([(3, w)]);",
		"let u: u8 = 1; let w: i64 = 2; let t = [(u, 1)] == [(3, w)];",
		"let x = 2; let d = 2.5; let t = (x, 1) == (d, 1);",
		"let x = 2; let d = 2.5; let t = Some(x) == Some(d);",
		"let x = P { v: 2 }; let d = P { v: 2.5 }; let t = (x, 1) == (d, 1);",
		"let x = P { v: 2 }; let d: P[f64] = P { v: 2.5 }; let t = idt(x) == d;",
		"let x = P { v: 2 }; let d: P[f64] = P { v: 2.5 }; let t = x == d;",
		"let x: Option[P[f64]] = Some(box(2.5)); let t = x == Some(P { v: 2 });",
		"let x: P[i32] = P { v: 2 }; let d: P[f64] = P { v: 2.5 }; let t = (idt(x), 1) == (d, 1);",
		"let x: P[i32] = P { v: 2 }; let d: P[f64] = P { v: 2.5 }; let t = d == idt(x);",
		"let x: P[i32] = P { v: 2 }; let d: P[f64] = P { v: 2.5 }; let t = idt(x) == d;",
		"let x: i32 = 2; let d: P[f64] = P { v: 2.5 }; let t = box(x) == d;",
		"let x: i32 = 2; let d: P[i64] = P { v: 2 }; let t = P { v: x } == d;",
		"let x: u8 = 2; let d: (i64, i32) = (2, 1); let t = (x, 1) == d;",
		"let x: u8 = 2; let d: i64 = 2; let t = (x, 1) == (d, 1);",
		"let x: u8 = 2; let d: i64 = 2; let t = Some(x) == Some(d);",
		"let x: u8 = 2; let d: i64 = 2; let t = [x] == [d];",
	})
}
