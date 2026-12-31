package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

const registerGapProg = `
// The arm with the first loop reads none of the values x0 to x23, and the
// blocks of that arm are between their definitions and their reads.
@noinline function arms(data: i32[], first: bool, seed: i32): i32 {
    let x0 = seed * 2 ^ 0;
    let x1 = seed * 3 ^ 1;
    let x2 = seed * 4 ^ 2;
    let x3 = seed * 5 ^ 3;
    let x4 = seed * 6 ^ 4;
    let x5 = seed * 7 ^ 5;
    let x6 = seed * 8 ^ 6;
    let x7 = seed * 9 ^ 7;
    let x8 = seed * 10 ^ 8;
    let x9 = seed * 11 ^ 9;
    let x10 = seed * 12 ^ 10;
    let x11 = seed * 13 ^ 11;
    let x12 = seed * 14 ^ 12;
    let x13 = seed * 15 ^ 13;
    let x14 = seed * 16 ^ 14;
    let x15 = seed * 17 ^ 15;
    let x16 = seed * 18 ^ 16;
    let x17 = seed * 19 ^ 17;
    let x18 = seed * 20 ^ 18;
    let x19 = seed * 21 ^ 19;
    let x20 = seed * 22 ^ 20;
    let x21 = seed * 23 ^ 21;
    let x22 = seed * 24 ^ 22;
    let x23 = seed * 25 ^ 23;
    let total = 0;
    if (first) {
        let a = 1;
        let b = 2;
        let c = 3;
        let d = 5;
        for k in 0..data.len() {
            let t = a + data[k];
            a = b ^ k;
            b = c + t;
            c = d - k;
            d = t ^ 7;
            total += a * 3 + d;
        }
        total += a + b * 3 + c * 5 + d * 7;
    } else {
        for v in data {
            for turn in 0..2 {
                total = total ^ v + turn;
                total = total * 3 + x0;
                total = total * 3 + x1;
                total = total * 3 + x2;
                total = total * 3 + x3;
                total = total * 3 + x4;
                total = total * 3 + x5;
                total = total * 3 + x6;
                total = total * 3 + x7;
                total = total * 3 + x8;
                total = total * 3 + x9;
                total = total * 3 + x10;
                total = total * 3 + x11;
                total = total * 3 + x12;
                total = total * 3 + x13;
                total = total * 3 + x14;
                total = total * 3 + x15;
                total = total * 3 + x16;
                total = total * 3 + x17;
                total = total * 3 + x18;
                total = total * 3 + x19;
                total = total * 3 + x20;
                total = total * 3 + x21;
                total = total * 3 + x22;
                total = total * 3 + x23;
            }
        }
    }
    return total;
}

// The same work with one value at a time in an array.
@noinline function model(data: i32[], first: bool, seed: i32): i32 {
    let total = 0;
    if (first) {
        let s = [1, 2, 3, 5];
        for k in 0..data.len() {
            let t = s[0] + data[k];
            s = [s[1] ^ k, s[2] + t, s[3] - k, t ^ 7];
            total += s[0] * 3 + s[3];
        }
        return total + s[0] + s[1] * 3 + s[2] * 5 + s[3] * 7;
    }
    for v in data {
        for turn in 0..2 {
            total = total ^ v + turn;
            for n in 0..24 {
                total = total * 3 + (seed * (n + 2) ^ n);
            }
        }
    }
    return total;
}

function main(): i32 {
    let data: i32[] = [];
    for k in 0..50 {
        data = data.append(k * 37 % 101 - 20);
        for seed in -3..4 {
            if (arms(data, true, seed) != model(data, true, seed)) { return 1; }
            if (arms(data, false, seed) != model(data, false, seed)) { return 2; }
        }
    }
    return 0;
}
`

func TestSelfHostRegisterGap(t *testing.T) {
	selfHostRunOnEveryTarget(t, registerGapProg)
}

// The values that one arm of a branch reads are dead in the other arm. The
// variables of the loop in that arm, which are phis, use their registers.
func TestSelfHostRegisterGapShape(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "gap.fern")
	if err := os.WriteFile(src, []byte(registerGapProg), 0o644); err != nil {
		t.Fatal(err)
	}
	// With one interval for each value, the counts are 21 and 24.
	for target, most := range map[string]int{"x86-64-linux": 18, "arm64-linux": 14} {
		cmd := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", filepath.Join(dir, target+".s"), src, h.stdlib)
		cmd.Env = append(os.Environ(), "FERN_SSA_ALLOC=arms")
		dump, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", target, err, dump)
		}
		if !regexp.MustCompile(`(?m)^  v\d+ \[.* reg \d+$`).Match(dump) {
			t.Fatalf("%s: no allocation in the dump:\n%s", target, dump)
		}
		slots := regexp.MustCompile(`(?m)^  v\d+ \[.* slot \d+$`).FindAll(dump, -1)
		if len(slots) > most {
			t.Errorf("%s: %d values of arms are in frame slots, want %d at most:\n%s", target, len(slots), most, dump)
		}
	}
}

// Three values cross the hot loop of color_row and have no read in it. They
// must leave the saved registers to four values that the loop reads.
func TestSelfHostRegisterGapLeavesLoopHomes(t *testing.T) {
	h := selfHostCLIForHost(t)
	src := filepath.Join("..", "..", "..", "bench", "jpeg_decode.fern")
	cmd := exec.Command(h.cli, "-target", "arm64-linux", "-emit", "asm", "-o", filepath.Join(t.TempDir(), "jpeg.s"), src, h.stdlib)
	cmd.Env = append(os.Environ(), "FERN_SSA_ALLOC=jpeg__color_row")
	dump, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, dump)
	}
	if copies := regexp.MustCompile(`(?m)^ +v\d+ = copy v\d+$`).FindAll(dump, -1); len(copies) < 4 {
		t.Errorf("color_row has %d loop copies, want 4 at least: %q", len(copies), copies)
	}
}

// The loop variable of the sort with the most weight finds no free register.
// It takes one from values that weigh less together.
func TestSelfHostValueTakesRegisterFromLighterValues(t *testing.T) {
	h := selfHostCLIForHost(t)
	src := filepath.Join("..", "..", "..", "bench", "sort_ints.fern")
	cmd := exec.Command(h.cli, "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(t.TempDir(), "sort.s"), src, h.stdlib)
	cmd.Env = append(os.Environ(), "FERN_SSA_ALLOC=main")
	dump, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, dump)
	}
	slots := regexp.MustCompile(`(?m)^  v\d+ \[.* w=(\d+) slot \d+$`).FindAllSubmatch(dump, -1)
	if len(slots) == 0 {
		t.Fatalf("no frame slot in the dump:\n%s", dump)
	}
	for _, m := range slots {
		// The weight of the loop variable is 11400, and that of the next value 5632.
		if w, _ := strconv.Atoi(string(m[1])); w > 8000 {
			t.Errorf("a value of weight %d is in a frame slot: %s", w, m[0])
		}
	}
}

const phiWebProg = `
struct At { columns: i32[], parts: i32[], above: i32, below: i32, part: i32 }

@noinline function few(data: [u8], at: At, to: i32): i32 {
    let sum = 0;
    for x in 0..to {
        sum += data[at.above + at.columns[x]] as i32 - data[at.below + at.columns[x]] as i32 + at.part;
    }
    return sum;
}

// The sum of the inner loop is live over the call of few, and the row counter
// holds the last saved register.
@noinline function rows(data: [u8], columns: i32[], parts: i32[], count: i32, width: i32): i32 {
    let sum = 0;
    for row in 0..count {
        let at = At { columns: columns, parts: parts, above: row * width, below: (row + 1) * width, part: row & 1 };
        for x in 0..width {
            sum += data[at.above + at.columns[x]] as i32 + data[at.below + at.columns[x]] as i32;
        }
        sum += few(data, at, 3);
    }
    return sum;
}

function main(): i32 {
    let width = 7;
    let data = __alloc_u8(width * 6);
    for i in 0..data.len() { data = data.with(i, (i * 31 % 251) as u8); }
    let columns = __alloc_i32(width);
    for x in 0..width { columns = columns.with(x, x * 3 % width); }
    let want = 0;
    for row in 0..5 {
        for x in 0..width { want += data[row * width + x] as i32 + data[(row + 1) * width + x] as i32; }
        for x in 0..3 { want += data[row * width + columns[x]] as i32 - data[(row + 1) * width + columns[x]] as i32 + (row & 1); }
    }
    return if rows(data, columns, columns, 5, width) == want { 0 } else { 1 };
}
`

func TestSelfHostPhiWebTakesRegister(t *testing.T) {
	selfHostRunOnEveryTarget(t, phiWebProg)
}

// The sum of the inner loop and its next value share one slot, so no one of
// them gains a register. Together they take the register of the row counter.
func TestSelfHostPhiWebTakesRegisterShape(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "web.fern")
	if err := os.WriteFile(src, []byte(phiWebProg), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(h.cli, "-O", "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(dir, "web.s"), src, h.stdlib)
	cmd.Env = append(os.Environ(), "FERN_SSA_ALLOC=rows")
	dump, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, dump)
	}
	slots := regexp.MustCompile(`(?m)^  v\d+ \[.* w=(\d+) slot \d+$`).FindAllSubmatch(dump, -1)
	if len(slots) == 0 {
		t.Fatalf("no frame slot in the dump:\n%s", dump)
	}
	for _, m := range slots {
		// The sum and its next value weigh 272 and 256, and the row counter 96.
		if w, _ := strconv.Atoi(string(m[1])); w > 200 {
			t.Errorf("a value of weight %d is in a frame slot: %s", w, m[0])
		}
	}
}
