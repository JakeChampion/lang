package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const dwarfEntrySrc = `import "std/process";

struct Point { x: i32, y: i32 }
@noinline function sum(p: Point, k: i32): i32 { return p.x + p.y + k; }
@noinline function total(p: Point): i32 {
  let t = p.x * p.y;
  return t;
}
function main(): i32 {
  let n = process.arguments().len();
  return sum(Point { x: n, y: n + 1 }, n) + total(Point { x: n, y: 2 });
}
`

// TestSelfHostDWARFFunctionEntry checks that the line program has a row at
// the symbol start of each function, with the line of its declaration. A
// caller enters at the register entry, after the stack-argument entry, so
// without that row GDB puts a breakpoint by name where no call reaches (#19813).
func TestSelfHostDWARFFunctionEntry(t *testing.T) {
	cli := newStrictCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "entry.fern")
	if err := os.WriteFile(src, []byte(dwarfEntrySrc), 0o644); err != nil {
		t.Fatal(err)
	}
	decls := map[string]int{"sum": 4, "total": 5, "main": 9}
	bins := map[string]string{}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			out := filepath.Join(dir, "entry-"+target)
			if o, err := runX86_64Bin(cli.runner, cli.bin, "-g", "-target", target, "-o", out, src, cli.stdlib).CombinedOutput(); err != nil {
				t.Fatalf("-g build: %v\n%s", err, o)
			}
			bins[target] = out
			subs, rows := dwarfSubprograms(t, out)
			for name, line := range decls {
				in := rowsIn(t, subs, rows, name)
				if len(in) == 0 || in[0].Address != subs[name][0] || in[0].Line != line {
					t.Errorf("%s: want the first row at the symbol start %#x with line %d, got %v", name, subs[name][0], line, in)
				}
				body := false
				for _, le := range in {
					body = body || le.Line > line
				}
				if name != "sum" && !body {
					t.Errorf("%s: no row for the body after the declaration row: %v", name, in)
				}
			}
		})
	}

	gdb, err := exec.LookPath("gdb")
	if err != nil || runtime.GOARCH != "amd64" || bins["x86-64-linux"] == "" {
		t.Skip("gdb on an amd64 host runs the x86-64 binary; none here")
	}
	o, err := exec.Command(gdb, "-batch", "-ex", "break sum", "-ex", "break total", "-ex", "run", "-ex", "continue", bins["x86-64-linux"]).CombinedOutput()
	if err != nil {
		t.Fatalf("gdb: %v\n%s", err, o)
	}
	for _, want := range []string{"Breakpoint 1, sum (", "entry.fern:4", "Breakpoint 2, total (", "6\t  let t = p.x * p.y;"} {
		if !strings.Contains(string(o), want) {
			t.Errorf("gdb output has no %q\n%s", want, o)
		}
	}
}
