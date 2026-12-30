package e2ecompiler

import (
	"bytes"
	"os/exec"
	"testing"
)

func TestSelfHostMapKeyAnnotationDifferentialX86_64(t *testing.T) {
	checkerBin, runner, dir := buildCheckerCodesBin(t)

	for _, tc := range mapKeyAnnotationRows {
		t.Run(tc.name, func(t *testing.T) {
			var cmd *exec.Cmd
			if len(runner) == 0 {
				cmd = exec.Command(checkerBin)
			} else {
				cmd = exec.Command(runner[0], append(runner[1:], checkerBin)...)
			}
			cmd.Stdin = bytes.NewReader([]byte(tc.src))
			got := diagLines(driverDiags(runCheckerDriver(t, cmd, tc.name)))
			want := diagLines(goCheckerDiags(t, dir, tc.src))
			if !equalStrings(got, want) {
				t.Errorf("%s: the two checkers disagree about this map key.\nnative:    %s\nself-host: %s\nsrc:\n%s",
					tc.name, joinOrNone(want), joinOrNone(got), tc.src)
			}
			if tc.rejected && len(want) == 0 {
				t.Errorf("%s: the Go checker reports nothing for a key it is supposed to refuse — "+
					"the row is wrong, not the compilers\nsrc:\n%s", tc.name, tc.src)
			}
			if !tc.rejected && len(want) != 0 {
				t.Errorf("%s: the Go checker refuses a key this row expects it to accept: %s\nsrc:\n%s",
					tc.name, joinOrNone(want), tc.src)
			}
		})
	}
}

var mapKeyAnnotationRows = []struct {
	name     string
	src      string
	rejected bool
}{
	{"var-annotation", `import "core/map";
function main(): i32 { let m: Map[f64, i32] = map_new(2); return 0; }
`, true},
	{"parameter", `import "core/map";
function take(m: Map[f64, i32]): i32 { return 0; }
function main(): i32 { return 0; }
`, true},
	{"return-type", `import "core/map";
function make(): Map[f64, i32] { return map_new(2); }
function main(): i32 { return 0; }
`, true},
	{"struct-field", `import "core/map";
struct S { m: Map[f64, i32] }
function main(): i32 { return 0; }
`, true},
	{"nested-in-an-array", `import "core/map";
function take(ms: Map[f64, i32][]): i32 { return 0; }
function main(): i32 { return 0; }
`, true},
	{"nested-in-a-tuple", `import "core/map";
function take(p: (string, Map[f64, i32])): i32 { return 0; }
function main(): i32 { return 0; }
`, true},
	{"empty-literal-with-an-annotation", `import "core/map";
function main(): i32 { let m: Map[f64, i32] = Map {}; return 0; }
`, true},
	{"non-empty-literal-with-an-annotation", `import "core/map";
function main(): i32 { let m: Map[f64, i32] = Map { 1.5: 7 }; return 0; }
`, true},
	{"unit-value-in-a-literal", `import "core/map";
function main(): i32 { let m = Map { "a": (), "b": () }; return m.len(); }
`, true},
	{"unit-value-in-a-literal-with-an-annotation", `import "core/map";
function main(): i32 { let m: Map[string, ()] = Map { "a": () }; return m.len(); }
`, true},
	{"f32-key", `import "core/map";
function take(m: Map[f32, i32]): i32 { return 0; }
function main(): i32 { return 0; }
`, true},
	{"struct-key-without-the-derives", `import "core/map";
struct K { a: i32 }
function take(m: Map[K, i32]): i32 { return 0; }
function main(): i32 { return 0; }
`, true},
	{"lambda-parameter", `import "core/map";
function main(): i32 {
    let f = (m: Map[f64, i32]): i32 => { return 0; };
    return 0;
}
`, true},
	{"lambda-return-type", `import "core/map";
function main(): i32 {
    let f = (n: i32): Map[f64, i32] => { return map_new(2); };
    return 0;
}
`, true},
	{"tuple-key-holding-a-struct", `import "core/map";
struct S { a: i32 }
function take(m: Map[(i32, S), i32]): i32 { return 0; }
function main(): i32 { return 0; }
`, true},
	{"float-array-key", `import "core/map";
function take(m: Map[f64[], i32]): i32 { return 0; }
function main(): i32 { return 0; }
`, true},
	{"tuple-key-literal", `import "core/map";
function main(): i32 { let m: Map[(i32, i32), i32] = Map { (1, 2): 5 }; return 0; }
`, false},
	{"array-key-literal", `import "core/map";
function main(): i32 { let m: Map[i32[], i32] = Map { [1, 2]: 5 }; return 0; }
`, false},
	{"tuple-key", `import "core/map";
function take(m: Map[(i32, i32), i32]): i32 { return 0; }
function main(): i32 { return 0; }
`, false},
	{"array-key", `import "core/map";
function take(m: Map[i32[], i32]): i32 { return 0; }
function main(): i32 { return 0; }
`, false},
	{"nested-tuple-and-array-key", `import "core/map";
function take(m: Map[(bool, string[], (u8, char)), i32]): i32 { return 0; }
function main(): i32 { return 0; }
`, false},
	{"bool-key", `import "core/map";
function main(): i32 {
    let m: Map[bool, i32] = map_new(8);
    m = m.insert(true, 5);
    return m.get_or(true, 0);
}
`, false},
	{"char-key", `import "core/map";
function main(): i32 {
    let m: Map[char, i32] = map_new(8);
    m = m.insert('a', 5);
    let l = Map { 'b': 1 };
    return m.get_or('a', 0) + l.len();
}
`, false},
	{"borrowed-string-key", `import "core/map";
function main(): i32 {
    let m: Map[str, i32] = map_new(8);
    m = m.insert("ab", 5);
    return m.get_or("ab", 0);
}
`, false},
	{"struct-key-with-the-derives", `import "core/map";
import "core/cmp";
@derive(cmp.Eq, cmp.Hash)
struct K { a: i32 }
function take(m: Map[K, i32]): i32 { return m.len(); }
function main(): i32 { let m: Map[K, i32] = map_new(2); return take(m); }
`, false},
	{"narrow-integer-keys", `import "core/map";
function take(a: Map[u8, i32], b: Map[u32, i32]): i32 { return 0; }
function main(): i32 { let m: Map[u8, i32] = map_new(2); return 0; }
`, false},
	{"string-key", `import "core/map";
function take(m: Map[string, i32]): i32 { return m.len(); }
function main(): i32 { let m: Map[string, i32] = map_new(2); return take(m); }
`, false},
	{"generic-key-parameter", `import "core/map";
function take[T](m: Map[T, i32]): i32 { return 0; }
function main(): i32 { return 0; }
`, false},
}
