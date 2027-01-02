package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each function gives one constant for each entry of a switch. main compares
// each answer with an array of the answers.
const constantSwitchSource = `
enum Op { A0, A1, A2, A3, A4, B0, B1, B2, B3, B4, C0, C1, C2, C3, C4, D0, D1, D2, D3, D4 }

@noinline function group_of(op: Op): i32 {
    return match (op) { A0 | A1 | A2 | A3 | A4 => 0, B0 | B1 | B2 | B3 | B4 => 1, C0 | C1 | C2 | C3 | C4 => 2, D0 | D1 | D2 | D3 | D4 => 255 };
}

@noinline function odd(op: Op): bool {
    return match (op) { A1 | A3 | B1 | B3 | C1 | C3 | D1 | D3 => true, A0 | A2 | A4 | B0 | B2 | B4 | C0 | C2 | C4 | D0 | D2 | D4 => false };
}

// The constants do not fit in a byte.
@noinline function large(op: Op): i32 {
    return match (op) { A0 | A1 | A2 | A3 | A4 => -1, B0 | B1 | B2 | B3 | B4 => 256, C0 | C1 | C2 | C3 | C4 => 7, D0 | D1 | D2 | D3 | D4 => 2147483647 };
}

@noinline function wide(op: Op): i64 {
    return match (op) { A0 | A1 | A2 | A3 | A4 => 5i64, B0 | B1 | B2 | B3 | B4 => 200i64, C0 | C1 | C2 | C3 | C4 => 0i64, D0 | D1 | D2 | D3 | D4 => 9i64 };
}

// The work after the match reads the constant through a phi.
@noinline function joined(op: Op, k: i32): i32 {
    let n = match (op) { A0 | A1 | A2 | A3 | A4 => 3, B0 | B1 | B2 | B3 | B4 => 5, C0 | C1 | C2 | C3 | C4 => 7, D0 | D1 | D2 | D3 | D4 => 11 };
    return n * k + 1;
}

// One group does more work than a constant.
@noinline function mixed(op: Op, k: i32): i32 {
    return match (op) { A0 | A1 | A2 | A3 | A4 => k * 3, B0 | B1 | B2 | B3 | B4 => 5, C0 | C1 | C2 | C3 | C4 => 7, D0 | D1 | D2 | D3 | D4 => 5 };
}

@noinline function summed(ops: Op[]): i32 {
    let s = 0;
    for op in ops {
        let w = match (op) { A0 | A1 | A2 | A3 | A4 => 1, B0 | B1 | B2 | B3 | B4 => 10, C0 | C1 | C2 | C3 | C4 => 100, D0 | D1 | D2 | D3 | D4 => 200 };
        s += w;
    }
    return s;
}

@noinline function chosen(k: i32): bool {
    return k == -3 || k == -1 || k == 2 || k == 4 || k == 60;
}

// The low half of k is the value of the test, and its high half is not zero.
@noinline function narrowed(k: i64): bool {
    let n = k as i32;
    return n == 0 || n == 1 || n == 2 || n == 4 || n == 9;
}

function main(): i32 {
    let ops: Op[] = [A0, A1, A2, A3, A4, B0, B1, B2, B3, B4, C0, C1, C2, C3, C4, D0, D1, D2, D3, D4];
    for i in 0..20 {
        let g = i / 5;
        let op = ops[i];
        if (group_of(op) != [0, 1, 2, 255][g]) { return 1; }
        if (odd(op) != (i % 5 == 1 || i % 5 == 3)) { return 2; }
        if (large(op) != [-1, 256, 7, 2147483647][g]) { return 3; }
        if (wide(op) != [5i64, 200i64, 0i64, 9i64][g]) { return 4; }
        if (joined(op, i) != [3, 5, 7, 11][g] * i + 1) { return 5; }
        if (mixed(op, i) != [i * 3, 5, 7, 5][g]) { return 6; }
    }
    if (summed(ops) != 1555) { return 7; }
    for k in -70..140 {
        let want = false;
        for c in [-3, -1, 2, 4, 60] {
            if (c == k) { want = true; }
        }
        if (chosen(k) != want) { return 8; }
        want = false;
        for c in [0, 1, 2, 4, 9] {
            if (c == k) { want = true; }
        }
        if (narrowed(k as i64 + 12884901888i64) != want || narrowed(k as i64) != want) { return 9; }
    }
    if (chosen(-2147483648) || chosen(2147483647)) { return 10; }
    return 0;
}
`

func TestSelfHostConstantSwitch(t *testing.T) {
	heapBoxes(t)
	selfHostRunOnEveryTarget(t, constantSwitchSource)
}

// A match of constants of one byte has no jump through a table. A match of
// larger constants has the jump, and one block for each constant.
func TestSelfHostConstantSwitchShape(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(constantSwitchSource), 0o644); err != nil {
		t.Fatal(err)
	}
	jumps := map[string]string{"x86-64-linux": "jmp *%rdx", "arm64-linux": "br x16"}
	loads := map[string]string{"x86-64-linux": "movzbl 8(", "arm64-linux": "ldrb w"}
	for target, jump := range jumps {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"group_of", "odd", "wide", "joined", "summed", "chosen"} {
			if body := tailCallBody(t, string(asm), name); strings.Contains(body, jump) {
				t.Errorf("%s: %s has a jump through a table:\n%s", target, name, body)
			}
		}
		if body := tailCallBody(t, string(asm), "group_of"); strings.Count(body, loads[target]) != 1 {
			t.Errorf("%s: group_of does not read a table of bytes one time:\n%s", target, body)
		}
		if body := tailCallBody(t, string(asm), "odd"); strings.Contains(body, loads[target]) {
			t.Errorf("%s: odd reads a table, not the bits of a word:\n%s", target, body)
		}
		large := tailCallBody(t, string(asm), "large")
		returns := len(regexp.MustCompile(`(?m)^    ret$`).FindAllString(large, -1))
		if !strings.Contains(large, jump) || returns > 5 {
			t.Errorf("%s: large has %d returns, want one for each of its four constants and one for the default at most:\n%s", target, returns, large)
		}
	}
}
