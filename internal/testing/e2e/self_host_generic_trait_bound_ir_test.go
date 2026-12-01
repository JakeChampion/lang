package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var genericTraitBoundCases = []struct {
	name string
	main string
	want int
}{
	{"generic-scalar", `pub trait Box[T] { function (self: Self) get(): T; }
struct IBox { v: i32 }
impl Box[i32] for IBox { function (self: Self) get(): i32 { return self.v; } }
function unwrap[B: Box[i32]](b: B): i32 { return b.get(); }
function main(): i32 { let b = IBox { v: 42 }; return unwrap(b); }`, 42},
	{"generic-option", `pub trait Peek[T] { function (self: Self) peek(): Option[T]; }
struct R { cur: i32, end: i32 }
impl Peek[i32] for R { function (self: Self) peek(): Option[i32] { if (self.cur >= self.end) { return None; } return Some(self.cur); } }
function head[P: Peek[i32]](p: P): i32 { match (p.peek()) { Some(v) => { return v + 8; }, None => { return 0; } } }
function main(): i32 { let r = R { cur: 2, end: 5 }; return head(r); }`, 10},
	{"generic-iterator-sum", `pub trait Iterator[T] { function (self: Self) next(): Option[(T, Self)]; }
struct RangeIter { cur: i32, end: i32 }
impl Iterator[i32] for RangeIter { function (self: Self) next(): Option[(i32, Self)] { if (self.cur >= self.end) { return None; } return Some((self.cur, RangeIter { cur: self.cur + 1, end: self.end })); } }
function sum_it[I: Iterator[i32]](it: I): i32 { let total = 0; let cur = it; let go = true; while (go) { match (cur.next()) { Some(t) => { total = total + t.0; cur = t.1; }, None => { go = false; }, } } return total; }
function main(): i32 { let r = RangeIter { cur: 0, end: 5 }; return sum_it(r); }`, 10},
	{"generic-two-impls", `pub trait Iterator[T] { function (self: Self) next(): Option[(T, Self)]; }
struct RangeIter { cur: i32, end: i32 }
impl Iterator[i32] for RangeIter { function (self: Self) next(): Option[(i32, Self)] { if (self.cur >= self.end) { return None; } return Some((self.cur, RangeIter { cur: self.cur + 1, end: self.end })); } }
struct Single { v: i32, done: boolean }
impl Iterator[i32] for Single { function (self: Self) next(): Option[(i32, Self)] { if (self.done) { return None; } return Some((self.v, Single { v: self.v, done: true })); } }
function sum_it[I: Iterator[i32]](it: I): i32 { let total = 0; let cur = it; let go = true; while (go) { match (cur.next()) { Some(t) => { total = total + t.0; cur = t.1; }, None => { go = false; }, } } return total; }
function main(): i32 { return sum_it(RangeIter { cur: 0, end: 5 }) + sum_it(Single { v: 7, done: false }); }`, 17},
}

func TestNativeGenericTraitBound(t *testing.T) {
	for _, tc := range genericTraitBoundCases {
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

func TestNativeGenericTraitBoundArm64(t *testing.T) {
	for _, tc := range genericTraitBoundCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(p, []byte(tc.main+"\n"), 0o644); err != nil {
				t.Fatalf("write: %v", err)
			}
			if _, code := runFixtureArm64(t, p, ""); code != tc.want {
				t.Errorf("%s arm64 = %d, want %d", tc.name, code, tc.want)
			}
		})
	}
}

func TestSelfHostGenericTraitBoundIRX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "drivers/asm_run.fern", "drivers/asm_pathprobe_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_run.fern", "driver")
	probeBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_pathprobe_run.fern", "pathprobe")

	for _, tc := range genericTraitBoundCases {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(tc.main + "\n")
			path := strings.TrimSpace(string(runCapture(t, gcc, runner, probeBin, src)))
			if path != "ir" {
				t.Fatalf("%s routed through %q path, want \"ir\"", tc.name, path)
			}
			asm := runCapture(t, gcc, runner, driverBin, src)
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
				t.Errorf("%s exited %d, want %d", tc.name, code, tc.want)
			}
		})
	}
}

func TestSelfHostGenericTraitBoundIRWasm(t *testing.T) {
	if _, err := exec.LookPath("wasmtime"); err != nil {
		t.Skip("wasmtime not on PATH; skipping self-host generic-trait-bound wasm IR e2e")
	}
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_ir_run.fern", "driver")

	for _, tc := range genericTraitBoundCases {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(tc.main + "\n")
			var cmd *exec.Cmd
			if len(runner) == 0 {
				cmd = exec.Command(driverBin)
			} else {
				cmd = exec.Command(runner[0], append(append([]string{}, runner[1:]...), driverBin)...)
			}
			cmd.Stdin = bytes.NewReader(src)
			wat, err := cmd.Output()
			if err != nil || len(wat) == 0 {
				t.Fatalf("driver failed for %q: %v", tc.name, err)
			}
			watFile := filepath.Join(dir, "generic_trait_bound_prog.wat")
			if err := os.WriteFile(watFile, wat, 0o644); err != nil {
				t.Fatalf("write wat: %v", err)
			}
			runc := exec.Command("wasmtime", "run", watFile)
			_ = runc.Run()
			if runc.ProcessState == nil || !runc.ProcessState.Exited() {
				t.Fatalf("wasmtime did not exit normally for %q:\n%s", tc.name, wat)
			}
			if code := runc.ProcessState.ExitCode(); code != tc.want {
				t.Errorf("generic-trait-bound wasm IR %q = %d, want %d", tc.name, code, tc.want)
			}
		})
	}
}
