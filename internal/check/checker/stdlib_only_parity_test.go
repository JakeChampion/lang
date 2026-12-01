package checker

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// StdlibOnlyBuiltins and stdlib_only_wrapper in compiler/checker.fern are one
// list: a builtin that only one of them reserves is E097 in one checker and
// accepted by the other.
func TestStdlibOnlyBuiltinsMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "checker.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	const head = "function stdlib_only_wrapper(name: string): string {\n"
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatal("compiler/checker.fern has no stdlib_only_wrapper")
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatal("stdlib_only_wrapper has no closing brace")
	}
	body = body[:end]
	pair := regexp.MustCompile(`if \(name == ("[a-z0-9_]+")\) \{\n\s*return ("(?:[^"\\]|\\.)*");\n\s*\}`)
	got := map[string]string{}
	for _, m := range pair.FindAllStringSubmatch(body, -1) {
		name, err := strconv.Unquote(m[1])
		if err != nil {
			t.Fatalf("name %s: %v", m[1], err)
		}
		wrapper, err := strconv.Unquote(m[2])
		if err != nil {
			t.Fatalf("wrapper of %s: %v", name, err)
		}
		if _, dup := got[name]; dup {
			t.Errorf("stdlib_only_wrapper names %q two times", name)
		}
		got[name] = wrapper
	}
	if len(got) == 0 {
		t.Fatal("stdlib_only_wrapper has no `if (name == ...) { return ...; }` pair")
	}
	if strings.Count(body, "if (name ==") != len(got) {
		t.Fatalf("stdlib_only_wrapper has %d tests of the name, but this test reads %d pairs", strings.Count(body, "if (name =="), len(got))
	}
	if !maps.Equal(got, StdlibOnlyBuiltins) {
		for name, want := range StdlibOnlyBuiltins {
			if got[name] != want {
				t.Errorf("%s: the compiler gives %q, the Go checker %q", name, got[name], want)
			}
		}
		for name, wrapper := range got {
			if _, ok := StdlibOnlyBuiltins[name]; !ok {
				t.Errorf("%s: the compiler gives %q, the Go checker has no row", name, wrapper)
			}
		}
	}
}
