package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// A comment between the last member of a declaration or of a match and its
// closing brace stays inside the braces.
func TestSelfHostFmtCommentBeforeClosingBrace(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const head = "" +
		"struct P {\n" +
		"  y: i32,\n" +
		"  // after the last field\n" +
		"}\n" +
		"\n"
	const tail = "" +
		"  // after a field on the line of the brace\n" +
		"}\n" +
		"\n" +
		"struct Z {\n" +
		"  // no fields\n" +
		"}\n" +
		"\n" +
		"enum E {\n" +
		"  A,\n" +
		"  B,\n" +
		"  // after the last variant\n" +
		"}\n" +
		"\n" +
		"trait T {\n" +
		"  // no methods\n" +
		"}\n" +
		"\n" +
		"trait U {\n" +
		"  function (self: Self) a(): i32;\n" +
		"  // after the last method\n" +
		"}\n" +
		"\n" +
		"impl T for P {\n" +
		"  // no methods\n" +
		"}\n" +
		"\n" +
		"impl U for P {\n" +
		"  function (self: Self) a(): i32 {\n" +
		"    return self.y;\n" +
		"  }\n" +
		"  // after the last body\n" +
		"}\n" +
		"\n" +
		"function f(x: i32): i32 {\n" +
		"  match (x) {\n" +
		"    1 => {\n" +
		"      print(\"a\");\n" +
		"    },\n" +
		"    _ => {\n" +
		"      print(\"b\");\n" +
		"    }\n" +
		"    // after the last arm\n" +
		"  }\n" +
		"  let r = match (x) {\n" +
		"    1 => 5,\n" +
		"    _ => 6,\n" +
		"    // after the last value\n" +
		"  };\n" +
		"  return r;\n" +
		"}\n" +
		"\n" +
		"function main(): i32 {\n" +
		"  return f(1);\n" +
		"}\n"
	const source = head + "struct Q { a: i32,\n" + tail
	const want = head + "struct Q {\n  a: i32,\n" + tail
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
