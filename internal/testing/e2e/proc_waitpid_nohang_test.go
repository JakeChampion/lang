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
import "std/errno";
function childless(waited: Result[Option[process.Exit], IoError]): bool {
    return match (waited) { Err(e) => errno.of(e) == 10, Ok(_) => false };
}
function main(): i32 {
    // Process 1 is no child of this program.
    let Some(other) = process.pid_of(1) else { return 1; };
    if (!childless(process.try_wait(other))) { return 1; }

    let Ok(forked) = process.fork() else { return 2; };
    let process.InParent(kid) = forked else {
        clock.sleep_millis(400 as i64);
        exit(137);
    };
    let Ok(None()) = process.try_wait(kid) else { return 3; };
    let Ok(process.Exited(137)) = process.wait_for(kid) else { return 4; };
    if (!childless(process.try_wait(kid))) { return 5; }

    // The kill is asynchronous, so this polls for the end of the child.
    let Ok(again) = process.fork() else { return 6; };
    let process.InParent(k2) = again else {
        clock.sleep_millis(60000 as i64);
        exit(70);
    };
    match (signal.send(k2, signal.SIGKILL)) {
        Ok(_) => {},
        Err(_) => { return 7; }
    }
    for _ in 0..5000 {
        match (process.try_wait(k2)) {
            Ok(None()) => {},
            Ok(Some(end)) => { return if (end == process.Killed(signal.SIGKILL)) { 0 } else { 8 }; },
            Err(_) => { return 9; }
        }
        clock.sleep_millis(1 as i64);
    }
    return 10;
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
import "std/errno";
function main(): i32 {
    let Some(pid) = process.pid_of(1) else { return 1; };
    return match (process.try_wait(pid)) { Err(e) => if (errno.of(e) == 10) { 0 } else { 2 }, Ok(_) => 3 };
}
`

func TestInterpProcWaitpidNohang(t *testing.T) {
	if code := runInterpExit(t, procWaitpidNohangInterpSource); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see procWaitpidNohangInterpSource)", code)
	}
}

func TestWASMProcWaitpidNohangRefused(t *testing.T) {
	src := `import "std/process";
function main(): i32 { let Some(pid) = process.pid_of(1) else { return 1; }; let _ = process.try_wait(pid); return 0; }`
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
