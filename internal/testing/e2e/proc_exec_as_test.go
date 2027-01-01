package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/treeshake"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/pkg/platforms"
)

const procExecAsArgvEnvpSrc = `
import "std/process";
function main(): i32 {
    let Ok(forked) = process.fork() else { return 70; };
    let process.InParent(pid) = forked else {
        let script: string = "test \"$0\" = myname || exit 61; test \"$FERNX\" = 42 || exit 62; test -z \"${HOME+set}\" || exit 63; exit 29";
        let _ = process.exec_as("/bin/sh", ["myname", "-c", script], ["FERNX=42"]);
        return 71;
    };
    return match (process.wait_for(pid)) { Ok(end) => end.code(), Err(_) => 80 };
}`

const procExecAsFailAndEmptySrc = `
import "std/process";
function main(): i32 {
    let NotFound(_) = process.exec_as("/nonexistent/binary", ["x"], ["A=1"]) else { return 70; };
    let Ok(forked) = process.fork() else { return 71; };
    let process.InParent(pid) = forked else {
        let _ = process.exec_as("/bin/sh", ["sh", "-c", "test -z \"${HOME+set}\" && exit 31"], []);
        return 72;
    };
    return match (process.wait_for(pid)) { Ok(end) => end.code(), Err(_) => 80 };
}`

const procExecAsSingleArgvSrc = `
import "std/process";
function main(): i32 {
    let Ok(forked) = process.fork() else { return 70; };
    let process.InParent(pid) = forked else {
        let _ = process.exec_as("%s", ["true"], ["A=1", "A=2"]);
        return 71;
    };
    return match (process.wait_for(pid)) { Ok(end) => end.code(), Err(_) => 80 };
}`

func trueBin(goos string) string {
	if goos == "darwin" {
		return "/usr/bin/true"
	}
	return "/bin/true"
}

func runProcExecAsChecks(t *testing.T, goos string, run func(*testing.T, string) int) {
	t.Helper()
	for _, c := range []struct {
		name string
		src  string
		want int
	}{
		{"argv0-and-envp", procExecAsArgvEnvpSrc, 29},
		{"failure-path-and-empty-envp", procExecAsFailAndEmptySrc, 31},
		{"single-element-argv", fmt.Sprintf(procExecAsSingleArgvSrc, trueBin(goos)), 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			switch got := run(t, c.src); got {
			case c.want:
			case 61:
				t.Fatalf("exit 61: argv[0] did not reach the child as given")
			case 62:
				t.Fatalf("exit 62: the caller's envp did not reach the child")
			case 63:
				t.Fatalf("exit 63: the parent's environment leaked into the child")
			case 70:
				t.Fatalf("exit 70: proc_exec_as did not report the failure (or fork failed)")
			case 71, 72:
				t.Fatalf("exit %d: proc_exec_as returned instead of replacing the process — exec failed", got)
			default:
				t.Fatalf("exit %d, want %d", got, c.want)
			}
		})
	}
}

func TestX86_64ProcExecAs(t *testing.T) {
	runProcExecAsChecks(t, "linux", func(t *testing.T, src string) int {
		_, exit := compileAndRunX86_64(t, src)
		return exit
	})
}

func TestArm64ProcExecAs(t *testing.T) {
	runProcExecAsChecks(t, "linux", func(t *testing.T, src string) int {
		_, exit := compileAndRunArm64(t, src)
		return exit
	})
}

func TestArm64DarwinProcExecAs(t *testing.T) {
	bin := buildFernCLI(t)
	runProcExecAsChecks(t, "darwin", func(t *testing.T, src string) int {
		dir := t.TempDir()
		srcPath := filepath.Join(dir, "prog.fern")
		if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
			t.Fatalf("write src: %v", err)
		}
		out := filepath.Join(dir, "prog")
		if o, err := exec.Command(bin, "-target", "arm64-darwin", "-o", out, srcPath).CombinedOutput(); err != nil {
			t.Fatalf("native arm64-darwin build failed: %v\n%s", err, o)
		}
		if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
			t.Skip("execution check only runs on Apple Silicon")
		}
		cmd := exec.Command(out)
		cmd.Dir = dir
		_ = cmd.Run()
		ps := cmd.ProcessState
		if ps == nil || !ps.Exited() {
			t.Fatalf("native Mach-O did not run to a normal exit (state=%v)", ps)
		}
		return ps.ExitCode()
	})
}

func TestInterpProcExecAsENOSYS(t *testing.T) {
	src := `
import "std/process";
import "std/errno";
function main(): i32 {
    let why = process.exec_as("/bin/true", ["true"], []);
    if (errno.of(why) == 38) { return 9; }
    return 8;
}`
	if got := runInterpExit(t, src); got != 9 {
		t.Errorf("interp proc_exec_as = exit %d, want 9 (-38/ENOSYS)", got)
	}
}

func TestWASMProcExecAsRefused(t *testing.T) {
	src := `
import "std/process";
function main(): i32 {
    let _ = process.exec_as("/bin/true", ["true"], []);
    return 1;
}`
	prog, _, err := modload.LoadSource(src)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	info, err := checker.Check(prog)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	treeshake.Run(prog, info)
	for _, target := range []string{"wasm32-wasi", "wasm32-wasi-http"} {
		vs := platforms.Enforce(prog, target)
		if len(vs) == 0 {
			t.Errorf("%s accepted proc_exec_as; it has no process image to replace", target)
			continue
		}
		if vs[0].Builtin != "proc_exec_as" || vs[0].Capability != "proc" {
			t.Errorf("%s refused %q on %q, want proc_exec_as on proc", target, vs[0].Builtin, vs[0].Capability)
		}
	}
}
