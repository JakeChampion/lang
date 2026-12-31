package checker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// PrimitiveTypeNames and is_primitive_type_name in compiler/typeinfo.fern name
// the same types: a name that only one of them has is a call such as
// `u8x16.make()` that one checker resolves and the other refuses with E001.
func TestPrimitiveTypeNamesMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "typeinfo.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	body := func(head string) string {
		at := strings.Index(src, head)
		if at < 0 {
			t.Fatalf("compiler/typeinfo.fern has no %q", strings.TrimSpace(head))
		}
		rest := src[at+len(head):]
		end := strings.Index(rest, "\n}\n")
		if end < 0 {
			t.Fatalf("%q has no closing brace", strings.TrimSpace(head))
		}
		return rest[:end]
	}
	name := regexp.MustCompile(`t == "([a-z0-9()]+)"`)
	prim := body("pub function is_primitive_type_name(t: string): bool {\n")
	if !strings.Contains(prim, "lanes_width(t) > 0") {
		t.Fatal("is_primitive_type_name does not name the lane types through lanes_width")
	}
	var compiler []string
	for _, m := range name.FindAllStringSubmatch(prim+body("pub function lanes_width(t: string): i32 {\n"), -1) {
		compiler = append(compiler, m[1])
	}
	var goNames []string
	for n := range ast.PrimitiveTypeNames {
		goNames = append(goNames, n)
	}
	slices.Sort(compiler)
	slices.Sort(goNames)
	if !slices.Equal(compiler, goNames) {
		t.Errorf("is_primitive_type_name names %v, PrimitiveTypeNames names %v", compiler, goNames)
	}
}

// A trait function is callable on each type that a keyword spells, the lane
// types included. A function type is no impl target.
func TestTraitFunctionOnTypeKeyword(t *testing.T) {
	for _, ty := range []string{"i32", "i64", "u8", "u16", "i16", "u32", "u64", "usize", "f32", "f64", "f64x2", "f32x4",
		"u8x16", "i8x16", "u16x8", "i16x8", "u32x4", "i32x4", "u64x2", "i64x2", "string", "str", "bool", "char"} {
		src := "trait Named { function label(): string; }\n" +
			"impl Named for " + ty + " { function label(): string { return \"" + ty + "\"; } }\n" +
			"function main(): i32 { let s = " + ty + ".label(); return s.len(); }\n"
		if err := checkSource(t, src); err != nil {
			t.Errorf("%s.label(): %v", ty, err)
		}
	}
	err := checkSource(t, "trait Named { function label(): string; }\nimpl Named for () => i32 { function label(): string { return \"function\"; } }\n")
	if err == nil || !strings.Contains(err.Error(), "`impl … for () => i32`: type must be") {
		t.Errorf("impl Named for () => i32: got %v, want the E021 of an impl target", err)
	}
}
