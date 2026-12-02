package checker

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// displayOwners and display_owner in compiler/typeinfo.fern map the same types:
// a pair that only one of them has is a `to_string` that one checker resolves
// and the other refuses, or resolves to a different builtin.
func TestDisplayOwnersMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "typeinfo.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	const head = "pub function display_owner(name: string): string {\n"
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatal("compiler/typeinfo.fern has no display_owner")
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatal("display_owner has no closing brace")
	}
	compiler := map[string]string{}
	pair := regexp.MustCompile(`if \(name == "([a-z0-9]+)"\) \{\s*return "([a-z0-9]+)";`)
	for _, m := range pair.FindAllStringSubmatch(body[:end], -1) {
		compiler[m[1]] = m[2]
	}
	if len(compiler) == 0 {
		t.Fatal("display_owner maps no type")
	}
	if !maps.Equal(compiler, displayOwners) {
		t.Errorf("display_owner maps %v, displayOwners maps %v", compiler, displayOwners)
	}
}

// Each type that displayOwners maps shows with the builtin of its owner.
func TestDisplayOwnerToStringIsOwnerBuiltin(t *testing.T) {
	for name, owner := range displayOwners {
		got, ok := builtinScalarMethod(name, "to_string")
		want, _ := builtinScalarMethod(owner, "to_string")
		if !ok || got != want || want == "" {
			t.Errorf("%s.to_string resolves to %q (%v), want %q, the builtin of %s", name, got, ok, want, owner)
		}
	}
	if _, ok := builtinScalarMethod("i8", "to_string"); ok {
		t.Error("i8.to_string resolves to a builtin, but no table names i8")
	}
	if got, _ := builtinScalarMethod("boolean", "to_string"); got != "__method_boolean_to_string" {
		t.Errorf("boolean.to_string resolves to %q", got)
	}
}
