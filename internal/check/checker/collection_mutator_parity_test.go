package checker

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// pureCollectionMutators and is_collection_mutator in compiler/checker.fern
// are one table: a method that only one of them names gets E055 for an unused
// result in one checker and no diagnostic in the other.
func TestCollectionMutatorsMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "checker.fern"))
	if err != nil {
		t.Fatal(err)
	}
	fn := regexp.MustCompile(`function is_collection_mutator\(field: string\): boolean \{\n  return ([^;]+);\n\}`).FindStringSubmatch(string(raw))
	if fn == nil {
		t.Fatal("compiler/checker.fern has no `function is_collection_mutator(field: string): boolean { return ...; }`")
	}
	test := regexp.MustCompile(`^field == "([a-z_]+)"$`)
	got := map[string]bool{}
	for _, part := range strings.Split(fn[1], " || ") {
		m := test.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			t.Fatalf("is_collection_mutator: cannot read the test %q", part)
		}
		if got[m[1]] {
			t.Errorf("is_collection_mutator names %s two times", m[1])
		}
		got[m[1]] = true
	}
	// The self-host rule tests the receiver type, not the name of the callee,
	// so the Go table can only name methods of Map and Array.
	want := map[string]bool{}
	callee := regexp.MustCompile(`^__method_(Map|Array)_[a-z_]+$`)
	for name, method := range pureCollectionMutators {
		if !callee.MatchString(name) {
			t.Errorf("pureCollectionMutators: %s is not a method of Map or Array", name)
		}
		want[method] = true
	}
	for _, method := range sortedNames(want) {
		if !got[method] {
			t.Errorf("%s: the Go checker gives E055, is_collection_mutator does not name it", method)
		}
	}
	for _, method := range sortedNames(got) {
		if !want[method] {
			t.Errorf("%s: is_collection_mutator names it, the Go checker does not give E055", method)
		}
	}
}

func sortedNames(m map[string]bool) []string {
	return slices.Sorted(maps.Keys(m))
}
