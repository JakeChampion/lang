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

// The time to check a chain or an array literal must grow with its length, not with the square
// of its length. Four times the length may take ten times the time.
func TestSelfHostChainChecksInLinearTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	// Eight functions hold the chain, so the time of the chains is well
	// above the noise of the machine.
	inMain := func(body string) string {
		var b strings.Builder
		for i := range 8 {
			fmt.Fprintf(&b, "function chain%d(): i32 { let y: i32 = 3; %s return 0; }\n", i, body)
		}
		b.WriteString("function main(): i32 { return chain0(); }\n")
		return b.String()
	}
	// fastest checks each program once per round and keeps the best time of
	// each. The rounds take the programs in turn, so a period of load on the
	// machine slows each program and not only one of them.
	fastest := func(t *testing.T, srcs ...string) []time.Duration {
		t.Helper()
		paths := make([]string, len(srcs))
		for i, src := range srcs {
			paths[i] = filepath.Join(t.TempDir(), "chain.fern")
			if err := os.WriteFile(paths[i], []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		best := make([]time.Duration, len(srcs))
		for range 5 {
			for i, path := range paths {
				if took := compilerTime(t, cli, "-check", path, stdlib); best[i] == 0 || took < best[i] {
					best[i] = took
				}
			}
		}
		return best
	}
	for _, tc := range []struct {
		name  string
		links int
		chain func(n int) string
	}{
		{"integer literals", 1000, func(n int) string {
			return inMain("let x: i32 = 1" + strings.Repeat(" + 1", n) + ";")
		}},
		{"integer literals beside a name", 1000, func(n int) string {
			return inMain("let x: i32 = y" + strings.Repeat(" + 1", n) + ";")
		}},
		{"integer literals into i64", 1000, func(n int) string {
			return inMain("let x: i64 = 1" + strings.Repeat(" * 1", n) + ";")
		}},
		{"integer literals into f64", 1000, func(n int) string {
			return inMain("let x: f64 = 1" + strings.Repeat(" + 1", n) + ";")
		}},
		{"names", 1000, func(n int) string {
			return inMain("let x: i32 = y" + strings.Repeat(" + y", n) + ";")
		}},
		{"terms of a name and a literal", 1000, func(n int) string {
			return inMain("let x: i32 = (y ^ 1)" + strings.Repeat(" + (y ^ 1)", n) + ";")
		}},
		{"negations", 1000, func(n int) string {
			return inMain("let x: i32 = " + strings.Repeat("-", n) + "1;")
		}},
		{"negations of a name", 1000, func(n int) string {
			return inMain("let x: i32 = " + strings.Repeat("-", n) + "y;")
		}},
		{"parentheses", 600, func(n int) string {
			return inMain("let x: i32 = " + strings.Repeat("(", n) + "y" + strings.Repeat(")", n) + ";")
		}},
		{"casts", 1000, func(n int) string {
			return inMain("let x: i32 = y" + strings.Repeat(" as i32", n) + ";")
		}},
		{"names of no written type", 1000, func(n int) string {
			return "import \"std/process\";\n" + inMain("let k = process.arguments().len(); let x = k"+strings.Repeat(" + k", n)+";")
		}},
		{"names of no written type into i32", 1000, func(n int) string {
			return "import \"std/process\";\n" + inMain("let k = process.arguments().len(); let x: i32 = k"+strings.Repeat(" + k", n)+";")
		}},
		{"names and literals", 1000, func(n int) string {
			return "import \"std/process\";\n" + inMain("let k = process.arguments().len(); let x: i32 = k"+strings.Repeat(" + 1 + k", n/2)+";")
		}},
		{"floats and literals", 1000, func(n int) string {
			return "import \"std/process\";\n" + inMain("let f = process.arguments().len() as f64; let x = f"+strings.Repeat(" * 2.0 + f", n/2)+";")
		}},
		{"integer literals beside a float local", 1000, func(n int) string {
			return inMain("let f = 1.5; let x = f" + strings.Repeat(" + 1", n) + ";")
		}},
		{"integer literals beside a generic call", 1000, func(n int) string {
			return "function same[T](v: T): T { v }\n" +
				inMain("let f = 1.5; let x = same(f)"+strings.Repeat(" + 1", n)+";")
		}},
		{"generic calls that a lambda settles", 100, func(n int) string {
			return "enum Opt[T] { Yes(T), No }\nfunction or[T](a: Opt[T], f: () => T): T { match a { Yes(v) => v, No => f() } }\n" +
				inMain("let x: f32 = or(No, () => 4)"+strings.Repeat(" + or(No, () => 4)", n)+";")
		}},
		{"terms of two literals", 1000, func(n int) string {
			return inMain("let x: i32 = (1 ^ 1)" + strings.Repeat(" + (1 ^ 1)", n) + ";")
		}},
		{"elements that are structs", 500, func(n int) string {
			return "struct P { a: i32, b: string }\n" + inMain("let x = [P { a: 0, b: \"s\" }"+strings.Repeat(", P { a: 1, b: \"s\" }", n)+"];")
		}},
		{"elements that are generic structs", 500, func(n int) string {
			return "struct Q[T] { a: T, b: string }\n" + inMain("let x = [Q { a: 0, b: \"s\" }"+strings.Repeat(", Q { a: 1, b: \"s\" }", n)+"];")
		}},
		{"elements that are tuples", 500, func(n int) string {
			return inMain("let x = [(0, \"s\")" + strings.Repeat(", (1, \"s\")", n) + "];")
		}},
		{"right-nested integer literals", 300, func(n int) string {
			return inMain("let x: i32 = " + strings.Repeat("1 + (", n) + "1" + strings.Repeat(")", n) + ";")
		}},
		{"nested calls of a function that gives its argument", 100, func(n int) string {
			return "function same(s: string): string { s }\n" +
				inMain("let s = "+strings.Repeat("same(", n)+"\"a\""+strings.Repeat(")", n)+";")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The time above a program with no chain, so the start of the
			// compiler does not hide a square law.
			times := fastest(t, tc.chain(0), tc.chain(tc.links), tc.chain(4*tc.links))
			base := times[0]
			short := max(times[1]-base, time.Millisecond)
			long := times[2] - base
			t.Logf("no links: %v, %d links: +%v, %d links: +%v", base, tc.links, short, 4*tc.links, long)
			// Four times the length gives 4 for a linear time, 8 for the
			// power 1.5 and 16 for a square law.
			if long > 8*short {
				t.Errorf("%d links take %v and %d links take %v: the time grows faster than the length", tc.links, short, 4*tc.links, long)
			}
		})
	}
}

// The ownership check reads the loans of each operand of a call one time. When
// two reads of an operand each walk the calls below it, each call doubles the
// time, and 26 calls take 25 seconds or more (#22170).
func TestSelfHostNestedCallsCheckOneTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	const calls = 26
	for name, value := range map[string]string{
		"chain of a method":    `wrap("a")` + strings.Repeat(".me()", calls),
		"nest of a function":   strings.Repeat("ident(", calls) + `wrap("a")` + strings.Repeat(")", calls),
		"chain of two methods": `wrap("a")` + strings.Repeat(".same().me()", calls/2),
	} {
		t.Run(name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "calls.fern")
			prog := `struct Box[T] { v: T }
function (self: Box[T]) me(): Box[T] { self }
function (self: Box[T]) same(): Box[T] { let Some(b) = Some(self) else { return self; }; b }
function wrap[T](v: T): Box[T] { Box { v: v } }
function ident[T](v: T): T { v }
function main(): i32 { let b = ` + value + `; b.v.len() }
`
			if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
				t.Fatal(err)
			}
			if took := compilerTime(t, cli, "-check", src, stdlib); took > 5*time.Second {
				t.Errorf("%d calls take %v", calls, took)
			}
		})
	}
}
