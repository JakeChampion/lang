package e2ecompiler

import "testing"

// Each loop writes some elements of an array in one chain of `with`, and each
// write after the first reads another element of the array. A division, a
// branch or a call is between a write and the next read, so the read cannot
// move above the write. The read reads the result of the write, and no write
// copies the array (#21613). A read of the element that a write changed stays
// a read of the array from before the write.
const forwardReadProg = `function level(v: u8, k: i32): u8 {
  return ((v as i32 * k + 3) % 251) as u8;
}

function bent(v: u8, k: i32): u8 {
  if (v > 100u8) {
    return (v as i32 / k) as u8;
  }
  return (v as i32 + k) as u8;
}

@noinline function far(v: u8): u8 {
  return v + 1u8;
}

// A division is between each write and the next read.
@noinline function divided(own out: u8[], n: i32): u8[] {
  for k in 0..n / 4 {
    let i = 4 * k;
    out = out.with(i, level(out[i], 7)).with(i + 1, level(out[i + 1], 7)).with(i + 2, level(out[i + 2], 7));
  }
  return out;
}

// A branch is between each write and the next read.
@noinline function branched(own out: u8[], n: i32): u8[] {
  for k in 0..n / 4 {
    let i = 4 * k;
    out = out.with(i, bent(out[i], 3)).with(i + 1, bent(out[i + 1], 3)).with(i + 2, bent(out[i + 2], 3));
  }
  return out;
}

// A call is between each write and the next read. The last write reads the
// length.
@noinline function called(own out: u8[], n: i32): u8[] {
  for k in 0..n / 4 {
    let i = 4 * k;
    out = out.with(i, far(out[i])).with(i + 1, far(out[i + 1])).with(i + 2, far(out[i + 2])).with(i + 3, (out.len() % 200) as u8);
  }
  return out;
}

// The second write reads the element that the first write changed. It reads
// the value from before the first write.
@noinline function same(own out: u8[], n: i32): u8[] {
  for k in 0..n / 4 {
    let i = 4 * k;
    out = out.with(i, level(out[i], 7)).with(i + 1, level(out[i], 5));
  }
  return out;
}

// The index of the read is the index of the first write only at run time.
@noinline function maybe_same(own out: u8[], i: i32, j: i32): u8[] {
  return out.with(i, far(out[i])).with(i + 1, far(out[j]));
}

@noinline function texts(own out: string[], n: i32): string[] {
  for k in 0..n / 2 {
    let i = 2 * k;
    out = out.with(i, out[i] + "a" + (i % 7).to_string()).with(i + 1, out[i + 1] + "b" + (i / 2 % 3).to_string());
  }
  return out;
}

// On one path, a second write takes the result of the first write before
// the read.
@noinline function taken(xs: u8[], c: boolean): u8[] {
  let a = xs.with(0, 9u8);
  if (c) {
    a = a.with(1, far(a[1]));
  }
  return a.with(2, level(xs[3], 2));
}

// The array is a parameter that the caller keeps. The first write copies
// it, and each other write changes the copy.
@noinline function lent(xs: u8[]): u8[] {
  return xs.with(0, far(xs[0])).with(1, far(xs[1])).with(2, far(xs[2]));
}

@noinline function given(own xs: u8[]): u8[] {
  return xs.with(0, far(xs[0])).with(1, far(xs[1])).with(2, far(xs[2]));
}

@noinline function named(xs: string[]): string[] {
  return xs.with(0, xs[0] + "a").with(1, xs[1] + "b").with(2, xs[1]);
}

function kept(): i32 {
  let a: u8[] = [10u8, 20u8, 30u8, 40u8];
  let before = __heap_alloc_count();
  let b = given(lent(a));
  let made = __heap_alloc_count() - before;
  if (a[0] != 10u8 || a[1] != 20u8 || a[2] != 30u8 || b[0] != 12u8 || b[1] != 22u8 || b[2] != 32u8 || b[3] != 40u8) {
    return 6;
  }
  let w = ["x", "y", "z"];
  let t = named(w);
  if (w[0] + w[1] + w[2] != "xyz" || t[0] + " " + t[1] + " " + t[2] != "xa yb y") {
    return 7;
  }
  // One copy of the array of the caller.
  return if (made > 1 as i64) { 8 } else { 0 };
}

function filled(n: i32): u8[] {
  let out = __alloc_u8(n);
  for i in 0..n {
    out = out.with(i, (i * 37 % 256) as u8);
  }
  return out;
}

function sum(xs: [u8]): i32 {
  let s = 0;
  for i in 0..xs.len() {
    s = (s * 31 + xs[i] as i32) % 1000003;
  }
  return s;
}

function words(n: i32): string[] {
  let out: string[] = [];
  for i in 0..n {
    out = out.append("w" + i.to_string());
  }
  return out;
}

function main(): i32 {
  let n = 4000;
  let a = filled(n);
  let before = __heap_alloc_count();
  let s = same(called(branched(divided(a, n), n), n), n);
  let made = __heap_alloc_count() - before;
  if (sum(s) != 422589) {
    return 1;
  }
  // 2 and 2 make the read and the first write one element. 4 and 7 do not.
  if (sum(maybe_same(maybe_same(filled(16), 2, 2), 4, 7)) != 357656) {
    return 3;
  }
  let t = texts(texts(words(64), 64), 64);
  if (t[0] != "w0a0a0" || t[1] != "w1b0b0" || t[62] != "w62a6a6" || t[63] != "w63b1b1") {
    return 4;
  }
  let base = filled(8);
  if (sum(taken(base, true)) != 466763 || sum(taken(base, false)) != 965746 || sum(base) != 192751) {
    return 5;
  }
  let borrowed = kept();
  if (borrowed != 0) {
    return borrowed;
  }
  if (__rc_underflow_count() != 0) {
    return 99;
  }
  // No write of the four loops copies the array.
  if (made > 8 as i64) {
    return 2;
  }
  return 0;
}
`

// Each target gives the exit code of the interpreter and a census with no
// leak.
var forwardReadRows = []leakRow{{"forward_read", forwardReadProg, true}}

func TestSelfHostReadAfterWriteReadsItsResultX86_64(t *testing.T) {
	runLeakRowsX86_64(t, forwardReadRows)
}

func TestSelfHostReadAfterWriteReadsItsResultArm64(t *testing.T) {
	runLeakRowsArm64(t, forwardReadRows)
}

func TestSelfHostReadAfterWriteReadsItsResultWasm(t *testing.T) {
	runLeakRowsWasm(t, forwardReadRows)
}
