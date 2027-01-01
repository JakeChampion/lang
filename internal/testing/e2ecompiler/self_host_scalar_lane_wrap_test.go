package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Negative and narrow values return in the lanes of a scalar return and of a
// pair. main checks each value, also after a widening to 64 bits.
const scalarLaneWrapProg = `struct Bits { pos: i32, buf: i32, cnt: i32 }
struct Mixed { a: i32, b: i16, c: u8, d: bool }

// The parameter of the record's type keeps the tuple unsplit, so the i32
// returns in a lane of its own.
@noinline function take(own s: Bits, n: i32): (Bits, i32) {
  return (Bits { ...s, cnt: s.cnt - n }, 0 - n);
}

// Each field returns in a lane: signed, narrow, unsigned and a flag.
@noinline function mixed(x: i32): Mixed {
  return Mixed { a: 0 - x, b: (0 - x * 1000) as i16, c: (x * 100) as u8, d: x > 2 };
}

// The third element returns in the lane of a pair.
@noinline function third(a: string, b: string, n: i32): (string, string, i32) {
  return (a, b, 0 - n);
}

@noinline function read(own s: Bits, n: i32): i32 {
  let (t, v) = take(s, n);
  return v * 4 + t.cnt;
}

@noinline function sum(x: i32): i32 {
  let m = mixed(x);
  let flag = if (m.d) { 1 } else { 0 };
  return m.a + m.b as i32 + m.c as i32 + flag;
}

@noinline function wide(x: i32): i64 {
  let m = mixed(x);
  return (m.a as i64) * 1000000000i64 + (m.b as i64);
}

function main(): i32 {
  if (read(Bits { pos: 1, buf: 2, cnt: 10 }, 7) != 0 - 25) {
    return 1;
  }
  // a = -7, b = -7000, c = 700 mod 256 = 188, d = true.
  if (sum(7) != 0 - 7 - 7000 + 188 + 1) {
    return 2;
  }
  if (wide(7) != 0i64 - 7000007000i64) {
    return 3;
  }
  let (p, q, r) = third("p", "q", 9);
  if (p != "p" || q != "q" || r != 0 - 9 || (r as i64) != 0i64 - 9i64) {
    return 4;
  }
  return 0;
}
`

// A callee extends each narrow lane, so on x86-64 the caller reads the lane
// with no extension of its own (#17967). read keeps one movslq, for its own
// result. sum has no movl of a register onto itself for the flag lane.
func TestSelfHostScalarLaneNeedsNoWrap(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(scalarLaneWrapProg), 0o644); err != nil {
		t.Fatal(err)
	}
	asm, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(asm)
	if body := tailCallBody(t, text, "read"); strings.Count(body, "movslq") != 1 {
		t.Errorf("read has %d movslq, want 1:\n%s", strings.Count(body, "movslq"), body)
	}
	self := regexp.MustCompile(`movl %(e\w+|r\d+d), %(e\w+|r\d+d)\n`)
	for _, m := range self.FindAllStringSubmatch(tailCallBody(t, text, "sum"), -1) {
		if m[1] == m[2] {
			t.Errorf("sum extends the lane in %%%s:\n%s", m[1], tailCallBody(t, text, "sum"))
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, scalarLaneWrapProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
	}
}

// The callee `load` is inline, so the extension of its u32 lane and the decode
// in the caller are in one function. Each reader compares a full register.
const inlineLaneExtendProg = `struct Mixed { f: f64, u: u32, s: i16 }

@noinline function unsigned(m: Mixed): bool { m.u == 4282535431 }

@noinline function signed(m: Mixed): bool { m.s == -2 }

function load(p: usize): Mixed {
  unsafe { Mixed { f: f64_from_bits(__load_i64(p)), u: __load_i32(p + 8) as u32, s: __load_i32(p + 12) as i16 } }
}

@noinline function pass_unsigned(p: usize): bool { unsigned(load(p)) }

@noinline function pass_signed(p: usize): bool { signed(load(p)) }

function main(): i32 {
  unsafe {
    let p = __alloc(16);
    __store_i64(p, f64_bits(1.5));
    __store_i32(p + 8, -12431865);
    __store_i32(p + 12, 65534);
    if !pass_unsigned(p) {
      return 1;
    }
    if !pass_signed(p) {
      return 2;
    }
    __free(p, 16);
  }
  0
}
`

func TestSelfHostInlineScalarLaneKeepsItsExtension(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, inlineLaneExtendProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
	}
}
