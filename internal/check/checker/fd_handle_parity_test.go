package checker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// fdHandleNames and is_fd_handle_name in compiler/semtypes.fern name the same
// handles: a name that only one of them has is a descriptor that one checker
// lets a program copy or send and the other refuses.
func TestFDHandleNamesMatchCompiler(t *testing.T) {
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
	var compiler []string
	for _, m := range regexp.MustCompile(`name == "([A-Za-z_]+)"`).FindAllStringSubmatch(body[:end], -1) {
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
