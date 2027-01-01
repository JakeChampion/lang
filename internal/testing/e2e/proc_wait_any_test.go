package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/treeshake"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/pkg/platforms"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// Three children exit with 3, 5 and 7 after 800, 0 and 400 ms. Each line is
// the index of the child that wait_any names, its exit code, and that no
// signal stopped it. The last line says that no child is left.
const procWaitAnySource = `import "std/clock";
import "std/process";
import "std/option";
import "std/errno";
function childless[T](waited: Result[T, IoError]): bool {
    return match (waited) { Err(e) => errno.of(e) == 10, Ok(_) => false };
}
function spawn(code: i32, delay: i64): Option[process.Pid] {
    let Ok(forked) = process.fork() else { return None; };
    let process.InParent(pid) = forked else {
        clock.sleep_millis(delay);
        exit(code);
    };
    return Some(pid);
}

function poll_child(own gate: Pipe): i32 {
    let Ok(forked) = process.fork() else { return 10; };
    let process.InParent(pid) = forked else {
        let _ = gate.w.close();
        let _ = gate.r.read_chunk(1);
        exit(143);
    };
    let _ = gate.r.close();
    let pending = process.try_wait_any();
    let _ = gate.w.close();
    let Ok(None()) = pending else { return 11; };
    for n in 0..5000 {
        match (process.try_wait_any()) {
            Ok(None()) => {},
            Ok(Some(ended)) => { return if (ended.0 == pid && ended.1 == process.Exited(143)) { 0 } else { 12 }; },
            Err(_) => { return 12; }
        }
        clock.sleep_millis(1 as i64);
    }
    return 13;
}

function main(): i32 {
    match (process.new_pipe()) {
        Ok(gate) => {
            let rc = poll_child(gate);
            if (rc != 0) { return rc; }
        },
        Err(_) => { return 14; }
    }
    if (!childless(process.try_wait_any())) { return 15; }
    let kids: Option[process.Pid][] = [spawn(3, 800 as i64), spawn(5, 0 as i64), spawn(7, 400 as i64)];
    for k in kids {
        if (k.is_none()) {
            return 2;
        }
    }
    for n in 0..3 {
        let Ok((pid, end)) = process.wait_any() else {
            print(f"wait {n} failed");
            return 3;
        };
        let found = -1;
        for i in 0..3 {
            if (kids[i] == Some(pid)) {
                found = i;
            }
        }
        print(f"{found} {end.code()} {end.signal().is_none()}");
    }
    print(f"{childless(process.wait_any())}");
    return 0;
}
`

const procWaitAnyWant = "1 5 true\n2 7 true\n0 3 true\ntrue\n"

func checkProcWaitAny(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	out, err := cmd.CombinedOutput()
	if code := exitCodeOf(err); code != 0 || string(out) != procWaitAnyWant {
		t.Fatalf("exit = %d, output %q; want 0 and %q (the exit code names the failing step)", code, out, procWaitAnyWant)
	}
}

func TestX86_64ProcWaitAny(t *testing.T) {
	runner := e2eharness.X86_64Runner(t)
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetX86_64Linux, procWaitAnySource, nil)
	checkProcWaitAny(t, runX86_64Bin(runner, bin))
}

func TestArm64ProcWaitAny(t *testing.T) {
	qemu := e2eharness.Arm64Runner(t)
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetArm64Linux, procWaitAnySource, nil)
	checkProcWaitAny(t, runArm64Bin(qemu, bin))
}

func TestArm64DarwinProcWaitAny(t *testing.T) {
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetArm64Darwin, procWaitAnySource, nil)
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	checkProcWaitAny(t, exec.Command(bin))
}

func TestInterpProcWaitAny(t *testing.T) {
	p := filepath.Join(t.TempDir(), "prog.fern")
	src := `import "std/process";
import "std/errno";
function childless[T](waited: Result[T, IoError]): bool {
    return match (waited) { Err(e) => errno.of(e) == 10, Ok(_) => false };
}
function main(): i32 {
    if (!childless(process.wait_any()) || !childless(process.try_wait_any())) { return 2; }
    return 0;
}
`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	checkStatuses(t, exec.Command(buildLangBinForInterp(t), "-interp", p))
}

func TestWASMProcWaitAnyRefused(t *testing.T) {
	const src = `import "std/process";
function main(): i32 { let _ = process.wait_any(); return 0; }`
	prog, _, err := modload.LoadSource(src)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	info, err := checker.Check(prog)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	treeshake.Run(prog, info)
	dir := t.TempDir()
	path := filepath.Join(dir, "prog.fern")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{e2eharness.TargetWasm32Wasi, "wasm32-wasi-http"} {
		vs := platforms.Enforce(prog, target)
		if len(vs) == 0 || vs[0].Builtin != "proc_wait_any" || vs[0].Capability != "proc" {
			t.Errorf("platforms.Enforce on %s: %v, want proc_wait_any refused on proc", target, vs)
		}
	}
	out, err := e2eharness.SelfHostCompileCmd(t, e2eharness.TargetWasm32Wasi, path, filepath.Join(dir, "prog.wasm")).CombinedOutput()
	if err == nil {
		t.Errorf("the compiler built proc_wait_any for wasm32-wasi, which has no processes")
	}
	if !strings.Contains(string(out), "required by `proc_wait_any` (reached via \"wait_any\" from module \"child\")") {
		t.Errorf("the wasm32-wasi refusal does not name the builtin:\n%s", out)
	}
}
