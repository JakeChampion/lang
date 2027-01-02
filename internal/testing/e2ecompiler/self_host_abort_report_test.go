package e2ecompiler

import (
	"bytes"
	goelf "debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/tables/symname"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

var abortReportCases = []struct{ name, src, cause string }{
	{"array_oob", `function main(): i32 { let xs: i32[] = [10, 20, 30]; return xs[7]; }`, "fern: array index out of range"},
	{"string_slice_oob", `function main(): i32 { let s: string = "hi"; let t: str = slice_unchecked(s, 1, 9); return t.len(); }`, "fern: string index out of range"},
	{"string_index_oob", `function main(): i32 { let s: string = "abc"; return s[7] as i32; }`, "fern: string index out of range"},
	{"string_index_oob_runtime", `import "std/process";

function main(): i32 { let s: string = "abc"; return s[process.arguments().len() + 6] as i32; }`, "fern: string index out of range"},
	{"alloc_uninit_size_negative", `import "std/process";

function main(): i32 { unsafe { let b = __alloc_u8_uninit(process.arguments().len() - 6); return b.len(); } }`, "fern: allocation size out of range"},
	{"alloc_size_negative", `import "std/process";

function main(): i32 { let b: u8[] = __alloc_u8(process.arguments().len() - 6); return b.len(); }`, "fern: allocation size out of range"},
	{"slice_range_oob", `function main(): i32 { let xs: i32[] = [1, 2, 3]; let ys: [i32] = xs[1:9]; return ys.len(); }`, "fern: slice range out of bounds"},
	{"byte_slice_range_oob", `import "std/process";

function main(): i32 { let xs: u8[] = [1u8, 2u8, 3u8]; let ys: [u8] = xs[1:process.arguments().len() + 8]; return ys.len(); }`, "fern: slice range out of bounds"},
	{"wide_slice_range_oob", `import "std/process";

function main(): i32 { let xs: i64[] = [1i64, 2i64]; let ys: [i64] = xs[process.arguments().len() + 2:3]; return ys.len(); }`, "fern: slice range out of bounds"},
	{"byte_view_negative_oob", byteViewReadSrc("process.arguments().len() - 2"), "fern: array index out of range"},
	{"byte_view_past_end_oob", byteViewReadSrc("process.arguments().len() + 2"), "fern: array index out of range"},
	{"buf_push_range_past_end", bufPushRangeSrc("1", "process.arguments().len() + 8"), "fern: slice range out of bounds"},
	{"buf_push_range_negative", bufPushRangeSrc("process.arguments().len() - 3", "2"), "fern: slice range out of bounds"},
	{"buf_push_range_inverted", bufPushRangeSrc("process.arguments().len() + 2", "1"), "fern: slice range out of bounds"},
	{"map_snapshot_key_past_end", mapSnapshotPastEndSrc("0"), "fern: array index out of range"},
	{"map_snapshot_value_past_end", mapSnapshotPastEndSrc("1"), "fern: array index out of range"},
	{"raw_double_free", `function main(): i32 { unsafe { let p: usize = __alloc(64); __free(p, 64); __free(p, 64); return 0; } }`, "fern: release of memory that is already free"},
	{"raw_free_outside_heap", `function main(): i32 { unsafe { __free(4096 as usize, 64); return 0; } }`, "fern: release of memory outside the heap"},
	{"raw_double_free_large", `function main(): i32 { unsafe { let p: usize = __alloc(1048576); __free(p, 1048576); __free(p, 1048576); return 0; } }`, "fern: release of memory that is already free"},
	{"raw_double_free_interleaved", `function main(): i32 { unsafe { let p: usize = __alloc(64); let q: usize = __alloc(64); __free(p, 64); __free(q, 64); __free(p, 64); return 0; } }`, "fern: release of memory that is already free"},
}

func mapSnapshotPastEndSrc(field string) string {
	return `import "core/map";
function main(): i32 { let m: Map[i32, i32] = map_new(8); m = m.insert(1, 5); let entries = m.entries(); return entries[entries.len()].` + field + `; }`
}

func bufPushRangeSrc(lo, hi string) string {
	return `import "std/builder";
import "std/process";
function main(): i32 { let b = builder.new(8); b.push_range("abc", ` + lo + `, ` + hi + `); return b.take().len(); }`
}

const abortInBoundsSrc = `function main(): i32 { let xs: i32[] = [10, 20, 30]; return xs[1]; }`

func byteViewReadSrc(index string) string {
	return `import "std/process";
function at(bs: [u8], i: i32): u8 { return bs[i]; }
function main(): i32 { let xs: u8[] = [10, 20, 30]; return at(xs, ` + index + `) as i32; }`
}

// A line of a backtrace is an address, a name when a function of the program
// holds the address, and a source line when the table has one.
var abortFrameRe = regexp.MustCompile(`(?m)^  0x([0-9a-f]{16})(?: (\S+)(?: at (\S+:\d+))?( \(inlined\))?)?$`)

var trapStubRe = regexp.MustCompile(`(?m)^__fern_\w+_abort\.c:`)

func checkAbortReports(t *testing.T, cli *selfHostCLI, target string) {
	t.Helper()
	for _, tc := range abortReportCases {
		t.Run(tc.name, func(t *testing.T) {
			stderr, code := cli.exitOf(t, tc.src, target)
			if code != 134 {
				t.Errorf("exit %d, want 134\nstderr:\n%s", code, stderr)
			}
			if !strings.HasPrefix(stderr, tc.cause+"\nbacktrace:\n") {
				t.Errorf("stderr does not open with the cause line and the backtrace header:\n%s", stderr)
			}
			if len(abortFrameRe.FindAllString(stderr, -1)) == 0 {
				t.Errorf("no frame under the backtrace header:\n%s", stderr)
			}
		})
	}
	t.Run("in_bounds", func(t *testing.T) {
		stderr, code := cli.exitOf(t, abortInBoundsSrc, target)
		if code != 20 || stderr != "" {
			t.Errorf("exit %d, stderr %q; want 20 and nothing on stderr", code, stderr)
		}
	})
	t.Run("byte_view_last_in_bounds", func(t *testing.T) {
		stderr, code := cli.exitOf(t, byteViewReadSrc("process.arguments().len() + 1"), target)
		if code != 30 || stderr != "" {
			t.Errorf("exit %d, stderr %q; want 30 and nothing on stderr", code, stderr)
		}
	})
}

func TestSelfHostAbortReportsX86_64(t *testing.T) {
	checkAbortReports(t, buildSelfHostCLI(t), "x86-64-linux")
}

func TestSelfHostAbortsTrapWasm(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range abortReportCases {
		t.Run(tc.name, func(t *testing.T) {
			if stderr, code := cli.exitOf(t, tc.src, "wasm32-wasi"); code != 134 {
				t.Errorf("exit %d, want 134\nstderr:\n%s", code, stderr)
			}
		})
	}
}

func TestSelfHostAbortReportsArm64(t *testing.T) {
	arm64Tooling(t)
	checkAbortReports(t, buildSelfHostCLI(t), "arm64-linux")
}

const deepAbortSrc = `import "std/process";

@noinline function step(n: i64): i64 { return n + 1; }
@noinline function inner(xs: i32[]): i32 { return xs[7]; }
@noinline function mid(xs: i32[]): i32 {
  let a: i64 = step(xs.len() as i64);
  let b: i64 = step(a);
  let c: i64 = step(b);
  let d: i64 = step(c);
  let e: i64 = step(d);
  let f: i64 = step(e);
  let g: i64 = step(f);
  let h: i64 = step(g);
  let i: i64 = step(h);
  let j: i64 = step(i);
  let k: i64 = step(j);
  let l: i64 = step(k);
  let m: i64 = step(l);
  return ((inner(xs)) as i64 + a + b + c + d + e + f + g + h + i + j + k + l + m) as i32;
}
function main(): i32 {
  let a: i64 = step(process.arguments().len() as i64);
  let b: i64 = step(a);
  let c: i64 = step(b);
  let d: i64 = step(c);
  let e: i64 = step(d);
  let f: i64 = step(e);
  let g: i64 = step(f);
  let h: i64 = step(g);
  let i: i64 = step(h);
  let j: i64 = step(i);
  let k: i64 = step(j);
  let l: i64 = step(k);
  let m: i64 = step(l);
  let xs: i32[] = [1, 2, 3];
  return ((mid(xs)) as i64 + a + b + c + d + e + f + g + h + i + j + k + l + m) as i32;
}
`

func abortFrames(t *testing.T, bin string, run *exec.Cmd) ([]string, string) {
	t.Helper()
	var stderr bytes.Buffer
	run.Stderr = &stderr
	_ = run.Run()
	if run.ProcessState == nil || run.ProcessState.ExitCode() != 134 {
		t.Fatalf("exit %v, want 134\nstderr:\n%s", run.ProcessState, stderr.String())
	}
	f, err := goelf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	var fns []goelf.Symbol
	for _, s := range syms {
		if goelf.ST_TYPE(s.Info) == goelf.STT_FUNC || s.Name == "_start" || strings.HasPrefix(s.Name, "__fn_") {
			if !strings.Contains(s.Name, ".") {
				fns = append(fns, s)
			}
		}
	}
	sort.Slice(fns, func(i, j int) bool { return fns[i].Value < fns[j].Value })
	resolve := func(addr uint64) string {
		name := "?"
		for _, s := range fns {
			if s.Value <= addr {
				name = s.Name
			}
		}
		if src, ok := symname.Source(name); ok {
			return src
		}
		return name
	}
	var frames []string
	for _, line := range abortFrameRe.FindAllStringSubmatch(stderr.String(), -1) {
		// An inlined call has no symbol. The line of its function comes after it.
		if line[4] != "" {
			continue
		}
		addr, err := strconv.ParseUint(line[1], 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		// A return address can be the start of the next function.
		frame := resolve(addr - 1)
		frames = append(frames, frame)
		if want := strings.TrimPrefix(frame, "_start"); line[2] != want {
			t.Errorf("the report names %q at %s, and the symbol table has %q", line[2], line[1], want)
		}
	}
	return frames, stderr.String()
}

func checkAbortBacktrace(t *testing.T, frames []string, stderr string, want ...string) {
	t.Helper()
	if len(frames) < len(want) {
		t.Fatalf("got %d frames %v, want at least %d\nstderr:\n%s", len(frames), frames, len(want), stderr)
	}
	for i, w := range want {
		if frames[i] != w {
			t.Errorf("frame %d resolves to %q, want %q (frames %v)\nstderr:\n%s", i, frames[i], w, frames, stderr)
		}
	}
}

func compileDeep(t *testing.T, cli *selfHostCLI, target string, flags []string, env ...string) string {
	t.Helper()
	return compileAbortSrc(t, cli, deepAbortSrc, target, flags, env...)
}

func compileAbortSrc(t *testing.T, cli *selfHostCLI, text, target string, flags []string, env ...string) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "deep.fern")
	if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "deep")
	args := append(append([]string{}, flags...), "-g", "-target", target, "-o", bin, src, cli.stdlib)
	cmd := runX86_64Bin(cli.runner, cli.bin, args...)
	cmd.Env = childEnv(env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("self-host CLI %v: %v\n%s", args, err, out)
	}
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestSelfHostAbortBacktraceX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	bin := compileDeep(t, cli, "x86-64-linux", nil)
	frames, stderr := abortFrames(t, bin, runX86_64Bin(cli.runner, bin))
	checkAbortBacktrace(t, frames, stderr, "inner", "mid", "main", "_start")
}

func TestSelfHostAbortBacktraceArm64(t *testing.T) {
	_, qemu := arm64Tooling(t)
	cli := buildSelfHostCLI(t)
	bin := compileDeep(t, cli, "arm64-linux", nil)
	frames, stderr := abortFrames(t, bin, runArm64Bin(qemu, bin))
	checkAbortBacktrace(t, frames, stderr, "inner", "mid", "main", "_start")
}

var helperTrapSrcs = []struct{ name, src, cause string }{
	{"alloc_u8", `import "std/process";

@noinline function mk(n: i32): i32 { let b: u8[] = __alloc_u8(n); return b.len() + 1; }
function main(): i32 { return mk(process.arguments().len() - 6) + 1; }
`, "fern: allocation size out of range"},
	{"buf_push_range", `import "std/builder";
import "std/process";
@noinline function mk(n: i32): i32 { let b = builder.new(8); b.push_range("abc", 1, n); return b.take().len() + 1; }
function main(): i32 { return mk(process.arguments().len() + 8) + 1; }
`, "fern: slice range out of bounds"},
}

func TestSelfHostAbortHelperFrameAgrees(t *testing.T) {
	_, qemu := arm64Tooling(t)
	cli := buildSelfHostCLI(t)
	for _, tc := range helperTrapSrcs {
		t.Run(tc.name, func(t *testing.T) {
			x86 := compileAbortSrc(t, cli, tc.src, "x86-64-linux", nil)
			x86Frames, x86Stderr := abortFrames(t, x86, runX86_64Bin(cli.runner, x86))
			arm := compileAbortSrc(t, cli, tc.src, "arm64-linux", nil)
			armFrames, armStderr := abortFrames(t, arm, runArm64Bin(qemu, arm))
			for _, leg := range []struct {
				name, stderr string
				frames, want []string
			}{
				{"x86-64", x86Stderr, x86Frames, []string{"mk", "main", "_start"}},
				{"arm64", armStderr, armFrames, []string{"mk", "main", "_start"}},
			} {
				if !strings.HasPrefix(leg.stderr, tc.cause+"\n") {
					t.Errorf("%s: stderr does not open with %q:\n%s", leg.name, tc.cause, leg.stderr)
				}
				if len(leg.frames) < len(leg.want) || strings.Join(leg.frames[:len(leg.want)], " ") != strings.Join(leg.want, " ") {
					t.Errorf("%s: frames %v, want %v first\nstderr:\n%s", leg.name, leg.frames, leg.want, leg.stderr)
				}
			}
		})
	}
}

const bareTrapSrc = `import "std/process";

@noinline function cut(s: string, n: i32): str { return slice_unchecked(s, 1, n); }
@noinline function mid(s: string, n: i32): i32 { let t: str = cut(s, n); return t.len() + 1; }
function main(): i32 { return mid("hi", process.arguments().len() + 8); }
`

func TestSelfHostAbortBareFrameX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	gcc, _ := x86_64Tooling(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "bare.fern")
	if err := os.WriteFile(src, []byte(bareTrapSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	asmPath := filepath.Join(dir, "bare.s")
	args := []string{"-emit", "asm", "-target", "x86-64-linux", "-o", asmPath, src, cli.stdlib}
	cmd := runX86_64Bin(cli.runner, cli.bin, args...)
	cmd.Env = childEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("self-host CLI %v: %v\n%s", args, err, out)
	}
	asm, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatal(err)
	}
	if body := asmFuncBody(t, string(asm), "__fn_cut"); strings.Contains(body, "%rbp") {
		t.Fatalf("cut keeps a frame pointer, so it no longer tests the frameless trap:\n%s", body)
	}
	if stubs := trapStubRe.FindAllString(string(asm), -1); len(stubs) != 2 || stubs[0] != "__fern_str_oob_abort.c:" || stubs[1] != "__fern_alloc_size_abort.c:" {
		t.Errorf("trap stubs %v, want exactly __fern_str_oob_abort.c and __fern_alloc_size_abort.c", stubs)
	}
	bin := filepath.Join(dir, "bare")
	if out, err := exec.Command(gcc, "-static", "-nostdlib", "-no-pie", "-Wl,--eh-frame-hdr", asmPath, "-o", bin).CombinedOutput(); err != nil {
		t.Fatalf("link: %v\n%s", err, out)
	}
	frames, stderr := abortFrames(t, bin, runX86_64Bin(cli.runner, bin))
	// main ends in a tail call of mid, so it has no frame.
	checkAbortBacktrace(t, frames, stderr, "cut", "mid", "_start")
}

func checkAbortBacktraceOff(t *testing.T, cli *selfHostCLI, target string, run func(bin string) *exec.Cmd) {
	t.Helper()
	for _, tc := range []struct {
		name  string
		flags []string
		env   []string
	}{
		{"env", nil, []string{"FERN_BACKTRACE=0"}},
		{"flag", []string{"-backtrace=false"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := compileDeep(t, cli, target, tc.flags, tc.env...)
			cmd := run(bin)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != 134 {
				t.Errorf("exit %d, want 134", code)
			}
			if stderr.String() != "fern: array index out of range\n" {
				t.Errorf("stderr with the walk suppressed:\n%s\nwant the cause line alone", stderr.String())
			}
		})
	}
}

func TestSelfHostAbortBacktraceOffX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	checkAbortBacktraceOff(t, cli, "x86-64-linux", func(bin string) *exec.Cmd { return runX86_64Bin(cli.runner, bin) })
}

func TestSelfHostAbortBacktraceOffArm64(t *testing.T) {
	_, qemu := arm64Tooling(t)
	cli := buildSelfHostCLI(t)
	checkAbortBacktraceOff(t, cli, "arm64-linux", func(bin string) *exec.Cmd { return runArm64Bin(qemu, bin) })
}

func TestAbortCauseLineInterpreters(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range abortReportCases {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			runs := []struct {
				name string
				cmd  *exec.Cmd
			}{
				{"self-host", runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib)},
				{"oracle", exec.Command(oracle, "-interp", src)},
			}
			for _, run := range runs {
				var stderr bytes.Buffer
				run.cmd.Stderr = &stderr
				_ = run.cmd.Run()
				if code := run.cmd.ProcessState.ExitCode(); code != 134 {
					t.Errorf("%s: exit %d, want 134\nstderr:\n%s", run.name, code, stderr.String())
				}
				if !strings.HasPrefix(stderr.String(), tc.cause+"\n  ") {
					t.Errorf("%s: stderr does not open with the cause line and a detail line:\n%s", run.name, stderr.String())
				}
			}
		})
	}
}
