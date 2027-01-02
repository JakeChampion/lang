package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/pkg/platforms"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// ptySource opens a pseudo-terminal and uses both of its sides. With
// `forks`, a child also takes the slave as its controlling terminal, and a
// shell opens /dev/tty, which only a process with a controlling terminal can.
func ptySource(forks bool) string {
	child := ""
	if forks {
		child = `
    let Ok(forked) = process.fork() else { return 20; };
    let process.InParent(pid) = forked else {
        match (p.slave.dup_onto(0)) { Ok(_) => {}, Err(_) => { exit(21); } }
        if (pty.new_session(p.slave).is_err()) {
            exit(22);
        }
        if (pty.new_session(p.slave).is_ok()) {
            exit(23);
        }
        let _ = process.exec("/bin/sh", ["-c", ": < /dev/tty && exit 7; exit 9"]);
        exit(24);
    };
    let code: i32 = match (process.wait_for(pid)) { Ok(end) => end.code(), Err(_) => 80 };
    if (code != 7) {
        return 30 + code;
    }`
	}
	return `import "std/process";
import "std/pty";
import "std/result";
function main(): i32 {
    let Ok(p) = pty.open() else { return 10; };
    if (!p.slave.isatty() || !p.r.isatty()) {
        return 11;
    }
    if (p.r.fd == p.w.fd || p.r.fd == p.slave.fd || p.w.fd == p.slave.fd) {
        return 12;
    }
    match (p.r.set_window_size(33, 77)) { Ok(_) => {}, Err(_) => { return 13; } }
    match (p.slave.window_size()) {
        Ok(ws) => { if (ws.rows != 33 || ws.cols != 77) { return 14; } },
        Err(_) => { return 15; },
    }
    match (p.w.write("typed\n")) { Ok(_) => {}, Err(_) => { return 16; } }
    match (p.slave.read_chunk(64)) {
        Ok(got) => { if (got != "typed\n") { return 17; } },
        Err(_) => { return 18; },
    }
    // A read can give only the first part of the echo.
    let echo = "";
    while (echo.len() < 7) {
        match (p.r.read_chunk(64)) {
            Ok(got) => { if (got.len() == 0) { return 8; } echo = echo + got; },
            Err(_) => { return 9; },
        }
    }
    if (echo != "typed\r\n") {
        return 19;
    }` + child + `
    let _ = p.r.close();
    let _ = p.w.close();
    let _ = p.slave.close();
    return 7;
}
`
}

func TestX86_64Pty(t *testing.T) {
	code, out := compileRunX86_64WithSetup(t, ptySource(true), nil)
	if code != 7 {
		t.Fatalf("exit = %d, want 7 — the code names the step (see ptySource)\n%s", code, out)
	}
}

func TestArm64Pty(t *testing.T) {
	out, code := compileAndRunArm64(t, ptySource(true))
	if code != 7 {
		t.Fatalf("exit = %d, want 7 — the code names the step (see ptySource)\n%s", code, out)
	}
}

func TestArm64DarwinPty(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "pty.fern")
	if err := os.WriteFile(src, []byte(ptySource(true)), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "pty")
	if o, err := exec.Command(bin, "-target", "arm64-darwin", "-o", out, src).CombinedOutput(); err != nil {
		t.Fatalf("arm64-darwin build failed: %v\n%s", err, o)
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	cmd := exec.Command(out)
	o, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Fatalf("exit = %d, want 7 — the code names the step (see ptySource)\n%s", code, o)
	}
}

// The Android targets take the Linux kernels: the program builds there.
func TestAndroidPtyBuilds(t *testing.T) {
	for _, target := range []string{"arm64-android", "x86-64-android"} {
		e2eharness.CompileSelfHostSource(t, target, ptySource(true), nil)
	}
}

// The Go interpreter opens a real pseudo-terminal. It cannot fork, so
// pty.new_session gives ENOSYS as the other proc_* calls do.
func TestInterpPty(t *testing.T) {
	if code := runInterpExit(t, ptySource(false)); code != 7 {
		t.Fatalf("exit = %d, want 7 — the code names the step (see ptySource)", code)
	}
	if code := runInterpExit(t, "import \"std/errno\";\nimport \"std/io\";\nimport \"std/pty\";\nfunction main(): i32 { match (pty.new_session(io.stdin())) { Ok(_) => { return 0; }, Err(e) => { return errno.of(e); } } }\n"); code != 38 {
		t.Fatalf("pty.new_session in the interpreter gave the error %d, want 38", code)
	}
}

func TestSelfHostInterpPty(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pty.fern")
	if err := os.WriteFile(p, []byte(ptySource(false)), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(buildFernCLI(t), "-interp", p).CombinedOutput()
	if code := exitCodeOf(err); code != 7 {
		t.Fatalf("exit = %d, want 7 — the code names the step (see ptySource)\n%s", code, out)
	}
}

// A WASI component and a freestanding image have no processes and no
// terminal devices. The gate refuses both builtins under proc.
func TestPtyRefused(t *testing.T) {
	prog, _, err := modload.LoadSource(ptySource(true))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if _, err := checker.Check(prog); err != nil {
		t.Fatalf("check: %v", err)
	}
	for _, target := range []string{e2eharness.TargetWasm32Wasi, "wasm32-wasi-http", "arm64-freestanding", "x86-64-freestanding"} {
		refused := map[string]string{}
		for _, v := range platforms.Enforce(prog, target) {
			refused[v.Builtin] = v.Capability
		}
		for _, name := range []string{"pty_open", "proc_new_session"} {
			if refused[name] != "proc" {
				t.Errorf("platforms.Enforce on %s: %s is on %q, want a refusal on proc", target, name, refused[name])
			}
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-darwin", "arm64-android", "x86-64-android"} {
		if vs := platforms.Enforce(prog, target); len(vs) != 0 {
			t.Errorf("platforms.Enforce on %s: %v, want none", target, vs)
		}
	}
}

// A program that imports std/pty gets the ordinary capability refusal on a
// target with no processes.
func TestStdPtyRefused(t *testing.T) {
	const src = `import "std/pty";

function main(): i32 {
    match (pty.spawn("sh", [], 24, 80)) {
        Ok(c) => {
            let _ = pty.finish(c);
            return 0;
        },
        Err(_) => {
            return 1;
        }
    }
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "prog.fern")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{e2eharness.TargetWasm32Wasi, "arm64-freestanding", "x86-64-freestanding"} {
		cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", target, "-emit", "asm", "-o", filepath.Join(dir, "prog."+target), path, e2eharness.SelfHostStdlibRoot(t))
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Errorf("%s: the compiler built a program that starts a child on a pseudo-terminal", target)
		}
		for _, want := range []string{"error[E066]", "does not provide `proc`, required by `pty_open`", "does not provide `proc`, required by `proc_new_session`"} {
			if !strings.Contains(string(out), want) {
				t.Errorf("%s: the refusal does not contain %q:\n%s", target, want, out)
			}
		}
	}
}
