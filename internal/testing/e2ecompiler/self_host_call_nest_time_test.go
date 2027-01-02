package e2ecompiler

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The time to check a nest of generic calls must grow as a power of its
// depth, not as an exponent. Twice the depth may take sixteen times the time.
func TestSelfHostCallNestChecksInPolynomialTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	const header = `import "core/cmp";
import "std/option";
struct El[M] { n: i32 }
function column[M](kids: El[M][]): El[M] { return El { n: kids.len() as i32 }; }
function text[M](s: string): El[M] { return El { n: 1 }; }
function same[T](x: T): T { return x; }
function pad[M](e: El[M], n: i32): El[M] { return e; }
function two[M](a: El[M], b: El[M]): El[M] { return a; }
function (e: El[M]) wide(): El[M] { return e; }
enum Msg { A, B }
struct Two[T] { a: T, b: T }
`
	// Sixteen functions hold the nest, so the time of the nests is well above
	// the noise of the machine.
	program := func(nest string) string {
		var b strings.Builder
		b.WriteString(header)
		for i := range 16 {
			fmt.Fprintf(&b, "function view%d(c: i32): El[Msg] { return %s; }\n", i, nest)
		}
		b.WriteString("function main(): i32 { return view0(1).n; }\n")
		return b.String()
	}
	// An exponent makes the deep nest run for hours, so each check has a limit.
	check := func(t *testing.T, path string) time.Duration {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, cli, "-check", path, stdlib)
		if out, err := cmd.CombinedOutput(); err != nil {
			if ctx.Err() != nil {
				t.Fatalf("the check of %s ran more than 2 minutes", filepath.Base(path))
			}
			t.Fatalf("check %s: %v\n%s", filepath.Base(path), err, out)
		}
		return cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	}
	for _, tc := range []struct {
		name  string
		depth int
		nest  func(depth int) string
	}{
		{"a call in the first argument", 16, func(n int) string {
			return strings.Repeat("pad(", n) + `text("x")` + strings.Repeat(", 1)", n)
		}},
		{"a call in each of two arguments", 16, func(n int) string {
			return strings.Repeat(`two(text("a"), `, n) + `text("x")` + strings.Repeat(")", n)
		}},
		{"a method on an array of one call", 12, func(n int) string {
			return strings.Repeat("column([", n) + `text("x").wide()` + strings.Repeat("]).wide()", n)
		}},
		{"an if value in an array literal", 8, func(n int) string {
			return strings.Repeat("column([if (c > 0) { ", n) + `text("x")` + strings.Repeat(` } else { text("n") }])`, n)
		}},
		{"a let-else after a let-else", 16, func(n int) string {
			return "{ " + strings.Repeat(`let Some(k) = Some(view0(c)) else { return text("n"); }; `, n) + "view0(c) }"
		}},
		{"a call in an array literal", 8, func(n int) string {
			return strings.Repeat("column([", n) + `text("x")` + strings.Repeat("])", n)
		}},
		{"a match value in an array literal", 8, func(n int) string {
			return strings.Repeat(`column([match (c) { 0 => text("n"), _ => `, n) + `text("x")` + strings.Repeat(" }])", n)
		}},
		{"a method on an if value with a large literal", 8, func(n int) string {
			return "El { n: " + strings.Repeat("(if (c > 0) { ", n) + "Some(5000000000)" + strings.Repeat(" } else { Some(1) }).or_else(() => Some(3i64))", n) + ".unwrap_or(0i64) as i32 }"
		}},
		{"a method on an if value with a typed literal", 8, func(n int) string {
			return "El { n: " + strings.Repeat("(if (c > 0) { ", n) + "Some(5000000000i64)" + strings.Repeat(" } else { Some(1) }).or_else(() => Some(2i64))", n) + ".unwrap_or(0) as i32 }"
		}},
		{"a method on an if value that binds a name", 8, func(n int) string {
			return "El { n: " + strings.Repeat("(if (c > 0) { let q = 1; ", n) + "Some(5i64)" + strings.Repeat(" } else { Some(1i64) }).or_else(() => Some(1i64))", n) + ".unwrap_or(0) as i32 }"
		}},
		{"a method on an if value that binds a name beside an open literal", 8, func(n int) string {
			return "El { n: " + strings.Repeat("(if (c > 0) { let q = 1; ", n) + "Some(5i64)" + strings.Repeat(" } else { Some(1) }).or_else(() => Some(1i64))", n) + ".unwrap_or(0) as i32 }"
		}},
		{"a method on a match value that binds a name", 8, func(n int) string {
			return "El { n: " + strings.Repeat("(match (Some(c)) { Some(q) => ", n) + "Some(5i64)" + strings.Repeat(", None => Some(1i64) }).or_else(() => Some(1i64))", n) + ".unwrap_or(0) as i32 }"
		}},
		{"a method with a typed argument on an if value of a call", 8, func(n int) string {
			return "El { n: " + strings.Repeat("(if (c > 0) { same(", n) + "Some(5000000000)" + strings.Repeat(") } else { Some(1) }).or(Some(2i64))", n) + ".unwrap_or(0i64) as i32 }"
		}},
		{"a method on an if value that binds a name beside an i32 literal", 8, func(n int) string {
			return "El { n: " + strings.Repeat("(if (c > 0) { let q = 1; ", n) + "Some(5)" + strings.Repeat(" } else { Some(1) }).or(Some(2))", n) + ".unwrap_or(0) }"
		}},
		{"arithmetic on an if value that reads a literal local", 8, func(n int) string {
			return "El { n: (" + strings.Repeat("(if (c > 0) { let q = 1; q + ", n) + "3" + strings.Repeat(" } else { 2 })", n) + " + 5000000000) as i32 }"
		}},
		{"an element of a call of an if value that binds a name", 8, func(n int) string {
			return "El { n: " + strings.Repeat("[same((if (c > 0) { let q = 1; ", n) + "Some(5000000000)" + strings.Repeat(" } else { Some(1) }))][0]", n) + ".unwrap_or(0i64) as i32 }"
		}},
		{"a comparison in a tuple that a comparison reads", 10, func(n int) string {
			return "El { n: if " + strings.Repeat("((", n) + "c > 0" + strings.Repeat(", 2) == (true, 5000000000))", n) + " { 1 } else { 0 } }"
		}},
		{"a comparison in a tuple in an array that a comparison reads", 10, func(n int) string {
			return "El { n: if " + strings.Repeat("([(", n) + "c > 0" + strings.Repeat(", 2)] == [(true, 5000000000)])", n) + " { 1 } else { 0 } }"
		}},
		{"a comparison of a generic call of a tuple that holds a comparison", 20, func(n int) string {
			return "El { n: if " + strings.Repeat("(same((", n) + "c > 0" + strings.Repeat(", 2)) == (true, 3))", n) + " { 1 } else { 0 } }"
		}},
		{"arithmetic on a generic call at a float destination", 12, func(n int) string {
			return "El { n: { let z: f64 = " + strings.Repeat("1 + same(", n) + "7" + strings.Repeat(")", n) + "; z as i32 } }"
		}},
		{"arithmetic on an if value of a generic call at a float destination", 12, func(n int) string {
			return "El { n: { let z: f64 = " + strings.Repeat("1 + (if (c > 0) { same(", n) + "7" + strings.Repeat(") } else { 3 })", n) + "; z as i32 } }"
		}},
		{"arithmetic on an if value of a generic call beside a float", 12, func(n int) string {
			return "El { n: [" + strings.Repeat("1 + (if (c > 0) { same(", n) + "7" + strings.Repeat(") } else { 3 })", n) + ", 2.5][0] as i32 }"
		}},
		{"a read of a struct literal in a struct literal beside a float", 8, func(n int) string {
			return "El { n: { let t = Two { a: " + strings.Repeat("(Two { a: ", n) + "(2, 1)" + strings.Repeat(", b: (2.5, 1) }.a.0, 1)", n) + ", b: (2.5, 1) }; t.b.1 } }"
		}},
		{"a read of a struct literal that holds a literal local", 8, func(n int) string {
			return "El { n: { let q = 2; let t = Two { a: " + strings.Repeat("(Two { a: ", n) + "(q, 1)" + strings.Repeat(", b: (2, 1) }.a.0, 1)", n) + ", b: (2, 1) }; t.b.1 } }"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			paths := make([]string, 3)
			for i, depth := range []int{0, tc.depth, 2 * tc.depth} {
				paths[i] = filepath.Join(dir, fmt.Sprintf("nest%d.fern", depth))
				if err := os.WriteFile(paths[i], []byte(program(tc.nest(depth))), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// The best time of three rounds. The rounds take the programs in
			// turn, so a period of load slows each program and not only one.
			best := make([]time.Duration, len(paths))
			for range 3 {
				for i, path := range paths {
					if took := check(t, path); best[i] == 0 || took < best[i] {
						best[i] = took
					}
				}
			}
			// The time above a program with no nest, so the start of the
			// compiler does not hide the growth.
			short := max(best[1]-best[0], 2*time.Millisecond)
			long := best[2] - best[0]
			t.Logf("no nest: %v, depth %d: +%v, depth %d: +%v", best[0], tc.depth, short, 2*tc.depth, long)
			// Twice the depth gives 4 for a square law and 8 for a cube. An
			// exponent gives more than a thousand.
			if long > 16*short {
				t.Errorf("depth %d takes %v and depth %d takes %v: the time grows faster than a power of the depth", tc.depth, short, 2*tc.depth, long)
			}
		})
	}
}

// The memo of the checker compares two calls by value, and the tree of a
// `match` holds each arm two times. A comparison with no limit read a number
// of nodes that was exponential in the depth of the nest of matches. Each
// case took more than a minute.
func TestSelfHostCheckOfACallOnALargeValueIsFast(t *testing.T) {
	const depth = 21
	value := "arr[i32](1)"
	for range depth {
		value = "match (c) { 0 => [5], _ => { let q = 1; let z = " + value + "; z } }"
	}
	const header = "function arr[U](x: i32): U[] {\n  return [];\n}\n\nfunction id[T](x: T): T {\n  return x;\n}\n\nfunction two[T](a: T, b: T): T {\n  return a;\n}\n\nfunction main(): () {\n  let c = 1;\n  let x = "
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct{ name, value string }{
		{"a value block", value},
		{"a generic call on a value block", "two(id(" + value + "), id(arr(2)))"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(header+tc.value+";\n  print(x.len());\n}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			out, err := runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib).CombinedOutput()
			if took := time.Since(start); took > 10*time.Second {
				t.Errorf("the check took %v", took)
			}
			if err != nil || len(out) > 0 {
				t.Errorf("want a clean check, got %v:\n%s", err, out)
			}
		})
	}
}

// The memo of the checker reads the number of a scope as the identity of the
// scope. A copy of a scope with a change and with the number of its source
// makes the memo give the answer of a different scope. A copy that a step_id
// numbers has the number of an equal copy: the source, the step, the name and
// the type are the key of the number.
func TestCheckerScopeCopiesTakeANumber(t *testing.T) {
	root := repoRootFromTest(t)
	src, err := os.ReadFile(filepath.Join(root, "compiler", "checker.fern"))
	if err != nil {
		t.Fatal(err)
	}
	copies := regexp.MustCompile(`\bScope \{ \.\.\.[^\n]*`)
	found := copies.FindAllString(string(src), -1)
	if len(found) < 10 {
		t.Fatalf("found %d copies of a scope in compiler/checker.fern: the pattern is stale", len(found))
	}
	// A new frame does not change the bindings, so inner keeps the number.
	const sameBindings = "Scope { ...s, names: [], types: [], by_name: util.no_last_index(), start: s.bound_count(), outer: s.outer.append(frame) }"
	// Only a return reads the return type of a block, and no memo answer reads it.
	const blockReturn = "Scope { ...s, ret_type: rt }"
	numbered := regexp.MustCompile(`\bid: \w+(\.next_id\(\)|\.(?:held_)?step_id\(Step\w+, [^\n]*\))? \}`)
	for _, line := range found {
		if line != sameBindings && line != blockReturn && !numbered.MatchString(line) {
			t.Errorf("a copy of a scope does not take a number of its own (`id: s.next_id()` or `id: s.step_id(...)`):\n  %s", line)
		}
	}
	// keyed_id reads the number of a list of binding sites as the identity of
	// the list, so a changed list takes a number too. A list with one more key
	// that has no site keeps its number, because no search finds that key.
	const keepsNumber = "let id = if key.kind == NoSite { st.keys_id } else { next_scope_id(st.queries) };"
	sites := regexp.MustCompile(`(?:[^\n]*\n)?[^\n]*\bLitInfer \{ [^\n]*\bkeys: [^\n]*`).FindAllString(string(src), -1)
	made := 0
	for _, site := range sites {
		before, line, _ := strings.Cut(site, "\n")
		if strings.HasPrefix(line, "struct LitInfer {") {
			continue
		}
		made++
		if strings.TrimSpace(before) == keepsNumber && strings.Contains(line, "keys: st.keys.append(key), keys_id: id,") {
			continue
		}
		if !regexp.MustCompile(`\bkeys_id: (next_scope_id\(|\w+\.next_id\()`).MatchString(line) {
			t.Errorf("a changed list of binding sites does not take a number of its own (`keys_id: next_scope_id(st.queries)`):\n  %s", line)
		}
	}
	if made == 0 {
		t.Fatal("found no list of binding sites in compiler/checker.fern: the pattern is stale")
	}
	// Each other compiler file gets its scopes from the checker.
	files, err := filepath.Glob(filepath.Join(root, "compiler", "*.fern"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		// A function that gives a scope has the same text after its parameters.
		if strings.Contains(strings.ReplaceAll(string(text), "): checker.Scope {", ""), "checker.Scope {") {
			t.Errorf("%s builds a checker.Scope: the checker must number it", filepath.Base(file))
		}
	}
}

// A nest of value blocks that each have a branch that leaves. The literal
// pass walks each block one time, so a deep nest does not take a long time.
func TestSelfHostLeavingBranchNestChecksInPolynomialTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	const depth = 20
	for _, tc := range []struct{ name, open, end string }{
		{"let-else", "{ let Some(k) = find(z) else { return 0; }; let q = ", "; q }"},
		{"if let", "if let Some(k) = find(z) { let q = ", "; q } else { return 0; }"},
		{"match", "match find(z) { Some(k) => { let q = ", "; q }, None => { return 0; } }"},
		{"if", "if z > 1 { let q = ", "; q } else { return 0; }"},
		{"nested pattern", "match Some(find(z)) { Some(Some(1)) => { let q = ", "; q }, _ => { return 0; } }"},
	} {
		for _, value := range []string{"xs", "[1, 2]", "Some(z)", `"x"`} {
			t.Run(tc.name+" of "+value, func(t *testing.T) {
				src := "function find(n: i32): Option[i32] { if n > 0 { Some(n) } else { None } }\n" +
					"function f(z: i32, xs: i32[]): i32 { let s = " + strings.Repeat(tc.open, depth) + value + strings.Repeat(tc.end, depth) + "; 1 }\n" +
					"function main(): i32 { f(1, [1]) }\n"
				path := filepath.Join(t.TempDir(), "nest.fern")
				if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				if out, err := exec.CommandContext(ctx, cli, "-check", path, stdlib).CombinedOutput(); err != nil {
					t.Fatalf("check: %v (%v)\n%s", err, ctx.Err(), out)
				}
			})
		}
	}
}
