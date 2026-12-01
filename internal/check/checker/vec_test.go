package checker

import (
	"strings"
	"testing"
)

const vecDecls = `trait Wide { function (self: Self) first(): f64; function (self: Self) add(o: Self): Self; }
impl Wide for f64x2 { function (self: f64x2) first(): f64 { return __f64x2_lane(self, 0); } function (self: f64x2) add(o: f64x2): f64x2 { return self + o; } }
impl Wide for f32x4 { function (self: f32x4) first(): f64 { return __f32x4_lane(self, 0) as f64; } function (self: f32x4) add(o: f32x4): f32x4 { return self + o; } }
trait Narrow { function (self: Self) only(): i32; }
impl Narrow for f64x2 { function (self: f64x2) only(): i32 { return 2; } }
function head[const N: i32, T](v: Vec[N, T]): f64 { return v.first(); }
function twice[const N: i32, T](v: Vec[N, T]): Vec[N, T] { return v + v; }
`

func TestVecLaneSpelling(t *testing.T) {
	for name, src := range map[string]string{
		"concrete bytes":   `function f(v: Vec[16, u8]): u8x16 { return v; }`,
		"concrete signed":  `function f(v: Vec[4, i32]): i32x4 { return v; }`,
		"concrete u64":     `function f(v: Vec[2, u64]): u64x2 { return v; }`,
		"concrete i64":     `function f(v: Vec[2, i64]): i64x2 { return v; }`,
		"unsigned count":   `function n[const N: i32](v: Vec[N, u32]): i32 { return N; } function f(): i32 { return n(__u32x4_splat(0u32)); }`,
		"concrete f64":     `function f(v: Vec[2, f64]): f64x2 { return v; }`,
		"concrete f32":     `function f(): f32 { let v: Vec[4, f32] = __f32x4_splat(1.0); return __f32x4_lane(v, 3); }`,
		"infer from lanes": `function f(): f64 { return head(__f64x2_splat(1.0)) + head(__f32x4_splat(2.0)); }`,
		"result is lanes":  `function f(): f32x4 { return twice(__f32x4_splat(1.0)); }`,
		"explicit":         `function f(): f64 { return head[2, f64](__f64x2_splat(1.0)); }`,
		"one lane type":    `function g(v: Vec[2, f64]): i32 { return v.only(); } function h[const N: i32](v: Vec[N, f64]): i32 { return v.only(); }`,
		"element type":     `function el[const N: i32, T](v: Vec[N, T], x: T): T { return x; } function f(): f32 { let y: f32 = 1.0; return el(__f32x4_splat(1.0), y); }`,
		"generic impl":     `trait Total { function (self: Self) total(): f64; function (self: Self) twice(): f64 { return self.total() * 2.0; } } impl[const N: i32, T] Total for Vec[N, T] { function (self: Vec[N, T]) total(): f64 { return self.first() + (N as f64); } } function sum[X: Total](x: X): f64 { return x.total(); } function f(): f64 { let a: f64 = sum(__f32x4_splat(1.0)); return a + __f64x2_splat(1.0).twice(); }`,
		"impl one lane":    `trait Count { function (self: Self) count(): i32; } impl[const N: i32] Count for Vec[N, f64] { function (self: Vec[N, f64]) count(): i32 { return N + self.only(); } } function f(): i32 { return __f64x2_splat(1.0).count(); }`,
	} {
		if err := checkSource(t, vecDecls+src); err != nil {
			t.Errorf("%s: want accepted, got %v", name, err)
		}
	}
	for name, tc := range map[string]struct{ src, code, msg string }{
		"wrong byte count": {`function f(v: Vec[4, u8]): i32 { return 0; }`, "E096", "Vec[4, u8] names no lane type"},
		"wrong i64 count":  {`function f(v: Vec[4, i64]): i32 { return 0; }`, "E096", "Vec[2, i64] and Vec[2, u64]"},
		"no pair":          {`function f(v: Vec[3, f64]): i32 { return 0; }`, "E096", "Vec[3, f64] names no lane type"},
		"no generic pair":  {`function f[T](v: Vec[8, T]): i32 { return 0; }`, "E096", "Vec[8, T] names no lane type"},
		"not common":       {`function f[const N: i32, T](v: Vec[N, T]): i32 { return v.only(); }`, "E021", `no method "only" on Vec[N, T]`},
		"wrong lanes":      {`function f(): f64 { return head2(__f32x4_splat(1.0)); } function head2[const N: i32](v: Vec[N, f64]): f64 { return v.first(); }`, "E038", "got f32x4"},
		"impl no pair":     {`trait Count { function (self: Self) count(): i32; } impl[T] Count for Vec[3, T] { function (self: Vec[3, T]) count(): i32 { return 0; } }`, "E096", "Vec[3, T] names no lane type"},
		"impl one lane":    {`trait Count { function (self: Self) count(): i32; } impl[const N: i32, T] Count for Vec[N, T] { function (self: Vec[N, T]) count(): i32 { return self.only(); } }`, "E043", `no method "only" on f32x4`},
		"not impl":         {`trait Count { function (self: Self) count(): i32; } impl[const N: i32] Count for Vec[N, f64] { function (self: Vec[N, f64]) count(): i32 { return N; } } function f(): i32 { return __f32x4_splat(1.0).count(); }`, "E043", `no method "count" on f32x4`},
	} {
		err := checkSource(t, vecDecls+tc.src)
		if err == nil || !hasCode(err, tc.code) {
			t.Errorf("%s: want %s, got %v", name, tc.code, err)
			continue
		}
		if !strings.Contains(err.Error(), tc.msg) {
			t.Errorf("%s: want %q in the message, got %v", name, tc.msg, err)
		}
	}
}

func TestVecImplDropsUnfitMethods(t *testing.T) {
	err := checkSource(t, `trait Count { function (self: Self) count(): i32; }
impl[T] Count for Vec[3, T] { function (self: Vec[3, T]) count(): i32 { return 0; } }`)
	if err == nil || !hasCode(err, "E096") || strings.Count(err.Error(), "names no lane type") != 1 || hasCode(err, "E021") {
		t.Errorf("want one E096 and no E021, got %v", err)
	}
}
