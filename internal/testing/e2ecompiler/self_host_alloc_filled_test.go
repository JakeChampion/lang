package e2ecompiler

import "testing"

var allocFilledCases = []struct {
	name string
	src  string
}{
	{"uninitialized_bytes", `import "std/array";
function main(): i32 {
    unsafe {
        let empty = __alloc_u8_uninit(0);
        for length in 1..74 {
            let bytes = __alloc_u8_uninit(length);
            for i in 0..length { bytes = bytes.with(i, 173 as u8); }
            for byte in bytes { if (byte != 173 as u8) { return 1; } }
            let old = bytes;
            bytes = bytes.with(length - 1, 29 as u8).append(61 as u8);
            if (old.len() != length || old[length - 1] != 173 as u8 || bytes.len() != length + 1 || bytes[length - 1] != 29 as u8 || bytes[length] != 61 as u8) { return 1; }
        }
        if (empty.len() != 0) { return 1; }
        return 53;
    }
}`},
	{"zeros_in_a_used_block", `function main(): i32 {
    let bad = 0;
    for length in 1..1100 {
        let (p, q, r, x, y) = (length + 1, length * 3, length ^ 5, length as f64, length as f64 * 0.5);
        unsafe {
            { let used = __alloc_i64(length); for i in 0..length { used = used.with(i, -1i64); } bad += used[0] as i32 + 1; }
            { let words = __alloc_i64(length); for w in words { if w != 0i64 { bad += 1; } } }
            { let used = __alloc_u8_uninit(length); for i in 0..length { used = used.with(i, 255u8); } bad += used[0] as i32 - 255; }
            { let bytes = __alloc_u8(length); for b in bytes { if b != 0u8 { bad += 1; } } }
            { let used = __alloc_f32(length); for i in 0..length { used = used.with(i, 1.5f32); } bad += used[0] as i32 - 1; }
            { let halves = __alloc_f32(length); for h in halves { if f32_bits(h) != 0 { bad += 1; } } }
        }
        if p != length + 1 || q != length * 3 || r != length ^ 5 || x != length as f64 || y * 2.0 != x { bad += 1; }
    }
    if bad == 0 { 53 } else { 1 }
}`},
	{"f64", `function main(): i32 {
    let a: f64[] = __alloc_f64(17);
    let empty = __alloc_f64(0);
    for x in a { if (f64_bits(x) != 0i64) { return 1; } }
    let old = a;
    a = a.with(8, -3.25);
    if (old[8] != 0.0 || a[8] != -3.25 || empty.len() != 0) { return 1; }
    return 53;
}`},
	{"f32", `function main(): i32 {
    let a: f32[] = __alloc_f32(17);
    let empty = __alloc_f32(0);
    for x in a { if (f32_bits(x) != 0) { return 1; } }
    let old = a;
    a = a.with(8, -3.25f32).with(16, 1.5f32);
    if (old[8] != 0.0f32 || a[8] != -3.25f32 || a[7] != 0.0f32 || a[9] != 0.0f32 || a[16] != 1.5f32 || empty.len() != 0) { return 1; }
    a = a.append(2.0f32);
    if (a.len() != 18 || a[17] != 2.0f32 || a[16] != 1.5f32) { return 1; }
    return 53;
}`},
	{"i32", `function main(): i32 {
    let a: i32[] = __alloc_i32(5);
    let e: i32[] = __alloc_i32(0);
    let t: i32 = a.len() * 10 + e.len();
    let i: i32 = 0;
    while (i < a.len()) { t = t + a[i]; i = i + 1; }
    a = a.with(2, 7);
    return t + a[2] + a[3];
}`},
	{"i64", `function main(): i32 {
    let b: i64[] = __alloc_i64(3);
    let t: i64 = b.len() as i64 * 10i64;
    let i: i32 = 0;
    while (i < b.len()) { t = t + b[i]; i = i + 1; }
    b = b.with(1, 9i64);
    return (t + b[1] + b[0]) as i32;
}`},
	{"bool", `function main(): i32 {
    let c: bool[] = __alloc_bool(4);
    let t: i32 = c.len() * 10;
    let i: i32 = 0;
    while (i < c.len()) { if (c[i]) { t = t + 100; } i = i + 1; }
    c = c.with(1, true);
    if (c[1] && !c[0] && !c[3]) { t = t + 1; }
    return t;
}`},
	{"beside_each_other", `function main(): i32 {
    let a: i32[] = __alloc_i32(5);
    let b: i64[] = __alloc_i64(3);
    let c: bool[] = __alloc_bool(4);
    let d: u8[] = __alloc_u8(6);
    let t: i32 = a.len() + b.len() * 10 + c.len() * 20 + d.len();
    let i: i32 = 0;
    while (i < a.len()) { t = t + a[i]; i = i + 1; }
    i = 0;
    while (i < b.len()) { t = t + b[i] as i32; i = i + 1; }
    i = 0;
    while (i < c.len()) { if (c[i]) { t = t + 7; } i = i + 1; }
    i = 0;
    while (i < d.len()) { t = t + d[i] as i32; i = i + 1; }
    return t;
}`},
	// Each length allocates twice. The first array takes junk, and the second
	// can take the same block back, so each element must read zero again.
	{"zeroed_again", `function junk_i32(own a: i32[]): i32[] { for i in 0..a.len() { a = a.with(i, -1 - i); } return a; }
function junk_i64(own a: i64[]): i64[] { for i in 0..a.len() { a = a.with(i, -5i64); } return a; }
function junk_u16(own a: u16[]): u16[] { for i in 0..a.len() { a = a.with(i, 51 as u16); } return a; }
function junk_u8(own a: u8[]): u8[] { for i in 0..a.len() { a = a.with(i, 7 as u8); } return a; }
function junk_bool(own a: bool[]): bool[] { for i in 0..a.len() { a = a.with(i, true); } return a; }
function main(): i32 {
    let bad: i32 = 0;
    for n in 1..90 {
        for round in 0..2 {
            let a = __alloc_i32(n);
            let b = __alloc_i64(n);
            let c = __alloc_u16(n);
            let d = __alloc_u8(n);
            let e = __alloc_bool(n);
            for i in 0..n {
                if (a[i] != 0 || b[i] != 0i64 || c[i] != 0 as u16 || d[i] != 0 as u8 || e[i]) { bad = bad + 1; }
            }
            if (a.len() != n || b.len() != n || c.len() != n || d.len() != n || e.len() != n) { bad = bad + 1; }
            let ja = junk_i32(a);
            let jb = junk_i64(b);
            let jc = junk_u16(c);
            let jd = junk_u8(d);
            let je = junk_bool(e);
            if (ja[n - 1] == 0 || jb[n - 1] == 0i64 || jc[n - 1] == 0 as u16 || jd[n - 1] == 0 as u8 || !je[n - 1]) { bad = bad + 1; }
        }
    }
    return if (bad == 0) { 53 } else { 2 };
}`},
}

func TestSelfHostAllocFilled(t *testing.T) {
	cli := buildSelfHostCLI(t)
	fern := buildLangBinForInterp(t)
	for _, tc := range allocFilledCases {
		t.Run(tc.name, func(t *testing.T) {
			want := interpExitStdin(t, fern, tc.src+"\n", "")
			if want == 0 || want == 1 || want > 125 {
				t.Fatalf("the interpreter exited %d: 0 and 1 tell a wrong answer from nothing, and wasmtime rejects an exit above 125", want)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				if _, code := cli.exitOf(t, tc.src+"\n", target); code != want {
					t.Errorf("%s: exit %d, want %d (interp oracle)", target, code, want)
				}
			}
		})
	}
}
