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

// The fill, move and slide loops of sembytecopy (#15974). Each `ref`
// function does the same writes through a call, which keeps its loop element
// by element.
const fillMoveLoopFunctions = `@noinline function fill8(own a: u8[], at: i32, n: i32, v: u8): u8[] {
  for i in at..at + n { a = a.with(i, v); }
  return a;
}
@noinline function zero32(own a: i32[], n: i32): i32[] {
  for i in 0..n { a = a.with(i, 0); }
  return a;
}
@noinline function fill32(own a: i32[], at: i32, n: i32, v: i32): i32[] {
  let i = 0;
  while (i < n) { a = a.with(at + i, v); i = i + 1; }
  return a;
}
@noinline function fill64(own a: i64[], at: i32, n: i32): i64[] {
  for i in at..at + n { a = a.with(i, 7i64); }
  return a;
}
@noinline function fillc(own a: char[], n: i32): char[] {
  for i in 0..n { a = a.with(i, 'x'); }
  return a;
}
@noinline function slide8(own w: u8[], n: i32): u8[] {
  let i = 0;
  while (i < n) { w = w.with(i, w[i + 7]); i += 1; }
  return w;
}
@noinline function ahead8(own w: u8[], n: i32): u8[] {
  let i = 0;
  while (i < n) { w = w.with(i + 7, w[i]); i += 1; }
  return w;
}
@noinline function shift8(own w: u8[], n: i32): u8[] {
  for i in 0..n { w = w.with(i + 2, w[i + 9]); }
  return w;
}
@noinline function move8(own w: u8[], at: i32, from: i32, n: i32): u8[] {
  let i = 0;
  while (i < n) { w = w.with(at + i, w[from + i]); i += 1; }
  return w;
}
@noinline function moveb(own w: boolean[], at: i32, from: i32, n: i32): boolean[] {
  let i = 0;
  while (i < n) { w = w.with(at + i, w[from + i]); i += 1; }
  return w;
}
@noinline function setb(own a: boolean[], i: i32, v: boolean): boolean[] { return a.with(i, v); }
@noinline function rmoveb(own w: boolean[], at: i32, from: i32, n: i32): boolean[] {
  let i = 0;
  while (i < n) { let x = w[from + i]; w = setb(w, at + i, x); i += 1; }
  return w;
}
@noinline function seqb(n: i32): boolean[] {
  let a: boolean[] = [];
  for i in 0..n { a = a.append((i * 7 + 3) % 5 < 2); }
  return a;
}
@noinline function sameb(a: boolean[], b: boolean[]): boolean {
  if (a.len() != b.len()) { return false; }
  for i in 0..a.len() { if (a[i] != b[i]) { return false; } }
  return true;
}
@noinline function move32(own w: i32[], at: i32, from: i32, n: i32): i32[] {
  let i = 0;
  while (i < n) { w = w.with(at + i, w[from + i]); i += 1; }
  return w;
}
@noinline function move64(own w: f64[], at: i32, from: i32, n: i32): f64[] {
  for i in 0..n { w = w.with(at + i, w[from + i]); }
  return w;
}
@noinline function both(own a: i32[], own c: char[], n: i32): (i32[], char[]) {
  for i in 0..n { a = a.with(i, 4); }
  for i in 0..n { c = c.with(i, 'y'); }
  return (a, c);
}
@noinline function fill16(own a: u16[], at: i32, n: i32, v: u16): u16[] {
  for i in at..at + n { a = a.with(i, v); }
  return a;
}
@noinline function filli16(own a: i16[], at: i32, n: i32, v: i16): i16[] {
  let i = 0;
  while (i < n) { a = a.with(at + i, v); i = i + 1; }
  return a;
}
@noinline function slide16(own a: u16[], k: i32): u16[] {
  for i in 0..a.len() {
    let m = a[i];
    a = a.with(i, if (m as i32 >= k) { (m as i32 - k) as u16 } else { 0 });
  }
  return a;
}
@noinline function top16(own a: u16[], from: i32): u16[] {
  for i in from..a.len() {
    let m = a[i];
    a = a.with(i, if (m >= 32768) { (m - 32768) as u16 } else { 0 });
  }
  return a;
}
@noinline function move16(own w: u16[], at: i32, from: i32, n: i32): u16[] {
  let i = 0;
  while (i < n) { w = w.with(at + i, w[from + i]); i += 1; }
  return w;
}
@noinline function movei16(own w: i16[], at: i32, from: i32, n: i32): i16[] {
  for i in 0..n { w = w.with(at + i, w[from + i]); }
  return w;
}
@noinline function set8(own a: u8[], i: i32, v: u8): u8[] { return a.with(i, v); }
@noinline function set16(own a: u16[], i: i32, v: u16): u16[] { return a.with(i, v); }
@noinline function seti16(own a: i16[], i: i32, v: i16): i16[] { return a.with(i, v); }
@noinline function set32(own a: i32[], i: i32, v: i32): i32[] { return a.with(i, v); }
@noinline function setf(own a: f64[], i: i32, v: f64): f64[] { return a.with(i, v); }
@noinline function rmove8(own w: u8[], at: i32, from: i32, n: i32): u8[] {
  let i = 0;
  while (i < n) { let x = w[from + i]; w = set8(w, at + i, x); i += 1; }
  return w;
}
@noinline function rmove32(own w: i32[], at: i32, from: i32, n: i32): i32[] {
  let i = 0;
  while (i < n) { let x = w[from + i]; w = set32(w, at + i, x); i += 1; }
  return w;
}
@noinline function rmovef(own w: f64[], at: i32, from: i32, n: i32): f64[] {
  let i = 0;
  while (i < n) { let x = w[from + i]; w = setf(w, at + i, x); i += 1; }
  return w;
}
@noinline function rmove16(own w: u16[], at: i32, from: i32, n: i32): u16[] {
  let i = 0;
  while (i < n) { let x = w[from + i]; w = set16(w, at + i, x); i += 1; }
  return w;
}
@noinline function rmovei16(own w: i16[], at: i32, from: i32, n: i32): i16[] {
  let i = 0;
  while (i < n) { let x = w[from + i]; w = seti16(w, at + i, x); i += 1; }
  return w;
}
@noinline function rslide16(own a: u16[], from: i32, k: i32): u16[] {
  for i in from..a.len() {
    let m = a[i] as i32;
    a = set16(a, i, if (m >= k) { (m - k) as u16 } else { 0 });
  }
  return a;
}
@noinline function rfill16(own a: u16[], at: i32, n: i32, v: u16): u16[] {
  for i in at..at + n { a = set16(a, i, v); }
  return a;
}
@noinline function rfilli16(own a: i16[], at: i32, n: i32, v: i16): i16[] {
  for i in at..at + n { a = seti16(a, i, v); }
  return a;
}
@noinline function rfill32(own a: i32[], at: i32, n: i32, v: i32): i32[] {
  for i in at..at + n { a = set32(a, i, v); }
  return a;
}
@noinline function fill64v(own a: i64[], at: i32, n: i32, v: i64): i64[] {
  for i in at..at + n { a = a.with(i, v); }
  return a;
}
@noinline function set64(own a: i64[], i: i32, v: i64): i64[] { return a.with(i, v); }
@noinline function rfill64(own a: i64[], at: i32, n: i32, v: i64): i64[] {
  for i in at..at + n { a = set64(a, i, v); }
  return a;
}
@noinline function seq64(n: i32): i64[] {
  let a: i64[] = [];
  for i in 0..n { a = a.append(i as i64 * 1000000007i64 - 5i64); }
  return a;
}
@noinline function same64(a: i64[], b: i64[]): boolean {
  if (a.len() != b.len()) { return false; }
  for i in 0..a.len() { if (a[i] != b[i]) { return false; } }
  return true;
}
@noinline function seq16(n: i32): u16[] {
  let a: u16[] = [];
  for i in 0..n { a = a.append((i * 653 + 3) as u16); }
  return a;
}
@noinline function seqi16(n: i32): i16[] {
  let a: i16[] = [];
  for i in 0..n { a = a.append((i * 601 - 30000) as i16); }
  return a;
}
@noinline function seq8(n: i32): u8[] {
  let a: u8[] = [];
  for i in 0..n { a = a.append((i * 7 + 3) as u8); }
  return a;
}
@noinline function seq32(n: i32): i32[] {
  let a: i32[] = [];
  for i in 0..n { a = a.append(i * 1000003 - 77); }
  return a;
}
@noinline function seqf(n: i32): f64[] {
  let a: f64[] = [];
  for i in 0..n { a = a.append(i as f64 * 0.5 - 3.0); }
  return a;
}
@noinline function chars(n: i32): char[] {
  let a: char[] = [];
  for i in 0..n { a = a.append('a'); }
  return a;
}
@noinline function same8(a: u8[], b: u8[]): boolean {
  if (a.len() != b.len()) { return false; }
  for i in 0..a.len() { if (a[i] != b[i]) { return false; } }
  return true;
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
@noinline function samef(a: f64[], b: f64[]): boolean {
  if (a.len() != b.len()) { return false; }
  for i in 0..a.len() { if (a[i] != b[i]) { return false; } }
  return true;
}
`

const fillMoveLoopMain = `function main(): i32 {
  let dists: i32[] = [0 - 33, 0 - 32, 0 - 9, 0 - 8, 0 - 3, 0 - 1, 0, 1, 2, 3, 7, 8, 31, 32, 33];
  for d in dists {
    for n in [0, 1, 5, 40, 60] {
      let from = 34;
      let at = from + d;
      if (n <= 100 - from && n <= 100 - at) {
        if (!same8(move8(seq8(100), at, from, n), rmove8(seq8(100), at, from, n))) { return 1; }
        if (!same32(move32(seq32(100), at, from, n), rmove32(seq32(100), at, from, n))) { return 2; }
        if (!samef(move64(seqf(100), at, from, n), rmovef(seqf(100), at, from, n))) { return 3; }
        if (!same16(move16(seq16(100), at, from, n), rmove16(seq16(100), at, from, n))) { return 12; }
        if (!samei16(movei16(seqi16(100), at, from, n), rmovei16(seqi16(100), at, from, n))) { return 13; }
        if (!sameb(moveb(seqb(100), at, from, n), rmoveb(seqb(100), at, from, n))) { return 24; }
      }
    }
  }
  let s = slide8(seq8(64), 50);
  if (!same8(s, rmove8(seq8(64), 0, 7, 50))) { return 4; }
  if (!same8(ahead8(seq8(64), 50), rmove8(seq8(64), 7, 0, 50))) { return 20; }
  if (!same8(shift8(seq8(64), 50), rmove8(seq8(64), 2, 9, 50))) { return 21; }
  let f = fill8(seq8(50), 3, 9, 200u8);
  if (f.len() != 50 || f[2] != seq8(50)[2] || f[3] != 200u8 || f[11] != 200u8 || f[12] != seq8(50)[12]) { return 5; }
  let z = zero32(seq32(40), 40);
  let v = fill32(seq32(40), 5, 30, 0 - 7);
  let w = fill64(__alloc_i64(9), 2, 6);
  let c = fillc(chars(6), 4);
  if (z[0] != 0 || z[39] != 0 || v[4] != seq32(40)[4] || v[5] != 0 - 7 || v[34] != 0 - 7 || v[35] != seq32(40)[35]) { return 6; }
  if (w[1] != 0i64 || w[2] != 7i64 || w[7] != 7i64 || w[8] != 0i64 || c[3] != 'x' || c[4] != 'a') { return 7; }
  let (ba, bc) = both(seq32(8), chars(8), 8);
  if (ba[7] != 4 || bc[7] != 'y') { return 8; }
  let u = seq8(30);
  let before = __heap_alloc_count();
  u = fill8(u, 0, 30, 1u8);
  u = move8(u, 1, 0, 20);
  if (__heap_alloc_count() != before || u[29] != 1u8) { return 9; }
  let kept = u;
  let before2 = __heap_alloc_count();
  let changed = move8(fill8(u, 10, 5, 9u8), 0, 10, 5);
  if (__heap_alloc_count() - before2 != 1i64 || kept[0] != 1u8 || kept[10] != 1u8 || changed[0] != 9u8 || changed[14] != 9u8) { return 10; }
  let none = move8(fill8(seq8(4), 0 - 2147483647, 0 - 1, 3u8), 2147483647, 0 - 2147483647, 0);
  if (!same8(none, seq8(4))) { return 11; }
  for at in [0, 1, 3] {
    for n in [0, 1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 31, 32, 33, 60] {
      if (!same16(fill16(seq16(64), at, n, 40000 as u16), rfill16(seq16(64), at, n, 40000 as u16))) { return 14; }
      if (!same16(fill16(seq16(64), at, n, 0 as u16), rfill16(seq16(64), at, n, 0 as u16))) { return 15; }
      if (!samei16(filli16(seqi16(64), at, n, (0 - 7) as i16), rfilli16(seqi16(64), at, n, (0 - 7) as i16))) { return 16; }
      for v32 in [0, 0 - 1, 16843009, 0 - 7, 65535, 16777216] {
        if (!same32(fill32(seq32(64), at, n, v32), rfill32(seq32(64), at, n, v32))) { return 22; }
      }
      for v64 in [0i64, 0i64 - 1i64, 72340172838076673i64, 7i64, 4294967295i64, 0i64 - 4294967296i64] {
        if (!same64(fill64v(seq64(64), at, n, v64), rfill64(seq64(64), at, n, v64))) { return 23; }
      }
    }
  }
  let ks: i32[] = [0 - 70000, 0 - 5, 0, 1, 3, 255, 4096, 32767, 32768, 32769, 65535, 65536, 70000];
  for k in ks {
    for n in [0, 1, 3, 4, 5, 9, 33, 100] {
      if (!same16(slide16(seq16(n), k), rslide16(seq16(n), 0, k))) { return 17; }
    }
  }
  for from in [0, 1, 3, 4, 30] {
    if (!same16(top16(seq16(100), from), rslide16(seq16(100), from, 32768))) { return 18; }
  }
  let shared = seq16(12);
  let held = shared;
  let slid = top16(shared, 0);
  if (!same16(held, seq16(12)) || !same16(slid, rslide16(seq16(12), 0, 32768))) { return 19; }
  let both = seq8(32);
  let first = both;
  let moved = move8(both, 0, 10, 5);
  if (!same8(first, seq8(32)) || moved[0] != first[10] || moved[4] != first[14] || moved[5] != first[5]) { return 20; }
  return 0;
}`

func TestSelfHostFillMoveLoops(t *testing.T) {
	cli := buildSelfHostCLI(t)
	program := fillMoveLoopFunctions + fillMoveLoopMain
	src := filepath.Join(t.TempDir(), "fill.fern")
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	kernels := []string{"__fern_arr_fill_u8", "__fern_arr_fill_u16", "__fern_arr_fill_u32", "__fern_arr_fill_u64", "__fern_arr_move_u8", "__fern_arr_move_u16", "__fern_arr_move_u32", "__fern_arr_move_u64", "__fern_arr_slide_u16"}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, program, target, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("fill and move loops: exit %d, want 0\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
			stderr, code = cli.exitOf(t, program, target, "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("fill and move loops without the sanitizer: exit %d\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
			assembly, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range kernels {
				call := regexp.MustCompile(`(?m)^\s+(?:call|bl|jmp|b) L?__fn_` + name + `(?:\.r)?\s*$`)
				if target == "wasm32-wasi" {
					call = regexp.MustCompile(`(?m)call \$` + name + `\b`)
				}
				if !call.MatchString(string(assembly)) {
					t.Errorf("no loop became a call to %s", name)
				}
			}
			// The checks of the first three loops are grouped into one probe,
			// which the move kernel replaces. A boolean element has one byte.
			for _, fn := range []string{"slide8", "ahead8", "shift8", "moveb"} {
				body := asmFunction(string(assembly), "__fn_"+fn+":")
				call := regexp.MustCompile(`(?m)^\s+(?:call|bl|jmp|b) L?__fn___fern_arr_move_u8(?:\.r)?\s*$`)
				if target == "wasm32-wasi" {
					bodies := wasmFuncBodies(string(assembly), "$"+fn+" ")
					body = strings.Join(bodies, "\n")
					call = regexp.MustCompile(`(?m)call \$__fern_arr_move_u8\b`)
				}
				if body == "" {
					t.Fatalf("no function %s in the assembly", fn)
				}
				if !call.MatchString(body) {
					t.Errorf("the loop of %s did not become a call to __fern_arr_move_u8:\n%s", fn, body)
				}
			}
			if target == "wasm32-wasi" {
				bin := cli.wasmComponent(t, src, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
				out, err := exec.Command(e2eharness.Wasmtime(t), "run", bin).CombinedOutput()
				if err != nil {
					t.Fatalf("encoded WASI fill and move: %v\n%s", err, out)
				}
				assertBalancedCensus(t, string(out))
			}
		})
	}
}

// A kernel checks its whole range before it writes, so a loop that leaves the
// array aborts as the loop did.
func TestSelfHostFillMoveLoopBounds(t *testing.T) {
	cli := buildSelfHostCLI(t)
	calls := map[string]string{
		"fill-end":    "fill8(seq8(10), 5, 6, 1u8)",
		"fill-start":  "fill8(seq8(10), 0 - 1, 2, 1u8)",
		"move-read":   "move8(seq8(10), 0, 5, 6)",
		"move-write":  "move8(seq8(10), 5, 0, 6)",
		"fill-wide":   "fill32(seq32(10), 9, 2, 3)",
		"move-wide":   "move32(seq32(10), 0, 9, 2)",
		"fill-half":   "fill16(seq16(10), 9, 2, 1 as u16)",
		"move-half":   "movei16(seqi16(10), 0, 9, 2)",
		"slide-read":  "slide8(seq8(10), 4)",
		"ahead-write": "ahead8(seq8(10), 4)",
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		for name, call := range calls {
			t.Run(fmt.Sprintf("%s/%s", target, name), func(t *testing.T) {
				program := fillMoveLoopFunctions + "function main(): i32 { let out = " + call + "; return out.len(); }"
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

// An element that is not 1, 2, 4 or 8 bytes on each target, or that has a
// reference count, has no kernel. The append lets the pass see the function.
const fillMoveOtherElements = `@noinline function fillz(own a: usize[], n: i32, v: usize): usize[] {
  for i in 0..n { a = a.with(i, v); }
  a = a.append(v);
  return a;
}
@noinline function moves(own w: string[], at: i32, from: i32, n: i32): string[] {
  let i = 0;
  while (i < n) { w = w.with(at + i, w[from + i]); i += 1; }
  w = w.append("tail");
  return w;
}
@noinline function seqz(n: i32): usize[] {
  let out: usize[] = [];
  for i in 0..n { out = out.append((i + 1) as usize); }
  return out;
}
@noinline function names(n: i32): string[] {
  let out: string[] = [];
  for i in 0..n { out = out.append("name-" + i.to_string()); }
  return out;
}
function main(): i32 {
  let b = fillz(seqz(8), 3, 9 as usize);
  if (b.len() != 9 || b[0] != 9 as usize || b[2] != 9 as usize || b[3] != 4 as usize || b[7] != 8 as usize) { return 1; }
  let s = moves(names(6), 0, 3, 3);
  if (s.len() != 7 || s[0] != "name-3" || s[2] != "name-5" || s[3] != "name-3" || s[5] != "name-5") { return 2; }
  return 0;
}`

func TestSelfHostFillMoveKeepsOtherElements(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "other.fern")
	if err := os.WriteFile(src, []byte(fillMoveOtherElements), 0o644); err != nil {
		t.Fatal(err)
	}
	kernel := regexp.MustCompile(`(?m)(?:call|bl|jmp|b) \$?L?(?:__fn_)?__fern_arr_(?:fill|move)`)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, fillMoveOtherElements, target, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("loops over other elements: exit %d, want 0\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
			assembly, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			if call := kernel.Find(assembly); call != nil {
				t.Errorf("a loop became a kernel call: %s", call)
			}
			if target == "wasm32-wasi" {
				bin := cli.wasmComponent(t, src)
				if out, err := exec.Command(e2eharness.Wasmtime(t), "run", bin).CombinedOutput(); err != nil {
					t.Fatalf("encoded WASI loops over other elements: %v\n%s", err, out)
				}
			}
		})
	}
}

// zeros fills each element of a new array with zero. The other functions
// have a fill that must stay: past writes one element more than the array
// has, ones writes a value that is not zero, tail starts at element 1, and
// again fills an array that it did not make.
const zeroFillOfNewArray = `@noinline function zeros(n: i32): i32[] {
  let a = __alloc_i32(n);
  for i in 0..n { a = a.with(i, 0); }
  return a;
}
@noinline function past(n: i32): i32[] {
  let a = __alloc_i32(n);
  for i in 0..n + 1 { a = a.with(i, 0); }
  return a;
}
@noinline function ones(n: i32): i32[] {
  let a = __alloc_i32(n);
  for i in 0..n { a = a.with(i, 1); }
  return a;
}
@noinline function tail(n: i32): i32[] {
  let a = __alloc_i32(n);
  for i in 1..n { a = a.with(i, 0); }
  return a;
}
@noinline function again(own a: i32[], n: i32): i32[] {
  for i in 0..n { a = a.with(i, 0); }
  return a;
}
@noinline function sum(a: i32[]): i32 {
  let s = 0;
  for v in a { s += v; }
  return s;
}
`

const zeroFillOfNewArrayMain = `function main(): i32 {
  let z = zeros(300);
  if (z.len() != 300 || sum(z) != 0) { return 1; }
  if (zeros(0).len() != 0) { return 2; }
  let o = ones(6);
  if (sum(o) != 6) { return 3; }
  let cleared = again(o, 6);
  if (cleared.len() != 6 || sum(cleared) != 0) { return 4; }
  if (sum(again(ones(6), 4)) != 2) { return 5; }
  if (sum(tail(5)) != 0) { return 6; }
  return 0;
}`

// A typed allocation makes each element zero, so a loop that then writes zero
// to each element of the new array does nothing, and the compiler removes it.
// The allocation and the loop must take the same count, or the loop can leave
// the array and must abort.
func TestSelfHostZeroFillOfNewArrayIsRemoved(t *testing.T) {
	cli := buildSelfHostCLI(t)
	program := zeroFillOfNewArray + zeroFillOfNewArrayMain
	src := filepath.Join(t.TempDir(), "zeros.fern")
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		const fill = "__fern_arr_fill_u32"
		if body := tailCallBody(t, string(asm), "zeros"); strings.Contains(body, fill) {
			t.Errorf("%s: zeros fills the array that its allocation zeroed:\n%s", target, body)
		}
		for _, name := range []string{"ones", "again"} {
			if body := tailCallBody(t, string(asm), name); !strings.Contains(body, fill) {
				t.Errorf("%s: %s has no call of %s, so the test does not see the fill that zeros must not have:\n%s", target, name, fill, body)
			}
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, program, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1"); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
		stderr, code := cli.exitOf(t, zeroFillOfNewArray+"function main(): i32 { return past(3).len(); }", target)
		if target == "wasm32-wasi" {
			if code == 0 {
				t.Errorf("%s: a loop one past the new array exits 0, want a trap\n%s", target, stderr)
			}
			continue
		}
		if code != 134 || !strings.Contains(stderr, "fern: array index out of range") {
			t.Errorf("%s: a loop one past the new array exits %d, want array abort 134\n%s", target, code, stderr)
		}
	}
}

// sevens fills each element of a new array with a value that is not zero. The
// other functions must keep an allocation that makes each element zero: sized
// reads the array before the loop, and tail and half leave elements that the
// loop does not write. past writes one element more than the array has, so it
// must abort.
const fillOfNewArray = `@noinline function sevens(n: i32): i32[] {
  let a = __alloc_i32(n);
  for i in 0..n { a = a.with(i, 7); }
  return a;
}
@noinline function sized(n: i32): i32[] {
  let a = __alloc_i32(n);
  let k = a.len();
  for i in 0..n { a = a.with(i, k); }
  return a;
}
@noinline function tail(n: i32): i32[] {
  let a = __alloc_i32(n);
  for i in 1..n { a = a.with(i, 7); }
  return a;
}
@noinline function half(n: i32): i32[] {
  let a = __alloc_i32(n);
  for i in 0..n / 2 { a = a.with(i, 7); }
  return a;
}
@noinline function past(n: i32): i32[] {
  let a = __alloc_i32(n);
  for i in 0..n + 1 { a = a.with(i, 7); }
  return a;
}
@noinline function sum(a: i32[]): i32 {
  let s = 0;
  for v in a { s += v; }
  return s;
}
`

const fillOfNewArrayMain = `function main(): i32 {
  let s = sevens(300);
  if (s.len() != 300 || sum(s) != 2100) { return 1; }
  if (sevens(0).len() != 0) { return 2; }
  if (sum(sized(5)) != 25) { return 3; }
  let t = tail(5);
  if (t[0] != 0 || sum(t) != 28) { return 4; }
  let h = half(7);
  if (h[6] != 0 || sum(h) != 21) { return 5; }
  return 0;
}`

// A loop that writes each element of a new array sets every element that the
// allocation set to zero, so the allocation does not set them.
func TestSelfHostFillOfNewArraySkipsZeroing(t *testing.T) {
	cli := buildSelfHostCLI(t)
	program := fillOfNewArray + fillOfNewArrayMain
	src := filepath.Join(t.TempDir(), "fills.fern")
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	const zeroed, uninit = "__fern_alloc_u32\n", "__fern_alloc_u32_uninit\n"
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		if body := tailCallBody(t, string(asm), "sevens"); !strings.Contains(body, uninit) || strings.Contains(body, zeroed) {
			t.Errorf("%s: sevens does not allocate with %s:\n%s", target, strings.TrimSpace(uninit), body)
		}
		for _, name := range []string{"sized", "tail", "half"} {
			if body := tailCallBody(t, string(asm), name); !strings.Contains(body, zeroed) || strings.Contains(body, uninit) {
				t.Errorf("%s: %s does not allocate with %s:\n%s", target, name, strings.TrimSpace(zeroed), body)
			}
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, program, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1"); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
		stderr, code := cli.exitOf(t, fillOfNewArray+"function main(): i32 { return past(3).len(); }", target)
		if target == "wasm32-wasi" {
			if code == 0 {
				t.Errorf("%s: a loop one past the new array exits 0, want a trap\n%s", target, stderr)
			}
			continue
		}
		if code != 134 || !strings.Contains(stderr, "fern: array index out of range") {
			t.Errorf("%s: a loop one past the new array exits %d, want array abort 134\n%s", target, code, stderr)
		}
	}
}
