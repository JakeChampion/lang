package e2e

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/treeshake"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/pkg/platforms"
)

const signalSendSource = `import "std/signal";
function main(): i32 {
    // pid 0 is the caller's OWN process group, which it may always signal,
    // and signal 0 delivers nothing. The Ok proves the pid reaches the kernel
    // unfiltered: process_alive answers false for this same argument, because
    // a liveness question is about one process and this is not one.
    match (signal.probe(signal.OwnGroup)) {
        Ok(_) => {},
        Err(_) => { return 1; }
    }

    // Above the kernel's own pid ceiling: ESRCH. None of the three errnos
    // kill(2) returns has a named IoError variant, so each arrives as
    // Other(path, strerror, errno) — and the path is empty, because the primitive
    // never saw the text a caller parsed the pid out of.
    let Some(none) = signal.target_of(4194304) else { return 7; };
    match (signal.probe(none)) {
        Ok(_) => { return 2; },
        Err(e) => {
            match (e) {
                Other(p, msg, _) => {
                    if (p.len() != 0) { return 3; }
                    if (msg != "No such process") { return 4; }
                },
                _ => { return 5; }
            }
        }
    }

    // A number that is no signal does not reach a send.
    if let Some(_) = signal.of(12345) { return 6; }
    return 0;
}
`

const signalSendDeliverySource = `import "std/signal";
import "std/clock";
import "std/process";
function main(): i32 {
    let Ok(forked) = process.fork() else { return 1; };
    let process.InParent(pid) = forked else {
        clock.sleep_millis(60000 as i64);
        // Only reachable if the signal never arrived. A distinct code so a
        // child that outlives the sleep is not read as a clean exit.
        exit(70);
    };
    match (signal.send(pid, signal.SIGKILL)) {
        Ok(_) => {},
        Err(_) => { return 2; }
    }
    // The code of a stop by a signal is 128 and its number.
    let st: i32 = match (process.wait_for(pid)) { Ok(end) => end.code(), Err(_) => 80 };
    if (st != 137) { return 3; }
    return 0;
}
`

func TestX86_64SignalSend(t *testing.T) {
	if code, out := compileRunX86_64WithSetup(t, signalSendSource, nil); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see signalSendSource)\n%s", code, out)
	}
}

func TestX86_64SignalSendDelivers(t *testing.T) {
	if code, out := compileRunX86_64WithSetup(t, signalSendDeliverySource, nil); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see signalSendDeliverySource)\n%s", code, out)
	}
}

func TestArm64SignalSend(t *testing.T) {
	out, code := compileAndRunArm64(t, signalSendSource)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see signalSendSource)\n%s", code, out)
	}
}

func TestArm64SignalSendDelivers(t *testing.T) {
	out, code := compileAndRunArm64(t, signalSendDeliverySource)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see signalSendDeliverySource)\n%s", code, out)
	}
}

func TestInterpSignalSend(t *testing.T) {
	if code := runInterpExit(t, signalSendSource); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see signalSendSource)", code)
	}
}

func TestWASMSignalSendRefused(t *testing.T) {
	prog, _, err := modload.LoadSource(signalSendSource)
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
			t.Errorf("%s accepted signal_send; it has no process table to deliver to", target)
			continue
		}
		if vs[0].Builtin != "signal_send" || vs[0].Capability != "proc" {
			t.Errorf("%s refused %q on %q, want signal_send on proc", target, vs[0].Builtin, vs[0].Capability)
		}
	}
}
