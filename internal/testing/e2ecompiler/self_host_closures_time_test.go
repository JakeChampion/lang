package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The time to compile closures of one function type must grow with their
// count, not with the square of the count. Each closure has its own
// environment type, and each function that takes the function type reads the
// row of each closure. Four times the closures may take eight times the time.
func TestSelfHostClosuresOfOneTypeCompileInLinearTime(t *testing.T) {
	const takers = 400
	program := func(closures int) string {
		var b strings.Builder
		for j := range takers {
			fmt.Fprintf(&b, "function g%d(f: (i32) => i32): i32 { return f(%d); }\n", j, j)
		}
		b.WriteString("function main(): i32 {\n  let t = 0;\n")
		for i := range closures {
			fmt.Fprintf(&b, "  let k%d = %d; t = t + g%d((x: i32): i32 => x + k%d);\n", i, i, i%takers, i)
		}
		b.WriteString("  return t % 7;\n}\n")
		return b.String()
	}
	const closures = 400
	short, long, over := compileGrowth(t, program, closures, 8)
	// Four times the count gives 4 for a linear time and 16 for a square law.
	if over {
		t.Errorf("%d closures take %v and %d closures take %v: the time grows faster than the count", closures, short, 4*closures, long)
	}
}

// The time to compile a program with N concrete types of one `dyn` trait must
// grow with N, not with the square of N. Each type has an impl, a coercion
// to the `dyn` type and a call through it.
func TestSelfHostConcreteTypesOfOneDynTraitCompileInLinearTime(t *testing.T) {
	program := func(types int) string {
		var b strings.Builder
		b.WriteString("import \"std/process\";\ntrait Sized {\n  function (self: Self) size(): i32;\n}\n")
		b.WriteString("struct Base { v: string[] }\nimpl Sized for Base {\n  function (self: Self) size(): i32 { return self.v.len(); }\n}\n")
		for i := range types {
			fmt.Fprintf(&b, "struct S%d { v: string[] }\nimpl Sized for S%d {\n  function (self: Self) size(): i32 { return self.v.len() + %d; }\n}\n", i, i, i)
		}
		b.WriteString("@noinline\nfunction take(d: dyn Sized): i32 { return d.size(); }\n")
		b.WriteString("@noinline\nfunction make(k: i32): dyn Sized {\n")
		for i := range types {
			fmt.Fprintf(&b, "  if (k == %d) { return S%d { v: process.arguments() }; }\n", i, i)
		}
		b.WriteString("  return Base { v: process.arguments() };\n}\n")
		b.WriteString("function main(): i32 {\n  let t = 0;\n")
		for i := range types {
			fmt.Fprintf(&b, "  t = t + take(make(%d));\n", i)
		}
		b.WriteString("  return t % 7;\n}\n")
		return b.String()
	}
	const types = 200
	short, long, over := compileGrowth(t, program, types, 8)
	if over {
		t.Errorf("%d types take %v and %d types take %v: the time grows faster than the count", types, short, 4*types, long)
	}
}

// The time to compile N functions that each reach a `dyn` type of N concrete
// types must grow with N, not with the square of N. The functions share one
// table of the concrete types (#21262).
func TestSelfHostFunctionsOfOneDynTypeCompileInLinearTime(t *testing.T) {
	for _, c := range []struct{ name, field, size, decl, result, value, use string }{
		{"result", "string[]", "self.v.len()", "", "dyn Sized", "S%[1]d { v: process.arguments() }", "mk%d()"},
		{"nothing to drop", "i32", "self.v", "", "dyn Sized", "S%[1]d { v: process.arguments().len() }", "mk%d()"},
		{"field of one record", "string[]", "self.v.len()", "", "World", "World { item: S%[1]d { v: process.arguments() }, name: \"a\" }", "mk%d().item"},
		{"field of own record", "string[]", "self.v.len()", "struct X%[1]d { a: string[], item: dyn Sized }\n", "X%[1]d", "X%[1]d { a: process.arguments(), item: S%[1]d { v: process.arguments() } }", "mk%d().item"},
	} {
		t.Run(c.name, func(t *testing.T) {
			program := func(types int) string {
				var b, calls strings.Builder
				b.WriteString("import \"std/process\";\ntrait Sized { function (self: Self) size(): i32; }\nstruct World { item: dyn Sized, name: string }\n")
				one := "struct S%[1]d { v: " + c.field + " }\nimpl Sized for S%[1]d { function (self: Self) size(): i32 { return " + c.size + " + %[1]d; } }\n" +
					c.decl + "@noinline\nfunction mk%[1]d(): " + c.result + " { return " + c.value + "; }\n"
				for i := range types {
					fmt.Fprintf(&b, one, i)
					fmt.Fprintf(&calls, "  t += take("+c.use+");\n", i)
				}
				return b.String() + "@noinline\nfunction take(d: dyn Sized): i32 { return d.size(); }\nfunction main(): i32 {\n  let t = 0;\n" +
					calls.String() + "  return t % 7;\n}\n"
			}
			const types = 800
			short, long, over := compileGrowth(t, program, types, 7)
			if over {
				t.Errorf("%d types take %v and %d types take %v: the time grows faster than the count", types, short, 4*types, long)
			}
		})
	}
}

// The time to compile a function that gives away N owned locals must grow
// with N, not with the square of N. The check of each gift reads only the
// later statements that mention the local.
func TestSelfHostOwnedLocalsOfOneFunctionCompileInLinearTime(t *testing.T) {
	program := func(locals int) string {
		var b strings.Builder
		b.WriteString("@noinline\nfunction make(k: i32): string[] {\n  return [\"a\"];\n}\n")
		b.WriteString("@noinline\nfunction take(own v: string[]): i32 {\n  return v.len();\n}\n")
		b.WriteString("function main(): i32 {\n  let t = 0;\n")
		for i := range locals {
			fmt.Fprintf(&b, "  let x%d = make(%d);\n  t = t + take(x%d);\n", i, i, i)
		}
		b.WriteString("  return t % 100;\n}\n")
		return b.String()
	}
	const locals = 350
	short, long, over := compileGrowth(t, program, locals, 8)
	if over {
		t.Errorf("%d locals take %v and %d locals take %v: the time grows faster than the count", locals, short, 4*locals, long)
	}
}

// The time to compile a function that calls different functions must grow
// with the count of the callees, not with the square of the count. Four
// times the callees may take eight times the time.
func TestSelfHostDifferentCalleesCompileInLinearTime(t *testing.T) {
	program := func(callees int) string {
		var b strings.Builder
		for j := range callees {
			fmt.Fprintf(&b, "function h%d(x: i32, y: i32): i32 { return x * 2 + y + %d; }\n", j, j)
		}
		b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let t = process.arguments().len();\n")
		for j := range callees {
			fmt.Fprintf(&b, "  t = h%d(t, %d) %% 1000003;\n", j, j)
		}
		b.WriteString("  print(t);\n  return 0;\n}\n")
		return b.String()
	}
	const callees = 1500
	short, long, over := compileGrowth(t, program, callees, 8)
	if over {
		t.Errorf("%d callees take %v and %d callees take %v: the time grows faster than the count", callees, short, 4*callees, long)
	}
}

// The time to compile a function with N conditional assignments must grow with
// N, not with the square of N. Each arm decides the test after it, so each
// join has a copy.
func TestSelfHostConditionalAssignmentsCompileInLinearTime(t *testing.T) {
	const assignments = 750
	short, long, over := compileGrowth(t, conditionalAssignmentsSrc, assignments, 8)
	if over {
		t.Errorf("%d assignments take %v and %d assignments take %v: the time grows faster than the count", assignments, short, 4*assignments, long)
	}
}

// The time to compile a function with N locals that are live across N `if`
// statements must grow with less than the square of N. A scope for each later
// statement, or a list of the live locals at each block, gives the square.
func TestSelfHostLiveLocalsAcrossTestsCompileInLessThanSquareTime(t *testing.T) {
	program := func(locals int) string {
		var b strings.Builder
		b.WriteString("import \"std/process\";\n\n@noinline\nfunction h(x: i32): i32 { return x * 3; }\nfunction main(): i32 {\n  let t = process.arguments().len() as i32;\n")
		for i := range locals {
			fmt.Fprintf(&b, "  let v%d = h(t);\n", i)
		}
		for i := range locals {
			fmt.Fprintf(&b, "  if (v%[1]d > 3) { t = t ^ %[1]d; }\n", i)
		}
		b.WriteString("  return t & 63;\n}\n")
		return b.String()
	}
	const locals = 1000
	short, long, over := compileGrowth(t, program, locals, 8)
	if over {
		t.Errorf("%d locals take %v and %d locals take %v: the time grows too fast", locals, short, 4*locals, long)
	}
}

// The time to compile a function that reads N optional results must grow with
// N, not with the square of N. Each inlined call leaves a join of constant
// tags to split.
func TestSelfHostOptionalResultsCompileInLinearTime(t *testing.T) {
	program := func(reads int) string {
		return "import \"std/process\";\n\n@noinline\nfunction seed(): i32 { return process.arguments().len(); }\n" +
			"function f(t: i32): Option[i32] {\n  if (t % 3 == 0) { return None; }\n  return Some(t % 7);\n}\n" +
			"function main(): i32 {\n  let t = seed();\n" +
			strings.Repeat("  if let Some(v) = f(t) { t += v; }\n", reads) +
			"  return t % 100;\n}\n"
	}
	const reads = 250
	short, long, over := compileGrowth(t, program, reads, 8)
	if over {
		t.Errorf("%d reads take %v and %d reads take %v: the time grows faster than the count", reads, short, 4*reads, long)
	}
}

// The time to compile a chain of N `&&` tests must grow with N, not with the
// square of N. The false edge of each test goes through N blocks that only
// jump.
func TestSelfHostAndChainCompilesInLinearTime(t *testing.T) {
	program := func(tests int) string {
		var b strings.Builder
		for j := range 2 {
			fmt.Fprintf(&b, "@noinline\nfunction f%d(a: i32): bool {\n  return a != -1", j)
			for i := range tests {
				fmt.Fprintf(&b, " && a != %d", i)
			}
			b.WriteString(";\n}\n")
		}
		b.WriteString("function main(): i32 { return if (f0(3) && f1(3)) { 1 } else { 0 }; }\n")
		return b.String()
	}
	const tests = 1000
	short, long, over := compileGrowth(t, program, tests, 8)
	if over {
		t.Errorf("%d tests take %v and %d tests take %v: the time grows faster than the count", tests, short, 4*tests, long)
	}
}

// The time to compile a match with N constant arms, or a function with N
// defers, must grow with N, not with the square of N. The arms make a chain of
// N joins, and the compiler makes one join of it.
func TestSelfHostConstantArmsAndDefersCompileInLinearTime(t *testing.T) {
	const items = 2000
	for _, c := range []struct {
		name    string
		program func(n int) string
	}{
		{"constant-arms", func(n int) string {
			var b strings.Builder
			b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let t = 0;\n  match (process.arguments().len()) {\n")
			for i := range n {
				fmt.Fprintf(&b, "    %d => { t = %d; },\n", i, 3*i)
			}
			b.WriteString("    _ => { t = 1; }\n  }\n  return t & 1;\n}\n")
			return b.String()
		}},
		{"defers", func(n int) string {
			return "function d(k: i32): i32 {\n  let a: i32[] = [k];\n" +
				strings.Repeat("  defer print(a.len());\n", n) +
				"  return a[0];\n}\nimport \"std/process\";\nfunction main(): i32 { return d(process.arguments().len()) & 1; }\n"
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			short, long, over := compileGrowth(t, c.program, items, 7)
			// A square law gives 16. The live rows keep a small square part.
			if over {
				t.Errorf("%d items take %v and %d items take %v: the time grows faster than the count", items, short, 4*items, long)
			}
		})
	}
}

// The time to compile a map literal of N entries must grow with N, not with the
// square of N. A map literal is a chain of N calls, and the receiver of each
// call is the rest of the chain (#21646, #21951, #22015).
func TestSelfHostMapEntriesCompileInLinearTime(t *testing.T) {
	// The time of the entries must be large beside the start of the compiler.
	// The parser refuses a written chain of 2500 calls.
	for _, tc := range []struct {
		name, head, entry, tail string
		entries                 int
	}{
		{"literal", "Map {\n    \"none\": 0,\n", "    \"key%d\": %d,\n", "  };\n", 1800},
		{"first entry open", "Map {\n    \"none\": None,\n", "    \"key%d\": Some(%d),\n", "  };\n", 1800},
		{"nested", "Map {\n    \"none\": Map { 0: 0 },\n", "    \"key%d\": Map { %d: 1 },\n", "  };\n", 1800},
		{"first entry generic", "Map {\n    \"none\": same(0),\n", "    \"key%d\": %d,\n", "  };\n", 1800},
		{"generic", "Map {\n    \"none\": 0,\n", "    \"key%d\": same(%d),\n", "  };\n", 1800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program := func(entries int) string {
				var b strings.Builder
				b.WriteString("import \"core/map\";\nfunction same[T](a: T): T { return a; }\nfunction main(): i32 {\n  let m = " + tc.head)
				for i := range entries {
					fmt.Fprintf(&b, tc.entry, i, i)
				}
				b.WriteString(tc.tail + "  return m.len();\n}\n")
				return b.String()
			}
			short, long, over := compileGrowth(t, program, tc.entries, 7)
			if over {
				t.Errorf("%d entries take %v and %d entries take %v: the time grows faster than the count", tc.entries, short, 4*tc.entries, long)
			}
		})
	}
}

// The time to check a chain of N calls with lambdas must grow with N, not with
// the square of N. The literal pass seeds the lambdas of a receiver one time.
func TestSelfHostLambdaChainsCheckInLinearTime(t *testing.T) {
	// The parser refuses a written chain of 2500 calls.
	const limit = 7
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	src := filepath.Join(t.TempDir(), "chain.fern")
	for _, tc := range []struct {
		name, head, link, tail string
		links                  int
	}{
		{"method", "[1, 2]", "\n    .map((x: i32): i32 => x + %d)", ";\n", 500},
		{"element", "[[1]]", "\n    .map((x: i32[]): i32[][] => [x.append(%d)])[0]", ";\n", 300},
		{"map literal", "Map {\n    -1: (x: i32): i32 => x,\n", "    %d: (x: i32): i32 => x,\n", "  };\n", 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, short, long, over := growthTimes(limit, func(i int) time.Duration {
				var b strings.Builder
				b.WriteString("import \"core/map\";\nimport \"std/array\";\nfunction main(): i32 {\n  let m = " + tc.head)
				for k := range []int{0, tc.links, 4 * tc.links}[i] {
					fmt.Fprintf(&b, tc.link, k)
				}
				b.WriteString(tc.tail + "  return m.len();\n}\n")
				if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
					t.Fatal(err)
				}
				return compilerTime(t, cli, "-check", src, stdlib)
			})
			t.Logf("no links: %v, %d links: +%v, %d links: +%v", base, tc.links, short, 4*tc.links, long)
			if over {
				t.Errorf("%d links take %v and %d links take %v: the time grows faster than the count", tc.links, short, 4*tc.links, long)
			}
		})
	}
}

// The time to check a literal of N value blocks with generic calls must grow
// with N, not with the square of N. The walk of each block records a place, and
// it must not copy the groups of the blocks before it (#22126).
func TestSelfHostGenericValueBlocksCheckInLinearTime(t *testing.T) {
	const blocks, limit = 3600, 7
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	src := filepath.Join(t.TempDir(), "blocks.fern")
	for _, tc := range []struct{ name, first, block string }{
		{"if", "x", "if x > 1 { same(%d) } else { same(2) }"},
		{"match", "x", "match x { 1 => same(%d), _ => same(2) }"},
		{"tuple", "(x, 1)", "(if x > 1 { same(%d) } else { same(2) }, 1)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, short, long, over := growthTimes(limit, func(i int) time.Duration {
				var b strings.Builder
				b.WriteString("function same[T](a: T): T { return a; }\nfunction main(): i32 {\n  let x: u64 = 5;\n  let xs = [" + tc.first)
				for i := range []int{0, blocks, 4 * blocks}[i] {
					fmt.Fprintf(&b, ",\n    "+tc.block, i)
				}
				b.WriteString("];\n  return xs.len();\n}\n")
				if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
					t.Fatal(err)
				}
				return compilerTime(t, cli, "-check", src, stdlib)
			})
			t.Logf("no blocks: %v, %d blocks: +%v, %d blocks: +%v", base, blocks, short, 4*blocks, long)
			if over {
				t.Errorf("%d blocks take %v and %d blocks take %v: the time grows faster than the count", blocks, short, 4*blocks, long)
			}
		})
	}
}

// A chain of method calls that starts at an open number must take about the same
// time as one that starts at a string. The literal pass asks for the type of the
// chain at each call, so it must find the answers for the shorter chains (#22211).
func TestSelfHostOpenNumberMethodChainChecksFast(t *testing.T) {
	const calls, limit = 800, 4
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	src := filepath.Join(t.TempDir(), "chain.fern")
	check := func(value string) time.Duration {
		program := "struct Box[T] { v: T }\nfunction (self: Box[T]) me(): Box[T] { Box { v: self.v } }\nfunction main(): i32 {\n  let b = Box { v: " + value + " }" + strings.Repeat(".me()", calls) + ";\n  0\n}\n"
		if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
			t.Fatal(err)
		}
		return compilerTime(t, cli, "-check", src, stdlib)
	}
	var typed, open time.Duration
	for range 3 {
		typed, open = check(`"a"`), check("7")
		t.Logf("%d calls: %v from a string, %v from a number", calls, typed, open)
		if open <= limit*typed {
			return
		}
	}
	t.Errorf("a chain of %d calls takes %v from a string and %v from a number", calls, typed, open)
}

// The time to report N errors must grow with N, not with the square of N. The
// errors of a chain of calls go through each level, and each error quotes its
// source line (#22131).
func TestSelfHostErrorsReportInLinearTime(t *testing.T) {
	const errors, limit = 14400, 7
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	src := filepath.Join(t.TempDir(), "errors.fern")
	base, short, long, over := growthTimes(limit, func(i int) time.Duration {
		count := []int{0, errors, 4 * errors}[i]
		var b strings.Builder
		b.WriteString("import \"core/map\";\nfunction main(): i32 {\n  let m = Map {\n    \"none\": \"s\",\n")
		for i := range count {
			fmt.Fprintf(&b, "    \"key%d\": %d,\n", i, i)
		}
		b.WriteString("  };\n  return m.len();\n}\n")
		if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(cli, "-check", src, stdlib)
		out, _ := cmd.CombinedOutput()
		if got := strings.Count(string(out), "error[E045]"); got != count {
			t.Fatalf("%d entries give %d E045 errors:\n%.600s", count, got, out)
		}
		if count > 0 && !strings.Contains(string(out), fmt.Sprintf("\"key%d\": %d,\n", count-1, count-1)) {
			t.Fatalf("the last error does not quote its line:\n%.600s", out[max(0, len(out)-600):])
		}
		return cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	})
	t.Logf("no errors: %v, %d errors: +%v, %d errors: +%v", base, errors, short, 4*errors, long)
	if over {
		t.Errorf("%d errors take %v and %d errors take %v: the time grows faster than the count", errors, short, 4*errors, long)
	}
}

// A map literal of generic calls that do not fit is refused in a small multiple
// of the time of a literal of numbers. The entries have no join, and the search
// for one must not start again at each entry (#22015).
func TestSelfHostRefusedGenericMapEntriesCheckFast(t *testing.T) {
	const entries, limit = 3600, 8
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	check := func(value string) time.Duration {
		var b strings.Builder
		b.WriteString("import \"core/map\";\nfunction same[T](a: T): T { return a; }\nfunction main(): i32 {\n  let m = Map {\n    \"none\": \"s\",\n")
		for i := range entries {
			fmt.Fprintf(&b, "    \"key%d\": "+value+",\n", i, i)
		}
		b.WriteString("  };\n  return m.len();\n}\n")
		src := filepath.Join(t.TempDir(), "refused.fern")
		if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(cli, "-check", src, stdlib)
		out, _ := cmd.CombinedOutput()
		if got := strings.Count(string(out), "error[E045]"); got != entries {
			t.Fatalf("%d entries give %d E045 errors:\n%.600s", entries, got, out)
		}
		return cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	}
	number, generic := check("%d"), check("same(%d)")
	t.Logf("%d entries: numbers %v, generic calls %v", entries, number, generic)
	if generic > limit*number {
		t.Errorf("%d generic calls take %v and %d numbers take %v, over %d times", entries, generic, entries, number, limit)
	}
}

// The memo of the checker compares two calls by address first, and then reads
// no more of the chain (#21903). The limit is a multiple of the time of the
// program with no calls, because a shorter chain takes too little to measure.
func TestSelfHostMethodChainCompilesFast(t *testing.T) {
	// The parser refuses a written chain of 2500 calls.
	const calls, limit = 2400, 8
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	compile := func(calls int) time.Duration {
		var b strings.Builder
		b.WriteString("import \"core/map\";\nfunction main(): i32 {\n  let m = Map { \"none\": 0 }")
		for i := range calls {
			fmt.Fprintf(&b, "\n    .insert(\"key%d\", %d)", i, i)
		}
		b.WriteString(";\n  return m.len();\n}\n")
		src := filepath.Join(dir, "chain.fern")
		if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return compilerTime(t, cli, "-target", "x86-64-linux", "-o", filepath.Join(dir, "out"), src, stdlib)
	}
	base, chain := compile(0), compile(calls)
	for range 4 {
		base, chain = min(base, compile(0)), min(chain, compile(calls))
	}
	t.Logf("no calls: %v, %d calls: +%v", base, calls, chain-base)
	if chain-base > limit*base {
		t.Errorf("%d calls take %v, more than %d times the %v of a program with no calls", calls, chain-base, limit, base)
	}
}

// The time to compile N instances of a generic function with a bound must grow
// with N, not with the square of N. Each instance is for a struct with an impl
// of its own (#21683).
func TestSelfHostBoundInstancesCompileInLinearTime(t *testing.T) {
	program := func(structs int) string {
		var b strings.Builder
		b.WriteString("trait T { function (self: Self) v(): i32; }\n")
		for i := range structs {
			fmt.Fprintf(&b, "struct S%d { a: i32 }\nimpl T for S%d { function (self: Self) v(): i32 { return self.a; } }\n", i, i)
		}
		b.WriteString("function g[X: T](x: X): i32 { return x.v(); }\nfunction main(): i32 {\n  let t = 0;\n")
		for i := range structs {
			fmt.Fprintf(&b, "  t = t ^ g(S%d { a: %d });\n", i, i)
		}
		b.WriteString("  return t & 1;\n}\n")
		return b.String()
	}
	const structs = 2000
	short, long, over := compileGrowth(t, program, structs, 8)
	if over {
		t.Errorf("%d instances take %v and %d instances take %v: the time grows faster than the count", structs, short, 4*structs, long)
	}
}

// The time to compile a function that matches N results of a call must grow
// with N, not with the square of N. The call is not inlined, so each match
// gets blocks for the variants of its result, and a block that joins them.
func TestSelfHostMatchedResultsCompileInLinearTime(t *testing.T) {
	program := func(matches int) string {
		return "@noinline\nfunction g(k: i32): Option[string] { return if (k > 0) { Some(\"a\") } else { None }; }\n" +
			"function main(): i32 {\n  let t = 0;\n" +
			strings.Repeat("  match (g(t)) { Some(s) => { t = t ^ s.len(); }, None => { t = t + 1; } }\n", matches) +
			"  return t & 1;\n}\n"
	}
	const matches = 1000
	short, long, over := compileGrowth(t, program, matches, 8)
	if over {
		t.Errorf("%d matches take %v and %d matches take %v: the time grows faster than the count", matches, short, 4*matches, long)
	}
}

// The time to compile a function that reads N instances of a generic enum must
// grow with N, not with the square of N (#21693).
func TestSelfHostEnumInstancesCompileInLinearTime(t *testing.T) {
	program := func(instances int) string {
		var b, reads strings.Builder
		for i := range instances {
			fmt.Fprintf(&b, "struct S%d { a: i32 }\nfunction o%d(): Option[S%d] { return Some(S%d { a: %d }); }\n", i, i, i, i, i)
			fmt.Fprintf(&reads, "  if let Some(v) = o%d() { t = t ^ v.a; }\n", i)
		}
		return b.String() + "function main(): i32 {\n  let t = 0;\n" + reads.String() + "  return t & 1;\n}\n"
	}
	const instances = 1000
	short, long, over := compileGrowth(t, program, instances, 9)
	if over {
		t.Errorf("%d instances take %v and %d instances take %v: the time grows faster than the count", instances, short, 4*instances, long)
	}
}

// The time to compile an array of N closures that read a literal local must grow
// with N, not with the square of N.
func TestSelfHostArrayOfClosuresCompilesInLinearTime(t *testing.T) {
	program := func(closures int) string {
		var b strings.Builder
		b.WriteString("function main(): i32 {\n  let k = 1;\n  let fs = [\n    (x: i32) => x + k,\n")
		for i := range closures {
			fmt.Fprintf(&b, "    (x: i32) => x + k + %d,\n", i)
		}
		b.WriteString("  ];\n  return fs.len() & 1;\n}\n")
		return b.String()
	}
	const closures = 500
	short, long, over := compileGrowth(t, program, closures, 8)
	if over {
		t.Errorf("%d closures take %v and %d closures take %v: the time grows faster than the count", closures, short, 4*closures, long)
	}
}

// The time to compile a function that changes one array N times must grow with
// N, not with the square of N. Each change reads the result of the one before.
func TestSelfHostArrayUpdatesCompileInLinearTime(t *testing.T) {
	for name, update := range map[string]string{
		"append": "  xs = xs.append(k + %d);\n",
		"with":   "  xs = xs.with(0, k + %d);\n",
	} {
		t.Run(name, func(t *testing.T) {
			program := func(updates int) string {
				var b strings.Builder
				b.WriteString("@noinline\nfunction pick(k: i32, xs: i32[]): i32 {\n")
				for i := range updates {
					fmt.Fprintf(&b, update, i)
				}
				b.WriteString("  return xs[0] + xs.len();\n}\n")
				b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  return pick(process.arguments().len(), [1, 2]) % 100;\n}\n")
				return b.String()
			}
			const updates = 500
			short, long, over := compileGrowth(t, program, updates, 8)
			if over {
				t.Errorf("%d updates take %v and %d updates take %v: the time grows faster than the count", updates, short, 4*updates, long)
			}
		})
	}
}

// The time to compile a match value with N literal arms must grow with N, not
// with the square of N. The arms become one chain of nested branches.
func TestSelfHostLiteralArmsCompileInLinearTime(t *testing.T) {
	program := func(arms int) string {
		var b strings.Builder
		b.WriteString("@noinline\nfunction pick(k: i32): i32 {\n  return match (k) {\n")
		for i := range arms {
			fmt.Fprintf(&b, "    %d => %d,\n", i, i*7)
		}
		b.WriteString("    _ => 1\n  };\n}\nimport \"std/process\";\nfunction main(): i32 {\n  return pick(process.arguments().len()) % 100;\n}\n")
		return b.String()
	}
	const arms = 1000
	short, long, over := compileGrowth(t, program, arms, 8)
	if over {
		t.Errorf("%d arms take %v and %d arms take %v: the time grows faster than the count", arms, short, 4*arms, long)
	}
}

// The time to compile a function that hands on N errors with `?` must not
// grow faster than the square of N. The error arms are blocks that come far
// after their tests.
func TestSelfHostErrorReturnsCompileInSquareTime(t *testing.T) {
	program := func(calls int) string {
		var b strings.Builder
		b.WriteString("@noinline\nfunction g(k: i32): Result[i32, string] {\n  if (k > 9000) { return Err(\"e\"); }\n  return Ok(k);\n}\n")
		b.WriteString("@noinline\nfunction f(k: i32): Result[i32, string] {\n  let t = 0;\n")
		for i := range calls {
			fmt.Fprintf(&b, "  t = t ^ g(k + %d)?;\n", i%7)
		}
		b.WriteString("  return Ok(t);\n}\nimport \"std/process\";\nfunction main(): i32 {\n  return match (f(process.arguments().len())) { Ok(v) => v % 7, Err(_) => 1 };\n}\n")
		return b.String()
	}
	const calls = 200
	short, long, over := compileGrowth(t, program, calls, 16)
	if over {
		t.Errorf("%d calls take %v and %d calls take %v: the time grows faster than the square of the count", calls, short, 4*calls, long)
	}
}

// The time to compile an enum of N variants and a match of N arms must grow
// with N, not with the square of N.
func TestSelfHostEnumVariantsCompileInLinearTime(t *testing.T) {
	const variants = 1000
	short, long, over := compileGrowth(t, enumMatchProgram, variants, 7)
	if over {
		t.Errorf("%d variants take %v and %d variants take %v: the time grows faster than the count", variants, short, 4*variants, long)
	}
}

// The time to compile N comparisons of two values of an enum of N variants must
// grow with N. A comparison does not read each variant.
func TestSelfHostEnumComparisonsCompileInLinearTime(t *testing.T) {
	const variants = 1000
	short, long, over := compileGrowth(t, enumCompareProgram, variants, 7)
	if over {
		t.Errorf("%d comparisons take %v and %d comparisons take %v: the time grows faster than the count", variants, short, 4*variants, long)
	}
}

// enumCompareProgram gives a program with an enum of `variants` variants that
// have no field and two more, and a function with a comparison of two values
// for each of them.
func enumCompareProgram(variants int) string {
	var names, tests strings.Builder
	for i := range variants {
		fmt.Fprintf(&names, "V%d, ", i)
		fmt.Fprintf(&tests, "  if a == b {\n    n = n * 3 + %d;\n  }\n", i)
	}
	return "import \"core/cmp\";\n@derive(cmp.Eq)\nenum E { " + names.String() + "First, Last }\n" +
		"@noinline\nfunction count(a: E, b: E): i32 {\n  let n = 0;\n" + tests.String() + "  return n;\n}\n" +
		"import \"std/process\";\nfunction main(): i32 {\n  return count(if process.arguments().len() > 9 { E.Last } else { E.First }, E.Last) % 7;\n}\n"
}

// The time to check an enum of N variants and a match of N arms must grow with
// N. The arms of the match each make a scope from the one scope.
func TestSelfHostEnumVariantsCheckInLinearTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	const variants = 2000
	var paths []string
	for i, count := range []int{0, variants, 4 * variants} {
		path := filepath.Join(dir, fmt.Sprintf("program%d.fern", i))
		if err := os.WriteFile(path, []byte(enumMatchProgram(count)), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	base, short, long, over := growthTimes(7, func(i int) time.Duration {
		return compilerTime(t, cli, "-check", paths[i], stdlib)
	})
	t.Logf("no items: %v, %d items: +%v, %d items: +%v", base, variants, short, 4*variants, long)
	if over {
		t.Errorf("%d variants take %v and %d variants take %v: the time grows faster than the count", variants, short, 4*variants, long)
	}
}

// enumMatchProgram gives a program with an enum of `variants` variants and a
// match that has an arm for each of them.
func enumMatchProgram(variants int) string {
	var names, arms strings.Builder
	for i := range variants {
		fmt.Fprintf(&names, "V%d(i32), ", i)
		fmt.Fprintf(&arms, "    E.V%d(x) => x + %d,\n", i, i)
	}
	return "enum E { " + names.String() + "Last(i32) }\n" +
		"@noinline\nfunction pick(e: E): i32 {\n  return match (e) {\n" + arms.String() + "    E.Last(x) => x,\n  };\n}\n" +
		"import \"std/process\";\n\nfunction main(): i32 {\n  return pick(E.Last(process.arguments().len())) % 7;\n}\n"
}

// The time to compile a function that makes a record of each of N types must
// grow with N, not with the square of N. A call that takes a record waits for
// the first record of its type, and the reach pass goes on from that call.
func TestSelfHostRecordTypesOfOneFunctionCompileInLinearTime(t *testing.T) {
	program := func(types int) string {
		var b strings.Builder
		for j := range types {
			fmt.Fprintf(&b, "struct Rec%d { a: i32, b: string }\n", j)
			fmt.Fprintf(&b, "@noinline\nfunction h%d(r: Rec%d): i32 { return r.a + r.b.len(); }\n", j, j)
		}
		b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let k = process.arguments().len();\n  let t = 0;\n")
		for j := range types {
			fmt.Fprintf(&b, "  t = t + h%d(Rec%d { a: k, b: \"x\" });\n", j, j)
		}
		b.WriteString("  print(t);\n  return 0;\n}\n")
		return b.String()
	}
	const types = 1000
	short, long, over := compileGrowth(t, program, types, 8)
	t.Logf("%d types: %v, %d types: %v", types, short, 4*types, long)
	if over {
		t.Errorf("%d types take %v and %d types take %v: the time grows faster than the count", types, short, 4*types, long)
	}
}

// The time to compile N types with a method of the same name must grow with N,
// not with the square of N. A call reads only the methods of its receiver.
func TestSelfHostMethodsOfOneNameCompileInLinearTime(t *testing.T) {
	for name, method := range map[string]string{
		"trait":    "impl T for St%[1]d { function (self: Self) g(): i32 { return self.a + %[1]d; } }\n",
		"inherent": "function (s: St%[1]d) g(): i32 { return s.a + %[1]d; }\n",
	} {
		t.Run(name, func(t *testing.T) {
			program := func(types int) string {
				var b strings.Builder
				b.WriteString("trait T { function (self: Self) g(): i32; }\n")
				for j := range types {
					fmt.Fprintf(&b, "struct St%d { a: i32 }\n", j)
					fmt.Fprintf(&b, method, j)
				}
				b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let k = process.arguments().len();\n  let t = 0;\n")
				for j := range types {
					fmt.Fprintf(&b, "  t += St%d { a: k }.g();\n", j)
				}
				b.WriteString("  print(t);\n  return 0;\n}\n")
				return b.String()
			}
			const types = 1000
			short, long, over := compileGrowth(t, program, types, 8)
			t.Logf("%d types: %v, %d types: %v", types, short, 4*types, long)
			if over {
				t.Errorf("%d types take %v and %d types take %v: the time grows faster than the count", types, short, 4*types, long)
			}
		})
	}
}

// The time to compile N structs, each of which holds the one before it, must
// not grow with the cube of N. The drop helper of a type reads each type below
// that type one time, so the square of N stays.
func TestSelfHostNestedStructsDoNotCompileInCubedTime(t *testing.T) {
	program := func(types int) string {
		var b strings.Builder
		b.WriteString("struct Nest0 { a: i32 }\n")
		for j := 1; j <= types; j++ {
			fmt.Fprintf(&b, "struct Nest%d { p: Nest%d, a: i32 }\n", j, j-1)
		}
		fmt.Fprintf(&b, "@noinline\nfunction size(xs: Nest%d[]): i32 { return xs.len(); }\n", types)
		fmt.Fprintf(&b, "function main(): i32 {\n  let xs: Nest%d[] = [];\n  print(size(xs));\n  return 0;\n}\n", types)
		return b.String()
	}
	const types = 750
	short, long, over := compileGrowth(t, program, types, 24)
	t.Logf("%d types: %v, %d types: %v", types, short, 4*types, long)
	if over {
		t.Errorf("%d types take %v and %d types take %v: the time grows with the cube of the count", types, short, 4*types, long)
	}
}

// compileGrowth compiles the programs of no items, of n items and of 4*n
// items. It gives the time that n items add and the time that 4*n items add.
// The time to compile a nest of generic calls must not double with each level.
// With a doubled time, 40 levels do not end.
func TestSelfHostNestedGenericCallsCompileInPolynomialTime(t *testing.T) {
	compileGrowth(t, func(levels int) string {
		return "@noinline\nfunction g[T](a: T, b: i32): T { return if (b > 90000) { a } else { a }; }\n" +
			"@noinline\nfunction f(k: i32): i32 { return " + strings.Repeat("g(", levels) + "k" + strings.Repeat(", 1)", levels) + "; }\n" +
			"import \"std/process\";\n\nfunction main(): i32 { return f(process.arguments().len()) % 7; }\n"
	}, 10, 8)
}

// The time to compile a chain of calls of a generic array method must not
// double with each call.
func TestSelfHostArrayMethodChainCompilesInPolynomialTime(t *testing.T) {
	compileGrowth(t, func(calls int) string {
		return "import \"std/array\";\n@noinline\nfunction f(xs: i32[]): i32 { return xs" +
			strings.Repeat(".map((x: i32): i32 => x ^ 5)", calls) + ".len(); }\n" +
			"function main(): i32 { return f([1, 2, 3]) % 7; }\n"
	}, 10, 8)
}

// The type of a call to a method that has the name of an array, a map or a cell
// method, or its own type parameter, must read the type of its receiver one
// time. With two reads the time doubles with each call.
func TestSelfHostBuilderChainsCompileInPolynomialTime(t *testing.T) {
	const head = "struct B[T] { v: T, n: i32 }\n@noinline\nfunction (self: B[T]) "
	for _, tc := range []struct{ name, method, call string }{
		{"with", "with(k: i32, v: i32): B[T] { B { v: self.v, n: self.n ^ k ^ v } }", ".with(1, 2)"},
		{"append", "append(k: i32): B[T] { B { v: self.v, n: self.n ^ k } }", ".append(1)"},
		{"get", "get(k: i32): B[T] { B { v: self.v, n: self.n ^ k } }", ".get(1)"},
		{"insert", "insert(k: i32, v: i32): B[T] { B { v: self.v, n: self.n ^ k ^ v } }", ".insert(1, 2)"},
		{"type parameter", "pick[U](u: U): B[U] { B { v: u, n: self.n + 1 } }", ".pick(\"x\")"},
		{"append with a type parameter", "append[U](u: U): B[U] { B { v: u, n: self.n + 1 } }", ".append(\"x\")"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			compileGrowth(t, func(calls int) string {
				return head + tc.method + "\nfunction main(): i32 { return B { v: \"a\", n: 1 }" + strings.Repeat(tc.call, calls) + ".n % 7; }\n"
			}, 10, 8)
		})
	}
}

func methodChain(decl, receiver string, calls int) string {
	return "struct " + decl + "\n@noinline\nfunction (self: " + receiver + ") me(): " + receiver + " { self }\n" +
		"function main(): i32 { return Box { v: \"a\" }" + strings.Repeat(".me()", calls) + ".v.len(); }\n"
}

// The check of a chain of calls takes a small multiple of the time of the same
// chain on a struct with no type parameter. The type of a receiver goes up the
// chain, and is not found again from its start at each call (#22182).
func TestSelfHostGenericMethodChainChecksFast(t *testing.T) {
	const calls, limit = 1000, 8
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	path := filepath.Join(t.TempDir(), "chain.fern")
	check := func(decl, receiver string) time.Duration {
		if err := os.WriteFile(path, []byte(methodChain(decl, receiver, calls)), 0o644); err != nil {
			t.Fatal(err)
		}
		return compilerTime(t, cli, "-check", path, stdlib)
	}
	plain, generic := check("Box { v: string }", "Box"), check("Box[T] { v: T }", "Box[T]")
	for range 4 {
		plain, generic = min(plain, check("Box { v: string }", "Box")), min(generic, check("Box[T] { v: T }", "Box[T]"))
	}
	t.Logf("%d calls: plain %v, generic %v", calls, plain, generic)
	if generic > limit*plain {
		t.Errorf("%d calls take %v on a generic struct and %v on a plain one, over %d times", calls, generic, plain, limit)
	}
}

// Each result of the chain borrows from all the results before it, so the
// tables of the lifetimes have the square of N entries. The time to compile
// the chain must not grow with the cube of N.
func TestSelfHostBorrowedResultChainCompilesInSquareTime(t *testing.T) {
	const calls = 500
	short, long, over := compileGrowth(t, func(calls int) string { return methodChain("Box[T] { v: T }", "Box[T]", calls) }, calls, 24)
	if over {
		t.Errorf("%d calls take %v and %d calls take %v: the time grows faster than the square of the count", calls, short, 4*calls, long)
	}
}

// The time to compile a chain of N method calls must not grow with the cube
// of N.
func TestSelfHostMethodChainCompilesInSquareTime(t *testing.T) {
	program := func(calls int) string {
		return "struct P { n: i32 }\n@noinline\nfunction (self: P) add(k: i32): P { return P { n: self.n ^ k }; }\n" +
			"@noinline\nfunction f(k: i32): i32 { return P { n: k }" + strings.Repeat(".add(3)", calls) + ".n; }\n" +
			"import \"std/process\";\n\nfunction main(): i32 { return f(process.arguments().len()) % 7; }\n"
	}
	const calls = 100
	short, long, over := compileGrowth(t, program, calls, 32)
	if over {
		t.Errorf("%d calls take %v and %d calls take %v: the time grows faster than the square of the count", calls, short, 4*calls, long)
	}
}

// The time to compile a chain of N `else if` arms must not grow with the
// square of N. The rest of the chain is one statement of each `else` block.
func TestSelfHostElseIfChainCompilesInLinearTime(t *testing.T) {
	program := func(arms int) string {
		var b strings.Builder
		b.WriteString("@noinline\nfunction f(k: i32): i32 {\n  let t = 0;\n  if (k == -1) { t = 1; }")
		for i := range arms {
			fmt.Fprintf(&b, " else if (k == %d) { t = %s%d; }", i*3, strings.Repeat("k ^ ", 30), i)
		}
		b.WriteString("\n  return t;\n}\nimport \"std/process\";\nfunction main(): i32 { return f(process.arguments().len()) % 7; }\n")
		return b.String()
	}
	const arms = 500
	short, long, over := compileGrowth(t, program, arms, 8)
	if over {
		t.Errorf("%d arms take %v and %d arms take %v: the time grows faster than the count", arms, short, 4*arms, long)
	}
}

// The time to compile nested literals must not multiply with each level. A
// factor of 2 for each level takes more than 10 s at 20 levels.
func TestSelfHostNestedLiteralsCompileInPolynomialTime(t *testing.T) {
	for _, nest := range []struct{ name, open, inner, close string }{
		{"array", "[k, ", "3", "].len()"},
		{"struct", "B { v: ", "k", " }.v"},
		{"index", "[1, 2, 3][(", "0", ") & 1]"},
		{"constructor", "Some(", "3", ").unwrap_or(1)"},
		{"branch in a payload", "un(Some(if k > 1 { ", "3", " } else { 2 }), 1)"},
		{"call in a payload", "un(Some(id(", "3", ")), 1)"},
		{"struct in a call", "ub(B { v: ", "3", " })"},
		{"array in a call", "first([", "3", "])"},
		{"named variant in a call", "uw(W { v: ", "3", " }, 1)"},
	} {
		t.Run(nest.name, func(t *testing.T) {
			_, long, _ := compileGrowth(t, func(levels int) string {
				return "import \"std/option\";\nstruct B[T] { v: T }\nfunction un[T](x: Option[T], d: T): T { return x.unwrap_or(d); }\n" +
					"enum N[T] { W { v: T }, Z }\nfunction uw[T](x: N[T], d: T): T { if let W { v } = x { return v; } return d; }\n" +
					"function id[T](x: T): T { return x; }\nfunction ub[T](x: B[T]): T { return x.v; }\nfunction first[T](x: T[]): T { return x[0]; }\n@noinline\nfunction f(k: i32): i32 { return " +
					strings.Repeat(nest.open, levels) + nest.inner + strings.Repeat(nest.close, levels) + "; }\n" +
					"import \"std/process\";\n\nfunction main(): i32 { return f(process.arguments().len()) % 7; }\n"
			}, 5, 8)
			if long > 2*time.Second {
				t.Errorf("20 levels take %v", long)
			}
		})
	}
}

// The time to compile N tests of an enum of N variants must grow with N. No
// test can read all the variants of the enum again.
func TestSelfHostVariantTestsCompileInLinearTime(t *testing.T) {
	program := func(variants int) string {
		var decl, body strings.Builder
		for i := range variants {
			fmt.Fprintf(&decl, "  V%d(i32),\n", i)
			fmt.Fprintf(&body, "  if let V%d(x) = E.V%d(k) { t = t ^ x; }\n", i, i)
		}
		return "enum E {\n  Z,\n" + decl.String() + "}\nimport \"std/process\";\nfunction main(): i32 {\n  let k = process.arguments().len();\n  let t = 0;\n" + body.String() + "  return t % 7;\n}\n"
	}
	const variants = 1000
	short, long, over := compileGrowth(t, program, variants, 11)
	// A read of each variant at each test gives 16.
	if over {
		t.Errorf("%d variants take %v and %d variants take %v: the time grows faster than the count", variants, short, 4*variants, long)
	}
}

// The time to compile a function with N loops must grow with N, not with the
// square of N. A loop can change only the locals that it writes, so its header
// has no phi for the other locals of the function.
func TestSelfHostLoopsOfOneFunctionCompileInLinearTime(t *testing.T) {
	for _, c := range []struct{ name, loop string }{
		{"while", "  let w%[1]d = 0;\n  while (w%[1]d < k) { t = t ^ w%[1]d; w%[1]d = w%[1]d + 1; }\n"},
		{"for", "  for w%[1]d in 0..k { t = t ^ w%[1]d; }\n"},
		{"one array and its length", "  let w%[1]d = 0;\n  while (w%[1]d < k) { t = t ^ xs[w%[1]d].len(); w%[1]d = w%[1]d + 1; }\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			program := func(loops int) string {
				var b strings.Builder
				b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let xs = process.arguments();\n  let k = xs.len();\n  let t = 0;\n")
				for i := range loops {
					fmt.Fprintf(&b, c.loop, i)
				}
				b.WriteString("  return t % 7;\n}\n")
				return b.String()
			}
			const loops = 1000
			short, long, over := compileGrowth(t, program, loops, 7)
			// The bit sets of the liveness passes still have one bit for each block
			// and value. A phi for each local at each loop gives 13.
			if over {
				t.Errorf("%d loops take %v and %d loops take %v: the time grows faster than the count", loops, short, 4*loops, long)
			}
		})
	}
}

// The time to compile nested lambdas must not multiply with each level. The
// first reader of a lambda body must keep its answer for the next one.
func TestSelfHostNestedLambdasCompileInPolynomialTime(t *testing.T) {
	for _, nest := range []struct{ name, open, close string }{
		{"map", "[1].map((x: i32): i32 => ", ")[0]"},
		{"negated map", "-[1].map((x: i32): i32 => ", ")[0]"},
		{"tuple field", "two((x: i32): i32 => ", ").0"},
		{"tuple read", "(gr((x: i32): i32 => ", "), 1).0"},
		{"last part of a tuple", "(1, gr((x: i32): i32 => ", ")).1"},
		{"filter chain", "[1].filter((x: i32): bool => x > 0).map((x: i32): i32 => ", " + 1)[0]"},
		{"local", "ap((x: i32): i32 => { let y = ", "; return y; })"},
		{"generic result", "gr((x: i32): i32 => { let y = ", "; return y; })"},
		{"generic method", "B { v: 1 }.app((x: i32): i32 => { let y = ", "; return y; })"},
		{"assignment", "gr((x: i32): i32 => { let y = 0; y = ", "; return y; })"},
		{"fold", "[1, 2].fold(0, (a: i32, x: i32): i32 => a + ", ")"},
		{"condition", "gr((x: i32): i32 => { if (", " > 0) { return 1; } return 2; })"},
		{"if statement", "gr((x: i32): i32 => { let y = 0; if (", " > 0) { y = 1; } else { y = 2; } return y; })"},
		{"match statement", "gr((x: i32): i32 => { let y = 0; match (Some(", ")) { Some(v) => { y = v; }, None => { y = 2; } } return y; })"},
		{"if value", "gr((x: i32): i32 => { if (x > 0) { ", " } else { 2 } })"},
		{"match value", "gr((x: i32): i32 => { match (Some(x)) { Some(v) => { ", " }, None => { 2 } } })"},
		{"match return", "gr((x: i32): i32 => { match (Some(x)) { Some(v) => { return ", "; }, None => { return 2; } } })"},
	} {
		t.Run(nest.name, func(t *testing.T) {
			_, long, _ := compileGrowth(t, func(levels int) string {
				return "import \"std/array\";\nimport \"std/option\";\nstruct B[T] { v: T }\n" +
					"function (b: B[T]) app[U](f: (T) => U): U { return f(b.v); }\n" +
					"@noinline\nfunction ap(f: (i32) => i32): i32 { return f(2); }\n" +
					"function gr[R](f: (i32) => R): R { return f(1); }\n" +
					"function two[R](f: (i32) => R): (R, R) { return (f(1), f(2)); }\n" +
					"function main(): i32 { return (" +
					strings.Repeat(nest.open, levels) + "3" + strings.Repeat(nest.close, levels) + ") % 7; }\n"
			}, 5, 8)
			if long > 2*time.Second {
				t.Errorf("20 levels take %v", long)
			}
		})
	}
}

// The ownership checks ask when the loan of each lambda ends, and the lift
// replaces one binding at a time.
func TestSelfHostLocalLambdasCompileInLinearTime(t *testing.T) {
	short, long, over := compileGrowth(t, func(lambdas int) string {
		var b strings.Builder
		b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let k = process.arguments().len();\n  let t = 0;\n")
		for i := range lambdas {
			fmt.Fprintf(&b, "  let g%d = (x: i32): i32 => x + k + %d;\n  t = t ^ g%d(k);\n", i, i, i)
		}
		b.WriteString("  return t % 7;\n}\n")
		return b.String()
	}, 1000, 12)
	if over {
		t.Errorf("4000 lambdas take %v, more than 12 times the %v that 1000 take", long, short)
	}
}

func compileGrowth(t *testing.T, program func(int) string, n, limit int) (short, long time.Duration, over bool) {
	t.Helper()
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	var paths []string
	for i, count := range []int{0, n, 4 * n} {
		path := filepath.Join(dir, fmt.Sprintf("program%d.fern", i))
		if err := os.WriteFile(path, []byte(program(count)), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	base, short, long, over := growthTimes(limit, func(i int) time.Duration {
		return compilerTime(t, cli, "-target", "x86-64-linux", "-o", out, paths[i], stdlib)
	})
	t.Logf("no items: %v, %d items: +%v, %d items: +%v", base, n, short, 4*n, long)
	return short, long, over
}

// The time to compile a function with N loops that read or write an array must
// grow with N. The end of each loop gives a fact about the count, and each
// write loop starts with the array of the loop before it. The proof of a later
// index must not search all the facts, or all the loops, at each step.
func TestSelfHostIndexesAfterManyLoopsCompileInLinearTime(t *testing.T) {
	for _, c := range []struct{ name, body string }{
		{"reads", "s += a[i] * %d;"},
		{"writes", "a = a.with(i, a[i] + %d);"},
	} {
		t.Run(c.name, func(t *testing.T) {
			program := func(loops int) string {
				var b strings.Builder
				b.WriteString("function work(a: i32[], n: i32): i32 {\n  let s = 0;\n")
				for k := range loops {
					fmt.Fprintf(&b, "  for i in 0..n {\n    "+c.body+"\n  }\n", k+1)
				}
				b.WriteString("  s + a[0]\n}\nfunction main(): i32 {\n  work([1, 2, 3, 4], 3)\n}\n")
				return b.String()
			}
			const loops = 250
			short, long, over := compileGrowth(t, program, loops, 16)
			if over {
				t.Errorf("%d loops take %v and %d loops take %v: the time grows faster than the count", loops, short, 4*loops, long)
			}
		})
	}
}

// The time to compile a function with N loops that test the length of a string
// must grow with N. The length goes in front of each loop, and a move out of
// one loop must not copy the ops of all the others.
func TestSelfHostStringLoopsCompileInLinearTime(t *testing.T) {
	program := func(loops int) string {
		return "function work(t: string, n: i32): i32 {\n" +
			strings.Repeat("  while n < t.len() && t[n] == b'a' {\n    n += 1;\n  }\n", loops) +
			"  n\n}\nfunction main(): i32 {\n  work(\"abc\", 0)\n}\n"
	}
	const loops = 750
	short, long, over := compileGrowth(t, program, loops, 8)
	if over {
		t.Errorf("%d loops take %v and %d loops take %v: the time grows faster than the count", loops, short, 4*loops, long)
	}
}

// A function with N loops that update a record has N reuse tokens. The
// certifier must walk the blocks below a token only when the token can change
// the count of a load there.
func TestSelfHostRecordUpdatesInLoopsCompileInLinearTime(t *testing.T) {
	program := func(loops int) string {
		var b strings.Builder
		b.WriteString("struct P { a: i32, b: string, c: i32[] }\nfunction work(p: P, n: i32): P {\n")
		for k := range loops {
			fmt.Fprintf(&b, "  for i in 0..n {\n    p = P { ...p, a: p.a + i * %d };\n  }\n", k+1)
		}
		b.WriteString("  p\n}\nfunction main(): i32 {\n  work(P { a: 1, b: \"q\", c: [1] }, 3).a\n}\n")
		return b.String()
	}
	const loops = 150
	short, long, over := compileGrowth(t, program, loops, 8)
	if over {
		t.Errorf("%d loops take %v and %d loops take %v: the time grows faster than the count", loops, short, 4*loops, long)
	}
}

// The time to compile a chain of N calls on a generic receiver must grow with N,
// also when the chain has more answers than the memo of the checker keeps
// between two functions.
func TestSelfHostGenericReceiverChainCompilesInLinearTime(t *testing.T) {
	program := func(calls int) string {
		return "struct B[U] { n: U }\nfunction (b: B[U]) add(x: U): B[U] {\n  B { n: x }\n}\nfunction main(): i32 {\n  let b = B { n: 0 }" + strings.Repeat(".add(1)", calls) + ";\n  b.n\n}\n"
	}
	const calls = 400
	short, long, over := compileGrowth(t, program, calls, 10)
	if over {
		t.Errorf("%d calls take %v and %d calls take %v: the time grows faster than the count", calls, short, 4*calls, long)
	}
}

// The time to check a struct literal whose N fields each read a part of an open
// call, and share one type parameter, must grow with N.
func TestSelfHostOpenPartsInAStructCheckInLinearTime(t *testing.T) {
	program := func(fields int) string {
		var decl, lit strings.Builder
		for i := range fields {
			fmt.Fprintf(&decl, "a%d: T, ", i)
			fmt.Fprintf(&lit, "a%d: ident((2, 1)).0, ", i)
		}
		return "function ident[T](x: T): T {\n  return x;\n}\nstruct S[T] { " + decl.String() + "z: T }\nfunction main(): i32 {\n  let s = S { " + lit.String() + "z: 1 };\n  return s.z;\n}\n"
	}
	const fields = 100
	short, long, over := compileGrowth(t, program, fields, 10)
	if over {
		t.Errorf("%d fields take %v and %d fields take %v: the time grows faster than the count", fields, short, 4*fields, long)
	}
}

// The time to compile a function that compares one value N times and steps it
// below each compare must grow with N. Each step asks which compare is above
// it, and that must not search the blocks of the function (#21729).
func TestSelfHostStepsBelowComparesCompileInLinearTime(t *testing.T) {
	program := func(steps int) string {
		var b strings.Builder
		b.WriteString("function f(t: i32, k: i32): i32 {\n")
		for i := range steps {
			fmt.Fprintf(&b, "  print(if (t < k + %d) { t + 1 } else { k });\n", i)
		}
		b.WriteString("  return 0;\n}\nimport \"std/process\";\nfunction main(): i32 {\n  return f(process.arguments().len() as i32, 3);\n}\n")
		return b.String()
	}
	const steps = 500
	short, long, over := compileGrowth(t, program, steps, 8)
	if over {
		t.Errorf("%d steps take %v and %d steps take %v: the time grows faster than the count", steps, short, 4*steps, long)
	}
}

// The time to compile a function that takes N tuples and N records apart must
// grow with N, not with the square of N. A rebuild of one call must not copy
// the block of the call, and a bind must not copy the scope.
func TestSelfHostDestructuredResultsCompileInLinearTime(t *testing.T) {
	program := func(calls int) string {
		var b strings.Builder
		b.WriteString("struct Two { p: i32, q: i32 }\n")
		b.WriteString("@noinline\nfunction pair(x: i32): (i32, i32) {\n  return (x + 1, x ^ 3);\n}\n")
		b.WriteString("@noinline\nfunction two(x: i32): Two {\n  return Two { p: x + 1, q: x ^ 5 };\n}\n")
		b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let t = process.arguments().len() as i32;\n")
		for i := range calls {
			fmt.Fprintf(&b, "  let (a%d, b%d) = pair(t);\n  let Two { p: c%d, q: d%d } = two(a%d);\n  t = b%d ^ c%d ^ d%d;\n", i, i, i, i, i, i, i, i)
		}
		b.WriteString("  return t & 63;\n}\n")
		return b.String()
	}
	const calls = 700
	short, long, over := compileGrowth(t, program, calls, 8)
	if over {
		t.Errorf("%d calls take %v and %d calls take %v: the time grows faster than the count", calls, short, 4*calls, long)
	}
}

// The time to compile N enums that have variants with the same names must
// grow with N, not with the square of N. A lookup of a variant reads the
// variants of its own enum only.
func TestSelfHostEnumsThatShareVariantNamesCompileInLinearTime(t *testing.T) {
	program := func(enums int) string {
		var b strings.Builder
		for i := range enums {
			fmt.Fprintf(&b, "enum E%d { A(i32), B }\nfunction h%d(e: E%d): i32 {\n  match (e) { E%d.A(x) => { return x; }, E%d.B => { return %d; } }\n}\n", i, i, i, i, i, i%60)
		}
		b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let t = process.arguments().len() as i32;\n")
		for i := range enums {
			fmt.Fprintf(&b, "  t = t ^ h%d(E%d.A(t));\n", i, i)
		}
		b.WriteString("  return t & 63;\n}\n")
		return b.String()
	}
	const enums = 1200
	short, long, over := compileGrowth(t, program, enums, 8)
	if over {
		t.Errorf("%d enums take %v and %d enums take %v: the time grows faster than the count", enums, short, 4*enums, long)
	}
}

// The time to compile a function with N `if` expressions and 8N other
// statements must grow with N, not with the square of N. A value block with no
// closure must not copy the body of the function. A value block that gives a
// function must not read the body again to find the names that it binds.
func TestSelfHostIfExpressionsCompileInLinearTime(t *testing.T) {
	for _, c := range []struct{ name, value string }{
		{"number", "  t = if (t > %[1]d) { t ^ %[1]d } else { t + 1 };\n"},
		{"function", "  let q%[1]d = if (t > %[1]d) { up } else { down };\n  t = q%[1]d(t);\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			program := func(ifs int) string {
				var b strings.Builder
				b.WriteString("function up(x: i32): i32 { return x + 1; }\nfunction down(x: i32): i32 { return x - 1; }\n")
				b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let t = process.arguments().len() as i32;\n")
				for i := range ifs {
					fmt.Fprintf(&b, c.value, i)
					b.WriteString(strings.Repeat("  t = t ^ 5;\n  t = t + 3;\n", 4))
				}
				b.WriteString("  return t & 63;\n}\n")
				return b.String()
			}
			const ifs = 1000
			short, long, over := compileGrowth(t, program, ifs, 8)
			if over {
				t.Errorf("%d `if` expressions take %v and %d take %v: the time grows faster than the count", ifs, short, 4*ifs, long)
			}
		})
	}
}

// The time to compile N generic functions that each have one call must grow
// with N, not with the square of N.
func TestSelfHostGenericFunctionsCompileInLinearTime(t *testing.T) {
	program := func(funcs int) string {
		var b strings.Builder
		for i := range funcs {
			fmt.Fprintf(&b, "function id%d[T](x: T): T { return x; }\n", i)
		}
		b.WriteString("import \"std/process\";\nfunction main(): i32 {\n  let s = process.arguments().len() as i32;\n")
		for i := range funcs {
			fmt.Fprintf(&b, "  s = s + id%d(%d);\n", i, i%7)
		}
		b.WriteString("  return s % 100;\n}\n")
		return b.String()
	}
	const funcs = 2000
	short, long, over := compileGrowth(t, program, funcs, 8)
	if over {
		t.Errorf("%d generic functions take %v and %d take %v: the time grows faster than the count", funcs, short, 4*funcs, long)
	}
}

// The time to compile one record with N fields, which one literal builds and
// N reads use, must grow with N, not with the square of N.
func TestSelfHostFieldsOfOneRecordCompileInLinearTime(t *testing.T) {
	program := func(fields int) string {
		var b strings.Builder
		b.WriteString("struct R { ")
		for i := range fields {
			fmt.Fprintf(&b, "fld%d: i32, ", i)
		}
		b.WriteString("last: i32 }\nimport \"std/process\";\nfunction main(): i32 {\n  let n = process.arguments().len() as i32;\n  let r = R { ")
		for i := range fields {
			fmt.Fprintf(&b, "fld%d: n + %d, ", i, i%7)
		}
		b.WriteString("last: n };\n  let s = r.last;\n")
		for i := range fields {
			fmt.Fprintf(&b, "  s = s + r.fld%d;\n", i)
		}
		b.WriteString("  return s % 100;\n}\n")
		return b.String()
	}
	const fields = 2000
	short, long, over := compileGrowth(t, program, fields, 8)
	if over {
		t.Errorf("%d fields take %v and %d take %v: the time grows faster than the count", fields, short, 4*fields, long)
	}
}

// The time to compile a function with N nests of loops and N values that are
// live across all of them must not grow with the cube of N. The allocator
// compares each value in memory with the loops where it is live.
func TestSelfHostValuesAcrossLoopNestsCompileInLessThanCubicTime(t *testing.T) {
	program := func(nests int) string {
		var b strings.Builder
		b.WriteString("@noinline function g(k: i32, s: i32): i32 {\n  let t = 0;\n")
		for i := range nests {
			fmt.Fprintf(&b, "  let x%d = s * %d ^ %d;\n", i, i+3, i)
		}
		for i := range nests {
			fmt.Fprintf(&b, "  for w in 0..k { for u in 0..w { t = t ^ u * x%[1]d; if (t > 9) { t -= x%[1]d; } } }\n", i)
		}
		for i := range nests {
			fmt.Fprintf(&b, "  t = t * 3 + x%d;\n", i)
		}
		b.WriteString("  return t;\n}\nimport \"std/process\";\nfunction main(): i32 { return g(process.arguments().len(), 5) & 1; }\n")
		return b.String()
	}
	const nests = 250
	short, long, over := compileGrowth(t, program, nests, 18)
	// A scan of all the loops for each value gives 37.
	if over {
		t.Errorf("%d nests take %v and %d nests take %v: the time grows too fast", nests, short, 4*nests, long)
	}
}

// The time to compile N statements that fold to one constant must grow with N.
// A pass that folds one statement and leaves the next one for a new pass
// gives the square.
func TestSelfHostFoldedChainCompilesInLinearTime(t *testing.T) {
	program := func(steps int) string {
		var b strings.Builder
		b.WriteString("function main(): i32 {\n  let s = 0;\n")
		for i := range steps {
			fmt.Fprintf(&b, "  s = (s * 3 + %d) %% 1000;\n", i)
		}
		b.WriteString("  return s & 63;\n}\n")
		return b.String()
	}
	const steps = 1000
	short, long, over := compileGrowth(t, program, steps, 8)
	if over {
		t.Errorf("%d steps take %v and %d steps take %v: the time grows faster than the count", steps, short, 4*steps, long)
	}
}

// The time to compile N tests of one variable against rising thresholds must
// grow with less than the square of N. The false arm of a test decides each
// later test, so the dominance frontiers of the arms have N * N entries.
func TestSelfHostRisingThresholdsCompileInLessThanSquareTime(t *testing.T) {
	program := func(tests int) string {
		var b strings.Builder
		b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let x = process.arguments().len();\n  let s = 0;\n")
		for i := range tests {
			fmt.Fprintf(&b, "  if (x > %[1]d) { s += %[1]d; } else { s -= 1; }\n", i)
		}
		b.WriteString("  return s & 63;\n}\n")
		return b.String()
	}
	const tests = 1000
	short, long, over := compileGrowth(t, program, tests, 12)
	if over {
		t.Errorf("%d tests take %v and %d tests take %v: the time grows too fast", tests, short, 4*tests, long)
	}
}
