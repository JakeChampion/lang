package e2ecompiler

import "testing"

// An array local of literals only has an open element type. A read of an
// option, a tuple or an array element of it, beside a typed value in a second
// array literal, settles the local (#21128).
func TestSelfHostCheckMarkedElementReadAgreesWithGo(t *testing.T) {
	before := "function main(): i32 {\n  let y: f64 = 2.5;\n  let u: u8 = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let e = [Some(5)]; let f = [e[0], Some(u)]; let g: boolean = e;",
		"let e = [Some(5)]; let f = [Some(u), e[0]]; let g: boolean = e;",
		"let e = [Some(5)]; let f = [e[0], Some(u)]; let g: boolean = f;",
		"let e = [Some(5)]; let f = [None, e[0], Some(u)]; let g: boolean = e;",
		"let e = [(5, 1)]; let f = [e[0], (u, u)]; let g: boolean = e;",
		"let e = [[5]]; let f = [e[0], [u]]; let g: boolean = e;",
		"let e = [Some(5), Some(6)]; let f = [e[0], e[1], Some(u)]; let g: boolean = e;",
		"let e = [(5, 2.5)]; let f = [e[0], (u, 1.5 as f32)]; let g: boolean = e;",
		// The literal does not fit the typed value.
		"let e = [Some(300)]; let f = [e[0], Some(u)]; let g: boolean = e;",
		"let e = [Some(5)]; let f = [e[0], Some(\"s\")]; let g: boolean = e;",
		"let e = [Some(5)]; let f = [e[0], Some(300 as u16), Some(u)]; let g: boolean = e;",
		// A literal is before the read, and a value with no payload is beside it.
		"let x = 5; let f = [Some(1), Some(x), Some(y)];",
		"let x = 5; let f = [Some(1), Some(y), Some(x)];",
		"let x = 5; let f = [Some(1), Some(x), Some(2.5)];",
		"let e = [Some(5)]; let f = [Some(1), e[0], Some(y)];",
		"let e = [Ok(5)]; let f = [e[0], Err(\"s\"), Ok(y)]; let g: boolean = f;",
		"let e = [Some(5)]; let f = [None, e[0], Some(y)];",
		"let e = [Some(5)]; let f = [None, e[0], Some(y)]; let g: boolean = e;",
		"let e = [Some(5)]; let f = [e[0], None, Some(y)]; let g: boolean = f;",
		"let e = [Some(5)]; let f = [Some(y), None, e[0]]; let g: boolean = f;",
		"let e = [Some(5)]; let f = [None, None, e[0], Some(y)]; let g: boolean = f;",
		"let e = [Some(5)]; let f = [Some(1), e[0], None, Some(y)]; let g: boolean = f; let h: boolean = e;",
		"let e = [Some(5)]; let f = [None, e[0], Some(2.5)]; let g: boolean = f; let h: boolean = e;",
		"let e = [Ok(5)]; let f = [Err(\"s\"), e[0], Ok(y)]; let g: boolean = f;",
		// A second join finds the local settled.
		"let e = [Some(5)]; let f = [e[0], Some(u)]; let h = [e[0], Some(y)];",
		"let e = [[5]]; let f = [e[0], [u], [y]];",
		// A scalar element and a destination do not change.
		"let e = [5]; let f = [e[0], u]; let g: boolean = e;",
		"let e = [Some(5)]; let f: Option[u8][] = [e[0], Some(u)]; let g: boolean = e;",
		"let e = [Some(5)]; let f = [e[0], Some(y)];",
	})
}

// A value with no payload before the read does not settle the join, and the
// local keeps its integer type.
func TestSelfHostMarkedElementReadBesideNoPayloadRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, `function main(): i32 {
  let y: u8 = 2;
  let e = [Some(5)];
  let f = [None, e[0], Some(y)];
  let total: u8 = 0;
  for v in f {
    match (v) {
      Some(x) => { total = total + x; },
      None => {},
    }
  }
  if (total != 7) {
    return 1;
  }
  match (e[0]) {
    Some(k) => {
      if (k != 5) {
        return 2;
      }
    },
    None => { return 3; },
  }
  return 0;
}
`)
}
