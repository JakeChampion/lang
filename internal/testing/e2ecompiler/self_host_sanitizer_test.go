package e2ecompiler

import (
	"debug/dwarf"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const sanSelfHostCleanSrc = `function main(): i32 {
    let i: i32 = 0;
    let sum: i32 = 0;
    while (i < 50) {
        let row: i32[] = [i, i + 1, i + 2];
        sum = sum + row[0];
        i = i + 1;
    }
    if (sum == 1225) { return 0; }
    return 1;
}`

const sanSelfHostLeakSrc = `function main(): i32 {
  unsafe {
      let a: usize = __alloc(60);
      let b: usize = __alloc(60);
      let c: usize = __alloc(60);
      __free(a, 60);
      if (b == c) { return 9; }
      return 42;
  }
}`

const sanSelfHostDoubleFreeSrc = `function main(): i32 {
  unsafe {
      let a: u8[] = __alloc_u8(16);
      __rc_dec(a);
      __rc_dec(a);
      return 0;
  }
}`

var sanSelfHostLeakRe = regexp.MustCompile(`fern-sanitizer: leak (\d+) bytes in (\d+) blocks\n`)

func sanSelfHostBuild(t *testing.T, name, src string, env []string) (string, []string) {
	t.Helper()
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := hevCompile(t, runner, driverBin, src, env)
	return buildBin(t, gcc, dir, name, asm), runner
}

func TestSelfHostSanitizeCleanRunIsSilentX86_64(t *testing.T) {
	heapBoxes(t)
	bin, runner := sanSelfHostBuild(t, "san_clean", sanSelfHostCleanSrc, []string{"FERN_SANITIZE=1"})
	stderr, code := hevRun(t, runner, bin)
	if code != 0 {
		t.Errorf("exit=%d, want 0", code)
	}
	if strings.Contains(stderr, "fern-sanitizer:") {
		t.Errorf("clean program reported a sanitizer finding: %q", stderr)
	}
	var allocs, frees, live int64
	if _, err := fmtSscan(stderr, &allocs, &frees, &live); err != nil {
		t.Fatalf("no leakcheck summary under FERN_SANITIZE=1: %v (stderr %q)", err, stderr)
	}
	if allocs == 0 {
		t.Error("expected a non-zero alloc count (one row per iteration)")
	}
	if allocs != frees || live != 0 {
		t.Errorf("got allocs=%d frees=%d live=%d, want balanced / 0", allocs, frees, live)
	}
}

func TestSelfHostSanitizeLeakVerdictX86_64(t *testing.T) {
	bin, runner := sanSelfHostBuild(t, "san_leak", sanSelfHostLeakSrc, []string{"FERN_SANITIZE=1"})
	stderr, code := hevRun(t, runner, bin)
	if code != 42 {
		t.Errorf("exit=%d, want 42 (the verdict must not clobber main's exit code)", code)
	}
	m := sanSelfHostLeakRe.FindStringSubmatch(stderr)
	if m == nil {
		t.Fatalf("no leak verdict line in stderr: %q", stderr)
	}
	bytes, _ := strconv.Atoi(m[1])
	blocks, _ := strconv.Atoi(m[2])
	if blocks != 2 {
		t.Errorf("verdict says %d blocks, want 2 (the same count native's "+
			"TestX86_64SanitizeLeakVerdict reads for this program)", blocks)
	}
	if bytes < 2*60 || bytes%blocks != 0 {
		t.Errorf("verdict says %d bytes across %d blocks, want a consistent per-block size >= 60", bytes, blocks)
	}
	var allocs, frees, live int64
	if _, err := fmtSscan(stderr, &allocs, &frees, &live); err != nil {
		t.Fatalf("no leakcheck summary: %v", err)
	}
	if int64(bytes) != live || int64(blocks) != allocs-frees {
		t.Errorf("verdict (%d bytes, %d blocks) disagrees with summary (live=%d, allocs-frees=%d)",
			bytes, blocks, live, allocs-frees)
	}
}

func TestSelfHostSanitizeDoubleFreeReportedX86_64(t *testing.T) {
	bin, runner := sanSelfHostBuild(t, "san_dfree", sanSelfHostDoubleFreeSrc, []string{"FERN_SANITIZE=1", uncertified})
	stderr, code := hevRun(t, runner, bin)
	if code != e2eharness.ExitSanitizer {
		t.Errorf("exit=%d, want %d (a sanitizer finding is fatal and has its own status)", code, e2eharness.ExitSanitizer)
	}
	if !strings.Contains(stderr, "fern-sanitizer: use-after-free (touched a quarantined block)\n") {
		t.Errorf("stderr does not carry the diagnostic: %q", stderr)
	}
}

func TestSelfHostDoubleFreeSilentWithoutSanitizeX86_64(t *testing.T) {
	bin, runner := sanSelfHostBuild(t, "san_dfree_off", sanSelfHostDoubleFreeSrc, []string{uncertified})
	stderr, code := hevRun(t, runner, bin)
	if code != 0 {
		t.Errorf("exit=%d, want 0 (an unsanitized build must not abort)", code)
	}
	if stderr != "" {
		t.Errorf("stderr=%q, want empty (an unsanitized build must not report)", stderr)
	}
}

func TestSelfHostSanitizeOffEmitsNoSymbolsX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")

	off := hevCompile(t, runner, driverBin, sanSelfHostCleanSrc, nil)
	for _, marker := range []string{"fern-sanitizer", "__fern_san_abort", ".Lsan_"} {
		if strings.Contains(off, marker) {
			t.Errorf("flag-off asm contains %q — the feature is not fully gated", marker)
		}
	}

	on := hevCompile(t, runner, driverBin, sanSelfHostCleanSrc, []string{"FERN_SANITIZE=1"})
	for _, marker := range []string{"__fern_san_abort", ".Lsan_df", ".Lsan_leak", "__fern_lc_report", "ja __fern_san_abort_owner", "__fern_san_abort_owner:"} {
		if !strings.Contains(on, marker) {
			t.Errorf("flag-on asm is missing %q", marker)
		}
	}
	if strings.Contains(on, "rctrace") {
		t.Error("FERN_SANITIZE=1 emitted the rctrace hook; it is a targeted probe, not part of the mode")
	}
}

const sanMapDoubleDropSrc = `import "core/map";
function main(): i32 {
    let h: usize = map_new_impl(4, 0, 0);
    __map_drop_impl(h);
    __map_drop_impl(h);
    return 7;
}`

const sanMapOverReleaseSrc = `import "core/map";
function main(): i32 {
  unsafe {
      let h: usize = map_new_impl(4, 0, 0);
      __store_i32(h - 8, 0);
      __map_drop_impl(h);
      return __rc_underflow_count();
  }
}`

const uncertified = "FERN_RC_CERTIFY=0"

func TestSelfHostSanitizeBoxFreeIsQuarantined(t *testing.T) {
	cli := buildSelfHostCLI(t)
	cases := []struct{ name, src, finding string }{
		{"double-drop", sanMapDoubleDropSrc, "fern-sanitizer: use-after-free (a released block was read)"},
		{"over-release", sanMapOverReleaseSrc, "fern-sanitizer: rc over-release (double free)"},
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		for _, tc := range cases {
			t.Run(target+"/"+tc.name, func(t *testing.T) {
				stderr, code := cli.exitOf(t, tc.src, target, "FERN_SANITIZE=1", uncertified)
				if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, tc.finding) {
					t.Errorf("exit=%d stderr=%q, want exit %d naming %q", code, stderr, e2eharness.ExitSanitizer, tc.finding)
				}
			})
		}
	}
}

// main holds a block across a call that leaves through exit().
const sanSelfHostExitHoldsSrc = `@noinline
function stop(code: i32): i32 {
    exit(code);
    return 0;
}

function main(): i32 {
    unsafe {
        let p: usize = __alloc(24);
        let r = stop(7);
        __free(p, 24);
        return r;
    }
}`

// A run that exit() ends keeps the census, marked from=exit, and draws no
// leak verdict: the frames above the call are never unwound.
func TestSelfHostSanitizeExitDrawsNoLeakVerdict(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, sanSelfHostExitHoldsSrc, target, "FERN_SANITIZE=1")
			if code != 7 {
				t.Fatalf("exit=%d stderr=%q, want 7 (exit() carries its status)", code, stderr)
			}
			if strings.Contains(stderr, "fern-sanitizer:") {
				t.Errorf("a run that exit() ended drew a finding: %q", stderr)
			}
			summary := leakSummaryLine(stderr)
			var allocs, frees, live int64
			if _, err := fmtSscan(summary, &allocs, &frees, &live); err != nil || live <= 0 || !strings.HasSuffix(summary, " from=exit") {
				t.Errorf("census %q, want live bytes held by main and the from=exit mark", summary)
			}
		})
	}
}

var sanBacktraceRe = regexp.MustCompile(`backtrace:\n(  0x[0-9a-f]{16}( \S+( at \S+:\d+)?( \(inlined\))?)?\n)+`)

func TestSelfHostSanitizeReportCarriesBacktrace(t *testing.T) {
	cli := buildSelfHostCLI(t)
	cases := []struct{ name, src, finding string }{
		{"use-after-free", sanMapDoubleDropSrc, "fern-sanitizer: use-after-free (a released block was read)\n"},
		{"over-release", sanMapOverReleaseSrc, "fern-sanitizer: rc over-release (double free)\n"},
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		for _, tc := range cases {
			t.Run(target+"/"+tc.name, func(t *testing.T) {
				stderr, code := cli.exitOf(t, tc.src, target, "FERN_SANITIZE=1", uncertified)
				if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, tc.finding) {
					t.Fatalf("exit=%d stderr=%q, want exit %d naming %q", code, stderr, e2eharness.ExitSanitizer, tc.finding)
				}
				if !sanBacktraceRe.MatchString(stderr) {
					t.Errorf("no backtrace under the report: %q", stderr)
				}
			})
			t.Run(target+"/"+tc.name+"/FERN_BACKTRACE=0", func(t *testing.T) {
				stderr, code := cli.exitOf(t, tc.src, target, "FERN_SANITIZE=1", "FERN_BACKTRACE=0", uncertified)
				if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, tc.finding) {
					t.Fatalf("exit=%d stderr=%q, want exit %d naming %q", code, stderr, e2eharness.ExitSanitizer, tc.finding)
				}
				if strings.Contains(stderr, "backtrace:") {
					t.Errorf("FERN_BACKTRACE=0 still walked: %q", stderr)
				}
			})
		}
	}
}

// The access ACCESS is on line 5, in a function that main calls on line 15.
const sanLineSrc = `@noinline
function hit(p: usize, q: usize): i32 {
  unsafe {
    let a = 1;
    ACCESS;
    return a;
  }
}

function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    let q: usize = __alloc(64);
    __store_u8(p, 1);
    let n = hit(p, q);
    print(n.to_string());
  }
  return 0;
}
`

var sanFrameRe = regexp.MustCompile(`(?m)^  0x([0-9a-f]{16})(?: \S+(?: at \S+:\d+)?)?$`)

// A -g build resolves the frames of a raw memory report to the line of the
// access and to the line of the call that led to it.
func TestSelfHostSanitizeReportNamesTheLine(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	cases := []struct{ name, access, finding string }{
		{"uninitialized-read", "a = __load_u8(p + 40)", "uninitialized read"},
		{"read-after-free", "__free(p, 64); a = __load_u8(p + 40)", "use-after-free"},
		{"write-after-free", "__free(p, 64); __store_u8(p + 40, 1)", "write-after-free"},
		{"copy-after-free", "__free(p, 64); __memcpy(q, p, 64)", "use-after-free"},
		{"misaligned-atomic", "__atomic_store(\"64.release\", p + 3, 1i64)", "misaligned atomic"},
		{"overflow-at-release", "__store_u8(p + 64, 1); __free(p, 64)", "heap-buffer-overflow"},
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		for _, tc := range cases {
			t.Run(target+"/"+tc.name, func(t *testing.T) {
				dir := t.TempDir()
				src := strings.Replace(sanLineSrc, "ACCESS", tc.access, 1)
				if err := os.WriteFile(filepath.Join(dir, "main.fern"), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				out := filepath.Join(dir, "prog")
				build := runX86_64Bin(cli.runner, cli.bin, "-sanitize", "-g", "-target", target, "-o", out, "main.fern", cli.stdlib)
				build.Dir = dir
				if o, err := build.CombinedOutput(); err != nil {
					t.Fatalf("build: %v\n%s", err, o)
				}
				run := exec.Command(out)
				if target == "arm64-linux" {
					run = exec.Command(qemu, out)
				}
				var stderr strings.Builder
				run.Stderr = &stderr
				_ = run.Run()
				if code := run.ProcessState.ExitCode(); code != e2eharness.ExitSanitizer || !strings.Contains(stderr.String(), "fern-sanitizer: "+tc.finding) {
					t.Fatalf("exit=%d, want %d naming %q\n%s", code, e2eharness.ExitSanitizer, tc.finding, stderr.String())
				}
				frames := sanFrameRe.FindAllStringSubmatch(stderr.String(), -1)
				_, rows := dwarfSubprograms(t, out)
				var lines []int
				for _, f := range frames {
					addr, err := strconv.ParseUint(f[1], 16, 64)
					if err != nil {
						t.Fatal(err)
					}
					lines = append(lines, lineOfCall(rows, addr))
				}
				if len(lines) < 2 || lines[0] != 5 || lines[1] != 15 {
					t.Errorf("the frames are at lines %v, want 5 and then 15\n%s", lines, stderr.String())
				}
			})
		}
	}
}

// lineOfCall is the line of the call that returns to addr.
func lineOfCall(rows []dwarf.LineEntry, addr uint64) int {
	line := 0
	for _, r := range rows {
		if r.Address >= addr {
			break
		}
		line = r.Line
	}
	return line
}

// The check of each raw access keeps the flags. popfq is many times slower
// than the rest of the check, so the check does not use it.
func TestSelfHostSanitizeCheckHasNoPopfq(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte("function main(): i32 { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(cli.emit(t, src, "x86-64-linux", "FERN_SANITIZE=1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, probe := range []string{"rd", "held", "wr"} {
		_, body, ok := strings.Cut(string(text), "__fern_san_"+probe+":\n")
		if !ok {
			t.Fatalf("no __fern_san_%s in the assembly", probe)
		}
		body, _, _ = strings.Cut(body, "    ret\n")
		if strings.Contains(body, "popf") || !strings.Contains(body, "sahf") {
			t.Errorf("__fern_san_%s does not keep the flags with sahf:\n%s", probe, body)
		}
	}
}
