package e2ecompiler

import (
	"testing"
)

const closureVariantBuiltSrc = `enum E { A(i32, (i32) => i32), B }
function mk(k: i32): (i32) => i32 { return (x: i32): i32 => x + k; }
function round(i: i32): i32 {
    let a: i32 = 0;
    let v1: E = A(i, (x: i32): i32 => x * 2 + i);
    match (v1) { A(n, _) => { a = a + n; }, B => { a = a + 1; } }
    let v2: E = A(i, (x: i32): i32 => x + i);
    match (v2) { A(n, f) => { a = a + f(n); }, B => { a = a + 1; } }
    let g: (i32) => i32 = (x: i32): i32 => x * 3 + i;
    let v3: E = A(i, g);
    match (v3) { A(n, f) => { a = a + f(n); }, B => { a = a + 1; } }
    let v4: E = A(i, mk(i));
    match (v4) { A(n, f) => { a = a + f(n); }, B => { a = a + 1; } }
    let v5: E = E.A(i + 1, mk(2));
    let v6: E = B;
    match (v6) { A(n, f) => { a = a + f(n); }, B => { a = a + 5; } }
    return a + g(1);
}
` + closureVariantMain

const closureVariantReturnedSrc = `enum E { A(i32, (i32) => i32), B }
function mk(k: i32): (i32) => i32 { return (x: i32): i32 => x + k; }
function lam(i: i32): E { return A(i, (x: i32): i32 => x * i); }
function viacall(i: i32): E {
    if (i % 3 == 0) { return B; }
    return A(i, mk(i));
}
function wrap(n: i32, f: (i32) => i32): E { return A(n, f); }
function use_e(e: E): i32 {
    match (e) { A(n, f) => { return f(n); }, B => { return 7; } }
    return 0;
}
function round(i: i32): i32 {
    let a: i32 = 0;
    let v: E = lam(i);
    match (v) { A(n, f) => { a = a + f(n); }, B => { a = a + 1; } }
    let w: E = viacall(i);
    match (w) { A(n, f) => { a = a + f(n); }, B => { a = a + 2; } }
    let unused: E = lam(i + 1);
    let g: (i32) => i32 = (x: i32): i32 => x - i;
    let p: E = wrap(i, g);
    a = a + use_e(p) + use_e(viacall(i + 1)) + g(50);
    return a;
}
` + closureVariantMain

const closureVariantStructFieldSrc = `enum E { A(i32, (i32) => i32), B }
struct H { e: E, n: i32 }
function mk(k: i32): (i32) => i32 { return (x: i32): i32 => x + k; }
function round(i: i32): i32 {
    let a: i32 = 0;
    let h: H = H { e: A(i, (x: i32): i32 => x + i), n: i };
    match (h.e) { A(n, f) => { a = a + f(n); }, B => { a = a + 1; } }
    let keep: (i32) => i32 = (x: i32): i32 => x * 2;
    let hk: H = H { e: A(i, keep), n: 1 };
    let k: i32 = 0;
    while (k < 3) {
        hk = H { e: A(k, mk(k)), n: k };
        match (hk.e) { A(n, f) => { a = a + f(n); }, B => { a = a + 1; } }
        k = k + 1;
    }
    return a + h.n + hk.n + keep(3);
}
` + closureVariantMain

const closureVariantOutlivesSrc = `enum E { A(i32, (i32) => i32), B }
function pick(i: i32): (i32) => i32 {
    let v: E = A(i, (x: i32): i32 => x + i);
    match (v) { A(n, f) => { return f; }, B => { return (x: i32): i32 => 0; } }
    return (x: i32): i32 => 1;
}
function round(i: i32): i32 {
    let keep: (i32) => i32 = (x: i32): i32 => x + i;
    let a: i32 = 0;
    let k: i32 = 0;
    while (k < 3) {
        let v: E = A(k, keep);
        match (v) { A(n, f) => { a = a + f(n); }, B => { a = a + 1; } }
        k = k + 1;
    }
    let out: (i32) => i32 = (x: i32): i32 => x;
    let w: E = A(i, (x: i32): i32 => x * 3);
    match (w) { A(n, f) => { out = f; }, B => { out = (x: i32): i32 => 0; } }
    let h: (i32) => i32 = pick(i);
    return a + keep(100) + out(2) + h(4);
}
` + closureVariantMain

const closureVariantArraySrc = `enum E { A(i32, (i32) => i32), B }
function mk(k: i32): (i32) => i32 { return (x: i32): i32 => x + k; }
function round(i: i32): i32 {
    let g: (i32) => i32 = (x: i32): i32 => x * 2;
    let es: E[] = [A(i, mk(i)), B, A(i + 1, (x: i32): i32 => x - i), A(2, g)];
    return es.len() + g(i);
}
` + closureVariantMain

const closureVariantArgBorrowSrc = `enum E { A(i32, (i32) => i32), B }
function mk(k: i32): (i32) => i32 { return (x: i32): i32 => x + k; }
function apply2(f: (i32) => i32, n: i32): i32 { return f(f(n)); }
function round(i: i32): i32 {
    let a: i32 = 0;
    let v: E = A(i, mk(i));
    match (v) { A(n, f) => { a = a + apply2(f, n); }, B => { a = a + 1; } }
    let keep: (i32) => i32 = (x: i32): i32 => x * 3;
    let w: E = A(i, keep);
    match (w) { A(n, f) => { a = a + apply2(f, n) + f(1); }, B => { a = a + 1; } }
    return a + keep(2);
}
` + closureVariantMain

const closureVariantMethodSrc = `enum E { A(i32, (i32) => i32), B }
struct Maker { k: i32 }
function (b: Maker) maker(): (i32) => i32 {
    let k: i32 = b.k;
    return (x: i32): i32 => x + k;
}
function round(i: i32): i32 {
    let a: i32 = 0;
    let b: Maker = Maker { k: i };
    let v: E = A(i, b.maker());
    match (v) { A(n, f) => { a = a + f(n); }, B => { a = a + 1; } }
    let unused: E = A(1, b.maker());
    return a;
}
` + closureVariantMain

const closureVariantMain = `function main(): i32 {
    let t: i32 = 0;
    let r: i32 = 0;
    while (r < 10) { t = t + round(r); r = r + 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return t % 97;
}
`

var closureVariantPayloadCases = []struct {
	name string
	src  string
	want int
}{
	{"built", closureVariantBuiltSrc, 45},
	{"returned", closureVariantReturnedSrc, 24},
	{"struct_field", closureVariantStructFieldSrc, 81},
	{"outlives", closureVariantOutlivesSrc, 94},
	{"array", closureVariantArraySrc, 33},
	{"arg_borrow", closureVariantArgBorrowSrc, 48},
	{"method", closureVariantMethodSrc, 90},
}

func TestSelfHostClosureVariantPayloadX86_64(t *testing.T) {
	heapBoxes(t)
	cli := buildSelfHostCLI(t)
	for _, tc := range closureVariantPayloadCases {
		t.Run(tc.name, func(t *testing.T) {
			stderr, exit := cli.exitOf(t, tc.src, "x86-64-linux", "FERN_LEAKCHECK=1")
			if exit != tc.want {
				t.Fatalf("leakcheck: exit = %d, want %d\n%s", exit, tc.want, stderr)
			}
			assertBalancedCensus(t, stderr)
			stderr, exit = cli.exitOf(t, tc.src, "x86-64-linux", "FERN_SANITIZE=1")
			if exit != tc.want || forArrStructSanitizerFault(stderr, true) {
				t.Fatalf("sanitize: exit = %d, want %d, and no sanitizer finding\n%s", exit, tc.want, stderr)
			}
		})
	}
}

func TestSelfHostClosureVariantPayloadArm64(t *testing.T) {
	heapBoxes(t)
	checkClosureVariantPayload(t, "arm64-linux")
}

func TestSelfHostClosureVariantPayloadWasm(t *testing.T) {
	heapBoxes(t)
	checkClosureVariantPayload(t, "wasm32-wasi")
}

func checkClosureVariantPayload(t *testing.T, target string) {
	cli := buildSelfHostCLI(t)
	for _, tc := range closureVariantPayloadCases {
		t.Run(tc.name, func(t *testing.T) {
			stderr, exit := cli.exitOf(t, tc.src, target, "FERN_LEAKCHECK=1")
			if exit != tc.want {
				t.Fatalf("exit = %d, want %d\n%s", exit, tc.want, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}
