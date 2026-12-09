package e2ecompiler

import "testing"

var swapCases = []struct{ name, body string }{
	{"unique-strings", `  let xs: string[] = names(6);
  xs = xs.swap(1, 4);
  let r: i32 = xs.len() * 10 + xs[1].len();
  if (xs[1] != "d4" || xs[4] != "d1" || xs[0] != "d0") { return 98; }`},
	{"same-index", `  let xs: string[] = names(3);
  xs = xs.swap(2, 2);
  let r: i32 = xs.len();
  if (xs[2] != "d2") { return 98; }`},
	{"shared-receiver", `  let xs: string[] = names(5);
  let ys: string[] = xs.swap(0, 4);
  let r: i32 = xs.len() * 10 + ys.len();
  if (xs[0] != "d0" || xs[4] != "d4" || ys[0] != "d4" || ys[4] != "d0") { return 98; }`},
	{"borrowed-param", `  let ps: P[] = people(4);
  let qs: P[] = ends_exchanged(ps);
  let r: i32 = ps[0].n * 10 + qs[0].n;
  if (qs[3].name != "d0" || ps[3].name != "d3") { return 98; }`},
	{"records", `  let ps: P[] = people(5);
  ps = ps.swap(0, 3).swap(3, 4);
  let r: i32 = ps[0].n * 100 + ps[3].n * 10 + ps[4].n;
  if (ps[0].name != "d3" || ps[4].name != "d0") { return 98; }`},
	{"field-update", `  let h: Holder = Holder { ps: people(4), tag: "h" };
  h = Holder { ...h, ps: h.ps.swap(1, 2) };
  let r: i32 = h.ps[1].n * 10 + h.ps[2].n + h.tag.len();`},
	{"scalars", `  let xs: i32[] = [1, 2, 3, 4];
  xs = xs.swap(0, 3);
  let bs: u8[] = [5, 6, 7];
  bs = bs.swap(2, 0);
  let r: i32 = xs[0] * 10 + xs[3] + (bs[0] as i32);`},
	{"nested-arrays", `  let rows: string[][] = [names(2), names(3), names(4)];
  rows = rows.swap(0, 2);
  let r: i32 = rows[0].len() * 10 + rows[2].len();`},
	{"index-expressions", `  let xs: string[] = names(7);
  xs = xs.swap(xs.len() - 1, xs[0].len() - 2);
  let r: i32 = xs.len();
  if (xs[0] != "d6" || xs[6] != "d0") { return 98; }`},
	{"reverse-in-place", `  let xs: string[] = names(3000);
  let before: i64 = __heap_alloc_count();
  xs = reversed(xs);
  if (__heap_alloc_count() - before != 0i64) { return 97; }
  let r: i32 = xs[0].len() * 10 + xs[2999].len();
  if (xs[0] != "d2999" || xs[1499] != "d1500" || xs[2999] != "d0") { return 98; }`},
	{"reverse-records-in-place", `  let ps: P[] = people(3000);
  let before: i64 = __heap_alloc_count();
  ps = reversed(ps);
  if (__heap_alloc_count() - before != 0i64) { return 97; }
  let r: i32 = ps[0].n % 100 + ps[2999].name.len();`},
	{"loop-on-a-local", `  let xs: string[] = names(2000);
  let before: i64 = __heap_alloc_count();
  let i: i32 = 0;
  while (i + 1 < xs.len()) {
    xs = xs.swap(i, i + 1);
    i = i + 1;
  }
  if (__heap_alloc_count() - before != 0i64) { return 97; }
  let r: i32 = xs[1999].len() * 10 + xs[0].len();
  if (xs[1999] != "d0" || xs[0] != "d1") { return 98; }`},
}

const swapHelpers = `import "core/int";
function ends_exchanged(xs: P[]): P[] {
  return xs.swap(0, xs.len() - 1);
}
@noinline function reversed[T](own a: T[]): T[] {
  let i: i32 = 0;
  let j: i32 = a.len() - 1;
  while (i < j) {
    a = a.swap(i, j);
    i = i + 1;
    j = j - 1;
  }
  return a;
}
`

// TestSelfHostArraySwapBuiltin runs each case on every target against the
// interpreter, and requires a balanced census where the target reports one.
func TestSelfHostArraySwapBuiltin(t *testing.T) {
	interpBin := buildLangBinForInterp(t)
	cli := buildSelfHostCLI(t)
	for _, tc := range swapCases {
		src := swapHelpers + truncateSrc(tc.body)
		want := interpExit(t, interpBin, src)
		for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
			t.Run(tc.name+"/"+target, func(t *testing.T) {
				stderr, code := cli.exitOf(t, src, target, "FERN_STRICT_IR=1", "FERN_LEAKCHECK=1")
				if code != want {
					t.Fatalf("exited %d, want %d (interp oracle; 99 = rc underflow)\n%s", code, want, stderr)
				}
				if target == "wasm32-wasi" {
					return
				}
				summary := leakSummaryLine(stderr)
				var allocs, frees, live int64
				if _, err := fmtSscan(summary, &allocs, &frees, &live); err != nil {
					t.Fatalf("parse %q: %v", summary, err)
				}
				if allocs == 0 || allocs != frees || live != 0 {
					t.Errorf("unbalanced census: %s", summary)
				}
			})
		}
	}
}
