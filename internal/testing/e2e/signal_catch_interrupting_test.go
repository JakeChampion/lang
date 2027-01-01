package e2e

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/treeshake"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/pkg/platforms"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const signalInterruptReadSource = `import "std/io";
import "std/result";
import "std/signal";
function refused(r: Result[(), IoError], code: i32): bool {
    return match r { Err(Other(_, _, n)) => n == code, _ => false };
}

function interrupted(r: Reader): i32 {
    match (r.read_chunk_bytes(16)) {
        Ok(b) => { return 1; },
        Err(e) => {
            match (e) {
                Interrupted => { return 0; },
                _ => { return 2; }
            }
        }
    }
    return 3;
}

function main(): i32 {
    let usr1 = signal.sigusr1();
    if (signal.catch_interrupting(usr1).is_err()) { return 10; }
    if (signal.disposition(usr1) != Some(signal.Caught)) { return 11; }
    if (signal.taken(usr1)) { return 12; }
    // The kernel's EINVAL for what cannot be caught, and for no signal.
    if (!refused(signal.catch_interrupting(signal.SIGKILL), 22)) { return 13; }
    let r: Reader = io.stdin();
    print("ready");
    let rc: i32 = interrupted(r);
    if (rc != 0) { return 20 + rc; }
    if (!signal.taken(usr1)) { return 24; }
    if (signal.taken(usr1)) { return 25; }
    // The catch stays installed: the next arrival ends the next read.
    print("again");
    rc = interrupted(r);
    if (rc != 0) { return 30 + rc; }
    if (!signal.taken(usr1)) { return 34; }
    // signal_catch puts SA_RESTART back, so the signal no longer ends the
    // read: it returns the byte written after the signal, and the signal is
    // taken all the same.
    if (signal.catch(usr1).is_err()) { return 40; }
    print("restart");
    match (r.read_chunk_bytes(16)) {
        Ok(b) => { if (b.len() != 1) { return 41; } },
        Err(e) => { return 42; }
    }
    if (!signal.taken(usr1)) { return 43; }
    print("done");
    return 0;
}
`

const signalInterruptWaitSource = `import "std/result";
import "std/signal";
import "std/clock";
import "std/process";
function main(): i32 {
    let usr1 = signal.sigusr1();
    if (signal.catch_interrupting(usr1).is_err()) { return 10; }
    let Ok(forked) = process.fork() else { return 11; };
    let process.InParent(pid) = forked else {
        clock.sleep_millis(60000 as i64);
        exit(0);
    };
    print("ready");
    let interrupted = process.wait_any();
    if (match (interrupted) { Err(Interrupted()) => false, _ => true }) { return 12; }
    if (!signal.taken(usr1)) { return 13; }
    match (signal.send(pid, signal.SIGKILL)) {
        Ok(_) => {},
        Err(_) => { return 14; }
    }
    let Ok(process.Killed(sig)) = process.wait_for(pid) else { return 15; };
    if (sig != signal.SIGKILL) { return 16; }
    print("done");
    return 0;
}
`

func usr1() syscall.Signal {
	if runtime.GOOS == "darwin" {
		return syscall.Signal(30)
	}
	return syscall.SIGUSR1
}

type signalStep struct {
	line    string
	restart bool
}

func driveSignalProgram(t *testing.T, cmd *exec.Cmd, steps []signalStep) ([]string, string, int) {
	t.Helper()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := make(chan string)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	var got []string
	fail := func(format string, args ...any) {
		t.Helper()
		cmd.Process.Kill()
		cmd.Wait()
		t.Fatalf(format+"\nstdout so far: %q\nstderr: %q", append(args, got, stderr.String())...)
	}
	next := func(signal bool) (string, bool) {
		deadline := time.After(30 * time.Second)
		tick := time.NewTicker(200 * time.Millisecond)
		defer tick.Stop()
		if signal {
			cmd.Process.Signal(usr1())
		}
		for {
			select {
			case l, ok := <-lines:
				if ok {
					got = append(got, l)
				}
				return l, ok
			case <-tick.C:
				if signal {
					cmd.Process.Signal(usr1())
				}
			case <-deadline:
				fail("no line within 30 s")
			}
		}
	}
	if l, ok := next(false); !ok || l != steps[0].line {
		fail("first line %q, want %q", l, steps[0].line)
	}
	for k, step := range steps {
		want := "done"
		if k+1 < len(steps) {
			want = steps[k+1].line
		}
		if step.restart {
			cmd.Process.Signal(usr1())
			select {
			case l, ok := <-lines:
				fail("the restarting catch let the read end (line %q, open %v)", l, ok)
			case <-time.After(500 * time.Millisecond):
			}
			io.WriteString(stdin, "x")
			if l, ok := next(false); !ok || l != want {
				fail("after the byte: %q, want %q", l, want)
			}
			continue
		}
		if l, ok := next(true); !ok || l != want {
			fail("after %q: %q, want %q", step.line, l, want)
		}
	}
	stdin.Close()
	for range lines {
	}
	cmd.Wait()
	return got, stderr.String(), cmd.ProcessState.ExitCode()
}

var (
	readSteps = []signalStep{{line: "ready"}, {line: "again"}, {line: "restart", restart: true}}
	waitSteps = []signalStep{{line: "ready"}}
)

func checkCensusRun(t *testing.T, stderr string, code int) {
	t.Helper()
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step\nstderr: %q", code, stderr)
	}
	allocs, frees, live := parseLeakCheckLine(t, stderr)
	if allocs != frees || live != 0 {
		t.Errorf("leak census: allocs=%d frees=%d live_bytes=%d, want a balanced census", allocs, frees, live)
	}
}

func TestX86_64SignalCatchInterruptingRead(t *testing.T) {
	runner := e2eharness.X86_64Runner(t)
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetX86_64Linux, signalInterruptReadSource, []string{"FERN_LEAKCHECK=1"})
	_, stderr, code := driveSignalProgram(t, runX86_64Bin(runner, bin), readSteps)
	checkCensusRun(t, stderr, code)
}

func TestX86_64SignalCatchInterruptingWait(t *testing.T) {
	runner := e2eharness.X86_64Runner(t)
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetX86_64Linux, signalInterruptWaitSource, []string{"FERN_LEAKCHECK=1"})
	_, stderr, code := driveSignalProgram(t, runX86_64Bin(runner, bin), waitSteps)
	checkCensusRun(t, stderr, code)
}

func TestArm64SignalCatchInterruptingRead(t *testing.T) {
	qemu := e2eharness.Arm64Runner(t)
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetArm64Linux, signalInterruptReadSource, []string{"FERN_LEAKCHECK=1"})
	_, stderr, code := driveSignalProgram(t, runArm64Bin(qemu, bin), readSteps)
	checkCensusRun(t, stderr, code)
}

func TestArm64SignalCatchInterruptingWait(t *testing.T) {
	qemu := e2eharness.Arm64Runner(t)
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetArm64Linux, signalInterruptWaitSource, []string{"FERN_LEAKCHECK=1"})
	_, stderr, code := driveSignalProgram(t, runArm64Bin(qemu, bin), waitSteps)
	checkCensusRun(t, stderr, code)
}

func TestInterpSignalCatchInterruptingRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX signal")
	}
	bin := buildLangBinForInterp(t)
	p := filepath.Join(t.TempDir(), "prog.fern")
	if err := os.WriteFile(p, []byte(signalInterruptReadSource), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := driveSignalProgram(t, exec.Command(bin, "-interp", p), readSteps)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step\nstderr: %q", code, stderr)
	}
}

func TestArm64DarwinSignalCatchInterrupting(t *testing.T) {
	for name, src := range map[string]string{"read": signalInterruptReadSource, "wait": signalInterruptWaitSource} {
		t.Run(name, func(t *testing.T) {
			bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetArm64Darwin, src, nil)
			if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
				return
			}
			steps := readSteps
			if name == "wait" {
				steps = waitSteps
			}
			_, stderr, code := driveSignalProgram(t, exec.Command(bin), steps)
			if code != 0 {
				t.Fatalf("exit = %d, want 0 — the code names the step\nstderr: %q", code, stderr)
			}
		})
	}
}

func TestWASMSignalCatchInterruptingTakesNothing(t *testing.T) {
	src := `import "std/result";
import "std/signal";
function main(): i32 {
    let n: i32 = 40;
    if (signal.catch_interrupting(signal.SIGINT).is_err()) { return 1; }
    n = n + 1;
    if (signal.taken(signal.SIGINT)) { return 2; }
    return n + 1;
}`
	if got := runWasm(t, src); got != 42 {
		t.Errorf("wasm signal_catch_interrupting: got %d, want 42 (the catch answers 0, nothing is taken; #11698)", got)
	}
}

func TestWASMSignalCatchInterruptingCapability(t *testing.T) {
	prog, _, err := modload.LoadSource(`import "std/signal";
function main(): i32 { let _ = signal.catch_interrupting(signal.SIGINT); return 0; }`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	info, err := checker.Check(prog)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	treeshake.Run(prog, info)
	if vs := platforms.Enforce(prog, "wasm32-wasi"); len(vs) != 0 {
		t.Errorf("wasm32-wasi refused %q on %q; wasi-cli grants signal", vs[0].Builtin, vs[0].Capability)
	}
	vs := platforms.Enforce(prog, "wasm32-wasi-http")
	if len(vs) != 1 || vs[0].Builtin != "signal_catch_interrupting" || vs[0].Capability != "signal" {
		t.Errorf("wasm32-wasi-http: %+v, want signal_catch_interrupting refused on signal", vs)
	}
}
