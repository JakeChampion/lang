package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSelfHostDynTraitArgsCheck(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("the CLI driver takes host filesystem paths as argv")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	nativeBin := buildFernCLIBin(t)
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}
	const decls = `trait P { type Item; function (self: Self) get(): Self::Item; function (self: Self) opt(): Option[Self::Item]; }
trait Tc[T] { function (self: Self) tc(d: T): T; }
struct B { v: i32 }
impl P for B { type Item = i32; function (self: Self) get(): Self::Item { return self.v; } function (self: Self) opt(): Option[Self::Item] { return Some(self.v); } }
impl Tc[i32] for B { function (self: Self) tc(d: i32): i32 { return self.v + d; } }
struct Sx { s: string }
impl P for Sx { type Item = string; function (self: Self) get(): Self::Item { return self.s; } function (self: Self) opt(): Option[Self::Item] { return Some(self.s); } }
`
	cases := []struct {
		name, body string
		ok         bool
	}{
		{"pinned result in arithmetic", "function f(d: dyn P[Item = i32]): i32 { return d.get() * 2; }", true},
		{"trait argument in a bitwise op", "function f(d: dyn Tc[i32]): i32 { return d.tc(3) ^ 7; }", true},
		{"pin inside the result", "function f(d: dyn P[Item = i32]): i32 { match (d.opt()) { Some(x) => { return x + 1; }, None => { return 0; } } }", true},
		{"pinned result at the wrong type", "function f(d: dyn P[Item = i32]): i32 { let s: string = d.get(); return s.len(); }", false},
		{"trait argument at the wrong type", "function f(d: dyn Tc[i32]): i32 { let s: string = d.tc(3); return s.len(); }", false},
		{"argument at the trait argument", "function f(d: dyn Tc[i32]): i32 { let x: i32 = 3; return d.tc(x); }", true},
		{"argument against the trait argument", "function f(d: dyn Tc[i32]): i32 { return d.tc(\"three\"); }", false},
		{"value with the pinned type", "function f(d: dyn P[Item = i32]): i32 { let e: dyn P[Item = i32] = B { v: 1 }; return d.get() + e.get(); }", true},
		{"let with another pinned type", "function f(d: dyn P[Item = i32]): i32 { let e: dyn P[Item = i32] = Sx { s: \"a\" }; return d.get() + e.get(); }", false},
		{"argument with another pinned type", "function f(d: dyn P[Item = i32]): i32 { return d.get(); }\nfunction g(): i32 { return f(Sx { s: \"a\" }); }", false},
		{"array element with another pinned type", "function f(d: dyn P[Item = i32]): i32 { let es: dyn P[Item = i32][] = [B { v: 1 }, Sx { s: \"a\" }]; return d.get() + es.len(); }", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			prog := decls + tc.body + "\nfunction main(): i32 { return f(B { v: 4 }); }\n"
			if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
				t.Fatal(err)
			}
			nativeOut, nativeErr := exec.Command(nativeBin, "-check", src).CombinedOutput()
			shOut, shErr := exec.Command(driverBin, "-check", src, stdlib).CombinedOutput()
			if (nativeErr == nil) != tc.ok {
				t.Errorf("Go checker accepts = %v, want %v\n%s", nativeErr == nil, tc.ok, nativeOut)
			}
			if (shErr == nil) != tc.ok {
				t.Errorf("self-host checker accepts = %v, want %v\n%s", shErr == nil, tc.ok, shOut)
			}
		})
	}
}
