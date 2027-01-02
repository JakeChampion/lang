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

func coverRun(t *testing.T, src string, args, env []string) string {
	t.Helper()
	report, srcPath := coverRunRaw(t, src, args, env)
	return strings.ReplaceAll(report, srcPath, "ENTRY")
}

func coverRunRaw(t *testing.T, src string, args, env []string) (report, srcPath string) {
	t.Helper()
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	srcPath = filepath.Join(dir, "main.fern")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "prog")
	cmd := exec.Command(h.cli, append(append([]string{"-target", h.targets[0].target}, args...), "-o", exe, srcPath, h.stdlib)...)
	cmd.Env = e2eharness.ChildEnv(env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	var stderr bytes.Buffer
	run := exec.Command(exe)
	run.Stderr = &stderr
	if err := run.Run(); err != nil {
		t.Fatalf("run: %v\n%s", err, stderr.String())
	}
	return stderr.String(), srcPath
}

func TestSelfHostCoverFeedsChangeRisk(t *testing.T) {
	const src = `function pick(n: i32): i32 {
    if (n > 0) { return 1; }
    if (n < 0) { return 2; }
    return 0;
}
function main(): i32 {
    return pick(1) - 1;
}
`
	report, srcPath := coverRunRaw(t, src, []string{"-cover"}, nil)
	cov := filepath.Join(t.TempDir(), "cov.txt")
	if err := os.WriteFile(cov, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	h := selfHostCLIForHost(t)
	cmd := exec.Command(h.cli, "-lint", "-color", "never", "-lint-cover", cov, "-lint-opt", "change-risk.max=1", srcPath)
	out, _ := cmd.CombinedOutput()
	want := srcPath + ":1:1: warning[change-risk]: function `pick` has a change risk of 6: complexity 3 with 33.3% of its 3 lines covered, over the limit of 1\n"
	if cmd.ProcessState.ExitCode() != 0 || !strings.HasPrefix(string(out), want) || strings.Contains(string(out), "`main`") {
		t.Errorf("exit %d\n--- got ---\n%s--- want a report starting ---\n%s--- run ---\n%s", cmd.ProcessState.ExitCode(), out, want, report)
	}
}

func TestSelfHostCoverEdgesAndLambdas(t *testing.T) {
	const src = `function pick(a: i32, b: i32): i32 {
    if (a > 0 || b > 0) { return 1; }
    return 0;
}
function main(): () {
    let inc: (i32) => i32 = (x: i32): i32 => {
        return x + 1;
    };
    let n: i32 = pick(1, 0) + pick(0, 0) + inc(1) + inc(2);
    if (n < 0) { print("negative"); }
}
`
	report := coverRun(t, src, []string{"-cover"}, nil)
	for _, want := range []string{
		"fern-branch: ENTRY:2:15 E 2\n",
		"fern-branch: ENTRY:2:15 T 1\n",
		"fern-cover: ENTRY:7 2\n",
		"fern-cover: ENTRY:10 1\n",
		"fern-branch: ENTRY:10:9 T 0\n",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report lacks %q:\n%s", want, report)
		}
	}
}

func TestSelfHostCoverDistinguishesExitsOnOneLine(t *testing.T) {
	const src = `function main(): i32 {
    { let exit: (i32) => i32 = (n: i32): i32 => n; exit(9); } exit(0);
    return 17;
}
`
	const want = "fern-cover: ENTRY:2 3\nfern-cover: ENTRY:3 0\n"
	if got := coverRun(t, src, []string{"-cover"}, nil); got != want {
		t.Errorf("coverage report = %q, want %q", got, want)
	}
}

// The report goes out in blocks of 64 KiB, and this one has more than two.
func TestSelfHostCoverReportOfManyBlocks(t *testing.T) {
	const lines = 6000
	src := "function main(): i32 {\n    let n = 0;\n" + strings.Repeat("    n += 1;\n", lines) + "    return n - n;\n}\n"
	report := coverRun(t, src, []string{"-cover"}, nil)
	var want strings.Builder
	for line := 2; line <= lines+3; line++ {
		fmt.Fprintf(&want, "fern-cover: ENTRY:%d 1\n", line)
	}
	if want.Len() < 2<<16 {
		t.Fatalf("the report has %d bytes, which is less than two blocks", want.Len())
	}
	if report != want.String() {
		t.Errorf("the report has %d rows and %d bytes, want %d rows and %d bytes", strings.Count(report, "\n"), len(report), lines+2, want.Len())
	}
}

func TestSelfHostCoverFromEnvironment(t *testing.T) {
	const src = "function main(): i32 {\n    return 0;\n}\n"
	if report := coverRun(t, src, nil, []string{"FERN_COVER=1"}); !strings.Contains(report, "fern-cover: ENTRY:2 1\n") {
		t.Errorf("FERN_COVER=1 build reports:\n%s", report)
	}
	if report := coverRun(t, src, nil, nil); report != "" {
		t.Errorf("an uninstrumented build wrote to stderr:\n%s", report)
	}
}

func TestSelfHostCoverRefusals(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(srcPath, []byte("function main(): i32 { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"wasm", []string{"-target", "wasm32-wasi", "-cover", "-o", filepath.Join(dir, "p.wasm")}, "-target wasm32-wasi has no coverage instrumentation"},
		{"interp", []string{"-interp", "-cover"}, "-interp does not lower"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(h.cli, append(tc.args, srcPath, h.stdlib)...)
			cmd.Env = e2eharness.ChildEnv()
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("-cover was accepted:\n%s", out)
			}
			if !strings.Contains(string(out), tc.want) {
				t.Errorf("refusal does not say %q:\n%s", tc.want, out)
			}
		})
	}
}

func TestSelfHostCoverInferredValueBlocks(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct{ name, declarations, body string }{
		{"string-match", `enum Kind { A, B }`, `let kind = match (A) { A => seed, B => "other" }; let key = kind + "-suffix"; if (key != seed+"-suffix") { return 1; }`},
		{"early-return", `enum Kind { A, B }`, `let kind = match (A) { A => seed, B => { return 7; } }; let key = kind + "-suffix"; if (key != seed+"-suffix") { return 1; }`},
		{"owned-array", `enum Kind { A, B }`, `let xs = match (A) { A => [seed], B => [] }; let changed=xs.with(0,"other"); if (xs[0]!=seed || changed[0]!="other") { return 1; }`},
		{"if-expression", ``, `let value = if (seed.len()>0) { seed } else { "other" }; let key=value+"-suffix"; if (key!=seed+"-suffix") { return 1; }`},
		{"tuple-match", `enum Kind { A, B }`, `let (value,n)=match(A) { A => (seed,3), B => ("other",4) }; if (value+"-suffix"!=seed+"-suffix" || n!=3) { return 1; }`},
		{"explicit-control", `enum Kind { A, B }`, `let value: string=match(A) { A => seed, B => "other" }; if (value+"-suffix"!=seed+"-suffix") { return 1; }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "main.fern")
			source := tc.declarations + "\nimport \"std/process\";\nfunction main(): i32 {\n let seed=process.arguments()[0]+\"-owned-coverage-value\";\n " + tc.body + "\n return 0;\n}\n"
			if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux"} {
				t.Run(target, func(t *testing.T) {
					stderr, code := cli.exitOfFile(t, path, target, nil, "FERN_COVER=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
					if code != 0 {
						t.Fatalf("covered value block exit %d\n%s", code, stderr)
					}
					assertBalancedCensus(t, stderr)
					if strings.Contains(stderr, "allocs=0 ") {
						t.Fatalf("expected owned payload allocation\n%s", stderr)
					}
					valueCount := "2"
					if tc.name == "if-expression" {
						valueCount = "1"
					}
					for _, line := range []string{":4 1\n", ":5 " + valueCount + "\n", ":6 1\n"} {
						if !strings.Contains(stderr, "fern-cover: "+path+line) {
							t.Errorf("missing executed counter %q\n%s", line, stderr)
						}
					}
				})
			}
		})
	}
}

func TestSelfHostCoverMultilineValueBlockCounters(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	const source = `function main(): i32 {
 let value: string =
   match(true) {
     true => "yes",
     false => "no"
   };
 return if(value == "yes") {0} else {1};
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, path, target, nil, "FERN_COVER=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("multiline value block exit %d\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
			for _, line := range []string{":2 1\n", ":3 1\n", ":7 1\n"} {
				if !strings.Contains(stderr, "fern-cover: "+path+line) {
					t.Errorf("missing original source counter %q\n%s", line, stderr)
				}
			}
		})
	}
}

func TestSelfHostCoverValueBlockEarlyReturn(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	const source = `import "std/process";

function probe(t: bool, seed: string): i32 {
 let kind = match(t) { true => seed, false => { return 7; } };
 return kind.len();
}
function main(): i32 {
 let seed=process.arguments()[0]+"-owned-early-return";
 if (probe(false,seed)!=7 || probe(true,seed)!=seed.len()) { return 1; }
 return 0;
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, path, target, nil, "FERN_COVER=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("covered early return exit %d\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
			if !strings.Contains(stderr, "fern-cover: "+path+":5 1\n") {
				t.Errorf("the value tail must execute only on the non-returning arm\n%s", stderr)
			}
		})
	}
}
