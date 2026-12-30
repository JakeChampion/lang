package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfHostTreeshakeBareNameKeepsFreeFunctionOnly(t *testing.T) {
	cli, stdlib := witSelfHostCLI(t)
	dir := t.TempDir()
	prog := filepath.Join(dir, "main.fern")
	src := `import "std/process";
struct D { n: i32 }
function (d: D) run(): ProcessResult { return process.run_text("true", [], ""); }
function run(): i32 { return 1; }
function main(): i32 { return run(); }
`
	if err := os.WriteFile(prog, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(cli, "-check", "-target", "wasm32-wasi", prog, stdlib).CombinedOutput()
	if err != nil || strings.Contains(string(out), "E066") {
		t.Fatalf("the unreachable method's subprocess was counted against the target: %v\n%s", err, out)
	}
}

func TestSelfHostTreeshakeMethodKeptByReceiver(t *testing.T) {
	cli, stdlib := witSelfHostCLI(t)
	const decls = `import "std/process";
trait G { function (self: Self) get(): i32; }
struct A { n: i32 }
struct B { n: i32 }
impl G for A { function (self: Self) get(): i32 { return self.n; } }
impl G for B { function (self: Self) get(): i32 { return process.run_text("true", [], "").exit_code; } }
function via[T: G](x: T): i32 { return x.get(); }
`
	for _, tc := range []struct {
		name, main string
		e066       bool
	}{
		{"declared", "function main(): i32 { let a: A = A { n: 1 }; return a.get(); }\n", false},
		{"literal", "function main(): i32 { let a = A { n: 1 }; return a.get(); }\n", false},
		{"bounded", "function main(): i32 { return via(A { n: 1 }); }\n", true},
		{"str-view", "import \"std/process\";\nfunction (s: string) probe(): i32 { return process.run_text(\"true\", [], \"\").exit_code; }\nfunction main(): i32 { let v: str = slice_unchecked(\"ab\", 0, 1); return v.probe(); }\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(prog, []byte(decls+tc.main), 0o644); err != nil {
				t.Fatal(err)
			}
			out, _ := exec.Command(cli, "-check", "-target", "wasm32-wasi", prog, stdlib).CombinedOutput()
			if got := strings.Contains(string(out), "E066"); got != tc.e066 {
				t.Fatalf("E066 reported = %v, want %v\n%s", got, tc.e066, out)
			}
		})
	}
}

func TestSelfHostTreeshakeDropImplKeepsOnlyDropImpls(t *testing.T) {
	cli, stdlib := witSelfHostCLI(t)
	const sock = `import "std/process";
struct Sock { fd: i32 }
function (s: Sock) drop(n: i32): i32 { return process.run_text("true", [], "").exit_code + n; }
`
	for _, tc := range []struct {
		name, src string
		e066      bool
	}{
		{"uncalled-method-named-drop", `import "core/mem";
struct W { n: i32 }
impl mem.Drop for W { function (self: Self) drop(): () { print("dropped"); } }
` + sock + `function main(): i32 { let w: W = W { n: 1 }; return w.n - 1; }
`, false},
		{"string-drop-call", `import "std/string";
` + sock + `function main(): i32 { let s: string = "abcdef"; print(s.drop(2)); return 0; }
`, false},
		{"drop-impl-still-kept", `import "std/process";
import "core/mem";
struct W { n: i32 }
impl mem.Drop for W { function (self: Self) drop(): () { print(process.run_text("true", [], "").stdout); } }
function main(): i32 { let w: W = W { n: 1 }; return w.n - 1; }
`, true},
		{"bounded-call-keeps-drop", `import "std/process";
trait Shut { function (self: Self) drop(n: i32): i32; }
struct Sock { fd: i32 }
impl Shut for Sock { function (self: Self) drop(n: i32): i32 { return process.run_text("true", [], "").exit_code + n; } }
function shut[T: Shut](x: T): i32 { return x.drop(1); }
function main(): i32 { return shut(Sock { fd: 3 }); }
`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(prog, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			out, _ := exec.Command(cli, "-check", "-target", "wasm32-wasi", prog, stdlib).CombinedOutput()
			if got := strings.Contains(string(out), "E066"); got != tc.e066 {
				t.Fatalf("E066 reported = %v, want %v\n%s", got, tc.e066, out)
			}
			if !tc.e066 && strings.Contains(string(out), "error") {
				t.Fatalf("the program does not check:\n%s", out)
			}
		})
	}
}

// A method call on a value of an imported type roots that method alone, also
// when the receiver is a call, an element or a local with no written type.
// The free function of the same name in the entry module stays dead, so its
// subprocess is not counted against the target.
func TestSelfHostTreeshakeImportedReceiverKeepsNoBareName(t *testing.T) {
	cli, stdlib := witSelfHostCLI(t)
	const lib = `import "std/process";
pub struct S { n: i32 }
pub function make(): S { return S { n: 1 }; }
pub function (s: S) run(): i32 { return s.n; }
pub function run(): i32 { return 7; }
pub function spawn(): i32 { return process.run_text("true", [], "").exit_code; }
`
	const head = `import "std/process";
import "./lib";
function run(): i32 { return process.run_text("true", [], "").exit_code; }
`
	for _, tc := range []struct {
		name, main string
		e066       bool
	}{
		{"call", "function main(): i32 { return lib.make().run(); }\n", false},
		{"inferred", "function main(): i32 { let s = lib.make(); return s.run(); }\n", false},
		{"element", "function main(): i32 { let xs: lib.S[] = [lib.make()]; return xs[0].run(); }\n", false},
		{"module-free", "function main(): i32 { return lib.run(); }\n", false},
		{"module-capability", "function main(): i32 { return lib.spawn(); }\n", true},
		{"free", "function main(): i32 { return run(); }\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "lib.fern"), []byte(lib), 0o644); err != nil {
				t.Fatal(err)
			}
			prog := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(prog, []byte(head+tc.main), 0o644); err != nil {
				t.Fatal(err)
			}
			out, _ := exec.Command(cli, "-check", "-target", "wasm32-wasi", prog, stdlib).CombinedOutput()
			if got := strings.Contains(string(out), "E066"); got != tc.e066 {
				t.Fatalf("E066 reported = %v, want %v\n%s", got, tc.e066, out)
			}
		})
	}
}

// A method call or an operator on a receiver of open type reaches only the
// methods of that name that take its argument count. Atlas.add takes three
// arguments and Atlas.neg one, so `a + b`, `a.add(b)` and `-a` keep neither.
func TestSelfHostTreeshakeMethodArity(t *testing.T) {
	cli, stdlib := witSelfHostCLI(t)
	const decls = `import "std/process";
import "core/ops";
struct Atlas { n: i32 }
function (a: Atlas) add(w: i32, h: i32, n: i32): i32 { return process.run_text("true", [], "").exit_code + w + h + n; }
function (a: Atlas) neg(n: i32): i32 { return process.run_text("true", [], "").exit_code + n; }
struct P { n: i32 }
impl ops.Add for P { function (self: Self) add(o: Self): Self { return P { n: self.n + o.n }; } }
impl ops.Neg for P { function (self: Self) neg(): Self { return P { n: 0 - self.n }; } }
trait Fill { function (self: Self) add(w: i32, h: i32, n: i32): i32; }
struct Q { n: i32 }
impl Fill for Q { function (self: Self) add(w: i32, h: i32, n: i32): i32 { return self.n + w + h + n; } }
`
	for _, tc := range []struct {
		name, main string
		e066       bool
	}{
		{"operator", "function sum[T: ops.Add](a: T, b: T): T { return a + b; }\nfunction main(): i32 { return sum(P { n: 1 }, P { n: 2 }).n - 3; }\n", false},
		{"method", "function sum[T: ops.Add](a: T, b: T): T { return a.add(b); }\nfunction main(): i32 { return sum(P { n: 1 }, P { n: 2 }).n - 3; }\n", false},
		{"negation", "function flip[T: ops.Neg](a: T): T { return -a; }\nfunction main(): i32 { return flip(P { n: 0 }).n; }\n", false},
		{"same-count", "function fill[T: Fill](x: T): i32 { return x.add(1, 2, 3); }\nfunction main(): i32 { return fill(Q { n: 0 }) - 6; }\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(prog, []byte(decls+tc.main), 0o644); err != nil {
				t.Fatal(err)
			}
			out, _ := exec.Command(cli, "-check", "-target", "wasm32-wasi", prog, stdlib).CombinedOutput()
			if got := strings.Contains(string(out), "E066"); got != tc.e066 {
				t.Fatalf("E066 reported = %v, want %v\n%s", got, tc.e066, out)
			}
			if !tc.e066 && strings.Contains(string(out), "error") {
				t.Fatalf("the program does not check:\n%s", out)
			}
		})
	}
}

// An executable may hold a method that calls a C import, when only an
// operator of another shape names that method.
func TestSelfHostTreeshakeOperatorSkipsCImportMethod(t *testing.T) {
	cli, stdlib := witSelfHostCLI(t)
	dir := t.TempDir()
	prog := filepath.Join(dir, "main.fern")
	src := `import "core/ops";
@import("libc.so.6", "getpid")
function c_pid(): i32;
struct Atlas { n: i32 }
function (a: Atlas) add(w: i32, h: i32, n: i32): i32 { return c_pid() + w + h + n; }
struct P { n: i32 }
impl ops.Add for P { function (self: Self) add(o: Self): Self { return P { n: self.n + o.n }; } }
function sum[T: ops.Add](a: T, b: T): T { return a + b; }
function main(): i32 { return sum(P { n: 1 }, P { n: 2 }).n - 3; }
`
	if err := os.WriteFile(prog, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(cli, "-target", "x86-64-linux", "-o", filepath.Join(dir, "main"), prog, stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("the executable keeps the C import of an unreached method: %v\n%s", err, out)
	}
}

// A call through a module reaches a free function whose defaulted parameters
// it leaves out.
func TestSelfHostTreeshakeModuleCallKeepsDefaultedFunction(t *testing.T) {
	cli, stdlib := witSelfHostCLI(t)
	dir := t.TempDir()
	lib := "import \"std/process\";\npub function scale(k: i32, j: i32 = 1): i32 { return process.run_text(\"true\", [], \"\").exit_code * k * j; }\n"
	if err := os.WriteFile(filepath.Join(dir, "lib.fern"), []byte(lib), 0o644); err != nil {
		t.Fatal(err)
	}
	prog := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(prog, []byte("import \"./lib\";\nfunction main(): i32 { return lib.scale(2); }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ := exec.Command(cli, "-check", "-target", "wasm32-wasi", prog, stdlib).CombinedOutput()
	if !strings.Contains(string(out), "E066") {
		t.Fatalf("the module call does not reach scale and its subprocess:\n%s", out)
	}
}
