package interp

import "testing"

func TestStructCastsToItsAddress(t *testing.T) {
	got := evalProgramValue(t, `struct P { x: i32 }
function same(a: P, b: P): bool {
  unsafe {
    return a as usize == b as usize;
  }
}
function main(): i32 {
  let p = P { x: 1 };
  let q = P { x: 1 };
  let n = 0;
  if same(p, p) { n += 1; }
  if !same(p, q) { n += 2; }
  return n;
}`)
	if got != Number(3) {
		t.Fatalf("got %v, want 3: a struct has the address of itself and not of an equal struct", got)
	}
}
