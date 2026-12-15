package e2ecompiler

import "testing"

// Slices of i32 and i64 arrays, and joins of two strings, copy each length
// from 0 up past several 64-byte passes of __fern_memcpy. Each element is
// checked against the formula that made it.
const memcpyLengths = `
import "std/array";
import "std/utf8";

@noinline function words32(n: i32): i32[] {
  let a = __alloc_i32(n);
  for i in 0..n { a = a.with(i, i * 7 + 1); }
  return a;
}

@noinline function words64(n: i32): i64[] {
  let a = __alloc_i64(n);
  for i in 0..n { a = a.with(i, (i * 5 + 3) as i64); }
  return a;
}

@noinline function letters(n: i32, k: i32): string {
  let b = __alloc_u8(n);
  for i in 0..n { b = b.with(i, (97 + (i + k) % 26) as u8); }
  let Ok(s) = utf8.from_bytes(b) else { return "!"; };
  return s;
}

function main(): i32 {
  let a = words32(300);
  let w = words64(300);
  for lo in 0..4 {
    for n in 0..200 {
      let p = array.slice(a, lo, lo + n);
      if (p.len() != n) { return 2; }
      for i in 0..n { if (p[i] != (lo + i) * 7 + 1) { return 3; } }
      let q = array.slice(w, lo, lo + n);
      if (q.len() != n) { return 4; }
      for i in 0..n { if (q[i] != ((lo + i) * 5 + 3) as i64) { return 5; } }
    }
  }
  let tails = [0, 1, 7, 8, 15, 16, 31, 32, 33, 63, 64, 65, 100];
  for n in 0..150 {
    for m in tails {
      let c = letters(n, 0) + letters(m, 5);
      let bs = c.bytes();
      if (bs.len() != n + m) { return 6; }
      for i in 0..n { if (bs[i] != (97 + i % 26) as u8) { return 7; } }
      for j in 0..m { if (bs[n + j] != (97 + (j + 5) % 26) as u8) { return 8; } }
    }
  }
  return 53;
}
`

func TestSelfHostMemcpyLengths(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, memcpyLengths, target, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1"); code != 53 {
			t.Errorf("%s: exit %d, want 53\n%s", target, code, stderr)
		}
	}
}
