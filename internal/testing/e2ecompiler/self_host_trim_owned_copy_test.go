package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type trimOwnedCase struct {
	name   string
	src    string
	want   int
	allocs int64
	frees  int64
}

func trimOwnedCases() []trimOwnedCase {
	return []trimOwnedCase{
		{
			name: "returned_across_frame_with_recycler",
			src: `import "std/string";
@noinline function rt(s: string): string { return s; }
function mk(a: string): string { return rt(a) + "abcdefghijklmnopqrstuvwxyz0123456789"; }
function mkv(): str { let s: string = mk("  pad  "); return s.trim(); }
function round(i: i32): i32 {
    let v: str = mkv();
    let clobber: string = mk("ZZZZZZZ");
    return (v[0] as i32 + clobber.len() + i) % 101;
}
function main(): i32 { let acc: i32 = 0; let i: i32 = 0; while (i < 100) { acc = acc + round(i); i = i + 1; } if (__rc_underflow_count() != 0) { return 99; } return acc % 83; }`,
			want: 17, allocs: 400, frees: 400,
		},
		{
			name: "returned_across_frame_control",
			src: `import "std/string";
@noinline function rt(s: string): string { return s; }
function mk(a: string): string { return rt(a) + "abcdefghijklmnopqrstuvwxyz0123456789"; }
function mkv(): str { let s: string = mk("  pad  "); return s.trim(); }
function main(): i32 {
    let v: str = mkv();
    if (__rc_underflow_count() != 0) { return 99; }
    return (v[0] as i32) % 101;
}`,
			want: 11, allocs: 3, frees: 3,
		},
		{
			name: "same_frame_receiver_after",
			src: `import "std/string";
@noinline function rt(s: string): string { return s; }
function mk(a: string): string { return rt(a) + "abcdefghijklmnopqrstuvwxyz0123456789"; }
function round(i: i32): i32 {
    let s: string = mk("  pad  ");
    let v: str = s.trim();
    return (v[0] as i32 + s.len() + i) % 101;
}
function main(): i32 { let acc: i32 = 0; let i: i32 = 0; while (i < 100) { acc = acc + round(i); i = i + 1; } if (__rc_underflow_count() != 0) { return 99; } return acc % 83; }`,
			want: 17, allocs: 200, frees: 200,
		},
		{
			name: "untrimmed_slice_outlives_its_frame",
			src: `import "std/string";
struct Line { tag: i32, rest: string }
@noinline
function parse(line: string, sp: i32): Line { return Line { tag: 1, rest: slice_unchecked(line, sp + 1, line.len()).trim() }; }
@noinline
function clobber(k: i32): i32 { let a = [k, k + 1, k + 2, k + 3, k + 4, k + 5, k + 6, k + 7]; let t = 0; for x in a { t += x; } return t; }
function main(): i32 {
    let l = parse("vpsrlw $3, %ymm1", 6);
    let t = clobber(3);
    if (__rc_underflow_count() != 0) { return 99; }
    if (l.rest != "$3, %ymm1") { return 1; }
    return t - 52 + 42;
}`,
			want: 42, allocs: 2, frees: 2,
		},
		{
			name: "untrimmed_owned_string_is_shared",
			src: `import "std/string";
@noinline
function mk(a: string): string { return a + "abcdefghijklmnopqrstuvwxyz0123456789"; }
@noinline
function keep(s: string): string { return s.trim() + ""; }
function main(): i32 {
    let s = mk("pad");
    let t = s.trim();
    let u = keep(s);
    if (__rc_underflow_count() != 0) { return 99; }
    if (t != s || u != s) { return 1; }
    return t.len() + u.len() - 36;
}`,
			want: 42, allocs: 1, frees: 1,
		},
		{
			name: "untrimmed_element_of_a_borrowed_array",
			src: `import "std/string";
@noinline function rt(s: string): string { return s; }
function mk(a: string): string { return rt(a) + "abcdefghijklmnopqrstuvwxyz0123456789"; }
@noinline
function first_text(lines: string[]): string {
    for h in 0..lines.len() {
        let text = lines[h].trim();
        if (text.len() > 0) {
            return text;
        }
    }
    return "";
}
function main(): i32 {
    let lines = [mk("a"), mk("  b")];
    let x = first_text(lines);
    let y = first_text(lines);
    if (__rc_underflow_count() != 0) { return 99; }
    if (x != lines[0] || y != lines[0]) { return 1; }
    return x.len() + y.len() - 32;
}`,
			want: 42, allocs: 3, frees: 3,
		},
	}
}

func TestSelfHostTrimOwnedCopyX86_64(t *testing.T) {
	heapBoxes(t)
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")

	for _, tc := range trimOwnedCases() {
		t.Run(tc.name, func(t *testing.T) {
			asm := hevCompile(t, runner, driverBin, tc.src, []string{"FERN_LEAKCHECK=1"})
			progBin := buildBin(t, gcc, dir, "trimown_"+tc.name, asm)
			stderr, exit := hevRun(t, runner, progBin)
			if exit != tc.want {
				t.Fatalf("%s exited %d, want %d (99 = rc underflow; a wrong answer "+
					"here is #7393's UAF — the view reading freed or recycled bytes)", tc.name, exit, tc.want)
			}
			summary := leakSummaryLine(stderr)
			if summary == "" {
				t.Fatalf("%s: no leakcheck summary", tc.name)
			}
			var allocs, frees, live int64
			if _, err := fmtSscan(summary, &allocs, &frees, &live); err != nil {
				t.Fatalf("%s: parse %q: %v", tc.name, summary, err)
			}
			if allocs != tc.allocs || frees != tc.frees {
				t.Errorf("%s: %s — want allocs=%d frees=%d", tc.name, summary, tc.allocs, tc.frees)
			}
		})
	}
}

func TestSelfHostTrimOwnedCopyWasmIR(t *testing.T) {
	if _, err := exec.LookPath("wasmtime"); err != nil {
		t.Skip("wasmtime not on PATH; skipping trim owned-copy wasm IR e2e")
	}
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_ir_run.fern", "driver")

	for _, tc := range trimOwnedCases() {
		t.Run(tc.name, func(t *testing.T) {
			var cmd *exec.Cmd
			if len(runner) == 0 {
				cmd = exec.Command(driverBin)
			} else {
				cmd = exec.Command(runner[0], append(append([]string{}, runner[1:]...), driverBin)...)
			}
			cmd.Stdin = bytes.NewReader([]byte(tc.src))
			wat, err := cmd.Output()
			if err != nil || len(wat) == 0 {
				t.Fatalf("driver failed for %q: %v", tc.name, err)
			}
			watFile := filepath.Join(dir, "trimown_"+tc.name+".wat")
			if err := os.WriteFile(watFile, wat, 0o644); err != nil {
				t.Fatalf("write wat: %v", err)
			}
			rcmd := exec.Command("wasmtime", "run", watFile)
			_ = rcmd.Run()
			if rcmd.ProcessState == nil || !rcmd.ProcessState.Exited() {
				t.Fatalf("wasmtime did not exit normally for %q:\n%s", tc.name, wat)
			}
			if got := rcmd.ProcessState.ExitCode(); got != tc.want {
				t.Errorf("trim owned-copy wasm IR %q = %d, want %d", tc.name, got, tc.want)
			}
		})
	}
}

func TestSelfHostTrimOwnedCopyIRArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")

	for _, tc := range trimOwnedCases() {
		t.Run(tc.name, func(t *testing.T) {
			asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(tc.src), "-target", "arm64-linux")
			if len(asm) == 0 {
				t.Fatalf("%s: self-host arm64 compiler emitted 0 bytes", tc.name)
			}
			bin := buildBinArm64(t, arm64gcc, dir, "trimown_"+tc.name+"_arm64", string(asm))
			cmd := runArm64Bin(qemu, bin)
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != tc.want {
				t.Errorf("%s exited %d, want %d", tc.name, code, tc.want)
			}
		})
	}
}

// to_owned is in std/string, which the drivers above do not load, so this
// test compiles with the CLI.
const toOwnedSharesSrc = `import "std/string";
@noinline
function mk(a: string): string { return a + "abcdefghijklmnopqrstuvwxyz0123456789"; }
@noinline
function keep(s: string): string { return s.to_owned(); }
function main(): i32 {
    let s = mk("pad");
    let o = s.to_owned();
    let k = keep(s);
    let v = slice_unchecked(s, 1, 9).to_owned();
    if (__rc_underflow_count() != 0) { return 99; }
    if (o != s || k != s || v != "adabcdef") { return 1; }
    return 0;
}`

// Two allocations: the string of mk, and the copy of the view.
func TestSelfHostToOwnedSharesAnOwnedString(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("the CLI driver takes host filesystem paths as argv")
	}
	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatal(err)
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	fernBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			exit, stderr := selfHostCLIRun(t, fernBin, stdlibRoot, toOwnedSharesSrc, target)
			if exit != 0 {
				t.Fatalf("exit = %d, want 0 (99 = rc underflow)\n%s", exit, stderr)
			}
			allocs, frees, live := parseLeakcheck(t, target, stderr)
			if allocs != 2 || frees != 2 || live != 0 {
				t.Fatalf("allocs=%d frees=%d live_bytes=%d, want 2, 2 and 0", allocs, frees, live)
			}
		})
	}
}

// Each runtime helper here borrows an operand that its declaration does not
// mark own: the byte slice its source, the trim its receiver.
const runtimeHelpersBorrowSrc = `import "std/string";
import "std/array";

@noinline
function fill(n: i32): u8[] {
  let out: u8[] = [];
  for i in 0..n {
    out = out.append((i % 251) as u8);
  }
  return out;
}

@noinline
function sum_slices(src: u8[]): i64 {
  let total = 0i64;
  for k in 0..50 {
    let part = src.slice(k, k + 8);
    total += part[0] as i64 + part[7] as i64;
  }
  return total;
}

@noinline
function field(bs: u8[], i: i32, end: i32): i32 {
  let p = unsafe { string_from_bytes_unchecked(bs.slice(i, end)) }.trim();
  if let Some(eq) = p.index_of("=") {
    return eq;
  }
  return p.len();
}

function main(): i32 {
  let src = fill(64);
  if (sum_slices(src) != 2800i64 || src[63] != 63 as u8) { return 1; }
  let bs = "name=value; other=thing".bytes();
  let total = 0;
  for k in 0..100 {
    total += field(bs, 0, 10) + field(bs, 12, 23);
  }
  if (total != 900) { return 2; }
  return 0;
}`

func TestSelfHostRuntimeHelpersBorrowUnmarkedOperands(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, runtimeHelpersBorrowSrc, target, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("exit %d, want 0\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// A slice never owns its bytes, so `s + ""` of a slice is a plain copy. A
// share branch would hand on a view that holds no unit, which the certifier
// cannot prove.
const sliceToOwnedSrc = `import "std/string";

@noinline
function body(s: string): string {
  if (s.len() > 6 && s.starts_with("once ")) {
    return slice_unchecked(s, 5, s.len()).to_owned();
  }
  return "";
}

function main(): i32 {
  print(body("once (x)" + ""));
  return 0;
}`

func TestSelfHostSliceToOwnedCertifies(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(sliceToOwnedSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=report", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("report compile: exit %d\n%s", code, out)
	}
	line := ""
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "census body ") {
			line = l
		}
	}
	if line == "" || !strings.Contains(line, " unproved=0 ") {
		t.Fatalf("the certifier census of body has unproved units: %q", line)
	}
}
