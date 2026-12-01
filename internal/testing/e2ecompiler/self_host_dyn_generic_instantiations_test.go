package e2ecompiler

import (
	"path/filepath"
	"strings"
	"testing"
)

const dynGenericTwoInstantiationsSrc = `import "std/i32";
trait Pair[A, B] { function (self: Self) snd(): B; }
struct P { s: string }
struct Q { b: u32 }
impl Pair[i32, u32] for P { function (self: Self) snd(): u32 { return self.s.len() as u32; } }
impl Pair[i32, i32] for Q { function (self: Self) snd(): i32 { return self.b as i32; } }
function main(): i32 {
    let d: dyn Pair[i32, u32] = P { s: "abc" };
    let e: dyn Pair[i32, i32] = Q { b: 4 as u32 };
    print(((d.snd() as i32) + e.snd()).to_string());
    return 0;
}
`

const dynGenericTwoInstantiationsMapsSrc = `import "core/map";
import "std/i32";
trait Pair[A, B] { function (self: Self) fst(): A; function (self: Self) snd(): B; }
struct P { a: i32, s: string }
struct Q { t: string, b: u32 }
impl Pair[i32, u32] for P { function (self: Self) fst(): i32 { return self.a; } function (self: Self) snd(): u32 { return self.s.len() as u32; } }
impl Pair[i32, i32] for Q { function (self: Self) fst(): i32 { return self.t.len(); } function (self: Self) snd(): i32 { return self.b as i32; } }
function main(): i32 {
    let m: Map[string, dyn Pair[i32, u32]] = Map {};
    let n: Map[string, dyn Pair[i32, i32]] = Map {};
    let i: i32 = 0;
    while (i < 4) {
        m = m.insert("k" + (i % 3).to_string(), P { a: i, s: "p" + i.to_string() });
        n = n.insert("k" + i.to_string(), Q { t: "q" + i.to_string(), b: i as u32 });
        i = i + 1;
    }
    let t: i32 = 0;
    for (k, v) in m { t = t + v.fst() + (v.snd() as i32); }
    for (k, v) in n { t = t + v.fst() + v.snd(); }
    let ds: dyn Pair[i32, i32][] = [Q { t: "x" + "y", b: 1 as u32 }];
    let flags: boolean[] = [true, false];
    t = t + ds[0].fst() + flags.len();
    print(t.to_string());
    return 0;
}
`

const dynMixedPinSrc = `import "std/i32";
trait Conv[A] { type Out; function (self: Self) conv(x: A): Self::Out; }
struct P { }
struct Q { }
impl Conv[i32] for P { type Out = i32; function (self: Self) conv(x: i32): i32 { return x + 1; } }
impl Conv[u32] for Q { type Out = u32; function (self: Self) conv(x: u32): u32 { return x + 2; } }
function main(): i32 {
    let d: dyn Conv[i32, Out = i32] = P { };
    print(((d.conv(1) as i32) + 10).to_string());
    return 0;
}
`

const dynAssocPinSrc = `import "std/i32";
trait Holder { type Item; function (self: Self) get(): Self::Item; }
struct A { v: i32 }
struct B { v: u32 }
impl Holder for A { type Item = i32; function (self: Self) get(): i32 { return self.v; } }
impl Holder for B { type Item = u32; function (self: Self) get(): u32 { return self.v; } }
function main(): i32 {
    let d: dyn Holder[Item = i32] = A { v: 7 };
    print((d.get() + 10).to_string());
    return 0;
}
`

const dynAssocPinArraySrc = `import "std/i32";
trait Holder { type Item; function (self: Self) get(): Self::Item; }
struct B { v: i32 }
impl Holder for B { type Item = i32; function (self: Self) get(): Self::Item { return self.v; } }
function mk(): dyn Holder[Item = i32][] { return [B { v: 5 }, B { v: 6 }]; }
function sum(hs: dyn Holder[Item = i32][]): i32 {
    let t = 0;
    for h in hs { t = t + h.get(); }
    return t;
}
function main(): i32 {
    let hs: dyn Holder[Item = i32][] = mk();
    let one: dyn Holder[Item = i32][] = [B { v: 4 }];
    for h in one { print(h.get().to_string()); }
    print(sum(hs).to_string());
    return 0;
}
`

func TestSelfHostDynGenericTwoInstantiations(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("the CLI driver takes host filesystem paths as argv")
	}
	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatal(err)
	}
	interpBin := buildLangBinForInterp(t)
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	selfHostBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")

	cases := []struct{ name, src, want string }{
		{"method_result", dynGenericTwoInstantiationsSrc, "7"},
		{"maps", dynGenericTwoInstantiationsMapsSrc, "30"},
		{"mixed_pin", dynMixedPinSrc, "12"},
		{"assoc_pin", dynAssocPinSrc, "17"},
		{"assoc_pin_array", dynAssocPinArraySrc, "4\n11"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := interpStdout(t, interpBin, c.src); got != c.want {
				t.Fatalf("interpreter = %q, want %q", got, c.want)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				t.Run(target, func(t *testing.T) {
					stdout, stderr := routedMapRun(t, selfHostBin, stdlibRoot, c.src, target, "FERN_SANITIZE=1")
					if stdout != c.want {
						t.Fatalf("stdout = %q, want %q\n%s", stdout, c.want, stderr)
					}
					if target == "x86-64-linux" && !strings.Contains(stderr, "leakcheck:") {
						t.Fatalf("no leak census line\n%s", stderr)
					}
					if strings.Contains(stderr, "fern-sanitizer:") || (strings.Contains(stderr, "leakcheck:") && !strings.Contains(stderr, "live_bytes=0")) {
						t.Fatalf("heap finding:\n%s", stderr)
					}
				})
			}
		})
	}
}
