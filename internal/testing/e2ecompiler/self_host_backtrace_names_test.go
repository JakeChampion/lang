package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const backtraceNamesSrc = `import "std/array";
import "std/process";
import "./shop";
@noinline
function total(b: shop.Basket, n: i32): i32 { return b.price(n + 7) + n; }
function main(): i32 {
  let b = shop.Basket { prices: [3, 4] };
  let sums = [process.arguments().len()].map((n: i32): i32 => total(b, n) + 1);
  return sums[0] + 1;
}
`

const backtraceNamesShop = `pub struct Basket { prices: i32[] }
@noinline
pub function (b: Basket) price(i: i32): i32 { return at(b.prices, i) + 1; }
@noinline
function at(prices: i32[], i: i32): i32 { return prices[i]; }
`

// backtraceNames builds the program of two modules and gives its report and
// the names in the report, with "" for a line with no name.
func backtraceNames(t *testing.T, cli *selfHostCLI, target string, run func(bin string) *exec.Cmd, flags ...string) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"main.fern": backtraceNamesSrc, "shop.fern": backtraceNamesShop} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(dir, "prog")
	args := append(slices.Clone(flags), "-target", target, "-o", bin, filepath.Join(dir, "main.fern"), cli.stdlib)
	if out, err := runX86_64Bin(cli.runner, cli.bin, args...).CombinedOutput(); err != nil {
		t.Fatalf("self-host CLI %v: %v\n%s", args, err, out)
	}
	out, _ := run(bin).CombinedOutput()
	if !strings.HasPrefix(string(out), "fern: array index out of range\n") {
		t.Fatalf("not the report of an index out of range:\n%s", out)
	}
	var names []string
	for _, line := range abortFrameRe.FindAllStringSubmatch(string(out), -1) {
		names = append(names, line[2])
	}
	return string(out), names
}

// TestSelfHostBacktraceNames checks that a report names a method, a function
// of an imported module and a lambda as the source spells them, and that the
// switches which drop the names keep the rest of the report.
func TestSelfHostBacktraceNames(t *testing.T) {
	_, qemu := arm64Tooling(t)
	cli := buildSelfHostCLI(t)
	runs := map[string]func(bin string) *exec.Cmd{
		"x86-64-linux": func(bin string) *exec.Cmd { return runX86_64Bin(cli.runner, bin) },
		"arm64-linux":  func(bin string) *exec.Cmd { return runArm64Bin(qemu, bin) },
	}
	for target, run := range runs {
		t.Run(target, func(t *testing.T) {
			report, names := backtraceNames(t, cli, target, run)
			want := []string{"shop.at", "shop.Basket.price", "total"}
			if len(names) <= len(want) || !slices.Equal(names[:len(want)], want) || !slices.Contains(names, "main") {
				t.Fatalf("names %q, want %q, then main below the map:\n%s", names, want, report)
			}
			if last := names[len(names)-1]; last != "" {
				t.Errorf("the startup code has the name %q:\n%s", last, report)
			}
		})
		t.Run(target+"/size", func(t *testing.T) {
			if report, names := backtraceNames(t, cli, target, run, "-size", "-backtrace"); len(names) == 0 || slices.ContainsFunc(names, func(n string) bool { return n != "" }) {
				t.Errorf("-size keeps names %q:\n%s", names, report)
			}
		})
		t.Run(target+"/off", func(t *testing.T) {
			if report, names := backtraceNames(t, cli, target, run, "-backtrace=false"); len(names) != 0 {
				t.Errorf("-backtrace=false has frames:\n%s", report)
			}
		})
	}
}

// TestSelfHostBacktraceSplitFrame checks the walk out of a function that makes
// its frame on one path only. -g keeps the frame on each path, so the test
// reads the names and not the symbol table.
func TestSelfHostBacktraceSplitFrame(t *testing.T) {
	const src = `import "std/process";
@noinline function step(n: i64): i64 { return n * 3 + 1; }
@noinline function pick(xs: i32[], n: i32): i64 {
  if n == 0 { return 7; }
  let a = step(n as i64);
  let b = step(a);
  return step(b) + xs[n + 8] as i64 + a + b;
}
function main(): i32 { let xs = [1, 2, 3]; let n = process.arguments().len(); return (pick(xs, n - 1) + pick(xs, n)) as i32; }
`
	_, qemu := arm64Tooling(t)
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "split.fern")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target, push string
		run          func(bin string) *exec.Cmd
	}{
		{"x86-64-linux", "pushq", func(bin string) *exec.Cmd { return runX86_64Bin(cli.runner, bin) }},
		{"arm64-linux", "stp x29", func(bin string) *exec.Cmd { return runArm64Bin(qemu, bin) }},
	} {
		t.Run(tc.target, func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, path, tc.target))
			if err != nil {
				t.Fatal(err)
			}
			entry, _, _ := strings.Cut(asmFuncBody(t, string(asm), "__fn_pick.r"), "ret")
			if strings.Contains(entry, tc.push) {
				t.Fatalf("pick makes its frame on each path, so it does not test the split:\n%s", entry)
			}
			bin := filepath.Join(t.TempDir(), "split")
			if out, err := runX86_64Bin(cli.runner, cli.bin, "-target", tc.target, "-o", bin, path, cli.stdlib).CombinedOutput(); err != nil {
				t.Fatalf("self-host CLI: %v\n%s", err, out)
			}
			report, _ := tc.run(bin).CombinedOutput()
			var names []string
			for _, line := range abortFrameRe.FindAllStringSubmatch(string(report), -1) {
				names = append(names, line[2])
			}
			if want := []string{"pick", "main", ""}; len(names) < len(want) || !slices.Equal(names[:len(want)], want) {
				t.Errorf("names %q, want %q first:\n%s", names, want, report)
			}
		})
	}
}
