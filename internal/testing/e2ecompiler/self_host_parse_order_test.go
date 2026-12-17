package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfHostFirstParseErrorInSourceOrder(t *testing.T) {
	h := selfHostCLIForHost(t)
	progs := []string{
		"function use(): i32 { return 1; }",
		"function (): i32 { return 1; }",
		"struct match { x: i32 }",
		"struct 123 { x: i32 }",
		"enum match { A, B }",
		"trait use { function (self: Self) conv(): i32; }",
		"trait 123 { }",
		"type match = i32;",
		"const use: i32 = 1;",
		"function f(x): i32 { return 0; }",
		"function f(x",
		"function f(x, y: i32): i32 { return 0; }",
		"function main(): i32 { let (1, b) = (1, 2); return b; }",
		"function main(): i32 { let ((1, b), c) = ((1, 2), 3); return c; }",
		"function f((1, b): (i32, i32)): i32 { return b; }",
		"enum O { A(i32), B }\nfunction f(A(v): O): i32 { return v; }",
		"enum O { A(i32), B }\nfunction f(O.A(v): O): i32 { return v; }",
		"function f(: i32 {\n  return 1;\n}\n",
		"function (x: i32) use(): i32 { return 0; }",
		"trait Conv { function conv(self): i32; }",
		"trait Conv { function conv(self): i32 { return 0; } }",
		"@import(\"demo:pkg\", \"funcs\") function f(x): i32;",
		"trait Conv { function use(): i32; }",
		"function outer(): i32 { function use(): i32 { return 0; } return 0; }",
		"function outer(): i32 { function f(x): i32 { return 0; } return 0; }",
		"function use(): i32 { return 1; }\nfunction main(): i32 { return @; }",
		"function f(x): i32 { return 0; }\nfunction main(): i32 { return @; }",
		"function main(): i32 { return @; }\nfunction use(): i32 { return 1; }",
		"function main(): i32 { return @; }\nfunction f(x): i32 { return 0; }",
		"function main(): i32 { return 0; }\nfunction f(): i32 { return @; }\nfunction type(): i32 { return 1; }",
		"@struct\nstruct S { a: i32 }",
		"function main(): i32 { let s = \"abc;\n  return 0;\n}\nfunction use(): i32 { return 1; }",
	}
	dir := t.TempDir()
	for i, prog := range progs {
		src := filepath.Join(dir, fmt.Sprintf("multi%d.fern", i))
		if err := os.WriteFile(src, []byte(prog+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		nout, nerr := exec.Command(h.native, "-check", src).CombinedOutput()
		want := firstP001.FindStringSubmatch(string(nout))
		if nerr == nil || want == nil {
			t.Errorf("native on %q: want a P001, got (%v)\n%s", prog, nerr, nout)
			continue
		}
		for _, args := range [][]string{{"-check", src, h.stdlib}, {"-fmt", src}} {
			sout, serr := exec.Command(h.cli, args...).CombinedOutput()
			got := firstP001.FindStringSubmatch(string(sout))
			if serr == nil || got == nil || got[1] != want[1] || got[2] != want[2] {
				t.Errorf("self-host %s on %q: want %s %q first (native), got (%v)\n%s", args[0], prog, want[1], want[2], serr, sout)
			}
		}
		frames, _ := runLSP(t, exec.Command(h.cli, "-lsp", h.stdlib), session(lspOpen(fileURI(src), prog+"\n")))
		var first *lspDiag
		for _, p := range publishes(t, frames) {
			if p.URI == fileURI(src) && len(p.Diagnostics) > 0 {
				first = &p.Diagnostics[0]
			}
		}
		if first == nil {
			t.Errorf("language server on %q: no diagnostics published", prog)
			continue
		}
		pos := fmt.Sprintf("%d:%d", first.Range.Start.Line+1, first.Range.Start.Character+1)
		if first.Code != "P001" || pos != want[1] || first.Message != want[2] {
			t.Errorf("language server on %q: want %s %q first (native), got %s %s %q", prog, want[1], want[2], pos, first.Code, first.Message)
		}
	}

	src := filepath.Join(dir, "sentinel.fern")
	if err := os.WriteFile(src, []byte("@foo\nfunction main(): i32 { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ := exec.Command(h.cli, "-check", src, h.stdlib).CombinedOutput()
	if n := strings.Count(string(out), "error["); n != 1 {
		t.Errorf("-check on a top-level sentinel raised %d diagnostics, want 1:\n%s", n, out)
	}
}

func TestSelfHostMalformedDeclarationsAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 { return @; }\nfunction use(): i32 { return 1; }\n",
		"function main(): i32 { return @; }\nfunction f(x): i32 { return 0; }\n",
		"function f(x): i32 { return 0; }\nfunction use(): i32 { return 1; }\n",
		"function main(): i32 { return @; }\ntrait Conv { function conv(self): i32 { return 0; } }\nstruct A { }\nimpl Conv for A { }\n",
	}
	checkFindingsAgree(t, h, programs, 2)
}

// The parse errors of a malformed item of a trait or impl body, and of a
// function body that does not suit its attributes, agree with the oracle.
// Under -fmt, a fault in an impl method is an error, not a dropped expression.
func TestSelfHostItemFaultsAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	const traitT = "struct A { }\ntrait T { function f(self: Self): i32; }\n"
	const main = "function main(): i32 { return 0; }\n"
	programs := []string{
		"trait T { function f(self: Self): i32; 42 }\n" + main,
		traitT + "impl T for A { 42 function f(self: A): i32 { return 1; } }\n" + main,
		traitT + "impl T for A { function f(self: A): i32 { return 1; } 42 function g(self: A): i32 { return @; } }\n",
		traitT + "impl T for A { pub function f(self: A): i32 { return 1; } }\n" + main,
		traitT + "impl T for A { @inline const N: i32 = 1; function f(self: A): i32 { return 1; } }\n" + main,
		"trait T { function f(self: Self): i32 }\n" + main + "function g(): i32 { return @; }\n",
		"trait T { function f(self: Self): i32 return 1; function g(self: Self): i32; }\n" + main,
		"trait T {\n  function f(self): i32\n}\n" + main,
		traitT + "impl T for A { function f(self: A): i32 return 1; }\n" + main,
		traitT + "impl T for A { function f(self): i32 return 1; }\n" + main,
		traitT + "impl T for A\nfunction f(self: A): i32 { return 1; }\n" + main,
		traitT + "impl T for A { function f(self: A): i32 { return @; } }\n" + main,
		"trait T { function f(self: Self, x: i32 = @): i32 { return x; } }\n" + main,
		"struct A { }\nstruct B { }\ntrait T { function f(self: Self): i32 { return @; } }\nimpl T for A { }\nimpl T for B { }\n" + main,
		"trait T { const N: i32 = @; }\nstruct A { }\nstruct B { }\nimpl T for A { }\nimpl T for B { }\n" + main,
		"trait T { type match; function f(self: Self): i32; }\n" + main,
		traitT + "impl T for A { type = i32; function f(self: A): i32 { return 1; } }\n" + main,
		traitT + "impl T for A { function f(self: A): i32; }\n" + main,
		"struct S { a: i32 }\nimpl S {\n  function get(self): i32 return self.a;\n}\n" + main,
		"function f(): void;\nfunction main(): i32 { f(); return 0; }\n",
		"function main(): i32 { function g(): i32; return 0; }\n",
		"@import(\"env\", \"f\")\nfunction f(): i32 { return 1; }\n" + main,
		"@export(\"env\", \"f\")\nfunction f(): i32;\n" + main,
		"@import(\"env\", \"f\")\nfunction f(x): i32;\n" + main,
		"@import(\"env\", \"f\")\nfunction f(x): i32 { return 1; }\n" + main,
		"@import(\"env\", \"f\")\nfunction f(): i32 { return @; }\n" + main,
		"function f(x): i32\n" + main,
		"function f(x: i32, y): i32 return 1;\n" + main,
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A missing closer in a declaration, a type or a pattern is a fault where it is
// missing, and the parse goes on as the oracle's does. The last three shapes
// were accepted with no error.
func TestSelfHostMissingCloserAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"struct S { a: i32\nfunction main(): i32 { return 0; }\n}\n",
		"enum E { A, B\nfunction main(): i32 { return 0; }\n}\n",
		"enum E { A(i32, B }\nfunction main(): i32 { return 0; })\n",
		"struct S { a: i32\nfunction main(): i32 { return 0; }\n",
		"enum E { A, B\nfunction main(): i32 { return 0; }\n",
		"enum E { A(i32, B }\nfunction main(): i32 { return 0; }\n",
		"enum E { A { x i32 } }\nfunction main(): i32 { return 0; }\n",
		"enum E { A { } }\nfunction main(): i32 { return 0; }\n",
		"enum E { 1 }\nfunction main(): i32 { return 0; }\n",
		"enum E { A B }\nfunction main(): i32 { return 0; }\n",
		"struct S { a i32 }\nfunction main(): i32 { return 0; }\n",
		"enum E { A(i32 B) }\nfunction main(): i32 { return 0; }\n",
		"struct S { a: i32 b: i32 }\nfunction main(): i32 { return 0; }\n",
		"enum E { A { x: i32 y: i32 } }\nfunction main(): i32 { return 0; }\n",
		"enum E { A { 1 } }\nfunction main(): i32 { return 0; }\n",
		"function f(a: i32[): i32 { return 0; }]\nfunction main(): i32 { return 0; }\n",
		"function f(a: i32[): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"function f(a: Option[i32): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"function main(): i32 { match ((1, 2)) { (a, b => a, }; return 0; }\n",
		"struct P { x: i32 }\nfunction main(): i32 { match (P { x: 1 }) { P { x => x, }; return 0; }\n",
		"struct P { x: i32 }\nfunction main(): i32 { match (P { x: 1 }) { P { x => x, }; return 0; } }\n",
		"function main(): i32 { match ((1, 2)) { (a, b => a, }; return 0; })\n",
		"struct P { x: i32 }\nfunction main(): i32 { let P { x = P { x: 1 }; return x; }\n",
		"function main(): i32 { let (a, b = (1, 2); return a; }\n",
		"function main(): i32 { let (a b) = (1, 2); return a; }\n",
		"struct P { x: i32, y: i32 }\nfunction main(): i32 { match (P { x: 1, y: 2 }) { P { x y } => { return x; }, }; return 0; }\n",
		"function main(): i32 { for (a b) in [(1, 2)] { return a; } return 0; }\n",
		"function main(): i32 { let m = Map { \"a\": 1; return 0; }\n",
		"function main(): i32 { let m = Map { \"a\": 1, \"b\" 2 }; return 0; }\n",
		"function main(): i32 { let o = Some(1); match (o) { Some(a => { return a; }, None => {} }; return 0; }\n",
		"function main(): i32 { let o = Some(1); return match (o) { Some(a => a, None => 0 }; }\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A fault in a statement is the one fault of that statement in both
// parsers. A value block ends at its first fault, and the statement around
// it moves past the block. A statement block recovers at each statement.
func TestSelfHostStatementFaultAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 { let x = (1 + 2; return f(x)); }\n",
		"function main(): i32 { let m = { \"a\": 1, \"b\": 2; return 0; }\n",
		"function main(): i32 { let m = { \"a\": 1, \"b\": 2; return 0; } }\n",
		"function main(): i32 { let m = { \"a\": 1 \"b\": 2 }; return 0; }\n",
		"struct P { x: i32, y: i32 }\nfunction main(): i32 { let P { x y } = P { x: 1, y: 2 }; return x; }\n",
		"function main(): i32 { match ((1, 2)) { (a b) => { return a; }, }; return 0; }\n",
		"enum E { A(i32, i32) }\nfunction main(): i32 { match (E.A(1, 2)) { E.A(a b) => { return a; }, }; return 0; }\n",
		"function main(): i32 { let m = { 5 6; 7 8; }; return 0; }\n",
		"function main(): i32 { if (true) { 5 6; 7 8; } return 0; }\n",
		"function main(): i32 { let m = { 5 6; 7 8; } } return 0; }\n",
		"function main(): i32 { let m = { 5 6; 7 } 9; return 0; }\n",
		"function main(): i32 { let m = { 5 6; 7 } return 0; }\n",
		"function main(): i32 { let m = { \"a\": 1, \"b\": 2 }; return 0; }\n",
		"function g(o: Option[i32]): i32 {\n  return match (o) { Some(1 | 2) => 10, _ => 0 };\n}\n\nfunction main(): i32 {\n  return g(Some(1));\n}\n",
		"function f(t: (i32, i32)): i32 {\n  return match (t) { (_, 1 | 2) => 10, (_, 3) => 30, _ => 0 };\n}\n\nfunction main(): i32 {\n  return f((0, 1));\n}\n",
		"function pick(o: Option[i32]): i32 {\n  let w = 5;\n  return match (o) {\n    Some(x) => x,\n    w @ _ => w + 1000,\n  };\n}\n\nfunction main(): i32 {\n  return pick(None);\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A parse error comes before the E087 of a module member that does not exist.
func TestSelfHostParseErrorBeforeVisibility(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"import \"std/hex\";\nfunction main(): i32 { let y = hex.nope(1); let x = (1)); return x; }\n",
		"import \"std/hex\";\nfunction main(): i32 { if (hex.encodex(\"a\".as_bytes())) != \"x\") { return 1; } return 0; }\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// Two type names with no comma between them are a fault at the missing comma,
// and only another cast can follow a cast.
func TestSelfHostTypeListAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function f(t: (i32 i32)): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"function main(): i32 { let m: Map[i32 i32] = map_new(8); return 0; }\n",
		"function f(o: Result[i32 i32]): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"function f[T U](x: T): T { return x; }\nfunction main(): i32 { return f(1); }\n",
		"function main(): i32 { let t: (i32, i32 i32) = (1, 2, 3); return 0; }\n",
		"function main(): i32 { let t: (i32, (i32 i32)) = (1, (2, 3)); return 0; }\n",
		"function main(): i32 { let m: Map[(i32 i32), i32] = map_new(8); return 0; }\n",
		"function f(g: (i32 i32) => i32): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"struct R[T] { v: T }\nfunction f(b: R[Option[i32] i32]): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"function f(t: ((i32, i32) i32)): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"function f(t: (Map[i32, i32] i32)): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"function main(): i32 { let a = 99 as i64.rotate_left(0); return 0; }\n",
		"function main(): i32 { let s = 99 as i64.to_string(); return 0; }\n",
		"function main(): i32 { let t: (i32, i32]) = (1, 2); return 0; }\n",
		"function main(): i32 { let t: ((i32]), i32) = ((1), 2); return 0; }\n",
		"function main(): i32 { let t: (Map[i32, i32), i32) = (map_new(8), 1); return 0; }\n",
		"function main(): i32 { let t: (i32[], i32[)) = ([1], [2]); return 0; }\n",
		"function f(v: (Vec[4, i32], i32)): i32 { return 0 }\nfunction main(): i32 { return 0; }\n",
		"function main(): i32 {\n  let x: i32[ = [1];\n  return 0;\n}\n",
		"struct I { v: i32 }\nfunction main(): i32 {\n  let xs: I[]  [I { v: 1 }];\n  return 0;\n}\n",
		"function main(): i32 {\n  let x = 3;\n  let a = x as i32[0];\n  return 0;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// An assert and a todo statement need their ")" and their ";".
func TestSelfHostAssertTodoAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	var programs []string
	for _, stmt := range []string{
		"assert(1 == 1)", "assert(1 == 1;", "assert(1 == 1, \"m\")", "assert(1 == 1, \"m\";",
		"assert(1 == 1, \"m\", 3);", "assert(1 == 1) + 1;", "assert(1 == 1).x;",
		"todo(\"x\")", "todo()", "todo(\"x\";", "todo(\"x\") + 1;", "todo", "assert();",
	} {
		programs = append(programs, "function main(): i32 {\n  "+stmt+"\n  return 0;\n}\n")
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A token that cannot start a statement is a fault, and the statement ends
// there. One fault gives one finding.
func TestSelfHostStatementStartAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 {\n  let a = 1;\n  else { a = 2; }\n  return a;\n}\n",
		"function main(): i32 {\n  let a = 1;\n  as { a = 2; }\n  return a;\n}\n",
		"function main(): i32 {\n  let a = 1;\n  dyn { a = 2; }\n  return a;\n}\n",
		"function main(): i32 {\n  let a = 1;\n  when { a = 2; }\n  return a;\n}\n",
		"function main(): i32 {\n  let a = 1;\n  use { a = 2; }\n  return a;\n}\n",
		"function main(): i32 {\n  let a = 1;\n  else a = 2;\n  return a;\n}\n",
		"function main(): i32 {\n  let a = 1;\n  a = else;\n  return a;\n}\n",
		"function main(): i32 {\n  let a = 1;\n  a = 1 + else;\n  return a;\n}\n",
		"function main(): i32 {\n  let a = 1;\n  impl { a = 2; }\n  return a;\n}\n",
		"function main(): i32 {\n  let a = 1;\n  pub { a = 2; }\n  return a;\n}\n",
		"function main(): i32 {\n  let a = 1;\n     else {\n    a = 2;\n  }\n  return a;\n}\n",
		"function main(): i32 {\n  else {\n    return 2;\n  }\n  return 0;\n}\n",
		"function main(): i32 {\n  let a = 1;\n  else;\n  return a;\n}\n",
		"function main(): i32 {\n  let c = 1;\n  print((c = 2).to_string());\n  return 0;\n}\n",
		"function main(): i32 {\n  let a = 1;\n  ,\n  return a;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A function needs "(" after its name.
func TestSelfHostFunctionHeadAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main): i32 {\n  return 0;\n}\n",
		"function suspend[T]own b: i32): i32 {\n  return 0;\n}\nfunction main(): i32 { return 0; }\n",
		"function count m: i32): i32 {\n  return 0;\n}\nfunction main(): i32 { return 0; }\n",
		"trait T { function f self): i32; }\nfunction main(): i32 { return 0; }\n",
		"struct S { v: i32 }\nimpl S { function f self): i32 { return 0; } }\nfunction main(): i32 { return 0; }\n",
		"function f[T(a: T): i32 { return 0; }]\nfunction main(): i32 { return 0; }\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// The type parameters of a struct or an enum are names that commas separate.
func TestSelfHostDeclTypeParamsAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"struct Box[T U] { v: T }\nfunction main(): i32 { return 0; }\n",
		"struct Box[T; U] { v: T }\nfunction main(): i32 { return 0; }\n",
		"struct Box[T,, U] { v: T }\nfunction main(): i32 { return 0; }\n",
		"enum E[T U] { A(T) }\nfunction main(): i32 { return 0; }\n",
		"struct Box[T = U] { v: T }\nfunction main(): i32 { return 0; }\n",
		"struct Box[T] { v: T }\nstruct Q[(T)] { v: i32 }\nfunction main(): i32 { return 0; }\n",
		"struct Box[T: Show { v: T }\nfunction main(): i32 { return 0; }\n",
		"struct Box[, T] { v: T }\nfunction main(): i32 { return 0; }\n",
		"enum E[T { A(T) }\nfunction main(): i32 { return 0; }\n",
		"struct Box[T { v: T }\nfunction main(): i32 { return 0; }\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A variant payload pattern binds names. A keyword type is not a name.
func TestSelfHostPayloadPatternAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function f(o: Option[i32]): i32 {\n  return match (o) { Some(i32) => 1, _ => 0 };\n}\nfunction main(): i32 { return f(None); }\n",
		"function main(): i32 {\n  let Some(i32) = Some(1) else { return 0; };\n  return 1;\n}\n",
		"function main(): i32 {\n  let q (i32, i32) = (1, 2);\n  return 0;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

func TestSelfHostTupleElementAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 {\n  let (i32, b) = (1, 2);\n  return b;\n}\n",
		"function main(): i32 {\n  let (a, +) = (1, 2);\n  return a;\n}\n",
		"function main(): i32 {\n  let (a, (b, +)) = (1, (2, 3));\n  return a;\n}\n",
		"function main(): i32 {\n  let (a, i32) = (1, 2) else { return 0; };\n  return a;\n}\n",
		"function f(t: (i32, i32)): i32 {\n  return match (t) { (i32, b) => b, _ => 0 };\n}\nfunction main(): i32 { return f((1, 2)); }\n",
		"function main(): i32 {\n  let t = (1, 2);\n  if let (i32, b) = t { return b; }\n  return 0;\n}\n",
		"function main(): i32 {\n  let t = (1, 2);\n  return match (t) { (a, (i32)) => a, _ => 0 };\n}\n",
		"function f((i32, b): (i32, i32)): i32 { return b; }\nfunction main(): i32 { return f((1, 2)); }\n",
		"function main(): i32 {\n  let (1, b) = (1, 2);\n  return b;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

func TestSelfHostLetPatternStartAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 {\n  let i32 = 3;\n  return 0;\n}\n",
		"function main(): i32 {\n  let = 3;\n  return 0;\n}\n",
		"function main(): i32 {\n  let + = 3;\n  return 0;\n}\n",
		"function main(): i32 {\n  let match = 3;\n  return 0;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

func TestSelfHostLambdaArrowAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 {\n  let lam = (x: i32): i32 > { return x; };\n  return 0;\n}\n",
		"function main(): i32 {\n  let lam = (x: i32): i32 { return x; };\n  return lam(1);\n}\n",
		"function main(): i32 {\n  let lam = (): i32 7;\n  return lam();\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// checkFindingsAgree compares every parse error of the self-host, under -check
// and -fmt, with those of the oracle, which must report at least `least`.
func checkFindingsAgree(t *testing.T, h ssaBackendHost, programs []string, least int) {
	t.Helper()
	findings := func(out []byte) []string {
		var result []string
		for _, m := range nativeDiagPos.FindAllStringSubmatch(string(out), -1) {
			result = append(result, m[1]+":"+m[2]+" "+m[3]+" "+m[4])
		}
		return result
	}
	for i, source := range programs {
		src := writeTemp(t, t.TempDir(), fmt.Sprintf("all%d.fern", i), []byte(source))
		native, err := exec.Command(h.native, "-check", src).CombinedOutput()
		want := findings(native)
		if err == nil || len(want) < least {
			t.Fatalf("oracle must report at least %d parse errors:\n%s", least, native)
		}
		for _, args := range [][]string{{"-check", src, h.stdlib}, {"-fmt", src}} {
			out, err := exec.Command(h.cli, args...).CombinedOutput()
			got := findings(out)
			if err == nil || strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("%s: want %q, got %q:\n%s", args[0], want, got, out)
			}
		}
	}
}
