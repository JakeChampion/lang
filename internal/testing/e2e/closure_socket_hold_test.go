package e2e

import (
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// closureSocketHoldSrc calls a closure with a socket that the caller closes
// after the call. A different closure of the program grows its first
// parameter in place, so the compiler holds the first argument of a closure
// call that is not at its last use. A socket is a descriptor number with its
// close count above bit 31, and it has no count to hold. The second and the
// third socket have a close count above zero.
const closureSocketHoldSrc = `import "std/dns";
import "std/result";
` + e2eharness.NetImports + e2eharness.NetCalls + `
@noinline
function grown(f: (u8[], i32) => i32, buf: u8[]): i32 {
  return f(buf, 1) + buf.len();
}

@noinline
function with_socket(port: i32, work: (Socket, i32) => i32): i32 {
  match (dns.dial("127.0.0.1", port, dns.dial_options())) {
    Ok(sock) => {
      let got = work(sock, 2);
      let closed = net_close(sock);
      return got + closed;
    },
    Err(e) => {
      return -100;
    }
  }
}

function main(): i32 {
  let l = net_listen_any(0);
  let port = net_port(l);
  let n = 0;
  for i in 0..2 {
    n = n + grown(if (i % 2 == 0) {
      (b: u8[], k: i32): i32 => {
        let more = b;
        for j in 0..k + 2 {
          more = more.append(7u8);
        }
        return more.len() + k;
      }
    } else {
      (b: u8[], k: i32): i32 => { return b.len() + k; }
    }, [1u8, 2u8]);
  }
  if (n != 13) { return 1; }
  let total = 0;
  for i in 0..3 {
    total = total + with_socket(port, if (i % 2 == 0) {
      (s: Socket, k: i32): i32 => { return k + 1; }
    } else {
      (s: Socket, k: i32): i32 => { return k + (if (net_port(s) > 0) { 10 } else { 0 }); }
    });
  }
  if (total != 18) { return 2; }
  return 42;
}
`

func TestClosureCallDoesNotHoldASocket(t *testing.T) {
	runs := map[string]func(*testing.T, string) int{
		"x86-64": func(t *testing.T, src string) int { _, code := compileAndRunX86_64(t, src); return code },
		"arm64":  func(t *testing.T, src string) int { _, code := compileAndRunArm64(t, src); return code },
	}
	for name, run := range runs {
		t.Run(name, func(t *testing.T) {
			if got := run(t, closureSocketHoldSrc); got != 42 {
				t.Fatalf("%s: got %d, want 42", name, got)
			}
		})
	}
}
