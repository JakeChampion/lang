package e2ecompiler

import (
	"fmt"
	"strings"
	"testing"
)

func TestSelfHostByteCopyNativeRuntime(t *testing.T) {
	cli := buildRuntimeCLI(t)
	for _, reuse := range []bool{true, false} {
		generated := internalRuntimeSource(t, "x86-64-linux", "__fern_bytes_append_range __fern_bytes_write_range __fern_bytes_append_back", 1, reuse)
		success := byteCopyRuntimeSuccess
		if !reuse {
			success = strings.Replace(success, "__heap_alloc_count() - before != 0i64", "__heap_alloc_count() - before != 1i64", 1)
		}
		for _, target := range []string{"x86-64-linux", "arm64-linux"} {
			t.Run(fmt.Sprintf("%s/reuse=%t", target, reuse), func(t *testing.T) {
				program := byteCopyStandalone(generated + byteCopyRuntimeData + success)
				stderr, code := cli.exitOf(t, program, target, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
				if code != 0 {
					t.Fatalf("bulk byte runtime: exit %d, want 0\n%s", code, stderr)
				}
				assertBalancedCensus(t, stderr)
			})
			for name, call := range map[string]string{
				"source-bound": "__fern_bytes_append_range(a, src, 2, 2)",
				"target-bound": "__fern_bytes_write_range(a, 2, __raw_arr_ptr(src), 0, 2)",
				"back-bound":   "__fern_bytes_append_back(a, 4, 2)",
				"back-zero":    "__fern_bytes_append_back(a, 0, 2)",
			} {
				t.Run(fmt.Sprintf("%s/reuse=%t/%s", target, reuse, name), func(t *testing.T) {
					program := byteCopyStandalone(generated + byteCopyRuntimeData + "function main(): i32 { let a = packed_bytes(3); let src = bytes(3); let out = " + call + "; return out.len(); }")
					stderr, code := cli.exitOf(t, program, target)
					if code != 134 || !strings.Contains(stderr, "fern: array index out of range") {
						t.Fatalf("bulk byte bounds: exit %d, want array abort 134\n%s", code, stderr)
					}
				})
			}
		}
	}
}

func byteCopyStandalone(source string) string {
	return strings.ReplaceAll(source, "__fern_bytes_", "test_bytes_")
}

const byteCopyRuntimeData = `@noinline function bytes(n: i32): i32[] {
  let p: usize = __raw_arr_box((n + 7) / 8);
  __store_i64(p, n as i64);
  let i: i32 = 0;
  while (i < n) { __raw_store8(p + 8, i, i + 1); i = i + 1; }
  return __raw_array(p);
}
@noinline function packed_bytes(n: i32): i32[] {
  let p: usize = __raw_arr_box(4);
  __store_i64(p, n as i64);
  let i: i32 = 0;
  while (i < n) { __raw_store8(p + 8, i, i + 1); i = i + 1; }
  return __raw_array(p);
}
@noinline function check(a: i32[], want: i32, start: i32, source: i32): boolean {
  if (a.len() != want) { return false; }
  let i: i32 = 0;
  while (i < want) {
    let expected: i32 = i + 1;
    if (i >= start) { expected = i - start + source + 1; }
    if (__raw_load8(__raw_arr_ptr(a) + 8, i) != expected) { return false; }
    i = i + 1;
  }
  return true;
}
`

const byteCopyRuntimeSuccess = `function main(): i32 {
  let a = packed_bytes(3); let src = bytes(40);
  let before = __heap_alloc_count();
  let b = __fern_bytes_append_range(a, src, 1, 2);
  if (__heap_alloc_count() - before != 0i64 || !check(b, 5, 3, 1)) { return 1; }
  let old = b;
  let before2 = __heap_alloc_count();
  b = __fern_bytes_append_range(b, src, 2, 2);
  if (__heap_alloc_count() - before2 != 1i64 || !check(old, 5, 3, 1)) { return 2; }
  let c = packed_bytes(3);
  let before3 = __heap_alloc_count();
  let grown = __fern_bytes_append_range(c, src, 0, 40);
  if (__heap_alloc_count() - before3 != 1i64 || !check(grown, 43, 3, 0)) { return 3; }
  if (capacity(grown) != 8i64) { return 15; }
  let wide = __fern_bytes_append_range(packed_bytes(3), bytes(1000), 0, 1000);
  if (wide.len() != 1003 || capacity(wide) != 126i64) { return 16; }
  if (capacity(__fern_bytes_append_back(packed_bytes(3), 2, 1000)) != 127i64) { return 17; }
  let d = packed_bytes(4); let dsrc = d;
  let before4 = __heap_alloc_count();
  let copied = __fern_bytes_write_range(d, 1, __raw_arr_ptr(dsrc), 0, 3);
  if (__heap_alloc_count() - before4 != 1i64 || !check(copied, 4, 1, 0)) { return 4; }
  let z = __fern_bytes_write_range(b, 0 - 2147483647, __raw_arr_ptr(src), 2147483647, 0);
  if (z.len() != 7) { return 5; }
  let unchanged = __fern_bytes_append_range(z, src, 0 - 2147483647, 0 - 1);
  if (unchanged.len() != 7) { return 6; }
  let rep = __fern_bytes_append_back(packed_bytes(3), 2, 30);
  if (rep.len() != 33) { return 7; }
  let i: i32 = 3;
  while (i < 33) { if (__raw_load8(__raw_arr_ptr(rep) + 8, i) != __raw_load8(__raw_arr_ptr(rep) + 8, i - 2)) { return 8; } i = i + 1; }
  if (__fern_bytes_append_back(rep, 0 - 1, 0).len() != 33) { return 9; }
  let dists: i32[] = [1, 2, 3, 7, 8, 9, 15, 16, 17, 24];
  let counts: i32[] = [1, 6, 7, 8, 9, 15, 16, 17, 40];
  let di: i32 = 0;
  while (di < dists.len()) {
    let ci: i32 = 0;
    while (ci < counts.len()) {
      if (!back_ok(roomy(24, 3), dists[di], counts[ci])) { return 10; }
      if (!back_ok(roomy(24, 20), dists[di], counts[ci])) { return 11; }
      ci = ci + 1;
    }
    di = di + 1;
  }
  if (!back_ok(roomy(24, 5), 8, 8)) { return 12; }
  if (!back_ok(roomy(24, 5), 8, 9)) { return 13; }
  let shared = roomy(24, 20); let kept = shared;
  let before5 = __heap_alloc_count();
  let cloned = __fern_bytes_append_back(shared, 8, 8);
  if (__heap_alloc_count() - before5 != 1i64 || kept.len() != 24 || cloned.len() != 32) { return 14; }
  return 0;
}
@noinline function capacity(a: i32[]): i64 { return __load_i64(__raw_arr_ptr(a) - 16); }
@noinline function roomy(n: i32, words: i32): i32[] {
  let p: usize = __raw_arr_box(words);
  __store_i64(p, n as i64);
  let i: i32 = 0;
  while (i < n) { __raw_store8(p + 8, i, i * 7 + 1); i = i + 1; }
  return __raw_array(p);
}
@noinline function back_ok(own a: i32[], dist: i32, n: i32): boolean {
  let len = a.len();
  let out = __fern_bytes_append_back(a, dist, n);
  if (out.len() != len + n) { return false; }
  let i: i32 = 0;
  while (i < len) { if (__raw_load8(__raw_arr_ptr(out) + 8, i) != i * 7 + 1) { return false; } i = i + 1; }
  while (i < len + n) { if (__raw_load8(__raw_arr_ptr(out) + 8, i) != __raw_load8(__raw_arr_ptr(out) + 8, i - dist)) { return false; } i = i + 1; }
  return true;
}
`
