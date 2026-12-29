package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	goparser "github.com/jakechampion/lang/internal/syntax/parser"
	goprinter "github.com/jakechampion/lang/internal/syntax/printer"
)

func TestSelfHostFmtLambdaListGroups(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const source = `enum Status { Cancelled, Other }
enum Fault[E] { Decode(Status), Consumer(E) }
function produce(input: i32, limit: i32, cancel: () => boolean, state: i32, consume: (i32) => Result[i32, string]): Result[i32, Fault[string]] {
 if (cancel()) { return Err(Decode(Cancelled)); }
 return Ok(7);
}
function main(): i32 {
 for n in [0, 1] {
  let observed = cell_new(0);
  let baseline = produce(n, 2, (): boolean => { observed.set(observed.get() + 1); return false; }, 0, (value: i32): Result[i32, string] => Ok(value));
  match (baseline) { Ok(_) => {}, Err(_) => { return 1; } }
  for stop in 1..observed.get() + 1 {
   let polls = cell_new(0);
   let result = produce(n, 2, (): boolean => { polls.set(polls.get() + 1); return polls.get() == stop; }, 0, (value: i32): Result[i32, string] => Ok(value));
   match (result) { Err(Decode(Status.Cancelled())) => {}, _ => { return 2; } }
  }
 }
 return 0;
}`
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runX86_64Bin(cli.runner, cli.bin, "-check", path, cli.stdlib).CombinedOutput(); err != nil {
		t.Fatalf("source check: %v\n%s", err, out)
	}
	for pass := 0; pass < 2; pass++ {
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := runX86_64Bin(cli.runner, cli.bin, "-fmt", "-w", path).CombinedOutput(); err != nil {
			t.Fatalf("format pass %d: %v\n%s", pass, err, out)
		}
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if pass > 0 && string(before) != string(after) {
			t.Fatal("second format changed the source")
		}
	}
	original, err := goparser.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	formatted, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := goprinter.Format(original); string(formatted) != want {
		t.Fatalf("printer mismatch\n--- Go ---\n%s\n--- Fern ---\n%s", want, formatted)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, path, target, nil, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("formatted program exit %d\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

func TestSelfHostFmtLambdaListLayouts(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, source := range []string{
		`function main(): i32 { return call(1, 2, (): i32 => { let n = 1; return n; }, 3, (): i32 => 4); }`,

		`function main(): i32 { let work = (): i32 => call((): i32 => { let n = 1; return n; }, 2); return work(); }`,
		`function main(): i32 { let work = (): i32 => { let value = call((): i32 => { let n = 1; return n; }, 2); return value; }; return work(); }`,
		`function main(): i32 { let work = (): void => { call((): i32 => { let n = 1; return n; }, 2); }; return 0; }`,

		`function main(): i32 { return call((): i32 => { let n = 1; return n; }, 2); }`,
		`function main(): i32 { return call(
(): i32 => { let n = 1; return n; }, 2,
); }`,
		`function main(): i32 { let callbacks = [(): i32 => { let n = 1; return n; }, (): i32 => 2]; return 0; }`,
		`function main(): i32 { let value = Callbacks { first: (): i32 => { let n = 1; return n; }, second: (): i32 => 2 }; return 0; }`,
		`function main(): i32 { return call((): i32 => { let n = 1; return n; },
// second argument
2); }`,
		`function main(): i32 { return call((): i32 => { let n = 1; return n; }, (): i32 => { let n = 2; return n; }, 3); }`,
		`function main(): i32 { return call((point @ P { x }: P): i32 => { let n = point.x; return n + x; }, 2); }`,
	} {
		t.Run(source, func(t *testing.T) {
			checkFmtLayout(t, cli, source)
		})
	}
}

// checkFmtLayout holds two formats of source to the output of the Go printer.
func checkFmtLayout(t *testing.T, cli *selfHostCLI, source string) {
	t.Helper()
	written, err := goparser.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	want := goprinter.Format(written)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	for pass := 0; pass < 2; pass++ {
		if out, err := runX86_64Bin(cli.runner, cli.bin, "-fmt", "-w", path).CombinedOutput(); err != nil {
			t.Fatalf("format pass %d: %v\n%s", pass, err, out)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Fatalf("printer mismatch on pass %d\n--- Go ---\n%s\n--- Fern ---\n%s", pass, want, got)
		}
		back, err := goparser.Parse(string(got))
		if err != nil {
			t.Fatal(err)
		}
		if goprinter.ASTShape(written) != goprinter.ASTShape(back) {
			t.Fatal(goprinter.FirstShapeDiff(goprinter.ASTShape(written), goprinter.ASTShape(back)))
		}
	}
}

// An element that the formatter writes on more than one line must not change
// the groups of its list, or the breaks around an operator, in a second format.
func TestSelfHostFmtBlockInsideAnElement(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const lambda = `(x: i32): i32 => { h(); return x; }`
	elements := []string{
		`g(` + lambda + `)`,
		`g(1, h(` + lambda + `))`,
		`g(` + lambda + `) + 1`,
		`1 + g(` + lambda + `)`,
		`(` + lambda + `)(3)`,
		`a.map(` + lambda + `).len()`,
		`(y: i32): i32 => g(` + lambda + `)`,
		`{ if (b) { h(); } 3 }`,
		`if (a) { if (b) { h(); } 3 } else { 2 }`,
		`if let Some(k) = o { if (b) { h(); } k } else { 2 }`,
		`match (x) { 1 => { if (b) { h(); } 3 }, _ => 4 }`,
	}
	lists := []string{`[1, %s, 7]`, `f(%s, 7)`, `f(Q { a: %s, b: 7 })`, `(%s, 7)`, `q[f(%s, 1):f(%s, 2)]`, "f(%s,\n7)"}
	statements := []string{
		`let v = %s;`,
		`if (%s == w) { h(); }`,
		`while (%s == w) { h(); }`,
		`for q in %s { h(); }`,
		`for q in 0..%s { h(); }`,
		`match (%s) { 1 => {}, _ => {} }`,
		`if let Some(k) = %s { h(); }`,
		`let Some(k) = %s else { return 1; };`,
	}
	for _, element := range elements {
		t.Run(element, func(t *testing.T) {
			var body strings.Builder
			for _, statement := range statements {
				for _, list := range lists {
					body.WriteString(strings.ReplaceAll(statement, "%s", strings.ReplaceAll(list, "%s", element)) + "\n")
				}
			}
			checkFmtLayout(t, cli, "function main(): i32 {\n"+body.String()+"return 0;\n}")
		})
	}
	t.Run("a comment in the lambda of a header", func(t *testing.T) {
		var body strings.Builder
		for _, statement := range statements {
			body.WriteString(strings.ReplaceAll(statement, "%s", "f((x: i32): i32 => {\n// in the header\nh();\nreturn x;\n})") + "\n// after\n")
		}
		checkFmtLayout(t, cli, "function main(): i32 {\n"+body.String()+"return 0;\n}")
	})
}

// A comment at the end of a line is after all the code of the line. The block
// or the statement before that code must not take it.
func TestSelfHostFmtCommentAfterMoreCode(t *testing.T) {
	cli := buildSelfHostCLI(t)
	blocks := []string{
		`if (b) { h(); }`,
		`if (b) { h(); } else { h(); }`,
		`while (b) { h(); }`,
		`match (x) { 1 => { h(); }, _ => {} }`,
		`let q = { if (b) { h(); } 3 };`,
		`let Some(k) = o else { return 1; };`,
	}
	values := []string{
		`{ %s 3 }`,
		`(): i32 => { %s return 3; }`,
		`if (b) { 1 } else { %s 2 }`,
		`match (x) { 1 => { %s 4 }, _ => 3 }`,
	}
	statements := []string{
		"let r = %s; // c",
		"let r = f(%s, // c\n7);",
		"let r = f(%s, 7); // c",
		"let r = [\n7, %s, // c\n];",
		"let r = S { a: %s, // c\nb: 7 };",
		"let r = 1 + %s; // c",
	}
	for _, block := range blocks {
		t.Run(block, func(t *testing.T) {
			sources := []string{block + " h(); // c", "let w = 3; " + block + " // c", "if (b) {\n" + block + " h(); // c\n}"}
			for _, value := range values {
				for _, statement := range statements {
					sources = append(sources, strings.ReplaceAll(statement, "%s", strings.ReplaceAll(value, "%s", block)))
				}
			}
			for _, source := range sources {
				checkFmtLayout(t, cli, "function main(): i32 {\n"+source+"\nreturn 0;\n}")
			}
		})
	}
	t.Run("a field in parentheses with its own name", func(t *testing.T) {
		checkFmtLayout(t, cli, "function main(): i32 {\nlet q = Q { a: (a), b: ((b)), c: (c + 1) };\nreturn 0;\n}")
	})
}
