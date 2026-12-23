package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A bare variant of an enum that the module of the reference declares is
// that variant, when a module that it reaches declares the same name. A
// destination type that names the other enum comes first. Two enums of one
// module, or two reached enums, stay ambiguous. The Go checker has the same
// rule in TestBareVariantResolvesWithinTheReferringModule.
func TestSelfHostOwnEnumComesBeforeAReachedEnum(t *testing.T) {
	cli := buildSelfHostCLI(t)
	other := `pub enum Kind { Text, Blob }

pub function make(): Kind {
  return Blob;
}
`
	third := "pub enum Shape { Text, Round }\n"
	lib := `import "./other";

enum Mine { Text, Binary }

pub function pick(): i32 {
  let m = Text;
  return match (m) { Text => 1, Binary => 2 };
}
`
	cases := []struct {
		name string
		main string
		exit int
		diag string
	}{
		{name: "the entry module", exit: 211, main: `import "./other";

enum Mine { Text, Binary }

function main(): i32 {
  let theirs: other.Kind = Text;
  let mine = Text;
  let a = match (theirs) { Text => 1, Blob => 2 };
  let b = match (mine) { Text => 10, Binary => 20 };
  let c = match (other.make()) { Text => 100, Blob => 200 };
  return a + b + c;
}
`},
		{name: "an imported module", exit: 1, main: `import "./lib";

function main(): i32 {
  return lib.pick();
}
`},
		{name: "two reached enums", diag: "declared in multiple enums", main: `import "./other";
import "./third";

function main(): i32 {
  let k = Text;
  return 0;
}
`},
		{name: "two enums of the module", diag: "declared in multiple enums", main: `import "./other";

enum A { Text, X }

enum B { Text, Y }

function main(): i32 {
  let k = Text;
  return 0;
}
`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{"other.fern": other, "third.fern": third, "lib.fern": lib, "main.fern": tc.main}
			for name, src := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			main := filepath.Join(dir, "main.fern")
			if tc.diag != "" {
				out, err := cli.compileCmd("x86-64-linux", filepath.Join(dir, "prog"), main).CombinedOutput()
				if err == nil || !strings.Contains(string(out), tc.diag) {
					t.Fatalf("want a refusal with %q, got %v\n%s", tc.diag, err, out)
				}
				return
			}
			if stderr, code := cli.exitOfFile(t, main, "x86-64-linux", nil); code != tc.exit {
				t.Fatalf("exit %d, want %d\n%s", code, tc.exit, stderr)
			}
		})
	}
}
