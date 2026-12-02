package ambient

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// bagMethods and BAG_METHODS in compiler/ambient.fern map the same builtins:
// a pair that only one side has makes the two checkers suggest different fixes.
func TestBagMethodsMatchCompiler(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "ambient.fern"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const BAG_METHODS: string\[\] = \[([^\]]*)\];`).FindSubmatch(src)
	if m == nil {
		t.Fatal("compiler/ambient.fern has no `const BAG_METHODS: string[] = [...];`")
	}
	var names []string
	for _, q := range strings.Split(string(m[1]), ",") {
		names = append(names, strings.Trim(strings.TrimSpace(q), `"`))
	}
	if len(names)%2 != 0 {
		t.Fatalf("BAG_METHODS has %d names, not a list of pairs", len(names))
	}
	compiler := map[string]string{}
	for i := 0; i < len(names); i += 2 {
		if _, dup := compiler[names[i]]; dup {
			t.Errorf("BAG_METHODS names %q two times", names[i])
		}
		compiler[names[i]] = names[i+1]
	}
	if !maps.Equal(compiler, bagMethods) {
		t.Errorf("BAG_METHODS maps %v, bagMethods maps %v", compiler, bagMethods)
	}
}
