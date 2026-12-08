package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The write loops of sembytecopy over elements of 2, 4 and 8 bytes. Each `ref`
// function does the same writes through a call, which keeps its loop element
// by element.
const writeLoopFunctions = `@noinline function write16(own a: u16[], at: i32, src: u16[], from: i32, n: i32): u16[] {
  for i in 0..n { a = a.with(at + i, src[from + i]); }
  return a;
}
@noinline function writei16(own a: i16[], at: i32, src: [i16], from: i32, n: i32): i16[] {
  let i = 0;
  while (i < n) { a = a.with(at + i, src[from + i]); i += 1; }
  return a;
}
@noinline function write32(own a: i32[], at: i32, src: [i32], from: i32, n: i32): i32[] {
  let i = 0;
  while (i < n) { a = a.with(at + i, src[from + i]); i = i + 1; }
  return a;
}
@noinline function writef32(own a: f32[], src: f32[], n: i32): f32[] {
  for i in 0..n { a = a.with(i, src[i]); }
  return a;
}
@noinline function writec(own a: char[], src: [char], n: i32): char[] {
  for i in 0..n { a = a.with(i + 1, src[i]); }
  return a;
}
@noinline function write64(own a: i64[], at: i32, src: i64[], from: i32, n: i32): i64[] {
  for i in 0..n { a = a.with(at + i, src[from + i]); }
  return a;
}
@noinline function writef64(own a: f64[], src: [f64], lo: i32, hi: i32): f64[] {
  for i in lo..hi { a = a.with(i, src[i + 2]); }
  return a;
}
@noinline function shifted(before: i32[], n: i32): i32[] {
  let a = before;
  for i in 0..n { a = a.with(i + 1, before[i]); }
  return a;
}
@noinline function set16(own a: u16[], i: i32, v: u16): u16[] { return a.with(i, v); }
@noinline function seti16(own a: i16[], i: i32, v: i16): i16[] { return a.with(i, v); }
@noinline function set32(own a: i32[], i: i32, v: i32): i32[] { return a.with(i, v); }
@noinline function setf32(own a: f32[], i: i32, v: f32): f32[] { return a.with(i, v); }
@noinline function setc(own a: char[], i: i32, v: char): char[] { return a.with(i, v); }
@noinline function set64(own a: i64[], i: i32, v: i64): i64[] { return a.with(i, v); }
@noinline function setf64(own a: f64[], i: i32, v: f64): f64[] { return a.with(i, v); }
@noinline function rwrite16(own a: u16[], at: i32, src: u16[], from: i32, n: i32): u16[] {
  let i = 0;
  while (i < n) { let x = src[from + i]; a = set16(a, at + i, x); i += 1; }
  return a;
}
@noinline function rwritei16(own a: i16[], at: i32, src: [i16], from: i32, n: i32): i16[] {
  let i = 0;
  while (i < n) { let x = src[from + i]; a = seti16(a, at + i, x); i += 1; }
  return a;
}
@noinline function rwrite32(own a: i32[], at: i32, src: [i32], from: i32, n: i32): i32[] {
  let i = 0;
  while (i < n) { let x = src[from + i]; a = set32(a, at + i, x); i += 1; }
  return a;
}
@noinline function rwritef32(own a: f32[], src: f32[], n: i32): f32[] {
  let i = 0;
  while (i < n) { let x = src[i]; a = setf32(a, i, x); i += 1; }
  return a;
}
@noinline function rwritec(own a: char[], src: [char], n: i32): char[] {
  let i = 0;
  while (i < n) { let x = src[i]; a = setc(a, i + 1, x); i += 1; }
  return a;
}
@noinline function rwrite64(own a: i64[], at: i32, src: i64[], from: i32, n: i32): i64[] {
  let i = 0;
  while (i < n) { let x = src[from + i]; a = set64(a, at + i, x); i += 1; }
  return a;
}
@noinline function rwritef64(own a: f64[], src: [f64], lo: i32, hi: i32): f64[] {
  let i = lo;
  while (i < hi) { let x = src[i + 2]; a = setf64(a, i, x); i += 1; }
  return a;
}
@noinline function seq16(n: i32, k: i32): u16[] {
  let a: u16[] = [];
  for i in 0..n { a = a.append((i * 653 + k) as u16); }
  return a;
}
@noinline function seqi16(n: i32, k: i32): i16[] {
  let a: i16[] = [];
  for i in 0..n { a = a.append((i * 601 - 30000 + k) as i16); }
  return a;
}
@noinline function seq32(n: i32, k: i32): i32[] {
  let a: i32[] = [];
  for i in 0..n { a = a.append(i * 1000003 - k); }
  return a;
}
@noinline function seqf32(n: i32, k: i32): f32[] {
  let a: f32[] = [];
  for i in 0..n { a = a.append((i * 3 + k) as f32 * 0.25f32); }
  return a;
}
@noinline function seqc(n: i32, k: i32): char[] {
  let a: char[] = [];
  for i in 0..n { a = a.append(if ((i + k) % 2 == 0) { 'a' } else { 'z' }); }
  return a;
}
@noinline function seq64(n: i32, k: i32): i64[] {
  let a: i64[] = [];
  for i in 0..n { a = a.append(i as i64 * 4294967311i64 - k as i64); }
  return a;
}
@noinline function seqf64(n: i32, k: i32): f64[] {
  let a: f64[] = [];
  for i in 0..n { a = a.append(i as f64 * 0.5 - k as f64); }
  return a;
}
@noinline function same16(a: u16[], b: u16[]): boolean {
  if (a.len() != b.len()) { return false; }
  for i in 0..a.len() { if (a[i] != b[i]) { return false; } }
  return true;
}
@noinline function samei16(a: i16[], b: i16[]): boolean {
  if (a.len() != b.len()) { return false; }
  for i in 0..a.len() { if (a[i] != b[i]) { return false; } }
  return true;
}
@noinline function same32(a: i32[], b: i32[]): boolean {
  if (a.len() != b.len()) { return false; }
  for i in 0..a.len() { if (a[i] != b[i]) { return false; } }
  return true;
}
@noinline function samef32(a: f32[], b: f32[]): boolean {
  if (a.len() != b.len()) { return false; }
  for i in 0..a.len() { if (a[i] != b[i]) { return false; } }
  return true;
}
@noinline function samec(a: char[], b: char[]): boolean {
  if (a.len() != b.len()) { return false; }
  for i in 0..a.len() { if (a[i] != b[i]) { return false; } }
  return true;
}
@noinline function same64(a: i64[], b: i64[]): boolean {
  if (a.len() != b.len()) { return false; }
  for i in 0..a.len() { if (a[i] != b[i]) { return false; } }
  return true;
}
@noinline function samef64(a: f64[], b: f64[]): boolean {
  if (a.len() != b.len()) { return false; }
  for i in 0..a.len() { if (a[i] != b[i]) { return false; } }
  return true;
}
`

const writeLoopMain = `function main(): i32 {
  for at in [0, 1, 7, 40] {
    for from in [0, 3, 33] {
      for n in [0 - 5, 0, 1, 2, 9, 31, 60] {
        if (n <= 100 - at && n <= 100 - from) {
          if (!same16(write16(seq16(100, 3), at, seq16(100, 9), from, n), rwrite16(seq16(100, 3), at, seq16(100, 9), from, n))) { return 1; }
          if (!samei16(writei16(seqi16(100, 3), at, seqi16(100, 9), from, n), rwritei16(seqi16(100, 3), at, seqi16(100, 9), from, n))) { return 2; }
          if (!same32(write32(seq32(100, 3), at, seq32(100, 9), from, n), rwrite32(seq32(100, 3), at, seq32(100, 9), from, n))) { return 3; }
          if (!same64(write64(seq64(100, 3), at, seq64(100, 9), from, n), rwrite64(seq64(100, 3), at, seq64(100, 9), from, n))) { return 4; }
        }
      }
    }
  }
  for n in [0, 1, 5, 64] {
    if (!samef32(writef32(seqf32(64, 1), seqf32(64, 2), n), rwritef32(seqf32(64, 1), seqf32(64, 2), n))) { return 5; }
    if (!samec(writec(seqc(65, 0), seqc(64, 1), n), rwritec(seqc(65, 0), seqc(64, 1), n))) { return 6; }
  }
  if (!samef64(writef64(seqf64(40, 1), seqf64(40, 2), 5, 30), rwritef64(seqf64(40, 1), seqf64(40, 2), 5, 30))) { return 7; }
  if (!samef64(writef64(seqf64(40, 1), seqf64(40, 2), 30, 5), seqf64(40, 1))) { return 8; }
  let u = seq32(30, 1);
  let source = seq32(30, 2);
  let before = __heap_alloc_count();
  u = write32(u, 0, source, 0, 30);
  u = write32(u, 5, source, 20, 10);
  if (__heap_alloc_count() != before || u[4] != source[4] || u[5] != source[20] || u[14] != source[29] || u[15] != source[15]) { return 9; }
  let kept = u;
  let before2 = __heap_alloc_count();
  let changed = write32(u, 0, source, 10, 5);
  if (__heap_alloc_count() - before2 != 1i64 || kept[0] != source[0] || changed[0] != source[10] || changed[5] != source[20]) { return 10; }
  let moved = shifted(seq32(20, 4), 19);
  for i in 0..19 {
    if (moved[i + 1] != seq32(20, 4)[i]) { return 11; }
  }
  if (moved[0] != seq32(20, 4)[0]) { return 12; }
  let none = write32(seq32(4, 1), 2147483647, seq32(4, 2), 0 - 2147483647, 0);
  if (!same32(none, seq32(4, 1))) { return 13; }
  return 0;
}`

func writeKernelCall(target, name string) *regexp.Regexp {
	if target == "wasm32-wasi" {
		return regexp.MustCompile(`(?m)call \$` + name + `\b`)
	}
	return regexp.MustCompile(`(?m)^\s+(?:call|bl|jmp|b) L?__fn_` + name + `(?:\.r)?\s*$`)
}

func TestSelfHostWriteLoops(t *testing.T) {
	cli := buildSelfHostCLI(t)
	program := writeLoopFunctions + writeLoopMain
	src := filepath.Join(t.TempDir(), "write.fern")
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	loops := map[string]string{
		"write16":  "__fern_arr_write_u16",
		"writei16": "__fern_arr_write_u16",
		"write32":  "__fern_arr_write_u32",
		"writef32": "__fern_arr_write_u32",
		"writec":   "__fern_arr_write_u32",
		"write64":  "__fern_arr_write_u64",
		"writef64": "__fern_arr_write_u64",
		"shifted":  "__fern_arr_write_u32",
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, program, target, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("write loops: exit %d, want 0\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
			stderr, code = cli.exitOf(t, program, target, "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("write loops without the sanitizer: exit %d\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
			assembly, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			for fn, kernel := range loops {
				body := asmFunction(string(assembly), "__fn_"+fn+":")
				if target == "wasm32-wasi" {
					body = strings.Join(wasmFuncBodies(string(assembly), "$"+fn+" "), "\n")
				}
				if body == "" {
					t.Fatalf("no function %s in the assembly", fn)
				}
				if !writeKernelCall(target, kernel).MatchString(body) {
					t.Errorf("the loop of %s did not become a call to %s:\n%s", fn, kernel, body)
				}
			}
			if target == "wasm32-wasi" {
				bin := cli.wasmComponent(t, src, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
				out, err := exec.Command(e2eharness.Wasmtime(t), "run", bin).CombinedOutput()
				if err != nil {
					t.Fatalf("encoded WASI write loops: %v\n%s", err, out)
				}
				assertBalancedCensus(t, string(out))
			}
		})
	}
}

// A kernel checks both ranges before it writes, so a loop that leaves the
// source or the array aborts as the loop did.
func TestSelfHostWriteLoopBounds(t *testing.T) {
	cli := buildSelfHostCLI(t)
	calls := map[string]string{
		"read-end":    "write32(seq32(10, 1), 0, seq32(10, 2), 5, 6)",
		"read-start":  "write32(seq32(10, 1), 0, seq32(10, 2), 0 - 1, 2)",
		"write-end":   "write32(seq32(10, 1), 5, seq32(10, 2), 0, 6)",
		"write-start": "write32(seq32(10, 1), 0 - 1, seq32(10, 2), 0, 2)",
		"empty":       "write32(seq32(10, 1), 0, seq32(0, 2), 0, 1)",
		"half":        "write16(seq16(10, 1), 9, seq16(10, 2), 0, 2)",
		"wide":        "write64(seq64(10, 1), 0, seq64(10, 2), 9, 2)",
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		for name, call := range calls {
			t.Run(fmt.Sprintf("%s/%s", target, name), func(t *testing.T) {
				program := writeLoopFunctions + "function main(): i32 { let out = " + call + "; return out.len(); }"
				stderr, code := cli.exitOf(t, program, target)
				if target == "wasm32-wasi" {
					if code == 0 {
						t.Fatalf("out-of-range %s: exit 0, want a trap\n%s", name, stderr)
					}
					return
				}
				if code != 134 || !strings.Contains(stderr, "fern: array index out of range") {
					t.Fatalf("out-of-range %s: exit %d, want array abort 134\n%s", name, code, stderr)
				}
			})
		}
	}
}

// An element that is not 2, 4 or 8 bytes on each target, or that has a
// reference count, has no write kernel. The append lets the pass see the
// function.
const writeLoopOtherElements = `@noinline function writez(own a: usize[], src: usize[], n: i32): usize[] {
  for i in 0..n { a = a.with(i, src[i]); }
  return a.append(7 as usize);
}
@noinline function writes(own a: string[], src: string[], n: i32): string[] {
  let i = 0;
  while (i < n) { a = a.with(i, src[i]); i += 1; }
  return a.append("tail");
}
@noinline function writeb(own a: boolean[], src: boolean[], n: i32): boolean[] {
  for i in 0..n { a = a.with(i, src[i]); }
  return a.append(true);
}
@noinline function seqz(n: i32, k: i32): usize[] {
  let out: usize[] = [];
  for i in 0..n { out = out.append((i + k) as usize); }
  return out;
}
@noinline function names(n: i32, prefix: string): string[] {
  let out: string[] = [];
  for i in 0..n { out = out.append(prefix + i.to_string()); }
  return out;
}
@noinline function flags(n: i32, from: i32): boolean[] {
  let out: boolean[] = [];
  for i in 0..n { out = out.append(i >= from); }
  return out;
}
function main(): i32 {
  let z = writez(seqz(6, 1), seqz(6, 100), 3);
  if (z.len() != 7 || z[0] != 100 as usize || z[2] != 102 as usize || z[3] != 4 as usize) { return 1; }
  let s = writes(names(5, "old-"), names(5, "new-"), 2);
  if (s.len() != 6 || s[0] != "new-0" || s[1] != "new-1" || s[2] != "old-2") { return 2; }
  let b = writeb(flags(6, 6), flags(6, 0), 2);
  if (b.len() != 7 || !b[0] || !b[1] || b[2]) { return 3; }
  return 0;
}`

func TestSelfHostWriteLoopKeepsOtherElements(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "other.fern")
	if err := os.WriteFile(src, []byte(writeLoopOtherElements), 0o644); err != nil {
		t.Fatal(err)
	}
	kernel := regexp.MustCompile(`(?m)(?:call|bl|jmp|b) \$?L?(?:__fn_)?__fern_arr_write`)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, writeLoopOtherElements, target, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("write loops over other elements: exit %d, want 0\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
			assembly, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			if call := kernel.Find(assembly); call != nil {
				t.Errorf("a loop became a kernel call: %s", call)
			}
		})
	}
}
