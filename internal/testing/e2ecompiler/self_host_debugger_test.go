package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The functions of this program push and pop in the ways that the code
// generator has: callee saves, a frame record, outgoing arguments on the stack,
// string and array growth, boxes, and release helpers.
const unwindWalkSrc = `import "std/process";
struct P { a: i32, b: i32, c: i32 }
@noinline function leaf(a: i32, b: i32): i32 { a * b + 3 }
@noinline function many(a: i32, b: i32, c: i32, d: i32, e: i32, f: i32, g: i32, h: i32): i32 {
  let x = leaf(a, b);
  let y = leaf(c, d);
  let z = leaf(e, f);
  x * y + z * g + h + leaf(x, y)
}
@noinline function text(n: i32): string {
  let out = "";
  for i in 0..n {
    out = out + i.to_string() + ",";
  }
  out
}
@noinline function rec(n: i32): i32 { if n == 0 { many(1, 2, 3, 4, 5, 6, 7, 8) } else { rec(n - 1) + n } }
@noinline function boxes(n: i32): P[] {
  let out: P[] = [];
  for i in 0..n {
    out = out.append(P { a: i, b: i + 1, c: i + 2 });
  }
  out
}
function main(): i32 {
  let n = process.arguments().len() + 2;
  print(text(n));
  let xs = boxes(n);
  xs[n - 1].a + rec(n) % 7
}
`

const unwindAbortSrc = `@noinline function f(xs: i32[], i: i32): i32 { xs[i] + 1 }
@noinline function g(xs: i32[]): i32 {
  let r = f(xs, 7);
  print(r.to_string());
  r
}
function main(): i32 { g([1, 2]) }
`

// TestSelfHostUnwindsAtEachInstruction steps through a whole program and asks
// gdb for the stack at each instruction. gdb reads .debug_frame and .eh_frame
// alone for it, so a push with no row gives a wrong frame.
func TestSelfHostUnwindsAtEachInstruction(t *testing.T) {
	gdb, target := e2eharness.GDB(t)
	cli := newStrictCLI(t)
	script, err := filepath.Abs("testdata/debugger/unwind_walk.py")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, src string
		steps     int
	}{
		{"calls", unwindWalkSrc, 1000},
		{"abort", unwindAbortSrc, 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, bin := filepath.Join(dir, tc.name+".fern"), filepath.Join(dir, tc.name)
			if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			if o, err := runX86_64Bin(cli.runner, cli.bin, "-g", "-target", target, "-o", bin, src, cli.stdlib).CombinedOutput(); err != nil {
				t.Fatalf("-g build: %v\n%s", err, o)
			}
			cmd := exec.Command(gdb, "-nx", "-batch", "-x", script, bin)
			cmd.Env = append(os.Environ(), "FERN_WALK_STEPS=20000")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("gdb: %v\n%s", err, out)
			}
			m := regexp.MustCompile(`walked (\d+) steps through \d+ functions`).FindSubmatch(out)
			if m == nil {
				t.Fatalf("the walk has no result\n%s", out)
			}
			if steps, _ := strconv.Atoi(string(m[1])); steps < tc.steps {
				t.Errorf("the walk ended after %d steps, want %d or more", steps, tc.steps)
			}
			t.Logf("%s", m[0])
			wrong := regexp.MustCompile(`(?m)^wrong at .*$`).FindAllString(string(out), -1)
			if len(wrong) > 0 {
				t.Errorf("%d instructions have a wrong frame:\n%s", len(wrong), strings.Join(wrong[:min(len(wrong), 20)], "\n"))
			}
		})
	}
}

// TestSelfHostGDBShowsEachType has gdb show a value of each kind of type, with
// the script that the repository has for it.
func TestSelfHostGDBShowsEachType(t *testing.T) {
	gdb, target := e2eharness.GDB(t)
	cli := newStrictCLI(t)
	e2eharness.ValuesInGDB(t, gdb, func(t *testing.T, src, out string) {
		if o, err := runX86_64Bin(cli.runner, cli.bin, "-g", "-target", target, "-o", out, src, cli.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("-g build: %v\n%s", err, o)
		}
	})
}

// TestSelfHostGDBFollowsMovedValues stops before and after the frame of a
// function that makes its frame late, and after an instruction that computes two
// variables. gdb must show the value of each, or no value for the variable that
// has no register.
func TestSelfHostGDBFollowsMovedValues(t *testing.T) {
	gdb, target := e2eharness.GDB(t)
	cli := newStrictCLI(t)
	for _, tc := range []struct {
		name, src string
		stops     []int
		want      []string
	}{
		{"early-exit", earlyExitSrc, []int{9, 13}, []string{
			`x = 5\ny = 5\n`, `x = 6\ny = 8\nr = 6\nq = 8\n`,
		}},
		{"index-sum", indexSumSrc, []int{8}, []string{
			`x = 1\ny = 0\n(?:.*\n)*?less = 0\n`, `x = 2\ny = 0\n(?:.*\n)*?less = 1\n`,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, bin := filepath.Join(dir, "main.fern"), filepath.Join(dir, "main")
			if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			if o, err := runX86_64Bin(cli.runner, cli.bin, "-g", "-target", target, "-o", bin, src, cli.stdlib).CombinedOutput(); err != nil {
				t.Fatalf("-g build: %v\n%s", err, o)
			}
			args := []string{"-nx", "-batch"}
			for _, line := range tc.stops {
				args = append(args, "-ex", fmt.Sprintf("break main.fern:%d", line))
			}
			args = append(args, "-ex", "run")
			for i := range tc.want {
				if i > 0 {
					args = append(args, "-ex", "continue")
				}
				args = append(args, "-ex", fmt.Sprintf("echo stop %d\\n", i), "-ex", "info args", "-ex", "info locals")
			}
			out, err := exec.Command(gdb, append(args, bin)...).CombinedOutput()
			if err != nil {
				t.Fatalf("gdb: %v\n%s", err, out)
			}
			stops := regexp.MustCompile(`(?m)^stop \d+\n`).Split(string(out), -1)[1:]
			for i, want := range tc.want {
				if i >= len(stops) || !regexp.MustCompile(want).MatchString(stops[i]) {
					t.Errorf("stop %d does not match %q\n%s", i, want, out)
				}
			}
			if wrong := regexp.MustCompile(`(?m)^sum = [-\d].*$`).FindAllString(string(out), -1); len(wrong) > 0 {
				t.Errorf("gdb shows %q for a variable with no register\n%s", wrong, out)
			}
		})
	}
}

// TestSelfHostDWARFVerifies builds each program of the conformance corpus with
// -g, for one of the three native targets in turn, and gives the image to the
// verifier of LLVM. A warning is a failure.
func TestSelfHostDWARFVerifies(t *testing.T) {
	dwarfdump := e2eharness.LLVMDwarfdump(t)
	cli := newStrictCLI(t)
	cases, err := filepath.Glob(langSrcAbs(t, "conformance/cases") + "/*/main.fern")
	if err != nil || len(cases) < 1000 {
		t.Fatalf("found %d conformance cases: %v", len(cases), err)
	}
	targets := []string{"x86-64-linux", "arm64-linux", "arm64-darwin"}
	dir := t.TempDir()
	work := make(chan int)
	var group sync.WaitGroup
	var lock sync.Mutex
	verified := map[string]int{}
	for w := range 4 {
		group.Go(func() {
			out := filepath.Join(dir, fmt.Sprintf("image%d", w))
			for i := range work {
				target := targets[i%len(targets)]
				name := filepath.Base(filepath.Dir(cases[i]))
				if o, err := runX86_64Bin(cli.runner, cli.bin, "-g", "-target", target, "-o", out, cases[i], cli.stdlib).CombinedOutput(); err != nil {
					t.Errorf("%s for %s: -g build: %v\n%s", name, target, err, o)
					continue
				}
				o, err := exec.Command(dwarfdump, "--verify", out).CombinedOutput()
				if err != nil || strings.Contains(string(o), "warning:") || !strings.Contains(string(o), "No errors.") {
					t.Errorf("%s for %s: %v\n%s", name, target, err, o)
				}
				lock.Lock()
				verified[target]++
				lock.Unlock()
			}
		})
	}
	for i, main := range cases {
		// A case that the compiler refuses has the message in expected.error,
		// or a name in diag_.
		_, err := os.Stat(filepath.Join(filepath.Dir(main), "expected.error"))
		if err != nil && !strings.HasPrefix(filepath.Base(filepath.Dir(main)), "diag_") {
			work <- i
		}
	}
	close(work)
	group.Wait()
	for _, target := range targets {
		if verified[target] < 300 {
			t.Errorf("verified %d images for %s, want 300 or more", verified[target], target)
		}
	}
	t.Logf("verified %v", verified)
}
