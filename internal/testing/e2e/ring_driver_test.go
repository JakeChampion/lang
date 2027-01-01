package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const ringDriverProbe = `import "std/clock";
import "std/async";
import "std/errno";
import "std/reactor";
import "std/time";
import "std/i32";
` + e2eharness.NetImports + e2eharness.NetCalls + `
function pairs(d: async.RealDriver, ms: i32): i32[] {
  return d.wait(64, Some(time.duration_millis(ms)));
}

function main(): i32 {
  let d: async.RealDriver = async.real_driver_io_uring();
  print("ring " + d.io_uring().to_string());
  let any: u8[] = [0u8, 0u8, 0u8, 0u8];
  let ln: Socket = net_listen(any, 0, 64, false);
  let port: i32 = net_port(ln);
  let _ = d.watch(ln.fd, reactor.READ.with(reactor.EXCLUSIVE));
  let c0: Socket = net_dial([127u8, 0u8, 0u8, 1u8], port, false);
  let ex: i32[] = pairs(d, 2000);
  print("exclusive listener " + (ex.len() == 2 && ex[0] == ln.fd && ex[1] == 1).to_string());
  print("exclusive again " + match (d.watch(ln.fd, reactor.READ.with(reactor.EXCLUSIVE))) { Ok(_) => "0", Err(e) => "-" + errno.of(e).to_string() });
  net_close(net_accept(ln));
  net_close(c0);
  let _ = d.watch(ln.fd, reactor.READ);
  let c: Socket = net_dial([127u8, 0u8, 0u8, 1u8], port, false);
  let got: i32[] = pairs(d, 2000);
  print("listener " + (got.len() == 2 && got[0] == ln.fd && got[1] == 1).to_string());
  let a: Socket = net_accept(ln);
  let _ = d.watch(a.fd, reactor.READ);
  net_write(c, [104u8, 101u8, 108u8, 108u8, 111u8]);
  let first: i32[] = pairs(d, 2000);
  print("readable " + (first.len() == 2 && first[0] == a.fd && (first[1] & 1) == 1).to_string());
  let again: i32[] = pairs(d, 100);
  print("unread reported again " + (again.len() == 2 && again[0] == a.fd).to_string());
  let buf: u8[] = [0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8];
  let n: i32 = net_read(a, buf);
  print("read " + n.to_string() + " then " + pairs(d, 100).len().to_string());
  let _ = d.watch(a.fd, reactor.READ.with(reactor.WRITE));
  let w: i32[] = pairs(d, 2000);
  print("writable " + (w.len() == 2 && w[0] == a.fd && (w[1] & 2) == 2).to_string());
  d.unwatch(a.fd);
  net_write(c, [109u8, 111u8, 114u8, 101u8]);
  print("unwatched " + pairs(d, 100).len().to_string());
  let _ = d.watch(a.fd, reactor.READ);
  let back: i32[] = pairs(d, 2000);
  print("watched anew " + (back.len() == 2 && back[0] == a.fd).to_string());
  net_read(a, buf);
  print("drained " + pairs(d, 100).len().to_string());
  let _ = net.shutdown(c, net.Write);
  let half: i32[] = pairs(d, 2000);
  print("half-closed readable, not hung up " + (half.len() == 2 && half[0] == a.fd && half[1] == 1).to_string());
  print("end of stream " + net_read(a, buf).to_string());
  d.unwatch(a.fd);
  let cs: Socket[] = [];
  let accs: Socket[] = [];
  let i: i32 = 0;
  while (i < 40) {
    let ci: Socket = net_dial([127u8, 0u8, 0u8, 1u8], port, false);
    let ai: Socket = net_accept(ln);
    let tries: i32 = 0;
    while (ai.fd < 0 && tries < 200) {
      clock.sleep_millis(5 as i64);
      ai = net_accept(ln);
      tries = tries + 1;
    }
    let _ = d.watch(ai.fd, reactor.READ);
    net_write(ci, [120u8]);
    cs = cs.append(ci);
    accs = accs.append(ai);
    i = i + 1;
  }
  let seen: i32[] = [];
  let waits: i32 = 0;
  while (seen.len() < 40 && waits < 50) {
    let evs: i32[] = pairs(d, 2000);
    let j: i32 = 0;
    while (j * 2 < evs.len()) {
      let fd: i32 = evs[j * 2];
      if (fd != ln.fd && !seen.contains(fd)) {
        seen = seen.append(fd);
        for s in accs {
          if (s.fd == fd) {
            net_read(s, buf);
          }
        }
      }
      j = j + 1;
    }
    waits = waits + 1;
  }
  print("forty " + seen.len().to_string());
  for s in accs {
    d.unwatch(s.fd);
    net_close(s);
  }
  for s in cs {
    net_close(s);
  }
  d.unwatch(ln.fd);
  net_close(c);
  net_close(a);
  net_close(ln);
  print("close " + d.close().to_string());
  return 0;
}
`

const ringDriverRest = "exclusive listener true\nexclusive again -22\nlistener true\nreadable true\nunread reported again true\nread 5 then 0\nwritable true\nunwatched 0\nwatched anew true\ndrained 0\nhalf-closed readable, not hung up true\nend of stream 0\nforty 40\nclose 0\n"

func writeRingDriverProbe(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "ring_probe.fern")
	if err := os.WriteFile(src, []byte(ringDriverProbe), 0o644); err != nil {
		t.Fatal(err)
	}
	return src
}

func checkRingDriver(t *testing.T, out []byte, err error, ring bool) {
	t.Helper()
	want := "ring false\n" + ringDriverRest
	if ring {
		want = "ring true\n" + ringDriverRest
	}
	if err != nil || string(out) != want {
		t.Fatalf("probe: %v\n%s\nwant:\n%s", err, out, want)
	}
}

func TestRingDriverX86_64(t *testing.T) {
	bin := buildFernCLI(t)
	qemu := x86QemuOrEmpty(t)
	if qemu != "" {
		t.Skip("qemu-user has no io_uring; the x86-64 leg needs a native host")
	}
	src := writeRingDriverProbe(t)
	out := filepath.Join(filepath.Dir(src), "ring_probe.bin")
	if o, err := exec.Command(bin, "-target", "x86-64-linux", "-o", out, src).CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, o)
	}
	got, err := runX86Bin(qemu, out).CombinedOutput()
	checkRingDriver(t, got, err, true)
}

func TestRingDriverInterp(t *testing.T) {
	bin := buildLangBinForInterp(t)
	src := writeRingDriverProbe(t)
	got, err := exec.Command(bin, "-interp", src).CombinedOutput()
	checkRingDriver(t, got, err, false)
}

func TestRingDriverArm64(t *testing.T) {
	bin := buildFernCLI(t)
	qemu := arm64QemuOrEmpty(t)
	src := writeRingDriverProbe(t)
	out := filepath.Join(filepath.Dir(src), "ring_probe.arm64")
	if o, err := exec.Command(bin, "-target", "arm64-linux", "-o", out, src).CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, o)
	}
	cmd := exec.Command(out)
	if qemu != "" {
		cmd = exec.Command(qemu, out)
	}
	got, err := cmd.CombinedOutput()
	checkRingDriver(t, got, err, qemu == "")
}

const ringRecvProbe = `import "std/clock";
import "std/async";
import "std/reactor";
import "std/time";
import "std/i32";
` + e2eharness.NetImports + e2eharness.NetCalls + `
function pairs(d: async.RealDriver, ms: i32): i32[] {
  return d.wait(64, Some(time.duration_millis(ms)));
}

function text(buf: u8[], n: i32): string {
  if (n <= 0) {
    return n.to_string();
  }
  return unsafe { string_from_bytes_unchecked(buf.take(n)) };
}

function pattern(seed: i32, n: i32): u8[] {
  let out: u8[] = __alloc_u8(n);
  let i: i32 = 0;
  while (i < n) {
    out = out.with(i, ((i + seed) % 251) as u8);
    i = i + 1;
  }
  return out;
}

function find(xs: Socket[], x: i32): i32 {
  let i: i32 = 0;
  while (i < xs.len()) {
    if (xs[i].fd == x) {
      return i;
    }
    i = i + 1;
  }
  return -1;
}

function main(): i32 {
  let d: async.RealDriver = async.real_driver_io_uring();
  print("ring " + d.io_uring().to_string());
  let any: u8[] = [0u8, 0u8, 0u8, 0u8];
  let ln: Socket = net_listen(any, 0, 64, false);
  let port: i32 = net_port(ln);
  let c: Socket = net_dial([127u8, 0u8, 0u8, 1u8], port, false);
  let a: Socket = net_accept(ln);
  let tries: i32 = 0;
  while (a.fd < 0 && tries < 200) {
    clock.sleep_millis(5 as i64);
    a = net_accept(ln);
    tries = tries + 1;
  }
  let _ = net.set_nonblocking(a, true);
  let _ = d.watch(a.fd, reactor.READ.with(reactor.AHEAD));
  let buf: u8[] = __alloc_u8(4096);
  net_write(c, [104u8, 101u8, 108u8, 108u8, 111u8]);
  let first: i32[] = pairs(d, 2000);
  print("readable " + (first.len() == 2 && first[0] == a.fd && (first[1] & 1) == 1).to_string());
  print("read " + text(buf, d.recv_into(a, buf)) + " then " + pairs(d, 100).len().to_string());
  net_write(c, [97u8, 98u8, 99u8]);
  pairs(d, 2000);
  let again: i32[] = pairs(d, 100);
  print("unread reported again " + (again.len() == 2 && again[0] == a.fd).to_string());
  let small: u8[] = [0u8, 0u8];
  print("pieces " + text(small, d.recv_into(a, small)) + " " + text(small, d.recv_into(a, small)) + " " + d.recv_into(a, small).to_string());
  net_write(c, [111u8, 110u8, 101u8]);
  pairs(d, 2000);
  let _ = d.watch(a.fd, reactor.READ);
  net_write(c, [116u8, 119u8, 111u8]);
  clock.sleep_millis(50 as i64);
  print("in order " + text(buf, d.recv_into(a, buf)));
  let _ = d.watch(a.fd, reactor.READ.with(reactor.AHEAD));
  let forty: Socket[] = [];
  let accs: Socket[] = [];
  let i: i32 = 0;
  while (i < 40) {
    let ci: Socket = net_dial([127u8, 0u8, 0u8, 1u8], port, false);
    let ai: Socket = net_accept(ln);
    let t: i32 = 0;
    while (ai.fd < 0 && t < 200) {
      clock.sleep_millis(5 as i64);
      ai = net_accept(ln);
      t = t + 1;
    }
    let _ = net.set_nonblocking(ai, true);
    forty = forty.append(ci);
    accs = accs.append(ai);
    i = i + 1;
  }
  i = 0;
  while (i < 40) {
    net_write(forty[i], pattern(i, 32768));
    i = i + 1;
  }
  i = 0;
  while (i < 40) {
    let _ = d.watch(accs[i].fd, reactor.READ.with(reactor.AHEAD));
    i = i + 1;
  }
  let got: i32[] = [];
  let bad: i32 = 0;
  i = 0;
  while (i < 40) {
    got = got.append(0);
    i = i + 1;
  }
  let whole: i32 = 0;
  let waits: i32 = 0;
  while (whole < 40 && waits < 2000) {
    let evs: i32[] = pairs(d, 2000);
    let j: i32 = 0;
    while (j * 2 < evs.len()) {
      let k: i32 = find(accs, evs[j * 2]);
      if (k >= 0) {
        let n: i32 = d.recv_into(accs[k], buf);
        while (n > 0) {
          let m: i32 = 0;
          while (m < n) {
            if (buf[m] != ((got[k] + m + k) % 251) as u8) {
              bad = bad + 1;
            }
            m = m + 1;
          }
          got = got.with(k, got[k] + n);
          if (got[k] == 32768) {
            whole = whole + 1;
          }
          n = d.recv_into(accs[k], buf);
        }
      }
      j = j + 1;
    }
    waits = waits + 1;
  }
  print("forty streams whole " + whole.to_string() + " out of order " + bad.to_string());
  let _ = net.shutdown(c, net.Write);
  pairs(d, 2000);
  print("end of stream " + d.recv_into(a, buf).to_string());
  for s in accs {
    d.unwatch(s.fd);
    net_close(s);
  }
  for s in forty {
    net_close(s);
  }
  d.unwatch(a.fd);
  net_close(a);
  net_close(c);
  net_close(ln);
  print("close " + d.close().to_string());
  return 0;
}
`

const ringRecvRest = "readable true\nread hello then 0\nunread reported again true\npieces ab c -11\nin order onetwo\nforty streams whole 40 out of order 0\nend of stream 0\nclose 0\n"

func runRingRecvProbe(t *testing.T, leg string) {
	t.Helper()
	src := filepath.Join(t.TempDir(), "ring_recv.fern")
	if err := os.WriteFile(src, []byte(ringRecvProbe), 0o644); err != nil {
		t.Fatal(err)
	}
	var cmd *exec.Cmd
	ring := false
	switch leg {
	case "interp":
		cmd = exec.Command(buildLangBinForInterp(t), "-interp", src)
	case "x86-64-linux":
		if x86QemuOrEmpty(t) != "" {
			t.Skip("qemu-user has no io_uring; the x86-64 leg needs a native host")
		}
		out := filepath.Join(filepath.Dir(src), "ring_recv.bin")
		if o, err := exec.Command(buildFernCLI(t), "-target", leg, "-o", out, src).CombinedOutput(); err != nil {
			t.Fatalf("build failed: %v\n%s", err, o)
		}
		cmd, ring = exec.Command(out), true
	case "arm64-linux":
		qemu := arm64QemuOrEmpty(t)
		out := filepath.Join(filepath.Dir(src), "ring_recv.arm64")
		if o, err := exec.Command(buildFernCLI(t), "-target", leg, "-o", out, src).CombinedOutput(); err != nil {
			t.Fatalf("build failed: %v\n%s", err, o)
		}
		cmd, ring = exec.Command(out), qemu == ""
		if qemu != "" {
			cmd = exec.Command(qemu, out)
		}
	}
	got, err := cmd.CombinedOutput()
	want := "ring " + map[bool]string{true: "true", false: "false"}[ring] + "\n" + ringRecvRest
	if err != nil || string(got) != want {
		t.Fatalf("probe: %v\n%s\nwant:\n%s", err, got, want)
	}
}

func TestRingRecvX86_64(t *testing.T) { runRingRecvProbe(t, "x86-64-linux") }
func TestRingRecvInterp(t *testing.T) { runRingRecvProbe(t, "interp") }
func TestRingRecvArm64(t *testing.T)  { runRingRecvProbe(t, "arm64-linux") }

const ringZcProbe = `import "std/clock";
import "std/async";
import "std/reactor";
import "std/time";
import "std/i32";
` + e2eharness.NetImports + e2eharness.NetCalls + `
function pattern(n: i32): u8[] {
  let out: u8[] = __alloc_u8(n);
  let i: i32 = 0;
  while (i < n) {
    out = out.with(i, (i % 251) as u8);
    i = i + 1;
  }
  return out;
}

function read_back(c: Socket, n: i32, from: i32): bool {
  let buf: u8[] = __alloc_u8(n);
  let got: i32 = 0;
  while (got < n) {
    let piece: u8[] = __alloc_u8(n - got);
    let r: i32 = net_read(c, piece);
    if (r <= 0) {
      return false;
    }
    let i: i32 = 0;
    while (i < r) {
      if (piece[i] != ((from + got + i) % 251) as u8) {
        return false;
      }
      i = i + 1;
    }
    got = got + r;
  }
  return true;
}

function send(d: async.RealDriver, a: Socket, c: Socket, data: u8[], from: i32): string {
  let s: i32 = d.send_zc(a, data, from);
  if (s < 0) {
    return "refused " + s.to_string();
  }
  let ev: i32[] = d.wait(64, Some(time.duration_millis(2000)));
  let reported: bool = ev.len() == 2 && ev[0] == a.fd && (ev[1] & 2) == 2;
  let r: i32 = d.zc_result(s);
  let ok: bool = read_back(c, r, from);
  let tries: i32 = 0;
  while (!d.zc_notified(s) && tries < 50) {
    d.wait(64, Some(time.duration_millis(100)));
    tries = tries + 1;
  }
  return "reported " + reported.to_string() + " wrote " + r.to_string() + " read " + ok.to_string() + " notified " + d.zc_notified(s).to_string() + " released " + d.zc_release(s).to_string();
}

function main(): i32 {
  let d: async.RealDriver = async.real_driver_io_uring();
  print("ring " + d.io_uring().to_string());
  let any: u8[] = [0u8, 0u8, 0u8, 0u8];
  let ln: Socket = net_listen(any, 0, 64, false);
  let c: Socket = net_dial([127u8, 0u8, 0u8, 1u8], net_port(ln), false);
  let a: Socket = net_accept(ln);
  let tries: i32 = 0;
  while (a.fd < 0 && tries < 200) {
    clock.sleep_millis(5 as i64);
    a = net_accept(ln);
    tries = tries + 1;
  }
  let _ = net.set_nonblocking(a, true);
  let _ = d.watch(a.fd, reactor.AHEAD);
  let data: u8[] = pattern(32768);
  print("whole " + send(d, a, c, data, 0));
  print("half " + send(d, a, c, data, 16384));
  d.unwatch(a.fd);
  net_close(a);
  net_close(c);
  net_close(ln);
  print("close " + d.close().to_string());
  return 0;
}
`

func runRingZcProbe(t *testing.T, leg string) {
	t.Helper()
	src := filepath.Join(t.TempDir(), "ring_zc.fern")
	if err := os.WriteFile(src, []byte(ringZcProbe), 0o644); err != nil {
		t.Fatal(err)
	}
	var cmd *exec.Cmd
	ring := false
	switch leg {
	case "interp":
		cmd = exec.Command(buildLangBinForInterp(t), "-interp", src)
	case "x86-64-linux":
		if x86QemuOrEmpty(t) != "" {
			t.Skip("qemu-user has no io_uring; the x86-64 leg needs a native host")
		}
		out := filepath.Join(filepath.Dir(src), "ring_zc.bin")
		if o, err := exec.Command(buildFernCLI(t), "-target", leg, "-o", out, src).CombinedOutput(); err != nil {
			t.Fatalf("build failed: %v\n%s", err, o)
		}
		cmd, ring = exec.Command(out), true
	case "arm64-linux":
		qemu := arm64QemuOrEmpty(t)
		out := filepath.Join(filepath.Dir(src), "ring_zc.arm64")
		if o, err := exec.Command(buildFernCLI(t), "-target", leg, "-o", out, src).CombinedOutput(); err != nil {
			t.Fatalf("build failed: %v\n%s", err, o)
		}
		cmd, ring = exec.Command(out), qemu == ""
		if qemu != "" {
			cmd = exec.Command(qemu, out)
		}
	}
	got, err := cmd.CombinedOutput()
	want := "ring false\nwhole refused -95\nhalf refused -95\nclose 0\n"
	if ring {
		want = "ring true\nwhole reported true wrote 32768 read true notified true released 0\nhalf reported true wrote 16384 read true notified true released 0\nclose 0\n"
	}
	if err != nil || string(got) != want {
		t.Fatalf("probe: %v\n%s\nwant:\n%s", err, got, want)
	}
}

func TestRingZcX86_64(t *testing.T) { runRingZcProbe(t, "x86-64-linux") }
func TestRingZcInterp(t *testing.T) { runRingZcProbe(t, "interp") }
func TestRingZcArm64(t *testing.T)  { runRingZcProbe(t, "arm64-linux") }
