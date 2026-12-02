package checker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// fdHandleNames and is_fd_handle_name in compiler/semtypes.fern are one
// table: a type that only one of them names is a handle in one checker and a
// plain struct in the other.
func TestFdHandleNamesMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "semtypes.fern"))
	if err != nil {
		t.Fatal(err)
	}
	fn := regexp.MustCompile(`pub function is_fd_handle_name\(name: string\): boolean \{\n  return ([^;]+);\n\}`).FindStringSubmatch(string(raw))
	if fn == nil {
		t.Fatal("compiler/semtypes.fern has no `pub function is_fd_handle_name(name: string): boolean { return ...; }`")
	}
	test := regexp.MustCompile(`^name == "([A-Za-z]+)"$`)
	var got []string
	for _, part := range strings.Split(fn[1], " || ") {
		m := test.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			t.Fatalf("is_fd_handle_name: cannot read the test %q", part)
		}
		if slices.Contains(got, m[1]) {
			t.Errorf("is_fd_handle_name names %s two times", m[1])
		}
		got = append(got, m[1])
	}
	for _, name := range fdHandleNames {
		if !slices.Contains(got, name) {
			t.Errorf("%s: fdHandleNames names it, is_fd_handle_name does not", name)
		}
	}
	for _, name := range got {
		if !slices.Contains(fdHandleNames, name) {
			t.Errorf("%s: is_fd_handle_name names it, fdHandleNames does not", name)
		}
	}
}
