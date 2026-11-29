package e2ecompiler

import "testing"

// A payload of 64 bits returns in a lane. The caller narrows it to 32 bits,
// and `same` compares the full registers.
const wideLaneWrapProg = `@noinline function find(xs: i64[], i: i32): Option[i64] {
  if (i < 0 || i >= xs.len()) {
    return None;
  }
  return Some(xs[i]);
}

@noinline function same(a: i32, b: i32): boolean {
  return a == b;
}

function main(): i32 {
  // 2^32 + 3: the low half is 3.
  match (find([4294967299i64], 0)) {
    Some(x) => {
      if (!same(x as i32, 3)) {
        return 1;
      }
    },
    None => {
      return 2;
    }
  }
  return 0;
}
`

// A wrap that narrows a lane of 64 bits is not the decode of the lane, so the
// caller must keep it. A Socket is such a lane, and its descriptor is the low half.
func TestSelfHostWideLaneKeepsItsWrap(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, wideLaneWrapProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
	}
}
