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
// table: a type that only one of them names owns a descriptor in one
// checker and is a plain struct in the other.
func TestFdHandleNamesMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "semtypes.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	const head = "pub function is_fd_handle_name(name: string): boolean {\n"
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatal("compiler/semtypes.fern has no is_fd_handle_name")
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatal("is_fd_handle_name has no closing brace")
	}
	body = strings.TrimSpace(body[:end])
	ret := regexp.MustCompile(`^return (.+);$`).FindStringSubmatch(body)
	if ret == nil {
		t.Fatalf("is_fd_handle_name is not one `return ...;` statement: %q", body)
	}
	test := regexp.MustCompile(`^name == "([A-Za-z]+)"$`)
	var got []string
	for _, part := range strings.Split(ret[1], " || ") {
		m := test.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			t.Fatalf("is_fd_handle_name: cannot read the test %q", part)
		}
		got = append(got, m[1])
	}
	want := slices.Clone(fdHandleNames)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("is_fd_handle_name names %v, fdHandleNames names %v", got, want)
	}
}
