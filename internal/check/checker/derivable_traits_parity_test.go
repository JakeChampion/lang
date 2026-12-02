package checker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// derivableTraits and derivable_traits in compiler/checker.fern are one list:
// a trait that only one of them names is a derive that one checker accepts
// and the other refuses with E021. The order is the order of the message.
func TestDerivableTraitsMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "checker.fern"))
	if err != nil {
		t.Fatal(err)
	}
	fn := regexp.MustCompile(`function derivable_traits\(\): string\[\] \{\n  return \[([^\]]*)\];\n\}`).FindStringSubmatch(string(raw))
	if fn == nil {
		t.Fatal("compiler/checker.fern has no `function derivable_traits(): string[] { return [...]; }`")
	}
	var compiler []string
	for _, m := range regexp.MustCompile(`"([A-Za-z]+)"`).FindAllStringSubmatch(fn[1], -1) {
		compiler = append(compiler, m[1])
	}
	if !slices.Equal(compiler, derivableTraits) {
		t.Errorf("derivable_traits names %v, derivableTraits names %v", compiler, derivableTraits)
	}
}
