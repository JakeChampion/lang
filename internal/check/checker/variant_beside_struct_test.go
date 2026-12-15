package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/pkg/modload"
)

const variantBesideStruct = "pub enum Shape { Dot, Line { length: i32 } }\n" +
	"pub struct Line { n: i32 }\n" +
	"pub function (s: Shape) size(): i32 { return match (s) { Dot => 0, Line { length } => length }; }\n" +
	"pub function (l: Line) size(): i32 { return match (l) { Line { n } => n }; }\n" +
	"pub function line(n: i32): Shape { return Shape.Line { length: n }; }\n"

func TestQualifiedVariantLiteralBesideAStructOfTheName(t *testing.T) {
	check := func(body string) error {
		prog, _, err := modload.LoadSource(variantBesideStruct + "function main(): i32 { " + body + " }\n")
		if err == nil {
			_, err = Check(prog)
		}
		return err
	}
	if err := check("return Shape.Line { length: 2 }.size() + Line { n: 1 }.size() + line(3).size();"); err != nil {
		t.Fatalf("`Shape.Line { … }` is the variant and `Line { … }` is the struct:\n%v", err)
	}
	for _, tc := range []struct{ body, want string }{
		{"return Line { length: 2 }.size();", `struct Line has no field "length"`},
		{"return Shape.Line { n: 2 }.size();", `variant Line has no field "n"`},
		{"let s: Shape = Line { n: 2 }; return 0;", "expected Shape, got Line"},
	} {
		if err := check(tc.body); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s\nwant %q, got %v", tc.body, tc.want, err)
		}
	}
}

// A bare pattern with braces is the variant or the struct that the scrutinee
// has, in an imported module also.
func TestBarePatternBesideAStructOfTheNameInAnImportedModule(t *testing.T) {
	err := loadCheckFiles(t, map[string]string{
		"lib.fern": variantBesideStruct,
		"other.fern": "import \"./lib\";\n" +
			"pub struct Line { tag: i32 }\n" +
			"pub function length(s: lib.Shape): i32 { return match (s) { Dot => 0, Line { length } => length }; }\n" +
			"pub function tag(l: Line): i32 { return match (l) { Line { tag } => tag }; }\n",
		"main.fern": "import \"./lib\";\nimport \"./other\";\n" +
			"function main(): i32 {\n" +
			"    return lib.line(2).size() + lib.Line { n: 1 }.size() + other.length(lib.line(3)) + other.tag(other.Line { tag: 4 });\n" +
			"}\n",
	}, "main.fern")
	if err != nil {
		t.Fatalf("the scrutinee settles a bare pattern:\n%v", err)
	}
	err = loadCheckFiles(t, map[string]string{
		"lib.fern": variantBesideStruct +
			"pub struct Pair { a: i32 }\n" +
			"pub function bad(l: Line): i32 { return match (l) { Pair { a } => a }; }\n",
		"main.fern": "import \"./lib\";\nfunction main(): i32 { return 0; }\n",
	}, "main.fern")
	if err == nil || !strings.Contains(err.Error(), "struct pattern names lib.Pair, but the scrutinee is lib.Line") {
		t.Fatalf("want the struct pattern mismatch, got %v", err)
	}
}
