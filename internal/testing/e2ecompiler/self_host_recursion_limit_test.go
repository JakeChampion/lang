package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/oracle/interp"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const recursionSrc = `function %[1]s(n: i32): i32 {
  if (n == 0) {
    return 0;
  }
  return %[1]s(n - 1) + 1;
}

function main(): i32 {
  print(%[1]s(%[2]d).to_string());
  return 0;
}
`

// The limit of fern -interp. The Go oracle has its own, interp.MaxCallDepth,
// because one Fern call takes about 11 KB of its host stack. The stack of one
// call depends on the compiler that built the interpreter, so these tests use
// the CLI that the current compiler builds.
const selfHostMaxCallDepth = 500000

// Each interpreter stops a recursion at its limit with the cause line, the
// number of active calls and the call site, and with status 134. It does not
// end with a stack overflow of its host. A recursion below the limit runs.
func TestRecursionLimitInterpreters(t *testing.T) {
	cli := e2eharness.SelfBuiltCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	write := func(fn string, depth int) string {
		src := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(src, []byte(fmt.Sprintf(recursionSrc, fn, depth)), 0o644); err != nil {
			t.Fatal(err)
		}
		return src
	}
	for _, c := range []struct {
		name  string
		limit int
		run   func(src string) *exec.Cmd
	}{
		{"self-host", selfHostMaxCallDepth, func(src string) *exec.Cmd { return exec.Command(cli, "-interp", src, e2eharness.SelfHostStdlibRoot(t)) }},
		{"oracle", interp.MaxCallDepth, func(src string) *exec.Cmd { return exec.Command(oracle, "-interp", src) }},
	} {
		// The self-host interpreter tests a name that starts with two
		// underscores against its builtins before the declared functions.
		for _, fn := range []string{"down", "__down"} {
			t.Run(c.name+"/"+fn, func(t *testing.T) {
				below := c.limit - 100
				out, errText, code := runInterpCLI(t, c.run(write(fn, below)), "")
				if code != 0 || out != fmt.Sprintf("%d\n", below) {
					t.Errorf("depth %d: exit %d, stdout %q, stderr %q; want the depth printed", below, code, out, errText)
				}
				// main is the first active call, so the call of down that would
				// be number limit + 1 is the one that stops.
				_, errText, code = runInterpCLI(t, c.run(write(fn, 2*c.limit)), "")
				want := fmt.Sprintf("fern: recursion limit\n  %d calls are active, at line 5 column %d\n", c.limit, 10+len(fn))
				if code != 134 || errText != want {
					t.Errorf("depth %d: exit %d, stderr %q; want 134 and %q", 2*c.limit, code, errText, want)
				}
			})
		}
	}
}

// A recursion that reaches the limit is an error of one line of a -repl
// session, and the session continues.
func TestSelfHostREPLRecursionLimit(t *testing.T) {
	in := strings.Join([]string{
		"function down(n: i32): i32 { if (n == 0) { return 0; } return down(n - 1) + 1; }",
		"down(2000000)",
		"1 + 2",
		"",
	}, "\n")
	want := strings.Join([]string{
		"fern REPL — Ctrl+D to exit",
		"> > fern: -repl: fern: recursion limit",
		"  500000 calls are active, at line 1 column 67",
		"> 3",
		"> ",
		"",
	}, "\n")
	cmd := exec.Command(e2eharness.SelfBuiltCLI(t), "-repl", e2eharness.SelfHostStdlibRoot(t))
	cmd.Stdin = strings.NewReader(in)
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != want {
		t.Errorf("%v\n--- got ---\n%s\n--- want ---\n%s", err, out, want)
	}
}

// Each call of this recursion holds more native frames than the smallest
// shape: a match arm, a loop and an array literal lie between two calls.
const deepCallSrc = `enum Step { Go(i32), Stop }
function down(n: i32): i32 {
  let s = if (n == 0) { Step.Stop } else { Step.Go(n) };
  match (s) {
    Go(k) => {
      let t = 0;
      for i in 0..1 {
        t = t + [down(k - 1)][0] + 1;
      }
      return t;
    },
    Stop => {
      return 0;
    },
  }
}
`

// A recursion whose calls take more stack stops on the bytes of stack that
// remain, before the limit on calls. It does not end with a stack overflow, in
// -interp or in -repl. The number of calls is different on each build, so the
// test does not compare it.
func TestSelfHostRecursionLimitDeepCall(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := deepCallSrc + "function main(): i32 {\n  print(down(2000000).to_string());\n  return 0;\n}\n"
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	_, errText, code := runInterpCLI(t, runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib), "")
	want := regexp.MustCompile(`^fern: recursion limit\n  [0-9]+ calls are active, at line 8 column 22\n$`)
	if code != 134 || !want.MatchString(errText) {
		t.Errorf("-interp: exit %d, stderr %q; want 134 and %v", code, errText, want)
	}

	in := strings.Join([]string{strings.ReplaceAll(deepCallSrc, "\n", " "), "down(2000000)", "1 + 2", ""}, "\n")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-repl", e2eharness.SelfHostStdlibRoot(t))
	cmd.Stdin = strings.NewReader(in)
	out, err := cmd.CombinedOutput()
	wantREPL := regexp.MustCompile(`^fern REPL — Ctrl\+D to exit\n> > fern: -repl: fern: recursion limit\n  [0-9]+ calls are active, at line 1 column [0-9]+\n> 3\n> \n$`)
	if err != nil || !wantREPL.MatchString(string(out)) {
		t.Errorf("-repl: %v\n%s", err, out)
	}
}
