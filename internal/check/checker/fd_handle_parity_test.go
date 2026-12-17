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

// semtypesFunction gives the body of a function in compiler/semtypes.fern.
func semtypesFunction(t *testing.T, head string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "semtypes.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatalf("compiler/semtypes.fern has no %q", head)
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatalf("%q has no closing brace", head)
	}
	return body[:end]
}

// fdHandleNames and is_fd_handle_name in compiler/semtypes.fern name the same
// handles: a name that only one of them has is a descriptor that one checker
// lets a program copy or send and the other refuses.
func TestFDHandleNamesMatchCompiler(t *testing.T) {
	body := semtypesFunction(t, "pub function is_fd_handle_name(name: string): boolean {\n")
	var compiler []string
	for _, m := range regexp.MustCompile(`name == "([A-Za-z_]+)"`).FindAllStringSubmatch(body, -1) {
		compiler = append(compiler, m[1])
	}
	if len(compiler) == 0 {
		t.Fatal("is_fd_handle_name names no handle")
	}
	goNames := slices.Clone(fdHandleNames)
	slices.Sort(compiler)
	slices.Sort(goNames)
	if !slices.Equal(compiler, goNames) {
		t.Errorf("is_fd_handle_name names %v, fdHandleNames names %v", compiler, goNames)
	}
}

// handleConstructor and handle_constructor in compiler/semtypes.fern give the
// same builtin for each name: a name that only one of them has is a literal
// that one checker accepts and the other refuses.
func TestHandleConstructorsMatchCompiler(t *testing.T) {
	body := semtypesFunction(t, "pub function handle_constructor(name: string): string {\n")
	compiler := map[string]string{}
	for _, m := range regexp.MustCompile(`name == "([A-Za-z_]+)"\) \{\s*return "([a-z_]+)";`).FindAllStringSubmatch(body, -1) {
		compiler[m[1]] = m[2]
	}
	if len(compiler) == 0 {
		t.Fatal("handle_constructor names no handle")
	}
	native := map[string]string{}
	for _, sd := range builtinStructDecls() {
		if ctor := handleConstructor(sd.Name); ctor != "" {
			native[sd.Name] = ctor
		}
	}
	if !maps.Equal(compiler, native) {
		t.Errorf("handle_constructor gives %v, handleConstructor gives %v", compiler, native)
	}
}
