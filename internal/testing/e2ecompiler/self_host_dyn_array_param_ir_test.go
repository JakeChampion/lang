package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

const dynArrayParamPrelude = `trait Sh { function (self: Self) area(): i32; }
struct C { r: i32 }
struct R { w: i32, h: i32 }
impl Sh for C { function (self: Self) area(): i32 { return self.r * self.r; } }
impl Sh for R { function (self: Self) area(): i32 { return self.w * self.h; } }
`

var dynArrayParamIRCases = []struct {
	name string
	main string
}{
	{"param-two-index", `function total(xs: (dyn Sh)[]): i32 { return xs[0].area() + xs[1].area(); }
function main(): i32 { let s: (dyn Sh)[] = [C { r: 3 }, R { w: 2, h: 5 }]; return total(s); }`},
	{"param-while", `function total(xs: (dyn Sh)[]): i32 { let acc: i32 = 0; let i: i32 = 0; while (i < xs.len()) { acc = acc + xs[i].area(); i = i + 1; } return acc; }
function main(): i32 { let s: (dyn Sh)[] = [C { r: 3 }, R { w: 2, h: 5 }]; return total(s); }`},
	{"param-for", `function total(xs: (dyn Sh)[]): i32 { let acc: i32 = 0; for x in xs { acc = acc + x.area(); } return acc; }
function main(): i32 { let s: (dyn Sh)[] = [C { r: 2 }, R { w: 2, h: 3 }, C { r: 3 }]; return total(s); }`},
	{"param-scalar", `function one(x: (dyn Sh)): i32 { return x.area(); }
function main(): i32 { let v: dyn Sh = R { w: 2, h: 5 }; return one(v); }`},
}

func TestSelfHostDynArrayParamIR(t *testing.T) {
	cli := buildSelfHostCLI(t)
	interpBin := buildLangBinForInterp(t)
	for _, tc := range dynArrayParamIRCases {
		t.Run(tc.name, func(t *testing.T) {
			src := dynArrayParamPrelude + tc.main + "\n"
			want := interpExit(t, interpBin, src)
			for _, target := range []string{"x86-64-linux", "wasm32-wasi"} {
				if stderr, code := cli.exitOf(t, src, target); code != want {
					t.Errorf("%s on %s exited %d, want %d (interp oracle)\n%s", tc.name, target, code, want, stderr)
				}
			}
		})
	}
}

func TestSelfHostDynFnTypeParamParsesX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := writeSelfHostAsmProject(t)
	asmRun, err := os.ReadFile(filepath.Join("../../../compiler", "drivers/asm_run.fern"))
	if err != nil {
		t.Fatalf("read asm_run.fern: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "drivers/asm_run.fern"), asmRun, 0o644); err != nil {
		t.Fatalf("write asm_run.fern: %v", err)
	}
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_run.fern", "driver")
	src := []byte(dynArrayParamPrelude +
		"function apply(f: (dyn Sh) => i32, x: dyn Sh): i32 { return f(x); }\n" +
		"function area_of(s: dyn Sh): i32 { return s.area(); }\n" +
		"function main(): i32 { let q: dyn Sh = R { w: 2, h: 5 }; return apply(area_of, q); }\n")
	asm := runCapture(t, gcc, runner, driverBin, src)
	if len(asm) == 0 {
		t.Fatal("self-host compiler emitted 0 bytes for a `(dyn Trait) => R` param — parse regression (#5267 follow-up)")
	}
}
