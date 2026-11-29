package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const loopEntrySplitProg = `import "std/deflate";

function text(n: i32): u8[] {
    let words: string[] = ["the ", "of ", "and ", "a ", "to ", "in ", "is ", "you ", "that ", "it "];
    let out: u8[] = [];
    let seed = 12345;
    while (out.len() < n) {
        seed = seed * 1103515245 + 12345 & 2147483647;
        let w = words[(seed >> 16) % words.len()].as_bytes();
        for i in 0..w.len() {
            out = out.append(w[i]);
        }
    }
    return out;
}

function main(): i32 {
    let input = text(20000);
    let acc = 0;
    for _ in 0..2 {
        let z = deflate.deflate(input);
        let Ok(got) = deflate.inflate(z, input.len()) else {
            return 120;
        };
        for i in 0..input.len() {
            if (got.out[i] != input[i]) {
                return 121;
            }
        }
        acc = acc + got.out.len();
    }
    return acc % 97;
}
`

// On x86-64 the token loop of std/deflate is spliced into main. The array
// that the loop scans lives for the whole function in a frame slot. A copy
// before the loop that reads it most takes a free saved register, so the
// loop reads a register. The round trip gives the input back on each target.
func TestSelfHostLoopEntrySplit(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "entry.fern")
	if err := os.WriteFile(src, []byte(loopEntrySplitProg), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(h.cli, "-O", "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(dir, "x86.s"), src, h.stdlib)
	cmd.Env = append(os.Environ(), "FERN_SSA_ALLOC=main")
	listing, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("emitting: %v\n%s", err, listing)
	}
	if !strings.Contains(string(listing), "FERN_SSA_ALLOC: main") {
		t.Fatalf("no allocation of main in the listing:\n%s", listing)
	}
	if !strings.Contains(string(listing), " = copy v") {
		t.Errorf("main has no value copied before a loop:\n%s", listing)
	}
	want := 2 * 20000 % 97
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
		if got := run.ProcessState.ExitCode(); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
}
