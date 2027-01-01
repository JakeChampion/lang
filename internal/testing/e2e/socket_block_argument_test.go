package e2e

import (
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// socketBlockArgumentSrc gives `tcp_close` a block whose value is a socket:
// an `unsafe` block, an `if`, and a `match`. No descriptor is open at these
// numbers, so each close fails.
const socketBlockArgumentSrc = e2eharness.NetImports + e2eharness.NetCalls + `function closed(fd: i32): bool {
  return net_close(unsafe { __socket_from_fd(fd) }) == 0;
}

function either(first: bool): bool {
  return net_close(if (first) { unsafe { __socket_from_fd(901) } } else { unsafe { __socket_from_fd(902) } }) == 0;
}

function one_of(k: i32): bool {
  return net_close(match (k) {
    0 => unsafe { __socket_from_fd(903) },
    _ => unsafe { __socket_from_fd(904) },
  }) == 0;
}

function main(): i32 {
  if (closed(900) || either(true) || either(false) || one_of(0) || one_of(1)) {
    return 1;
  }
  return 42;
}
`

func TestSocketBlockArgument(t *testing.T) {
	runs := map[string]func(*testing.T, string) int{
		"interp":           runInterpExit,
		"self-host-interp": func(t *testing.T, src string) int { _, code := runSelfHostInterp(t, src); return code },
		"x86-64":           func(t *testing.T, src string) int { _, code := compileAndRunX86_64(t, src); return code },
		"arm64":            func(t *testing.T, src string) int { _, code := compileAndRunArm64(t, src); return code },
	}
	for name, run := range runs {
		t.Run(name, func(t *testing.T) {
			if got := run(t, socketBlockArgumentSrc); got != 42 {
				t.Fatalf("%s: got %d, want 42", name, got)
			}
		})
	}
}
