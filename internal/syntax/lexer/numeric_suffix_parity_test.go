package lexer

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// "char" is the tag of a character literal. No numeric literal spells it.
func TestNumericSuffixesMatchCompiler(t *testing.T) {
	src, err := os.ReadFile("../../../compiler/lexer.fern")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const NUMERIC_SUFFIXES: string\[\] = \[([^\]]*)\];`).FindSubmatch(src)
	if m == nil {
		t.Fatal("compiler/lexer.fern has no `const NUMERIC_SUFFIXES: string[] = [...];`")
	}
	var compiler []string
	for _, q := range strings.Split(string(m[1]), ",") {
		if s := strings.Trim(strings.TrimSpace(q), `"`); s != "" && s != "char" {
			compiler = append(compiler, s)
		}
	}
	slices.Sort(compiler)
	goSide := slices.Clone(numericSuffixes[1:])
	slices.Sort(goSide)
	if !slices.Equal(compiler, goSide) {
		t.Errorf("NUMERIC_SUFFIXES names %v, numericSuffixes names %v", compiler, goSide)
	}
}
