package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// knownCompares has one function for each integer compare that its operands
// decide, and their names.
func knownCompares() (string, []string) {
	var b strings.Builder
	var names, trues, falses []string
	add := func(name, typ, test string, holds bool) {
		fmt.Fprintf(&b, "@noinline function %s(a: %s): bool { return %s; }\n", name, typ, test)
		names = append(names, name)
		call := fmt.Sprintf("%s(n as %s)", name, typ)
		if holds {
			trues = append(trues, call)
		} else {
			falses = append(falses, call)
		}
	}
	for _, typ := range []string{"i32", "u32", "i64", "u64"} {
		for _, op := range []struct {
			name, text string
			holds      bool
		}{{"eq", "==", true}, {"ne", "!=", false}, {"lt", "<", false}, {"le", "<=", true}, {"gt", ">", false}, {"ge", ">=", true}} {
			add("self_"+op.name+"_"+typ, typ, "a "+op.text+" a", op.holds)
		}
	}
	for _, typ := range []string{"u32", "u64"} {
		add("below_"+typ, typ, "a < 0"+typ, false)
		add("from_"+typ, typ, "a >= 0"+typ, true)
		add("over_"+typ, typ, "0"+typ+" > a", false)
		add("upto_"+typ, typ, "0"+typ+" <= a", true)
	}
	// These compares have two results.
	b.WriteString("@noinline function signed(a: i32): bool { return a < 0; }\n")
	b.WriteString("@noinline function zero(a: u32): bool { return a <= 0u32; }\n")
	b.WriteString("@noinline function tail(s: string, n: i32): i32 { return match s[n:] { Some(t) => t.len(), None => -1 }; }\n")
	b.WriteString("function main(): i32 {\n  for n in 0..3 {\n")
	for i, c := range trues {
		fmt.Fprintf(&b, "    if !%s { return %d; }\n", c, 10+i)
	}
	for i, c := range falses {
		fmt.Fprintf(&b, "    if %s { return %d; }\n", c, 60+i)
	}
	b.WriteString("  }\n  if signed(1) || !signed(-1) || zero(1u32) || !zero(0u32) { return 1; }\n")
	b.WriteString("  if tail(\"abc\", 0) != 3 || tail(\"abc\", 1) != 2 || tail(\"abc\", 3) != 0 || tail(\"abc\", 4) != -1 || tail(\"\", 0) != 0 { return 2; }\n")
	b.WriteString("  return 0;\n}\n")
	return b.String(), names
}

// An integer compare of a value with itself, and an unsigned compare with
// zero that has one result, are constants on each target.
func TestSelfHostKnownCompares(t *testing.T) {
	prog, names := knownCompares()
	cli := buildSelfHostCLI(t)
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "known.fern")
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	compare := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)^\s+(cmp|test|set)`),
		"arm64-linux":  regexp.MustCompile(`(?m)^\s+(cmp|tst|cset)\b`),
		"wasm32-wasi":  regexp.MustCompile(`i(32|64)\.(eqz?|ne|[lg][te]_[su])\b`),
	}
	for target, re := range compare {
		raw, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		body := func(name string) string {
			if target == "wasm32-wasi" {
				if bodies := wasmFuncBodies(string(raw), "$"+name+" "); len(bodies) == 1 {
					return bodies[0]
				}
				return ""
			}
			return functionListing(string(raw), "__fn_"+name)
		}
		for _, name := range names {
			if fn := body(name); fn == "" || re.MatchString(fn) {
				t.Errorf("%s: %s has a compare, or no body:\n%s", target, name, fn)
			}
		}
		for _, name := range []string{"signed", "zero"} {
			if fn := body(name); fn == "" || regexp.MustCompile(`(?m)(mov\w* [$#]?[01]\b|i32\.const [01])\s*(,.*)?\n\s+ret`).MatchString(fn) {
				t.Errorf("%s: %s is a constant, or has no body:\n%s", target, name, fn)
			}
		}
	}
	same := regexp.MustCompile(`cmp (x\d+), (x\d+)\n`)
	raw, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range same.FindAllStringSubmatch(functionListing(string(raw), "__fn_tail"), -1) {
		if m[1] == m[2] {
			t.Errorf("tail compares the length with itself: %s", m[0])
		}
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "known-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if out, code := h.runProduced(t, tg, bin); code != 0 {
			t.Errorf("%s: exit %d\n%s", tg.target, code, out)
		}
	}
}
