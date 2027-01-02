package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const sanOwnerReport = "fern-sanitizer: second context (a thread or stack that does not own the heap used it)"

// sanStraySrc makes a thread with a raw clone on a stack of its own, and
// the thread allocates. Only the runtime floor reaches __syscall6, so the
// runtime CLI compiles it. The spawner sleeps for at most two seconds.
// The syscall numbers are mmap, clone and nanosleep.
func sanStraySrc(mmap, clone, nanosleep int) string {
	r := strings.NewReplacer("MMAP", strconv.Itoa(mmap), "CLONE", strconv.Itoa(clone), "NANOSLEEP", strconv.Itoa(nanosleep))
	return r.Replace(`@noinline
function grow(n: i32): i32 {
  let out: string = "";
  let i: i32 = 0;
  while (i < n) {
    out = out + "ab";
    i = i + 1;
  }
  return out.len();
}

function main(): i32 {
  let ts: usize = __raw_alloc(16);
  __raw_store_ptr(ts, 0, 0 as usize);
  __raw_store_ptr(ts, 1, 10000000 as usize);
  let stack: usize = __syscall6(MMAP, 0, 65536, 3, 34, 0 - 1, 0) as usize;
  let r: i64 = __syscall6(CLONE, 331520, (stack + 65536) as i64, 0, 0, 0, 0);
  if (r == 0) {
    grow(8);
  }
  let i: i32 = 0;
  while (i < 200) {
    __syscall6(NANOSLEEP, ts as i64, 0, 0, 0, 0, 0);
    i = i + 1;
  }
  __free(ts, 16);
  return grow(3);
}
`)
}

// sanStrayCountSrc makes the same thread, which only adds to the count of a
// box that the program owns. It frees and allocates nothing.
func sanStrayCountSrc(mmap, clone, nanosleep int) string {
	r := strings.NewReplacer("MMAP", strconv.Itoa(mmap), "CLONE", strconv.Itoa(clone), "NANOSLEEP", strconv.Itoa(nanosleep))
	return r.Replace(`function main(): i32 {
  let a: u8[] = __alloc_u8(16);
  let p: usize = a as usize;
  let ts: usize = __raw_alloc(16);
  __raw_store_ptr(ts, 0, 0 as usize);
  __raw_store_ptr(ts, 1, 10000000 as usize);
  let stack: usize = __syscall6(MMAP, 0, 65536, 3, 34, 0 - 1, 0) as usize;
  let r: i64 = __syscall6(CLONE, 331520, (stack + 65536) as i64, 0, 0, 0, 0);
  if (r == 0) {
    __fern_rc_inc(p);
  }
  let i: i32 = 0;
  while (i < 200) {
    __syscall6(NANOSLEEP, ts as i64, 0, 0, 0, 0, 0);
    i = i + 1;
  }
  return a.len();
}
`)
}

func compileRuntimeFloor(t *testing.T, target, src string, args []string, env ...string) string {
	t.Helper()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "prog")
	cmd := exec.Command(e2eharness.RuntimeCLI(t), append(append([]string{"-target", target}, args...), "-o", out, srcPath, e2eharness.SelfHostStdlibRoot(t))...)
	cmd.Env = e2eharness.SelfHostChildEnv(env...)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("runtime CLI -target %s: %v\n%s", target, err, msg)
	}
	return out
}

func checkSecondContextReport(t *testing.T, stderr string, code int) {
	t.Helper()
	if code != e2eharness.ExitSanitizer {
		t.Errorf("exit=%d, want %d\nstderr: %s", code, e2eharness.ExitSanitizer, stderr)
	}
	if !strings.Contains(stderr, sanOwnerReport) {
		t.Errorf("stderr does not name the finding: %q", stderr)
	}
	if !strings.Contains(stderr, "backtrace:") {
		t.Errorf("stderr carries no backtrace: %q", stderr)
	}
}

// A thread that runs Fern code off the stack of the program owns no heap.
// Its first allocation is a sanitizer finding.
func TestX86_64SanitizeSecondContextReported(t *testing.T) {
	runner := e2eharness.X86_64Runner(t)
	bin := compileRuntimeFloor(t, e2eharness.TargetX86_64Linux, sanStraySrc(9, 56, 35), nil, "FERN_SANITIZE=1")
	_, stderr, code := runSplit(t, runX86_64Bin(runner, bin))
	checkSecondContextReport(t, stderr, code)
}

func TestArm64SanitizeSecondContextReported(t *testing.T) {
	qemu := e2eharness.Arm64Runner(t)
	bin := compileRuntimeFloor(t, e2eharness.TargetArm64Linux, sanStraySrc(222, 220, 101), nil, "FERN_SANITIZE=1")
	_, stderr, code := runSplit(t, runArm64Bin(qemu, bin))
	checkSecondContextReport(t, stderr, code)
}

// A second context that only counts is a finding at its first count
// operation, on each ISA.
func TestSanitizeSecondContextThatOnlyCounts(t *testing.T) {
	t.Run("x86-64", func(t *testing.T) {
		runner := e2eharness.X86_64Runner(t)
		bin := compileRuntimeFloor(t, e2eharness.TargetX86_64Linux, sanStrayCountSrc(9, 56, 35), nil, "FERN_SANITIZE=1", uncertified)
		_, stderr, code := runSplit(t, runX86_64Bin(runner, bin))
		checkSecondContextReport(t, stderr, code)
	})
	t.Run("arm64", func(t *testing.T) {
		qemu := e2eharness.Arm64Runner(t)
		bin := compileRuntimeFloor(t, e2eharness.TargetArm64Linux, sanStrayCountSrc(222, 220, 101), nil, "FERN_SANITIZE=1", uncertified)
		_, stderr, code := runSplit(t, runArm64Bin(qemu, bin))
		checkSecondContextReport(t, stderr, code)
	})
}

// The stack check passes for every context of a program that has only one.
func TestSanitizeOwnerCleanRunIsSilent(t *testing.T) {
	e2eharness.HeapBoxes(t)
	for _, run := range []func(*testing.T, string) (string, string, int){runSanitizeX86_64, runSanitizeArm64} {
		checkSanitizedBalanced(t, sanCleanSrc, 0, run)
	}
}

// sanUninitSrc writes one byte of a word and reads the others. Under -sanitize
// each byte that it never wrote holds the poison pattern 0x7EEDFACE7EEDFACE,
// little-endian. The word is the unit of a report, so the reads make none.
const sanUninitSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(20);
    let q: usize = __alloc(20);
    __store_u8(p + 8, 0);
    __store_u8(p + 16, 0);
    __memcpy(q, p, 20);
    let w: i64 = __load_i64(q + 8 as usize);
    let b: i32 = __load_u8(q + 19 as usize);
    let a: u8[] = __alloc_u8_uninit(13);
    a = a.with(8, 0u8);
    let c: i32 = a[12] as i32;
    __free(p, 20);
    __free(q, 20);
    if (w == 9146242183059077632i64 && b == 126 && c == 206) {
      return 42;
    }
    return 1;
  }
}`

// A fresh raw block and the elements of __alloc_u8_uninit hold the poison
// pattern, so a read of memory that the program never wrote gives the same
// value on each run.
func TestSanitizeFillsFreshRawBlocks(t *testing.T) {
	wasm := func(t *testing.T, src string) (string, string, int) {
		return runSanitizeWasm(t, src, "FERN_SANITIZE=1")
	}
	for name, run := range map[string]func(*testing.T, string) (string, string, int){"x86-64": runSanitizeX86_64, "arm64": runSanitizeArm64, "wasm32": wasm} {
		t.Run(name, func(t *testing.T) {
			_, stderr, code := run(t, sanUninitSrc)
			if code != 42 || strings.Contains(stderr, "fern-sanitizer:") {
				t.Errorf("exit=%d, want 42 and no finding\nstderr: %s", code, stderr)
			}
		})
	}
}

// sanBoxOverflowSrc writes the byte after the last word of a 16-byte array:
// the first byte of the redzone at the end of its size class. OFFSET is 24 to
// write past the box, or 23 for its last byte.
const sanBoxOverflowSrc = `function main(): i32 {
  unsafe {
    let a: u8[] = __alloc_u8(16);
    let p: usize = a as usize;
    __store_u8(p + OFFSET as usize, 1);
    return a.len();
  }
}`

// A write past the end of a typed box is a finding when the box is released.
// A write inside the box is not.
func TestSanitizeTypedBoxOverflowReported(t *testing.T) {
	const report = "fern-sanitizer: heap-buffer-overflow (a block was written past its end)"
	wasm := func(t *testing.T, src string, env ...string) (string, string, int) {
		return runSanitizeWasm(t, src, append([]string{"FERN_SANITIZE=1"}, env...)...)
	}
	for name, run := range map[string]func(*testing.T, string, ...string) (string, string, int){"x86-64": runSanitizeX86_64With, "arm64": runSanitizeArm64With, "wasm32": wasm} {
		t.Run(name, func(t *testing.T) {
			_, stderr, code := run(t, strings.Replace(sanBoxOverflowSrc, "OFFSET", "24", 1), uncertified)
			if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) {
				t.Errorf("past the box: exit=%d, want %d with the report\nstderr: %s", code, e2eharness.ExitSanitizer, stderr)
			}
			_, stderr, code = run(t, strings.Replace(sanBoxOverflowSrc, "OFFSET", "23", 1), uncertified)
			if code != 16 || strings.Contains(stderr, "fern-sanitizer:") {
				t.Errorf("inside the box: exit=%d, want 16 and no finding\nstderr: %s", code, stderr)
			}
		})
	}
}

func runSanitizeWasm(t *testing.T, src string, env ...string) (string, string, int) {
	t.Helper()
	core := e2eharness.CompileSelfHostSource(t, e2eharness.TargetWasm32Wasi, src, env)
	return runSplit(t, e2eharness.RunWasmCore(t, core))
}

// sanWasmChurnSrc releases 300000 blocks of 16 KiB, 4.9 GB in all. Wasm32 has
// 4 GiB, so the run ends only when the quarantine hands its oldest blocks
// back to the free lists.
const sanWasmChurnSrc = `function hold(n: i32): i32 {
  let b: u8[] = __alloc_u8(n);
  return b.len();
}
function main(): i32 {
  let i: i32 = 0;
  while (i < 300000) {
    hold(16384);
    i = i + 1;
  }
  return 42;
}`

// The wasm runtime reports a use of a freed block and a second raw release as
// the native one does, and its quarantine recycles past its budget.
func TestWasmSanitizeReportsFreedBlocks(t *testing.T) {
	_, stderr, code := runSanitizeWasm(t, sanStaleTouchSrc, "FERN_SANITIZE=1")
	if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, "fern-sanitizer: use-after-free (touched a quarantined block)") {
		t.Errorf("stale touch: exit=%d, want %d with the report\nstderr: %s", code, e2eharness.ExitSanitizer, stderr)
	}
	_, stderr, code = runSanitizeWasm(t, sanCleanSrc, "FERN_SANITIZE=1")
	if code != 0 || strings.Contains(stderr, "fern-sanitizer:") {
		t.Errorf("clean run: exit=%d, want 0 and no finding\nstderr: %s", code, stderr)
	}
	_, stderr, code = runSanitizeWasm(t, sanWasmChurnSrc, "FERN_SANITIZE=1")
	if code != 42 || strings.Contains(stderr, "fern-sanitizer:") {
		t.Errorf("churn: exit=%d, want 42 and no finding\nstderr: %s", code, stderr)
	}
	const rawTwiceSrc = `function main(): i32 {
  unsafe {
      let a: usize = __alloc(64);
      __free(a, 64);
      __free(a, 64);
      return 0;
  }
}`
	for _, env := range [][]string{{"FERN_SANITIZE=1"}, nil} {
		_, stderr, code = runSanitizeWasm(t, rawTwiceSrc, env...)
		if code == 0 || !strings.Contains(stderr, "fern: release of memory that is already free") {
			t.Errorf("%v: raw double free: exit=%d, want the report\nstderr: %s", env, code, stderr)
		}
	}
}

// A write into a released block by a vector store, which has no check at the
// store. The churn of 72 MiB passes the default
// budget of the quarantine, so its eviction finds the write before the
// program prints. Offset 0 is the count word, and offset 40 is the payload.
const sanWasmEvictWriteSrc = `function main(): i32 {
  unsafe {
    let keep: usize = __alloc(64);
    __free(keep, 64);
    __i64x2_store(keep + OFFSET, __i64x2_splat(7));
    let i: i32 = 0;
    while (i < 1100) {
      let p: usize = __alloc(65536);
      __free(p, 65536);
      i = i + 1;
    }
  }
  print("survived");
  return 0;
}`

// A write into a released block with no release after it: the block is
// still in the quarantine when the program exits. The write is a
// vector store, which has no check at the store.
const sanWasmExitWriteSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __free(p, 64);
    __i64x2_store(p + 40, __i64x2_splat(7));
  }
  print("survived");
  return 0;
}`

// A store through a dangling pointer, spelled STORE. A report at the store
// comes before the print, and a report at exit comes after it.
const sanWasmPayloadStoreSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __free(p, 64);
    STORE;
  }
  print("survived");
  return 0;
}`

// A read through a dangling pointer, spelled READ.
const sanWasmPayloadReadSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __store_u8(p + 40, 7);
    __free(p, 64);
    print((READ).to_string());
  }
  return 0;
}`

// Blocks that are released, evicted and allocated again. Each read is of a
// block that the program owns.
const sanWasmReuseReadSrc = `function main(): i32 {
  let total: i64 = 0;
  let i: i32 = 0;
  unsafe {
    while (i < 40000) {
      let q: usize = __alloc(64);
      __store_u8(q + 40, 7);
      __store_i64(q + 48, 7);
      total = total + (__load_u8(q + 40) as i64) + __load_i64(q + 48) - __load_i64(q + 48);
      __free(q, 64);
      i = i + 1;
    }
  }
  print(total.to_string());
  return 0;
}`

// A 3000-byte block takes a class of 3072 bytes. A write at byte 3008 lands
// in the class past the request, and a write at byte 2999 is in bounds.
const sanWasmSlackSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(3000);
    __store_u8(p + OFFSET, 7);
    __free(p, 3000);
  }
  print("survived");
  return 0;
}`

// The release of a block checks the bytes of its class past the request, as
// the native release does.
func TestWasmSanitizeReportsSlackWrite(t *testing.T) {
	stdout, stderr, code := runSanitizeWasm(t, strings.Replace(sanWasmSlackSrc, "OFFSET", "3008", 1), "FERN_SANITIZE=1")
	if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, "fern-sanitizer: heap-buffer-overflow (a block was written past its end)") || strings.Contains(stdout, "survived") {
		t.Errorf("past the request: exit=%d, want %d with the report\nstdout: %s\nstderr: %s", code, e2eharness.ExitSanitizer, stdout, stderr)
	}
	stdout, stderr, code = runSanitizeWasm(t, strings.Replace(sanWasmSlackSrc, "OFFSET", "2999", 1), "FERN_SANITIZE=1")
	if code != 0 || !strings.Contains(stdout, "survived") || strings.Contains(stderr, "fern-sanitizer:") {
		t.Errorf("last byte of the request: exit=%d, want a clean run\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
}

// A 13-byte block written at byte OFFSET. Bytes 13 to 15 are the rounding of
// the request to 8 bytes.
const sanWasmRoundingSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(13);
    __store_u8(p + OFFSET, 7);
    __free(p, 13);
  }
  print("survived");
  return 0;
}`

// A raw release checks the bytes of the last word past the request, as the
// native release does.
func TestWasmSanitizeReportsRoundingWrite(t *testing.T) {
	const report = "fern-sanitizer: heap-buffer-overflow (a block was written past its end)"
	for _, offset := range []string{"13", "15"} {
		stdout, stderr, code := runSanitizeWasm(t, strings.Replace(sanWasmRoundingSrc, "OFFSET", offset, 1), "FERN_SANITIZE=1")
		if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) || strings.Contains(stdout, "survived") {
			t.Errorf("write at %s: exit=%d, want %d with the report\nstdout: %s\nstderr: %s", offset, code, e2eharness.ExitSanitizer, stdout, stderr)
		}
	}
	stdout, stderr, code := runSanitizeWasm(t, strings.Replace(sanWasmRoundingSrc, "OFFSET", "12", 1), "FERN_SANITIZE=1")
	if code != 0 || !strings.Contains(stdout, "survived") || strings.Contains(stderr, "fern-sanitizer:") {
		t.Errorf("last byte of the request: exit=%d, want a clean run\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	stdout, stderr, code = runSanitizeWasm(t, strings.Replace(sanWasmRoundingSrc, "OFFSET", "13", 1))
	if code != 0 || !strings.Contains(stdout, "survived") {
		t.Errorf("release build: exit=%d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
}

// A 64-byte block that is never released, written at byte OFFSET.
const sanWasmLeakedRedzoneSrc = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    __store_u8(p + OFFSET, 7);
  }
  print("survived");
  return 0;
}`

// At exit the leak census checks the redzone of each block that is still
// live, as the native census does.
func TestWasmSanitizeReportsLeakedBlockRedzone(t *testing.T) {
	const report = "fern-sanitizer: heap-buffer-overflow (a block was written past its end)"
	const leak = "fern-sanitizer: leak 64 bytes in 1 blocks"
	for _, offset := range []string{"64", "79"} {
		stdout, stderr, code := runSanitizeWasm(t, strings.Replace(sanWasmLeakedRedzoneSrc, "OFFSET", offset, 1), "FERN_SANITIZE=1")
		if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) || !strings.Contains(stderr, leak) || !strings.Contains(stdout, "survived") {
			t.Errorf("write at %s: exit=%d, want %d with the leak verdict and the report\nstdout: %s\nstderr: %s", offset, code, e2eharness.ExitSanitizer, stdout, stderr)
		}
	}
	stdout, stderr, code := runSanitizeWasm(t, strings.Replace(sanWasmLeakedRedzoneSrc, "OFFSET", "63", 1), "FERN_SANITIZE=1")
	if code != 0 || strings.Contains(stderr, report) || !strings.Contains(stderr, leak) || !strings.Contains(stdout, "survived") {
		t.Errorf("write at 63: exit=%d, want the leak verdict and no report\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	stdout, stderr, code = runSanitizeWasm(t, strings.Replace(sanWasmLeakedRedzoneSrc, "OFFSET", "64", 1))
	if code != 0 || !strings.Contains(stdout, "survived") {
		t.Errorf("release build: exit=%d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
}

// Two Chain$Link boxes, one Pt box and one raw block leak. The count of the
// first element of each array gets one more reference, which nothing drops.
const sanWasmBoxLeakSrc = `enum Chain { Link(i32, Chain), End }
struct Pt { x: i32, y: i32 }
@noinline function make(n: i32): Chain { return Link(n, Link(n + 1, End)); }
@noinline function sum(c: Chain): i32 { return match (c) { Link(v, rest) => v + sum(rest), End => 0 }; }
@noinline function pt(n: i32): Pt { return Pt { x: n, y: n + 1 }; }
function main(): i32 {
  let cs: Chain[] = [make(3), make(4)];
  let ps: Pt[] = [pt(4), pt(5)];
  unsafe {
    LEAK
  }
  return sum(cs[0]) + ps[0].x - 11;
}`

const sanWasmBoxLeak = `__fern_rc_inc(__load_ptr(cs as usize + 8));
    __fern_rc_inc(__load_ptr(ps as usize + 8));
    let q: usize = __alloc(60);`

// An E$A box becomes an E$B box in place, and a second E$A box becomes a
// tuple in place. Each of the two leaks.
const sanWasmReuseLeakSrc = `enum E { A(i32, i32), B(i32, i32) }
@noinline function mk(n: i32): E { return A(n, n + 1); }
@noinline function flip(e: E): E { return match (e) { A(x, y) => B(y, x), B(x, y) => A(y, x) }; }
@noinline function tup(e: E): (i32, i32, i32) { return match (e) { A(x, y) => (x, y, 1), B(x, y) => (y, x, 2) }; }
function main(): i32 {
  let es: E[] = [flip(mk(4))];
  let ts: (i32, i32, i32)[] = [tup(mk(6))];
  unsafe {
    __fern_rc_inc(__load_ptr(es as usize + 8));
    __fern_rc_inc(__load_ptr(ts as usize + 8));
  }
  let (a, b, c) = ts[0];
  return match (es[0]) { A(x, y) => 1, B(x, y) => x - y - 1 } + a + b + c - 14;
}`

// A dyn box of an i32 leaks.
const sanWasmDynLeakSrc = `trait Show { function (self: Self) show(): i32; }
impl Show for i32 { function (self: Self) show(): i32 { return self; } }
@noinline function boxed(n: i32): dyn Show { return n; }
function main(): i32 {
  let ds: (dyn Show)[] = [boxed(3)];
  unsafe { __fern_rc_inc(__load_ptr(ds as usize + 8)); }
  return ds[0].show() - 3;
}`

// An IoError box that the runtime makes leaks.
const sanWasmIoErrorLeakSrc = `import "std/filesystem";
@noinline function fail(): IoError[] {
  return match (filesystem.read("/no/such/file")) { Ok(s) => [], Err(e) => [e] };
}
function main(): i32 {
  let es = fail();
  unsafe { __fern_rc_inc(__load_ptr(es as usize + 8)); }
  return es.len() - 1;
}`

var sanWasmIoErrorRowRe = regexp.MustCompile(`fern-sanitizer: leak (\d+) bytes in 1 blocks\nfern-sanitizer:  1 IoError\$\w+, (\d+) bytes\n`)

// The leak census names each shape that leaked, with its number of blocks
// and bytes, as the native census does. The link record of a box holds its
// shape.
func TestWasmSanitizeCensusNamesTheShape(t *testing.T) {
	cases := []struct {
		name, src string
		want      []string
	}{
		{"box", strings.Replace(sanWasmBoxLeakSrc, "LEAK", sanWasmBoxLeak, 1), []string{"fern-sanitizer: leak 160 bytes in 4 blocks\nfern-sanitizer:  1 blocks with no shape, 64 bytes\nfern-sanitizer:  2 Chain$Link, 64 bytes\nfern-sanitizer:  1 Pt, 32 bytes\n"}},
		{"reuse", sanWasmReuseLeakSrc, []string{"fern-sanitizer: leak 64 bytes in 2 blocks\nfern-sanitizer:  1 blocks with no shape, 32 bytes\nfern-sanitizer:  1 E$B, 32 bytes\n"}},
		{"dyn", sanWasmDynLeakSrc, []string{"fern-sanitizer: leak 24 bytes in 1 blocks\nfern-sanitizer:  1 i32, 24 bytes\n"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, stderr, code := runSanitizeWasm(t, c.src, "FERN_SANITIZE=1")
			if code != 0 {
				t.Errorf("exit=%d, want 0\nstderr: %s", code, stderr)
			}
			for _, want := range c.want {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr has no %q:\n%s", want, stderr)
				}
			}
			if strings.Contains(stderr, "E$A") {
				t.Errorf("the census names the shape that a box had before its reuse:\n%s", stderr)
			}
		})
	}
	// The variant depends on what the host lets the program open.
	_, stderr, code := runSanitizeWasm(t, sanWasmIoErrorLeakSrc, "FERN_SANITIZE=1")
	if m := sanWasmIoErrorRowRe.FindStringSubmatch(stderr); code != 0 || m == nil || m[1] != m[2] {
		t.Errorf("a box of the runtime: exit=%d, want one IoError row with each byte of the verdict\nstderr: %s", code, stderr)
	}
	_, stderr, code = runSanitizeWasm(t, strings.Replace(sanWasmBoxLeakSrc, "LEAK", "", 1), "FERN_SANITIZE=1")
	if code != 0 || strings.Contains(stderr, "fern-sanitizer:") {
		t.Errorf("clean run: exit=%d, want no census line\nstderr: %s", code, stderr)
	}
	exits := strings.Replace(strings.Replace(sanWasmBoxLeakSrc, "LEAK", sanWasmBoxLeak, 1), "return sum(cs[0]) + ps[0].x - 11;", "exit(sum(cs[0]) + ps[0].x - 11);\n  return 1;", 1)
	_, stderr, code = runSanitizeWasm(t, exits, "FERN_SANITIZE=1")
	if code != 0 || !strings.Contains(stderr, "from=exit") || strings.Contains(stderr, "fern-sanitizer:") {
		t.Errorf("exit(): exit=%d, want the census marked from=exit and no verdict\nstderr: %s", code, stderr)
	}
}

// Two raw blocks of 64 bytes, and a write BACK bytes before the second. The
// 16 bytes before the second block are the link record of the first.
const sanWasmBeforeSrc = `function main(): i32 {
  unsafe {
    let a: usize = __alloc(64);
    let b: usize = __alloc(64);
    __store_u8(b - BACK, 7);
    RELEASE
  }
  print("survived");
  return 0;
}`

// A write before the start of a block lands in the link record of the block
// before it. The release of a block and the census at exit check the record.
func TestWasmSanitizeReportsWriteBeforeBlock(t *testing.T) {
	const report = "fern-sanitizer: heap-buffer-overflow (the words between two blocks were written)"
	released := strings.Replace(sanWasmBeforeSrc, "RELEASE", "__free(b, 64);\n    __free(a, 64);", 1)
	leaked := strings.Replace(sanWasmBeforeSrc, "RELEASE", "", 1)
	for _, back := range []string{"1", "16"} {
		src := strings.Replace(released, "BACK", back, 1)
		stdout, stderr, code := runSanitizeWasm(t, src, "FERN_SANITIZE=1")
		if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) || strings.Contains(stdout, "survived") {
			t.Errorf("write %s before: exit=%d, want %d with the report\nstdout: %s\nstderr: %s", back, code, e2eharness.ExitSanitizer, stdout, stderr)
		}
		stdout, stderr, code = runSanitizeWasm(t, src)
		if code != 0 || !strings.Contains(stdout, "survived") {
			t.Errorf("write %s before, release build: exit=%d\nstdout: %s\nstderr: %s", back, code, stdout, stderr)
		}
		stdout, stderr, code = runSanitizeWasm(t, strings.Replace(leaked, "BACK", back, 1), "FERN_SANITIZE=1")
		if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) || !strings.Contains(stderr, "fern-sanitizer: leak 128 bytes in 2 blocks") {
			t.Errorf("write %s before a leaked block: exit=%d, want %d with the leak verdict and the report\nstdout: %s\nstderr: %s", back, code, e2eharness.ExitSanitizer, stdout, stderr)
		}
	}
	stdout, stderr, code := runSanitizeWasm(t, strings.Replace(released, "BACK", "0", 1), "FERN_SANITIZE=1")
	if code != 0 || !strings.Contains(stdout, "survived") || strings.Contains(stderr, "fern-sanitizer") {
		t.Errorf("first byte of the block: exit=%d, want a clean run\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
}

// The wasm quarantine fills a released block with the poison pattern and
// checks it at eviction and at exit, as the native quarantine does.
func TestWasmSanitizeReportsWriteAfterFree(t *testing.T) {
	const report = "fern-sanitizer: write-after-free (a quarantined block was written)"
	for _, offset := range []string{"0", "40"} {
		src := strings.Replace(sanWasmEvictWriteSrc, "OFFSET", offset, 1)
		stdout, stderr, code := runSanitizeWasm(t, src, "FERN_SANITIZE=1")
		if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) || strings.Contains(stdout, "survived") {
			t.Errorf("eviction, offset %s: exit=%d, want %d with the report before the print\nstdout: %s\nstderr: %s", offset, code, e2eharness.ExitSanitizer, stdout, stderr)
		}
		stdout, _, code = runSanitizeWasm(t, src)
		if code != 0 || !strings.Contains(stdout, "survived") {
			t.Errorf("eviction, offset %s, no flag: exit=%d\nstdout: %s", offset, code, stdout)
		}
	}
	stdout, stderr, code := runSanitizeWasm(t, sanWasmExitWriteSrc, "FERN_SANITIZE=1")
	if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) {
		t.Errorf("at exit: exit=%d, want %d with the report\nstdout: %s\nstderr: %s", code, e2eharness.ExitSanitizer, stdout, stderr)
	}
	stdout, _, code = runSanitizeWasm(t, sanWasmExitWriteSrc)
	if code != 0 || !strings.Contains(stdout, "survived") {
		t.Errorf("at exit, no flag: exit=%d\nstdout: %s", code, stdout)
	}
}

// A raw read of a block in the quarantine reports, as on x86-64 and arm64.
// Each width of load, the first word of the block and an index that is not a
// constant are checked. A release build reads the
// stale byte, and reads of blocks that the quarantine evicted and the
// allocator gave out again are clean.
func TestWasmSanitizeReportsReadAfterFree(t *testing.T) {
	const report = "fern-sanitizer: use-after-free (a released block was read)"
	reads := map[string]string{
		"u8":       "__load_u8(p + 40) as i64",
		"load-ptr": "__load_ptr(p + 40) as i64",
		"i32":      "__load_i32(p + 40) as i64",
		"i64":      "__load_i64(p + 40)",
		"word-0":   "__load_i64(p) - __load_i64(p) + (__load_u8(p + 40) as i64)",
		"index":    "__load_u8(p + ((p & 1) + 40)) as i64",
		"atomic":   "__atomic_load(\"16.acquire\", p + 40)",
	}
	for name, read := range reads {
		src := strings.Replace(sanWasmPayloadReadSrc, "READ", read, 1)
		stdout, stderr, code := runSanitizeWasmFlags(t, src, "-sanitize")
		if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) || stdout != "" {
			t.Errorf("%s: exit=%d, want %d with the report and no output\nstdout: %s\nstderr: %s", name, code, e2eharness.ExitSanitizer, stdout, stderr)
		}
	}
	src := strings.Replace(sanWasmPayloadReadSrc, "READ", reads["u8"], 1)
	stdout, stderr, code := runSanitizeWasmFlags(t, src)
	if code != 0 || strings.TrimSpace(stdout) != "7" {
		t.Errorf("release build: exit=%d, printed %q; want the stale byte 7\nstderr: %s", code, stdout, stderr)
	}
	for _, flags := range [][]string{{"-sanitize", "-quarantine", "1M"}, {"-sanitize"}} {
		stdout, stderr, code := runSanitizeWasmFlags(t, sanWasmReuseReadSrc, flags...)
		if code != 0 || strings.TrimSpace(stdout) != "280000" || strings.Contains(stderr, "fern-sanitizer") {
			t.Errorf("%v, reads of blocks used again: exit=%d, want a clean run that prints 280000\nstdout: %s\nstderr: %s", flags, code, stdout, stderr)
		}
	}
}

// A raw load from a word that no raw store wrote reports. Each width of load
// and an index that is not a constant are checked, and each kind of write has a
// control. A release build of the first case makes no report.
func TestWasmSanitizeReportsUninitializedRead(t *testing.T) {
	const report = "fern-sanitizer: uninitialized read (a raw block was read before it was written)"
	const src = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    let q: usize = __alloc(64);
    __memset(q, 7, 64);
    WRITE;
    print((READ).to_string());
    __free(p, 64);
    __free(q, 64);
  }
  return 0;
}`
	for _, tc := range []struct{ name, write, read, want string }{
		{"u8", "__store_u8(p, 7)", "__load_u8(p + 40)", ""},
		{"i32", "__store_i32(p + 32, 7)", "__load_i32(p + 40)", ""},
		{"i64", "__store_i64(p + 48, 7)", "__load_i64(p + 40)", ""},
		{"load-ptr", "__store_u8(p, 7)", "__load_ptr(p + 40) as i64", ""},
		{"last-byte", "__memset(p, 7, 56)", "__load_u8(p + 63)", ""},
		{"index", "__store_u8(p, 7)", "__load_u8(p + ((p & 1) + 40))", ""},
		{"vector", "__store_u8(p + 24, 7)", "__i64x2_lane(__i64x2_load_ptr(p + 16), 0)", ""},
		{"written-u8", "__store_u8(p + 40, 7)", "__load_u8(p + 40)", "7"},
		{"written-by-memset", "__memset(p, 0, 48)", "__load_i64(p + 40)", "0"},
		{"written-by-memcpy", "__memcpy(p, q, 64)", "__load_u8(p + 63)", "7"},
		{"written-by-vector", "__i64x2_store(p + 32, __i64x2_splat(3i64))", "__load_i64(p + 40)", "3"},
		{"vector-past-the-written-part", "__store_i64(p + 40, 5)", "__i64x2_lane(__i64x2_load_ptr(p + 40), 0)", "5"},
		{"copy", "__memcpy(q, p, 64)", "__load_u8(q + 40)", ""},
		{"copy-of-a-copy", "let r: usize = __alloc(64); __memcpy(r, p, 64); __memcpy(q, r, 64); __free(r, 64)", "__load_u8(q + 63)", ""},
		{"copy-to-a-half-word", "__memcpy(q + 4, p, 40)", "__load_u8(q + 24)", ""},
		{"copy-of-a-part", "__memset(p, 1, 40); __memcpy(q, p, 64)", "__load_u8(q + 40)", ""},
		{"copied-around-the-written-part", "__memset(p, 1, 40); __memcpy(q, p, 64)", "__load_u8(q + 39)", "1"},
		{"copy-of-less-than-a-word", "__memcpy(q + 1, p, 6)", "__load_u8(q + 1)", "206"},
		{"array", "let a: u8[] = __alloc_u8_uninit(64)", "a[(p & 1) as i32 + 40]", ""},
		{"array-constant-index", "let a: u8[] = __alloc_u8_uninit(64)", "a[40]", ""},
		{"array-last-element", "let a: u8[] = __alloc_u8_uninit(61)", "a[60]", ""},
		{"array-raw-read", "let a: u8[] = __alloc_u8_uninit(64)", "__load_u8(a as usize + 48) + a.len()", ""},
		{"array-from-a-copy", "let a: i64[] = __alloc_i64(8); __memcpy(a as usize + 8, p, 64)", "a[(p & 1) as i32 + 5]", ""},
		{"written-array", "let a: u8[] = __alloc_u8_uninit(64); a = a.with((p & 1) as i32 + 40, 9u8)", "a[(p & 1) as i32 + 40]", "9"},
		{"written-array-with-the-pattern", "let a: i64[] = __alloc_i64(8); __memcpy(a as usize + 8, p, 64); a = a.with((p & 1) as i32 + 5, 9146242183059077838i64)", "a[(p & 1) as i32 + 5]", "9146242183059077838"},
		{"vector-element", "let a: u8[] = __alloc_u8_uninit(64)", "__u8x16_lane(__u8x16_load(a, 40), 0)", ""},
		{"element-written-by-vector", "let a: u8[] = __u8x16_with(__alloc_u8_uninit(64), 32, __u8x16_splat(9u8))", "a[40]", "9"},
	} {
		prog := strings.Replace(strings.Replace(src, "WRITE", tc.write, 1), "READ", tc.read, 1)
		stdout, stderr, code := runSanitizeWasmFlags(t, prog, "-sanitize")
		if tc.want == "" {
			if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) || stdout != "" {
				t.Errorf("%s: exit=%d, want %d with the report and no output\nstdout: %s\nstderr: %s", tc.name, code, e2eharness.ExitSanitizer, stdout, stderr)
			}
		} else if code != 0 || strings.TrimSpace(stdout) != tc.want || strings.Contains(stderr, "fern-sanitizer") {
			t.Errorf("%s: exit=%d, want a clean run that prints %s\nstdout: %s\nstderr: %s", tc.name, code, tc.want, stdout, stderr)
		}
	}
	reuse := `function main(): i32 {
  unsafe {
    let i: i32 = 0;
    while (i < 40000) {
      let q: usize = __alloc(64);
      __memset(q, 7, 64);
      __free(q, 64);
      i = i + 1;
    }
    print(__load_u8(__alloc(64) + 40).to_string());
  }
  return 0;
}`
	stdout, stderr, code := runSanitizeWasmFlags(t, reuse, "-sanitize", "-quarantine", "1M")
	if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) || stdout != "" {
		t.Errorf("a block used again: exit=%d, want %d with the report and no output\nstdout: %s\nstderr: %s", code, e2eharness.ExitSanitizer, stdout, stderr)
	}
	stdout, stderr, code = runSanitizeWasmFlags(t, reuse)
	if code != 0 || strings.TrimSpace(stdout) != "7" {
		t.Errorf("release build: exit=%d, printed %q; want the stale byte 7\nstderr: %s", code, stdout, stderr)
	}
}

// A read of an element of an array after the release of the array reports. Each
// width of element is checked with a constant index and with a variable one.
func TestWasmSanitizeReportsElementAfterFree(t *testing.T) {
	const report = "fern-sanitizer: use-after-free (a released block was read)"
	const releasedElementSrc = `import "std/process";

@noinline
function release(at: usize): () {
  unsafe {
    __fern_rc_dec(at);
  }
}

function main(): i32 {
  let k = process.arguments().len();
  let a: ELEM[] = [];
  for i in 0..16 {
    a = a.append(i as ELEM);
  }
  unsafe {
    release(a as usize);
  }
  let n = a[INDEX] as i32;
  print(n.to_string());
  return 0;
}
`
	for _, elem := range []string{"u8", "i16", "i32", "i64", "f64"} {
		for _, index := range []string{"9", "k + 9"} {
			src := strings.NewReplacer("ELEM", elem, "INDEX", index).Replace(releasedElementSrc)
			stdout, stderr, code := runSanitizeWasmFlags(t, src, "-sanitize")
			if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) || stdout != "" {
				t.Errorf("%s[%s]: exit=%d, want %d with the report and no output\nstdout: %s\nstderr: %s", elem, index, code, e2eharness.ExitSanitizer, stdout, stderr)
			}
		}
	}
}

// A raw store to a block in the quarantine reports at the store, as on x86-64
// and arm64. Each width of store, the first word of the block and an index
// that is not a constant are checked. The read test's reuse case stores into
// blocks that were evicted and given out again, and it stays clean.
func TestWasmSanitizeReportsStoreAfterFree(t *testing.T) {
	const report = "fern-sanitizer: write-after-free (a quarantined block was written)"
	stores := map[string]string{
		"u8":     "__store_u8(p + 40, 7)",
		"i32":    "__store_i32(p + 40, 7)",
		"i64":    "__store_i64(p + 40, 7)",
		"ptr":    "__store_ptr(p + 40, p)",
		"word-0": "__store_i64(p, 7)",
		"index":  "__store_u8(p + ((p & 1) + 40), 7)",
		"atomic": "__atomic_store(\"16.release\", p + 40, 7)",
		"add":    "__atomic_add(\"64.seqcst\", p + 40, 7)",
		"cas":    "__atomic_cas(\"32.seqcst\", p + 40, 7, 8)",
	}
	for name, store := range stores {
		src := strings.Replace(sanWasmPayloadStoreSrc, "STORE", store, 1)
		stdout, stderr, code := runSanitizeWasmFlags(t, src, "-sanitize")
		if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, report) || stdout != "" {
			t.Errorf("%s: exit=%d, want %d with the report and no output\nstdout: %s\nstderr: %s", name, code, e2eharness.ExitSanitizer, stdout, stderr)
		}
	}
	src := strings.Replace(sanWasmPayloadStoreSrc, "STORE", stores["u8"], 1)
	stdout, stderr, code := runSanitizeWasmFlags(t, src)
	if code != 0 || strings.TrimSpace(stdout) != "survived" {
		t.Errorf("release build: exit=%d, printed %q\nstderr: %s", code, stdout, stderr)
	}
}

// A __memcpy or a __memset into a block in the quarantine, or a __memcpy out of
// one, reports before the program prints. The same calls on a live block are
// clean.
func TestWasmSanitizeReportsBulkAfterFree(t *testing.T) {
	const waf = "fern-sanitizer: write-after-free (a quarantined block was written)"
	const raf = "fern-sanitizer: use-after-free (a released block was read)"
	const src = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    let q: usize = __alloc(64);
    __free(p, 64);
    BULK;
    __free(q, 64);
  }
  print("survived");
  return 0;
}`
	for _, tc := range []struct{ bulk, report string }{
		{"__memcpy(p + 40, q, 16)", waf},
		{"__memset(p + 40, 7, 16)", waf},
		{"__memset(p + 63, 7, 1)", waf},
		{"__memcpy(q, p + 40, 16)", raf},
	} {
		prog := strings.Replace(src, "BULK", tc.bulk, 1)
		stdout, stderr, code := runSanitizeWasmFlags(t, prog, "-sanitize")
		if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, tc.report) || stdout != "" {
			t.Errorf("%s: exit=%d, want %d with %q and no output\nstdout: %s\nstderr: %s", tc.bulk, code, e2eharness.ExitSanitizer, tc.report, stdout, stderr)
		}
		stdout, stderr, code = runSanitizeWasmFlags(t, prog)
		if code != 0 || strings.TrimSpace(stdout) != "survived" {
			t.Errorf("%s, release build: exit=%d, printed %q\nstderr: %s", tc.bulk, code, stdout, stderr)
		}
	}
	for _, bulk := range []string{"__memcpy(q, q + 32, 16)", "__memset(q, 7, 64)", "__memset(q, 7, 0)"} {
		stdout, stderr, code := runSanitizeWasmFlags(t, strings.Replace(src, "BULK", bulk, 1), "-sanitize")
		if code != 0 || strings.TrimSpace(stdout) != "survived" {
			t.Errorf("%s on a live block: exit=%d, want a clean run\nstdout: %s\nstderr: %s", bulk, code, stdout, stderr)
		}
	}
}

// A vector load out of a block in the quarantine, or a vector store into one,
// reports before the program prints. An access that starts in the middle of a
// word checks each word that it touches. The same accesses on a live block are
// clean.
func TestWasmSanitizeReportsVectorAfterFree(t *testing.T) {
	const waf = "fern-sanitizer: write-after-free (a quarantined block was written)"
	const raf = "fern-sanitizer: use-after-free (a released block was read)"
	const src = `function main(): i32 {
  unsafe {
    let p: usize = __alloc(64);
    let q: usize = __alloc(64);
    __free(p, 64);
    VECTOR;
    __free(q, 64);
  }
  print("survived");
  return 0;
}`
	for _, tc := range []struct{ vector, report string }{
		{"__i64x2_store(q, __i64x2_load_ptr(p + 40))", raf},
		{"__i64x2_store(q, __i64x2_load_ptr(p + 44))", raf},
		{"__i64x2_store(p + 40, __i64x2_splat(1i64))", waf},
		{"__i64x2_store(p + 44, __i64x2_splat(1i64))", waf},
	} {
		prog := strings.Replace(src, "VECTOR", tc.vector, 1)
		stdout, stderr, code := runSanitizeWasmFlags(t, prog, "-sanitize")
		if code != e2eharness.ExitSanitizer || !strings.Contains(stderr, tc.report) || stdout != "" {
			t.Errorf("%s: exit=%d, want %d with %q and no output\nstdout: %s\nstderr: %s", tc.vector, code, e2eharness.ExitSanitizer, tc.report, stdout, stderr)
		}
		stdout, stderr, code = runSanitizeWasmFlags(t, prog)
		if code != 0 || strings.TrimSpace(stdout) != "survived" {
			t.Errorf("%s, release build: exit=%d, printed %q\nstderr: %s", tc.vector, code, stdout, stderr)
		}
	}
	live := strings.Replace(src, "VECTOR", "__i64x2_store(q + 44, __i64x2_splat(3i64));\n    __i64x2_store(q + 8, __i64x2_load_ptr(q + 44))", 1)
	stdout, stderr, code := runSanitizeWasmFlags(t, live, "-sanitize")
	if code != 0 || strings.TrimSpace(stdout) != "survived" {
		t.Errorf("vectors on a live block: exit=%d, want a clean run\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
}

func runSanitizeWasmFlags(t *testing.T, src string, flags ...string) (string, string, int) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "prog.wasm")
	args := append([]string{"-target", e2eharness.TargetWasm32Wasi, "-emit", "core-module"}, flags...)
	cmd := exec.Command(e2eharness.SelfHostCLI(t), append(args, "-o", out, in, e2eharness.SelfHostStdlibRoot(t))...)
	cmd.Env = e2eharness.SelfHostChildEnv()
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile %v: %v\n%s", flags, err, msg)
	}
	return runSplit(t, e2eharness.RunWasmCore(t, out))
}
