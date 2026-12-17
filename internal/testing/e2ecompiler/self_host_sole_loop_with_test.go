package e2ecompiler

import (
	"strings"
	"testing"
)

// How a case's function writes its array.
type soleWrite int

const (
	// inPlace writes with no uniqueness test: only this frame holds the array.
	inPlace soleWrite = iota
	// tested writes after a uniqueness test: another holder may see the array.
	tested
	// copied copies a literal with no test: a static box is never unique.
	copied
)

type soleLoopWithCase struct {
	name  string
	fn    string
	write soleWrite
	src   string
}

var soleLoopWithCases = []soleLoopWithCase{
	{"bytes-to-string", "marks", inPlace, `@noinline
function marks(s: string): string {
    let bs: u8[] = [];
    let i: i32 = 0;
    while (i < s.len()) {
        if (s[i] as i32 == 10) {
            bs = bs.append(63 as u8);
        } else {
            bs = bs.append(s[i]);
        }
        i = i + 1;
    }
    return unsafe { string_from_bytes_unchecked(bs) };
}
function main(): i32 {
    let t: string = marks("ab\ncd\n");
    return t.len() + (t[2] as i32) % 50;
}`},
	{"bytes-to-string-range", "tail", inPlace, `@noinline
function tail(s: string): string {
    let bs: u8[] = [];
    let i: i32 = 0;
    while (i < s.len()) {
        bs = bs.append(s[i]);
        i = i + 1;
    }
    return unsafe { string_from_bytes_range_unchecked(bs, 1, bs.len()) };
}
function main(): i32 {
    let t: string = tail("xyz");
    return t.len() * 10 + (t[0] as i32) % 10;
}`},
	{"fill-fresh", "fill", inPlace, `@noinline
function fill(n: i32): i32[] {
    let out: i32[] = __alloc_i32(n);
    let i: i32 = 0;
    while (i < n) {
        out = out.with(i, 0 - 1 - i);
        i = i + 1;
    }
    return out;
}
function main(): i32 {
    let a: i32[] = fill(40);
    return (a[0] + a[39] + 100) % 101;
}`},
	{"fill-reads-back", "prefix", inPlace, `@noinline
function prefix(n: i32): i32[] {
    let out: i32[] = __alloc_i32(n);
    let i: i32 = 1;
    while (i < out.len()) {
        out = out.with(i, out[i - 1] + i);
        i = i + 1;
    }
    return out;
}
function main(): i32 {
    let a: i32[] = prefix(10);
    return a[9];
}`},
	{"two-loops", "twice", inPlace, `@noinline
function twice(n: i32): boolean[] {
    let seen: boolean[] = __alloc_bool(n);
    let i: i32 = 0;
    while (i < n) {
        if (i % 3 == 0) {
            seen = seen.with(i, true);
        }
        i = i + 1;
    }
    i = 0;
    while (i < n) {
        seen = seen.with(i, !seen[i]);
        i = i + 2;
    }
    return seen;
}
function main(): i32 {
    let s: boolean[] = twice(12);
    let c: i32 = 0;
    for b in s { if (b) { c = c + 1; } }
    return c;
}`},
	{"append-fresh", "build", inPlace, `@noinline
function build(n: i32): i32[] {
    let out: i32[] = [];
    let i: i32 = 0;
    while (i < n) {
        out = out.append(i * 3);
        i = i + 1;
    }
    return out;
}
function main(): i32 {
    let a: i32[] = build(30);
    return (a.len() + a[29]) % 101;
}`},
	{"append-after-set-len", "fill_bytes", inPlace, `@noinline
function fill_bytes(n: i32): u8[] {
    unsafe {
        let out: u8[] = __alloc_u8(n + 4);
        __arr_set_len(out, 0);
        for i in 0..n {
            out = out.append((i * 7) as u8);
        }
        return out;
    }
}
function main(): i32 {
    let a: u8[] = fill_bytes(30);
    return (a.len() + a[29] as i32) % 101;
}`},
	{"append-then-with", "grow_set", inPlace, `@noinline
function grow_set(n: i32): i32[] {
    let out: i32[] = [n, n + 1];
    let i: i32 = 0;
    while (i < n) {
        out = out.append(i);
        i = i + 1;
    }
    i = 0;
    while (i < out.len()) {
        out = out.with(i, out[i] * 2);
        i = i + 1;
    }
    return out;
}
function main(): i32 {
    let a: i32[] = grow_set(9);
    return a[0] + a[1] + a[10];
}`},
	{"fresh-helper", "squares", inPlace, `@noinline
function zeros(n: i32): i32[] {
    let out: i32[] = [];
    let i: i32 = 0;
    while (i < n) {
        out = out.append(0);
        i = i + 1;
    }
    return out;
}
@noinline
function squares(n: i32): i32[] {
    let m: i32[] = zeros(n);
    let i: i32 = 0;
    while (i < n) {
        m = m.with(i, i * i);
        i = i + 1;
    }
    return m;
}
function main(): i32 {
    let a: i32[] = squares(10);
    return a[9];
}`},
	{"fresh-chain", "cubes", inPlace, `@noinline
function zeros(n: i32): i32[] {
    return __alloc_i32(n);
}
@noinline
function table(n: i32): i32[] {
    let t: i32[] = zeros(n + 1);
    return t;
}
@noinline
function cubes(n: i32): i32[] {
    let m: i32[] = table(n);
    let i: i32 = 0;
    while (i < n) {
        m = m.with(i, i * i * i);
        i = i + 1;
    }
    return m;
}
function main(): i32 {
    let a: i32[] = cubes(5);
    return a[4] % 101;
}`},
	{"passed-through", "fill_put", inPlace, `@noinline
function put(own xs: i32[], i: i32, v: i32): i32[] {
    if (i < xs.len()) {
        return xs.with(i, v);
    }
    return xs.append(v);
}
@noinline
function fill_put(n: i32): i32[] {
    let m: i32[] = [];
    let i: i32 = 0;
    while (i < n) {
        m = put(m, i, i * 2);
        i = i + 1;
    }
    i = 0;
    while (i < n) {
        m = m.with(i, m[i] + 1);
        i = i + 1;
    }
    return m;
}
function main(): i32 {
    let a: i32[] = fill_put(8);
    return a[7];
}`},
	{"through-helper-with", "marks", inPlace, `@noinline
function set(own bits: i32[], i: i32): i32[] {
    return bits.with(i, 1);
}
@noinline
function marks(n: i32): i32[] {
    let row: i32[] = __alloc_i32(n * 2);
    let i: i32 = 0;
    while (i < n) {
        row = set(row, i);
        row = row.with(n + i, 2);
        i = i + 1;
    }
    return row;
}
function main(): i32 {
    let r: i32[] = marks(4);
    return r[3] * 10 + r[7];
}`},
	{"moved-into-record", "snap_last", inPlace, `struct Held { xs: i32[] }
@noinline
function snap_last(n: i32): Held {
    let out: i32[] = __alloc_i32(n);
    let i: i32 = 0;
    while (i < n) {
        out = out.with(i, i + 3);
        i = i + 1;
    }
    return Held { xs: out };
}
function main(): i32 {
    let h: Held = snap_last(6);
    return h.xs[5];
}`},
	{"aliased-in-loop", "alias", tested, `@noinline
function alias(n: i32): i32 {
    let out: i32[] = __alloc_i32(n);
    let keep: i32[] = out;
    let i: i32 = 0;
    while (i < n) {
        out = out.with(i, i + 1);
        keep = out;
        out = out.with(i, 0);
        i = i + 1;
    }
    return keep[n - 1] * 10 + out[n - 1];
}
function main(): i32 {
    return alias(5);
}`},
	// total only reads the array it borrows, so it keeps no reference to it
	// (#15929). keep returns the array, so its caller can hold it.
	{"lent-to-call", "lent", inPlace, `@noinline
function total(xs: i32[]): i32 {
    let t: i32 = 0;
    for x in xs { t = t + x; }
    return t;
}
@noinline
function lent(n: i32): i32 {
    let out: i32[] = __alloc_i32(n);
    let t: i32 = 0;
    let i: i32 = 0;
    while (i < n) {
        out = out.with(i, i);
        t = t + total(out);
        i = i + 1;
    }
    return t % 101;
}
function main(): i32 {
    return lent(12);
}`},
	// first takes keep as a value, so ownership inference leaves the array
	// parameter of keep borrowed. keep returns it, so lent must test the
	// count after the call.
	{"lent-to-taken-keeper", "lent", tested, `@noinline
function keep(xs: i32[]): i32[] {
    return xs;
}
@noinline
function first(g: (i32[]) => i32[], xs: i32[]): i32 {
    return g(xs)[0];
}
@noinline
function lent(n: i32): i32 {
    let out: i32[] = __alloc_i32(n);
    let t: i32 = 0;
    let i: i32 = 0;
    while (i < n) {
        out = out.with(i, i);
        let kept: i32[] = keep(out);
        out = out.with(i, i + 1);
        t = t + kept[i];
        i = i + 1;
    }
    return (t + first(keep, out)) % 101;
}
function main(): i32 {
    return lent(12);
}`},
	{"lent-to-keeper", "lent", tested, `@noinline
function keep(xs: i32[]): i32[] {
    return xs;
}
@noinline
function lent(n: i32): i32 {
    let out: i32[] = __alloc_i32(n);
    let t: i32 = 0;
    let i: i32 = 0;
    while (i < n) {
        out = out.with(i, i);
        let kept: i32[] = keep(out);
        out = out.with(i, i + 1);
        t = t + kept[i];
        i = i + 1;
    }
    return t % 101;
}
function main(): i32 {
    return lent(12);
}`},
	{"stored-in-record", "store", tested, `struct Snap { xs: i32[] }
@noinline
function store(n: i32): i32 {
    let out: i32[] = __alloc_i32(n);
    let snap: Snap = Snap { xs: out };
    let i: i32 = 0;
    while (i < n) {
        snap = Snap { xs: out };
        out = out.with(i, 7);
        i = i + 1;
    }
    return snap.xs[n - 1] * 10 + out[n - 1];
}
function main(): i32 {
    return store(4);
}`},
	{"append-aliased", "kept_len", tested, `@noinline
function kept_len(n: i32): i32 {
    let out: i32[] = [];
    let keep: i32[] = out;
    let i: i32 = 0;
    while (i < n) {
        keep = out;
        out = out.append(i);
        i = i + 1;
    }
    return keep.len() * 10 + out.len();
}
function main(): i32 {
    return kept_len(6);
}`},
	{"constant-literal", "bump", copied, `@noinline
function bump(n: i32): i32 {
    let a: i32[] = [1, 2, 3];
    a = a.with(0, a[0] + n);
    return a[0];
}
function main(): i32 {
    return bump(10) + bump(10);
}`},
	{"append-parameter", "more", tested, `@noinline
function more(own xs: i32[], n: i32): i32[] {
    let i: i32 = 0;
    while (i < n) {
        xs = xs.append(i);
        i = i + 1;
    }
    return xs;
}
function main(): i32 {
    let a: i32[] = __alloc_i32(4);
    let b: i32[] = a;
    let c: i32[] = more(a, 3);
    return b.len() * 10 + c.len();
}`},
	{"helper-returns-parameter", "via", tested, `@noinline
function same(own xs: i32[]): i32[] {
    return xs;
}
@noinline
function via(n: i32): i32 {
    let a: i32[] = __alloc_i32(n);
    let b: i32[] = a;
    let c: i32[] = same(a);
    let i: i32 = 0;
    while (i < n) {
        c = c.with(i, i + 5);
        i = i + 1;
    }
    return b[0] * 10 + c[0];
}
function main(): i32 {
    return via(3);
}`},
	{"helper-returns-constant", "bump_base", tested, `@noinline
function base(): i32[] {
    return [1, 2, 3];
}
@noinline
function bump_base(n: i32): i32 {
    let a: i32[] = base();
    a = a.with(0, a[0] + n);
    return a[0];
}
function main(): i32 {
    return bump_base(10) + bump_base(10);
}`},
	{"parameter", "fill_in", tested, `@noinline
function fill_in(own xs: i32[]): i32[] {
    let i: i32 = 0;
    while (i < xs.len()) {
        xs = xs.with(i, 3);
        i = i + 1;
    }
    return xs;
}
function main(): i32 {
    let a: i32[] = __alloc_i32(4);
    let b: i32[] = a;
    let c: i32[] = fill_in(a);
    return b[0] * 10 + c[3];
}`},
	// The join after the loop takes the shared parameter on the other path.
	// That does not make the loop's own array shared.
	{"joined-with-parameter", "fill_or", inPlace, `@noinline
function fill_or(own xs: i32[], n: i32): i32[] {
    let out: i32[] = xs;
    if (n > 0) {
        let fresh: i32[] = __alloc_i32(n);
        let i: i32 = 0;
        while (i < n) {
            fresh = fresh.with(i, i * 2);
            i = i + 1;
        }
        out = fresh;
    }
    return out;
}
function main(): i32 {
    let a: i32[] = __alloc_i32(4);
    let b: i32[] = a;
    let c: i32[] = fill_or([9, 9], 5);
    let d: i32[] = fill_or(a, 0);
    return c[4] * 10 + d.len() + b[0];
}`},
	{"write-to-join-with-parameter", "fill_or_set", tested, `@noinline
function fill_or_set(own xs: i32[], n: i32): i32[] {
    let out: i32[] = xs;
    if (n > 0) {
        let fresh: i32[] = __alloc_i32(n);
        let i: i32 = 0;
        while (i < n) {
            fresh = fresh.with(i, i * 2);
            i = i + 1;
        }
        out = fresh;
    }
    return out.with(0, 7);
}
function main(): i32 {
    let a: i32[] = __alloc_i32(4);
    let b: i32[] = a;
    let c: i32[] = fill_or_set([9, 9], 5);
    let d: i32[] = fill_or_set(a, 0);
    return c[4] * 10 + d[0] + b[0];
}`},
}

func TestSelfHostSoleLoopWithX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")

	for _, tc := range soleLoopWithCases {
		t.Run(tc.name, func(t *testing.T) {
			want := interpExit(t, interpBin, tc.src)
			asm := runCaptureEnv(t, runner, driverBin, []byte(tc.src),
				[]string{"PATH=/usr/bin:/bin", "FERN_STRICT_IR=1", "FERN_SANITIZE=1"})
			if len(asm) == 0 {
				t.Fatal("self-host compiler emitted 0 bytes")
			}
			body := emittedFn(t, string(asm), tc.fn)
			tests := rcIsUniqueSites(body)
			switch tc.write {
			case inPlace:
				if tests != 0 {
					t.Errorf("%s carries %d uniqueness test(s), want none: its array is one only this frame holds", tc.fn, tests)
				}
			case tested:
				if tests == 0 {
					t.Errorf("%s carries no uniqueness test, want one: another holder may see its array", tc.fn)
				}
			case copied:
				if tests != 0 || !strings.Contains(body, "__fern_arr_slice") {
					t.Errorf("%s carries %d uniqueness test(s), want none and a copy: a literal is never unique:\n%s", tc.fn, tests, body)
				}
			}
			bin := buildBin(t, gcc, dir, "slw_"+tc.name, string(asm))
			stderr, code := runCaptureStderrExit(t, runner, bin)
			if code != want {
				t.Fatalf("exited %d under the sanitizer, want %d (interp oracle; 124 = fatal sanitizer check, 99 = rc underflow)", code, want)
			}
			for _, line := range strings.Split(stderr, "\n") {
				if strings.HasPrefix(line, "fern-sanitizer:") && !strings.HasPrefix(line, "fern-sanitizer: leak") {
					t.Error(line)
				}
			}
		})
	}
}
