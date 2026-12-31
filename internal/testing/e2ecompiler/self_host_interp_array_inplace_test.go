package e2ecompiler

import (
	"fmt"
	"runtime"
	"testing"
	"time"
)

// A read at the last use of a local moves the value out of its slot, so a
// write through `with` or `append` is in place only when no other value holds
// the array. `a.with(i, a[i].append(x))` at the last use of a takes the
// element out of a first. Each case keeps a second holder, or checks a value
// that the move or the write must not change.
var interpArrayInPlaceCases = []struct {
	name string
	src  string
}{
	{"alias-keeps-old-value", "function main(): i32 {\n  let a: i32[] = [1, 2, 3];\n  let b: i32[] = a;\n  a = a.with(0, 9);\n  a = a.append(4);\n  if (b[0] != 1 || b.len() != 3) { return 1; }\n  if (a[0] != 9 || a.len() != 4) { return 2; }\n  return 7;\n}\n"},
	{"argument-reads-target", "function main(): i32 {\n  let a: i32[] = [4, 5, 6];\n  a = a.with(0, a[2] + a.len());\n  a = a.append(a[0]);\n  if (a[0] != 9 || a[3] != 9) { return 1; }\n  return 7;\n}\n"},
	{"caller-array-unchanged", "function bump(xs: i32[]): i32[] {\n  xs = xs.with(0, 99);\n  return xs;\n}\nfunction main(): i32 {\n  let a: i32[] = [1, 2];\n  let b: i32[] = bump(a);\n  if (a[0] != 1 || b[0] != 99) { return 1; }\n  return 7;\n}\n"},
	{"struct-field-holder", "struct Box { xs: i32[] }\nfunction main(): i32 {\n  let a: i32[] = [1, 2];\n  let box: Box = Box { xs: a };\n  a = a.with(1, 8);\n  if (box.xs[1] != 2 || a[1] != 8) { return 1; }\n  return 7;\n}\n"},
	{"closure-capture", "function main(): i32 {\n  let a: i32[] = [1, 2];\n  let first = (): i32 => { return a[0]; };\n  let b: i32[] = a;\n  b = b.with(0, 5);\n  if (first() != 1 || b[0] != 5) { return 1; }\n  return 7;\n}\n"},
	{"byte-elements", "function main(): i32 {\n  let a: u8[] = [250, 251];\n  a = a.with(0, 255 as u8);\n  a = a.append(3 as u8);\n  let sum: i32 = 0;\n  for b in a { sum = sum + b as i32; }\n  if (sum != 509) { return 1; }\n  return 7;\n}\n"},
	{"chain-alias", "function main(): i32 {\n  let a: i32[] = [1, 2];\n  let b: i32[] = a;\n  a = a.with(0, 5).append(a[1]).with(1, a[0]);\n  if (b[0] != 1 || b.len() != 2) { return 1; }\n  if (a[0] != 5 || a[1] != 1 || a[2] != 2) { return 2; }\n  return 7;\n}\n"},
	{"own-param-keeps-caller-alias", "function push(own acc: i32[], x: i32): i32[] {\n  return acc.append(x);\n}\nfunction main(): i32 {\n  let a: i32[] = [1, 2, 3];\n  let b: i32[] = a;\n  let c: i32[] = push(a, 4);\n  if (b.len() != 3 || c.len() != 4) { return 1; }\n  return 7;\n}\n"},
	{"own-param-in-loop", "function sum(xs: i32[]): i32 {\n  let t = 0;\n  for x in xs { t += x; }\n  return t;\n}\nfunction thrice(own xs: i32[]): i32 {\n  let n = 0;\n  for i in 0..3 { n += sum(xs); }\n  return n;\n}\nfunction main(): i32 {\n  if (thrice([1, 2, 3]) != 18) { return 1; }\n  return 7;\n}\n"},
	{"spread-reads-field-again", "struct B { xs: i32[], n: i32 }\nfunction add(own b: B, x: i32): B {\n  return B { ...b, xs: b.xs.append(x), n: b.xs.len() + b.n };\n}\nfunction main(): i32 {\n  let b = B { xs: [], n: 0 };\n  for i in 0..5 { b = add(b, i); }\n  if (b.xs.len() != 5 || b.n != 10) { return 1; }\n  return 7;\n}\n"},
	{"spread-assigned-back", "struct B { xs: i32[], n: i32 }\nfunction add(own b: B, x: i32): B {\n  b = B { ...b, xs: b.xs.append(x) };\n  return B { ...b, n: b.n + x };\n}\nfunction main(): i32 {\n  let b = B { xs: [], n: 0 };\n  for i in 0..5 { b = add(b, i); }\n  if (b.xs.len() != 5 || b.n != 10) { return 1; }\n  return 7;\n}\n"},
	{"spread-base-after-call-field", "struct B { xs: i32[], n: i32 }\nfunction base(own log: i32[]): B { return B { xs: log.append(1), n: 0 }; }\nfunction main(): i32 {\n  let log: i32[] = [];\n  let b = B { ...base(log), n: 3 };\n  if (b.xs.len() != 1 || b.n != 3) { return 1; }\n  return 7;\n}\n"},
	{"spread-base-before-call-field", "struct L { n: i32, subs: i32[] }\nfunction facts(l: L): i32[] { return [l.n, l.subs.len()]; }\nfunction make(n: i32): L { return L { n: n, subs: [9] }; }\nfunction main(): i32 {\n  let l = make(3);\n  let f = L { ...l, subs: facts(l) };\n  if (f.n != 3 || f.subs.len() != 2 || f.subs[0] != 3 || f.subs[1] != 1) { return 1; }\n  return 7;\n}\n"},
	{"field-then-whole", "struct B { xs: i32[], n: i32 }\nfunction push(own acc: i32[], x: i32): i32[] {\n  return acc.append(x);\n}\nfunction take(own b: B): i32 {\n  let ys = push(b.xs, 7);\n  return ys.len() * 10 + b.n;\n}\nfunction main(): i32 {\n  if (take(B { xs: [1], n: 4 }) != 24) { return 1; }\n  return 7;\n}\n"},
	{"receiver-read-in-argument", "function grow(own xs: i32[]): i32[] {\n  return xs.append(xs.len());\n}\nfunction main(): i32 {\n  let a = grow([5, 6]);\n  if (a.len() != 3 || a[2] != 2) { return 1; }\n  return 7;\n}\n"},
	{"receiver-read-again-keeps-alias", "function main(): i32 {\n  let a: i32[] = [1, 2, 3];\n  let b: i32[] = a;\n  a = a.append(a[0] + a[1]).append(a.len());\n  a = a.with(a.len() - 1, a[0] + a[3]);\n  a = a.swap(0, a.len() - 1).truncate(a.len() - 1);\n  if (b.len() != 3 || b[0] != 1) { return 1; }\n  if (a.len() != 4 || a[0] != 4 || a[3] != 3) { return 2; }\n  return 7;\n}\n"},
	{"argument-assigns-receiver", "function main(): i32 {\n  let a: i32[] = [1, 2, 3];\n  a = a.append(if (a[0] == 1) { a = [7]; a[0] } else { 0 });\n  if (a.len() != 4 || a[0] != 1 || a[3] != 7) { return 1; }\n  return 7;\n}\n"},
	{"argument-updates-receiver", "function main(): i32 {\n  let a: i32[] = [1, 2, 3];\n  a = a.append(a.append(5).len());\n  if (a.len() != 4 || a[3] != 4) { return 1; }\n  return 7;\n}\n"},
	{"argument-keeps-receiver", "struct Row { xs: i32[] }\nfunction main(): i32 {\n  let rows: Row[] = [Row { xs: [] }];\n  rows = rows.append(Row { xs: rows[0].xs.append(rows.len()) });\n  let nest: i32[][] = [[1]];\n  nest = nest.append(nest[0].append(nest.len()));\n  nest = nest.append(nest[nest.len() - 1]);\n  nest = nest.with(1, nest[1].append(9));\n  if (rows.len() != 2 || rows[0].xs.len() != 0 || rows[1].xs[0] != 1) { return 1; }\n  if (nest[2].len() != 2 || nest[1].len() != 3 || nest[0].len() != 1) { return 2; }\n  return 7;\n}\n"},
	{"closure-called-twice", "function main(): i32 {\n  let base: i32[] = [1];\n  let f = (x: i32): i32[] => {\n    let local: i32[] = base;\n    return local.append(x);\n  };\n  let r1 = f(2);\n  let r2 = f(3);\n  if (base.len() != 1 || r1.len() != 2 || r2[1] != 3) { return 1; }\n  return 7;\n}\n"},
	{"loop-fill", "function main(): i32 {\n  let a: i32[] = [];\n  for i in 0..100 { a = a.append(0); }\n  let keep: i32[] = a;\n  for i in 0..100 { a = a.with(i, i * 2); }\n  if (keep[99] != 0 || a[99] != 198 || a.len() != 100) { return 1; }\n  return 7;\n}\n"},
	{"match-wildcard-arm-then-read", "function make(n: i32): Option[i32[]] {\n  if (n == 0) { return None; }\n  return Some([n, n, n]);\n}\nfunction total(xs: Option[i32[]]): i32 {\n  match (xs) {\n    Some(v) => { return v.len(); },\n    None => { return 5; }\n  }\n}\nfunction probe(n: i32): i32 {\n  let first = make(n);\n  match (first) {\n    None => { return 0; },\n    _ => {}\n  }\n  return total(first);\n}\nfunction main(): i32 {\n  if (probe(2) != 3 || probe(0) != 0) { return 1; }\n  return 7;\n}\n"},
	{"if-let-then-read", "function make(n: i32): Option[i32[]] {\n  if (n == 0) { return None; }\n  return Some([n, n, n]);\n}\nfunction total(xs: Option[i32[]]): i32 {\n  match (xs) {\n    Some(v) => { return v.len(); },\n    None => { return 5; }\n  }\n}\nfunction probe(n: i32): i32 {\n  let first = make(n);\n  if let None = first {\n    return 0;\n  }\n  return total(first);\n}\nfunction main(): i32 {\n  if (probe(2) != 3 || probe(0) != 0) { return 1; }\n  return 7;\n}\n"},
	{"element-append-keeps-alias", "function main(): i32 {\n  let a: i32[][] = [[1], [2]];\n  let b: i32[][] = a;\n  let inner: i32[] = a[0];\n  a = a.with(0, a[0].append(3));\n  if (b[0].len() != 1 || inner.len() != 1) { return 1; }\n  if (a[0].len() != 2 || a[0][1] != 3 || a[1][0] != 2) { return 2; }\n  return 7;\n}\n"},
	{"element-append-other-index", "function main(): i32 {\n  let a: i32[][] = [[1], [2]];\n  a = a.with(0, a[1].append(5));\n  if (a[0].len() != 2 || a[0][0] != 2 || a[0][1] != 5) { return 1; }\n  if (a[1].len() != 1 || a[1][0] != 2) { return 2; }\n  return 7;\n}\n"},
	{"element-append-chain", "function main(): i32 {\n  let a: i32[][] = [[], [1]];\n  let i = 1;\n  a = a.with(i, a[i].append(7).append(a.len()));\n  if (a[1].len() != 3 || a[1][1] != 7 || a[1][2] != 2 || a[0].len() != 0) { return 1; }\n  return 7;\n}\n"},
	{"element-append-into-let", "function grown(xs: i32[][]): i32[][] {\n  let a: i32[][] = xs;\n  let b = a.with(0, a[0].append(4));\n  return b;\n}\nfunction main(): i32 {\n  let xs: i32[][] = [[3]];\n  let ys = grown(xs);\n  if (xs[0].len() != 1 || ys[0].len() != 2 || ys[0][1] != 4) { return 1; }\n  return 7;\n}\n"},
	{"element-struct-method", "struct P { xs: i32[] }\nfunction (p: P) pushed(x: i32): P {\n  return P { xs: p.xs.append(x) };\n}\nfunction main(): i32 {\n  let ps: P[] = [P { xs: [] }, P { xs: [1] }];\n  for k in 0..4 { ps = ps.with(1, ps[1].pushed(k)); }\n  if (ps[1].xs.len() != 5 || ps[1].xs[4] != 3 || ps[0].xs.len() != 0) { return 1; }\n  return 7;\n}\n"},
	{"match-arm-returns-then-read", "function make(n: i32): Option[i32[]] {\n  if (n == 0) { return None; }\n  return Some([n, n, n]);\n}\nfunction total(xs: Option[i32[]]): i32 {\n  match (xs) {\n    Some(v) => { return v.len(); },\n    None => { return 5; }\n  }\n}\nfunction probe(n: i32): i32 {\n  let first = make(n);\n  match (first) {\n    Some(v) => { return v.len(); },\n    None => {}\n  }\n  return total(first);\n}\nfunction main(): i32 {\n  if (probe(2) != 3 || probe(0) != 5) { return 1; }\n  return 7;\n}\n"},
	{"lane-write-keeps-alias", "function main(): i32 {\n  let a: u8[] = __alloc_u8(32);\n  let b: u8[] = a;\n  a = __u8x16_with(a, 8, __u8x16_splat(9u8));\n  if (b[8] != 0u8 || b.len() != 32) { return 1; }\n  if (a[7] != 0u8 || a[8] != 9u8 || a[23] != 9u8 || a[24] != 0u8) { return 2; }\n  return 7;\n}\n"},
	{"lane-write-wide-lanes", "function main(): i32 {\n  let a: u8[] = __alloc_u8(24);\n  a = __u32x4_with(a, 4, __u32x4_splat(67305985u32));\n  if (a[3] != 0u8 || a[4] != 1u8 || a[5] != 2u8 || a[6] != 3u8 || a[7] != 4u8) { return 1; }\n  if (a[16] != 1u8 || a[19] != 4u8 || a[20] != 0u8) { return 2; }\n  return 7;\n}\n"},
	{"lane-write-float-elements", "function main(): i32 {\n  let a: f32[] = [0.0, 0.0, 0.0, 0.0, 0.0, 0.0];\n  let b: f32[] = a;\n  a = __f32x4_with(a, 1, __f32x4_splat(2.5));\n  if (b[1] != 0.0 || b.len() != 6) { return 1; }\n  if (a[0] != 0.0 || a[1] != 2.5 || a[4] != 2.5 || a[5] != 0.0) { return 2; }\n  return 7;\n}\n"},
	{"lane-write-integer-elements", "function main(): i32 {\n  let a: i32[] = [0, 0, 0, 0, 0, 0];\n  let b: i32[] = a;\n  a = __i32x4_with_elems(a, 1, __i32x4_splat(-2));\n  if (b[1] != 0 || b.len() != 6) { return 1; }\n  if (a[0] != 0 || a[1] != -2 || a[4] != -2 || a[5] != 0) { return 2; }\n  return 7;\n}\n"},
	{"lane-write-float-bytes", "function main(): i32 {\n  let a: u8[] = __alloc_u8(24);\n  let b: u8[] = a;\n  a = __f32x4_with_bytes(a, 4, __f32x4_splat(1.0));\n  if (b[7] != 0u8) { return 1; }\n  if (a[3] != 0u8 || a[4] != 0u8 || a[6] != 128u8 || a[7] != 63u8 || a[19] != 63u8 || a[20] != 0u8) { return 2; }\n  return 7;\n}\n"},
	{"lane-write-holder-between-writes", "function main(): i32 {\n  let a: u8[] = __alloc_u8(64);\n  let keep: u8[] = a;\n  for i in 0..3 { a = __u8x16_with(a, i * 16, __u8x16_splat((i + 1) as u8)); }\n  let mid: u8[] = a;\n  a = __u8x16_with(a, 48, __u8x16_splat(4u8));\n  if (keep[0] != 0u8 || mid[48] != 0u8 || mid[32] != 3u8) { return 1; }\n  if (a[0] != 1u8 || a[16] != 2u8 || a[48] != 4u8 || a[63] != 4u8) { return 2; }\n  return 7;\n}\n"},
	{"lane-write-own-param-keeps-caller-alias", "function fill(own out: u8[], x: u8): u8[] {\n  return __u8x16_with(out, 0, __u8x16_splat(x));\n}\nfunction main(): i32 {\n  let a: u8[] = __alloc_u8(16);\n  let b: u8[] = a;\n  let c: u8[] = fill(a, 5u8);\n  if (b[0] != 0u8 || c[0] != 5u8 || c[15] != 5u8) { return 1; }\n  return 7;\n}\n"},
}

func TestSelfHostInterpArrayInPlace(t *testing.T) {
	native := runtime.GOOS == "darwin" && runtime.GOARCH == "arm64"

	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/interp_run.fern")

	var driverBin string
	var runner []string
	if native {
		driverBin = buildSelfHostBinArm64Darwin(t, dir, "drivers/interp_run.fern", "interp_run")
	} else {
		gcc, r := x86_64Tooling(t)
		runner = r
		driverBin = buildSelfHostBin(t, gcc, dir, "drivers/interp_run.fern", "interp_run")
	}
	interpBin := buildLangBinForInterp(t)

	for _, tc := range interpArrayInPlaceCases {
		t.Run(tc.name, func(t *testing.T) {
			want := interpExit(t, interpBin, tc.src)
			if want != 7 {
				t.Fatalf("native interp oracle exited %d, want 7 — the case itself is wrong, not the self-host engine", want)
			}
			if got := runDriverExit(t, runner, driverBin, []byte(tc.src)); got != want {
				t.Errorf("self-host interp exited %d, want %d (native interp oracle)", got, want)
			}
		})
	}

	// A quadratic fill takes sixteen times as long for four times the
	// elements. The bound of eight leaves room for timing noise. Each shape
	// gives the array to the write with no second holder.
	for _, shape := range interpArrayFillShapes {
		t.Run("scale-"+shape.name, func(t *testing.T) {
			// The best CPU time of three runs. Other tests share the
			// machine, so one wall time can be twice the usual.
			fill := func(n int) time.Duration {
				src := []byte(fmt.Sprintf(shape.src, n, n-1))
				best := time.Duration(0)
				for range 3 {
					state := runDriverState(t, runner, driverBin, src)
					if got := state.ExitCode(); got != 7 {
						t.Fatalf("fill of %d elements exited %d, want 7", n, got)
					}
					if took := state.UserTime() + state.SystemTime(); best == 0 || took < best {
						best = took
					}
				}
				return best
			}
			small, large := fill(20000), fill(80000)
			t.Logf("20000 elements: %v, 80000 elements: %v", small, large)
			if large > 8*small {
				t.Errorf("a fill of 80000 elements took %v and 20000 took %v: the writes copy the array", large, small)
			}
		})
	}
}

// Each source takes the element count and the last index.
var interpArrayFillShapes = []struct {
	name string
	src  string
}{
	{"assign", "function main(): i32 {\n  let a: u8[] = [];\n  for i in 0..%[1]d { a = a.append(0 as u8); }\n  for i in 0..%[1]d { a = a.with(i, (i %% 251) as u8); }\n  if (a[%[2]d] != (%[2]d %% 251) as u8) { return 1; }\n  return 7;\n}\n"},
	{"own-param", "function push(own acc: i32[], x: i32): i32[] {\n  return acc.append(x);\n}\nfunction main(): i32 {\n  let a: i32[] = [];\n  for i in 0..%[1]d { a = push(a, i); }\n  if (a[%[2]d] != %[2]d) { return 1; }\n  return 7;\n}\n"},
	{"spread", "struct B { xs: i32[], n: i32 }\nfunction add(own b: B, x: i32): B {\n  return B { ...b, xs: b.xs.append(x) };\n}\nfunction main(): i32 {\n  let b = B { xs: [], n: 0 };\n  for i in 0..%[1]d { b = add(b, i); }\n  if (b.xs[%[2]d] != %[2]d) { return 1; }\n  return 7;\n}\n"},
	{"second-local", "function main(): i32 {\n  let a: i32[] = [];\n  for i in 0..%[1]d {\n    let next = a.append(i);\n    a = next;\n  }\n  if (a[%[2]d] != %[2]d) { return 1; }\n  return 7;\n}\n"},
	{"append-reads-receiver", "function main(): i32 {\n  let a: i32[] = [0];\n  for i in 1..%[1]d { a = a.append(a[a.len() - 1] + 1); }\n  if (a[%[2]d] != %[2]d) { return 1; }\n  return 7;\n}\n"},
	{"with-reads-receiver", "function main(): i32 {\n  let a: i32[] = [];\n  for i in 0..%[1]d { a = a.append(1); }\n  for i in 2..%[1]d { a = a.with(i, a[i - 1] + a[i - 2] - 1); }\n  if (a[%[2]d] != 1) { return 1; }\n  return 7;\n}\n"},
	{"element-append", "function main(): i32 {\n  let a: i32[][] = [[], []];\n  for i in 0..%[1]d { a = a.with(1, a[1].append(i)); }\n  if (a[1][%[2]d] != %[2]d || a[0].len() != 0) { return 1; }\n  return 7;\n}\n"},
	{"closure", "function main(): i32 {\n  let push = (own acc: i32[], x: i32): i32[] => {\n    return acc.append(x);\n  };\n  let a: i32[] = [];\n  for i in 0..%[1]d { a = push(a, i); }\n  if (a[%[2]d] != %[2]d) { return 1; }\n  return 7;\n}\n"},
	{"lane-write", "function main(): i32 {\n  let a: u8[] = __alloc_u8(%[1]d + 16);\n  let v = __u8x16_splat(3u8);\n  for i in 0..%[1]d { a = __u8x16_with(a, i, v); }\n  if (a[0] != 3u8 || a[%[2]d] != 3u8) { return 1; }\n  return 7;\n}\n"},
	{"lane-write-own-param", "function put(own out: u8[], at: i32, x: u8): u8[] {\n  return __u8x16_with(out, at, __u8x16_splat(x));\n}\nfunction main(): i32 {\n  let a: u8[] = __alloc_u8(%[1]d + 16);\n  for i in 0..%[1]d { a = put(a, i, 3u8); }\n  if (a[0] != 3u8 || a[%[2]d] != 3u8) { return 1; }\n  return 7;\n}\n"},
	{"lane-write-float-elements", "function main(): i32 {\n  let a: f32[] = [];\n  for i in 0..%[1]d + 4 { a = a.append(0.0); }\n  let v = __f32x4_splat(2.5);\n  for i in 0..%[1]d { a = __f32x4_with(a, i, v); }\n  if (a[0] != 2.5 || a[%[2]d] != 2.5) { return 1; }\n  return 7;\n}\n"},
	{"lane-write-integer-elements", "function main(): i32 {\n  let a: i32[] = __alloc_i32(%[1]d + 4);\n  let v = __i32x4_splat(-2);\n  for i in 0..%[1]d { a = __i32x4_with_elems(a, i, v); }\n  if (a[0] != -2 || a[%[2]d] != -2) { return 1; }\n  return 7;\n}\n"},
	{"lane-write-float-bytes", "function main(): i32 {\n  let a: u8[] = __alloc_u8(%[1]d + 16);\n  let v = __f32x4_splat(1.0);\n  for i in 0..%[1]d { a = __f32x4_with_bytes(a, i, v); }\n  if (a[%[2]d + 2] != 128u8 || a[%[2]d + 3] != 63u8) { return 1; }\n  return 7;\n}\n"},
}
