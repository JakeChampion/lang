package checker

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// registerLaneBuiltins and lane_builtin_names in compiler/typeinfo.fern name
// the same lane built-ins: a name that only one of them has is a call that one
// checker accepts and the other refuses.
func TestLaneBuiltinsMatchCompiler(t *testing.T) {
	compiler := map[string]bool{}
	for _, name := range selfHostLaneBuiltins(t) {
		if compiler[name] {
			t.Errorf("lane_builtin_names names %q two times", name)
		}
		compiler[name] = true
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
				t.Errorf("%s: the Go checker registers it, lane_builtin_names does not name it", name)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(compiler)) {
			if !goNames[name] {
				t.Errorf("%s: lane_builtin_names names it, the Go checker does not register it", name)
			}
		}
	}
}

// selfHostLaneBuiltins reads lane_builtin_names in compiler/typeinfo.fern, the
// one list of the lane built-ins in the self-host compiler.
func selfHostLaneBuiltins(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "typeinfo.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	const head = "pub function lane_builtin_names(): string[] {\n"
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatal("compiler/typeinfo.fern has no lane_builtin_names")
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatal("lane_builtin_names has no closing brace")
	}
	var out []string
	for _, m := range regexp.MustCompile(`"(__[a-z0-9_]+)"`).FindAllStringSubmatch(body[:end], -1) {
		out = append(out, m[1])
	}
	if len(out) == 0 {
		t.Fatal("lane_builtin_names names no built-in")
	}
	return out
}

var laneListUseRE = regexp.MustCompile(`\b(?:lane_builtin_names\(\)|is_lane_builtin\(name\))`)

// addLaneBuiltins adds the lane built-ins to out when src reads their list.
// A gate that harvests the quoted names of a section calls it, because the
// section names them only through that call.
func addLaneBuiltins(t *testing.T, src string, out map[string]bool) {
	t.Helper()
	if !laneListUseRE.MatchString(src) {
		return
	}
	for _, name := range selfHostLaneBuiltins(t) {
		out[name] = true
	}
}

// addCCallShims adds the `__c_callN` built-ins to out when src reads their
// list. ircore.c_call_shims builds the names, so no section quotes them.
func addCCallShims(t *testing.T, src string, out map[string]bool) {
	t.Helper()
	if !strings.Contains(src, "ircore.c_call_shims()") {
		return
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "ircore.fern"))
	if err != nil {
		t.Fatal(err)
	}
	const head = "pub function c_call_shims(): string[] {\n"
	at := strings.Index(string(raw), head)
	if at < 0 {
		t.Fatal("compiler/ircore.fern has no c_call_shims")
	}
	body := string(raw)[at+len(head):]
	body = body[:strings.Index(body, "\n}\n")]
	for _, part := range []string{`for arity in 0..=6 {`, `"__c_call" + util.i32_to_string(arity)`, `base + "_f32"`, `base + "_f64"`, `"__c_callv"`} {
		if !strings.Contains(body, part) {
			t.Fatalf("c_call_shims no longer has %q: change addCCallShims to build the same names", part)
		}
	}
	for arity := 0; arity <= 6; arity++ {
		base := fmt.Sprintf("__c_call%d", arity)
		out[base], out[base+"_f32"], out[base+"_f64"] = true, true, true
	}
	out["__c_callv"] = true
}
