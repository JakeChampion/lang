package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// An unmodified std/serve program, built for arm64-linux, serves HTTP as a
// user process of the kernel (#15096). Its sockets, its epoll instance and
// its signalfd are std/user_process descriptors over a std/user_net listener
// on the virtio-net interface. When three connections have closed, the
// kernel sends SIGTERM, and the program stops cleanly.
var netProcessMainSrc = strings.Replace(processKernelSrc, "import \"std/virtio_rng\";\n", "import \"std/virtio_rng\";\nimport \"std/ip\";\nimport \"std/user_net\";\nimport \"std/virtio_net\";\n", 1) + `
// The first virtio-mmio transport of the device tree with a network device.
function find_net(t: fdt.Tree): Option[virtio.Device] {
  for i in 0..t.nodes.len() {
    for s in t.property_strings(i, "compatible") {
      if (s == "virtio,mmio") {
        let Some(r) = t.reg(i, 0) else {
          continue;
        };
        match (virtio.probe(r.address as usize)) {
          Some(d) => {
            if (d.id() == virtio.ID_NET) {
              return Some(d);
            }
          },
          None => {}
        }
      }
    }
  }
  return None;
}

function main(): i32 {
  let Some(b) = boot(8192 as usize) else {
    print("no boot");
    return 1;
  };
  let Ok(t) = fdt.parse(board.device_tree()) else {
    print("no device tree");
    return 1;
  };
  let Some(d) = find_net(t) else {
    print("no virtio-net device");
    return 1;
  };
  let Some(n) = virtio_net.open(d, b.f, b.kernel) else {
    print("virtio-net did not open");
    return 1;
  };
  let Some(page) = b.f.alloc() else {
    print("no page for the arp cache");
    return 1;
  };
  let iface = ip.open(n, [10u8, 0u8, 2u8, 15u8], [10u8, 0u8, 2u8, 2u8], page);
  let free = b.f.free_count();
  let Some(started) = load(b, "/bin/srv", ["/bin/srv"]) else {
    return 1;
  };
  let p = started.with_net(user_net.new(iface, 1000 as u32));
  let line: u8[] = [];
  let stopping = false;
  let running = true;
  while (running) {
    let (q, stop) = p.run();
    p = q;
    match (stop) {
      Output(fd, bytes) => {
        line = print_lines("/bin/srv", fd, line, bytes);
      },
      Exited(status) => {
        print("/bin/srv exit " + status.to_string());
        running = false;
      },
      Killed(why) => {
        print("/bin/srv killed: " + why);
        running = false;
      },
      Interrupted => {},
      Waiting => {
        if (!stopping && p.closed_connections() >= 3) {
          print("sending SIGTERM after " + p.closed_connections().to_string() + " connections");
          p = p.signal(15);
          stopping = true;
        }
      }
    }
  }
  release(b, "/bin/srv", p, free);
  board.power_off(0);
  return 0;
}
`

// The program serves on port 80 until SIGTERM or SIGINT.
const netProcessServerSrc = `import "std/http";
import "std/platform";
import "std/serve";

function main(): i32 {
  let r = serve.run(80, serve.config(), (req: HttpRequest, host: platform.Host): HttpResponse => http.ok("hello from fern"));
  return serve.exit_code(r);
}
`

// A server that calls bind on each connection it accepts. The call gives
// EINVAL, and the connection still reaches its own peer.
const netProcessBindSrc = `const REPLY: string = "HTTP/1.1 200 OK\r\nContent-Length: 15\r\nConnection: close\r\n\r\nhello from fern";

function main(): i32 {
  let addr = __alloc(16);
  for i in 0..16 {
    __store_u8(addr + i as usize, 0);
  }
  __store_u8(addr, 2);
  __store_u8(addr + 3, 80);
  let buf = __alloc(4096);
  let out = __alloc(REPLY.len());
  for i in 0..REPLY.len() {
    __store_u8(out + i as usize, REPLY[i] as i32);
  }
  let s = __syscall3(198, 2, 1, 0);
  if (__syscall3(200, s, addr as i64, 16) != 0 || __syscall3(201, s, 8, 0) != 0) {
    return 1;
  }
  if (__syscall3(200, s, addr as i64, 16) != -22) {
    return 4;
  }
  for k in 0..3 {
    let c = __syscall4(242, s, 0, 0, 0);
    if (__syscall3(200, c, addr as i64, 16) != -22) {
      return 5;
    }
    if (__syscall3(63, c, buf as i64, 4096) <= 0) {
      return 2;
    }
    if (__syscall3(64, c, out as i64, REPLY.len() as i64) != REPLY.len() as i64) {
      return 3;
    }
    let ended = __syscall3(210, c, 1, 0);
    while (__syscall3(63, c, buf as i64, 4096) > 0) {}
    let closed = __syscall3(57, c, 0, 0);
  }
  return 0;
}
`

func TestSelfHostKernelServesFromAProcessOnQemu(t *testing.T) {
	serveFromAProcess(t, buildSelfHostCLI(t).compileCmd, netProcessServerSrc, "sending SIGTERM after 3 connections\n")
}

func TestSelfHostKernelBindOfAConnectionOnQemu(t *testing.T) {
	// The runtime compiler, which admits the raw system calls.
	runtime := e2eharness.RuntimeCLI(t)
	compile := func(target, out, src string, flags ...string) *exec.Cmd {
		return exec.Command(runtime, append([]string{"-target", target, "-o", out}, append(flags, src)...)...)
	}
	serveFromAProcess(t, compile, netProcessBindSrc)
}

// serveFromAProcess builds program with compile, runs it as /bin/srv, gets three replies from it, and
// checks that the console has each of wants and a clean exit.
func serveFromAProcess(t *testing.T, compile func(target, out, src string, flags ...string) *exec.Cmd, program string, wants ...string) {
	t.Helper()
	qemu := e2eharness.QemuSystem(t, "qemu-system-aarch64")
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	path, srv := filepath.Join(dir, "srv.fern"), filepath.Join(dir, "srv")
	if err := os.WriteFile(path, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg, err := compile("arm64-linux", srv, path).CombinedOutput(); err != nil {
		t.Fatalf("build srv: %v\n%s", err, msg)
	}
	image, err := os.ReadFile(srv)
	if err != nil {
		t.Fatal(err)
	}
	archive := processInitrd(t, cli, dir, nil, map[string][]byte{"srv": image})
	src := writeTickProgram(t, processBoardSrc, netProcessMainSrc)
	kernel := filepath.Join(dir, "kernel.img")
	if msg, err := cli.compileCmd("arm64-kernel", kernel, src, "-ram", imageRAM, "-emit", "image").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, msg)
	}
	port := freeTCPPort(t)
	args := []string{"-M", "virt,gic-version=3", "-cpu", e2eharness.Arm64BaselineCPU, "-m", "256M",
		"-nographic", "-monitor", "none", "-kernel", kernel, "-initrd", archive,
		"-global", "virtio-mmio.force-legacy=false",
		"-netdev", fmt.Sprintf("user,id=n0,hostfwd=tcp:127.0.0.1:%d-10.0.2.15:80", port),
		"-device", "virtio-net-device,netdev=n0", "-device", "virtio-rng-device"}
	console, err := fetchHTTPThrough(t, qemu, port, args...)
	if err != nil {
		t.Fatalf("qemu: %v; console:\n%s", err, console)
	}
	for _, want := range append(wants, "/bin/srv exit 0\n", "/bin/srv gave back its frames true\n") {
		if !strings.Contains(string(console), want) {
			t.Errorf("console:\n%s\nwant %q", console, want)
		}
	}
}
