package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// mix holds 24 lane constants across its loop, and x86-64 has 16 lane
// registers, so some constants live in the frame. Each constant is one operand
// of one instruction of the loop.
const laneSlotOperandProg = `import "std/simd";

@noinline function mix(px: u8[]): i32 {
    let k0 = simd.splat_u16x8(3);
    let k1 = simd.splat_u16x8(10);
    let k2 = simd.splat_u16x8(17);
    let k3 = simd.splat_u16x8(24);
    let k4 = simd.splat_u16x8(31);
    let k5 = simd.splat_u16x8(38);
    let k6 = simd.splat_u16x8(45);
    let k7 = simd.splat_u16x8(52);
    let k8 = simd.splat_u16x8(59);
    let k9 = simd.splat_u16x8(66);
    let k10 = simd.splat_u16x8(73);
    let k11 = simd.splat_u16x8(80);
    let k12 = simd.splat_u16x8(87);
    let k13 = simd.splat_u16x8(94);
    let k14 = simd.splat_u16x8(101);
    let k15 = simd.splat_u16x8(108);
    let k16 = simd.splat_u16x8(115);
    let k17 = simd.splat_u16x8(122);
    let k18 = simd.splat_u16x8(129);
    let k19 = simd.splat_u16x8(136);
    let j0 = simd.splat_i16x8(-900);
    let j1 = simd.splat_i16x8(5);
    let j2 = simd.splat_i16x8(1200);
    let j3 = simd.splat_i16x8(9);
    let acc = simd.splat_u16x8(0);
    let sacc = simd.splat_i16x8(0);
    let n = 0;
    while (n + 16 <= px.len()) {
        let v = simd.load_u16x8(px, n);
        let a = (v + k0) * k1 + k2 * v;
        let b = simd.sub_sat_u16x8(a, k3) + simd.sub_sat_u16x8(k4, v);
        let c = simd.min_u16x8(simd.max_u16x8(b, k5), k6) - k7 + (k8 - b);
        let d = simd.avg_u16x8(c, k9) + simd.add_sat_u16x8(k10, c);
        let e = simd.and_u16x8(simd.eq_u16x8(d, k11), k12) + simd.and_u16x8(simd.ne_u16x8(d, k13), k14);
        let f = simd.and_u16x8(simd.lt_u16x8(d, k15), k16) + simd.and_u16x8(simd.lt_u16x8(k17, d), k18);
        let s = simd.load_i16x8(px, n);
        let g = simd.and_i16x8(simd.lt_i16x8(s, j0), j1) + simd.and_i16x8(simd.lt_i16x8(j2, s), j3);
        sacc = sacc + g;
        acc = acc + d + e + f;
        n += 16;
    }
    return (__u16x8_lane(acc, 0) as i32 + __u16x8_lane(acc, 3) as i32 * 3 + __u16x8_lane(acc, 7) as i32 * 5 + __i16x8_lane(sacc, 2) as i32 * 7 + 1000) % 251;
}

function main(): i32 {
    let px = __alloc_u8(96);
    for i in 0..96 {
        px = px.with(i, (i * 37 + 11) as u8);
    }
    return mix(px);
}
`

// On x86-64, a lane value with no register is the last source of its
// instruction from the frame. Only the first source of a subtract or of a
// compare needs a register.
func TestSelfHostLaneSlotIsAnOperand(t *testing.T) {
	h := selfHostCLIForHost(t)
	interpBin := buildLangBinForInterp(t)
	want := interpExit(t, interpBin, laneSlotOperandProg)
	dir := t.TempDir()
	src := filepath.Join(dir, "slot.fern")
	if err := os.WriteFile(src, []byte(laneSlotOperandProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "slot.s")
	if combined, err := exec.Command(h.cli, "-O", "-target", "x86-64-linux", "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
		t.Fatalf("emitting: %v\n%s", err, combined)
	}
	asm, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	body := condBranchBody(t, string(asm), "mix")
	operands := regexp.MustCompile(`(?m)^\s+vp\w+ -\d+\(%rbp\), %xmm\d+, %xmm\d+$`).FindAllString(body, -1)
	if len(operands) < 10 {
		t.Errorf("mix has %d instructions with a frame slot as the last source, want 10 or more\n%s", len(operands), body)
	}
	if reloads := regexp.MustCompile(`(?m)^\s+movupd -\d+\(%rbp\), %xmm2$`).FindAllString(body, -1); len(reloads) != 0 {
		t.Errorf("mix loads %d last sources from the frame into %%xmm2, want 0\n%s", len(reloads), body)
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
