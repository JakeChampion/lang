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
// the index of the child that proc_wait_any names and its raw status word.
// The last line is the result when no child is left: -ECHILD.
const procWaitAnySource = `import "std/clock";
import "std/process";
function spawn(code: i32, delay: i64): i32 {
    let pid = process.fork();
    if (pid == 0) {
        clock.sleep_millis(delay);
        exit(code);
    }
    return pid;
}

function poll_child(own gate: Pipe): i32 {
    let pid = process.fork();
    if (pid == 0) {
        let _ = gate.w.close();
        let _ = gate.r.read_chunk(1);
        exit(143);
    }
    if (pid < 0) { return 10; }
    let _ = gate.r.close();
    let pending = process.wait_any_now();
    let _ = gate.w.close();
    if (pending != 0) { return 11; }
    for n in 0..5000 {
        let r = process.wait_any_now();
        if (r != 0) {
            if ((r >> 32) as i32 != pid || (r & 65535) != 143 * 256) { return 12; }
            return 0;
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
    if (process.wait_any_now() != -10) { return 15; }
    let kids: i32[] = [spawn(3, 800 as i64), spawn(5, 0 as i64), spawn(7, 400 as i64)];
    for k in kids {
        if (k <= 0) {
            return 2;
        }
    }
    for n in 0..3 {
        let r = process.wait_any();
        if (r < 0) {
            print(f"wait {n}: {r}");
            return 3;
        }
        let pid = (r >> 32) as i32;
        let status = (r & 4294967295) as i32;
        let found = -1;
        for i in 0..3 {
            if (kids[i] == pid) {
                found = i;
            }
        }
        print(f"{found} {status}");
    }
    print(process.wait_any().to_string());
    return 0;
}
`

const procWaitAnyWant = "1 1280\n2 1792\n0 768\n-10\n"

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
function main(): i32 {
    if (process.wait_any() != -10 || process.wait_any_now() != -10) { return 2; }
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
function main(): i32 { return (process.wait_any() >> 32) as i32; }`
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
	if !strings.Contains(string(out), "required by `proc_wait_any` (reached via \"wait_any\" from module \"process\")") {
		t.Errorf("the wasm32-wasi refusal does not name the builtin:\n%s", out)
	}
}
