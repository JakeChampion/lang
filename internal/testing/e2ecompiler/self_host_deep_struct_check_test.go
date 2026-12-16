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

// The literal pass walks each level of nested block values one time. A nest
// of 14 levels, each with a local around the next level, took 35 seconds when
// each level walked the level below it in each route that it tried.
func TestSelfHostCheckOfNestedBlockValuesIsFast(t *testing.T) {
	const depth = 14
	value := "[1]"
	for i := 0; i < depth; i++ {
		value = "if (c > 0) { let q = 1; let z = " + value + "; z } else { [5] }"
	}
	src := filepath.Join(t.TempDir(), "main.fern")
	body := "function main(): void {\n  let c = 1;\n  let x = " + value + ";\n  print(x.len());\n}\n"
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
