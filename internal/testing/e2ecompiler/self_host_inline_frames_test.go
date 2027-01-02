package e2ecompiler

import (
	"debug/dwarf"
	goelf "debug/elf"
	gomacho "debug/macho"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The inliner puts mix in step, and step in hot.
const inlineFramesSrc = `import "std/i64";
import "std/process";
function mix(x: i64, i: i32): i64 {
  return (x * 1664525 + 1013904223) ^ (i as i64);
}
function step(x: i64, i: i32): i64 {
  let y = mix(x, i);
  return mix(y, i + 1) + 3;
}
@noinline function hot(seed: i64): i64 {
  let x: i64 = seed;
  let i: i32 = 0;
  while (i < 300000000) {
    x = step(x, i);
    i = i + 1;
  }
  return x;
}
function main(): i32 { print(hot(process.arguments().len() as i64).to_string()); return 7; }
`

func TestSelfHostProfileInlinedFrames(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			bin := compileCPUProfile(t, cli, inlineFramesSrc, target, "cpu")
			run := runX86_64Bin(cli.runner, bin)
			if target == "arm64-linux" {
				_, qemu := arm64Tooling(t)
				run = runArm64Bin(qemu, bin)
			}
			_, folded := runCPUProfile(t, run, 7)
			rows := strings.Split(strings.TrimSpace(folded), "\n")[1:]
			mix, step := 0, 0
			for _, row := range rows {
				if strings.HasSuffix(row, ";__fn_main;__fn_hot;__fn_step;__fn_mix 1") {
					mix++
				}
				if strings.Contains(row, ";__fn_hot;__fn_step") {
					step++
				}
			}
			if len(rows) < 4 || mix*2 < len(rows) || step*4 < len(rows)*3 {
				t.Errorf("%d samples: %d in step and %d in mix, want at least three quarters and a half\n%s", len(rows), step, mix, folded)
			}
		})
	}

	file := filepath.Join(t.TempDir(), "cpu.pprof")
	bin := compilePprofProfile(t, cli, inlineFramesSrc, "x86-64-linux", "cpu-pprof", file)
	runCPUProfile(t, runX86_64Bin(cli.runner, bin), 7)
	for _, name := range []string{"__fn_mix (inline)", "__fn_step (inline)"} {
		if out := pprofOutput(t, file, "-top"); !strings.Contains(out, name) {
			t.Errorf("pprof does not list %s:\n%s", name, out)
		}
	}
}

// inlinedCalls gives "function > callee:line > callee:line" for each inlined
// call, where the line is the one of the call.
func inlinedCalls(t *testing.T, d *dwarf.Data) []string {
	t.Helper()
	names := map[dwarf.Offset]string{}
	var calls, path []string
	var open []bool
	r := d.Reader()
	for {
		e, err := r.Next()
		if err != nil {
			t.Fatalf("DWARF reader: %v", err)
		}
		if e == nil {
			break
		}
		if e.Tag == 0 {
			if open[len(open)-1] {
				path = path[:len(path)-1]
			}
			open = open[:len(open)-1]
			continue
		}
		part := ""
		switch e.Tag {
		case dwarf.TagSubprogram:
			part, _ = e.Val(dwarf.AttrName).(string)
			names[e.Offset] = part
		case dwarf.TagInlinedSubroutine:
			origin, _ := e.Val(dwarf.AttrAbstractOrigin).(dwarf.Offset)
			part = fmt.Sprintf("%s:%d", names[origin], e.Val(dwarf.AttrCallLine))
			calls = append(calls, strings.Join(append(path[:len(path):len(path)], part), " > "))
			if pcs, err := d.Ranges(e); err != nil || len(pcs) == 0 {
				t.Errorf("%s: no code: %v", part, err)
			}
		}
		if e.Children {
			open = append(open, part != "")
			if part != "" {
				path = append(path, part)
			}
		}
	}
	sort.Strings(calls)
	return calls
}

func TestSelfHostDWARFInlinedCalls(t *testing.T) {
	cli := newStrictCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "inline.fern")
	if err := os.WriteFile(src, []byte(inlineFramesSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	want := []string{"hot > step:14", "hot > step:14 > mix:7", "hot > step:14 > mix:8"}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-darwin"} {
		t.Run(target, func(t *testing.T) {
			out := filepath.Join(dir, "inline-"+target)
			if o, err := runX86_64Bin(cli.runner, cli.bin, "-g", "-target", target, "-o", out, src, cli.stdlib).CombinedOutput(); err != nil {
				t.Fatalf("-g build: %v\n%s", err, o)
			}
			var d *dwarf.Data
			if target == "arm64-darwin" {
				f, err := gomacho.Open(out)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				d, err = f.DWARF()
				if err != nil {
					t.Fatal(err)
				}
			} else {
				f, err := goelf.Open(out)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				d, err = f.DWARF()
				if err != nil {
					t.Fatal(err)
				}
			}
			var got []string
			for _, call := range inlinedCalls(t, d) {
				if strings.HasSuffix(call, ":0") {
					t.Errorf("%s: a call with no line", call)
				}
				if strings.HasPrefix(call, "hot > ") {
					got = append(got, call)
				}
			}
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("inlined calls of hot:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

// A pass that rewrites a function with a lambda or a generic call keeps the
// line of each statement.
func TestSelfHostDWARFLinesOfRewrittenStatements(t *testing.T) {
	cli := newStrictCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "lines.fern")
	prog := `import "std/process";

@noinline function twice[T](x: T, f: (T) => T): T { return f(f(x)); }
@noinline function note(n: i32): () { print("note"); }
function main(): i32 {
  let k = process.arguments().len();
  let y = twice(k, (v: i32): i32 => v + k);
  note(y);
  if (y > 100) {
    note(k);
  }
  return y;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "lines")
	if o, err := runX86_64Bin(cli.runner, cli.bin, "-g", "-target", "x86-64-linux", "-o", out, src, cli.stdlib).CombinedOutput(); err != nil {
		t.Fatalf("-g build: %v\n%s", err, o)
	}
	subs, rows := dwarfSubprograms(t, out)
	have := map[int]bool{}
	for _, row := range rowsIn(t, subs, rows, "main") {
		have[row.Line] = true
	}
	for _, line := range []int{6, 7, 8, 9, 10, 12} {
		if !have[line] {
			t.Errorf("main has no row for line %d: %v", line, have)
		}
	}
}

// The code of a lambda has the lines of the lambda, and the wrapper of a
// function value has the line of the function.
func TestSelfHostDWARFLinesOfLambda(t *testing.T) {
	cli := newStrictCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "lambda.fern")
	prog := `import "std/process";

@noinline function apply(f: (i32) => i32, n: i32): i32 { return f(n) + f(n + 1); }
@noinline function plain(x: i32): i32 { return x * 3; }
function main(): i32 {
  let k = process.arguments().len() as i32;
  let g = (x: i32): i32 => {
    let y = x * k;
    print(f"{y}");
    return y + 1;
  };
  return apply(g, k) + apply(plain, k);
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "lambda")
	if o, err := runX86_64Bin(cli.runner, cli.bin, "-g", "-target", "x86-64-linux", "-o", out, src, cli.stdlib).CombinedOutput(); err != nil {
		t.Fatalf("-g build: %v\n%s", err, o)
	}
	subs, rows := dwarfSubprograms(t, out)
	for name, lines := range map[string][]int{"main$clo0": {8, 9, 10}, "plain$wrap": {4}} {
		have := map[int]bool{}
		for _, row := range rowsIn(t, subs, rows, name) {
			have[row.Line] = true
		}
		for _, line := range lines {
			if !have[line] {
				t.Errorf("%s has no row for line %d: %v", name, line, have)
			}
		}
	}
}
