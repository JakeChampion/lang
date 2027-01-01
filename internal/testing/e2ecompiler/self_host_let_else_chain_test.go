package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A `let … else` holds the rest of its block, so a chain of them is a nest.
// Each pass must visit the body of an arm one time, or each level doubles the
// time and the memory.
func TestSelfHostLetElseChainChecksInPolynomialTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	const header = `import "std/option";
enum E { R { a: i32, b: Option[i32] }, N }
struct T { x: i32, y: Option[i32] }
`
	const functions = 4
	program := func(open, end string, depth int) string {
		var b strings.Builder
		b.WriteString(header)
		for i := range functions {
			fmt.Fprintf(&b, "function chain%d(): i32 {\n", i)
			for d := range depth {
				b.WriteString(strings.ReplaceAll(open, "#", fmt.Sprint(d)))
				b.WriteByte('\n')
			}
			fmt.Fprintf(&b, "print(0);\n%s\n0\n}\n", strings.Repeat(end, depth))
		}
		b.WriteString("function main(): i32 { chain0() }\n")
		return b.String()
	}
	const depth = 9
	for _, tc := range []struct{ name, open, end string }{
		{"a variant pattern", "let Some(a#) = Some(#) else { return 1; };", ""},
		{"a tuple pattern", "let (a#, 1) = (#, 1) else { return 1; };", ""},
		{"a tuple pattern with a name", "let w# @ (a#, 1) = (#, 1) else { return 1; };", ""},
		{"a nested pattern", "let Some(Some(a#)) = Some(Some(#)) else { return 1; };", ""},
		{"a variant pattern with fields", "let E.R { a: a#, b: Some(2) } = E.R { a: #, b: Some(2) } else { return 1; };", ""},
		{"a struct pattern", "let T { x: a#, y: Some(1) } = T { x: #, y: Some(1) } else { return 1; };", ""},
		{"a literal pattern", "let # = # else { return 1; };", ""},
		{"a match on a tuple", "match (1, #) { (x#, 1) => { print(x#);", "}, _ => { print(0); } }"},
		{"a match with a nested pattern", "match Some(Some(#)) { Some(Some(x#)) => { print(x#);", "}, _ => { print(0); } }"},
		{"a match on a literal", "match # { 1 => { print(#);", "}, _ => { print(0); } }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var paths []string
			for i := range 3 {
				path := filepath.Join(dir, fmt.Sprintf("chain%d.fern", i))
				if err := os.WriteFile(path, []byte(program(tc.open, tc.end, i*depth)), 0o644); err != nil {
					t.Fatal(err)
				}
				paths = append(paths, path)
			}
			best := make([]time.Duration, len(paths))
			for range 3 {
				for i, path := range paths {
					if took := compilerTime(t, cli, "-check", path, stdlib); best[i] == 0 || took < best[i] {
						best[i] = took
					}
				}
			}
			short := max(best[1]-best[0], 4*time.Millisecond)
			long := best[2] - best[0]
			t.Logf("no chain: %v, depth %d: +%v, depth %d: +%v", best[0], depth, short, 2*depth, long)
			// An exponent gives 512.
			if long > 16*short {
				t.Errorf("depth %d takes %v and depth %d takes %v: the time grows faster than a power of the depth", depth, short, 2*depth, long)
			}
		})
	}
}

// The value of a branch can hold a chain of `let … else`, and each one is a
// value block in the one before it. The type of a block must have one scope
// for all its readers, or the checker finds the type of each block again for
// each block around it. A literal in the first local gives each scope a value.
func TestSelfHostLetElseChainInAValueBranchIsFast(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	write := func(name string, links int) string {
		var b strings.Builder
		b.WriteString("import \"std/option\";\n")
		for i := range 4 {
			fmt.Fprintf(&b, "function chain%d(c: bool): i32 {\n  if c {\n    let a = 0;\n", i)
			for d := range links {
				fmt.Fprintf(&b, "    let Some(a) = Some(a + %d) else { return 9; };\n", d)
			}
			b.WriteString("    a\n  } else { 2 }\n}\n")
		}
		b.WriteString("function main(): i32 { chain0(true) }\n")
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	none, long := write("none.fern", 0), write("long.fern", 100)
	var base, took time.Duration
	for range 3 {
		if d := compilerTime(t, cli, "-check", none, stdlib); base == 0 || d < base {
			base = d
		}
		if d := compilerTime(t, cli, "-check", long, stdlib); took == 0 || d < took {
			took = d
		}
	}
	t.Logf("no chain: %v, four chains of 100: %v", base, took)
	if took > 16*base {
		t.Errorf("four chains of 100 take %v and no chain takes %v", took, base)
	}
}

// Each `let … else` of a block counts as one level of the nest limit, as its
// else block does, so a block can hold a long list of them.
func TestSelfHostLongLetElseChain(t *testing.T) {
	const links = 1000
	var b strings.Builder
	b.WriteString("import \"std/option\";\nfunction step(v: i32): Option[i32] { if v < 0 { None } else { Some(v + 1) } }\nfunction main(): i32 {\n  let v = 0;\n")
	for range links {
		b.WriteString("  let Some(v) = step(v) else { return 1; };\n")
	}
	b.WriteString("  if v == 1000 { 42 } else { 2 }\n}\n")
	cli := newStrictCLI(t)
	if code, _ := cli.runX86(t, cli.emit(t, "x86-64-linux", b.String())); code != 42 {
		t.Errorf("exit %d, want 42", code)
	}
}
