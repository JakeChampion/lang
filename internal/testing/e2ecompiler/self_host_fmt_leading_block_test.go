package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// A value that starts with a block has parentheses where a `{` opens the body
// of an arm or of a lambda. Without them, the formatter refused the file.
func TestSelfHostFmtLeadingBlockValue(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const head = "function one(): i32 {\n  return 1;\n}\n\nfunction main(): i32 {\n  let z = 1;\n"
	const source = head +
		"  let a = match (z) { 1 => { { one(); 5 } }, _ => { ({ one(); 5 }) + z } };\n" +
		"  let b = match (z) { 1 => { one(); { one(); 5 } }, _ => { one(); ({ one(); 5 }) + z } };\n" +
		"  let f = (x: i32): i32 => ({ one(); 5 });\n" +
		"  let g = (x: i32): i32 => { ({ one(); 5 }) + x };\n" +
		"  return a + b + f(1) + g(1);\n}\n"
	const want = head +
		"  let a = match (z) { 1 => ({ one(); 5 }), _ => ({ one(); 5 } + z) };\n" +
		"  let b = match (z) { 1 => { one(); { one(); 5 } }, _ => { one(); ({ one(); 5 } + z) } };\n" +
		"  let f = (x: i32): i32 => ({ one(); 5 });\n" +
		"  let g = (x: i32): i32 => ({ one(); 5 } + x);\n" +
		"  return a + b + f(1) + g(1);\n}\n"
	for _, text := range []string{source, want} {
		path := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runX86_64Bin(cli.runner, cli.bin, "-fmt", path).CombinedOutput()
		if err != nil {
			t.Fatalf("fern -fmt: %v\n%s", err, out)
		}
		if string(out) != want {
			t.Errorf("-fmt =\n%s\nwant\n%s", out, want)
		}
	}
}
