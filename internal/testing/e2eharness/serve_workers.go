package e2eharness

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func WorkersPerCPUServerSource() string {
	return fmt.Sprintf(`import "std/http";
import "std/serve";
import "std/platform";
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    return http.ok("ok");
}
function main(): i32 {
    return serve.exit_code(serve.supervise(0, serve.config(), handle));
}
`)
}

func CheckWorkersPerCPU(t *testing.T, cmd *exec.Cmd, addr string) {
	t.Helper()
	WaitServerReady(t, addr)
	want := runtime.NumCPU()
	pid := cmd.Process.Pid
	limit := time.Now().Add(10 * time.Second)
	var got int
	for {
		kids, err := ChildPIDs(pid)
		if err != nil {
			t.Fatalf("the supervisor's children: %v", err)
		}
		got = len(kids)
		if got == want || time.Now().After(limit) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got != want {
		t.Fatalf("the supervisor has %d workers, want one per processing unit (%d)", got, want)
	}
	conn := rawRequest(t, addr, "/ok", "Connection: close\r\n")
	defer conn.Close()
	if resp := readResponse(t, conn, "/ok with a worker per processing unit"); resp.StatusCode != 200 {
		t.Fatalf("/ok: status %d, want 200", resp.StatusCode)
	}
}

func BurstServerSource() string {
	return fmt.Sprintf(`import "std/http";
import "std/serve";
import "std/time";
import "std/platform";
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    return http.ok("ok");
}
function main(): i32 {
    return serve.exit_code(serve.supervise(0, serve.Config { ...serve.config(), workers: 4, shutdown_grace: time.duration_millis(100 as i64) }, handle));
}
`)
}

func CheckShutdownAfterBurst(t *testing.T, cmd *exec.Cmd, addr string) {
	t.Helper()
	WaitServerReady(t, addr)
	for i := 0; i < 64; i++ {
		conn := rawRequest(t, addr, "/ok", "Connection: close\r\n")
		resp := readResponse(t, conn, fmt.Sprintf("/ok, connection %d", i))
		conn.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("/ok, connection %d: status %d, want 200", i, resp.StatusCode)
		}
	}
	sigterm(t, cmd)
	if code := waitExit(t, cmd, 10*time.Second); code != 0 {
		t.Fatalf("supervisor exit code %d, want 0 once every worker drained", code)
	}
}

func OrphanedWorkersServerSource() string {
	return fmt.Sprintf(`import "std/http";
import "std/serve";
import "std/time";
import "std/platform";
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    return http.ok("ok");
}
function main(): i32 {
    return serve.exit_code(serve.supervise(0, serve.Config { ...serve.config(), workers: 2, shutdown_grace: time.duration_millis(100 as i64) }, handle));
}
`)
}

func CheckWorkersStopWithSupervisor(t *testing.T, cmd *exec.Cmd, addr string) {
	t.Helper()
	WaitServerReady(t, addr)
	pid := cmd.Process.Pid
	var workers []string
	for limit := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		kids, err := ChildPIDs(pid)
		if err != nil {
			t.Fatalf("the supervisor's children: %v", err)
		}
		workers = kids
		if len(workers) == 2 || time.Now().After(limit) {
			break
		}
	}
	if len(workers) != 2 {
		t.Fatalf("the supervisor has %d workers, want 2", len(workers))
	}
	idle := rawRequest(t, addr, "/ok", "")
	defer idle.Close()
	if resp := readResponse(t, idle, "idle /ok"); resp.StatusCode != 200 || resp.Close {
		t.Fatalf("idle /ok: status %d close=%v, want 200 kept", resp.StatusCode, resp.Close)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_, _ = cmd.Process.Wait()
	_ = idle.SetReadDeadline(time.Now().Add(10 * time.Second))
	if n, err := idle.Read(make([]byte, 1)); err == nil || os.IsTimeout(err) {
		t.Fatalf("the idle connection after the supervisor died: %d bytes, %v; want it closed", n, err)
	}
	for _, w := range workers {
		stat := fmt.Sprintf("/proc/%s/stat", w)
		for limit := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			b, err := os.ReadFile(stat)
			if err != nil || strings.Contains(string(b), ") Z ") {
				break
			}
			if time.Now().After(limit) {
				t.Fatalf("worker %s still runs 10 s after its supervisor died: %s", w, b)
			}
		}
	}
	if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		conn.Close()
		t.Fatal("the port still accepts once every worker has exited")
	}
}

func ParentGoneProbe() string {
	return `import "std/clock";
import "std/async";
import "std/errno";
import "std/process";
function main(): i32 {
    let Ok(forked) = process.fork() else { return 1; };
    if let process.InParent(pid) = forked {
        print(pid.number().to_string());
        return 0;
    }
    clock.sleep_millis(500 as i64);
    let drv: async.RealDriver = async.real_driver();
    print((match (drv.watch_parent()) { Ok(_) => 0, Err(e) => -errno.of(e) }).to_string());
    return 0;
}
`
}

func CheckParentGone(t *testing.T, cmd *exec.Cmd, out io.Reader) {
	t.Helper()
	lines := bufio.NewScanner(out)
	if !lines.Scan() {
		t.Fatal("the probe printed no child pid")
	}
	child := strings.TrimSpace(lines.Text())
	var ppid string
	for limit := time.Now().Add(10 * time.Second); ppid == "" || ppid == strconv.Itoa(cmd.Process.Pid); time.Sleep(20 * time.Millisecond) {
		b, err := os.ReadFile(fmt.Sprintf("/proc/%s/stat", child))
		if err != nil {
			t.Fatalf("read the child's stat: %v", err)
		}
		fields := strings.Fields(string(b[strings.LastIndexByte(string(b), ')')+1:]))
		ppid = fields[1]
		if time.Now().After(limit) {
			t.Fatalf("the child's parent is still %s", ppid)
		}
	}
	t.Logf("the child was reparented to %s", ppid)
	want := "0"
	if ppid == "1" {
		want = "-3"
	}
	if !lines.Scan() {
		t.Fatal("the child printed no watch_parent result")
	}
	if got := strings.TrimSpace(lines.Text()); got != want {
		t.Fatalf("watch_parent after the parent exited, reparented to %s: %s, want %s", ppid, got, want)
	}
}
