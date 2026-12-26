package e2ecompiler

import "testing"

const compositeFloatArgBefore = "struct Box[T] {\n  v: T,\n}\nfunction g2[T](a: T, b: T): void {}\nfunction r2[T](a: T, b: T): T { return b; }\nfunction main(): i32 {\n  let u: u8 = 1;\n  let x: f32 = 1.0;\n  "

const compositeFloatArgAfter = "\n  return 0;\n}\n"

// A tuple, array or struct literal with a float literal part binds the type
// parameter before one with integer literals only, in each argument order.
// The integer literals then take the float (#20896).
func TestSelfHostCheckCompositeFloatArgumentAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, compositeFloatArgBefore, compositeFloatArgAfter, []string{
		"g2([2], [2.5]);",
		"g2([2.5], [2]);",
		"g2((2, 1), (2.5, 1));",
		"g2(Box { v: 2 }, Box { v: 2.5 });",
		"g2(Box { v: 2.5 }, Box { v: 2 });",
		"g2([[2]], [[2.5]]);",
		"g2([(2, 1)], [(2.5, 1)]);",
		"g2([Box { v: 2 }], [Box { v: 2.5 }]);",
		"let a = r2([2], [2.5]); let g: boolean = a;",
		"let a = r2((2, 1), (2.5, 1)); let g: boolean = a;",
		"let a = r2(Box { v: 2 }, Box { v: 2.5 }); let g: boolean = a;",
		// A typed argument still decides the type parameter.
		"g2([2], [u]);",
		"g2([2.5], [u]);",
		"g2([2.5], [x]);",
		"g2((2, 1), (x, 1));",
		"g2([300], [u]);",
		// An array whose elements do not join binds nothing first.
		"g2([1.5, true], [2]);",
		"let f: u8 = r2([1.5, true], [2]);",
	})
}

func TestSelfHostCompositeFloatArgumentRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, `struct Box[T] {
  v: T,
}

function first[T](a: T, b: T): T {
  return a;
}

function main(): i32 {
  let a = first([2], [2.5]);
  if (a[0] / 4.0 != 0.5) {
    return 1;
  }
  let t = first((2, 1), (2.5, 1));
  if (t.0 / 4.0 != 0.5 || t.1 != 1) {
    return 2;
  }
  let b = first(Box { v: 2 }, Box { v: 2.5 });
  if (b.v / 4.0 != 0.5) {
    return 3;
  }
  let x: f32 = 1.0;
  let d = first([3], [x]);
  if (d[0] / 2.0 != 1.5) {
    return 4;
  }
  let n = first([[2]], [[2.5]]);
  if (n[0][0] / 4.0 != 0.5) {
    return 5;
  }
  return 0;
}
`)
}
