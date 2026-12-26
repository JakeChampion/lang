package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// part, mixed and level have lane operands and read no memory. Each has
// three callers, which is too many for a body that only its callers share.
// Each is a leaf, so sum has no call to them.
const inlineLaneLeafProg = `import "std/simd";

function part(a: u16x8, b: u16x8): u16x8 {
    return simd.shr_u16x8(simd.sub_sat_u16x8(a, b), 6);
}
function mixed(a: u16x8, b: u16x8, weight: i32): u16x8 {
    let w = simd.splat_u16x8(weight);
    let rest = simd.splat_u16x8(256) - w;
    return part(a * rest + b * w + simd.splat_u16x8(128), simd.splat_u16x8(64));
}
function level(a: u16x8): i32 {
    let low = simd.and_u16x8(a, simd.splat_u16x8(255));
    let high = simd.shr_u16x8(a, 8);
    let sum = part(low + high + simd.splat_u16x8(300), simd.splat_u16x8(3));
    return __u16x8_lane(sum, 0) as i32 + __u16x8_lane(sum, 7) as i32;
}
@noinline function sum(n: i32): i32 {
    let total = 0;
    for i in 0..n {
        let a = simd.splat_u16x8(i * 7);
        let b = simd.splat_u16x8(200 - i);
        let first = mixed(a, b, 64);
        let second = mixed(b, first, 192);
        let third = part(mixed(first, second, 100), simd.splat_u16x8(1));
        total += level(first) + level(second) + level(third);
    }
    return total % 251;
}
function main(): i32 {
    return sum(9);
}
`

func TestSelfHostInlineLaneLeaf(t *testing.T) {
	h := selfHostCLIForHost(t)
	interpBin := buildLangBinForInterp(t)
	want := interpExit(t, interpBin, inlineLaneLeafProg)
	dir := t.TempDir()
	src := filepath.Join(dir, "lanes.fern")
	if err := os.WriteFile(src, []byte(inlineLaneLeafProg), 0o644); err != nil {
		t.Fatal(err)
	}
	call := map[string]string{"x86-64-linux": "call __fn_", "arm64-linux": "bl __fn_"}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		out := filepath.Join(dir, target+".s")
		if combined, err := exec.Command(h.cli, "-O", "-target", target, "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		body := condBranchBody(t, string(asm), "sum")
		for _, leaf := range []string{"part", "mixed", "level"} {
			if strings.Contains(body, call[target]+leaf) {
				t.Errorf("%s: sum still calls %s, a lane leaf:\n%s", target, leaf, body)
			}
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
