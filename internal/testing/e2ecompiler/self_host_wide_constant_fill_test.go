package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// Each loop fills a new array, so sembytecopy turns it into a fill. An i64
// constant holds its value in its spelling, and its imm is 0. A fill of zeros
// into a new array goes away, so a fill must read the spelling to tell a
// zero from another value.
const wideConstantFillProgram = `@noinline
function fill_minus_one(n: i32): i64[] {
  let a = __alloc_i64(n);
  for v in 0..n {
    a = a.with(v, -1i64);
  }
  return a;
}

@noinline
function fill_seven(n: i32): i64[] {
  let a = __alloc_i64(n);
  for v in 0..n {
    a = a.with(v, 7i64);
  }
  return a;
}

@noinline
function fill_hex(n: i32): i64[] {
  let a = __alloc_i64(n);
  for v in 0..n {
    a = a.with(v, 0xFFi64);
  }
  return a;
}

@noinline
function fill_wide(n: i32): i64[] {
  let a = __alloc_i64(n);
  for v in 0..n {
    a = a.with(v, 4294967296i64);
  }
  return a;
}

@noinline
function fill_zero(n: i32): i64[] {
  let a = __alloc_i64(n);
  for v in 0..n {
    a = a.with(v, 0i64);
  }
  return a;
}

@noinline
function fill_i32(n: i32): i32[] {
  let a = __alloc_i32(n);
  for v in 0..n {
    a = a.with(v, -1);
  }
  return a;
}

function main(): i32 {
  print(fill_minus_one(5)[4].to_string());
  print(fill_seven(5)[0].to_string());
  print(fill_hex(5)[2].to_string());
  print(fill_wide(5)[3].to_string());
  print(fill_zero(5)[1].to_string());
  print(fill_i32(5)[4].to_string());
  return 0;
}
`

const wideConstantFillWant = "-1\n7\n255\n4294967296\n0\n-1\n"

func TestSelfHostWideConstantFill(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "wide_fill.fern")
	if err := os.WriteFile(src, []byte(wideConstantFillProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "wide-fill-"+tg.target)
		h.compileWith(t, tg, src, bin)
		out, code := h.runProduced(t, tg, bin)
		if code != 0 || out != wideConstantFillWant {
			t.Errorf("%s: exit %d, output %q, want %q", tg.target, code, out, wideConstantFillWant)
		}
	}
	wasmtime := e2eharness.Wasmtime(t)
	wasm := filepath.Join(dir, "wide-fill.wasm")
	if out, err := exec.Command(h.cli, "-target", "wasm32-wasi", "-o", wasm, src, h.stdlib).CombinedOutput(); err != nil {
		t.Fatalf("wasm32-wasi: %v\n%s", err, out)
	}
	out, err := exec.Command(wasmtime, wasm).Output()
	if err != nil || string(out) != wideConstantFillWant {
		t.Errorf("wasm32-wasi: %v, output %q, want %q", err, out, wideConstantFillWant)
	}
}
