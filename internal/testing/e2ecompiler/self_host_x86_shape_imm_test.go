package e2ecompiler

import "testing"

func TestSelfHostVariantTestReadsShapeAsImmediateX86_64(t *testing.T) {
	runX86ShapeCases(t, []shapeCase{
		{
			name: "match-arms",
			src: `enum Shape { Circle(i32), Square(i32), Dot }
@noinline function area(s: Shape): i32 {
    match (s) {
        Shape.Circle(r) => { return 3 * r * r; },
        Shape.Square(w) => { return w * w; },
        Shape.Dot => { return 1; }
    }
    return 0;
}
@noinline function make(shapes: Shape[], k: i32): Shape[] {
    if (k == 0) { return shapes.append(Shape.Circle(k + 2)); }
    if (k == 1) { return shapes.append(Shape.Square(k + 2)); }
    return shapes.append(Shape.Dot);
}
function main(): i32 {
    let shapes = make(make(make([], 0), 1), 2);
    return area(shapes[0]) + area(shapes[1]) + area(shapes[2]);
}`,
			want: 12 + 9 + 1,
			has: map[string][]string{
				"area": {`\n    movl -4\(%r[a-z0-9]+\), %e[a-z0-9]+\n`, `\n    cmpq \$65537, %r[a-z0-9]+\n`},
				"make": {`\n    movl \$65537, -4\(%r[a-z0-9]+\)\n`},
			},
			lacks: map[string][]string{
				"area": {`leaq \.S[0-9]+\(%rip\)`},
				"make": {`cmpq \$\.S`},
			},
		},
	})
}
