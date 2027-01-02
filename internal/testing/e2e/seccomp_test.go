package e2e

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"time"

	"github.com/jakechampion/lang/internal/tables/symname"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func buildSandboxed(t *testing.T, src string, sandbox bool) string {
	t.Helper()
	return buildSandboxedPatched(t, src, sandbox, nil)
}

func buildSandboxedPatched(t *testing.T, src string, sandbox bool, patch func(string) string) string {
	t.Helper()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	return buildSandboxedPath(t, srcPath, sandbox, patch)
}

// sandboxHost is the native toolchain and the target of this host. The filter
// is a Linux kernel feature that QEMU user mode does not emulate, so the tests
// run on a native x86-64 or arm64 Linux host only.
func sandboxHost(t *testing.T) (gcc, target string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the seccomp sandbox is a Linux kernel feature")
	}
	switch runtime.GOARCH {
	case "amd64":
		gcc, runnerCmd := x86_64Tooling(t)
		if len(runnerCmd) != 0 {
			t.Skip("emulated x86-64 runner: seccomp semantics are not faithful under qemu-user")
		}
		return gcc, e2eharness.TargetX86_64Linux
	case "arm64":
		gcc, _, _ := e2eharness.LookupArm64Tooling()
		if gcc == "" {
			t.Skip("no gcc on this arm64 host to assemble the sandboxed program")
		}
		return gcc, e2eharness.TargetArm64Linux
	}
	t.Skipf("the seccomp sandbox exists on x86-64 and arm64 Linux, not %s", runtime.GOARCH)
	return "", ""
}

func buildSandboxedPath(t *testing.T, srcPath string, sandbox bool, patch func(string) string) string {
	t.Helper()
	gcc, target := sandboxHost(t)
	dir := t.TempDir()
	asmPath := filepath.Join(dir, "prog.s")
	binPath := filepath.Join(dir, "prog")
	var env []string
	if sandbox {
		env = append(env, "FERN_SANDBOX=1")
	}
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", target, "-emit", "asm", "-o", asmPath, srcPath, e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv(env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("self-host -emit asm (sandbox %v): %v\n%s", sandbox, err, out)
	}
	if patch != nil {
		b, err := os.ReadFile(asmPath)
		if err != nil {
			t.Fatalf("read asm: %v", err)
		}
		asm := string(b)
		patched := patch(asm)
		if patched == asm {
			t.Fatal("asm patch matched nothing — the emitted shape changed and the test is no longer exercising what it claims")
		}
		if err := os.WriteFile(asmPath, []byte(patched), 0o644); err != nil {
			t.Fatalf("write asm: %v", err)
		}
	}
	if out, err := exec.Command(gcc, "-static", "-nostdlib", "-no-pie", asmPath, "-o", binPath).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	return binPath
}

var seccompStatusRe = regexp.MustCompile(`(?m)^Seccomp:\s*(\d+)`)

func TestSeccompFilterIsLoadedAtRuntime(t *testing.T) {
	const sleeper = `import "std/clock";
function main(): i32 {
    clock.sleep_millis(1500);
    return 0;
}`
	for _, tc := range []struct {
		name    string
		sandbox bool
		want    string
	}{
		{"sandbox off", false, "0"},
		{"sandbox on", true, "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := buildSandboxed(t, sleeper, tc.sandbox)
			cmd := exec.Command(bin)
			if err := cmd.Start(); err != nil {
				t.Fatalf("start: %v", err)
			}
			defer func() { _ = cmd.Wait() }()
			got, err := pollSeccompStatus(cmd.Process.Pid, tc.want)
			if errors.Is(err, errNoSeccompField) {
				t.Skip("kernel does not report a Seccomp field in /proc/<pid>/status")
			}
			if err != nil {
				t.Fatalf("read /proc/%d/status: %v", cmd.Process.Pid, err)
			}
			if got != tc.want {
				t.Errorf("Seccomp = %s, want %s (0 = disabled, 2 = SECCOMP_MODE_FILTER)", got, tc.want)
			}
		})
	}
}

var errNoSeccompField = errors.New("no Seccomp field in /proc/<pid>/status")

func pollSeccompStatus(pid int, want string) (string, error) {
	deadline := time.Now().Add(1200 * time.Millisecond)
	last := ""
	for {
		b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
		if err != nil {
			if last != "" {
				return last, nil
			}
			return "", err
		}
		m := seccompStatusRe.FindStringSubmatch(string(b))
		if m == nil {
			return "", errNoSeccompField
		}
		last = m[1]
		if last == want || !time.Now().Before(deadline) {
			return last, nil
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestSeccompDoesNotBreakWorkingPrograms(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"arithmetic only", `function main(): i32 { let a: i32 = 6; return a * 7 - 42; }`},
		{"constant data, no heap", `enum Light { On, Off, Dim(i32) }
function level(l: Light): i32 {
    match (l) {
        On => { return 100; },
        Off => { return 0; },
        Dim(n) => { return n; }
    }
}
function main(): i32 { return level(Dim(42)) - 42; }`},
		{"heap + strings", `function main(): i32 {
    let xs: i32[] = [1, 2, 3, 4];
    let s: string = "a" + "b";
    print(s);
    return xs.len() - 4;
}`},
		{"loops and allocation churn", `function main(): i32 {
    let n: i32 = 0;
    let i: i32 = 0;
    while (i < 200) {
        let row: i32[] = [i, i + 1, i + 2];
        n = n + row.len();
        i = i + 1;
    }
    print("churned");
    return n - 600;
}`},
		{"clock", `import "std/clock";
function main(): i32 {
    let t: i64 = clock.unix_millis();
    if (t > 0) { return 0; }
    return 1;
}`},
		{"sockets", e2eharness.NetImports + e2eharness.NetCalls + `function main(): i32 {
    let fd: Socket = net_listen_any(0);
    if (fd.fd < 0) { return 1; }
    let port: i32 = net_port(fd);
    net_close(fd);
    if (port <= 0) { return 2; }
    return 0;
}`},
		{"caught signal", `import "std/result";
import "std/signal";
import "std/clock";
import "std/process";
function main(): i32 {
    if (signal.catch(signal.sigusr1()).is_err()) { return 1; }
    match (process.set_group(None, None)) {
        Ok(_) => {},
        Err(_) => { return 2; }
    }
    match (signal.send_to(signal.OwnGroup, signal.sigusr1())) {
        Ok(_) => {},
        Err(_) => { return 3; }
    }
    let n: i32 = 0;
    while (n < 5000) {
        if (signal.taken(signal.sigusr1())) {
            print("caught");
            return 0;
        }
        clock.sleep_millis(1 as i64);
        n = n + 1;
    }
    return 4;
}`},
		{"raised signal", `import "std/result";
import "std/signal";
function main(): i32 {
    if (signal.catch(signal.sigusr1()).is_err()) { return 1; }
    if (signal.raise(signal.sigusr1()).is_err()) { return 2; }
    if (!signal.taken(signal.sigusr1())) { return 3; }
    print("raised");
    return 0;
}`},
		{"interrupting catch", `import "std/result";
import "std/signal";
function main(): i32 {
    if (signal.catch_interrupting(signal.sigusr1()).is_err()) { return 1; }
    if (signal.raise(signal.sigusr1()).is_err()) { return 2; }
    if (!signal.taken(signal.sigusr1())) { return 3; }
    print("caught");
    return 0;
}`},
		{"pseudo-terminal", `import "std/errno";
import "std/io";
import "std/pty";
import "std/process";
function main(): i32 {
    let _ = io.stdin().close();
    let Ok(p) = pty.open() else { return 1; };
    if (!p.slave.isatty()) { return 2; }
    let Ok(forked) = process.fork() else { return 3; };
    let process.InParent(pid) = forked else {
        match (p.slave.dup_onto(0)) { Ok(_) => {}, Err(_) => { exit(4); } }
        match (pty.new_session(p.slave)) { Ok(_) => { exit(0); }, Err(e) => { exit(errno.of(e)); } }
    };
    let code: i32 = match (process.wait_for(pid)) { Ok(end) => end.code(), Err(_) => 80 };
    let _ = p.r.close();
    let _ = p.w.close();
    let _ = p.slave.close();
    print("session");
    return code;
}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plainBin := buildSandboxed(t, tc.src, false)
			sandboxBin := buildSandboxed(t, tc.src, true)

			plainOut, err := exec.Command(plainBin).Output()
			plainCode := exitCodeOf(err)
			sandboxOut, err := exec.Command(sandboxBin).Output()
			sandboxCode := exitCodeOf(err)

			if plainCode != 0 {
				t.Fatalf("the unsandboxed program exits %d; every case here exits 0 when it works", plainCode)
			}
			if plainCode != sandboxCode {
				t.Errorf("exit code differs: plain %d, sandboxed %d — a sandboxed program dying where the plain one did not means the filter is missing a syscall the program legitimately makes", plainCode, sandboxCode)
			}
			if string(plainOut) != string(sandboxOut) {
				t.Errorf("stdout differs:\n plain     = %q\n sandboxed = %q", plainOut, sandboxOut)
			}
		})
	}
}

func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	return -1
}

// injectExecve splices an execve(NULL, NULL, NULL) at the top of main, in the
// host's own instruction set.
func injectExecve(asm string) string {
	label := symname.Fn("main") + ":\n"
	execve := "    movq $59, %rax\n    movq $0, %rdi\n    movq $0, %rsi\n    movq $0, %rdx\n    syscall\n"
	if runtime.GOARCH == "arm64" {
		execve = "    mov x8, #221\n    mov x0, #0\n    mov x1, #0\n    mov x2, #0\n    svc #0\n"
	}
	return strings.Replace(asm, label, label+execve, 1)
}

// injectMprotect makes main re-protect its own stack page with the given
// protection word before anything else runs.
func injectMprotect(prot int) func(string) string {
	return func(asm string) string {
		label := symname.Fn("main") + ":\n"
		call := "    movq %rsp, %rdi\n    andq $-4096, %rdi\n    movq $4096, %rsi\n    movq $" + strconv.Itoa(prot) + ", %rdx\n    movq $10, %rax\n    syscall\n"
		if runtime.GOARCH == "arm64" {
			call = "    mov x0, sp\n    and x0, x0, #-4096\n    mov x1, #4096\n    mov x2, #" + strconv.Itoa(prot) + "\n    mov x8, #226\n    svc #0\n"
		}
		return strings.Replace(asm, label, label+call, 1)
	}
}

// injectSyscall splices one system call at the top of main, in the host's own
// instruction set, with the given arguments. A value above 32 bits is
// composed in full, so a probe can set the high word of an argument.
func injectSyscall(nr int, args ...uint64) func(string) string {
	return func(asm string) string {
		label := symname.Fn("main") + ":\n"
		var b strings.Builder
		if runtime.GOARCH == "arm64" {
			for i, a := range args {
				reg := "x" + strconv.Itoa(i)
				fmt.Fprintf(&b, "    movz %s, #%d\n", reg, a&0xffff)
				for shift := 16; shift < 64; shift += 16 {
					fmt.Fprintf(&b, "    movk %s, #%d, lsl #%d\n", reg, (a>>shift)&0xffff, shift)
				}
			}
			fmt.Fprintf(&b, "    mov x8, #%d\n    svc #0\n", nr)
		} else {
			regs := []string{"%rdi", "%rsi", "%rdx", "%r10", "%r8", "%r9"}
			for i, a := range args {
				fmt.Fprintf(&b, "    movabs $%d, %s\n", a, regs[i])
			}
			fmt.Fprintf(&b, "    movq $%d, %%rax\n    syscall\n", nr)
		}
		return strings.Replace(asm, label, label+b.String(), 1)
	}
}

// sandboxArgProg reaches every call the filter checks an argument of: socket
// and setsockopt through a listener, ioctl through isatty, prctl through
// disable_core_dumps, fcntl through a pipe's non-blocking flag, openat through
// read_file, and clone through proc_fork.
const sandboxArgProg = `import "std/filesystem";
import "std/process";
import "std/terminal";
` + e2eharness.NetImports + e2eharness.NetCalls + `function main(): i32 {
    let fd: Socket = net_listen_any(0);
    if (fd.fd < 0) { return 1; }
    net_close(fd);
    if (terminal.is_terminal(0)) { return 2; }
    if (!process.disable_dumps()) { return 3; }
    let Ok(q) = process.new_pipe() else { return 4; };
    let Ok(_) = q.w.set_nonblocking(true) else { return 5; };
    let _ = q.r.close();
    let _ = q.w.close();
    if let Ok(process.InChild()) = process.fork() { exit(0); }
    match (filesystem.read("/proc/self/stat")) { Ok(_) => {}, Err(_) => { return 6; } }
    return 0;
}`

// The filter admits each of these calls by number, because the program's own
// path makes it, and still kills the call with an argument no runtime path
// passes (SEC-039). The good probe passes the same argument the runtime does,
// and the bad probe fails without the sandbox too, so the control run shows
// that the kill is the filter's.
func TestSeccompDeniesArguments(t *testing.T) {
	type probe struct {
		name      string
		nr        int
		good, bad []uint64
	}
	const minusOne = ^uint64(0)
	// AT_FDCWD with a null path: the call fails with EFAULT and never opens.
	const atFdCwd = ^uint64(0) - 99
	var probes []probe
	if runtime.GOARCH == "arm64" {
		probes = []probe{
			{"socket domain", 198, []uint64{2, 1, 0}, []uint64{16, 3, 0}},
			{"socket domain high word", 198, nil, []uint64{1<<32 | 2, 1, 0}},
			{"ioctl request", 29, []uint64{0, 21505, 0}, []uint64{0, 21522, 0}},
			{"prctl option", 167, []uint64{4, 1, 0}, []uint64{35, 0, 0}},
			{"fcntl command", 25, []uint64{0, 3, 0}, []uint64{0, 6, 0}},
			{"setsockopt level", 208, []uint64{minusOne, 1, 2, 0, 0}, []uint64{minusOne, 270, 1, 0, 0}},
			{"setsockopt option", 208, nil, []uint64{minusOne, 1, 25, 0, 0}},
			{"openat flags", 56, []uint64{atFdCwd, 0, 0, 0}, []uint64{atFdCwd, 0, 0x200000, 0}},
			{"clone flags", 220, nil, []uint64{0x10000000 | 0x200 | 17, 0, 0, 0, 0}},
		}
	} else {
		probes = []probe{
			{"socket domain", 41, []uint64{2, 1, 0}, []uint64{16, 3, 0}},
			{"socket domain high word", 41, nil, []uint64{1<<32 | 2, 1, 0}},
			{"ioctl request", 16, []uint64{0, 21505, 0}, []uint64{0, 21522, 0}},
			{"prctl option", 157, []uint64{4, 1, 0}, []uint64{35, 0, 0}},
			{"fcntl command", 72, []uint64{0, 3, 0}, []uint64{0, 6, 0}},
			{"setsockopt level", 54, []uint64{minusOne, 1, 2, 0, 0}, []uint64{minusOne, 270, 1, 0, 0}},
			{"setsockopt option", 54, nil, []uint64{minusOne, 1, 25, 0, 0}},
			{"openat flags", 257, []uint64{atFdCwd, 0, 0, 0}, []uint64{atFdCwd, 0, 0x200000, 0}},
			{"clone flags", 56, nil, []uint64{0x10000000 | 0x200 | 17, 0, 0, 0, 0}},
		}
	}
	for _, p := range probes {
		t.Run(p.name, func(t *testing.T) {
			bad := exec.Command(buildSandboxedPatched(t, sandboxArgProg, true, injectSyscall(p.nr, p.bad...)))
			_ = bad.Run()
			if ws, ok := bad.ProcessState.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGSYS {
				t.Errorf("sandboxed call %d with %v: %v, want SIGSYS", p.nr, p.bad, bad.ProcessState)
			}
			if p.good != nil {
				good := exec.Command(buildSandboxedPatched(t, sandboxArgProg, true, injectSyscall(p.nr, p.good...)))
				_ = good.Run()
				if ws, ok := good.ProcessState.Sys().(syscall.WaitStatus); !ok || ws.Signaled() || good.ProcessState.ExitCode() != 0 {
					t.Errorf("sandboxed call %d with %v: %v, want exit 0: the argument is the runtime's own", p.nr, p.good, good.ProcessState)
				}
			}
			plain := exec.Command(buildSandboxedPatched(t, sandboxArgProg, false, injectSyscall(p.nr, p.bad...)))
			_ = plain.Run()
			if ws, ok := plain.ProcessState.Sys().(syscall.WaitStatus); !ok || ws.Signaled() || plain.ProcessState.ExitCode() != 0 {
				t.Errorf("control call %d with %v: %v, want exit 0: without the sandbox the call only fails", p.nr, p.bad, plain.ProcessState)
			}
		})
	}
}

// The filter allows mprotect by number, because the startup guards its stack
// with it, and still kills a request for an executable mapping (SEC-039).
func TestSeccompDeniesExecutableMapping(t *testing.T) {
	const src = `function main(): i32 { return 0; }`
	const readWrite, readWriteExec = 3, 7

	sandboxed := buildSandboxedPatched(t, src, true, injectMprotect(readWriteExec))
	cmd := exec.Command(sandboxed)
	_ = cmd.Run()
	ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !ok {
		t.Fatalf("no wait status for the sandboxed run")
	}
	if !ws.Signaled() || ws.Signal() != syscall.SIGSYS {
		t.Errorf("sandboxed executable mapping: signaled=%v signal=%v exit=%d, want SIGSYS", ws.Signaled(), ws.Signal(), cmd.ProcessState.ExitCode())
	}

	allowed := exec.Command(buildSandboxedPatched(t, src, true, injectMprotect(readWrite)))
	_ = allowed.Run()
	if aws, ok := allowed.ProcessState.Sys().(syscall.WaitStatus); !ok || aws.Signaled() || allowed.ProcessState.ExitCode() != 0 {
		t.Fatalf("sandboxed read-write mapping: %v, want exit 0: the number is allowed and only the protection word is checked", allowed.ProcessState)
	}

	plain := exec.Command(buildSandboxedPatched(t, src, false, injectMprotect(readWriteExec)))
	_ = plain.Run()
	if pws, ok := plain.ProcessState.Sys().(syscall.WaitStatus); !ok || pws.Signaled() || plain.ProcessState.ExitCode() != 0 {
		t.Fatalf("control run: %v, want exit 0: the executable mapping is legal without the sandbox", plain.ProcessState)
	}
}

func TestSeccompFilterDenies(t *testing.T) {
	const src = `function main(): i32 { return 0; }`

	sandboxed := buildSandboxedPatched(t, src, true, injectExecve)
	cmd := exec.Command(sandboxed)
	_ = cmd.Run()
	ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !ok {
		t.Fatalf("no wait status for the sandboxed run")
	}
	if !ws.Signaled() || ws.Signal() != syscall.SIGSYS {
		t.Errorf("sandboxed run: signaled=%v signal=%v exit=%d — a denied syscall must kill with SIGSYS",
			ws.Signaled(), ws.Signal(), cmd.ProcessState.ExitCode())
	}

	plain := buildSandboxedPatched(t, src, false, injectExecve)
	ctl := exec.Command(plain)
	_ = ctl.Run()
	cws, ok := ctl.ProcessState.Sys().(syscall.WaitStatus)
	if !ok {
		t.Fatalf("no wait status for the control run")
	}
	if cws.Signaled() {
		t.Fatalf("control run died from signal %v — the spliced execve is fatal on its own, so the sandboxed SIGSYS proves nothing", cws.Signal())
	}
	if code := ctl.ProcessState.ExitCode(); code != 0 {
		t.Errorf("control run exited %d, want 0 — execve(NULL) should merely return EFAULT", code)
	}
}

func TestSeccompFixtureCorpus(t *testing.T) {
	if os.Getenv("RUN_SECCOMP_CORPUS") != "1" {
		t.Skip("set RUN_SECCOMP_CORPUS=1 to run the sandbox over the whole fixture corpus (~330 fixtures, built twice)")
	}
	root := conformanceCases
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read %s: %v", root, err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatalf("no fixtures under %s — the gate would pass vacuously", root)
	}

	ran := 0
	for _, name := range names {
		dir, err := filepath.Abs(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("abs %s: %v", name, err)
		}
		f := loadFixture(t, dir)
		if f.rejectionCase() {
			continue
		}
		t.Run(name, func(t *testing.T) {
			ran++
			plainBin := buildSandboxedPath(t, f.mainPath, false, nil)
			sandboxBin := buildSandboxedPath(t, f.mainPath, true, nil)

			plainOut, plainCode := runSandboxCandidate(plainBin, f.stdin)
			sandboxOut, sandboxCode := runSandboxCandidate(sandboxBin, f.stdin)

			if plainCode != sandboxCode {
				t.Errorf("exit code differs: plain %d, sandboxed %d — the filter is missing a syscall this program legitimately makes (a SIGSYS shows up as %d)",
					plainCode, sandboxCode, 128+int(syscall.SIGSYS))
			}
			if plainOut != sandboxOut {
				t.Errorf("stdout differs:\n plain     = %q\n sandboxed = %q", plainOut, sandboxOut)
			}
		})
	}
	if ran == 0 {
		t.Fatal("no runnable fixture matched the test filter")
	}
	t.Logf("%d runnable fixtures exercised under the seccomp filter", ran)
}

func runSandboxCandidate(bin, stdin string) (string, int) {
	cmd := exec.Command(bin)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, _ := cmd.Output()
	code := 0
	if ps := cmd.ProcessState; ps != nil {
		if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			code = 128 + int(ws.Signal())
		} else {
			code = ps.ExitCode()
		}
	}
	return string(out), code
}
