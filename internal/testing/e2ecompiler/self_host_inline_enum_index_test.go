package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const inlineEnumIndexProgram = `enum Kind { Add, Mul, Load, Stop }

struct Node { kind: Kind, xs: i32[] }

function cost(ks: Kind[], i: i32): i32 {
  return match ks[i] { Add => 1, Mul => 3, _ => 0 };
}

function width(n: Node): i32 {
  return match n.kind { Load => 8, Stop => 0, _ => 4 };
}

@noinline
function sum_costs(ks: Kind[]): i32 {
  let n = 0;
  for i in 0..ks.len() {
    n += cost(ks, i);
  }
  return n;
}

@noinline
function first_and_last(ks: Kind[]): i32 {
  return cost(ks, 0) * 10 + cost(ks, ks.len() - 1);
}

@noinline
function second(ks: Kind[]): i32 {
  return cost(ks, 1);
}

@noinline
function sum_widths(ns: Node[]): i32 {
  let n = 0;
  for x in ns {
    n += width(x);
  }
  return n;
}

@noinline
function two_widths(a: Node, b: Node): i32 {
  return width(a) * width(b);
}

@noinline
function one_width(a: Node): i32 {
  return width(a);
}

function main(): i32 {
  let ks = [Mul, Add, Load, Add];
  let a = Node { kind: Load, xs: [1] };
  let b = Node { kind: Add, xs: [] };
  return sum_costs(ks) + first_and_last(ks) + second(ks) + sum_widths([a, b, a]) + two_widths(a, b) + one_width(b);
}
`

// An enum with no payload is a word, so a function that reads one from an
// array or from a record is a leaf, as a function that reads a number is.
func TestSelfHostInlineEnumIndexRead(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "enum_index.fern")
	if err := os.WriteFile(src, []byte(inlineEnumIndexProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	callers := map[string][]string{
		"cost":  {"sum_costs", "first_and_last", "second"},
		"width": {"sum_widths", "two_widths", "one_width"},
	}
	for target, call := range map[string]string{"x86-64-linux": "call __fn_", "arm64-linux": "bl __fn_"} {
		path := filepath.Join(dir, target+".s")
		out, err := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", path, src, h.stdlib).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", target, err, out)
		}
		asm, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for callee, names := range callers {
			for _, caller := range names {
				if strings.Contains(condBranchBody(t, string(asm), caller), call+callee) {
					t.Errorf("%s: %s still calls %s", target, caller, callee)
				}
			}
		}
	}
	const want = 5 + 31 + 1 + 20 + 32 + 4
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "enum-index-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, code := h.runProduced(t, tg, bin); code != want {
			t.Errorf("%s: exit = %d, want %d", tg.target, code, want)
		}
	}
}
