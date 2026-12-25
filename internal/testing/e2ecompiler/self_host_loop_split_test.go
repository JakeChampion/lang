package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const loopSplitProg = `@noinline function mix(xs: i64[], seed: i64): i64 {
    let k0: i64 = seed * 3 + 1;
    let k1: i64 = seed * 5 + 2;
    let k2: i64 = seed * 7 + 3;
    let k3: i64 = seed * 9 + 4;
    let k4: i64 = seed * 11 + 5;
    let k5: i64 = seed * 13 + 6;
    let acc: i64 = 0;
    let i: i32 = 0;
    while (i < xs.len()) {
        let x = xs[i];
        acc = acc + k0 * x + (k1 ^ acc) + k2 * x + (k3 ^ acc) + k4 * x + (k5 ^ acc);
        acc = acc ^ (k0 + x) ^ (k1 + x) ^ (k2 + x) ^ (k3 + x) ^ (k4 + x) ^ (k5 + x);
        let j: i64 = 0;
        while (j < 8) {
            let t0 = acc + j;
            let t1 = t0 * 3 + j;
            let t2 = t1 * 5 + j;
            let t3 = t2 * 7 + j;
            let t4 = t3 * 9 + j;
            let t5 = t4 * 11 + j;
            let t6 = t5 * 13 + j;
            let t7 = t6 * 15 + j;
            let t8 = t7 * 17 + j;
            acc = acc ^ t0 ^ t1 ^ t2 ^ t3 ^ t4 ^ t5 ^ t6 ^ t7 ^ t8;
            j = j + 1;
        }
        acc = acc + (k0 & acc) + (k1 & acc) + (k2 & acc) + (k3 & acc) + (k4 & acc) + (k5 & acc);
        i = i + 1;
    }
    return acc;
}

function main(): i32 {
    let xs: i64[] = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12];
    let v = mix(xs, 3);
    return ((v % 251 + 251) % 251) as i32;
}
`

// On x86-64 the outer loop of mix reads six values that its inner loop
// carries with no read, and the inner loop has no register for them. The
// allocator splits them around the inner loop: a frame cell holds each one,
// and the rest of the outer loop keeps it in a register. The program gives
// the same result on each target.
func TestSelfHostLoopSplit(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "split.fern")
	if err := os.WriteFile(src, []byte(loopSplitProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "x86.s")
	cmd := exec.Command(h.cli, "-O", "-target", "x86-64-linux", "-emit", "asm", "-o", out, src, h.stdlib)
	cmd.Env = append(os.Environ(), "FERN_SSA_ALLOC=mix")
	listing, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("emitting: %v\n%s", err, listing)
	}
	if !strings.Contains(string(listing), "FERN_SSA_ALLOC: mix") {
		t.Fatalf("no allocation of mix in the listing:\n%s", listing)
	}
	if !strings.Contains(string(listing), "= frame_cell") {
		t.Errorf("mix has no value split around its inner loop:\n%s", listing)
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		run := exec.Command(bin)
		if len(tg.runner) > 0 {
			run = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		_ = run.Run()
		if got := run.ProcessState.ExitCode(); got != 122 {
			t.Errorf("%s: exit %d, want 122", tg.target, got)
		}
	}
}

const loopSplitOnceReadProg = `import "std/deflate";

function main(): i32 {
    let input: u8[] = [];
    let seed = 12345;
    for i in 0..60000 {
        seed = seed * 1103515245 + 12345 & 2147483647;
        input = input.append(((seed >> 16 & 15) + 97) as u8);
    }
    let Ok(got) = deflate.zlib_decode(deflate.zlib_compress(input, 6), input.len()) else {
        return 120;
    };
    for i in 0..input.len() {
        if (got[i] != input[i]) {
            return 121;
        }
    }
    return got.len() % 97;
}
`

// The chain loop of zlib's longest reads its limit, the base of prev and the
// first two bytes of the scan once a step, after the inner loop of the match.
// A split of one of them puts a load where the loop had one read, so the
// allocator splits only the value whose load is on the cold side.
func TestSelfHostLoopSplitKeepsOnceReadValues(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "once.fern")
	if err := os.WriteFile(src, []byte(loopSplitOnceReadProg), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(h.cli, "-O", "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(dir, "x86.s"), src, h.stdlib)
	cmd.Env = append(os.Environ(), "FERN_SSA_ALLOC=zlib__longest")
	listing, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("emitting: %v\n%s", err, listing)
	}
	if !strings.Contains(string(listing), "FERN_SSA_ALLOC: zlib__longest") {
		t.Fatalf("no allocation of zlib__longest in the listing:\n%s", listing)
	}
	// One split is a cell for its store and a cell for its load.
	if got := strings.Count(string(listing), "= frame_cell"); got > 2 {
		t.Errorf("zlib__longest has %d frame cells, want at most the 2 of one split:\n%s", got, listing)
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		run := exec.Command(bin)
		if len(tg.runner) > 0 {
			run = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		_ = run.Run()
		if got := run.ProcessState.ExitCode(); got != 60000%97 {
			t.Errorf("%s: exit %d, want %d", tg.target, got, 60000%97)
		}
	}
}
