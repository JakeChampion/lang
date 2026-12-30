package modload

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/diag"
)

func TestImportErrorIsPlacedInTheReferencingModule(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"main.fern": "import \"./a\";\nfunction main(): i32 {\n  return a.x();\n}\n",
		"a.fern":    "import \"./lib\";\npub function x(): i32 {\n  return lib.hidden();\n}\n",
		"lib.fern":  "function hidden(): i32 { return 1; }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, srcs, err := Load(filepath.Join(dir, "main.fern"))
	if err == nil {
		t.Fatal("want the private reference refused")
	}
	f, ok := err.(diag.Filed)
	if !ok || f.File() != filepath.Join(dir, "a.fern") {
		t.Fatalf("want it filed in a.fern, got %T %v", err, err)
	}
	p, ok := err.(diag.Positioned)
	if !ok || p.Position().Line != 3 || p.Position().Col != 13 {
		t.Fatalf("want it at 3:13, got %v", err)
	}
	got := diag.Format("a.fern", srcs[f.File()], err)
	want := "a.fern:3:13: error[E087]: lib.hidden is not exported (declare it as `pub function hidden …` to make it accessible from other modules)\n      return lib.hidden();\n                ^"
	if got != want {
		t.Errorf("rendered\n%s\nwant\n%s", got, want)
	}
}

func TestImportErrorIsTheSameEveryRun(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"main.fern": "import \"./a\";\nimport \"./b\";\nfunction main(): i32 {\n  return a.x() + b.y();\n}\n",
		"a.fern":    "import \"./c\";\npub function x(): i32 { return c.p(); }\n",
		"b.fern":    "import \"./c\";\npub function y(): i32 { return c.q(); }\n",
		"c.fern":    "function p(): i32 { return 1; }\nfunction q(): i32 { return 2; }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 30; i++ {
		_, _, err := Load(filepath.Join(dir, "main.fern"))
		f, ok := err.(diag.Filed)
		if !ok || f.File() != filepath.Join(dir, "a.fern") {
			t.Fatalf("run %d reported %v, want a.fern's refusal", i, err)
		}
	}
}

func TestUnresolvedImportIsPlacedAtTheImport(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		file  string
		want  string
	}{
		{"missing module", map[string]string{
			"main.fern": "import \"./a\";\nfunction main(): i32 { return a.x(); }\n",
			"a.fern":    "\n  import \"./gone\";\npub function x(): i32 { return 1; }\n",
		}, "a.fern", "a.fern:2:3: error[E086]: cannot resolve import \"./gone\": not found"},
		{"import cycle", map[string]string{
			"main.fern": "import \"./a\";\nfunction main(): i32 { return a.x(); }\n",
			"a.fern":    "import \"./b\";\npub function x(): i32 { return 1; }\n",
			"b.fern":    "import \"./a\";\npub function y(): i32 { return 2; }\n",
		}, "b.fern", "b.fern:1:1: error[E086]: import \"./a\" closes an import cycle"},
		{"two modules with one name", map[string]string{
			"main.fern":   "import \"./a/util\";\nimport \"./b/util\";\nfunction main(): i32 { return util.x(); }\n",
			"a/util.fern": "pub function x(): i32 { return 1; }\n",
			"b/util.fern": "pub function x(): i32 { return 2; }\n",
		}, "main.fern", "main.fern:2:1: error[E086]: import \"./b/util\" has the name `util`, which import \"./a/util\" has already"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, src := range tc.files {
				if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			_, srcs, err := Load(filepath.Join(dir, "main.fern"))
			f, ok := err.(diag.Filed)
			if !ok || f.File() != filepath.Join(dir, tc.file) {
				t.Fatalf("want it filed in %s, got %T %v", tc.file, err, err)
			}
			got := diag.Format(tc.file, srcs[f.File()], err)
			if !strings.HasPrefix(got, tc.want) {
				t.Errorf("rendered\n%s\nwant it to start\n%s", got, tc.want)
			}
		})
	}
}

func TestQualifiedTypeRefusals(t *testing.T) {
	const lib = "pub struct Line { n: i32 }\nstruct Priv { n: i32 }\npub enum Shape { Dot }\nenum Hidden { H { a: i32 } }\ntrait Quiet {\n  function (s: Self) quiet(): string;\n}\npub function ln(): Line { return Line { n: 1 }; }\n"
	cases := []struct {
		name string
		main string
		want string
	}{
		{"private enum", "function main(): void {\n  let a: Option[lib.Hidden] = None;\n}\n",
			"main.fern:3:3: error[E087]: lib.Hidden is not exported (declare it as `pub enum Hidden …` to make it accessible from other modules)"},
		{"private trait", "function f(x: dyn lib.Quiet): void {}\nfunction main(): void {}\n",
			"main.fern:2:1: error[E087]: lib.Quiet is not exported (declare it as `pub trait Quiet …` to make it accessible from other modules)"},
		{"private enum as a type argument of a call", "function main(): void {\n  let n = size_of[lib.Hidden]();\n}\n",
			"main.fern:3:22: error[E087]: lib.Hidden is not exported (declare it as `pub enum Hidden …` to make it accessible from other modules)"},
		{"private struct in a pattern", "function f(l: lib.Line): i32 {\n  return match (l) {\n    lib.Priv { n } => n,\n    _ => 0,\n  };\n}\nfunction main(): void {}\n",
			"main.fern:4:5: error[E087]: lib.Priv is not exported (declare it as `pub struct Priv …` to make it accessible from other modules)"},
		{"cast", "function main(): void {\n  let z = 1;\n  print(2 as lib.Hidden);\n}\n",
			"main.fern:4:11: error[E087]: lib.Hidden is not exported (declare it as `pub enum Hidden …` to make it accessible from other modules)"},
		{"lambda", "function main(): void {\n  let z = 1;\n  print(((x: lib.Priv) => 1)(2));\n}\n",
			"main.fern:4:10: error[E087]: lib.Priv is not exported (declare it as `pub struct Priv …` to make it accessible from other modules)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, src := range map[string]string{"main.fern": "import \"./lib\";\n" + tc.main, "lib.fern": lib} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			_, srcs, err := Load(filepath.Join(dir, "main.fern"))
			if err == nil {
				t.Fatal("want the reference refused")
			}
			got, _, _ := strings.Cut(diag.Format("main.fern", srcs[filepath.Join(dir, "main.fern")], err), "\n")
			if got != tc.want {
				t.Errorf("got\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}
