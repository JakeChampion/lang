package e2ecompiler

import "testing"

// An f32 copy and an f32 constant store take no conversion through f64, and a
// signalling NaN keeps its bits through a copy.
const f32RoundTripSrc = `@noinline function copy(own dst: f32[], src: [f32]): f32[] {
    for i in 0..src.len() { dst = dst.with(i, src[i]); }
    return dst;
}
@noinline function clear(own a: f32[]): f32[] {
    for i in 0..a.len() { a = a.with(i, 0.0f32); }
    return a;
}
@noinline function fill(own a: f32[]): f32[] {
    for i in 0..a.len() { a = a.with(i, -1.5f32); }
    return a;
}
function main(): i32 {
    let src: f32[] = [1.25f32, f32_from_bits(2141192192), -0.0f32];
    let dst = copy([0.0f32, 0.0f32, 0.0f32], src);
    let r = 0;
    if (dst[0] == 1.25f32) { r = r + 1; }
    if (f32_bits(dst[1]) == 2141192192) { r = r + 2; }
    if (f32_bits(dst[2]) == f32_bits(-0.0f32)) { r = r + 4; }
    let z = clear(dst);
    if (f32_bits(z[0]) == 0 && f32_bits(z[1]) == 0 && f32_bits(z[2]) == 0) { r = r + 8; }
    let m = fill(z);
    if (m[0] == -1.5f32 && m[2] == -1.5f32) { r = r + 16; }
    return r;
}`

// An f32x4 splat of an array element splats its bits, with no conversion
// through f64, so a signalling NaN keeps its bits in each lane.
const f32SplatSrc = `@noinline function spread(src: [f32], i: i32): f32x4 {
    return __f32x4_splat(src[i]);
}
function main(): i32 {
    let src: f32[] = [1.25f32, f32_from_bits(2141192192), -0.0f32, f32_from_bits(1)];
    let r = 0;
    let a = spread(src, 0) * __f32x4_splat(2.0f32);
    if (__f32x4_lane(a, 0) == 2.5f32 && __f32x4_lane(a, 3) == 2.5f32) { r = r + 1; }
    let n = spread(src, 1);
    if (__f32x4_lane_bits(n, 0) == 2141192192u32 && __f32x4_lane_bits(n, 3) == 2141192192u32) { r = r + 2; }
    let z = spread(src, 2);
    if (__f32x4_lane_bits(z, 1) == 2147483648u32 && __f32x4_lane_bits(z, 2) == 2147483648u32) { r = r + 4; }
    let d = spread(src, 3);
    if (__f32x4_lane_bits(d, 0) == 1u32 && __f32x4_lane_bits(d, 3) == 1u32) { r = r + 8; }
    return r;
}`

// An f32 store rounds its value to f32 itself, so the rounding of a quotient
// before the store is dropped. A copy check stands between the two.
const f32StoreRoundSrc = `@noinline function scaled(own out: f32[], v: f32x4, at: i32, step: i32): f32[] {
    out = out.with(at + 3 * step, __f32x4_lane(v, 0) / 32768.0f32);
    return out.with(at + 5 * step, __f32x4_lane(v, 2) / 3.0f32);
}
function main(): i32 {
    let out = scaled([0.0f32, 0.0f32, 0.0f32, 0.0f32, 0.0f32, 0.0f32], __f32x4_of(65536.0f32, 1.0f32, -1.0f32, 0.0f32), 0, 1);
    let r = 0;
    if (out[3] == 2.0f32) { r = r + 1; }
    if (f32_bits(out[5]) == f32_bits(-1.0f32 / 3.0f32)) { r = r + 2; }
    return r;
}`

// An f32 store of an f32x4 lane stores the bits of the lane, with no
// conversion through f64, so a signalling NaN keeps its bits.
const f32LaneStoreSrc = `@noinline function lanes(own out: f32[], v: f32x4): f32[] {
    out = out.with(0, __f32x4_lane(v, 0));
    out = out.with(1, __f32x4_lane(v, 1));
    return out.with(2, __f32x4_lane(v, 3));
}
function main(): i32 {
    let src: f32[] = [f32_from_bits(2141192192), -0.0f32, 7.0f32, f32_from_bits(1)];
    let v = __f32x4_load(src, 0);
    let out = lanes([0.0f32, 0.0f32, 0.0f32], v);
    let r = 0;
    if (f32_bits(out[0]) == 2141192192) { r = r + 1; }
    if (f32_bits(out[1]) == f32_bits(-0.0f32)) { r = r + 2; }
    if (f32_bits(out[2]) == 1) { r = r + 4; }
    return r;
}`

func TestSelfHostF32RoundTripFoldsX86_64(t *testing.T) {
	runX86ShapeCases(t, []shapeCase{
		{
			name: "f32",
			src:  f32RoundTripSrc,
			want: 31,
			lacks: map[string][]string{
				"copy":  {`cvtss2sd`, `cvtsd2ss`},
				"clear": {`cvtss2sd`, `cvtsd2ss`},
			},
		},
		{
			name:  "splat",
			src:   f32SplatSrc,
			want:  15,
			lacks: map[string][]string{"spread": {`cvtss2sd`, `cvtsd2ss`}},
		},
		{
			name:  "store",
			src:   f32StoreRoundSrc,
			want:  3,
			lacks: map[string][]string{"scaled": {`cvtsd2ss[^\n]*\n\s*cvtss2sd`}},
		},
		{
			name:  "lane",
			src:   f32LaneStoreSrc,
			want:  7,
			lacks: map[string][]string{"lanes": {`cvtss2sd`, `cvtsd2ss`}},
		},
	})
}

func TestSelfHostF32RoundTripFoldsArm64(t *testing.T) {
	runArm64ShapeCases(t, []shapeCase{
		{
			name: "f32",
			src:  f32RoundTripSrc,
			want: 31,
			lacks: map[string][]string{
				"copy":  {`fcvt`},
				"clear": {`fcvt`},
			},
		},
		{
			name:  "splat",
			src:   f32SplatSrc,
			want:  15,
			lacks: map[string][]string{"spread": {`fcvt`}},
		},
		{
			name:  "store",
			src:   f32StoreRoundSrc,
			want:  3,
			lacks: map[string][]string{"scaled": {`fcvt s0, d[0-9]+\n\s*fcvt d[0-9]+, s0`}},
		},
		{
			name:  "lane",
			src:   f32LaneStoreSrc,
			want:  7,
			lacks: map[string][]string{"lanes": {`fcvt`}},
		},
	})
}
