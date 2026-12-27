package e2ecompiler

import (
	"strings"
	"testing"
)

const uniquePushProg = "@noinline function zeros(own out: i32[], n: i32): i32[] { let i: i32 = 0; while (i < n) { out = out.append(i); i = i + 1; } return out; }\n" +
	"function main(): i32 { let z: i32[] = zeros([], 300); return z.len() - 300 + z[299] - 200; }\n"

func TestSelfHostUniquePushSkipsCountTest(t *testing.T) {
	cli := newStrictCLI(t)
	for _, tc := range []struct{ target, countTest string }{
		{"x86-64-linux", "movl -8(%rdi), %ecx"},
		{"arm64-linux", "ldur w3, [x0, #-8]"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			body := asmFuncBody(t, cli.emit(t, tc.target, uniquePushProg), "__fn_zeros")
			if n := strings.Count(body, tc.countTest); n != 0 {
				t.Errorf("%d push count tests in zeros, want 0 (the check before the loop covers every push):\n%s", n, body)
			}
			if n := rcIsUniqueSites(body); n != 1 {
				t.Errorf("%d uniqueness checks in zeros, want 1 before the loop:\n%s", n, body)
			}
		})
	}
	if got, _ := cli.runX86(t, cli.emit(t, "x86-64-linux", uniquePushProg)); got != 99 {
		t.Errorf("x86-64 exited %d, want 99", got)
	}
	t.Run("arm64-run", func(t *testing.T) {
		arm64gcc, qemu := arm64Tooling(t)
		if got, _ := runArm64(t, arm64gcc, qemu, cli.emit(t, "arm64-linux", uniquePushProg)); got != 99 {
			t.Errorf("exited %d, want 99", got)
		}
	})
	t.Run("wasm", func(t *testing.T) {
		if got, _ := runWasm(t, cli.emit(t, "wasm32-wasi", uniquePushProg)); got != 99 {
			t.Errorf("exited %d, want 99", got)
		}
	})
}

// Each function has blocks between its entry and the write in its loop: a
// helper that the compiler puts in place, or an inner loop that also writes.
const uniqueLoopProg = `function before(out: u8[], n: i32): i32 {
  if (n < 1) { return 0; }
  return out[n - 1] as i32;
}
@noinline function chain(own out: u8[], n: i32, m: i32): u8[] {
  let p = before(out, n);
  while (n < m) {
    p = p * 3 & 255;
    out = out.with(n, p as u8);
    n += 1;
  }
  return out;
}
@noinline function rows(own out: u8[], n: i32, wide: i32): u8[] {
  let i = 0;
  while (i < n) {
    let j = 1;
    while (j < wide) {
      out = out.with(i + j, (i + j) as u8);
      j += 1;
    }
    out = out.with(i, 7 as u8);
    i += wide;
  }
  return out;
}
function main(): i32 {
  let a = chain([1, 2, 3, 4, 5, 6], 1, 6);
  let b = rows([1, 2, 3, 4, 5, 6], 6, 3);
  if (b[3] != 7 as u8 || b[5] != 5 as u8) { return 1; }
  return a[4] as i32;
}
`

func TestSelfHostUniqueCheckLeavesTheLoop(t *testing.T) {
	cli := newStrictCLI(t)
	asm := cli.emit(t, "x86-64-linux", uniqueLoopProg)
	for _, name := range []string{"__fn_chain", "__fn_rows"} {
		body := asmFuncBody(t, asm, name)
		loop := strings.Index(body, ".p2align 6")
		if loop < 0 {
			t.Fatalf("no loop in %s:\n%s", name, body)
		}
		if n := strings.Count(body[loop:], "cmpl $1, -8("); n != 0 {
			t.Errorf("%d uniqueness checks in the loop of %s, want 0:\n%s", n, name, body)
		}
	}
	if got, _ := cli.runX86(t, asm); got != 81 {
		t.Errorf("x86-64 exited %d, want 81", got)
	}
}
