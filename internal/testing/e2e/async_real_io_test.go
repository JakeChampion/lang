package e2e

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestAsyncGatherFileFds(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	fileA := filepath.Join(dir, "a.txt")
	fileB := filepath.Join(dir, "b.txt")
	for _, p := range []string{fileA, fileB} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("write probe %s: %v", p, err)
		}
	}

	src := fmt.Sprintf(`import "std/filesystem";
import "std/async";

function woken(fd: i32, wake: async.Wake): async.Future[i32] {
    if let Woke(i) = wake { return Ready(fd); }
    return Ready(0 - 1);
}

function start_io(fd: i32): async.Future[i32] {
    let set: i32[] = [fd, 1];
    return Pending(async.Wait { set: set, until: None }, (wake: async.Wake): async.Future[i32] => woken(fd, wake));
}

function main(): i32 {
    match (filesystem.reader("%s")) {
        Ok(ra) => {
            match (filesystem.reader("%s")) {
                Ok(rb) => {
                    let tasks: async.Future[i32][] = [start_io(ra.fd), start_io(rb.fd)];
                    let results: i32[] = async.block_on(async.gather(tasks)).unwrap_or([]);
                    if (results.len() != 2) { return 90; }
                    if (results[0] < 0) { return 91; }
                    if (results[1] < 0) { return 92; }
                    return 42;
                },
                Err(e) => { return 98; }
            }
        },
        Err(e) => { return 99; }
    }
}`, fileA, fileB)

	runAsyncIOProgram(t, bin, dir, "gather_files", src, 42)
}

// The peer accepts and sends nothing, so the socket is writable and never
// readable. A wake names the pair whose interest is ready, in each order of the
// two pairs. A descriptor that is not open wakes its pair at once.
func TestAsyncWaitAnyTwoInterestsOnOneDescriptor(t *testing.T) {
	bin := buildFernCLI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("no free TCP port: %v", err)
	}
	var mu sync.Mutex
	var held []net.Conn
	defer func() {
		ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range held {
			c.Close()
		}
	}()
	go func() {
		for {
			conn, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			mu.Lock()
			held = append(held, conn)
			mu.Unlock()
		}
	}()

	src := fmt.Sprintf(`import "std/async";
import "std/clock";
import "std/time";
`+e2eharness.NetImports+e2eharness.NetCalls+`
function soon(): Option[time.Instant] {
    return Some(clock.instant().add(time.duration_millis(2000)));
}

function index(w: async.Wake): i32 {
    match (w) {
        Woke(i) => { return i; },
        TimedOut => { return 8; },
        Cancelled => { return 9; }
    }
    return 7;
}

function main(): i32 {
    let c: Socket = net_dial([127u8, 0u8, 0u8, 1u8], %d, false);
    if (c.fd < 0) { return 81; }
    let rw: i32[] = [c.fd, 1, c.fd, 2];
    let wr: i32[] = [c.fd, 2, c.fd, 1];
    let bad: i32[] = [9999, 2];
    return index(async.wait_any(rw, soon())) * 100 + index(async.wait_any(wr, soon())) * 10 + index(async.wait_any(bad, soon()));
}`, ln.Addr().(*net.TCPAddr).Port)

	runAsyncIOProgram(t, bin, t.TempDir(), "two_interests", src, 100)
}

func TestAsyncGatherTimers(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()

	src := `import "std/async";
import "std/poll";

function start_timer(ms: i32): async.Future[i32] {
    let set: i32[] = [poll.timer(ms).token, 1];
    return Pending(async.Wait { set: set, until: None }, (wake: async.Wake): async.Future[i32] => Ready(ms));
}

function main(): i32 {
    let tasks: async.Future[i32][] = [start_timer(10), start_timer(15)];
    let results: i32[] = async.block_on(async.gather(tasks)).unwrap_or([]);
    if (results.len() != 2) { return 90; }
    if (results[0] != 10) { return 91; }
    if (results[1] != 15) { return 92; }
    return 42;
}`

	runAsyncIOProgram(t, bin, dir, "gather_timers", src, 42)
}

func TestAsyncRaceTimers(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()

	src := `import "std/async";
import "std/poll";

function start_timer(ms: i32): async.Future[i32] {
    let set: i32[] = [poll.timer(ms).token, 1];
    return Pending(async.Wait { set: set, until: None }, (wake: async.Wake): async.Future[i32] => Ready(ms));
}

function main(): i32 {
    let tasks: async.Future[i32][] = [start_timer(5000), start_timer(10)];
    let won: (i32, i32) = async.block_on(async.race(tasks)).unwrap_or((0 - 1, 0 - 1));
    if (won.1 != 10) { return 91; }
    if (won.0 != 1) { return 92; }
    return 42;
}`

	runAsyncIOProgram(t, bin, dir, "race_timers", src, 42)
}

func TestAsyncWithDeadline(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()

	helper := `import "std/async";
import "std/poll";
import "std/clock";
import "std/time";

function start_timer(ms: i32): async.Future[i32] {
    let set: i32[] = [poll.timer(ms).token, 1];
    return Pending(async.Wait { set: set, until: None }, (wake: async.Wake): async.Future[i32] => Ready(ms));
}
`
	cases := []struct {
		name, body string
		want       int
	}{
		{
			name: "completes_in_time",
			body: `function main(): i32 {
    let tasks: async.Future[i32][] = [start_timer(5)];
    let r: Option[i32][] = async.block_on(async.with_deadline(clock.instant().add(time.duration_millis(5000)), tasks)).unwrap_or([None]);
    match (r[0]) { Some(v) => { return v; }, None => { return 99; } }
}`,
			want: 5,
		},
		{
			name: "times_out",
			body: `function main(): i32 {
    let tasks: async.Future[i32][] = [start_timer(5000)];
    let r: Option[i32][] = async.block_on(async.with_deadline(clock.instant().add(time.duration_millis(20)), tasks)).unwrap_or([Some(0)]);
    match (r[0]) { Some(v) => { return 99; }, None => { return 42; } }
}`,
			want: 42,
		},
	}
	for _, tc := range cases {
		tc := tc
		runAsyncIOProgram(t, bin, dir, "deadline_"+tc.name, helper+tc.body, tc.want)
	}
}

func runAsyncIOProgram(t *testing.T, bin, dir, name, src string, want int) {
	t.Helper()
	backends := []struct {
		target string
		qemu   func(*testing.T) string
		run    func(qemu, bin string, args ...string) *exec.Cmd
	}{
		{"x86-64-linux", x86QemuOrEmpty, runX86Bin},
		{"arm64-linux", arm64QemuOrEmpty, runArm64Bin},
	}
	for _, be := range backends {
		be := be
		t.Run(name+"/"+be.target, func(t *testing.T) {
			qemu := be.qemu(t)
			srcPath := filepath.Join(dir, name+"_"+be.target+".fern")
			if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
				t.Fatalf("write src: %v", err)
			}
			out := filepath.Join(dir, name+"_"+be.target+".bin")
			if o, err := exec.Command(bin, "-target", be.target, "-o", out, srcPath).CombinedOutput(); err != nil {
				t.Fatalf("build failed: %v\n%s", err, o)
			}
			cmd := be.run(qemu, out)
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != want {
				t.Errorf("%s/%s: exit = %d, want %d", name, be.target, code, want)
			}
		})
	}
}
