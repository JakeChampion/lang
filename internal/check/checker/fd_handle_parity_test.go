package checker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// fdHandleNames and is_descriptor_name in compiler/typeinfo.fern name the same
// handles: a name that only one of them has is a descriptor that one checker
// lets a program copy or send and the other refuses.
func TestFDHandleNamesMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "typeinfo.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	const head = "pub function is_descriptor_name(name: string): boolean {\n"
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatal("compiler/typeinfo.fern has no is_descriptor_name")
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatal("is_descriptor_name has no closing brace")
	}
	var compiler []string
	for _, m := range regexp.MustCompile(`name == "([A-Za-z_]+)"`).FindAllStringSubmatch(body[:end], -1) {
		compiler = append(compiler, m[1])
	}
	if len(compiler) == 0 {
		t.Fatal("is_descriptor_name names no handle")
	}
	goNames := slices.Clone(fdHandleNames)
	slices.Sort(compiler)
	slices.Sort(goNames)
	if !slices.Equal(compiler, goNames) {
		t.Errorf("is_descriptor_name names %v, fdHandleNames names %v", compiler, goNames)
	}
}
