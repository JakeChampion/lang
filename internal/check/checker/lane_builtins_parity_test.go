package checker

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// registerLaneBuiltins and is_lane_builtin in compiler/checker.fern name the
// same lane built-ins: a name that only one of them has is a call that one
// checker accepts and the other refuses.
func TestLaneBuiltinsMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "checker.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	const head = "function is_lane_builtin(name: string): boolean {\n"
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatal("compiler/checker.fern has no is_lane_builtin")
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatal("is_lane_builtin has no closing brace")
	}
	body = body[:end]
	compiler := map[string]bool{}
	for _, m := range regexp.MustCompile(`"(__[a-z0-9_]+)"`).FindAllStringSubmatch(body, -1) {
		if compiler[m[1]] {
			t.Errorf("is_lane_builtin names %q two times", m[1])
		}
		compiler[m[1]] = true
	}
	if len(compiler) == 0 {
		t.Fatal("is_lane_builtin names no built-in")
	}

	c := &checker{info: &Info{FuncSigs: map[string]*ast.FuncType{}}}
	c.registerLaneBuiltins()
	goNames := map[string]bool{}
	for name := range c.info.FuncSigs {
		goNames[name] = true
	}

	if !maps.Equal(compiler, goNames) {
		for _, name := range slices.Sorted(maps.Keys(goNames)) {
			if !compiler[name] {
				t.Errorf("%s: the Go checker registers it, is_lane_builtin does not name it", name)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(compiler)) {
			if !goNames[name] {
				t.Errorf("%s: is_lane_builtin names it, the Go checker does not register it", name)
			}
		}
	}
}
