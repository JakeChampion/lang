package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/treeshake"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/pkg/platforms"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const coreDumpsSource = `import "std/process";
import "std/signal";
import "std/errno";
function ended(pid: process.Pid, want: process.Exit): bool {
    return match (process.wait_for(pid)) { Ok(end) => end == want, Err(_) => false };
}
function main(): i32 {
    let Ok(forked) = process.fork() else { return 2; };
    let process.InParent(a) = forked else { exit(5); };
    if (!ended(a, process.Exited(5))) { return 3; }
    let Ok(side) = process.fork() else { return 8; };
    let process.InParent(b) = side else {
        let _ = signal.raise(signal.SIGTERM);
        exit(9);
    };
    if (!ended(b, process.Killed(signal.SIGTERM))) { return 4; }
    if (match (process.wait_for(a)) { Err(e) => errno.of(e) != 10, Ok(_) => true }) { return 5; }
    if (!process.disable_dumps()) { return 6; }
    if (process.arguments().len() > 1) { return 0; }
    let _ = signal.raise(signal.SIGQUIT);
    return 7;
}
`

func checkNoCore(t *testing.T, cmd *exec.Cmd, emulated bool) {
	t.Helper()
	dir := t.TempDir()
	wrapped := exec.Command("/bin/sh", append([]string{"-c", `ulimit -S -c "$(ulimit -H -c)"; exec "$@"`, "sh"}, cmd.Args...)...)
	wrapped.Dir = dir
	var out bytes.Buffer
	wrapped.Stdout = &out
	wrapped.Stderr = &out
	wrapped.Run()
	ws, ok := wrapped.ProcessState.Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() || ws.Signal() != syscall.SIGQUIT {
		t.Fatalf("%v, want death by SIGQUIT (an exit code names the failing step)\n%s", wrapped.ProcessState, out.String())
	}
	if ws.CoreDump() {
		t.Errorf("the program dumped core after disable_core_dumps()")
	}
	if entries, _ := os.ReadDir(dir); !emulated && len(entries) != 0 {
		t.Errorf("the run left %s in its working directory", entries[0].Name())
	}
}

func checkStatuses(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	out, err := cmd.CombinedOutput()
	if code := exitCodeOf(err); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the failing step)\n%s", code, out)
	}
}

func TestX86_64CoreDumps(t *testing.T) {
	runner := e2eharness.X86_64Runner(t)
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetX86_64Linux, coreDumpsSource, nil)
	checkStatuses(t, runX86_64Bin(runner, bin, "stop"))
	checkNoCore(t, runX86_64Bin(runner, bin), len(runner) != 0)
}

func TestArm64CoreDumps(t *testing.T) {
	qemu := e2eharness.Arm64Runner(t)
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetArm64Linux, coreDumpsSource, nil)
	checkStatuses(t, runArm64Bin(qemu, bin, "stop"))
	checkNoCore(t, runArm64Bin(qemu, bin), qemu != "")
}

func TestArm64DarwinCoreDumps(t *testing.T) {
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetArm64Darwin, coreDumpsSource, nil)
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	checkStatuses(t, exec.Command(bin, "stop"))
	checkNoCore(t, exec.Command(bin), false)
}

func TestInterpCoreDumps(t *testing.T) {
	src := `import "std/process";
import "std/errno";
function main(): i32 {
    let Some(pid) = process.pid_of(1) else { return 1; };
    if (match (process.wait_for(pid)) { Err(e) => errno.of(e) != 10, Ok(_) => true }) { return 2; }
    if (!process.disable_dumps()) { return 3; }
    return 0;
}
`
	p := filepath.Join(t.TempDir(), "prog.fern")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	checkStatuses(t, exec.Command(buildLangBinForInterp(t), "-interp", p))
}

func TestWASMCoreDumpsRefused(t *testing.T) {
	for _, tc := range []struct{ builtin, capability, src string }{
		{"disable_core_dumps", "rlimit", `import "std/process";
function main(): i32 { if (process.disable_dumps()) { return 0; } return 1; }`},
		{"proc_waitpid_status", "proc", `import "std/process";
function main(): i32 { let Some(pid) = process.pid_of(1) else { return 1; }; let _ = process.wait_for(pid); return 0; }`},
	} {
		prog, _, err := modload.LoadSource(tc.src)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		info, err := checker.Check(prog)
		if err != nil {
			t.Fatalf("check: %v", err)
		}
		treeshake.Run(prog, info)
		for _, target := range []string{"wasm32-wasi", "wasm32-wasi-http"} {
			vs := platforms.Enforce(prog, target)
			if len(vs) == 0 {
				t.Errorf("%s accepted %s", target, tc.builtin)
				continue
			}
			if vs[0].Builtin != tc.builtin || vs[0].Capability != tc.capability {
				t.Errorf("%s refused %q on %q, want %s on %s", target, vs[0].Builtin, vs[0].Capability, tc.builtin, tc.capability)
			}
		}
	}
}
