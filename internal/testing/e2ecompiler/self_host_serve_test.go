package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func selfHostServer(t *testing.T, src string) (bin string, runner []string) {
	t.Helper()
	gcc, runner, driverBin := buildModloadDriverX86(t)
	asm, progDir := compileSourceModload(t, runner, driverBin, src)
	if !strings.Contains(asm, ".Lssa_") {
		t.Fatal("the server did not route through the IR path")
	}
	return buildBin(t, gcc, progDir, "serve", asm), runner
}

func selfHostShutdownServer(t *testing.T, drainMs int, entry string) (bin string, runner []string) {
	t.Helper()
	return selfHostServer(t, e2eharness.ServeShutdownSource(drainMs, entry))
}

func TestSelfHostServeShutdownDrainsAndExitsClean(t *testing.T) {
	bin, runner := selfHostShutdownServer(t, 5000, "serve.run(0, opts, handle)")
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckShutdownDrains(t, cmd, addr)
}

func TestSelfHostServeShutdownAbortsAtDrainDeadline(t *testing.T) {
	bin, runner := selfHostShutdownServer(t, 400, "serve.run(0, opts, handle)")
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckShutdownAbortsAtDrainDeadline(t, cmd, addr)
}

func TestSelfHostSupervisedServeForwardsShutdown(t *testing.T) {
	bin, runner := selfHostShutdownServer(t, 5000, "serve.supervise(0, serve.Config { ...opts, workers: 2 }, handle)")
	cmd := binCmd(runner, bin)
	addr, stderrPath := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckSupervisedShutdown(t, cmd, addr, stderrPath)
}

func TestSelfHostServeInheritsListenFds(t *testing.T) {
	bin, runner := selfHostShutdownServer(t, 5000, "serve.run(0, opts, handle)")
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckInheritedListener(t, cmd, addr)
}

func TestSelfHostSupervisedServeOneWorkerPerCPU(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.WorkersPerCPUServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckWorkersPerCPU(t, cmd, addr)
}

func TestSelfHostSupervisedServeShutsDownAfterBurst(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.BurstServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckShutdownAfterBurst(t, cmd, addr)
}

func TestSelfHostSupervisedServeWorkersStopWithSupervisor(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.OrphanedWorkersServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckWorkersStopWithSupervisor(t, cmd, addr)
}

func TestSelfHostWatchParentGone(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.ParentGoneProbe())
	cmd := binCmd(runner, bin)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	e2eharness.StartServerProcess(t, cmd)
	e2eharness.CheckParentGone(t, cmd, out)
}

func TestSelfHostServeResponseRateCutsStalledReader(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.DataRateServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckResponseRateCutsStalledReader(t, addr)
}

func TestSelfHostServeResponseRateKeepsSteadyReader(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.DataRateServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckResponseRateKeepsSteadyReader(t, addr)
}

func TestSelfHostServeWithThreadedState(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.ThreadedStateServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckThreadedState(t, addr)
}

func TestSelfHostServeLargeResponse(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.LargeResponseServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckLargeResponse(t, addr)
}

func TestSelfHostServeRecvDeadline(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.RecvDeadlineServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckRecvDeadline(t, addr)
}

func TestSelfHostServeIncompleteRequestAtEOF(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.RecvDeadlineServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckIncompleteRequestAtEOF(t, addr)
}

func TestSelfHostSupervisedServeWorkersServeSideBySide(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.WorkersServerSource())
	cmd := binCmd(runner, bin)
	addr, stderrPath := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckWorkersServeSideBySide(t, addr, stderrPath)
}

func TestSelfHostServeHandlersOverlap(t *testing.T) {
	up := e2eharness.StartFetchUpstream(t)
	e2eharness.SetFetchProxy(t, up)
	bin, runner := selfHostServer(t, e2eharness.BlockingHandlerServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckHandlersOverlap(t, addr)
}

func TestSelfHostSupervisedServeReusePortWorkers(t *testing.T) {
	port := e2eharness.ReservedPort(t)
	bin, runner := selfHostServer(t, e2eharness.ReusePortWorkersServerSource(port))
	cmd := binCmd(runner, bin)
	stderrPath := e2eharness.StartServerProcess(t, cmd)
	e2eharness.CheckOwnListenersSurviveHandlerTrap(t, fmt.Sprintf("127.0.0.1:%d", port), stderrPath)
}

func TestSelfHostSupervisedServeSurvivesHandlerTrap(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.TrappingServerSource(0))
	cmd := binCmd(runner, bin)
	addr, stderrPath := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckSurvivesHandlerTrap(t, addr, stderrPath)
}

// The program that starts a server can hand down an ignored SIGCHLD.
func TestSelfHostSupervisedServeSurvivesHandlerTrapWithChildSignalIgnored(t *testing.T) {
	src := e2eharness.TrappingServerSource(0)
	for _, edit := range [][2]string{
		{"import \"std/serve\";", "import \"std/serve\";\nimport \"std/signal\";"},
		{"function main(): i32 {", "function main(): i32 {\n    let _ = signal.ignore(signal.sigchld());"},
	} {
		if strings.Count(src, edit[0]) != 1 {
			t.Fatalf("the server source does not have %q one time", edit[0])
		}
		src = strings.Replace(src, edit[0], edit[1], 1)
	}
	bin, runner := selfHostServer(t, src)
	cmd := binCmd(runner, bin)
	addr, stderrPath := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckSurvivesHandlerTrap(t, addr, stderrPath)
}

func TestSelfHostSupervisedServeCrashLoopGivesUp(t *testing.T) {
	if testing.Short() {
		t.Skip("crash-loop giveup waits out ~11s of supervisor backoff")
	}
	bin, runner := selfHostServer(t, e2eharness.TrappingServerSource(0))
	cmd := binCmd(runner, bin)
	addr, stderrPath := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckCrashLoopGivesUp(t, cmd, addr, stderrPath)
}

func TestSelfHostSupervisedServeCrashLoopStopsSurvivor(t *testing.T) {
	if testing.Short() {
		t.Skip("crash-loop giveup waits out ~11s of supervisor backoff")
	}
	bin, runner := selfHostServer(t, e2eharness.StalledSurvivorServerSource())
	cmd := binCmd(runner, bin)
	addr, stderrPath := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckCrashLoopStopsSurvivor(t, cmd, addr, stderrPath)
}

// A user with at most three processes starts the supervisor and two of its
// four workers. The supervisor then stops, and leaves no worker behind.
func TestSelfHostSupervisedServeFailedForkStopsWorkers(t *testing.T) {
	bin, runner := selfHostServer(t, `import "std/http";
import "std/platform";
import "std/process";
import "std/serve";
function main(): i32 {
    let opts = serve.Config { ...serve.config(), workers: 4 };
    let Ok(ended) = serve.supervise(0, opts, (_: HttpRequest, _: platform.Host): HttpResponse => http.text(200, "ok")) else { return 1; };
    if (ended != -11) { return 2; }
    match (process.try_wait_any()) { Ok(_) => { return 3; }, Err(_) => { return 7; } }
}
`)
	if len(runner) != 0 {
		t.Skip("the limit of processes needs a program that runs on this computer")
	}
	limited := []string{"setpriv", "--reuid", "54321", "--regid", "54321", "--clear-groups", "prlimit", "--nproc=3"}
	if os.Geteuid() != 0 {
		limited = append([]string{"sudo", "-n"}, limited...)
	}
	if out, err := exec.Command(limited[0], append(limited[1:], "true")...).CombinedOutput(); err != nil {
		t.Skipf("a program cannot run as another user here: %v\n%s", err, out)
	}
	dir, err := os.MkdirTemp("", "serve-limited")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	raw, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	open := filepath.Join(dir, "serve")
	if err := os.WriteFile(open, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(limited[0], append(limited[1:], open)...)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Fatalf("exit %d, want 7 (2: another error than EAGAIN, 3: a worker is left)\n%s", code, out)
	}
}

func TestSelfHostSupervisedServeTrapThenShutdownExitsClean(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.TrappingServerSource(0))
	cmd := binCmd(runner, bin)
	addr, stderrPath := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckTrapThenShutdownExitsClean(t, cmd, addr, stderrPath)
}

func TestSelfHostServeConfig(t *testing.T) {
	port := e2eharness.ReservedPort(t)
	bin, runner := selfHostServer(t, e2eharness.ReusePortServerSource(port))
	e2eharness.StartServerProcess(t, binCmd(runner, bin))
	e2eharness.CheckReusePortReachesListener(t, port)
}

func TestSelfHostServeDefaultBacklogHoldsBurst(t *testing.T) {
	port := e2eharness.ReservedPort(t)
	bin, runner := selfHostServer(t, e2eharness.DefaultBacklogServerSource(port))
	cmd := binCmd(runner, bin)
	e2eharness.StartServerProcess(t, cmd)
	e2eharness.CheckDefaultBacklogHoldsBurst(t, cmd, port)
}

func TestSelfHostServePerConnectionCostFlat(t *testing.T) {
	e2eharness.RaiseConnCostLimit(t)
	bin, runner := selfHostServer(t, e2eharness.PerConnectionCostServerSource(0))
	start := func() (int, string) {
		cmd := binCmd(runner, bin)
		addr, _ := e2eharness.StartInheritedServer(t, cmd)
		return cmd.Process.Pid, addr
	}
	e2eharness.CheckPerConnectionCostFlat(t, start, 0)
}

// With the per-client cap on, an accept looks up its peer's count instead of
// walking the connection table.
func TestSelfHostServePerConnectionCostFlatPerIPCap(t *testing.T) {
	e2eharness.RaiseConnCostLimit(t)
	bin, runner := selfHostServer(t, e2eharness.PerConnectionCostServerSource(100))
	start := func() (int, string) {
		cmd := binCmd(runner, bin)
		addr, _ := e2eharness.StartInheritedServer(t, cmd)
		return cmd.Process.Pid, addr
	}
	e2eharness.CheckPerConnectionCostFlat(t, start, 64)
}

func TestSelfHostServeMaxConnectionsFloor(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.MaxConnectionsFloorServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckMaxConnectionsFloor(t, addr)
}

func TestSelfHostServeInitProvidedState(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.InitStateServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckInitState(t, addr)
}

func TestSelfHostServeInitConfigAliased(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.InitStateAliasedServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckInitState(t, addr)
}

func TestSelfHostServeHandleOnly(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.HandleOnlyServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckHandleOnly(t, addr)
}

func TestSelfHostServeDynErrorHandler(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.DynErrorHandlerServerSource())
	cmd := binCmd(runner, bin)
	addr, stderrPath := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckDynErrorHandler(t, addr, stderrPath)
}

func TestSelfHostServeDynErrorHandlerAliased(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.DynErrorHandlerAliasedServerSource())
	cmd := binCmd(runner, bin)
	addr, stderrPath := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckDynErrorHandler(t, addr, stderrPath)
}

func TestSelfHostServeResultHandler(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.ResultHandlerServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckResultHandler(t, addr)
}

func TestSelfHostServeStatefulResultHandler(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.StatefulResultHandlerServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckStatefulResultHandler(t, addr)
}

func TestSelfHostWasiCliHandlerProgramBuilds(t *testing.T) {
	cli, stdlib := witSelfHostCLI(t)
	dir := t.TempDir()
	prog := filepath.Join(dir, "handler.fern")
	if err := os.WriteFile(prog, []byte(e2eharness.HandleOnlyServerSource()), 0o644); err != nil {
		t.Fatal(err)
	}
	wat := filepath.Join(dir, "handler.wat")
	if msg, err := exec.Command(cli, "-target", "wasm32-wasi", "-emit", "asm", "-o", wat, prog, stdlib).CombinedOutput(); err != nil {
		t.Fatalf("self-host CLI: %v\n%s", err, msg)
	}
	text, err := os.ReadFile(wat)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`serve__run\b`).Match(text) || strings.Contains(string(text), "__supervise") {
		t.Fatal("the wasm32-wasi handler program does not serve through serve.run alone")
	}
}

func TestSelfHostServeShutdownHook(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.ShutdownHookServerSource())
	cmd := binCmd(runner, bin)
	addr, stderrPath := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckShutdownHook(t, cmd, addr, stderrPath)
}

func TestSelfHostServeShutdownHookSigint(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.ShutdownHookServerSource())
	cmd := binCmd(runner, bin)
	addr, stderrPath := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckShutdownHookOnSigint(t, cmd, addr, stderrPath)
}

func TestSelfHostServePerIPCap(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.PerIPCapServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckPerIPCap(t, addr)
}

func TestSelfHostServePerIPCapManyPeers(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the peers dial from 127.0.0.2 and up, which only Linux routes to loopback by default")
	}
	bin, runner := selfHostServer(t, e2eharness.PerIPCapServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckPerIPCapManyPeers(t, addr)
}

func TestSelfHostServeFileBody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "served.txt")
	if err := os.WriteFile(path, []byte(e2eharness.FileBodyContent), 0o644); err != nil {
		t.Fatal(err)
	}
	bin, runner := selfHostServer(t, e2eharness.FileBodyServerSource(path))
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckFileBody(t, addr)
}

func TestSelfHostServeBinaryBody(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.BinaryBodyServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckBinaryBody(t, addr)
}

func TestSelfHostServeResponseFields(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.ResponseFieldsServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckResponseFields(t, addr)
}

func TestSelfHostServeStreamingBody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(path, e2eharness.StreamingBodyContent(), 0o644); err != nil {
		t.Fatal(err)
	}
	bin, runner := selfHostServer(t, e2eharness.StreamingBodyServerSource(path))
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckStreamingBody(t, addr)
}

func TestSelfHostServeAcceptDistribution(t *testing.T) {
	held := selfHostRaiseNofile(t, 4096+128) - 128
	if held > 4096 {
		held = 4096
	}
	bin, runner := selfHostServer(t, e2eharness.AcceptDistributionServerSource(0, 4))
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckAcceptDistribution(t, addr, 4, held)
}

// The supervisor binds a listener per worker on Linux, and the kernel
// steers each connection to the listener of the CPU it arrives on.
func TestSelfHostServeAcceptDistributionOwnListeners(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("a listener per worker is the default on Linux only")
	}
	if runtime.NumCPU() < 4 {
		t.Skipf("the burst dials from four CPUs; this host has %d", runtime.NumCPU())
	}
	held := selfHostRaiseNofile(t, 4096+128) - 128
	if held > 4096 {
		held = 4096
	}
	port := e2eharness.ReservedPort(t)
	bin, runner := selfHostServer(t, e2eharness.AcceptDistributionServerSource(port, 4))
	e2eharness.StartServerProcess(t, binCmd(runner, bin))
	e2eharness.CheckAcceptDistributionEven(t, fmt.Sprintf("127.0.0.1:%d", port), 4, held)
}

func selfHostRaiseNofile(t *testing.T, want uint64) int {
	t.Helper()
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &lim); err != nil {
		t.Fatalf("getrlimit: %v", err)
	}
	if lim.Cur < want {
		lim.Cur = want
		if lim.Cur > lim.Max {
			lim.Cur = lim.Max
		}
		if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &lim); err != nil {
			t.Fatalf("setrlimit: %v", err)
		}
	}
	if lim.Cur < 256 {
		t.Skipf("the descriptor limit is %d; the measurement needs hundreds", lim.Cur)
	}
	return int(lim.Cur)
}

func TestSelfHostSupervisedServeHandlerStallsItsWorker(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.StallServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckHandlerStallsItsWorker(t, addr)
}

func TestSelfHostFetchDeadline(t *testing.T) {
	silentPort, livePort := e2eharness.FetchDeadlineUpstreams(t)
	bin, runner := selfHostServer(t, e2eharness.FetchDeadlineSource(silentPort, livePort))
	e2eharness.CheckFetchDeadline(t, binCmd(runner, bin))
}

func TestSelfHostServeLimits(t *testing.T) {
	bin, runner := selfHostServer(t, e2eharness.LimitsServerSource())
	cmd := binCmd(runner, bin)
	addr, _ := e2eharness.StartInheritedServer(t, cmd)
	e2eharness.CheckServeLimits(t, addr)
}
