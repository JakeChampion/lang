package e2ecompiler

import "testing"

// A read of an array after an atomic that changed it gives the new number.
const atomicArrayWriteSrc = `@noinline function bump(xs: u8[]): i32 {
  let before = xs[0] as i32;
  unsafe { let was = __atomic_add("64.seqcst", __bytes_data(xs), 5i64); }
  before * 1000 + xs[0] as i32
}
@noinline function swap(xs: u8[]): i32 {
  let before = xs[0] as i32;
  unsafe { let was = __atomic_cas("64.seqcst", __bytes_data(xs), 6i64, 9i64); }
  before * 1000 + xs[0] as i32
}
function main(): i32 {
  let xs = __alloc_u8(8).with(0, 1u8);
  if bump(xs) != 1006 { return 1; }
  if swap(xs) != 6009 { return 2; }
  42
}
`

// A read of an array after a task switch gives what the other task wrote.
const parkArrayWriteSrc = `import "std/async";
import "std/clock";
import "std/time";
import "std/async/park";
import "std/net";

function addr(port: i32): net.SocketAddr { net.socket_addr(net.V4([127u8, 0u8, 0u8, 1u8]), port) }
@noinline function look(buf: u8[]): i32 {
  let before = buf[0] as i32;
  let none: i32[] = [];
  let wake = park.park(none, Some(clock.instant().add(time.duration_millis(5))));
  let after = buf[0] as i32;
  before * 1000 + after
}
function opened(own r: Result[Socket, net.NetError]): Socket { match r { Ok(s) => { return s; }, Err(_) => { unsafe { return __socket_from_fd(-1); } } } }

function main(): i32 {
  let ls = opened(net.listen_at(addr(0), net.ListenOptions { backlog: 4, reuse_port: false }));
  let port = match net.local_port(ls) { Ok(p) => p, Err(_) => 0 };
  let c = opened(net.connect(addr(port)));
  let s = opened(net.accept(ls));
  let buf = __alloc_u8(4);
  let f = async.spawn((): i32 => look(buf));
  let g = async.spawn((): i32 => {
    match net.write(c, "ABC".bytes()) { Ok(n) => n, Err(_) => 0 };
    match net.read(s, buf) { Ok(n) => n, Err(_) => 0 }
  });
  match async.block_on(async.gather([f, g])) { Some(xs) => xs[0] - 23, None => 1 }
}
`

func TestSelfHostArrayReadAfterForeignWrite(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		for _, c := range []struct{ name, source string }{
			{"atomic", atomicArrayWriteSrc},
			{"park", parkArrayWriteSrc},
		} {
			t.Run(target+"/"+c.name, func(t *testing.T) {
				if stderr, code := cli.exitOf(t, c.source, target); code != 42 {
					t.Errorf("exit %d, want 42\n%s", code, stderr)
				}
			})
		}
	}
}
