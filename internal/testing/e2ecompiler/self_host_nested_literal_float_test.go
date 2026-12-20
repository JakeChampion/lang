package e2ecompiler

import (
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const selfHostNestedLiteralFloatSrc = `struct Box[T] {
  v: T,
}

struct W[T] {
  b: Box[T],
  c: T,
}

struct P[T] {
  a: T,
  b: T,
}

function part[T](b: Box[T], c: T): T {
  return b.v;
}

function whole[T](w: W[T]): T {
  return w.b.v;
}

function narrow(w: W[f32]): f32 {
  return w.b.v;
}

function main(): i32 {
  let t = W { b: Box { v: 2 }, c: 2.5 };
  print(t.b.v / 4.0);
  let u = W { b: Box { v: 2 }, c: 2.5f64 };
  print(u.b.v / 4.0);
  let w = W { b: Box { v: 2 }, c: 2.5 };
  print(narrow(w) / 4.0f32);
  let x: W[f32] = W { b: Box { v: 2 }, c: 2.5 };
  print(x.b.v / 4.0f32);
  let y = W { b: Box { v: 2 }, c: 2.5 }.b.v;
  print(y / 4.0);
  let z: f32 = W { b: Box { v: 2 }, c: 2.5 }.b.v;
  print(z / 4.0f32);
  let p = P { a: Box { v: 2 }, b: Box { v: 2.5 } };
  print(p.a.v / 4.0);
  let q = W { b: Box { v: 2 }, c: 3 };
  let r: W[i64] = q;
  print(r.b.v);
  print(part(Box { v: 2 }, 2.5) / 4.0);
  let m: f32 = part(Box { v: 2 }, 2.5);
  print(m / 4.0f32);
  print(part(Box { v: 2 }, 2.5f32) / 4.0f32);
  print(part(Box { v: 2 }, 3));
  let n: i64 = part(Box { v: 2 }, 3);
  print(n);
  print(whole(W { b: Box { v: 2 }, c: 2.5 }) / 4.0);
  let o: f32 = whole(W { b: Box { v: 2 }, c: 2.5 });
  print(o / 4.0f32);
  return 0;
}
`

const selfHostNestedLiteralFloatOut = "0.5\n0.5\n0.5\n0.5\n0.5\n0.5\n0.5\n2\n0.5\n0.5\n0.5\n2\n2\n0.5\n0.5\n"

// A float that gives a type parameter its type also gives that type to an
// integer literal in a nested struct literal, in a field and in an argument.
func TestSelfHostNestedStructLiteralBesideFloatRuns(t *testing.T) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			out, code := runSelfHostFusionProgram(t, target, selfHostNestedLiteralFloatSrc)
			if code != 0 || out != selfHostNestedLiteralFloatOut {
				t.Errorf("got exit %d and output %q, want exit 0 and %q", code, out, selfHostNestedLiteralFloatOut)
			}
		})
	}
}
