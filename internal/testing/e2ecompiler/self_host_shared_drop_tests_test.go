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

// closuresOfOneType has `count` closures of one function type. Each closure
// captures an array, and main drops each closure.
func closuresOfOneType(count int) string {
	var b strings.Builder
	for i := range count {
		fmt.Fprintf(&b, "function g%d(f: (i32) => i32): i32 { return f(%d); }\n", i, i)
	}
	b.WriteString("function main(): i32 {\n  let t = 0;\n")
	for i := range count {
		fmt.Fprintf(&b, "  let k%d = [t, %d];\n  t = t + g%d((x: i32): i32 => x + k%d.len());\n", i, i, i, i)
	}
	b.WriteString("  print(t);\n  return 0;\n}\n")
	return b.String()
}

// dynsOfOneType has `count` structs that one dyn type can hold, and a string
// that it can hold. Each of `count` functions drops an array of the dyn type.
func dynsOfOneType(count int) string {
	var b strings.Builder
	b.WriteString("trait Shape { function (self: Self) size(): i32; }\n")
	b.WriteString("impl Shape for string { function (self: string) size(): i32 { return self.len(); } }\n")
	for i := range count {
		fmt.Fprintf(&b, "struct S%d { xs: i32[] }\n", i)
		fmt.Fprintf(&b, "impl Shape for S%d { function (self: S%d) size(): i32 { return self.xs.len() + %d; } }\n", i, i, i)
	}
	b.WriteString("function pick(k: i32): dyn Shape {\n")
	for i := range count {
		fmt.Fprintf(&b, "  if (k == %d) { return S%d { xs: [k] }; }\n", i, i)
	}
	b.WriteString("  return \"n\" + k.to_string();\n}\n")
	for i := range count {
		fmt.Fprintf(&b, "@noinline\nfunction h%d(k: i32): i32 { let v = [pick(k), pick(k + 1)]; return v[0].size() + v.len(); }\n", i)
	}
	b.WriteString("function main(): i32 {\n  let t = 0;\n")
	for i := range count {
		fmt.Fprintf(&b, "  t = t + h%d(%d);\n", i, i)
	}
	b.WriteString("  print(t);\n  return 0;\n}\n")
	return b.String()
}

// ownAndLentClosures has two function types that differ only in the `own` of
// the parameter. Each type has its own closures, and so its own drop helper.
func ownAndLentClosures() string {
	var b strings.Builder
	b.WriteString(`struct Box { xs: i32[] }
function lend(f: (Box) => i32, b: Box): i32 { return f(b); }
function take(f: (own Box) => i32, own b: Box): i32 { return f(b); }
function round(i: i32): i32 {
  let a = [i, 1];
  let t = 0;
`)
	for i := range 6 {
		fmt.Fprintf(&b, "  t = t + lend((b: Box): i32 => a.len() + b.xs.len() + %d, Box { xs: [i] });\n", i)
		fmt.Fprintf(&b, "  t = t + take((own b: Box): i32 => a.len() + b.xs.len() + %d, Box { xs: [i] });\n", i)
	}
	b.WriteString("  return t;\n}\nfunction main(): i32 {\n  let t = 0;\n  for i in 0..10 { t = t + round(i); }\n  print(t);\n  return 0;\n}\n")
	return b.String()
}

// runLeakChecked runs `src` on `target` and gives its stdout and its stderr,
// which has the leak census.
func runLeakChecked(t *testing.T, target, src string) (string, string) {
	t.Helper()
	bin := e2eharness.CompileSelfHostSource(t, target, src, []string{"FERN_LEAKCHECK=1"})
	var cmd *exec.Cmd
	switch target {
	case e2eharness.TargetWasm32Wasi:
		cmd = e2eharness.RunWasmCore(t, bin)
	case e2eharness.TargetArm64Linux:
		_, qemu := arm64Tooling(t)
		cmd = runArm64Bin(qemu, bin)
	default:
		cmd = runX86_64Bin(x86_64Runner(t), bin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("run: %v\n%s", err, stderr.String())
	}
	return stdout.String(), stderr.String()
}

func TestSelfHostSharedDropTestsLeakNothing(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"closures-inline", closuresOfOneType(4), "14\n"},
		{"closures-helper", closuresOfOneType(5), "20\n"},
		// The certifier refused `main` when each drop site had each test.
		{"closures-200", closuresOfOneType(200), "20300\n"},
		{"dyn-inline", dynsOfOneType(3), "12\n"},
		{"dyn-helper", dynsOfOneType(12), "102\n"},
		{"own-and-lent", ownAndLentClosures(), "660\n"},
	}
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		for _, tc := range cases {
			t.Run(target+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				stdout, stderr := runLeakChecked(t, target, tc.src)
				if stdout != tc.want {
					t.Errorf("stdout is %q, want %q", stdout, tc.want)
				}
				if !strings.Contains(stderr, "live_bytes=0") {
					t.Errorf("the program leaks:\n%s", stderr)
				}
			})
		}
	}
}

// The code of a program must grow with the count of its closures or of the
// types that a dyn type can hold, not with the square of the count.
func TestSelfHostSharedDropTestsGrowLinearly(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	for name, program := range map[string]func(int) string{"closures": closuresOfOneType, "dyn": dynsOfOneType} {
		t.Run(name, func(t *testing.T) {
			lines := func(count int) int {
				src := filepath.Join(t.TempDir(), "main.fern")
				if err := os.WriteFile(src, []byte(program(count)), 0o644); err != nil {
					t.Fatal(err)
				}
				out := src + ".s"
				cmd := exec.Command(cli, "-target", "x86-64-linux", "-emit", "asm", "-o", out, src, stdlib)
				if text, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("compile of %d: %v\n%s", count, err, text)
				}
				asm, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				return bytes.Count(asm, []byte("sem_drop_"))
			}
			short, long := lines(20), lines(80)
			t.Logf("20 items: %d references to drop helpers, 80 items: %d", short, long)
			if long > 6*short {
				t.Errorf("20 items give %d references to drop helpers and 80 items give %d: the code grows faster than the count", short, long)
			}
		})
	}
}
