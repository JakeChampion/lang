package e2ecompiler

import (
	"debug/dwarf"
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// backtraceLinesSrc fails on a line that its argument count selects. `filler`
// puts a call on each of many lines between them, so the table has more than
// one block for the function.
func backtraceLinesSrc(filler int) string {
	return `import "std/process";
import "./shop";
import "./tale";
@noinline
function at(xs: i32[], i: i32): i32 {
  xs[i]
}
function small(xs: i32[], i: i32): i32 { return xs[i] + 1; }
@noinline
function pick(xs: i32[], n: i32): i32 {
  match n {
    1 => at(xs, n + 5) + 1,
    2 => {
      small(xs, 9) + 2
    },
    3 => if n > 5 {
      at(xs, 0)
    } else {
      at(xs,
        7) + 3
    },
    4 => shop.price(xs, n) + 1,
    _ => tale.told(xs, n) + 1,
  }
}
@noinline
function far(xs: i32[], n: i32): i32 {
  let t = 0;
` + strings.Repeat("  t += at(xs, 1);\n", filler) + `  return t + xs[n];
}
function main(): i32 {
  let xs = [1, 2, 3];
  let n = process.arguments().len();
  if n == 6 {
    return far(xs, n) + 1;
  }
  return pick(xs, n) + 1;
}
`
}

const backtraceLinesShop = `// A comment moves the line.
@noinline
pub function price(xs: i32[], n: i32): i32 {
  let a = xs[n - 4];
  let b = xs[n - 1];
  a + b
}
`

const backtraceLinesTale = "# A tale\n\nThe text is a part of the line count.\n\n```fern\n<<*>>=\n@noinline\npub function told(xs: i32[], n: i32): i32 {\n  xs[n]\n}\n```\n"

// TestSelfHostBacktraceLines checks the file and the line of each frame: the
// line of a call in an arm of a match, of a check in a body that a caller
// inlines, which has a line of its own with -g, of a module, of a literate module, and of a check that is far from
// the start of its function.
func TestSelfHostBacktraceLines(t *testing.T) {
	_, qemu := arm64Tooling(t)
	cli := buildSelfHostCLI(t)
	const filler = 400
	dir := t.TempDir()
	for name, text := range map[string]string{"main.fern": backtraceLinesSrc(filler), "shop.fern": backtraceLinesShop, "tale.fern.md": backtraceLinesTale} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	farLine := 29 + filler
	want := [][]string{
		{"at at /src/main.fern:6", "pick at /src/main.fern:12", fmt.Sprintf("main at /src/main.fern:%d", farLine+8)},
		{"pick at /src/main.fern:14", fmt.Sprintf("main at /src/main.fern:%d", farLine+8)},
		{"at at /src/main.fern:6", "pick at /src/main.fern:19", fmt.Sprintf("main at /src/main.fern:%d", farLine+8)},
		{"shop.price at /src/shop.fern:5", "pick at /src/main.fern:22"},
		{"tale.told at /src/tale.fern.md:9", "pick at /src/main.fern:23"},
		{fmt.Sprintf("far at /src/main.fern:%d", farLine), fmt.Sprintf("main at /src/main.fern:%d", farLine+6)},
	}
	for target, run := range map[string]func(bin string, args ...string) *exec.Cmd{
		"x86-64-linux": func(bin string, args ...string) *exec.Cmd { return runX86_64Bin(cli.runner, bin, args...) },
		"arm64-linux":  func(bin string, args ...string) *exec.Cmd { return runArm64Bin(qemu, bin, args...) },
	} {
		for _, flags := range [][]string{nil, {"-g"}, {"-harden"}, {"-pie"}} {
			t.Run(strings.Join(append([]string{target}, flags...), ""), func(t *testing.T) {
				bin := filepath.Join(t.TempDir(), "prog")
				args := append(slices.Clone(flags), "-remap-path-prefix", dir+"=/src", "-target", target, "-o", bin, filepath.Join(dir, "main.fern"), cli.stdlib)
				if out, err := runX86_64Bin(cli.runner, cli.bin, args...).CombinedOutput(); err != nil {
					t.Fatalf("self-host CLI %v: %v\n%s", args, err, out)
				}
				for i, frames := range want {
					if i == 1 && slices.Contains(flags, "-g") {
						frames = append([]string{"small at /src/main.fern:8 (inlined)"}, frames...)
					}
					out, _ := run(bin, make([]string, i)...).CombinedOutput()
					var got []string
					for _, line := range abortFrameRe.FindAllStringSubmatch(string(out), -1) {
						got = append(got, line[2]+" at "+line[3]+line[4])
					}
					if len(got) < len(frames) || !slices.Equal(got[:len(frames)], frames) {
						t.Errorf("with %d arguments the frames are %q, want %q first:\n%s", i+1, got, frames, out)
					}
				}
			})
		}
	}
}

// TestSelfHostBacktraceLinesOff checks that a build with no walk, or with
// -size, has no table of lines and no path of a source file.
func TestSelfHostBacktraceLinesOff(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "named-source.fern")
	if err := os.WriteFile(path, []byte(hardenAbortSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		for _, tc := range []struct {
			flags []string
			want  bool
		}{{nil, true}, {[]string{"-backtrace=false"}, false}, {[]string{"-size"}, false}, {[]string{"-size", "-backtrace"}, false}} {
			bin := filepath.Join(t.TempDir(), "prog")
			args := append(slices.Clone(tc.flags), "-target", target, "-o", bin, path, cli.stdlib)
			if out, err := runX86_64Bin(cli.runner, cli.bin, args...).CombinedOutput(); err != nil {
				t.Fatalf("self-host CLI %v: %v\n%s", args, err, out)
			}
			image, err := os.ReadFile(bin)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(string(image), "named-source.fern"); got != tc.want {
				t.Errorf("%s %v: the image has the path of its source: %t, want %t", target, tc.flags, got, tc.want)
			}
		}
	}
}

// TestSelfHostBacktraceLinePaths checks that a path in a report starts at the
// directory of the entry file, and that a file outside it has its directory and
// its name, so that the image does not depend on the place of the sources.
func TestSelfHostBacktraceLinePaths(t *testing.T) {
	cli := buildSelfHostCLI(t)
	root := t.TempDir()
	const module = "@noinline\npub function at(xs: i32[], i: i32): i32 {\n  return xs[i];\n}\n"
	for name, text := range map[string]string{
		"app/main.fern": `import "./parts/one";
import "../lib/two";
import "std/process";
function main(): i32 {
  let n = process.arguments().len();
  let xs = [1, 2, 3];
  if n == 1 {
    return one.at(xs, n + 4) + 1;
  }
  return two.at(xs, n + 4) + 1;
}
`,
		"app/parts/one.fern": module,
		"lib/two.fern":       module,
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, dir, entry string }{
		{"absolute", "/", filepath.Join(root, "app/main.fern")},
		{"from the root", root, "app/main.fern"},
		{"beside it", filepath.Join(root, "app"), "main.fern"},
		{"from a part", filepath.Join(root, "app/parts"), "../main.fern"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "prog")
			build := runX86_64Bin(cli.runner, cli.bin, "-target", "x86-64-linux", "-o", bin, tc.entry, cli.stdlib)
			build.Dir = tc.dir
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("self-host CLI: %v\n%s", err, out)
			}
			for i, want := range []string{"one.at at parts/one.fern:3\n", "two.at at lib/two.fern:3\n"} {
				out, _ := runX86_64Bin(cli.runner, bin, make([]string, i)...).CombinedOutput()
				if report := string(out); !strings.Contains(report, want) || !strings.Contains(report, "main at main.fern:") {
					t.Errorf("no %q and main.fern in the report:\n%s", want, report)
				}
			}
		})
	}
}

// TestSelfHostBacktraceInlinedCalls checks that a -g image names each inlined
// call of a frame at the address of the frame, the innermost first, and that a
// report has at most 7 of them. A build with no -g has the line of the
// outermost call.
func TestSelfHostBacktraceInlinedCalls(t *testing.T) {
	_, qemu := arm64Tooling(t)
	cli := buildSelfHostCLI(t)
	const depth = 9
	var src strings.Builder
	src.WriteString("import \"std/process\";\nfunction f0(xs: i32[], i: i32): i32 { return xs[i]; }\n")
	for i := 1; i < depth; i++ {
		fmt.Fprintf(&src, "function f%d(xs: i32[], i: i32): i32 { return f%d(xs, i) + 1; }\n", i, i-1)
	}
	fmt.Fprintf(&src, "@noinline\nfunction shallow(xs: i32[], i: i32): i32 {\n  let a = f1(xs, i);\n  return a + 1;\n}\n")
	fmt.Fprintf(&src, "@noinline\nfunction deep(xs: i32[], i: i32): i32 {\n  let a = f%d(xs, i);\n  return a + 1;\n}\n", depth-1)
	src.WriteString("function main(): i32 {\n  let n = process.arguments().len() + 4;\n  let xs = [1, 2, 3];\n  if n == 5 {\n    return shallow(xs, n) + 1;\n  }\n  return deep(xs, n) + 1;\n}\n")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.fern"), []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	outer := []string{fmt.Sprintf("shallow at main.fern:%d", depth+4), fmt.Sprintf("deep at main.fern:%d", depth+9)}
	for target, run := range map[string]func(bin string, args ...string) *exec.Cmd{
		"x86-64-linux": func(bin string, args ...string) *exec.Cmd { return runX86_64Bin(cli.runner, bin, args...) },
		"arm64-linux":  func(bin string, args ...string) *exec.Cmd { return runArm64Bin(qemu, bin, args...) },
	} {
		for _, flags := range [][]string{nil, {"-g"}, {"-g", "-harden"}} {
			t.Run(strings.Join(append([]string{target}, flags...), ""), func(t *testing.T) {
				bin := filepath.Join(t.TempDir(), "prog")
				args := append(slices.Clone(flags), "-target", target, "-o", bin, filepath.Join(dir, "main.fern"), cli.stdlib)
				if out, err := runX86_64Bin(cli.runner, cli.bin, args...).CombinedOutput(); err != nil {
					t.Fatalf("self-host CLI %v: %v\n%s", args, err, out)
				}
				for i, calls := range []int{2, 7} {
					var want []string
					for k := 0; k < calls && flags != nil; k++ {
						want = append(want, fmt.Sprintf("f%d at main.fern:%d (inlined)", k, k+2))
					}
					want = append(want, outer[i])
					out, _ := run(bin, make([]string, i)...).CombinedOutput()
					lines := abortFrameRe.FindAllStringSubmatch(string(out), -1)
					if len(lines) < len(want) {
						t.Fatalf("%d lines, want %q first:\n%s", len(lines), want, out)
					}
					if flags != nil {
						if file, line := dwarfCallLine(t, bin, lines[0][1]); filepath.Base(file) != "main.fern" || line != 2 {
							t.Errorf("the DWARF row of the failed check is %s:%d, want main.fern:2", file, line)
						}
					}
					for k, frame := range want {
						if got := lines[k][2] + " at " + lines[k][3] + lines[k][4]; got != frame || lines[k][1] != lines[0][1] {
							t.Errorf("line %d is %q at %s, want %q at %s:\n%s", k, got, lines[k][1], frame, lines[0][1], out)
						}
					}
				}
			})
		}
	}
}

// dwarfCallLine reads the source line of the call that returns to an address.
func dwarfCallLine(t *testing.T, bin, address string) (string, int) {
	t.Helper()
	pc, err := strconv.ParseUint(address, 16, 64)
	if err != nil {
		t.Fatal(err)
	}
	image, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	data, err := image.DWARF()
	if err != nil {
		t.Fatal(err)
	}
	unit, err := data.Reader().SeekPC(pc - 1)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := data.LineReader(unit)
	if err != nil {
		t.Fatal(err)
	}
	var row dwarf.LineEntry
	if err := rows.SeekPC(pc-1, &row); err != nil {
		t.Fatal(err)
	}
	return row.File.Name, row.Line
}
