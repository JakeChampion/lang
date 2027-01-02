package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The check of a struct type compares each level of the type one time. A
// chain of 600 levels took more than 20 seconds when each level compared the
// full type below it again.
func TestSelfHostCheckOfADeepStructTypeIsFast(t *testing.T) {
	const depth = 600
	var b strings.Builder
	b.WriteString("struct P[T] { a: i32, b: T }\nfunction id[T](x: T): T { return x; }\nfunction main(): i32 {\n  let a0 = 1;\n")
	for i := 1; i <= depth; i++ {
		fmt.Fprintf(&b, "  let a%d = P { a: 1, b: a%d };\n", i, i-1)
	}
	fmt.Fprintf(&b, "  let r = id(a%d);\n  return r.a;\n}\n", depth)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	start := time.Now()
	out, _ := runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib).CombinedOutput()
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("the check took %v", took)
	}
	// The literal of a64 is the first one over the depth limit.
	want := ":68:13: error[E106]: type nests deeper than 64 levels"
	if !strings.Contains(string(out), want) {
		t.Errorf("want %q, got:\n%s", want, out)
	}
}

// The check of a struct literal finds the type of each field value one time.
// A literal of 10 levels took 55 seconds when each level found the types of
// the level below it four times.
func TestSelfHostCheckOfANestedGenericLiteralIsFast(t *testing.T) {
	const depth = 40
	lit := "3"
	for i := depth; i > 0; i-- {
		lit = fmt.Sprintf("P { a: %d, b: %s }", i, lit)
	}
	src := filepath.Join(t.TempDir(), "main.fern")
	body := "struct P[A, B] { a: A, b: B }\nfunction main(): i32 {\n  let v = " + lit + ";\n  return v.a;\n}\n"
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	start := time.Now()
	out, err := runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib).CombinedOutput()
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("the check took %v", took)
	}
	if err != nil || len(out) > 0 {
		t.Errorf("want a clean check, got %v:\n%s", err, out)
	}
}

// The literal pass walks each level of nested block values one time. Each
// case took more than 20 seconds when each level walked the level below it
// once for each route that it tried. A tail that is a local of a settled type
// failed two routes after their walks. The match on literals took 11 seconds
// and 3.8 GB at a depth of 20, because the lexical pass resolved each arm in
// its if chain and again in its sugar.
func TestSelfHostCheckOfNestedBlockValuesIsFast(t *testing.T) {
	cases := []struct {
		name, inner, arm string
		depth            int
		nestInElse       bool
		inMatch          bool
	}{
		{"literal tail", "[1]", "[5]", 14, false, false},
		{"settled call", "arr[i32](1)", "[5]", 20, false, false},
		{"settled call in the else arm", "arr[i32](1)", "[5]", 20, true, false},
		{"settled locals", "arr[i32](1)", "let w: i32[] = [5]; w", 13, false, false},
		{"match on literals", "arr[i32](1)", "[5]", 21, false, true},
	}
	cli := buildSelfHostCLI(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			value := tc.inner
			for i := 0; i < tc.depth; i++ {
				nest := "let q = 1; let z = " + value + "; z"
				if tc.inMatch {
					value = "match (c) { 0 => " + tc.arm + ", _ => { " + nest + " } }"
				} else if tc.nestInElse {
					value = "if (c > 0) { " + tc.arm + " } else { " + nest + " }"
				} else {
					value = "if (c > 0) { " + nest + " } else { " + tc.arm + " }"
				}
			}
			src := filepath.Join(t.TempDir(), "main.fern")
			body := "function arr[U](x: i32): U[] {\n  return [];\n}\n\nfunction main(): () {\n  let c = 1;\n  let x = " + value + ";\n  print(x.len());\n}\n"
			if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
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

// The literal pass gives a call the type limits of its type. Each call here
// has a result of two times the size of its argument. Depth 17 took 1.5
// seconds, and each level more took twice the time and the memory.
func TestSelfHostCheckOfNestedDoublingCallsIsFast(t *testing.T) {
	const depth = 22
	nest := strings.Repeat("dup(", depth) + "1" + strings.Repeat(")", depth)
	src := filepath.Join(t.TempDir(), "main.fern")
	body := "function dup[T](x: T): (T, T) { (x, x) }\nfunction main(): i32 {\n  let x = " + nest + ";\n  0\n}\n"
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	start := time.Now()
	out, _ := runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib).CombinedOutput()
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("the check took %v", took)
	}
	// The eleventh call from the literal is the first one over the limit.
	want := ":3:54: error[E106]: type has more than 4096 parts"
	if !strings.Contains(string(out), want) {
		t.Errorf("want %q, got:\n%s", want, out)
	}
}

// The check walks each level of a nest of generic calls one time. Each case
// took more than 20 seconds when a level walked its argument two times: to
// give it a type and then to check it, or to read its loans for the
// environment and then for the result.
func TestSelfHostCheckOfNestedPayloadCallsIsFast(t *testing.T) {
	const depth = 16
	cases := []struct{ name, open, inner, end string }{
		{"a number in a variant", "ident(Some(", "3", "))"},
		{"a string in a variant", "ident(Some(", "\"a\"", "))"},
		{"a variant with two payloads", "ident(Pair(", "3", ", 2))"},
		{"a struct in a variant", "ident(One(Box { v: ", "3", " }))"},
		{"two calls around a variant", "ident(ident(Some(", "3", ")))"},
		{"a closure in a variant", "ident(Some(ident(", "f", ")))"},
		{"a closure in an array", "ident([ident(", "f", ")])"},
		{"a string in an array", "ident([ident(", "\"a\"", ")])"},
		{"a call of a number local in an array", "ident([ident(", "n", ")])"},
		{"a number local in arrays", "ident([", "n", "])"},
		{"a closure in a tuple", "ident((f, ", "f", "))"},
		{"an unwrapped string", "Some(", "\"a\"", ").unwrap_or(\"b\")"},
		{"a method of a struct literal", "ident(Box { v: ", "\"a\"", " }.get())"},
		{"a method of a struct literal with no call around it", "Box { v: ", "\"a\"", " }.get()"},
		{"a field of a tuple in a call", "ident((", "\"a\"", ", 1).0)"},
		{"a method of an array literal", "[", "\"a\"", "].first().unwrap_or(\"b\")"},
		{"a match in a call", "ident(match Some(", "\"a\"", ") { Some(x) => x, None => \"b\" })"},
		{"a block with a local", "{ let a = Box { v: ", "\"a\"", " }.get(); a }"},
		{"a block with a local of a number", "{ let a = Box { v: ", "n", " }.get(); a }"},
		{"a block with a field of two strings", "{ let a = Two { a: ", "\"a\"", ", b: \"b\" }.a; a }"},
		{"a block with a field of two numbers", "{ let a = Two { a: ", "n", ", b: 1 }.a; a }"},
		{"an element of an append result", "[3].append(", "3", ")[1]"},
		{"an element of an append result of a local", "k.append(", "3", ")[1]"},
		{"a branch that reads a call", "(if f() > 0 { [3].append(", "3", ")[1] } else { 1 })"},
		{"an element of a call beside a typed operand", "(n + ident([", "3", "])[0])"},
		{"a branch that reads a call beside a typed operand", "(n + (if f() > 0 { ident([", "3", "])[0] } else { 1 }))"},
		{"a branch that reads an append result beside a typed operand", "(n + (if f() > 0 { [3].append(", "3", ")[1] } else { 1 }))"},
		{"a branch that reads a call in a call", "ident(if f() > 0 { ident([", "3", "])[0] } else { 1 })"},
		{"a chain of method calls", "", "ident(Box { v: \"a\" })", ".me().me()"},
	}
	cli := buildSelfHostCLI(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nest := strings.Repeat(tc.open, depth) + tc.inner + strings.Repeat(tc.end, depth)
			src := filepath.Join(t.TempDir(), "main.fern")
			body := "import \"std/array\";\nimport \"std/option\";\nfunction ident[T](x: T): T { x }\nstruct Box[T] { v: T }\nfunction (self: Box[T]) me(): Box[T] { self }\nfunction (self: Box[T]) get(): T { self.v }\nenum Wrap[T] { One(T), Pair(T, i32) }\nstruct Two[T] { a: T, b: T }\n" +
				"function main(): i32 {\n  let k = [1, 2];\n  let f = () => k.len();\n  let n: i64 = 2;\n  let x = " + nest + ";\n  f()\n}\n"
			if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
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
