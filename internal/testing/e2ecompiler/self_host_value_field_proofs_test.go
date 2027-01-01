package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The checker keeps one table of value-data proofs for a module. A walk that
// proves a type also proves each part that it met, and a later walk takes
// the answer of a part from the table. Each @value field below meets a part
// that an earlier field decided, as true or as false.
func TestSelfHostValueFieldProofsShareParts(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const source = `struct Inner { a: i32, tag: string }
struct Bad { c: Cell[i32] }
struct Pair[T] { left: T, right: T }
@value
struct A { x: Inner, y: Inner[] }
@value
struct B { z: (Inner, Bad) }
@value
struct B0 { b: Bad }
@value
struct C { w: Inner, v: Pair[Inner] }
@value
struct D { u: Bad[] }
@value
struct E { p: Pair[Bad], q: Pair[Inner][] }
function main(): i32 {
  return 0;
}
`
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(cli.runner, cli.bin, "-check", path, cli.stdlib).CombinedOutput()
	if err == nil {
		t.Fatalf("check passed, want E051 for the fields that hold a cell\n%s", out)
	}
	const tail = `" must contain only immutable copyable data`
	for _, field := range []string{"z", "b", "u", "p"} {
		if !strings.Contains(string(out), `@value field "`+field+tail) {
			t.Errorf("no E051 for field %q\n%s", field, out)
		}
	}
	for _, field := range []string{"x", "y", "w", "v", "q"} {
		if strings.Contains(string(out), `@value field "`+field+tail) {
			t.Errorf("E051 for value-data field %q\n%s", field, out)
		}
	}
	if got := strings.Count(string(out), "error[E051]"); got != 4 {
		t.Errorf("want 4 E051, got %d\n%s", got, out)
	}
}

// A variant is not a type. One with the name of a built-in type or of a
// struct must not change the proof of that type, and its payload still counts
// for its enum.
func TestSelfHostValueProofsIgnoreVariantNames(t *testing.T) {
	cli := buildSelfHostCLI(t)
	check := func(source string) (string, error) {
		path := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runX86_64Bin(cli.runner, cli.bin, "-check", path, cli.stdlib).CombinedOutput()
		return string(out), err
	}
	const source = `import "core/map";
enum Page { Days, Map, Names(() => i32) }
struct Names { at: Map[i64, i32], words: string[] }
struct Shown { page: Page }
function pick(all: Names[], i: i32): own Names {
  all[i]
}
`
	if out, err := check(source + "function main(): i32 {\n  0\n}\n"); err != nil {
		t.Errorf("a variant changed the proof of a type with its name\n%s", out)
	}
	out, err := check(source + "function shown(all: Shown[], i: i32): own Shown {\n  all[i]\n}\nfunction main(): i32 {\n  0\n}\n")
	if err == nil || strings.Count(out, "error[E051]") != 1 {
		t.Errorf("want one E051 for the enum that holds a function\n%s", out)
	}
}
