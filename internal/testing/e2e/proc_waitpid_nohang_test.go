package e2e

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/treeshake"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/pkg/platforms"
)

const procWaitpidNohangSource = `import "std/signal";
import "std/clock";
import "std/process";
function main(): i32 {
    // No children at all: -ECHILD, the same failure the blocking sibling
    // reports. Not -1, which would claim a child is still running.
    if (process.wait_code_now(0 - 1) != 0 - 10) { return 1; }

    let kid: i32 = process.fork();
    if (kid < 0) { return 2; }
    if (kid == 0) {
        clock.sleep_millis(400 as i64);
        exit(7);
    }
    // The child is alive and has nothing to report, so the call returns
    // rather than blocking — and returns -1, where wait4 itself answers 0
    // and 0 is what a clean exit decodes to.
    if (process.wait_code_now(kid) != 0 - 1) { return 3; }

    // The blocking wait on -1 reaps whoever exits first and reports the
    // status without the pid; the probe below is how the pid comes back.
    if (process.wait_code(0 - 1) != 7) { return 4; }
    if (process.wait_code_now(kid) != 0 - 10) { return 5; }

    // A signal death decodes to 128+signal, as proc_waitpid does. The kill
    // is asynchronous, so this polls for reapability rather than assuming
    // the child is already gone — which is also the only shape in which a
    // dropped WNOHANG would hang instead of failing.
    let k2: i32 = process.fork();
    if (k2 < 0) { return 6; }
    if (k2 == 0) {
        clock.sleep_millis(60000 as i64);
        exit(70);
    }
    match (signal.send(k2, signal.SIGKILL)) {
        Ok(_) => {},
        Err(_) => { return 7; }
    }
    let tries: i32 = 0;
    let got: i32 = 0 - 1;
    while (tries < 5000) {
        got = process.wait_code_now(k2);
        if (got != 0 - 1) { break; }
        clock.sleep_millis(1 as i64);
        tries = tries + 1;
    }
    if (got != 137) { return 8; }
    return 0;
}
`

func TestX86_64ProcWaitpidNohang(t *testing.T) {
	if code, out := compileRunX86_64WithSetup(t, procWaitpidNohangSource, nil); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see procWaitpidNohangSource)\n%s", code, out)
	}
}

func TestArm64ProcWaitpidNohang(t *testing.T) {
	out, code := compileAndRunArm64(t, procWaitpidNohangSource)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see procWaitpidNohangSource)\n%s", code, out)
	}
}

const procWaitpidNohangInterpSource = `import "std/process";
function main(): i32 {
    if (process.wait_code_now(0 - 1) != 0 - 10) { return 1; }
    if (process.wait_code_now(1) != 0 - 10) { return 2; }
    return 0;
}
`

func TestInterpProcWaitpidNohang(t *testing.T) {
	if code := runInterpExit(t, procWaitpidNohangInterpSource); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see procWaitpidNohangInterpSource)", code)
	}
}

func TestWASMProcWaitpidNohangRefused(t *testing.T) {
	src := `import "std/process";
function main(): i32 { return process.wait_code_now(1); }`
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
			t.Errorf("%s accepted proc_waitpid_nohang; it has no process model to reap in", target)
			continue
		}
		if vs[0].Builtin != "proc_waitpid_nohang" || vs[0].Capability != "proc" {
			t.Errorf("%s refused %q on %q, want proc_waitpid_nohang on proc", target, vs[0].Builtin, vs[0].Capability)
		}
	}
}
