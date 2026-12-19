package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const fmtRefusalSource = "// The entry.\nfunction main(): i32 {\n  let a = (1 + 2) * 3; // nine\n  let b = a;\n  // then\n  return unsafe { b };\n}\n"

const fmtRefusalDoc = "# A document\n\nProse.\n\n```fern file=main.fern\n// The entry.\nfunction   main( ):i32{return 0;}\n```\n"

// Each fault is FERN_DEBUG_FMT_FAULT text: the formatted output gets the
// text after the arrow in place of the text before it.
var fmtRefusalFaults = []struct{ name, file, src, fault, want string }{
	{"a comment is lost", "a.fern", fmtRefusalSource, "// The entry.\n=>",
		"a.fern: -fmt wrote nothing, because its output does not keep the program: line 1: the output loses the comment `// The entry.` (line 1 of the output)"},
	{"a comment moves", "a.fern", fmtRefusalSource, "let b = a;\n  // then\n=>let b = a; // then\n",
		"line 5: the output moves the comment `// then` to the end of a line of code (line 4 of the output)"},
	{"a comment moves to a different statement", "a.fern", fmtRefusalSource, "  // then\n  return unsafe { b };=>  return unsafe { b };\n  // then",
		"line 5: the output loses the comment `// then`"},
	{"a keyword is lost", "a.fern", fmtRefusalSource, "unsafe { b }=>{ b }",
		"line 6: the input has `unsafe` where the output has `b` (line 6 of the output)"},
	{"parentheses are lost", "a.fern", fmtRefusalSource, "(1 + 2)=>1 + 2",
		"line 3: the syntax tree has `binary *` in the input where it has `binary +` in the output (line 3 of the output)"},
	{"the output does not parse", "a.fern", fmtRefusalSource, "return unsafe=>return (unsafe",
		"the output does not parse"},
	{"the output is empty", "a.fern", fmtRefusalSource, strings.Replace(fmtRefusalSource, "; // nine", ";  // nine", 1) + "=>",
		"line 1: the output loses the comment `// The entry.`"},
	{"a document loses a comment", "a.fern.md", fmtRefusalDoc, "// The entry.\n=>",
		"line 6: the output loses the comment `// The entry.` (line 6 of the output)"},
	{"a document loses its prose", "a.fern.md", fmtRefusalDoc, "Prose.=>",
		"line 3: the output changes a line that is not code (line 3 of the output)"},
}

func fmtRefusalRun(t *testing.T, cmd *exec.Cmd, fault string) (string, string, int) {
	t.Helper()
	cmd.Env = append(os.Environ(), "FERN_DEBUG_FMT_FAULT="+fault)
	return runFmtCapture(cmd)
}

func checkFmtRefusal(t *testing.T, path, src, want string, run func(args ...string) (string, string, int)) {
	t.Helper()
	out := filepath.Join(filepath.Dir(path), "out.txt")
	for _, args := range [][]string{
		{"-fmt", path},
		{"-fmt", "-d", path},
		{"-fmt", "-w", path},
		{"-fmt", "-o", out, path},
	} {
		stdout, stderr, code := run(args...)
		wantCode := 1
		if args[1] == "-d" {
			wantCode = 2
		}
		if code != wantCode {
			t.Errorf("%v exited %d, want %d", args, code, wantCode)
		}
		if stdout != "" {
			t.Errorf("%v wrote to stdout:\n%s", args, stdout)
		}
		if !strings.Contains(stderr, want) || !strings.Contains(stderr, "this is a fault of the formatter: report it") {
			t.Errorf("%v reported\n%s\nwant a report with\n%s", args, stderr, want)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != src {
			t.Errorf("%v changed the input file to\n%s", args, got)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("%v wrote %s", args, out)
		}
	}
}

func TestSelfHostFmtRefusesOutputThatDoesNotKeepTheProgram(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "fern.fern")
	bin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")

	for _, c := range fmtRefusalFaults {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), c.file)
			if err := os.WriteFile(path, []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			if stdout, stderr, code := runFmtCapture(runX86_64Bin(runner, bin, "-fmt", path)); code != 0 || stdout == "" {
				t.Fatalf("-fmt with no fault exited %d:\n%s", code, stderr)
			}
			checkFmtRefusal(t, path, c.src, c.want, func(args ...string) (string, string, int) {
				return fmtRefusalRun(t, runX86_64Bin(runner, bin, args...), c.fault)
			})
		})
	}
}

func TestOracleFmtRefusesOutputThatDoesNotKeepTheProgram(t *testing.T) {
	oracle := buildLangBinForInterp(t)
	for _, c := range fmtRefusalFaults {
		if strings.Contains(c.want, "syntax tree") {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), c.file)
			if err := os.WriteFile(path, []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			want := c.want
			if at := strings.Index(want, "line "); at >= 0 {
				want = want[at:]
			}
			checkFmtRefusal(t, path, c.src, want, func(args ...string) (string, string, int) {
				return fmtRefusalRun(t, exec.Command(oracle, args...), c.fault)
			})
		})
	}
}

func TestSelfHostFmtKeepsABuildCall(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "fern.fern")
	bin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")

	src := "import \"core/map\";\n" +
		"\n" +
		"function main(): i32 {\n" +
		"  let xs: i32[] = Array.build((b: ArrayBuilder[i32]): void => {\n" +
		"    b.append(7);\n" +
		"    b.append(8);\n" +
		"  });\n" +
		"  let m: Map[string, i32] = Map.build((b: MapBuilder[string, i32]): void => { b.insert(\"a\", 1); });\n" +
		"  return xs[0] + m.len();\n" +
		"}\n"
	path := filepath.Join(t.TempDir(), "build.fern")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runFmtCapture(runX86_64Bin(runner, bin, "-fmt", path))
	if code != 0 || stdout != src {
		t.Errorf("-fmt exited %d and printed\n%s%s\nwant the source as it is", code, stdout, stderr)
	}
}
