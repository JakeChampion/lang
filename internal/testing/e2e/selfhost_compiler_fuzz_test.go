package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/jakechampion/lang/internal/envflag"
)

const selfHostFuzzEnv = "FERN_SELFHOST_FUZZ"

func FuzzSelfHostCompiler(f *testing.F) {
	if !envflag.On(selfHostFuzzEnv) {
		f.Skip("set " + selfHostFuzzEnv + "=1 to fuzz the self-host compiler")
	}
	gcc, runner := x86_64Tooling(f)
	if len(runner) != 0 {
		f.Skip("the self-host CLI driver runs only natively (argv paths)")
	}
	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		f.Fatalf("abs stdlib root: %v", err)
	}

	dir := writeSelfHostAsmProject(f)
	copySelfHostDriver(f, dir, "fern.fern")
	fernBin := buildSelfHostBin(f, gcc, dir, "fern.fern", "fern")

	work := f.TempDir()
	srcPath := filepath.Join(work, "main.fern")

	seeds := []string{
		``,
		`function main(): i32 { return 0; }`,
		`function main(): i32 { let a: i32[] = [1, 2, 3]; return a[1]; }`,
		`function main(): i32 { let s = 0; let i = 0; while (i < 10) { s = s + i; i = i + 1; } return s; }`,
		`struct P { x: i32, y: i32 } function main(): i32 { let p = P { x: 1, y: 2 }; return p.x; }`,
		`enum E { A, B } function main(): i32 { match (E.A) { E.A => { return 0; }, E.B => { return 1; } } }`,
		`function main(): i32 { return true; }`,
		"import \"std/process\";\nimport \"std/string\";\nfunction main(): i32 { let s = process.arguments().len().to_string(); print(s" + strings.Repeat(".trim()", 500) + "); return 0; }",
		`function main(): i32 { return nope; }`,
		`function (`,
		"function main(): i32 { return " + strings.Repeat("(", 3000) + "0" + strings.Repeat(")", 3000) + "; }",
		"import \"std/process\";\nfunction main(): i32 { " + strings.Repeat("if process.arguments().len() > 3 { ", 1000) + strings.Repeat("}", 1000) + " return 0; }",
		"function main(): i32 { let a: i32" + strings.Repeat("[]", 1000) + " = []; return a.len(); }",
		"function f[T](n: i32, x: T): i32 { if n == 0 { return 0; } return f(n - 1, [x]); } function main(): i32 { return f(3, 1); }",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, src string) {
		if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
			t.Fatalf("write src: %v", err)
		}
		out := filepath.Join(work, "main")
		for _, mode := range [][]string{
			{"-check"},
			{"-target", "x86-64-linux", "-o", out},
			{"-target", "arm64-linux", "-o", out},
			{"-target", "wasm32-wasi", "-o", out},
		} {
			cmd := exec.Command(fernBin, append(mode, srcPath, stdlibRoot)...)
			cmd.Env = append(os.Environ(), "TMPDIR="+work)
			r := runSelfHostBin(cmd, "")
			if why := compilerFailure(r, cmd.ProcessState); why != "" {
				t.Errorf("fern %s %s:\n%q\nstdout:\n%s\nstderr:\n%s", strings.Join(mode, " "), why, src, r.stdout, r.stderr)
			}
		}
	})
}

// The resident memory in kB that no input of the fuzzer can need.
const selfHostFuzzMaxRSS = 2 << 20

// compilerFailure says how a run of the compiler is a fault of the compiler,
// or gives "" for a run that compiled the input or refused it.
func compilerFailure(r selfHostRun, ps *os.ProcessState) string {
	switch {
	case r.timedOut:
		return "hung"
	case !r.exited:
		return "died on a signal (" + r.state + ")"
	case r.exit == 70:
		return "stopped with an internal error"
	case r.exit == 123 || r.exit == 125 || r.exit > 128:
		return "crashed with status " + strconv.Itoa(r.exit)
	}
	if ru, ok := ps.SysUsage().(*syscall.Rusage); ok && ru.Maxrss > selfHostFuzzMaxRSS {
		return "took " + strconv.FormatInt(ru.Maxrss>>10, 10) + " MB"
	}
	return ""
}
