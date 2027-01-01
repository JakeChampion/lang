package e2e

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestServeH3PeerLimitX86_64(t *testing.T) {
	w := newServeH3World(t)
	clientSrc := filepath.Join(w.dir, "admission.fern")
	clientBin := filepath.Join(w.dir, "admission.bin")
	if err := os.WriteFile(clientSrc, []byte(serveH3AdmissionClient), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(w.fern, "-target", "x86-64-linux", "-o", clientBin, clientSrc).CombinedOutput(); err != nil {
		t.Fatalf("admission client build: %v\n%s", err, out)
	}
	base, err := os.ReadFile(w.src)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, secondIP string
		limit          int
		secondReady    bool
	}{
		{"same_ip_different_ports", "127.0.0.1", 1, false},
		{"room_for_two", "127.0.0.1", 2, true},
		{"limit_disabled", "127.0.0.1", 0, true},
		{"different_ip", "127.0.0.2", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "server.fern")
			bin := filepath.Join(dir, "server.bin")
			cfg := fmt.Sprintf("serve.Config { ...serve.config(), max_connections_per_ip: %d }", tc.limit)
			if err := os.WriteFile(src, []byte(strings.Replace(string(base), "serve.config()", cfg, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(w.fern, "-target", "x86-64-linux", "-o", bin, src).CombinedOutput(); err != nil {
				t.Fatalf("server build: %v\n%s", err, out)
			}
			addr, _ := e2eharness.StartInheritedServer(t, runX86Bin(w.qemu, bin))
			_, port, err := net.SplitHostPort(addr)
			if err != nil {
				t.Fatal(err)
			}
			out, err := runX86Bin(w.qemu, clientBin, port, w.ca, tc.secondIP).CombinedOutput()
			if err != nil {
				t.Fatalf("admission client: %v\n%s", err, out)
			}
			if want := fmt.Sprintf("first=true second=%t\n", tc.secondReady); string(out) != want {
				t.Errorf("admission got %q, want %q", out, want)
			}
		})
	}
}

const serveH3AdmissionClient = `import "std/process";
import "std/time";
import "std/clock";
import "std/net";
import "std/quic/conn";
import "std/http/h3";
import "std/http/h3q";
import "std/tls/verify";
import "std/async";
import "std/string";
import "std/option";
import "std/result";

import "std/rand";
function added(cs: h3q.Conn[], socks: Socket[], cfg: conn.Config, ip: string): Result[(h3q.Conn[], Socket[]), string] {
  let Ok(addr) = net.socket_addr_parse(ip + ":0") else {
    return Err("bad bind address");
  };
  let Ok(sock) = net.udp_socket(addr) else {
    return Err("bind failed");
  };
  let Ok(_) = net.set_nonblocking(sock, true) else {
    return Err("nonblocking failed");
  };
  let q: conn.Conn = conn.client(cfg, rand.bytes(conn.client_entropy(cfg)), clock.instant(), clock.now())?;
  return Ok((cs.append(h3q.client(q, h3.config())), socks.append(sock)));
}

function driven(cs: h3q.Conn[], socks: Socket[], peer: net.SocketAddr, buf: u8[], now: time.Instant): h3q.Conn[] {
  let cur: h3q.Conn[] = cs;
  let i: i32 = 0;
  while (i < cur.len()) {
    let c: h3q.Conn = cur[i];
    let next: h3q.Conn = c.transmit(now);
    let out: u8[][] = next.datagrams();
    next = next.sent();
    c = next;
    for d in out {
      let sent: Result[i32, net.NetError] = net.send_to(socks[i], d, peer);
    }
    let reading: bool = true;
    while (reading) {
      match (net.recv_from(socks[i], buf)) {
        Ok(got) => {
          c = c.receive(buf[0:got.0], now);
        },
        Err(_) => {
          reading = false;
        }
      }
    }
    if let Some(at) = c.deadline() {
      if (now.cmp(at) >= 0) {
        c = c.tick(now);
      }
    }
    cur = cur.with(i, c);
    i = i + 1;
  }
  return cur;
}

function main(): i32 {
  let argv: string[] = process.arguments();
  let Ok(peer) = net.socket_addr_parse("127.0.0.1:" + argv[1]) else {
    return 2;
  };
  let Ok(roots) = verify.roots_from_file(argv[2]) else {
    return 2;
  };
  let cfg: conn.Config = h3q.transport(conn.config([]).client_side("localhost", roots));
  let Ok(first) = added([], [], cfg, "127.0.0.1") else {
    return 3;
  };
  let cs: h3q.Conn[] = first.0;
  let socks: Socket[] = first.1;
  let buf: u8[] = __alloc_u8(65536);
  let started: time.Instant = clock.instant();
  let second_at: time.Instant = started;
  while (clock.elapsed(started).cmp(time.duration_seconds(60)) < 0) {
    let now: time.Instant = clock.instant();
    cs = driven(cs, socks, peer, buf, now);
    if (cs.len() == 1 && cs[0].ready()) {
      let Ok(second) = added(cs, socks, cfg, argv[3]) else {
        return 4;
      };
      cs = second.0;
      socks = second.1;
      second_at = now;
    }
    if (cs.len() == 2 && (cs[1].ready() || now.since(second_at).cmp(time.duration_seconds(8)) >= 0)) {
      if (!cs[0].ready()) {
        return 5;
      }
      print("first=true second=" + cs[1].ready().to_string());
      return 0;
    }
    let woke: async.Wake = async.wait_any([socks[0].fd, 1], Some(clock.instant().add(time.duration_millis(10))));
  }
  eprint("first handshake did not complete");
  return 1;
}
`
