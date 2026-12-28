package checker_test

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestHalfBuiltinSignatures(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"an f32 array", `function main(): i32 { let x: f32[] = [1.5]; let h: u8[] = __half_of(x); return h.len(); }`, ""},
		{"an f32 view", `function main(): i32 { let x: f32[] = [1.5, 2.5]; let h: u8[] = __half_of(x[0:1]); return h.len(); }`, ""},
		{"an f64[] is refused", `function main(): i32 { let x: f64[] = [1.5]; let h: u8[] = __half_of(x); return 0; }`, "argument"},
		{"two matrices and two counts", `function main(): i32 { let h: u8[] = __alloc_u8(4); let t: f32[] = __half_rows(h, h[0:4], 1, 1); return t.len(); }`, ""},
		{"an f32[] matrix is refused", `function main(): i32 { let x: f32[] = [1.5]; let t: f32[] = __half_rows(x, x, 1, 1); return 0; }`, "argument"},
		{"four arguments", `function main(): i32 { let h: u8[] = __alloc_u8(4); let t: f32[] = __half_rows(h, h, 1); return 0; }`, "argument"},
		{"the result is an f32[]", `function main(): i32 { let h: u8[] = __alloc_u8(4); let r: i32 = __half_rows(h, h, 1, 1); return r; }`, "f32[]"},
		{"two matrices of blocks and two counts", `function main(): i32 { let b: u8[] = __alloc_u8(34); let t: f32[] = __block_rows(b, b[0:34], 1, 1); return t.len(); }`, ""},
		{"an f32[] matrix of blocks is refused", `function main(): i32 { let x: f32[] = [1.5]; let t: f32[] = __block_rows(x, x, 1, 1); return 0; }`, "argument"},
		{"four arguments for blocks", `function main(): i32 { let b: u8[] = __alloc_u8(34); let t: f32[] = __block_rows(b, b, 1); return 0; }`, "argument"},
		{"the result for blocks is an f32[]", `function main(): i32 { let b: u8[] = __alloc_u8(34); let r: i32 = __block_rows(b, b, 1, 1); return r; }`, "f32[]"},
		{"blocks, a matrix of small blocks and two counts", `function main(): i32 { let b: u8[] = __alloc_u8(34); let t: f32[] = __nibble_rows(b, b[0:18], 1, 1); return t.len(); }`, ""},
		{"an f32[] matrix of small blocks is refused", `function main(): i32 { let x: f32[] = [1.5]; let t: f32[] = __nibble_rows(x, x, 1, 1); return 0; }`, "argument"},
		{"four arguments for small blocks", `function main(): i32 { let b: u8[] = __alloc_u8(34); let t: f32[] = __nibble_rows(b, b, 1); return 0; }`, "argument"},
		{"the result for small blocks is an f32[]", `function main(): i32 { let b: u8[] = __alloc_u8(34); let r: i32 = __nibble_rows(b, b, 1, 1); return r; }`, "f32[]"},
		{"numbers, a matrix of BF16 and two counts", `function main(): i32 { let x: f32[] = [1.5]; let b: u8[] = __alloc_u8(4); let t: f32[] = __bf16_rows(x, b[0:2], 1, 1); return t.len(); }`, ""},
		{"bytes for the numbers of a BF16 product are refused", `function main(): i32 { let b: u8[] = __alloc_u8(4); let t: f32[] = __bf16_rows(b, b, 1, 1); return 0; }`, "argument"},
		{"four arguments for a BF16 product", `function main(): i32 { let x: f32[] = [1.5]; let b: u8[] = __alloc_u8(2); let t: f32[] = __bf16_rows(x, b, 1); return 0; }`, "argument"},
		{"the result of a BF16 product is an f32[]", `function main(): i32 { let x: f32[] = [1.5]; let b: u8[] = __alloc_u8(2); let r: i32 = __bf16_rows(x, b, 1, 1); return r; }`, "f32[]"},
		{"the two kernels of the attention", `function main(): i32 { let v: f32[] = __alloc_f32(24); let t: f32[] = __attend_sums(__attend_dots(v[0:8], v, 2, 3, 2), v, 2, 3, 4); return t.len(); }`, ""},
		{"four arguments for the sums of the keys", `function main(): i32 { let v: f32[] = __alloc_f32(24); let t: f32[] = __attend_dots(v, v, 2, 3); return 0; }`, "argument"},
		{"a u8[] row of queries is refused", `function main(): i32 { let b: u8[] = __alloc_u8(24); let t: f32[] = __attend_dots(b, b, 2, 3, 2); return 0; }`, "argument"},
		{"f64[] values are refused", `function main(): i32 { let v: f64[] = [1.5]; let w: f32[] = [1.5]; let t: f32[] = __attend_sums(w, v, 1, 1, 1); return 0; }`, "argument"},
		{"the result for the values is an f32[]", `function main(): i32 { let v: f32[] = __alloc_f32(24); let r: i32 = __attend_sums(v, v, 2, 3, 4); return r; }`, "f32[]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(tc.src)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			_, err = checker.Check(prog)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("check: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("check accepted %s", tc.src)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("check error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}
