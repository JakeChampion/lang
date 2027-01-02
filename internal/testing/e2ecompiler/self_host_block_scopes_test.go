package e2ecompiler

import (
	"fmt"
	"strings"
	"testing"
)

// Jumps out of branches, chains of tests, matches and loops. In the last two
// cases, two scopes would cross if each one opened at its first jump.
var blockScopeCases = []struct {
	name string
	src  string
	exit int
}{
	{"else and return", `function f(t: i32): i32 { let r = 0; if (t > 1) { if (t > 5) { return 9; } r = 1; } else { if (t < 0) { return 8; } r = 2; } return r; }
function main(): i32 { return f(7) + f(3) * 10 + f(0) * 20 + f(-1); }`, 67},
	{"or of ands", `function f(a: i32, b: i32): i32 { if (a > 1 && b > 1 || a == b && a > -3) { return 1; } return 2; }
function main(): i32 { return f(2, 2) + f(0, 0) * 3 + f(2, 1) * 9 + f(-4, -4) * 27; }`, 76},
	{"break and continue of an outer loop", `function f(n: i32): i32 {
  let t = 0;
  outer: for i in 0..n {
    for j in 0..n {
      if (j == 3) { continue outer; }
      if (i == 4) { break outer; }
      if (i == j) { continue; }
      if (i + j == 5) { break; }
      t = t + i * j + 1;
    }
    t = t + 10;
  }
  return t;
}
function main(): i32 { return f(6); }`, 25},
	{"return from two loops", `function f(n: i32): i32 {
  let i = 0;
  while (true) {
    let j = 0;
    while (j < n) { if (i * j == 12) { return i * 10 + j; } j = j + 1; }
    i = i + 1;
    if (i > 9) { break; }
  }
  return 9;
}
function main(): i32 { return f(4) + f(2); }`, 52},
	{"match arms in a loop", `enum E { A, B(i32), C(string), D }
function g(k: i32): E { if (k == 0) { return E.A; } if (k == 1) { return E.B(5); } if (k == 2) { return E.C("abc"); } return E.D; }
function main(): i32 {
  let t = 0;
  let s = "";
  for i in 0..9 {
    match (g(i as i32 % 4)) {
      A => { if (i > 5) { break; } t = t + 1; },
      B(n) => { t = t + n; if (n > i as i32) { continue; } t = t + 1; },
      C(w) => { s = s + w; },
      D => { if (t > 12) { break; } }
    }
    t = t + 2;
  }
  return t * 2 + s.len() as i32;
}`, 56},
}

func TestSelfHostBlockScopesX86_64(t *testing.T) {
	cli := newStrictCLI(t)
	for _, tc := range blockScopeCases {
		t.Run(tc.name, func(t *testing.T) {
			if code, _ := cli.runX86(t, cli.emit(t, "x86-64-linux", tc.src)); code != tc.exit {
				t.Errorf("exit %d, want %d", code, tc.exit)
			}
		})
	}
}

func TestSelfHostBlockScopesArm64(t *testing.T) {
	gcc, qemu := arm64Tooling(t)
	cli := newStrictCLI(t)
	for _, tc := range blockScopeCases {
		t.Run(tc.name, func(t *testing.T) {
			if code, _ := runArm64(t, gcc, qemu, cli.emit(t, "arm64-linux", tc.src)); code != tc.exit {
				t.Errorf("exit %d, want %d", code, tc.exit)
			}
		})
	}
}

func TestSelfHostBlockScopesWasm(t *testing.T) {
	cli := newStrictCLI(t)
	for _, tc := range blockScopeCases {
		t.Run(tc.name, func(t *testing.T) {
			if code, _ := runWasm(t, cli.emit(t, "wasm32-wasi", tc.src)); code != tc.exit {
				t.Errorf("exit %d, want %d", code, tc.exit)
			}
		})
	}
}

// Statements that follow one another must not nest. A scope that opens before
// its first jump stays open across the statements before it, and each pass
// that reads the scopes then reads all the locals for each statement.
func TestSelfHostStatementsInARowDoNotNest(t *testing.T) {
	cli := newStrictCLI(t)
	depth := func(ifs int) int {
		var b strings.Builder
		b.WriteString("@noinline\nfunction f(t: i32): i32 {\n")
		for i := range ifs {
			fmt.Fprintf(&b, "  if (t %% %d == 1) { t = t ^ %d; }\n", i+2, i)
		}
		b.WriteString("  return t;\n}\nimport \"std/process\";\nfunction main(): i32 { return f(process.arguments().len() as i32) & 63; }\n")
		return maxBlockDepth(cli.emit(t, "wasm32-wasi", b.String()))
	}
	few, many := depth(5), depth(200)
	t.Logf("depth %d for 5 statements, %d for 200", few, many)
	if many > few {
		t.Errorf("200 statements nest %d deep and 5 nest %d deep", many, few)
	}
}

func maxBlockDepth(wat string) int {
	depth, most := 0, 0
	for _, line := range strings.Split(wat, "\n") {
		word, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch word {
		case "block", "loop", "if":
			depth++
			most = max(most, depth)
		case "end":
			depth--
		}
	}
	return most
}
