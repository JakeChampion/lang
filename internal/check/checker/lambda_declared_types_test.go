package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestLambdaDeclaredTypesResolve(t *testing.T) {
	const decls = `struct A { v: i32 }
struct B { w: i32 }
enum U { A(A), B(B) }
enum E { X, Y }
function applyU(u: U, f: (U) => i32): i32 { return f(u); }
function applyA(a: A, f: (A) => i32): i32 { return f(a); }
function applyE(e: E, f: (E) => i32): i32 { return f(e); }
function takesU(u: U): i32 { return 1; }
`
	for _, tc := range []struct{ name, src string }{
		{"struct-annotated lambda param", decls + `
function main(): i32 {
    return applyA(A { v: 7 }, (x: A) => x.v);
}`},
		{"enum-annotated U lambda inside a generic function", decls + `
function wrap[T](t: T): i32 { return applyU(A(A { v: 7 }), (x: U) => 1); }
function main(): i32 { return wrap(0i32); }`},
		{"top-level function used as a function value", decls + `
function main(): i32 {
    let h: (U) => i32 = takesU;
    return h(A(A { v: 7 }));
}`},

		{"enum-annotated U lambda param in a non-generic function", decls + `
function main(): i32 {
    return applyU(A(A { v: 7 }), (x: U) => 1);
}`},
		{"enum-annotated U lambda in a let initialiser", decls + `
function main(): i32 {
    let g: (U) => i32 = ((v: U) => takesU(v));
    return g(A(A { v: 7 }));
}`},

		{"enum-annotated lambda param", decls + `
function main(): i32 { return applyE(E.X, (x: E) => 1); }`},

		{"lambda nested inside a lambda", decls + `
function main(): i32 {
    let outer: (i32) => i32 = ((n: i32) => applyU(A(A { v: n }), (x: U) => 1));
    return outer(7);
}`},
		{"lambda inside a nested named function", decls + `
function main(): i32 {
    function inner(): i32 { return applyU(A(A { v: 7 }), (x: U) => 1); }
    return inner();
}`},

		{"let annotation inside a value block", decls + `
function main(): i32 {
    let t: i32 = {
        let h: (U) => i32 = takesU;
        h(A(A { v: 7 }))
    };
    return t;
}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(tc.src)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if _, err := Check(prog); err != nil {
				t.Errorf("checker rejected a valid program: %v", err)
			}
		})
	}
}

func TestLambdaParamUnknownTypeStillReported(t *testing.T) {
	const src = `function main(): i32 {
    let f: (i32) => i32 = ((x: Wibble) => 1);
    return f(1);
}`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	_, err = Check(prog)
	if err == nil {
		t.Fatalf("checker accepted a lambda parameter of an undeclared type")
	}
	if !strings.Contains(err.Error(), "Wibble") {
		t.Errorf("diagnostic does not name the unknown type: %v", err)
	}
}
