package e2eharness

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const connCostHeld = 3000

// The two servers are measured in turn, so a change in the speed of the machine
// reaches both. Other work only adds to the cost, so the least sample counts.
const connCostSamples = 6

const connCostTicks = 25

const connCostCycles = 2000

const connCostRatio = 1.5

// PerConnectionCostServerSource serves with a per-client cap of perIP, and 0
// turns the cap off.
func PerConnectionCostServerSource(perIP int) string {
	return fmt.Sprintf(`import "std/http";
import "std/serve";
import "std/platform";
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    if (req.path == "/count") {
        return http.ok(__heap_alloc_count().to_string());
    }
    return http.ok("hello");
}
function main(): i32 {
    return serve.exit_code(serve.run(0, serve.Config { ...serve.config(), max_connections: 16384, max_connections_per_ip: %d, keep_alive_requests: 1000000000 }, handle));
}
`, perIP)
}

type connCost struct {
	request, cycle, allocs float64
}

func RaiseConnCostLimit(t *testing.T) {
	t.Helper()
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &lim); err != nil {
		t.Fatal(err)
	}
	if lim.Max < 2*connCostHeld+512 {
		t.Skipf("the descriptor limit %d is under the %d the held connections need", lim.Max, 2*connCostHeld+512)
	}
	lim.Cur = lim.Max
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &lim); err != nil {
		t.Fatal(err)
	}
}

type connCostServer struct {
	pid  int
	addr string
	conn net.Conn
	r    *bufio.Reader
}

func startConnCostServer(t *testing.T, start func() (int, string)) *connCostServer {
	t.Helper()
	pid, addr := start()
	WaitServerReady(t, addr)
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	s := &connCostServer{pid: pid, addr: addr, conn: c, r: bufio.NewReader(c)}
	for i := 0; i < 2000; i++ {
		s.request(t)
	}
	for i := 0; i < 500; i++ {
		s.cycle(t)
	}
	return s
}

func (s *connCostServer) request(t *testing.T) {
	t.Helper()
	_ = s.conn.SetDeadline(time.Now().Add(time.Minute))
	if _, err := fmt.Fprint(s.conn, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	connCostRead(t, s.r)
}

func (s *connCostServer) cycle(t *testing.T) {
	t.Helper()
	connCostCycle(t, s.addr, "/")
}

// hold opens connCostHeld connections that send one request each and then stay
// idle. With peers above 0, they come from that many loopback addresses.
func (s *connCostServer) hold(t *testing.T, peers int) {
	t.Helper()
	for i := 0; i < connCostHeld; i++ {
		d := net.Dialer{Timeout: 5 * time.Second}
		if peers > 0 {
			d.LocalAddr = &net.TCPAddr{IP: net.IPv4(127, 0, 0, byte(2+i%peers))}
		}
		c, err := d.Dial("tcp", s.addr)
		if err != nil {
			t.Fatalf("holding connection %d: %v", i, err)
		}
		t.Cleanup(func() { c.Close() })
		_ = c.SetDeadline(time.Now().Add(time.Minute))
		if _, err := fmt.Fprint(c, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		connCostRead(t, bufio.NewReader(c))
	}
}

// CheckPerConnectionCostFlat compares a server that holds connCostHeld idle
// connections with one that holds none. With peers above 0, a per-client cap
// sees that many peer keys.
func CheckPerConnectionCostFlat(t *testing.T, start func() (pid int, addr string), peers int) {
	t.Helper()
	quiet := startConnCostServer(t, start)
	full := startConnCostServer(t, start)
	full.hold(t, peers)
	var alone, busy connCost
	alone.request, busy.request = connCostPair(t, quiet, full, (*connCostServer).request)
	alone.cycle, busy.cycle = connCostPair(t, quiet, full, (*connCostServer).cycle)
	alone.allocs = quiet.allocations(t)
	busy.allocs = full.allocations(t)
	t.Logf("alone: %.4f ticks/request, %.4f ticks/cycle, %.2f allocations/cycle", alone.request, alone.cycle, alone.allocs)
	t.Logf("%d held: %.4f ticks/request, %.4f ticks/cycle, %.2f allocations/cycle", connCostHeld, busy.request, busy.cycle, busy.allocs)
	if busy.allocs > alone.allocs+1 {
		t.Errorf("a connection cycle allocates %.2f times with %d connections open and %.2f with none: closing or accepting one rebuilds the table", busy.allocs, connCostHeld, alone.allocs)
	}
	if busy.request > alone.request*connCostRatio {
		t.Errorf("a keep-alive request costs %.2f times as much with %d idle connections open: a loop pass walks every open connection", busy.request/alone.request, connCostHeld)
	}
	if busy.cycle > alone.cycle*connCostRatio {
		t.Errorf("a connection cycle costs %.2f times as much with %d idle connections open", busy.cycle/alone.cycle, connCostHeld)
	}
}

func connCostPair(t *testing.T, a, b *connCostServer, step func(*connCostServer, *testing.T)) (float64, float64) {
	t.Helper()
	leastA, leastB := math.Inf(1), math.Inf(1)
	for i := 0; i < connCostSamples; i++ {
		leastA = min(leastA, a.sample(t, step))
		leastB = min(leastB, b.sample(t, step))
	}
	return leastA, leastB
}

func (s *connCostServer) sample(t *testing.T, step func(*connCostServer, *testing.T)) float64 {
	t.Helper()
	start := procTicks(t, s.pid)
	n := 0
	for {
		for i := 0; i < 100; i++ {
			step(s, t)
		}
		n += 100
		if d := procTicks(t, s.pid) - start; d >= connCostTicks {
			return float64(d) / float64(n)
		}
	}
}

func (s *connCostServer) allocations(t *testing.T) float64 {
	t.Helper()
	a := connCostCount(t, s.addr)
	b := connCostCount(t, s.addr)
	for i := 0; i < connCostCycles; i++ {
		s.cycle(t)
	}
	z := connCostCount(t, s.addr)
	return float64(z-b-(b-a)) / connCostCycles
}

func procTicks(t *testing.T, pid int) int64 {
	t.Helper()
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(b[strings.LastIndexByte(string(b), ')')+1:]))
	user, _ := strconv.ParseInt(fields[11], 10, 64)
	sys, _ := strconv.ParseInt(fields[12], 10, 64)
	return user + sys
}

func connCostCycle(t *testing.T, addr, path string) string {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(time.Minute))
	if _, err := fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n", path); err != nil {
		t.Fatal(err)
	}
	return connCostRead(t, bufio.NewReader(c))
}

func connCostCount(t *testing.T, addr string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(connCostCycle(t, addr, "/count"), 10, 64)
	if err != nil {
		t.Fatalf("/count: %v", err)
	}
	return n
}

func connCostRead(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	resp, err := http.ReadResponse(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("answered %d", resp.StatusCode)
	}
	return string(body)
}
