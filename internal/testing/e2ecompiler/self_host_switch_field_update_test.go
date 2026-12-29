package e2ecompiler

import "testing"

// A match with six arms is a jump through a table. The table reads the tag of
// the record that the function then updates, so the load of the tag must stay
// in front of the jump when the other loads of the record move into the copy.
func TestSelfHostSwitchReadsTheFieldOfAnUpdatedRecord(t *testing.T) {
	const src = `enum K { N, Jump, Pair, Ret, Stop, Table }

struct T { k: K, target: i32, a: i32, b: i32, c: i32, d: i32 }

function is_jump(k: K): boolean {
  return match (k) { N => false, Jump => true, Pair => false, Ret => false, Stop => false, Table => false };
}

@noinline
function redirected(t: T, from: i32, to: i32): T {
  let out = t;
  if (is_jump(out.k) && out.target == from) {
    out = T { ...out, target: to };
  }
  return out;
}

function main(): i32 {
  let n = 0;
  for k in [N, Jump, Pair, Ret, Stop, Table] {
    for from in 0..6 {
      let old = T { k: k, target: 1, a: 2, b: 3, c: 4, d: 5 };
      let r = redirected(old, from, 9);
      let want = if (is_jump(k) && from == 1) { 9 } else { 1 };
      n += 1;
      if (r.target != want || r.a != 2 || r.b != 3 || r.c != 4 || r.d != 5 || is_jump(r.k) != is_jump(k)) {
        print("k " + n.to_string() + " from " + from.to_string() + " gives " + r.target.to_string());
        return n;
      }
    }
  }
  return 0;
}
`
	selfHostRunOnEveryTarget(t, src)
}
