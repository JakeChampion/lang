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
