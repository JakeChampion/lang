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

// vecCandidates and vec_candidates in compiler/typeinfo.fern pick the lane
// types of `Vec[N, T]` for an element T. When they disagree, one checker
// accepts a `Vec` that the other refuses, or binds it to a different lane type.
func TestVecCandidatesMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "typeinfo.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	const head = "pub function vec_candidates(elem: string): string[] {\n"
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatal("compiler/typeinfo.fern has no vec_candidates")
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatal("vec_candidates has no closing brace")
	}
	body = body[:end]
	spellings := func(list string) []string {
		var out []string
		for _, m := range regexp.MustCompile(`"([a-z0-9]+)"`).FindAllStringSubmatch(list, -1) {
			out = append(out, m[1])
		}
		return out
	}
	compiler := map[string][]string{}
	for _, m := range regexp.MustCompile(`if \(elem == "([a-z0-9]+)"\) \{\s*return \[([^\]]*)\];\s*\}`).FindAllStringSubmatch(body, -1) {
		compiler[m[1]] = spellings(m[2])
	}
	tail := regexp.MustCompile(`\n  return \[([^\]]*)\];$`).FindStringSubmatch(body)
	if len(compiler) == 0 || tail == nil {
		t.Fatal("vec_candidates has no element case or no default")
	}
	fallback := spellings(tail[1])

	elems := map[string]ast.Type{
		"u8": ast.NumberType{Width: 8}, "u16": ast.NumberType{Width: 16},
		"u32": ast.NumberType{Width: 32}, "u64": ast.NumberType{Width: 64},
		"i8": ast.NumberType{Width: 8, Signed: true}, "i16": ast.NumberType{Width: 16, Signed: true},
		"i32": ast.NumberType{}, "i64": ast.NumberType{Width: 64, Signed: true},
		"usize": ast.NumberType{Width: ast.WidthPtr},
		"f32":   ast.FloatType{Width: 32}, "f64": ast.FloatType{Width: 64},
		"T": ast.ParamType{Name: "T"},
	}
	for name := range compiler {
		if _, ok := elems[name]; !ok {
			t.Errorf("vec_candidates has a case for %q, which this test cannot give to vecCandidates", name)
		}
	}
	for name, elem := range elems {
		var goLanes []string
		for _, l := range vecCandidates(elem) {
			goLanes = append(goLanes, l.String())
		}
		want, ok := compiler[name]
		if !ok {
			want = fallback
		}
		if !slices.Equal(goLanes, want) {
			t.Errorf("element %s: vecCandidates gives %v, vec_candidates gives %v", name, goLanes, want)
		}
	}
}
