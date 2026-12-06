package e2ecompiler

import (
	"path/filepath"
	"testing"
)

// An enum of unit variants has no count, so an owned parameter of that type
// holds nothing to release and nothing for a new variant to reuse.
var unitEnumParamCases = []struct {
	name      string
	src       string
	maxAllocs int64
}{
	{"inferred-owned", `enum Status { Active, Inactive, Pending }
@noinline
function pick(fuel: i32, p0: Status, p1: i64[]): Status {
    if (fuel <= 0) { return p0; }
    let s: i64[] = [717i64, p1[0], p1[0]];
    let w: i64[] = s.with(0, p1[0]);
    if (fuel == w.len()) { return Active; }
    return p0;
}
function code(s: Status): i32 {
    return match (s) { Active => 1, Inactive => 2, Pending => 3 };
}
function main(): i32 {
    if (code(pick(1, pick(0, Pending, [5i64]), [5i64])) != 3) { return 1; }
    if (code(pick(3, pick(0, Inactive, [5i64]), [5i64])) != 1) { return 2; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 6},
	{"declared-own", `enum Status { Active, Inactive, Pending }
@noinline
function pick(fuel: i32, own p0: Status, p1: i64[]): Status {
    if (fuel <= 0) { return p0; }
    let s: i64[] = [717i64, p1[0], p1[0]];
    let w: i64[] = s.with(0, p1[0]);
    if (fuel == w.len()) { return Active; }
    return p0;
}
function code(s: Status): i32 {
    return match (s) { Active => 1, Inactive => 2, Pending => 3 };
}
function main(): i32 {
    if (code(pick(1, pick(0, Pending, [5i64]), [5i64])) != 3) { return 1; }
    if (code(pick(3, pick(0, Inactive, [5i64]), [5i64])) != 1) { return 2; }
    if (__rc_underflow_count() != 0) { return 99; }
    return 0;
}`, 6},
}

func TestSelfHostUnitEnumParam(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("the CLI driver takes host filesystem paths as argv")
	}
	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatal(err)
	}
	interpBin := buildLangBinForInterp(t)
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	fernBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	for _, tc := range unitEnumParamCases {
		t.Run(tc.name, func(t *testing.T) {
			if want := interpExit(t, interpBin, tc.src); want != 0 {
				t.Fatalf("interpreter = %d, want 0: the case does not hold on the oracle", want)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				t.Run(target, func(t *testing.T) {
					exit, stderr := selfHostCLIRun(t, fernBin, stdlibRoot, tc.src, target)
					if exit != 0 {
						t.Fatalf("exit = %d, want 0 (interp oracle)\n%s", exit, stderr)
					}
					censusWithin(t, tc.name, stderr, tc.maxAllocs)
				})
			}
		})
	}
}
