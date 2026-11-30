package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// A binding of an integer to its declared type keeps the value when it has
// that width, and changes the width when it does not.
const interpScalarBindingProg = `function keep_i64(x: i64): i64 { return x; }
function keep_u64(x: u64): u64 { return x; }
function keep_usize(x: usize): usize { return x; }
function keep_u8(x: u8): u8 { return x; }

function main(): i32 {
  let wide: i64 = -9223372036854775807i64;
  let same: i64 = wide;
  print(keep_i64(same) == wide);
  print(keep_i64(same) / 2i64);

  let big: u64 = 18446744073709551615u64;
  let again: u64 = big;
  print(keep_u64(again) / 2u64);
  let signed: i64 = big as i64;
  print(signed);
  let back: u64 = signed as u64;
  print(back == big);
  print(keep_u64(back) > 1u64);

  let n: usize = 4000000000u32 as usize;
  let m: usize = n;
  print(keep_usize(m) / (2 as usize) == (2000000000 as usize));
  let from_size: u64 = m as u64;
  print(from_size);
  let to_size: usize = from_size as usize;
  print(keep_usize(to_size) == n);

  let b: u8 = 255u8;
  let c: u8 = b;
  print(keep_u8(c) as i32);
  let wrapped: u8 = (c as i32 + 2) as u8;
  print(keep_u8(wrapped) as i32);
  let ch: char = 'A';
  let code: u8 = ch as u8;
  print(keep_u8(code) as i32 + 1);
  let bytes: u8[] = [c, wrapped, code];
  let total: i64 = 0;
  for x in bytes {
    let item: u8 = x;
    total = total + (item as i64);
  }
  print(total);
  return 0;
}
`

const interpScalarBindingWant = `true
-4611686018427387903
9223372036854775807
-1
true
true
true
4000000000
true
255
1
66
321
`

func TestSelfHostInterpScalarBinding(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(interpScalarBindingProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("interp: %v\n%s", err, out)
	}
	if string(out) != interpScalarBindingWant {
		t.Fatalf("interp output:\n%s\nwant:\n%s", out, interpScalarBindingWant)
	}
	native, err := runX86_64Bin(cli.runner, cli.x86Binary(t, src)).Output()
	if err != nil {
		t.Fatalf("x86-64: %v", err)
	}
	if string(native) != interpScalarBindingWant {
		t.Fatalf("x86-64 output:\n%s\nwant:\n%s", native, interpScalarBindingWant)
	}
}
