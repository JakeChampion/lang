package e2ecompiler

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostCheckerPrintsFixes(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	lib := "pub opaque struct Acct { ident: i32 }\npub function open(): Acct { return Acct { ident: 1 }; }\npub function (a: Acct) label(): i32 { return a.ident; }\n"
	for _, c := range []struct {
		name, src string
		help      []string
	}{
		{"opaque-member-elsewhere", "import \"./lib\";\nfunction main(): i32 {\n  return lib.open().idemt + lib.open().labek();\n}\n", []string{"replace `labek` with `label`"}},
		{"read", "function main(): i32 { let count = 1; return kount; }\n", []string{"replace `kount` with `count`"}},
		{"call", "function helper(n: i32): i32 { return n; }\nfunction main(): i32 { return halper(1); }\n", []string{"replace `halper` with `helper`"}},
		{"assign", "function main(): i32 {\n  let count: i32 = 1;\n  kount = 2;\n  return count;\n}\n", []string{"replace `kount` with `count`"}},
		{"retired", "function main(): i32 { return string_from_bytes([]).len(); }\n", []string{"replace `string_from_bytes` with `string_from_bytes_unchecked` inside an unsafe block (or `std/utf8.from_bytes`, which validates and returns `Result[string, Utf8Error]`)"}},
		{"literal-field", "struct Point { x: i32, y: i32 }\nfunction main(): i32 {\n  let p: Point = Point { x: 1, yy: 2 };\n  return p.x;\n}\n", []string{"replace `yy` with `y`"}},
		{"member", "struct Point { x: i32, y: i32 }\nfunction (p: Point) push(n: i32): i32 { return p.x + n; }\nfunction main(): i32 {\n  let p: Point = Point { x: 1, y: 2 };\n  return p.puzh(2) + p.yy;\n}\n", []string{"replace `puzh` with `push`", "replace `yy` with `y`"}},
		{"pattern-field", "struct P { x: i32, y: i32 }\nfunction main(): i32 {\n  let p: P = P { x: 1, y: 2 };\n  match (p) {\n    P { x, yy } => { return x; }\n  }\n}\n", []string{"replace `yy` with `y`"}},
		{"destructure-field", "struct Point { x: i32, y: i32 }\nfunction main(): i32 {\n  let p: Point = Point { x: 1, y: 2 };\n  let Point { x, z } = p;\n  return x;\n}\n", []string{"replace `z` with `x`"}},
		{"tie-takes-the-nearest-local", "function main(): i32 {\n  let x: i32 = 1;\n  let y: i32 = 2;\n  return n;\n}\n", []string{"replace `n` with `y`"}},
		{"tie-takes-the-first-function-by-name", "function ab(): i32 { return 1; }\nfunction aa(): i32 { return 2; }\nfunction main(): i32 { return ac(); }\n", []string{"replace `ac` with `aa`"}},
		{"associated-function-of-a-trait", "trait Zero { function zero(): Self; }\ntrait Blank { function zero(): Self; }\nstruct Point { x: i32 }\nfunction main(): i32 { return Point.zero().x; }\n", []string{"implement trait Blank or trait Zero for Point, which declares `zero`"}},
		{"associated-function-of-no-trait", "struct Point { x: i32 }\nfunction main(): i32 { let p: i32 = 1; return Point.zero().x + p; }\n", nil},
		{"nothing-close", "function main(): i32 { return zzzzzz; }\n", nil},
		{"type-error", "function main(): i32 {\n  let x: i32 = \"s\";\n  return x;\n}\n", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.fern")
			writeTree(t, dir, map[string]string{"main.fern": c.src, "lib.fern": lib})
			out, ok := checkVerdict(exec.Command(cli, "-check", path, root))
			if ok {
				t.Fatalf("-check accepted the program:\n%s", out)
			}
			var help []string
			lines := strings.Split(out, "\n")
			for i, l := range lines {
				if title, found := strings.CutPrefix(l, "    help: "); found {
					help = append(help, title)
					if i < 2 || !strings.HasPrefix(strings.TrimSpace(lines[i-1]), "^") {
						t.Errorf("help line %q does not follow a caret:\n%s", l, out)
					}
				}
			}
			if !reflect.DeepEqual(help, c.help) {
				t.Errorf("help lines = %q, want %q\n%s", help, c.help, out)
			}
		})
	}
}
