package checker

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/parser"
)

var quotedNameRE = regexp.MustCompile(`"([A-Za-z_][A-Za-z0-9_]*)"`)

func selfHostNameList(t *testing.T, fn string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "checker.fern"))
	if err != nil {
		t.Fatalf("read self-host checker.fern: %v", err)
	}
	src := string(b)
	at := strings.Index(src, "function "+fn+"(")
	if at < 0 {
		at = strings.Index(src, "const "+fn+": ")
	}
	if at < 0 {
		t.Fatalf("cannot find %s in compiler/checker.fern, so this test proves nothing", fn)
	}
	open := strings.Index(src[at:], "[\n")
	if alt := strings.Index(src[at:], "in ["); alt >= 0 && (open < 0 || alt < open) {
		open = alt + 3
	}
	end := strings.Index(src[at+open:], "]")
	if open < 0 || end < 0 {
		t.Fatalf("cannot find %s's name list", fn)
	}
	var out []string
	for _, m := range quotedNameRE.FindAllStringSubmatch(src[at+open:at+open+end], -1) {
		out = append(out, m[1])
	}
	if len(out) == 0 {
		t.Fatalf("%s's list parsed empty, so this test would fail on everything", fn)
	}
	sort.Strings(out)
	return out
}

func sameNames(t *testing.T, what string, native, selfHost []string) {
	t.Helper()
	sort.Strings(native)
	if strings.Join(native, ",") != strings.Join(selfHost, ",") {
		t.Errorf("%s differ:\n  native:    %s\n  self-host: %s", what, strings.Join(native, " "), strings.Join(selfHost, " "))
	}
}

func TestSelfHostRegisteredIntrinsicsMatch(t *testing.T) {
	prog, err := parser.Parse(`function main(): i32 { return 0; }`)
	if err != nil {
		t.Fatalf("parse probe: %v", err)
	}
	info, err := Check(prog)
	if err != nil {
		t.Fatalf("check probe: %v", err)
	}
	var native []string
	for name := range info.FuncSigs {
		if strings.HasPrefix(name, "__") && !strings.HasPrefix(name, "__method_") {
			native = append(native, name)
		}
	}
	registered := map[string]bool{}
	for _, name := range selfHostNameList(t, "REGISTERED_INTRINSICS") {
		registered[name] = true
	}
	addLaneBuiltins(t, selfHostSection(t, "checker.fern", regexp.MustCompile(`(?s)function is_registered_intrinsic\(.*?\n\}`)), registered)
	selfHost := slices.Sorted(maps.Keys(registered))
	sameNames(t, "registered intrinsics", native, selfHost)
}
