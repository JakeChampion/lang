package e2e

import "testing"

var rangePatternCases = []struct {
	name string
	src  string
	want int
}{
	{
		name: "exclusive",
		src: `function cls(x: i32): i32 {
  match (x) {
    1..5 => { return 1; },
    5..10 => { return 2; },
    _ => { return 0; },
  }
  return 0 - 1;
}
function main(): i32 { return cls(3) * 100 + cls(5) * 10 + cls(9) + cls(20); }`,
		want: 122,
	},
	{
		name: "inclusive",
		src: `function cls(x: i32): i32 {
  match (x) {
    1..=5 => { return 1; },
    6..=10 => { return 2; },
    _ => { return 0; },
  }
  return 0 - 1;
}
function main(): i32 { return cls(5) * 100 + cls(6) * 10 + cls(10) + cls(11); }`,
		want: 122,
	},
	{
		name: "expr_form",
		src: `function cls(x: i32): i32 {
  return match (x) { 0..10 => 1, 10..20 => 2, _ => 0 };
}
function main(): i32 { return cls(5) * 100 + cls(15) * 10 + cls(25); }`,
		want: 120,
	},
	{
		name: "range_literal_mix",
		src: `function cls(x: i32): i32 {
  match (x) {
    0 => { return 9; },
    1..10 => { return 1; },
    _ => { return 0; },
  }
  return 0 - 1;
}
function main(): i32 { return cls(0) * 10 + cls(5) + cls(50); }`,
		want: 91,
	},
	{
		name: "guarded_range",
		src: `function cls(x: i32): i32 {
  match (x) {
    1..100 when x % 2 == 0 => { return 1; },
    1..100 => { return 2; },
    _ => { return 0; },
  }
  return 0 - 1;
}
function main(): i32 { return cls(4) * 100 + cls(5) * 10 + cls(200); }`,
		want: 120,
	},
	{
		name: "i64_range",
		src: `function cls(x: i64): i32 {
  match (x) {
    1..100 => { return 1; },
    _ => { return 0; },
  }
  return 0 - 1;
}
function main(): i32 { return cls(50 as i64) * 10 + cls(500 as i64); }`,
		want: 10,
	},
	{
		name: "u8_range",
		src: `function cls(b: u8): i32 {
  return match (b) { 0..=31 => 1, 32..127 => 2, 200..=255 => 3, _ => 0 };
}
function main(): i32 { return cls(31) * 100 + cls(126) * 10 + cls(255) + cls(127) + cls(199); }`,
		want: 123,
	},
	{
		name: "u32_range_above_i32",
		src: `function cls(x: u32): i32 {
  match (x) {
    3000000000..=4000000000 => { return 1; },
    0..10 => { return 2; },
    _ => { return 0; },
  }
  return 0 - 1;
}
function main(): i32 { return cls(3500000000) * 100 + cls(9) * 10 + cls(4000000001) + cls(2999999999); }`,
		want: 120,
	},
	{
		name: "u64_range_across_i64",
		src: `function cls(x: u64): i32 {
  return match (x) { 5..=9223372036854775808 => 1, 9223372036854775809..18446744073709551615 => 2, _ => 0 };
}
function main(): i32 { return cls(7) * 100 + cls(9223372036854775808) * 10 + cls(18446744073709551614) + cls(4) + cls(18446744073709551615); }`,
		want: 112,
	},
	{
		name: "u64_payload_range_across_i64",
		src: `function cls(o: Option[u64]): i32 {
  return match (o) { Some(5..=9223372036854775808) => 1, Some(_) => 2, None => 0 };
}
function main(): i32 { return cls(Some(7)) * 100 + cls(Some(9223372036854775809)) * 10 + cls(None); }`,
		want: 120,
	},
	{
		name: "i32_payload_range",
		src: `function cls(o: Option[i32]): i32 {
  return match (o) { Some(5..=10) => 1, Some(-3..0) => 2, Some(_) => 3, None => 0 };
}
function main(): i32 { return cls(Some(10)) * 100 + cls(Some(-1)) * 10 + cls(Some(0)) + cls(None); }`,
		want: 123,
	},
	{
		name: "f64_payload_range",
		src: `function cls(o: Option[f64]): i32 {
  return match (o) { Some(0.5..=1.5) => 1, Some(1.5..2.5) => 2, Some(_) => 3, None => 0 };
}
function main(): i32 { return cls(Some(1.5)) * 100 + cls(Some(2.0)) * 10 + cls(Some(2.5)) + cls(None); }`,
		want: 123,
	},
}

func TestRangePatternX86_64(t *testing.T) {
	for _, tc := range rangePatternCases {
		t.Run(tc.name, func(t *testing.T) {
			oracle := runInterpByte(t, tc.src)
			if oracle != tc.want {
				t.Fatalf("interp oracle = %d, want %d", oracle, tc.want)
			}
			_, code := compileAndRunX86_64(t, tc.src)
			if code != tc.want {
				t.Errorf("native x86-64 = %d, want %d (interp oracle agrees at %d)", code, tc.want, oracle)
			}
		})
	}
}

func TestRangePatternWasm(t *testing.T) {
	for _, name := range []string{"exclusive", "expr_form", "u32_range_above_i32", "u64_range_across_i64", "u64_payload_range_across_i64", "i32_payload_range", "f64_payload_range"} {
		tc := rangePatternCaseByName(t, name)
		t.Run(name, func(t *testing.T) {
			if got := runWasm(t, tc.src); got != tc.want {
				t.Errorf("wasm = %d, want %d", got, tc.want)
			}
		})
	}
}

func rangePatternCaseByName(t *testing.T, name string) struct {
	name string
	src  string
	want int
} {
	t.Helper()
	for _, tc := range rangePatternCases {
		if tc.name == name {
			return tc
		}
	}
	t.Fatalf("no range-pattern case named %q", name)
	return rangePatternCases[0]
}
