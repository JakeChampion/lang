package checker

import (
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/parser"
)

const clayoutTrait = `trait CLayout { function c_size(): usize; unsafe function c_load(p: usize): Self; unsafe function (self: Self) c_store(p: usize): (); }
`

// The offsets follow the C rules: each field at the next multiple of its
// size, and the size of the struct at a multiple of its largest field.
func TestCLayoutOffsets(t *testing.T) {
	cases := []struct {
		fields string
		want   []int
	}{
		{"a: u8, b: i32, c: u8, d: f64, e: u32, f: usize, g: f32", []int{0, 4, 8, 16, 24, 32, 40, 48}},
		{"a: i32, b: i32, c: i32, d: i32", []int{0, 4, 8, 12, 16}},
		{"a: u8, b: u8, c: u8", []int{0, 1, 2, 3}},
		{"a: i64, b: u8", []int{0, 8, 16}},
		{"a: u8, b: f32", []int{0, 4, 8}},
		{"a: bool, b: i16, c: u8, d: u16, e: bool", []int{0, 2, 4, 6, 8, 10}},
		{"a: P, b: u8", []int{0, 8, 12}},
		{"a: u8, b: P, c: u8, d: Q, e: bool", []int{0, 4, 12, 16, 32, 40}},
		{"a: u8, b: E, c: u8", []int{0, 1, 1, 2}},
		{"", []int{0}},
	}
	for _, c := range cases {
		prog, err := parser.Parse("struct S { " + c.fields + " } @derive(CLayout) struct P { x: i32, y: u8 } @derive(CLayout) struct Q { p: P, z: i64 } @derive(CLayout) struct E {}\nfunction main(): i32 { return 0; }")
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if got, _ := newClayouts(prog).form(prog.Structs[0]); !slices.Equal(got, c.want) {
			t.Errorf("struct S { %s }: offsets and size %v, want %v", c.fields, got, c.want)
		}
	}
}

func TestDeriveCLayout(t *testing.T) {
	src := clayoutTrait + `@derive(CLayout) struct M { a: u8, b: i32, d: f64, e: u32, f: usize, g: f32, h: i64, k: u64, l: bool, m: i16, n: u16 }
function main(): i32 {
  let p: usize = M.c_size();
  unsafe {
    let m: M = M.c_load(p);
    m.c_store(p);
    M.c_store_b(p, M.c_load_b(p));
    M.c_store_l(p, M.c_load_l(p));
    let g: f32 = M.c_load_g(p);
  }
  let off: usize = M.c_offset_g();
  let third: usize = M.c_at(p, 2);
  return 0;
}
@norc
function next(p: usize, n: i32): i64 {
  unsafe {
    let m = M.c_at(p, n) + M.c_offset_a();
    M.c_store_d(m, M.c_load_g(m) as f64);
    M.c_store_m(m, M.c_load_n(m) as i16);
    M.c_store_l(m, M.c_load_m(m) < 0);
    return M.c_load_h(m + M.c_size());
  }
}`
	if err := checkSource(t, src); err != nil {
		t.Fatalf("@derive(CLayout) should type-check, got: %v", err)
	}
	bad := []struct{ src, want string }{
		{"@derive(CLayout) struct S { a: string }", "field a has type string, which has no C form"},
		{"@derive(CLayout) struct S { a: i32[] }", "field a has type i32[], which has no C form"},
		{"struct P { x: i32 }\n@derive(CLayout) struct S { a: P }", "field a has type P, which has no C form"},
		{"@derive(CLayout) struct P { x: string }\n@derive(CLayout) struct S { a: P }", "@derive(CLayout) for S: field a has type P, whose field x has type string, which has no C form"},
		{"@derive(CLayout) struct S { a: i32, next: S }", "field next has type S, which contains itself"},
		{"@derive(CLayout) struct S { t: T }\n@derive(CLayout) struct T { s: S }", "for S: field t has type T, whose field s has type S, which contains itself"},
		{"@derive(CLayout) struct P { x: i32 }\n@derive(CLayout) struct S { a: P }\n@norc\nfunction f(p: usize): i32 { unsafe { return S.c_load_a(p).x; } }", "`@norc` function \"f\" may not use"},
		{"@derive(CLayout) struct S[T] { a: T }", "a struct with a C layout has no type parameters"},
		{"@derive(CLayout) enum S { A(i32) }", "only a struct has a C layout"},
		{"@derive(CLayout) struct S { a: i32 }\nfunction f(): i32 { return S.c_load(0 as usize).a; }", `unsafe function "c_load" is called outside an unsafe block`},
		{"@derive(CLayout) struct S { a: i32 }\nfunction f(): i32 { return S.c_load_a(0 as usize); }", `unsafe function "c_load_a" is called outside an unsafe block`},
	}
	for _, c := range bad {
		err := checkSource(t, clayoutTrait+c.src+"\nfunction main(): i32 { return 0; }")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("got %v, want an error containing %q\nsrc: %s", err, c.want, c.src)
		}
	}
}

// Some programs are checked two times, and the derive runs only the first time.
func TestDeriveCLayoutSecondCheck(t *testing.T) {
	prog, err := parser.Parse(clayoutTrait + `@derive(CLayout) struct M { a: i32 }
@norc
function next(p: usize, n: i32): usize { return M.c_at(p, n); }
function main(): i32 { return 0; }`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for n := range 2 {
		if _, err := Check(prog); err != nil {
			t.Fatalf("check %d: %v", n+1, err)
		}
	}
}

// E095 names an associated function as its call spells it, not by its
// mangled name.
func TestUnsafeAssocCallNamesTheFunction(t *testing.T) {
	err := checkSource(t, `struct S { a: i32 }
trait Mk { unsafe function mk(): Self; }
impl Mk for S { unsafe function mk(): S { unsafe { return S { a: 1 }; } } }
function main(): i32 { return S.mk().a; }`)
	if err == nil || !strings.Contains(err.Error(), `unsafe function "mk" is called outside an unsafe block`) {
		t.Fatalf("got %v, want E095 naming \"mk\"", err)
	}
}
