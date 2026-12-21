package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var selfHostRangePatternCases = []struct {
	name string
	main string
}{
	{"exclusive", `function cls(x: i32): i32 {
    match (x) {
        1..5 => { return 1; },
        5..10 => { return 2; },
        _ => { return 0; },
    }
    return 0 - 1;
}
function main(): i32 { return cls(3) * 100 + cls(5) * 10 + cls(9); }`},
	{"inclusive", `function cls(x: i32): i32 {
    match (x) {
        1..=5 => { return 1; },
        6..=10 => { return 2; },
        _ => { return 0; },
    }
    return 0 - 1;
}
function main(): i32 { return cls(5) * 100 + cls(10) * 10 + cls(11); }`},
	{"expr-form", `function cls(x: i32): i32 {
    return match (x) { 0..10 => 1, 10..20 => 2, _ => 0 };
}
function main(): i32 { return cls(5) * 100 + cls(15) * 10 + cls(25); }`},
	{"range-literal-mix", `function cls(x: i32): i32 {
    match (x) {
        0 => { return 9; },
        1..10 => { return 1; },
        _ => { return 0; },
    }
    return 0 - 1;
}
function main(): i32 { return cls(0) * 10 + cls(5) + cls(50); }`},
	{"guarded-range", `function cls(x: i32): i32 {
    match (x) {
        1..100 when x % 2 == 0 => { return 1; },
        1..100 => { return 2; },
        _ => { return 0; },
    }
    return 0 - 1;
}
function main(): i32 { return cls(4) * 100 + cls(5) * 10 + cls(200); }`},
	{"u8-range", `function cls(b: u8): i32 {
    return match (b) { 0..=31 => 1, 32..127 => 2, 200..=255 => 3, _ => 0 };
}
function main(): i32 { return cls(31) * 100 + cls(126) * 10 + cls(255) + cls(127) + cls(199); }`},
	{"u32-range-above-i32", `function cls(x: u32): i32 {
    match (x) {
        3000000000..=4000000000 => { return 1; },
        0..10 => { return 2; },
        _ => { return 0; },
    }
    return 0 - 1;
}
function main(): i32 { return cls(3500000000) * 100 + cls(9) * 10 + cls(4000000001) + cls(2999999999); }`},
	{"u64-range-across-i64", `function cls(x: u64): i32 {
    return match (x) { 5..=9223372036854775808 => 1, 9223372036854775809..18446744073709551615 => 2, _ => 0 };
}
function main(): i32 { return cls(7) * 100 + cls(9223372036854775808) * 10 + cls(18446744073709551614) + cls(4) + cls(18446744073709551615); }`},
	{"u64-payload-range-across-i64", `function cls(o: Option[u64]): i32 {
    return match (o) { Some(5..=9223372036854775808) => 1, Some(_) => 2, None => 0 };
}
function main(): i32 { return cls(Some(7)) * 100 + cls(Some(9223372036854775809)) * 10 + cls(None); }`},
	{"i32-payload-range", `function cls(o: Option[i32]): i32 {
    return match (o) { Some(5..=10) => 1, Some(-3..0) => 2, Some(_) => 3, None => 0 };
}
function main(): i32 { return cls(Some(10)) * 100 + cls(Some(-1)) * 10 + cls(Some(0)) + cls(None); }`},
	{"f64-payload-range", `function cls(o: Option[f64]): i32 {
    return match (o) { Some(0.5..=1.5) => 1, Some(1.5..2.5) => 2, Some(_) => 3, None => 0 };
}
function main(): i32 { return cls(Some(1.5)) * 100 + cls(Some(2.0)) * 10 + cls(Some(2.5)) + cls(None); }`},
}

func TestSelfHostRangePatternX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)
	dir := writeSelfHostAsmProject(t)
	src, err := os.ReadFile(filepath.Join("../../../compiler", "drivers/asm_run.fern"))
	if err != nil {
		t.Fatalf("read asm_run.fern: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "drivers/asm_run.fern"), src, 0o644); err != nil {
		t.Fatalf("write asm_run.fern: %v", err)
	}
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_run.fern", "driver")

	for _, tc := range selfHostRangePatternCases {
		t.Run(tc.name, func(t *testing.T) {
			prog := []byte(tc.main + "\n")
			want := interpExit(t, interpBin, string(prog))
			asm := runCapture(t, gcc, runner, driverBin, prog)
			if len(asm) == 0 {
				t.Fatal("self-host compiler emitted 0 bytes")
			}
			progBin := buildBin(t, gcc, dir, tc.name, string(asm))
			var cmd *exec.Cmd
			if len(runner) == 0 {
				cmd = exec.Command(progBin)
			} else {
				cmd = exec.Command(runner[0], append(runner[1:], progBin)...)
			}
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != want {
				t.Errorf("%s exited %d, want %d (interp oracle)", tc.name, code, want)
			}
		})
	}
}
