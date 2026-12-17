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

// A type argument list or a parenthesized type with a fault.
func TestSelfHostTypeArgumentFaultAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 {\n  let m: Map[i32, i32 = Map { 10: 1 };\n  return 0;\n}\n",
		"function main(): i32 {\n  let r: Option[ = None;\n  return 0;\n}\n",
		"function main(): i32 {\n  let t: (i32, (i32, i32) = (1, (2, 3));\n  return 0;\n}\n",
		"function done(): Result[() string] {\n  return Ok(());\n}\nfunction main(): i32 {\n  return 0;\n}\n",
		"function call(mk: (i32) => ((i32) > i32)): i32 {\n  return 0;\n}\nfunction main(): i32 {\n  return 0;\n}\n",
		"function none[T](xs: T[, pred: (T) => boolean): boolean {\n  return true;\n}\nfunction main(): i32 {\n  return 0;\n}\n",
		"function sum(key: (i32 => i32): i32 {\n  return 0;\n}\nfunction main(): i32 {\n  return 0;\n}\n",
		"enum Step { Done(i32), Wait(i32, once (i32 => Step) }\nfunction main(): i32 {\n  return 0;\n}\n",
		"function of2[T](xs: T[): T {\n  return xs[0];\n}\nfunction main(): i32 {\n  return 0;\n}\n",
		"function none(): Option[ {\n  return None;\n}\nfunction main(): i32 {\n  return 0;\n}\n",
		"enum Step { Done(i32), Wait(i32, once (i32) > Step) }\nfunction main(): i32 {\n  return 0;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// Written type arguments of a call, and the spelling of a token in a message.
func TestSelfHostTokenSpellingAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"struct B { n: i32 }\nfunction (b: B) pair[T, U](x: T): T {\n  return x;\n}\nfunction main(): i32 {\n  let b = B { n: 1 };\n  return b.pair[i32, string i32](1);\n}\n",
		"function identity[T](x: T): T {\n  return x;\n}\nfunction main(): i32 {\n  let c: char = identity[char]'é');\n  return 0;\n}\n",
		"function main(): i32 {\n  let n = 2 1_000;\n  return 0;\n}\n",
		"function main(): i32 {\n  let s = 2 \"a\\tb\\\"c\\u{1}\";\n  return 0;\n}\n",
		"function main(): i32 {\n  let b = 2 b'x';\n  return 0;\n}\n",
		"function main(): i32 {\n  let b = 2 '\\n';\n  return 0;\n}\n",
		"function main(): i32 {\n  let n = 2 7u8;\n  return 0;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A branch of an if expression with no "{".
func TestSelfHostBranchBodyOpenAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 {\n  let c = true;\n  let r = if (c) 2.5 } else { 3.0 };\n  return 0;\n}\n",
		"function main(): i32 {\n  let i: i32 = (if (false) { 5 } else 6 });\n  return i;\n}\n",
		"function main(): i32 {\n  let n: i32 = (if false) { 1 } else { 2 });\n  return n;\n}\n",
		"function main(): i32 {\n  let o: Option[i32] = None;\n  let u = if let None = o t } else { 2 };\n  return 0;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A parameter list of a function or a lambda with a fault.
func TestSelfHostParamListAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function apply(f (i32) => i32, x: i32): i32 {\n  return x;\n}\nfunction main(): i32 {\n  return 0;\n}\n",
		"struct Hold { xs: i32[] }\nfunction main(): i32 {\n  let wrap = (xs: i32]) => Hold { xs: xs };\n  return 0;\n}\n",
		"function main(): i32 {\n  let f = ((x, y): (i32 i32)): i32 => { return x * y; };\n  return 0;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A fault stops its statement, so the rest of the statement gives no second fault.
func TestSelfHostFaultStopsTheStatementAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): void {\n  let xs = [1, 2];\n  match (xs[1] {\n    _ => {}\n  }\n  match (xs[0]) {\n    _ => {}\n  }\n}\n",
		"struct P { tap: i32 }\nfunction main(): void {\n  let x = P { tap: 1 };\n  match (x.tap {\n    1 => {},\n    _ => {}\n  }\n}\n",
		"function main(): void {\n  let n = 1;\n  let h = ( => [n, 3];\n}\n",
		"function main(): void {\n  let h = (] .x;\n}\n",
		"function main(): void {\n  let h = ( => 1);\n}\n",
		"function mks(x: i32): i32[] {\n  return [x];\n}\nfunction main(): void {\n  for sd in mks( 1 { }\n}\n",
		"function mks(): i32[] {\n  return [1];\n}\nfunction pick(): i32 {\n  for sd in mks( {\n    if (sd == 1) { return sd; }\n  }\n  return 0;\n}\n",
		"trait Make { function make(n: i32): Self; }\nstruct A { n: i32 }\nimpl Make for A {\n  function make: i32): Self {\n    return A { n: 1 };\n  }\n}\nfunction main(): void {}\n",
		"function main(): i32 {\n  let x = Some(1);\n  let y = Some(2);\n  let (Some(a), Some(b)) = (x y) else {\n    return 1;\n  };\n  return a + b;\n}\n",
		"function main(): i32 {\n  let n = Some(5);\n  match n) {\n    Some(v) => { return v; },\n    None => { return 1; }\n  }\n}\n",
		"function main(): i32 {\n  let f = (x: i32): i32 => { return x; ; return 0; } }\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A token that cannot start a pattern.
func TestSelfHostPatternStartAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"enum T2 { Pr((i32, i32)), No }\nfunction g(t: T2): i32 {\n  match (t) {\n    Pr((a, b)) => { return a + b; },\n    _ => { return 9; },\n\n  return 0 - 2;\n}\n",
		"function main(): void {\n  let t = 1;\n  if let return = t { }\n}\n",
		"function main(): void {\n  let t = 1;\n  if let + = t { }\n}\n",
		"enum E { A, B }\nfunction main(): void {\n  let t = E.A;\n  match (t) { A | + => {}, _ => {} }\n}\n",
		"function main(): void {\n  let t = 1;\n  match (t) { i32 => {}, _ => {} }\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A tuple pattern with fewer than 2 elements.
func TestSelfHostTuplePatternCountAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): void {\n  let t = (1, 2);\n  match (t) { (x) => {}, _ => {} }\n}\n",
		"function main(): void {\n  let t = (1, 2);\n  match (t) { () => {}, _ => {} }\n}\n",
		"enum R { Full((i32, i32)), Empty }\nfunction main(): void {\n  let r = R.Empty;\n  match (r) { Full(((x), 1)) => {}, _ => {} }\n}\n",
		"function main(): void {\n  let t = (1, 2);\n  let (x) = t;\n}\n",
		"function main(): void {\n  let t = (1, 2);\n  let v = match (t) { (x) => 1, _ => 2 };\n}\n",
		"function main(): void {\n  let t = (1, 2);\n  for (x) in [t] { }\n}\n",
		"function main(): void {\n  let t = (1, 2);\n  for (x, 1) in [t] { }\n}\n",
		"function main(): void {\n  let t = (1, 2);\n  for p @ (x) in [t] { }\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A const declaration with a fault.
func TestSelfHostConstDeclAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"const YES boolean = true;\nfunction main(): i32 {\n  return 0;\n}\n",
		"const OTHER: i32 = 1 ! 2;\nfunction main(): i32 {\n  return 0;\n}\n",
		"const A: i32 = 1 2;\nconst B: i32 = 3;\nfunction main(): i32 {\n  return B;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A fault in a match arm ends the match, as in Go, and the faults of the arms
// before it stay.
func TestSelfHostMatchArmStopAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"enum E { A, B }\nfunction main(): i32 {\n  let s = E.A;\n  match (s) {\n    A => { return 2; },\n    B > { return 1; }\n  }\n  return 0;\n}\n",
		"enum E { A, B }\nfunction f(s: E): i32 {\n  return match (s) {\n    A => 1,\n    B > 2,\n  };\n}\nfunction main(): i32 {\n  return f(E.A);\n}\n",
		"enum E { A, B }\nfunction f(s: E): i32 {\n  match (s) {\n    A => ,\n    B => { return 2; }\n  }\n  return 0;\n}\nfunction main(): i32 {\n  return f(E.A);\n}\n",
		"enum E { A, B }\nfunction f(s: E): i32 {\n  match (s) { A =>  return 1; }, B => { return 2; } }\n  return 0;\n}\nfunction main(): i32 {\n  return f(E.A);\n}\n",
		"enum E { A, B }\nfunction main(): i32 {\n  let e = E.A;\n  match (e) {\n    A => {\n      let x = ,;\n    },\n    + => { }\n  }\n  return 0;\n}\n",
		"enum E { A, B }\nfunction main(): i32 {\n  let e = E.A;\n  let r = match (e) {\n    A => { let x = ,; 1 },\n    + => 2\n  };\n  return r;\n}\n",
		"function main(): i32 {\n  let s = 1;\n  match (s) {\n    1 => { return 2; },\n    _ > { return 1; }\n  }\n}\n",
		"function f(k: string): i32 {\n  return match (k) {\n    \"a\" > 1,\n    _ => 2\n  };\n}\nfunction main(): i32 {\n  return f(\"a\");\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A value block ends at its first fault, and so do the if, match or let that
// hold it.
func TestSelfHostValueBlockStopAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 {\n  let c = true;\n  let r = if (c) { let x = ,; 1 } else { let y = ,; 2 };\n  return r;\n}\n",
		"function main(): i32 {\n  let c = true;\n  let r = if (c) { 1 } else { let y = ,; 2 };\n  let q = ,;\n  return r;\n}\n",
		"function main(): i32 {\n  let seen = 0;\n  let yielded: i32 = {\n    let items: i32[] = [2];\n    defer seen = items[0;\n    items = [9];\n    1\n  };\n  return seen + yielded;\n}\n",
		"function main(): i32 {\n  let n = 1;\n  let c = if (n == 0) { 25  else if (n == 1) { 5 } else { 75 };\n  return c;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A pattern let or an if let with no "=" or no "else" stops at that fault.
func TestSelfHostLetPatternStopAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"enum E { A, B }\nfunction f(c: E): i32 {\n  if let E.A) = c { return 1; }\n  return 0;\n}\nfunction main(): i32 {\n  return f(E.A);\n}\n",
		"function main(): i32 {\n  let g  (): i32 => 1;\n  return 0;\n}\n",
		"function main(): i32 {\n  let m = 1;\n  let t  (m, 3);\n  let u = 2;\n  return u;\n}\n",
		"function main(): i32 {\n  let o: Option[i32] = Some(1);\n  let Some(v) = o, 2) else {\n    return 1;\n  };\n  return v;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A fault in a call argument or an array element ends the call or the array.
func TestSelfHostArgumentStopAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 {\n  print(format.format(\"{} + {}\", [40).to_string(), (2).to_string()]));\n  return 0;\n}\nimport \"std/format\";\n",
		"struct S { r: i32, n: i32 }\nfunction f(s: S): i32 {\n  return s.r;\n}\nfunction main(): i32 {\n  let s = f(S { r: 1), n: 0 });\n  return s;\n}\n",
		"function run(b: boolean): Result[i32, string] {\n  return Ok(1);\n}\nfunction main(): i32 {\n  print(match (runtrue)) { Ok(v) => v.to_string(), Err(e) => e });\n  return 0;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A body with no "{" stops its statement, and a nested function syncs to the
// end of its statement, not to the next top-level declaration.
func TestSelfHostMissingBodyOpenAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function each(n: i32, f: (i32) => i32): i32 { return f(n); }\nfunction outer(): i32 {\n    let seen: i32 = 0;\n    function visit(x: i32): i32\n        seen = seen * 10 + x;\n        return seen;\n    }\n    each(3, visit);\n    return seen;\n}\nfunction main(): void { }\n",
		"enum E { Aa(i32), Bb(i32), Cc }\nfunction f(e: E): i32 {\n    let Aa(x) | Bb(x) = e else return 15; };\n    return x;\n}\nfunction main(): void { }\n",
		"function f(d: boolean): i32 {\n  let n: i32[] = if (d) { [3] } else [1] };\n  return n[0];\n}\nfunction main(): void { }\n",
		"function main(): void {\n  function inner(x: i32): ) { return x; }\n  let y = 1;\n  let z = ;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A fault in a receiver clause or in the type of an impl stops the
// declaration with no second fault at the same token.
func TestSelfHostDeclarationHeadStopAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"struct Opt[T] { v: T }\nfunction (o: Opt[T]]) get(): T { return o.v; }\nfunction main(): void { }\n",
		"import \"core/convert\";\nenum A { Wrapped(i32) }\nstruct B { }\nimpl convert.FromB] for A { function from(b: B): A { return A.Wrapped(7); } }\nfunction main(): void { }\n",
		"function (xs: T[) has(v: T): boolean { return true; }\nfunction main(): void { }\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A fault in an unsafe value block or in the iterable of a for loop stops the
// statement, and a struct literal fault in parentheses gives one finding.
func TestSelfHostExpressionStopAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function f(bs: u8[]): i32 {\n    return (unsafe { string_from_bytes_uncheckedbs) }).len();\n}\nfunction main(): void { }\n",
		"function main(): void {\n  for (c, d) in [(250, 0.1) {\n    let z: i32 = c;\n  }\n}\n",
		"struct Point { x: i32, y: i32 }\nfunction main(): void {\n  let a = (Point { x, y });\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A fault deep in an expression stops every expression that holds it, and
// the statement around it resyncs as Go does.
func TestSelfHostFaultStopPropagatesAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"struct Pair { a: i32, b: i32 }\nstruct Wrap { p: Pair }\nfunction main(): void {\n  let w = Wrap { p: Pair { a 200, b: 1 } };\n  let z = ;\n}\n",
		"struct Mag { mag: u64[] }\nfunction first(m: Mag): u64 { return m.mag[0]; }\nfunction main(): void {\n  print(first(Mag { mag: [1 as u64, 2 as u64 }).to_string());\n  let z = ;\n}\n",
		"function main(): i32 {\n  let b: i32[] = [1, 2];\n  let bad = 0;\n  if (b.len() != 2 || (b[1 as i32) != 108) { bad = bad + 1; }\n  let z = ;\n  return bad;\n}\n",
		"struct Holder { id: i32, items: i32[] }\nfunction main(): void {\n  let i = 1;\n  let b: Holder = Holder { id: 1, items: i + 2, i + 3] };\n  let z = ;\n}\n",
		"struct Point { x: i32, y: i32 }\nfunction main(): void {\n  let arrow = (Point { x, y }: Point => x + y;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A fault in the value of a const or in a parameter default ends the
// declaration, which resyncs as Go does. An arrow lambda takes no default.
func TestSelfHostItemValueStopAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"const N: i32 = @;\nconst M: i32 = );\nfunction main(): i32 { return 0; }\n",
		"const A: i32[] = [1, @, 3];\nfunction main(): i32 { return 0; }\n",
		"trait T { const N: i32 = @; }\nstruct A { }\nimpl T for A { const N: i32 = @; }\nfunction main(): i32 { return 0; }\n",
		"function f(a: i32 = @, b: i32): i32 { return a; }\nfunction g(): i32 { return 1 + ; }\nfunction main(): i32 { return 0; }\n",
		"function main(): i32 { function g(a: i32 = @): i32 { return a; } return 0; }\n",
		"function main(): i32 { let f = (a: i32 = 5) => a; return f(1); }\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A "." in a type, a bound, a derive or an impl head needs a name after it,
// and a keyword type takes no ".". A fault in an impl head syncs to the next
// declaration.
func TestSelfHostQualifiedNameAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"struct V { x: i32 }\nfunction f(a: V): V . { return a; }\nfunction main(): i32 { return 0; }\n",
		"function g(o: Option . [i32]): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"struct V { x: i32 }\nstruct W { v: V . }\nfunction main(): i32 { return 0; }\n",
		"struct Foo { x: i32 }\nfunction main(): i32 { let a: Option[Foo .] = None; let b: Option[i32 .] = None; let c: Option[Foo.Bar.Baz] = None; return 0; }\n",
		"trait T { function (self: Self) a(): i32; }\nfunction f(x: dyn T .): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"function f(x: own R.): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"@derive(Eq.)\nstruct A { x: i32 }\nfunction main(): i32 { return 0; }\n",
		"trait Eq2 { function (self: Self) eq2(): bool; }\nfunction f[T: Eq2.](x: T): i32 { return 0; }\nfunction g[T: ](x: T): i32 { return 0; }\nfunction h[T: +](x: T): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"trait Eq2 { function (self: Self) eq2(): bool; }\nstruct A { x: i32 }\nimpl Eq2. for A { function (self: A) eq2(): bool { return true; } }\nimpl Eq2 for A. { function (self: A) eq2(): bool { return true; } }\nfunction main(): i32 { return 0; }\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A call cannot use a default value of a nested function, so both parsers
// refuse one.
func TestSelfHostNestedFunctionDefaultAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 {\n  function g(a: i32, b: i32 = 5): i32 { return a + b; }\n  return g(1, 2);\n}\n",
		"function main(): i32 {\n  function g(a: i32 = 5): i32 { return a; }\n  let z = ;\n  return g(1);\n}\n",
		"function main(): i32 {\n  function g[T](a: T = 5): T { return a; }\n  return g(1);\n}\n",
		"function main(): i32 {\n  function g[T](a: T): T;\n  return 0;\n}\n",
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

// A function type takes parameter types and no names, so both parsers refuse
// a named parameter in one, also in parentheses.
func TestSelfHostNamedFunctionTypeParameterAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"struct H { cb: ((x: i64, y: str) => void) }\nfunction main(): i32 { return 0; }\n",
		"function f(cb: (x: i64) => i64): i64 { return cb(1); }\nfunction main(): i32 { return 0; }\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A cast chain one link past the nesting limit. Each cast counts one link, and
// the end of the postfix chain before the casts counts one more.
func TestSelfHostCastChainPastNestLimitAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"function main(): i32 { return 0" + strings.Repeat(" as i32", 4989) + "; }\n",
		"function f(): i32 { return 0; }\nfunction main(): i32 { return f()" + strings.Repeat(" as i32", 4988) + "; }\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}

// Each construct stops at its first fault, so neither parser reports a second
// fault that the first one caused.
func TestSelfHostConstructStopsAtItsFirstFault(t *testing.T) {
	h := selfHostCLIForHost(t)
	programs := []string{
		"import \"std/string\" , ;\nfunction main(): i32 { return 0; }\n",
		"import \"std/string\" [ ;\nfunction main(): i32 { return 0; }\n",
		"import \"std/string\" as ;\nfunction main(): i32 { return 0; }\n",
		"function main(): i32 {\n  return 0;\n .. }\n",
		"function main(): i32 {\n  print(len( .. ));\n  return 0;\n}\n",
		"struct P { k: i32 }\nfunction main(): i32 {\n  let p = P { k .. : 1 };\n  return 0;\n}\n",
		"struct B { v: i32 }\nfunction main(): i32 {\n  let f = (): B => B { v ? : 2 };\n  return 0;\n}\n",
		"function main(): i32 {\n  let d: i32[][][ = ] = [];\n  return 0;\n}\n",
		"function main(): i32 {\n  let c = (a: i32) => { return a; } { ;\n  return 0;\n}\n}\n",
		"function cat(a: string : , b: string): string { return a + b; }\nfunction main(): i32 { return 0; }\n",
		"function main(): i32 {\n  let m = Map { \"a\": 1, \"b\" let : 2 };\n  return 0;\n}\n",
		"function main(): i32 {\n  let m = Map { \"a\" ; 1 };\n  return 0;\n}\n",
		"import \"std/string\" as type;\nfunction main(): i32 { return 0; }\n",
		"function f(m: Option[i32]): i32 {\n  match (m) {\n    Some(v . ) => { return v; },\n    None => { return 0; }\n  }\n}\nfunction main(): i32 { return f(None); }\n",
		"function main(): i32 {\n  let run: (own string . ) => i32 = (own text: string): i32 => text.len();\n  return run(\"a\");\n}\n",
		"function main(): i32 {\n  let r: (i32, string . ) = (1, \"a\");\n  return 0;\n}\n",
		"struct H { xs: i32[] }\nfunction main(): i32 {\n  let h: H = H { xs: [4, 5]  ; };\n  return 0;\n}\n",
		"struct H { xs: i32[] }\nfunction main(): i32 {\n  h = H { xs: [4, 5]  ; };\n  return 0;\n}\n",
		"struct H { xs: i32 }\nfunction foo(h: H): i32 { return h.xs; }\nfunction main(): i32 {\n  foo(H { xs: 1 ; });\n  return 0;\n}\n",
		"function main(): i32 {\n  let t = 1;\n  t = = t + 1;\n  return 0;\n}\n",
		"function main(): i32 {\n  let t = 1;\n  t = t + 1 = ;\n  return 0;\n}\n",
		"function g(a: i32): i32 { return a; }\nfunction main(): i32 {\n  let n = 1;\n  n += g( = );\n  return 0;\n}\n",
		"function main(): i32 {\n  let a = true;\n  if (a) .. { return 1; }\n  return 0;\n}\n",
		"function main(): i32 {\n  let a = true;\n  while (a) . { }\n  return 0;\n}\n",
		"function main(): i32 {\n  match ((1, 2)) { (Some(y => ), q) => {}, _ => {} }\n  return 0;\n}\n",
		"struct P { x: i32 }\nfunction f(P { x: }: P): i32 { return 0; }\nfunction main(): i32 {\n  let p = P { x: 1 };\n  let P { : i32 } = p;\n  for P { x: } in [p] { }\n  return 0;\n}\n",
		"enum N { L(i32), B(i32, N[ let ]) }\nfunction main(): i32 { return 0; }\n",
		"function g(x: Option[ if ]): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"struct S { f: type }\nfunction main(): i32 { return 0; }\n",
		"function g(x: (i32, if)): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"function g(x: (string let , i32)): i32 { return 0; }\nfunction main(): i32 { return 0; }\n",
		"import \"./nowhere\";\nfunction main(): i32 {\n  let x = ;\n  return 0;\n}\n",
	}
	checkFindingsAgree(t, h, programs, 1)
}
