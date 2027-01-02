package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfHostTypedViewEscape(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := copySelfHostTree(t)
	const driver = `import "./lexer";
import "./parser";
import "./ast";
import "./astpasses";
import "./checker";
import "./semsource";
import "./ssasem";
import "./util";
import "std/process";
function escape_text(e: ssasem.ViewEscape): string {
  match e { ssasem.NoEscape => "none", ssasem.SliceEscape => "slice", ssasem.TextEscape => "text", ssasem.ViewStored => "view", ssasem.WordStored => "word" }
}
function main(): i32 {
  let mod = astpasses.module_with_builtins_typed(checker.annotate_module(parser.parse_module(lexer.tokenize(process.arguments()[1]))));
  let built = semsource.build_module(mod);
  if (process.arguments().len() > 2) {
    for d in semsource.check_bodies(mod, util.name_index([]), semsource.no_hands()).diags {
      print(d.code + ":" + util.i32_to_string(d.line) + ":" + util.i32_to_string(d.col));
    }
    return 0;
  }
  let i: i32 = 0;
  for p in built.decls {
    print(ast.decl_key(mod.funcs[i]) + ":" + escape_text(p.view_escape));
    i = i + 1;
  }
  for p in built.instances { print(p.key + ":" + escape_text(p.view_escape)); }
  return 0;
}

`
	if err := os.WriteFile(filepath.Join(dir, "typed_view_escape.fern"), []byte(driver), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "typed_view_escape.fern", "typed-view-escape")
	for _, tc := range []struct {
		name, source, want string
	}{
		{"local-string", `function f(): [u8] { let s: string = "a" + args()[0]; return s.as_bytes(); } function main(): i32 { return f().len(); }`, "f:slice\nmain:none\n"},
		{"local-str", `function f(): [u8] { let s: string = "a" + args()[0]; let v: str = slice_unchecked(s, 0, 1); return v.as_bytes(); }`, "f:slice\n"},
		{"parameter", `function f(s: string): [u8] { return s.as_bytes(); }`, "f:none\n"},
		{"str-parameter", `function f(s: str): [u8] { return s.as_bytes(); }`, "f:none\n"},
		{"static", `function f(): [u8] { return "a".as_bytes(); }`, "f:none\n"},
		{"call", `function view(s: string): [u8] { return s.as_bytes(); } function f(): [u8] { let s: string = "a" + args()[0]; return view(s); }`, "view:none\nf:slice\n"},
		{"record", `struct Holder { bytes: [u8] } function f(): Holder { let s: string = "a" + args()[0]; return Holder { bytes: s.as_bytes() }; }`, "f:slice\n"},
		{"owned-array", `function f(): u8[] { return [1, 2, 3]; }`, "f:none\n"},
		{"ordinary-array-view", `function f(): [i32] { let xs: i32[] = [1, 2, 3]; return xs[:]; }`, "f:slice\n"},
		{"string-view-record", `struct Holder { text: str } function f(): Holder { let s: string = "a" + args()[0]; return Holder { text: slice_unchecked(s, 0, 1) }; }`, "f:text\n"},
		{"safe-array-unsafe-string", `struct Holder { bytes: [u8], text: str } function f(xs: [u8]): Holder { let s: string = "a" + args()[0]; return Holder { bytes: xs, text: slice_unchecked(s, 0, 1) }; }`, "f:text\n"},
		{"generic", `function hold[T](x: T): T { return x; } function f(): [u8] { let s: string = "a" + args()[0]; return hold(s.as_bytes()); }`, "hold:none\nf:slice\nhold:none\n"},
		{"generic-local", `function local[T](x: T): [u8] { let s: string = "a" + args()[0]; return s.as_bytes(); } function main(): i32 { return local(1).len(); }`, "main:none\nlocal__i32:slice\n"},
		{"branch-local", `function f(p: string, flag: bool): [u8] { let s: string = p; if (flag) { s = "a" + args()[0]; } return s.as_bytes(); }`, "f:slice\n"},
		{"reassigned-parameter", `function f(p: string): [u8] { let s: string = "a" + args()[0]; s = p; return s.as_bytes(); }`, "f:none\n"},
		{"field-parameter-view-record", `struct T { text: string } struct Holder { text: str } function f(t: T): Holder { return Holder { text: slice_unchecked(t.text, 0, 1) }; }`, "f:none\n"},
		{"nested-field-parameter-view-record", `struct T { text: string } struct O { t: T } struct Holder { text: str } function f(o: O): Holder { let u = o; return Holder { text: slice_unchecked(u.t.text, 0, 1) }; }`, "f:none\n"},
		{"field-local-view-record", `struct T { text: string } struct Holder { text: str } function f(): Holder { let t = T { text: "a" + args()[0] }; return Holder { text: slice_unchecked(t.text, 0, 1) }; }`, "f:text\n"},
		{"string-array-local", `function mk(p: string): string { return p + "!"; } function f(): str[] { let a: string[] = [mk("f")]; return a; }`, "mk:none\nf:text\n"},
		{"literal-string-array-local", `function mk(p: string): string { return p + "!"; } function f(): str[] { let a = [mk("f")]; return a; }`, "mk:none\nf:text\n"},
		{"string-array-parameter", `function f(a: string[]): str[] { return a; }`, "f:none\n"},
		{"recursive-view-result", `enum Chain[T] { Cons(T, Chain[T]), Nil } function f(l: Chain[string]): Chain[str] { match (l) { Chain.Cons(v, rest) => { let w: str = v; return Chain.Cons(w, f(rest)); }, Chain.Nil => { return Chain.Nil; } } }`, "f:none\n"},
		{"recursive-view-result-of-a-local", `enum Chain[T] { Cons(T, Chain[T]), Nil } function f(l: Chain[string]): Chain[str] { let s = "a" + args()[0]; match (l) { Chain.Cons(_, rest) => { let w: str = s; return Chain.Cons(w, f(rest)); }, Chain.Nil => { return Chain.Nil; } } }`, "f:text\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runX86_64Bin(runner, bin, tc.source).CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != strings.TrimSpace(tc.want) {
				t.Fatalf("typed escape evidence: %v\ngot %s\nwant %s", err, out, tc.want)
			}
		})
	}
	for _, tc := range []struct{ name, source, want string }{
		{"direct-diagnostic", "\nfunction f(): [u8] { let s: string = \"a\" + args()[0]; return s.as_bytes(); }", "E063:2:1"},
		{"generic-diagnostic", "\nfunction local[T](x: T): [u8] { let s: string = \"a\" + args()[0]; return s.as_bytes(); }\nfunction main(): i32 { return local(1).len() + local(true).len(); }", "E063:2:1"},
		{"string-diagnostic", "\nstruct Holder { text: str }\nfunction f(): Holder { let s: string = \"a\" + args()[0]; return Holder { text: slice_unchecked(s, 0, 1) }; }", "E065:3:1"},
		{"string-array-diagnostic", "\nfunction f(): str[] { let a: string[] = [\"a\" + args()[0]]; return a; }", "E065:2:1"},
		{"growing-dyn-value", "\ntrait C { function (self: Self) g(): i32; }\nimpl[T] C for Option[T] {\nfunction (self: Option[T]) g(): i32 { let d: dyn C = Some(self); return d.g(); } }\nfunction main(): i32 { let d: dyn C = Some(1); return d.g(); }", "E107:4:1"},
		{"growing-dyn-struct", "\ntrait C { function (self: Self) g(): i32; }\nstruct B[T] { v: T }\nimpl[T] C for B[T] {\nfunction (self: B[T]) g(): i32 { let d: dyn C = B { v: self }; return d.g(); } }\nfunction main(): i32 { let d: dyn C = B { v: 1 }; return d.g(); }", "E107:5:1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runX86_64Bin(runner, bin, tc.source, "diagnostics").CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != tc.want {
				t.Fatalf("typed diagnostic: %v\ngot %s\nwant %s", err, out, tc.want)
			}
		})
	}
}

func TestSelfHostCLIByteViewEscape(t *testing.T) {
	cli := buildSelfHostCLI(t)
	t.Run("imported-generic-locations", func(t *testing.T) {
		dir := t.TempDir()
		for _, name := range []string{"left", "right"} {
			source := `import "std/process";

pub function view[T](x: T): [u8] { let s: string = "a" + process.arguments()[0]; return s.as_bytes(); }`
			if err := os.WriteFile(filepath.Join(dir, name+".fern"), []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		path := filepath.Join(dir, "main.fern")
		source := `import "./left"; import "./right"; function main(): i32 { return left.view(1).len() + right.view(true).len(); }`
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := runX86_64Bin(cli.runner, cli.bin, "-check", path, cli.stdlib)
		out, err := cmd.CombinedOutput()
		if err == nil || cmd.ProcessState.ExitCode() != 1 || strings.Count(string(out), "error[E063]") != 2 {
			t.Fatalf("imported diagnostics: %v\n%s", err, out)
		}
		for _, name := range []string{"left", "right"} {
			if !strings.Contains(string(out), name+".fern:3:82: error[E063]") {
				t.Fatalf("missing source location for %s:\n%s", name, out)
			}
		}
	})
	for _, tc := range []struct {
		name, source string
		rejected     bool
	}{
		{"local-string", `import "std/process";

function f(): [u8] { let s: string = "a" + process.arguments()[0]; return s.as_bytes(); } function main(): i32 { return f().len(); }`, true},
		{"local-str", `import "std/process";

function f(): [u8] { let s: string = "a" + process.arguments()[0]; let v: str = slice_unchecked(s, 0, 1); return v.as_bytes(); } function main(): i32 { return f().len(); }`, true},
		{"unused-local-view", `import "std/process";

function f(): [u8] { let s: string = "a" + process.arguments()[0]; return s.as_bytes(); } function main(): i32 { return 0; }`, true},
		{"record", `import "std/process";

struct Holder { bytes: [u8] } function f(): Holder { let s: string = "a" + process.arguments()[0]; return Holder { bytes: s.as_bytes() }; } function main(): i32 { return f().bytes.len(); }`, true},
		{"call", `import "std/process";

function view(s: string): [u8] { return s.as_bytes(); } function f(): [u8] { let s: string = "a" + process.arguments()[0]; return view(s); } function main(): i32 { return f().len(); }`, true},
		{"generic", `import "std/process";

function local[T](x: T): [u8] { let s: string = "a" + process.arguments()[0]; return s.as_bytes(); } function main(): i32 { return local(1).len() + local(true).len(); }`, true},
		{"parameter-string", `function f(s: string): [u8] { return s.as_bytes(); } function main(): i32 { return f("a").len(); }`, false},
		{"parameter-str", `function f(s: str): [u8] { return s.as_bytes(); } function main(): i32 { return f("a").len(); }`, false},
		{"static", `function f(): [u8] { return "a".as_bytes(); } function main(): i32 { return f().len(); }`, false},
		{"owned-copy", `import "std/process";

function f(): u8[] { let s: string = "a" + process.arguments()[0]; return s.bytes(); } function main(): i32 { return f().len(); }`, false},
		{"reassigned-parameter", `import "std/process";

function f(p: string): [u8] { let s: string = "a" + process.arguments()[0]; s = p; return s.as_bytes(); } function main(): i32 { return f("a").len(); }`, false},
		{"prepared-chain-local", `import "std/process";

function first(s: string): [u8] { return second(s); } function second(s: string): [u8] { return third(s); } function third(s: string): [u8] { return s.as_bytes(); } function f(): [u8] { let s = "a" + process.arguments()[0]; return first(s); } function main(): i32 { return f().len(); }`, true},
		{"prepared-chain-parameter", `function first(s: string): [u8] { return second(s); } function second(s: string): [u8] { return third(s); } function third(s: string): [u8] { return s.as_bytes(); } function f(s: string): [u8] { return first(s); } function main(): i32 { return f("a").len(); }`, false},
		{"prepared-separate-scopes", `import "std/process";

function local(): string { let s: string = "a" + process.arguments()[0]; return s; } function f(s: string): [u8] { return s.as_bytes(); } function main(): i32 { return f("a").len() + local().len(); }`, false},
		{"prepared-chain-reassigned", `import "std/process";

function first(s: string): [u8] { return second(s); } function second(s: string): [u8] { return s.as_bytes(); } function f(p: string): [u8] { let s: string = "a" + process.arguments()[0]; s = p; return first(s); } function main(): i32 { return f("a").len(); }`, false},
		{"dyn-viewless-alternative", `trait Size { function (self: Self) size(): i32; } struct P { bytes: [u8] } struct Q { n: i32 } impl Size for P { function (self: P) size(): i32 { return self.bytes.len(); } } impl Size for Q { function (self: Q) size(): i32 { return self.n; } } function pick(s: string, flag: bool): dyn Size { if (flag) { return P { bytes: s.as_bytes() }; } return Q { n: 1 }; } function main(): i32 { return pick("abc", true).size(); }`, false},
		{"dyn-local-view-alternative", `import "std/process";

trait Size { function (self: Self) size(): i32; } struct P { bytes: [u8] } struct Q { n: i32 } impl Size for P { function (self: P) size(): i32 { return self.bytes.len(); } } impl Size for Q { function (self: Q) size(): i32 { return self.n; } } function pick(flag: bool): dyn Size { if (flag) { let s: string = "a" + process.arguments()[0]; return P { bytes: s.as_bytes() }; } return Q { n: 1 }; } function main(): i32 { return pick(true).size(); }`, true},
		{"dyn-local-view-enum", `import "std/process";

trait Size { function (self: Self) size(): i32; } struct Q { n: i32 } struct R { v: string[] } enum E { Seen([u8]), Count(i32) } impl Size for Q { function (self: Q) size(): i32 { return self.n; } } impl Size for R { function (self: R) size(): i32 { return self.v.len(); } } impl Size for E { function (self: E) size(): i32 { return match (self) { Seen(b) => b.len(), Count(n) => n }; } } function pick(k: i32): dyn Size { if (k == 1) { let s: string = "a" + process.arguments()[0]; return E.Seen(s.as_bytes()); } if (k == 2) { return R { v: process.arguments() }; } return Q { n: 1 }; } function main(): i32 { return pick(process.arguments().len()).size(); }`, true},
		{"stored-record-read-in-loop", `import "std/process";

struct P { bytes: [u8] } enum E { Seen([u8]), No } function f(n: i32): i32 { let t = 0; let base = "q" + n.to_string(); let d = P { bytes: base.as_bytes() }; for k in 0..n { let part = "ab" + k.to_string(); if (k % 3 == 1) { d = P { bytes: part.as_bytes() }; } t += d.bytes.len(); } return t; } function main(): i32 { return f(process.arguments().len()); }`, false},
		{"stored-record", `import "std/process";

struct P { bytes: [u8] } enum E { Seen([u8]), No } function f(n: i32): i32 { let t = 0; let base = "q" + n.to_string(); let d = P { bytes: base.as_bytes() }; for k in 0..n { let part = "ab" + k.to_string(); if (k % 3 == 1) { d = P { bytes: part.as_bytes() }; } t += d.bytes.len(); } return t + d.bytes.len(); } function main(): i32 { return f(process.arguments().len()); }`, true},
		{"stored-record-local", `import "std/process";

struct P { bytes: [u8] } enum E { Seen([u8]), No } function f(n: i32): i32 { let t = 0; let base = "q" + n.to_string(); let d = P { bytes: base.as_bytes() }; for k in 0..n { let part = "ab" + k.to_string(); if (k % 3 == 1) { let q = P { bytes: part.as_bytes() }; d = q; } t += d.bytes.len(); } return t + d.bytes.len(); } function main(): i32 { return f(process.arguments().len()); }`, true},
		{"stored-record-call", `import "std/process";

struct P { bytes: [u8] } enum E { Seen([u8]), No } @noinline function made(s: string): P { return P { bytes: s.as_bytes() }; } function f(n: i32): i32 { let t = 0; let base = "q" + n.to_string(); let d = P { bytes: base.as_bytes() }; for k in 0..n { let part = "ab" + k.to_string(); if (k % 3 == 1) { d = made(part); } t += d.bytes.len(); } return t + d.bytes.len(); } function main(): i32 { return f(process.arguments().len()); }`, true},
		{"stored-tuple", `import "std/process";

struct P { bytes: [u8] } enum E { Seen([u8]), No } function f(n: i32): i32 { let t = 0; let base = "q" + n.to_string(); let d: ([u8], i32) = (base.as_bytes(), 1); for k in 0..n { let part = "ab" + k.to_string(); if (k % 3 == 1) { d = (part.as_bytes(), 2); } t += d.0.len(); } return t + d.0.len(); } function main(): i32 { return f(process.arguments().len()); }`, true},
		{"stored-enum", `import "std/process";

struct P { bytes: [u8] } enum E { Seen([u8]), No } function f(n: i32): i32 { let t = 0; let base = "q" + n.to_string(); let d: E = No; for k in 0..n { let part = "ab" + k.to_string(); if (k % 3 == 1) { d = Seen(part.as_bytes()); } t += (match (d) { Seen(b) => b.len(), No => 0 }); } return t + (match (d) { Seen(b) => b.len(), No => 0 }); } function main(): i32 { return f(process.arguments().len()); }`, true},
		{"stored-array", `import "std/process";

struct P { bytes: [u8] } enum E { Seen([u8]), No } function f(n: i32): i32 { let t = 0; let base = "q" + n.to_string(); let d: [u8][] = []; for k in 0..n { let part = "ab" + k.to_string(); if (k % 3 == 1) { d = d.append(part.as_bytes()); } t += d.len(); } return t + d.len(); } function main(): i32 { return f(process.arguments().len()); }`, true},
		{"stored-outer-source", `import "std/process";

struct P { bytes: [u8] } enum E { Seen([u8]), No } function f(n: i32): i32 { let t = 0; let base = "q" + n.to_string(); let d = P { bytes: base.as_bytes() }; for k in 0..n { let part = "ab" + k.to_string(); if (k % 3 == 1) { d = P { bytes: base.as_bytes() }; } t += d.bytes.len(); } return t + d.bytes.len(); } function main(): i32 { return f(process.arguments().len()); }`, false},
		{"stored-slice", `import "std/process";

struct P { bytes: [u8] } enum E { Seen([u8]), No } function f(n: i32): i32 { let t = 0; let base = "q" + n.to_string(); let d: [u8] = base.as_bytes(); for k in 0..n { let part = "ab" + k.to_string(); if (k % 3 == 1) { d = part.as_bytes(); } t += d.len(); } return t + d.len(); } function main(): i32 { return f(process.arguments().len()); }`, false},
		{"stored-text-view", `import "std/process";

struct V { text: str } function f(n: i32): i32 { let t = 0; let d = V { text: "q" }; for k in 0..n { let part = "ab " + k.to_string(); if (k % 3 == 1) { d = V { text: part.trim() }; } t += d.text.len(); } return t; } function main(): i32 { return f(process.arguments().len()); }`, false},
		{"stored-generic", `struct G[T] { bytes: [u8], x: T } function f[T](n: i32, x: T): i32 { let d = G { bytes: "s".as_bytes(), x: x }; for k in 0..n { let part = "ab" + k.to_string(); if (k > 1) { d = G { bytes: part.as_bytes(), x: x }; } } return d.bytes.len(); } function main(): i32 { return f(3, 1) + f(3, true); }`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(path, []byte("import \"std/string\";\n"+tc.source), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := runX86_64Bin(cli.runner, cli.bin, "-check", path, cli.stdlib)
			out, err := cmd.CombinedOutput()
			code := cmd.ProcessState.ExitCode()
			want := 0
			if tc.rejected {
				want = 1
			}
			if code != want {
				t.Fatalf("check: %v, exit %d, want %d\n%s", err, code, want, out)
			}
			if tc.rejected && strings.Count(string(out), "error[E063]") != 1 {
				t.Fatalf("expected one E063 diagnostic, got:\n%s", out)
			}
		})
	}
}

// A build reports a view that escapes its source as the diagnostic of the
// program, with its file and its position, as -check does. It does not print
// the rows of the lowering's refusal.
func TestSelfHostCLIBuildReportsViewEscape(t *testing.T) {
	cli := buildSelfHostCLI(t)
	source := "import \"std/string\";\n" +
		`import "std/process";

function f(): str[] { let owned = "a" + process.arguments()[0]; let xs: str[] = []; xs = xs.append(owned.trim()); return xs; } function main(): i32 { return f().len(); }`
	dir := t.TempDir()
	path := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			cmd := runX86_64Bin(cli.runner, cli.bin, "-target", target, "-o", filepath.Join(dir, "out-"+target), path, cli.stdlib)
			out, err := cmd.CombinedOutput()
			if err == nil || cmd.ProcessState.ExitCode() != 1 {
				t.Fatalf("build: %v, exit %d, want 1\n%s", err, cmd.ProcessState.ExitCode(), out)
			}
			if strings.Count(string(out), "main.fern:4:1: error[E065]") != 1 || strings.Contains(string(out), "FERN_SEM_IR") {
				t.Fatalf("want one E065 at main.fern:4:1 and no refusal rows, got:\n%s", out)
			}
		})
	}
}
