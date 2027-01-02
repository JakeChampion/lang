package e2ecompiler

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const fixedMain = "function main(): i32 { 0 }\n"

// codeFixes has one program for each form of a fix. A safe one is what
// `-check -fix` writes by itself.
var codeFixes = []struct {
	code, name string
	safe       bool
	src        string
}{
	{"E001", "near-name", false, "function main(): i32 {\n  let count = 1;\n  kount\n}\n"},
	{"E001", "map-import", true, "function main(): i32 {\n  let m: Map[string, i32] = map_new(4);\n  m.len()\n}\n"},
	{"E001", "range-import", true, "function main(): i32 {\n  let r = 0..3;\n  0\n}\n"},
	{"E002", "view", true, "import \"std/string\";\n\nfunction copy(s: str): string { s }\n\n" + fixedMain},
	{"E002", "view-of-a-call", true, "import \"std/string\";\n\nfunction copy(s: string): string {\n  s\n    .as_view(1) // the rest\n    .trimmed()\n}\n\nfunction (s: string) as_view(from: i32): str { slice_unchecked(s, from, s.len()) }\n\nfunction (s: str) trimmed(): str { s }\n\n" + fixedMain},
	{"E002", "some", true, "function one(n: i32): Option[i32] { n }\n\n" + fixedMain},
	{"E002", "ok", true, "struct P { n: i32 }\n\nfunction one(p: P[]): Result[i32, string] { p[0].n }\n\n" + fixedMain},
	{"E003", "view", true, "import \"std/string\";\n\nfunction copy(s: str): i32 {\n  let t = \"a\";\n  t = s;\n  t.len()\n}\n\n" + fixedMain},
	{"E003", "narrow", false, "function low(n: i64): i32 {\n  let t: i32 = n;\n  t\n}\n\n" + fixedMain},
	{"E009", "float", true, "function sum(a: i32, b: f64): f64 { b * a }\n\n" + fixedMain},
	{"E014", "near-variant", false, "enum Light { Red, Green }\n\nfunction rank(l: Light): i32 {\n  match l {\n    Red => 1,\n    Gren => 2,\n  }\n}\n\n" + fixedMain},
	{"E015", "variant-pattern", false, "enum Light { Red, Green }\n\nfunction rank(l: Option[Light]): i32 {\n  match l {\n    Some(Red) => 1,\n    _ => 2,\n  }\n}\n\n" + fixedMain},
	{"E021", "json", true, "@derive(json.FromJson)\nstruct P { x: i32 }\n\n" + fixedMain},
	{"E021", "prop", true, "// A program.\nimport \"core/cmp\";\n\n@derive(prop.Arbitrary)\nstruct P { x: i32 }\n\n" + fixedMain},
	{"E030", "arm", false, "enum Shape { Dot, Line(i32), Box(i32, i32) }\n\nfunction size(s: Shape): i32 {\n  match s {\n    Dot => 0,\n    Line(n) => n,\n  }\n}\n\n" + fixedMain},
	{"E030", "statement-arm", false, "enum Shape { Dot, Line(i32) }\n\nfunction size(s: Shape): i32 {\n  let n = 0;\n  match s { Dot => { n = 1; } }\n  n\n}\n\n" + fixedMain},
	{"E034", "view", true, "import \"std/string\";\n\nfunction all(s: str): string[] { [\"a\", s] }\n\n" + fixedMain},
	{"E036", "near-variant", false, "enum Light { Red, Green }\n\nfunction first(): Light { Light.Gren }\n\n" + fixedMain},
	{"E036", "payload", true, "import \"std/string\";\n\nenum T { A(string) }\n\nfunction first(s: str): T { A(s) }\n\n" + fixedMain},
	{"E037", "bound", false, "function f(xs: [i32], n: i64): i32 { xs[0:n].len() }\n\n" + fixedMain},
	{"E038", "float", true, "function half(n: f64): f64 { n / 2.0 }\n\nfunction f(n: i32): f64 { half(n) }\n\n" + fixedMain},
	{"E041", "import", true, "function f(a: Option[i32], b: Option[i32]): bool { a == b }\n\n" + fixedMain},
	{"E043", "near-field", false, "struct P { width: i32 }\n\nfunction f(p: P): i32 { p.widht }\n\n" + fixedMain},
	{"E043", "import", true, "function f(s: string): string { s.trim() }\n\n" + fixedMain},
	{"E051", "own-parameter", false, "function eat(own xs: i32[]): i32[] { xs.append(1) }\n\nfunction g(n: i32, xs: i32[]): i32[] { eat(xs) }\n\n" + fixedMain},
	{"E055", "assign", false, "function main(): i32 {\n  let xs = [1];\n  xs.append(2);\n  xs.len()\n}\n"},
	{"E064", "type-name", true, "function f(n: int, s: String): int { n + s.len() }\n\n" + fixedMain},
	{"E081", "no-result", false, "function f(n: i32) { print(\"a\"); }\n\n" + fixedMain},
	{"E081", "method", false, "struct P { n: i32 }\n\npub function (p: P) show(n: i32) {\n  print(\"a\");\n}\n\n" + fixedMain},
	{"E087", "near-member", false, "import \"./lib\";\n\nfunction main(): i32 { lib.opem() }\n"},
	{"E110", "near-const", false, "const LIMIT: i32 = 3;\n\nfunction f(n: i32): i32 {\n  match n {\n    LIMTI => 1,\n    _ => 0,\n  }\n}\n\n" + fixedMain},
	{"E111", "discard", false, "function f(): Result[i32, string] { Ok(1) }\n\nfunction main(): i32 {\n  f();\n  0\n}\n"},
}

// applyFix is src with the edits of f, which are all in this one file.
func applyFix(t *testing.T, src string, f *jsonFix) string {
	t.Helper()
	starts := []int{0}
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	edits := append(f.Edits[:0:0], f.Edits...)
	at := func(i int) int { return starts[edits[i].Line-1] + edits[i].Col - 1 }
	sort.SliceStable(edits, func(i, j int) bool { return at(i) > at(j) })
	for i, e := range edits {
		if filepath.Base(e.File) != "main.fern" {
			t.Fatalf("an edit of %s", e.File)
		}
		src = src[:at(i)] + e.Text + src[at(i)+e.Length:]
	}
	return src
}

// TestSelfHostCodeFixes applies the fix of each code, and the two checkers
// then accept the program.
func TestSelfHostCodeFixes(t *testing.T) {
	t.Setenv("FERN_DIAG_FORMAT", "")
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	codes := map[string]bool{}
	for _, c := range codeFixes {
		codes[c.code] = true
		t.Run(c.code+"-"+c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.fern")
			writeTree(t, dir, map[string]string{"main.fern": c.src, "lib.fern": "pub function open(): i32 { 1 }\n"})
			accepted := func() {
				t.Helper()
				text, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if out, ok := checkVerdict(exec.Command(cli, "-check", path, root)); !ok {
					t.Errorf("the compiler refuses the fixed program:\n%s\n%s", text, out)
				}
				if out, exit := e2eharness.CheckVerdict(t, oracle, path); exit != 0 {
					t.Errorf("the Go checker refuses the fixed program:\n%s\n%s", text, out)
				}
			}
			fixOf := func() *jsonFix {
				out, _ := checkVerdict(exec.Command(cli, "-check", "-diag-format", "json", path, root))
				for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
					var d jsonDiagnostic
					if line != "" {
						if err := json.Unmarshal([]byte(line), &d); err != nil {
							t.Fatalf("%v in %q", err, line)
						}
					}
					if d.Code == c.code && d.Fix != nil && len(d.Fix.Edits) > 0 {
						return d.Fix
					}
				}
				return nil
			}
			src := c.src
			for rounds := 0; rounds < 5; rounds++ {
				f := fixOf()
				if f == nil {
					break
				}
				if f.Safe != c.safe {
					t.Errorf("fix %q has safe = %v", f.Title, f.Safe)
				}
				src = applyFix(t, src, f)
				writeTree(t, dir, map[string]string{"main.fern": src})
			}
			if src == c.src {
				t.Fatalf("no %s with a fix", c.code)
			}
			accepted()

			writeTree(t, dir, map[string]string{"main.fern": c.src})
			out, _ := checkVerdict(exec.Command(cli, "-check", "-fix", path, root))
			text, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if c.safe {
				if string(text) != src || !strings.HasPrefix(out, "fern: -fix: wrote ") {
					t.Errorf("-fix wrote\n%s\nwant\n%s\n%s", text, src, out)
				}
			} else if string(text) != c.src {
				t.Errorf("-fix applied a fix that is not safe:\n%s", text)
			}
		})
	}
	if len(codes) < 20 {
		t.Errorf("%d codes have a fix, want 20", len(codes))
	}
}

// TestSelfHostFixWritesOnlyItsPackage changes the module of the program, and
// repeats until a check finds no safe fix.
func TestSelfHostFixWritesOnlyItsPackage(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"main.fern": "import \"./lib\";\n\nfunction main(): i32 { lib.copy(\"a\").len() }\n",
		"lib.fern":  "pub function copy(s: str): string { s }\n\npub function one(n: i32): Option[i32] { n }\n",
	})
	path := filepath.Join(dir, "main.fern")
	if out, ok := checkVerdict(exec.Command(cli, "-check", "-fix", path, root)); !ok || out != "fern: -fix: wrote 3 fix(es)\n" {
		t.Errorf("-check -fix gave %q, accepted %v", out, ok)
	}
	got, err := os.ReadFile(filepath.Join(dir, "lib.fern"))
	if err != nil {
		t.Fatal(err)
	}
	want := "import \"std/string\";\n\npub function copy(s: str): string { s.to_owned() }\n\npub function one(n: i32): Option[i32] { Some(n) }\n"
	if string(got) != want {
		t.Errorf("lib.fern is\n%s\nwant\n%s", got, want)
	}
}

// TestSelfHostLintFixes writes the modern form of a file and deletes a second
// import. A finding with no edit stays.
func TestSelfHostLintFixes(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "a.fern")
	src := `import "std/i32";
import "std/array";
import "std/i32";

function f(a: i32): i32 {
  let n: string = "x";
  let t = 1;
  t = t + a * 2;
  t = t * (a + 1);
  return 0 - t + n.len() + (0 - (a + 1));
}
`
	want := `import "std/i32";
import "std/array";

function f(a: i32): i32 {
  let n = "x";
  let t = 1;
  t += a * 2;
  t *= (a + 1);
  return -t + n.len() + (0 - (a + 1));
}
`
	writeTree(t, filepath.Dir(path), map[string]string{"a.fern": src})
	out, ok := checkVerdict(exec.Command(cli, "-lint", "-fix", "-q", "-lint-set", "modern-form=warn", path))
	if !ok || out != "fern: -fix: wrote 5 fix(es)\n"+path+":9:26: warning[modern-form]: `0 - e` subtracts from zero\n1 warning generated\n" {
		t.Errorf("-lint -fix gave %q, accepted %v", out, ok)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("the file is\n%s\nwant\n%s", got, want)
	}
}
