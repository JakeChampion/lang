package e2e

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/treeshake"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/pkg/platforms"
)

const setProcessGroupSource = `import "std/process";
function main(): i32 {
    // This is a process moving into a fresh group of its own. The test binary is a
    // child of the runner rather than a session leader, which is the one
    // case setpgid(2) refuses.
    match (process.set_group(None, None)) {
        Ok(_) => {},
        Err(_) => { return 1; }
    }

    // Above the kernel's own pid ceiling: ESRCH. None of setpgid(2)'s four
    // errnos has a named IoError variant, so each arrives as
    // Other(path, strerror, errno) — and the path is empty, because the primitive
    // took two integers and never saw a file.
    let Some(none) = process.pid_of(4194304) else { return 13; };
    match (process.set_group(Some(none), None)) {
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

    // A pgid that names no group in this session: EPERM. The same number as
    // the ESRCH arm, on the other side of the call — so an emit that
    // transposes the two operands reports the wrong errno here as well.
    match (process.set_group(None, Some(none))) {
        Ok(_) => { return 10; },
        Err(e) => {
            match (e) {
                Other(p, msg, _) => {
                    if (msg != "Operation not permitted") { return 11; }
                },
                _ => { return 12; }
            }
        }
    }
    return 0;
}
`

const setProcessGroupDeliverySource = `import "std/signal";
import "std/clock";
import "std/process";
function main(): i32 {
    let Ok(forked) = process.fork() else { return 1; };
    let process.InParent(kid) = forked else {
        // The child's half: a group of its own, whose id is its own pid.
        match (process.set_group(None, None)) {
            Ok(_) => {},
            Err(_) => { exit(71); }
        }
        clock.sleep_millis(60000 as i64);
        // Only reachable if nothing was delivered. A distinct code so a child
        // that outlives the sleep is not read as a clean exit.
        exit(70);
    };
    // The parent's half. Both sides make the call so that neither ordering
    // leaves the child ungrouped; nothing execs here, so this one succeeds.
    match (process.set_group(Some(kid), Some(kid))) {
        Ok(_) => {},
        Err(_) => { return 2; }
    }
    // This group exists only because the two calls above made it.
    match (signal.send_to(signal.Group(kid), signal.SIGKILL)) {
        Ok(_) => {},
        Err(_) => { return 3; }
    }
    // The code of a stop by a signal is 128 and its number.
    let status: i32 = match (process.wait_for(kid)) { Ok(end) => end.code(), Err(_) => 80 };
    if (status != 137) { return 4; }
    return 0;
}
`

func TestX86_64SetProcessGroup(t *testing.T) {
	if code, out := compileRunX86_64WithSetup(t, setProcessGroupSource, nil); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see setProcessGroupSource)\n%s", code, out)
	}
}

func TestX86_64SetProcessGroupMakesTheGroup(t *testing.T) {
	if code, out := compileRunX86_64WithSetup(t, setProcessGroupDeliverySource, nil); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see setProcessGroupDeliverySource)\n%s", code, out)
	}
}

func TestArm64SetProcessGroup(t *testing.T) {
	out, code := compileAndRunArm64(t, setProcessGroupSource)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see setProcessGroupSource)\n%s", code, out)
	}
}

func TestArm64SetProcessGroupMakesTheGroup(t *testing.T) {
	out, code := compileAndRunArm64(t, setProcessGroupDeliverySource)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see setProcessGroupDeliverySource)\n%s", code, out)
	}
}

func TestInterpSetProcessGroup(t *testing.T) {
	if code := runInterpExit(t, setProcessGroupSource); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see setProcessGroupSource)", code)
	}
}

func TestWASMSetProcessGroupRefused(t *testing.T) {
	prog, _, err := modload.LoadSource(setProcessGroupSource)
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
			t.Errorf("%s accepted set_process_group; it has no process table to hold a group", target)
			continue
		}
		if vs[0].Builtin != "set_process_group" || vs[0].Capability != "proc" {
			t.Errorf("%s refused %q on %q, want set_process_group on proc", target, vs[0].Builtin, vs[0].Capability)
		}
	}
}
