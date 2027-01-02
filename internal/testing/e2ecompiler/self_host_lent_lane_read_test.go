package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// viewed reads each lane vector through a view of the array, and direct
// reads the array. A lend of a whole array has the bytes of the array, so the
// two functions are the same code: the loop has a version with no checks. Only
// the number in the label of the abort block is different.
const lentLaneReadProg = `import "std/process";
import "std/simd";

struct Gray { width: i32, height: i32, pixels: u8[] }

@noinline function viewed(g: Gray): i32 {
    let count = g.width * g.height;
    let acc = simd.splat_u16x8(0);
    let n = 0;
    while (n + 16 <= count) {
        acc = acc + simd.load_view_u16x8(g.pixels, n);
        n += 16;
    }
    return __u16x8_lane(acc, 0) as i32 + __u16x8_lane(acc, 7) as i32;
}
@noinline function direct(g: Gray): i32 {
    let count = g.width * g.height;
    let acc = simd.splat_u16x8(0);
    let n = 0;
    while (n + 16 <= count) {
        acc = acc + simd.load_u16x8(g.pixels, n);
        n += 16;
    }
    return __u16x8_lane(acc, 0) as i32 + __u16x8_lane(acc, 7) as i32;
}
function main(): i32 {
    let px = __alloc_u8(80);
    for i in 0..80 {
        px = px.with(i, (i * 3) as u8);
    }
    let g = Gray { width: process.arguments().len() + 9, height: process.arguments().len() + 7, pixels: px };
    return (viewed(g) + direct(g) * 3) % 251;
}
`

func TestSelfHostLentLaneReadReadsTheArray(t *testing.T) {
	h := selfHostCLIForHost(t)
	interpBin := buildLangBinForInterp(t)
	want := interpExit(t, interpBin, lentLaneReadProg)
	dir := t.TempDir()
	src := filepath.Join(dir, "lent.fern")
	if err := os.WriteFile(src, []byte(lentLaneReadProg), 0o644); err != nil {
		t.Fatal(err)
	}
	abortLabel := regexp.MustCompile(`(__fern_oob_abort)\.\d+`)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		out := filepath.Join(dir, target+".s")
		if combined, err := exec.Command(h.cli, "-O", "-target", target, "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		listing := abortLabel.ReplaceAllString(string(asm), "$1")
		viewed := strings.ReplaceAll(condBranchBody(t, listing, "viewed"), "viewed", "direct")
		direct := condBranchBody(t, listing, "direct")
		if viewed != direct {
			t.Errorf("%s: a lane read through a lend of the array is not the read of the array\nviewed:\n%s\ndirect:\n%s", target, viewed, direct)
		}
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
		if got := run.ProcessState.ExitCode(); got != want {
			t.Errorf("%s: exit %d, want %d (the interpreter's)", tg.target, got, want)
		}
	}
}
