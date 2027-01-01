package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const stackChainSrc = `import "std/process";

@noinline
function leaf(n: i64): i64 {
  return n * 3i64 + 1i64;
}

@noinline
function middle(n: i64): i64 {
  let a = leaf(n);
  let b = leaf(n + 1i64);
  let c = leaf(n + 2i64);
  return a * b + b * c + n;
}

function main(): i32 {
  return middle(process.arguments().len() as i64) as i32 & 1;
}
`

const stackCycleSrc = `import "std/process";

@noinline
function even(n: i64): i64 {
  if (n == 0i64) {
    return 1i64;
  }
  return odd(n - 1i64) + n;
}

@noinline
function odd(n: i64): i64 {
  if (n == 0i64) {
    return 0i64;
  }
  return even(n - 1i64) * n;
}

function main(): i32 {
  return even(process.arguments().len() as i64) as i32 & 1;
}
`

const stackHandlerSrc = `@noinline
@norc
function scale(n: i64): i64 {
  return n * 3i64 + 1i64;
}

@interrupt("SLOT")
function on_irq(): () {
  unsafe {
    __store_i64(4096 as usize, scale(__load_i64(4096 as usize)) + scale(5i64));
  }
}

function main(): i32 {
  return 0;
}
`

// A call through a function value and a call through a dyn reach the function
// with the largest frame.
const stackPointerSrc = `import "std/process";

trait Shape { function (s: Self) area(n: i64): i64; }

struct Small { w: i64 }

struct Large { w: i64 }

impl Shape for Small {
  function (s: Self) area(n: i64): i64 {
    return s.w * n;
  }
}

impl Shape for Large {
  function (s: Self) area(n: i64): i64 {
    return deep_shape(s.w) * deep_shape(n);
  }
}

@noinline
function deep_shape(n: i64): i64 {
  return n * 7i64;
}

@noinline
function deep_value(n: i64): i64 {
  return n * 9i64;
}

function apply(fs: ((i64) => i64)[], n: i64): i64 {
  let t = n;
  for f in fs {
    t = f(t);
  }
  return t;
}

function main(): i32 {
  let n = process.arguments().len() as i64;
  let shapes: (dyn Shape)[] = [Small { w: n }, Large { w: n }];
  let t = apply([(x: i64): i64 => x + n, (x: i64): i64 => deep_value(x) * deep_value(n)], n);
  for s in shapes {
    t += s.area(n);
  }
  return t as i32 & 1;
}
`

type stackReport struct {
	stdout, stderr string
	ok             bool
}

func runStackReport(t *testing.T, cli *selfHostCLI, target, src string, flags ...string) stackReport {
	t.Helper()
	path := filepath.Join(t.TempDir(), "in.fern")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	args := append([]string{"-target", target, "-stack-report"}, flags...)
	cmd := runX86_64Bin(cli.runner, cli.bin, append(args, path, cli.stdlib)...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stackReport{stdout.String(), stderr.String(), err == nil}
}

// root returns the bytes and the path of a root.
func (r stackReport) root(t *testing.T, name string) (int, []string) {
	t.Helper()
	m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `: (\d+) bytes\n((?: +\d+  .*\n)*)`).FindStringSubmatch(r.stdout)
	if m == nil {
		t.Fatalf("no bytes for the root %q in:\n%s%s", name, r.stdout, r.stderr)
	}
	total, _ := strconv.Atoi(m[1])
	var path []string
	sum := 0
	for _, line := range strings.Split(strings.TrimSpace(m[2]), "\n") {
		f := strings.Fields(line)
		n, err := strconv.Atoi(f[0])
		if err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		sum += n
		path = append(path, strings.Join(f[1:], " "))
	}
	if sum > total {
		t.Errorf("the path of %q has %d bytes, more than its %d:\n%s", name, sum, total, r.stdout)
	}
	return total, path
}

func TestSelfHostStackReport(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-darwin"} {
		t.Run(target, func(t *testing.T) {
			r := runStackReport(t, cli, target, stackChainSrc)
			total, _ := r.root(t, "_start")
			if !r.ok || r.stderr != "" {
				t.Fatalf("the report failed: %s", r.stderr)
			}
			if total < 32 || total > 4096 {
				t.Errorf("the bound is %d bytes", total)
			}
			if r := runStackReport(t, cli, target, stackChainSrc, "-stack-limit", "64K"); !r.ok {
				t.Errorf("a stack of 64K refused: %s", r.stderr)
			}
			r = runStackReport(t, cli, target, stackChainSrc, "-stack-limit", "16")
			if want := "_start needs " + strconv.Itoa(total) + " bytes, and the stack has 16"; r.ok || !strings.Contains(r.stderr, want) {
				t.Errorf("a stack of 16 bytes: ok %v, want %q in:\n%s", r.ok, want, r.stderr)
			}

			r = runStackReport(t, cli, target, stackPointerSrc)
			if !r.ok || !regexp.MustCompile(`_start: \d+ bytes`).MatchString(r.stdout) {
				t.Errorf("a program with function values: %s%s", r.stdout, r.stderr)
			}
		})
	}
	r := runStackReport(t, cli, "wasm32-wasi", stackChainSrc)
	if r.ok || !strings.Contains(r.stderr, "-stack-report reads the code of a native target") {
		t.Errorf("wasm32-wasi: ok %v:\n%s", r.ok, r.stderr)
	}
}

func TestSelfHostStackReportCycle(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const refused = "these functions call each other, and no line of -stack-bounds has them: even odd"
	bounds := func(text string) string {
		path := filepath.Join(t.TempDir(), "bounds")
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		r := runStackReport(t, cli, target, stackCycleSrc)
		if !r.ok || !strings.Contains(r.stdout, "_start: no bound\n") || !strings.Contains(r.stderr, refused) {
			t.Errorf("%s: the report: ok %v:\n%s%s", target, r.ok, r.stdout, r.stderr)
		}
		if r := runStackReport(t, cli, target, stackCycleSrc, "-stack-limit", "64K"); r.ok || !strings.Contains(r.stderr, refused) {
			t.Errorf("%s: a cycle with no bound passed the check: %s", target, r.stderr)
		}
		if r := runStackReport(t, cli, target, stackCycleSrc, "-stack-bounds", bounds("9 even # odd is not in the line\n")); r.ok || !strings.Contains(r.stderr, refused) {
			t.Errorf("%s: a line with one of the two functions passed the check: %s", target, r.stderr)
		}
		at := func(calls string) int {
			r := runStackReport(t, cli, target, stackCycleSrc, "-stack-limit", "1M", "-stack-bounds", bounds("# n is the number of arguments\n"+calls+" even odd\n"))
			if !r.ok {
				t.Fatalf("%s: a cycle with a bound refused: %s", target, r.stderr)
			}
			total, _ := r.root(t, "_start")
			return total
		}
		// The recursion is the deepest path only with many calls.
		one, two, three := at("100"), at("200"), at("300")
		if two-one < 1600 || three-two != two-one {
			t.Errorf("%s: 100, 200 and 300 calls need %d, %d and %d bytes", target, one, two, three)
		}
		if r := runStackReport(t, cli, target, stackCycleSrc, "-stack-bounds", bounds("even odd\n")); r.ok || !strings.Contains(r.stderr, "needs a number of calls") {
			t.Errorf("%s: a line with no number: %s", target, r.stderr)
		}
	}
}

func TestSelfHostStackReportInterrupt(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, c := range []struct {
		target, ram, slot, trampoline string
		saved                         int
	}{
		{"arm64-kernel", kernelRAM, "irq", "__fern_vector_irq", 576},
		{"x86-64-kernel", "1M,64M", "33", "__fern_vector_33", 9*8 + 512},
	} {
		src := strings.ReplaceAll(stackHandlerSrc, "SLOT", c.slot)
		r := runStackReport(t, cli, c.target, src, "-ram", c.ram)
		total, path := r.root(t, "interrupt handler "+c.trampoline)
		if !r.ok || total < c.saved || total > c.saved+512 {
			t.Errorf("%s: the handler needs %d bytes, and its trampoline saves %d", c.target, total, c.saved)
		}
		if len(path) < 2 || path[0] != c.trampoline || path[1] != "on_irq" {
			t.Errorf("%s: the path of the handler is %v", c.target, path)
		}
		start, _ := r.root(t, "_start")
		r = runStackReport(t, cli, c.target, src, "-ram", c.ram, "-stack-limit", "64")
		if want := "_start needs " + strconv.Itoa(start+total) + " bytes with the interrupt handlers, and the stack has 64"; r.ok || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: ok %v, want %q in:\n%s", c.target, r.ok, want, r.stderr)
		}
	}
}
