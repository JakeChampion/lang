package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// A lambda whose block holds one return prints as its value. The value keeps
// the lines of its own blocks, and the output is stable.
func TestSelfHostFmtLambdaReturnBlockKeepsValueLines(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const head = "struct D { f: (i32) => i32, g: i32 }\n\nfunction ap(f: (i32) => i32, g: i32): i32 {\n  return f(g);\n}\n\nfunction main(): i32 {\n  let gone = false;\n"
	const source = head +
		"  let d = D { f: (s: i32): i32 => {\n    return if (gone) { 2 } else { s };\n  }, g: 1 };\n" +
		"  return ap((s: i32): i32 => {\n    return if (gone) { 2 } else { s };\n  }, d.g);\n}\n"
	const want = head +
		"  let d = D { f: (s: i32): i32 => if (gone) { 2 } else { s }, g: 1 };\n" +
		"  return ap((s: i32): i32 => if (gone) { 2 } else { s }, d.g);\n}\n"
	format := func(text string) string {
		path := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runX86_64Bin(cli.runner, cli.bin, "-fmt", path).Output()
		if err != nil {
			t.Fatalf("fern -fmt: %v", err)
		}
		return string(out)
	}
	got := format(source)
	if got != want {
		t.Errorf("self-host -fmt =\n%s\nwant\n%s", got, want)
	}
	if again := format(got); again != got {
		t.Errorf("the second -fmt =\n%s\nwant\n%s", again, got)
	}
}
