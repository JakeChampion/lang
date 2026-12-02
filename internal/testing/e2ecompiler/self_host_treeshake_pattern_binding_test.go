package e2ecompiler

import "testing"

// Each receiver is a name that a pattern binds, and a later `let` gives the
// same name another type. The tree-shaker must keep `Conn.with_n` (#18590).
const treeshakePatternBindingProg = `struct Conn { n: i64, tag: string }
struct Other { v: i32 }

function (c: Conn) with_n(n: i64): Conn {
  return Conn { ...c, n: n };
}

function after_let_else(o: Option[Conn], x: i32): i64 {
  let Some(kept) = o else {
    return 0i64;
  };
  let c = kept.with_n(x as i64);
  if (x > 100) {
    let kept = Other { v: x };
    return kept.v as i64;
  }
  return c.n;
}

function after_if_let(o: Option[Conn], x: i32): i64 {
  if let Some(kept) = o {
    return kept.with_n(x as i64).n;
  }
  let kept = Other { v: x };
  return kept.v as i64;
}

function after_match(o: Option[Conn], x: i32): i64 {
  match (o) {
    Some(kept) => {
      return kept.with_n(x as i64).n;
    },
    None => {}
  }
  let kept = Other { v: x };
  return kept.v as i64;
}

function after_tuple(p: (Conn, i32), x: i32): i64 {
  let (kept, _) = p;
  let c = kept.with_n(x as i64);
  if (x > 100) {
    let kept = Other { v: x };
    return kept.v as i64;
  }
  return c.n;
}

function main(): i32 {
  let c = Conn { n: 1i64, tag: "c" + 1.to_string() };
  if (after_let_else(Some(c), 5) != 5i64 || after_if_let(Some(c), 6) != 6i64) {
    return 1;
  }
  if (after_match(Some(c), 7) != 7i64 || after_tuple((c, 0), 8) != 8i64) {
    return 2;
  }
  return 0;
}
`

func TestSelfHostTreeshakeKeepsPatternBoundReceiver(t *testing.T) {
	selfHostRunOnEveryTarget(t, treeshakePatternBindingProg)
}
