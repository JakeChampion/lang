package parser

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// typeKeywords and is_type_keyword in compiler/parser.fern name the same
// keywords: a keyword that only one of them has is a call such as
// `u16.default()` that one parser reads and the other refuses with P001.
func TestTypeKeywordsMatchCompiler(t *testing.T) {
	compiler := fernNamesOf(t, "parser.fern", "function is_type_keyword(name: string): bool {\n")
	var goNames []string
	for name := range typeKeywords {
		goNames = append(goNames, name)
	}
	slices.Sort(goNames)
	if !slices.Equal(compiler, goNames) {
		t.Errorf("is_type_keyword names %v, typeKeywords names %v", compiler, goNames)
	}
}

// fernNamesOf returns, sorted, each name that the predicate with header head
// in compiler/file compares with, and each lane type when it calls
// typeinfo.lanes_width.
func fernNamesOf(t *testing.T, file, head string) []string {
	t.Helper()
	var names []string
	body := fernBody(t, file, head)
	for _, m := range regexp.MustCompile(`== "([a-z0-9()]+)"`).FindAllStringSubmatch(body, -1) {
		names = append(names, m[1])
	}
	if strings.Contains(body, "lanes_width(") {
		lanes := fernBody(t, "typeinfo.fern", "pub function lanes_width(t: string): i32 {\n")
		for _, m := range regexp.MustCompile(`t == "([a-z0-9()]+)"`).FindAllStringSubmatch(lanes, -1) {
			names = append(names, m[1])
		}
	}
	if len(names) == 0 {
		t.Fatalf("%s in compiler/%s names nothing", strings.TrimSpace(head), file)
	}
	slices.Sort(names)
	return names
}

func fernBody(t *testing.T, file, head string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", file))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatalf("compiler/%s has no %q", file, strings.TrimSpace(head))
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatalf("%q in compiler/%s has no closing brace", strings.TrimSpace(head), file)
	}
	return body[:end]
}
