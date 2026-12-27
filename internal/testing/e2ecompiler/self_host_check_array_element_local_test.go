package e2ecompiler

import "testing"

// A part of a local made of literals only takes the type of the typed value
// beside it in an array literal, and an integer there never becomes a float
// (#21128).
func TestSelfHostCheckArrayElementOfALiteralLocalAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, "function main(): i32 {\n  let y: f64 = 2.5;\n  let u: u8 = 1;\n  ", "\n  return 0;\n}\n", []string{
		"let e = [5]; let f = [e[0], u]; let g: boolean = e;",
		"let e = [Some(5)]; let f = [e[0], Some(u)]; let g: boolean = e;",
		"let e = [Some(5)]; let f = [Some(u), e[0]]; let g: boolean = e;",
		"let e = [(5, 1)]; let f = [e[0], (u, u)]; let g: boolean = e;",
		"let e = [[5]]; let f = [e[0], [u]]; let g: boolean = e;",
		"let e = [Some(5)]; let f: Option[u8][] = [e[0], Some(u)]; let g: boolean = e;",
		"let e = [Some(5)]; let f = [None, e[0], Some(y)];",
		"let e = [5]; let f = [e[0], y]; let g: boolean = e;",
		"let e = [5]; let f = [y, e[0]]; let g: boolean = e;",
		"let e = 5; let f = [e, y]; let g: boolean = e;",
		"let e = [Some(5)]; let f = [Some(y), e[0]];",
		"let e = [(5, 1)]; let f = [e[0], (y, u)]; let g: boolean = e;",
		"let e = [[5]]; let f = [e[0], [y]];",
		"let f = [1, y]; let g: boolean = f;",
	})
}
