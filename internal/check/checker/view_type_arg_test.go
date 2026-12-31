package checker

import "testing"

func TestAViewTypeIsAnExplicitTypeArgument(t *testing.T) {
	for _, src := range []string{
		`struct P { x: i32 }
function id[T](x: T): T { return x; }
function main(): i32 { let ps: P[] = [P { x: 1 }]; let v: [P] = ps; return id[[P]](v).len(); }`,
		`function id[T](x: T): T { return x; }
function main(): i32 { let xs: i32[] = [1]; let v: [i32] = xs; return id[[i32]](v).len(); }`,
		`struct P { x: i32 }
struct C { n: i32 }
function (c: C) of[T](x: T): T { return x; }
function main(): i32 { let ps: P[] = [P { x: 1 }]; let v: [P] = ps; let c = C { n: 0 }; return c.of[[P]](v).len(); }`,
	} {
		if err := checkSource(t, src); err != nil {
			t.Errorf("%s\n%v", src, err)
		}
	}
}
