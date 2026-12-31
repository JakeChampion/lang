package checker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// derivableTraits and derivables in compiler/dyntraits.fern are one list: a
// trait that only one of them names is a derive that one checker accepts and
// the other refuses with E021. The order is the order of the message.
func TestDerivableTraitsMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "dyntraits.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	find := func(what, pattern string) string {
		t.Helper()
		m := regexp.MustCompile(pattern).FindStringSubmatch(src)
		if m == nil {
			t.Fatalf("compiler/dyntraits.fern has no %s", what)
		}
		return m[1]
	}
	variant := regexp.MustCompile(`[A-Za-z]+Derive\b`)
	declared := variant.FindAllString(find("`pub enum Derivable`", `(?s)pub enum Derivable \{(.*?)\n\}`), -1)
	listed := variant.FindAllString(find("list in `derivables`", `function derivables\(\): Derivable\[\] \{\n  \[([^\]]*)\]`), -1)
	names := map[string]string{}
	for _, m := range regexp.MustCompile(`(\w+Derive) => "(\w+)"`).FindAllStringSubmatch(
		find("`derivable_name`", `(?s)function derivable_name\(.*?\{(.*?)\n\}`), -1) {
		names[m[1]] = m[2]
	}
	if !slices.Equal(declared, listed) {
		t.Errorf("Derivable declares %v, derivables lists %v", declared, listed)
	}
	var compiler []string
	for _, v := range listed {
		compiler = append(compiler, names[v])
	}
	if !slices.Equal(compiler, derivableTraits) {
		t.Errorf("derivables names %v, derivableTraits names %v", compiler, derivableTraits)
	}
}
