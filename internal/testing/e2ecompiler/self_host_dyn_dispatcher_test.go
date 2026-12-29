package e2ecompiler

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// dynMethodsOfEachKind has `arms` types and two call sites for each method.
// The methods have each kind of result and of parameter.
func dynMethodsOfEachKind(arms int) string {
	var b strings.Builder
	b.WriteString(`import "std/i32";
import "std/i64";
import "std/f64";
import "std/f32";
trait V {
  function (self: Self) wide(x: f64, y: i64): f64;
  function (self: Self) long(x: i64): i64;
  function (self: Self) text(s: string): string;
  function (self: Self) none(c: Cell[i32]): void;
  function (self: Self) half(x: f32): f32;
  function (self: Self) pair(k: i32): (i32, string);
  function (self: Self) option(k: i32): Option[string];
}
`)
	for i := range arms {
		fmt.Fprintf(&b, `struct S%[1]d { s: string }
impl V for S%[1]d {
  function (self: S%[1]d) wide(x: f64, y: i64): f64 { return x * 2.0 + %[1]d.0 + (y as f64); }
  function (self: S%[1]d) long(x: i64): i64 { return x + %[1]di64 + 5000000000i64; }
  function (self: S%[1]d) text(s: string): string { return self.s + s; }
  function (self: S%[1]d) none(c: Cell[i32]): void { c.set(c.get() + %[1]d); }
  function (self: S%[1]d) half(x: f32): f32 { return x * 0.5 + %[1]d.0; }
  function (self: S%[1]d) pair(k: i32): (i32, string) { return (k + %[1]d, self.s + "!"); }
  function (self: S%[1]d) option(k: i32): Option[string] { if (k %% 2 == 0) { return None; } return Some(self.s + "?"); }
}
`, i)
	}
	b.WriteString("@noinline\nfunction pick(k: i32): dyn V {\n")
	for i := range arms {
		fmt.Fprintf(&b, "  if (k == %[1]d) { return S%[1]d { s: \"v\" + k.to_string() }; }\n", i)
	}
	b.WriteString("  return S0 { s: \"\" };\n}\n")
	for i := range 2 {
		fmt.Fprintf(&b, `@noinline
function run%d(v: dyn V, k: i32, c: Cell[i32]): string {
  v.none(c);
  let p = v.pair(k);
  let q = match (v.option(k)) { Some(t) => t, None => "-" };
  return v.wide(1.5, 3i64).to_string() + " " + v.long(7i64).to_string() + " " + v.text("z") + " " + v.half(3.0).to_string() + " " + p.0.to_string() + p.1 + q;
}
`, i)
	}
	fmt.Fprintf(&b, "function main(): i32 {\n  let c = cell_new(0);\n  for i in 0..%d { print(run0(pick(i), i, c)); print(run1(pick(i), i, c)); }\n  print(c.get());\n  return 0;\n}\n", arms)
	return b.String()
}

func dynMethodsWant(arms int) string {
	var b strings.Builder
	for i := range arms {
		option := "-"
		if i%2 == 1 {
			option = fmt.Sprintf("v%d?", i)
		}
		line := fmt.Sprintf("%d %d v%dz %g %dv%d!%s\n", 6+i, 5000000007+i, i, 1.5+float64(i), 2*i, i, option)
		b.WriteString(line + line)
	}
	fmt.Fprintf(&b, "%d\n", arms*(arms-1))
	return b.String()
}

// Eight arms stay inline at each call. Nine arms go to a dispatcher.
func TestSelfHostDynDispatcherKeepsEachResult(t *testing.T) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		for _, arms := range []int{8, 9, 30} {
			t.Run(fmt.Sprintf("%s/%d", target, arms), func(t *testing.T) {
				t.Parallel()
				stdout, stderr := runLeakChecked(t, target, dynMethodsOfEachKind(arms))
				if want := dynMethodsWant(arms); stdout != want {
					t.Errorf("stdout is %q, want %q", stdout, want)
				}
				if !strings.Contains(stderr, "live_bytes=0") {
					t.Errorf("the program leaks:\n%s", stderr)
				}
			})
		}
	}
}

// The tests of a dyn call must grow with the count of the types, not with the
// product of the types and the call sites.
func TestSelfHostDynCallTestsGrowLinearly(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	tests := func(types int) int {
		var b strings.Builder
		b.WriteString("trait Shape { function (self: Self) size(): i32; }\n")
		for i := range types {
			fmt.Fprintf(&b, "struct S%[1]d { xs: i32[] }\nimpl Shape for S%[1]d { function (self: S%[1]d) size(): i32 { return self.xs.len() + %[1]d; } }\n", i)
			fmt.Fprintf(&b, "@noinline\nfunction g%d(v: dyn Shape): i32 { return v.size(); }\n", i)
		}
		b.WriteString("function main(): i32 {\n  let t = 0;\n")
		for i := range types {
			fmt.Fprintf(&b, "  t = t + g%[1]d(S%[1]d { xs: [t] });\n", i)
		}
		b.WriteString("  print(t);\n  return 0;\n}\n")
		src := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		out := src + ".s"
		cmd := exec.Command(cli, "-target", "x86-64-linux", "-emit", "asm", "-o", out, src, stdlib)
		if text, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("compile of %d: %v\n%s", types, err, text)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return bytes.Count(asm, []byte("jne "))
	}
	none, short, long := tests(1), tests(20), tests(80)
	t.Logf("1 type: %d branches, 20 types: %d, 80 types: %d", none, short, long)
	if long-none > 6*(short-none) {
		t.Errorf("20 types add %d branches and 80 types add %d: the code grows faster than the count", short-none, long-none)
	}
}

// A call with many tags finds the arm of a struct or of an enum by the shape
// tag, and tests the arms of primitives and of field-less enums after that. `inline` sets one call site, which
// keeps the arms at the call. `gap` is the number of structs with no arm
// between two arms: a large gap makes a search in place of a table.
func dynMixedReceivers(structs, gap int, inline bool) (string, string) {
	var b, want strings.Builder
	b.WriteString("import \"std/i32\";\ntrait N { function (self: Self) told(k: i32): string; }\n")
	b.WriteString("enum Flat { FA, FB }\nimpl N for Flat { function (self: Flat) told(k: i32): string { return match (self) { FA => \"fa\", FB => \"fb\" } + k.to_string(); } }\n")
	b.WriteString("enum Full { Text(string), Pair(i32, i32) }\nimpl N for Full { function (self: Full) told(k: i32): string { return match (self) { Text(t) => t, Pair(a, c) => (a + c).to_string() } + k.to_string(); } }\n")
	b.WriteString("impl N for i32 { function (self: i32) told(k: i32): string { return (self * k).to_string(); } }\n")
	b.WriteString("impl N for string { function (self: string) told(k: i32): string { return self + k.to_string(); } }\n")
	for i := range structs {
		for g := range gap {
			fmt.Fprintf(&b, "struct G%[1]d_%[2]d { s: string }\nfunction g%[1]d_%[2]d(): i32 { return G%[1]d_%[2]d { s: \"g\" }.s.len(); }\n", i, g)
		}
		fmt.Fprintf(&b, "struct S%[1]d { s: string }\nimpl N for S%[1]d { function (self: S%[1]d) told(k: i32): string { return self.s + \"/%[1]d/\" + k.to_string(); } }\n", i)
	}
	b.WriteString("function main(): i32 {\n  let all: (dyn N)[] = [];\n  all = all.append(FA);\n  all = all.append(7);\n  all = all.append(Text(\"t\"));\n")
	want.WriteString("fa3\n21\nt3\n")
	for i := range structs {
		fmt.Fprintf(&b, "  all = all.append(S%[1]d { s: \"s\" + %[1]d.to_string() });\n", i)
		fmt.Fprintf(&want, "s%[1]d/%[1]d/3\n", i)
	}
	b.WriteString("  all = all.append(Pair(4, 5));\n  all = all.append(\"w\");\n  all = all.append(FB);\n")
	want.WriteString("93\nw3\nfb3\n")
	b.WriteString("  for v in all { print(v.told(3)); }\n")
	if !inline {
		b.WriteString("  print(all[1].told(5));\n")
		want.WriteString("35\n")
	}
	b.WriteString("  let t = 0;\n")
	for i := range structs {
		for g := range gap {
			fmt.Fprintf(&b, "  t += g%d_%d();\n", i, g)
		}
	}
	b.WriteString("  print(t);\n  return 0;\n}\n")
	fmt.Fprintf(&want, "%d\n", structs*gap)
	return b.String(), want.String()
}

func TestSelfHostDynSearchKeepsEachReceiver(t *testing.T) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		for _, structs := range []int{4, 5, 30} {
			for _, gap := range []int{0, 1, 4} {
				for _, inline := range []bool{true, false} {
					t.Run(fmt.Sprintf("%s/%d/gap=%d/inline=%v", target, structs, gap, inline), func(t *testing.T) {
						t.Parallel()
						src, want := dynMixedReceivers(structs, gap, inline)
						stdout, stderr := runLeakChecked(t, target, src)
						if stdout != want {
							t.Errorf("stdout is %q, want %q", stdout, want)
						}
						if !strings.Contains(stderr, "live_bytes=0") {
							t.Errorf("the program leaks:\n%s", stderr)
						}
					})
				}
			}
		}
	}
}

// One dyn call has the same number of tests for each count of types.
func TestSelfHostDynCallHasOneTable(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	tests := func(types int, enums bool) int {
		var b strings.Builder
		b.WriteString("trait Shape { function (self: Self) size(): i32; }\n")
		for i := range types {
			if enums {
				// A method that gives only a constant needs no jump table.
				fmt.Fprintf(&b, "enum S%[1]d { A%[1]d(i32), B%[1]d(i32) }\nimpl Shape for S%[1]d { function (self: S%[1]d) size(): i32 { return match (self) { A%[1]d(n) => n * %[1]d, B%[1]d(n) => n - %[1]d }; } }\n", i)
			} else {
				fmt.Fprintf(&b, "struct S%[1]d { v: i32 }\nimpl Shape for S%[1]d { function (self: S%[1]d) size(): i32 { return self.v * %[1]d; } }\n", i)
			}
		}
		b.WriteString("@noinline\nfunction g(v: dyn Shape): i32 { return v.size(); }\nfunction main(): i32 {\n  let t = 0;\n")
		for i := range types {
			if enums {
				fmt.Fprintf(&b, "  t = t + g(A%[1]d(t)) + g(B%[1]d(t));\n", i)
			} else {
				fmt.Fprintf(&b, "  t = t + g(S%d { v: t });\n", i)
			}
		}
		b.WriteString("  print(t);\n  return 0;\n}\n")
		src := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		out := src + ".s"
		cmd := exec.Command(cli, "-target", "x86-64-linux", "-emit", "asm", "-o", out, src, stdlib)
		if text, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("compile of %d: %v\n%s", types, err, text)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		_, body, found := bytes.Cut(asm, []byte("\n__fn_g:\n"))
		if !found {
			t.Fatal("the assembly has no function g")
		}
		body, _, _ = bytes.Cut(body, []byte(".cfi_endproc"))
		return bytes.Count(body, []byte("cmpl $"))
	}
	for _, enums := range []bool{false, true} {
		short, long := tests(10, enums), tests(80, enums)
		if short == 0 || short != long {
			t.Errorf("enums=%v: a call has %d tests for 10 types and %d for 80 types, want one equal count", enums, short, long)
		}
	}
}

// Each variant of an enum goes to the arm of its enum.
func TestSelfHostDynCallFindsEachEnum(t *testing.T) {
	var b, want strings.Builder
	b.WriteString("trait N { function (self: Self) told(k: i32): string; }\n")
	const enums, variants = 6, 5
	for e := range enums {
		fmt.Fprintf(&b, "enum E%d { Bare%[1]d", e)
		for v := range variants {
			fmt.Fprintf(&b, ", V%dx%d(i32, string)", e, v)
		}
		fmt.Fprintf(&b, " }\nimpl N for E%[1]d { function (self: E%[1]d) told(k: i32): string { return match (self) { Bare%[1]d => \"bare%[1]d\"", e)
		for v := range variants {
			fmt.Fprintf(&b, ", V%[1]dx%[2]d(n, s) => \"%[1]d.%[2]d.\" + (n + k).to_string() + s", e, v)
		}
		b.WriteString(" }; } }\n")
	}
	b.WriteString("function main(): i32 {\n  let all: (dyn N)[] = [];\n")
	for v := range variants {
		for e := range enums {
			fmt.Fprintf(&b, "  all = all.append(V%dx%d(%d, \"s\" + all.len().to_string()));\n", e, v, v*10)
			fmt.Fprintf(&want, "%d.%d.%ds%d\n", e, v, v*10+3, v*enums+e)
		}
	}
	for e := range enums {
		fmt.Fprintf(&b, "  all = all.append(Bare%d);\n", e)
		fmt.Fprintf(&want, "bare%d\n", e)
	}
	b.WriteString("  for v in all { print(v.told(3)); }\n  return 0;\n}\n")
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			stdout, stderr := runLeakChecked(t, target, b.String())
			if stdout != want.String() {
				t.Errorf("stdout is %q, want %q", stdout, want.String())
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("the program leaks:\n%s", stderr)
			}
		})
	}
}
