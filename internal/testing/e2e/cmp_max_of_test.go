package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var maxOfCases = []struct {
	name string
	main string
	want int
}{
	{"i32-max-min", `pub trait Ord { function (self: Self) cmp(other: Self): i32; }
impl Ord for i32 { function (self: Self) cmp(other: Self): i32 { if (self < other) { return 0 - 1; } if (self > other) { return 1; } return 0; } }
function max_of[T: Ord](xs: T[]): Option[T] { if (xs.len() == 0) { return None; } let best: T = xs[0]; let i: i32 = 1; while (i < xs.len()) { if (xs[i].cmp(best) > 0) { best = xs[i]; } i = i + 1; } return Some(best); }
function min_of[T: Ord](xs: T[]): Option[T] { if (xs.len() == 0) { return None; } let best: T = xs[0]; let i: i32 = 1; while (i < xs.len()) { if (xs[i].cmp(best) < 0) { best = xs[i]; } i = i + 1; } return Some(best); }
function unwrap(o: Option[i32]): i32 { match (o) { Some(v) => { return v; }, None => { return 0 - 1; } } }
function main(): i32 { let a: i32[] = [3, 9, 1, 7, 4]; return unwrap(max_of(a)) * 10 + unwrap(min_of(a)); }`, 91},
	{"empty-none", `pub trait Ord { function (self: Self) cmp(other: Self): i32; }
impl Ord for i32 { function (self: Self) cmp(other: Self): i32 { if (self < other) { return 0 - 1; } if (self > other) { return 1; } return 0; } }
function max_of[T: Ord](xs: T[]): Option[T] { if (xs.len() == 0) { return None; } let best: T = xs[0]; let i: i32 = 1; while (i < xs.len()) { if (xs[i].cmp(best) > 0) { best = xs[i]; } i = i + 1; } return Some(best); }
function min_of[T: Ord](xs: T[]): Option[T] { if (xs.len() == 0) { return None; } let best: T = xs[0]; let i: i32 = 1; while (i < xs.len()) { if (xs[i].cmp(best) < 0) { best = xs[i]; } i = i + 1; } return Some(best); }
function main(): i32 { let e: i32[] = []; let r = 0; match (max_of(e)) { Some(v) => {}, None => { r = r + 2; } } match (min_of(e)) { Some(v) => {}, None => { r = r + 3; } } return r; }`, 5},
	{"singleton", `pub trait Ord { function (self: Self) cmp(other: Self): i32; }
impl Ord for i32 { function (self: Self) cmp(other: Self): i32 { if (self < other) { return 0 - 1; } if (self > other) { return 1; } return 0; } }
function max_of[T: Ord](xs: T[]): Option[T] { if (xs.len() == 0) { return None; } let best: T = xs[0]; let i: i32 = 1; while (i < xs.len()) { if (xs[i].cmp(best) > 0) { best = xs[i]; } i = i + 1; } return Some(best); }
function unwrap(o: Option[i32]): i32 { match (o) { Some(v) => { return v; }, None => { return 0 - 1; } } }
function main(): i32 { let s: i32[] = [42]; return unwrap(max_of(s)); }`, 42},
}

func TestNativeCmpMaxOf(t *testing.T) {
	for _, tc := range maxOfCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(p, []byte(tc.main+"\n"), 0o644); err != nil {
				t.Fatalf("write: %v", err)
			}
			if _, code := runFixtureInterp(t, p, ""); code != tc.want {
				t.Errorf("%s interp = %d, want %d", tc.name, code, tc.want)
			}
			if _, code := runFixtureX86_64(t, p, ""); code != tc.want {
				t.Errorf("%s x86-64 = %d, want %d", tc.name, code, tc.want)
			}
			if code := runWasm(t, tc.main+"\n"); code != tc.want {
				t.Errorf("%s wasm = %d, want %d", tc.name, code, tc.want)
			}
		})
	}
}

func TestNativeCmpMaxOfModule(t *testing.T) {
	src := `import "core/cmp" as cmp;
struct P { v: i32 }
impl cmp.Ord for P {
    function (self: Self) cmp(other: Self): i32 {
        if (self.v < other.v) { return 0 - 1; }
        if (self.v > other.v) { return 1; }
        return 0;
    }
}
function main(): i32 {
    let r = 0;
    let a: i32[] = [3, 9, 1, 7, 4];
    match (cmp.max_of(a)) { Some(v) => { if (v == 9) { r = r + 1; } }, None => {} }
    match (cmp.min_of(a)) { Some(v) => { if (v == 1) { r = r + 2; } }, None => {} }
    let ss: string[] = ["pear", "apple", "cherry"];
    match (cmp.max_of(ss)) { Some(v) => { if (v == "pear") { r = r + 4; } }, None => {} }
    match (cmp.min_of(ss)) { Some(v) => { if (v == "apple") { r = r + 8; } }, None => {} }
    let ps: P[] = [P { v: 2 }, P { v: 5 }, P { v: 1 }];
    match (cmp.max_of(ps)) { Some(v) => { if (v.v == 5) { r = r + 16; } }, None => {} }
    match (cmp.min_of(ps)) { Some(v) => { if (v.v == 1) { r = r + 32; } }, None => {} }
    let e: i32[] = [];
    match (cmp.max_of(e)) { Some(v) => {}, None => { r = r + 64; } }
    return r;
}
`
	p := writeIterProg(t, src)
	if _, code := runFixtureInterp(t, p, ""); code != 127 {
		t.Errorf("max_of module interp = %d, want 127", code)
	}
	if _, code := runFixtureX86_64(t, p, ""); code != 127 {
		t.Errorf("max_of module x86-64 = %d, want 127", code)
	}
	if code := runWasm(t, src); code != 127 {
		t.Errorf("max_of module wasm = %d, want 127", code)
	}
}

func TestSelfHostCmpMaxOfIRX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := writeSelfHostAsmProject(t)
	src, err := os.ReadFile(filepath.Join("../../../compiler", "drivers/asm_run.fern"))
	if err != nil {
		t.Fatalf("read asm_run.fern: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "drivers/asm_run.fern"), src, 0o644); err != nil {
		t.Fatalf("write asm_run.fern: %v", err)
	}
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_run.fern", "driver")

	for _, tc := range maxOfCases {
		t.Run(tc.name, func(t *testing.T) {
			asm := runCapture(t, gcc, runner, driverBin, []byte(tc.main+"\n"))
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
			if code := cmd.ProcessState.ExitCode(); code != tc.want {
				t.Errorf("%s self-host x86-64 = %d, want %d", tc.name, code, tc.want)
			}
		})
	}
}
