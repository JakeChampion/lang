package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const loopLengthProg = `import "std/process";

@noinline function pick(a: i32[], s: string, ix: i32[]): i32 {
    let t: i32 = 0;
    for k in 0..ix.len() {
        t = t + a[ix[k]] + s[ix[k]] as i32;
    }
    return t;
}
@noinline function bytes(b: u8[], ix: i32[]): i32 {
    let t: i32 = 0;
    for k in 0..ix.len() {
        t = t + b[ix[k]] as i32;
    }
    return t;
}
@noinline function grow(a0: i32[], ix: i32[]): i32 {
    let a = a0;
    let t: i32 = 0;
    for k in 0..ix.len() {
        t = t + a[ix[k]];
        a = a.append(t);
    }
    return t + a.len();
}
@noinline function scan(a: i32[]): i32 {
    let t: i32 = 0;
    let i: i32 = 0;
    while (i < a.len()) {
        t = a[i] - t;
        i += 1;
    }
    return t;
}
@noinline function same(x: i32): i32 {
    return x;
}
@noinline function scan_call(a: i32[]): i32 {
    let t: i32 = 0;
    let i: i32 = 0;
    while (i < a.len()) {
        t = t + same(a[i]);
        i += 1;
    }
    return t;
}
function main(): i32 {
    let n: i32 = process.arguments().len();
    let a = [10, 20, 30, 40];
    let none: i32[] = [];
    if (n == 2) {
        return pick(a, "abcd", [1, 4]);
    }
    if (n == 3) {
        return pick(a, "ab", [1, 3]);
    }
    if (n == 4) {
        return grow(a, [0, 9]);
    }
    let raw: u8[] = [7, 200, 13];
    if (n == 5) {
        return bytes(raw, [2, 3]);
    }
    let empty: i32[] = [];
    return pick(a, "abcd", [3, 0, 2]) + pick(empty, "", none) + grow(a, [0, 4, 5]) + bytes(raw, [1, 2, 1]) - 813 + scan(a) + scan(empty) - 20 + scan_call(a) - 100;
}
`

// A checked read of an array or a string in a loop that cannot change a
// length compares its index with one load of the length before the loop,
// on arm64, and a byte read loads from the address of the elements. A loop
// that grows the array still loads the length on each trip. The length load
// in the head of `while (i < a.len())` moves before the loop, so the loop
// ends in one conditional branch. The result of `scan` depends on the order of
// its steps, so the loop gets no vector code. A call in the loop keeps the load in the
// head. An index out of range still aborts with the message of an array or
// of a string.
func TestSelfHostLoopLengthLoad(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "loop.fern")
	if err := os.WriteFile(src, []byte(loopLengthProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "arm64.s")
	if combined, err := exec.Command(h.cli, "-O", "-target", "arm64-linux", "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
		t.Fatalf("emitting: %v\n%s", err, combined)
	}
	asm, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	// A check that loads the length itself compares the index with x6.
	ownLoad := regexp.MustCompile(`cmp x\d+, x6\n`)
	if body := condBranchBody(t, string(asm), "pick"); ownLoad.MatchString(body) || !strings.Contains(body, "bl __fern_oob_abort") || !strings.Contains(body, "bl __fern_str_oob_abort") {
		t.Errorf("pick loads a length in a check, or has lost a check:\n%s", body)
	}
	// A byte read loads from two registers: the address of the elements,
	// formed before the loop, and the index.
	if body := condBranchBody(t, string(asm), "bytes"); ownLoad.MatchString(body) || !regexp.MustCompile(`ldrb w\d+, \[x\d+, x\d+\]\n`).MatchString(body) {
		t.Errorf("bytes loads a length in a check, or reads a byte through an add:\n%s", body)
	}
	if body := condBranchBody(t, string(asm), "grow"); !ownLoad.MatchString(body) {
		t.Errorf("grow compares with a length from before the loop that grows the array:\n%s", body)
	}
	firstWord := regexp.MustCompile(`ldr x\d+, \[x\d+, #0\]\n`)
	backJump := regexp.MustCompile(`\n    b \.Lssa_`)
	if body := condBranchBody(t, string(asm), "scan"); len(firstWord.FindAllString(body, -1)) != 1 || backJump.MatchString(body) {
		t.Errorf("scan loads the length in its loop, or jumps back to the head:\n%s", body)
	}
	if body := condBranchBody(t, string(asm), "scan_call"); !backJump.MatchString(body) {
		t.Errorf("scan_call moves the length load over a call in its loop:\n%s", body)
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		for _, run := range []struct {
			args []string
			code int
			text string
		}{
			{nil, 23, ""},
			{[]string{"x"}, 134, "array index out of range"},
			{[]string{"x", "y"}, 134, "string index out of range"},
			{[]string{"x", "y", "z"}, 134, "array index out of range"},
			{[]string{"x", "y", "z", "w"}, 134, "array index out of range"},
		} {
			cmd := exec.Command(bin, run.args...)
			if len(tg.runner) > 0 {
				cmd = exec.Command(tg.runner[0], append(append(tg.runner[1:], bin), run.args...)...)
			}
			got, _ := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); code != run.code || !strings.Contains(string(got), run.text) {
				t.Errorf("%s %v: exit %d, output %q; want exit %d with %q", tg.target, run.args, code, got, run.code, run.text)
			}
		}
	}
}

// The inner loop starts at an element of `starts`, so only the inner loop has
// a version without checks, and its test reads the length of `data`.
const innerLoopLengthProg = `import "std/process";
@noinline function words(data: u8[], starts: i32[], width: i32): u32 {
    let t = 0u32;
    for x in 0..starts.len() {
        let at = starts[x];
        let v = 0u32;
        for b in 0..width { v = v << 8 | data[at + b] as u32; }
        t = t ^ v;
    }
    t
}
function main(): i32 {
    let n = process.arguments().len();
    let data: u8[] = [0, 0, 0, 1, 0, 0, 0, 6, 9];
    if n == 2 { return words(data, [0, 6], 4) as i32; }
    if n == 3 { return words(data, [-1], 4) as i32; }
    if n == 4 { return words(data, [0], 10) as i32; }
    if words(data, [], 4) != 0 || words(data, [0, 99], 0) != 0 { return 1; }
    words(data, [0, 4, 5], n + 2) as i32
}
`

// On arm64, the test in front of an inner loop uses the length that the outer
// loop has from before its first pass.
func TestSelfHostInnerLoopTestUsesTheLength(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "inner.fern")
	if err := os.WriteFile(src, []byte(innerLoopLengthProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "arm64.s")
	if combined, err := exec.Command(h.cli, "-O", "-target", "arm64-linux", "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
		t.Fatalf("emitting: %v\n%s", err, combined)
	}
	asm, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	body := condBranchBody(t, string(asm), "words")
	if n := len(regexp.MustCompile(`ldr(?:sw)? [wx]\d+, \[x\d+, #0\]\n`).FindAllString(body, -1)); n != 2 {
		t.Errorf("words loads a length %d times, want one load for each of its two arrays:\n%s", n, body)
	}
	if n := strings.Count(body, "ldrb w"); n != 2 {
		t.Errorf("words has %d byte reads, want one in each version of the inner loop:\n%s", n, body)
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		for _, run := range []struct {
			args []string
			code int
			text string
		}{
			{nil, 6, ""},
			{[]string{"x"}, 134, "array index out of range"},
			{[]string{"x", "y"}, 134, "array index out of range"},
			{[]string{"x", "y", "z"}, 134, "array index out of range"},
		} {
			cmd := exec.Command(bin, run.args...)
			if len(tg.runner) > 0 {
				cmd = exec.Command(tg.runner[0], append(append(tg.runner[1:], bin), run.args...)...)
			}
			got, _ := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); code != run.code || !strings.Contains(string(got), run.text) {
				t.Errorf("%s %v: exit %d, output %q; want exit %d with %q", tg.target, run.args, code, got, run.code, run.text)
			}
		}
	}
}
