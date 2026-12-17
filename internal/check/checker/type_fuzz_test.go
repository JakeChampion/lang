package checker

import (
	"strings"
	"testing"
)

// The type fuzz of #20525 and #20529 found these programs. The self-hosted checker
// gives the same findings.
func TestTypeFuzzFindings(t *testing.T) {
	for _, tc := range []struct {
		src, want string
	}{
		{`function main(): i32 { let m: Map[string, i32] = Map[string, i32] { data: 0 }; return m.len(); }`,
			"a Map cannot be built from a literal: call map_new to make one"},
		{`function main(): i32 { let m: Map[string, i32] = Map[string, i32] {}; return m.len(); }`,
			"a Map cannot be built from a literal: call map_new to make one"},
		{`function main(): i32 { let c = Cell[i32] { value: 0 }; return 0; }`,
			"a Cell cannot be built from a literal: call cell_new to make one"},
		{`function main(): i32 { let y = 4294967296 / 2.0; return 0; }`,
			`operator "/" requires float, got i64`},
		{`function main(): i32 { let y = 2.0 * 4294967296; return 0; }`,
			`operator "*" requires float, got i64`},
		{`function main(): i32 { let y = 2.0 * 7; return 0; }`,
			`operator "*" requires float, got i32`},
		{`function main(): i32 { let x = 1.5; let y = x / 4294967296; let z = 4294967296 * x; return 0; }`, ""},
		{`enum M { T(str), U }
function main(): i32 { let t: string = "a" + "b"; let m = M.T(t); return 0; }`, ""},
	} {
		err := checkSource(t, tc.src)
		if tc.want == "" {
			if err != nil {
				t.Errorf("%s: %v", tc.src, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s:\nwant %q, got %v", tc.src, tc.want, err)
		}
		if err != nil && strings.Contains(err.Error(), "missing field") {
			t.Errorf("%s: a built-in box names no field: %v", tc.src, err)
		}
	}
}
