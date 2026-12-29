package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The parser reads a branch in a lambda body one time to look for a value and
// one time for its items. Both reads must agree on each block in the branch,
// also when a statement in the block has no `;`.
func TestSelfHostBranchTailInALambdaBody(t *testing.T) {
	bodies := []struct {
		text        string
		zero, seven int
	}{
		{"if (z > 0) { { if (z > 1) { one() } 5 } } else { 2 }", 2, 5},
		{"if (z > 0) { { let k = z; while (k > 1) { k -= 1; one() } k + 7 } } else { 2 }", 2, 8},
		{"match (Some(z)) { Some(v) => { { if (v > 0) { one() } v + 5 } }, None => { 2 } }", 5, 12},
		{"if (z > 0) { match (Some(z)) { Some(v) => { v }, None => { 2 } } } else { 9 }", 9, 7},
		{"if (z > 0) { match (Some(z)) { Some(_) => { return 9; }, None => { return 2; } } } else { return 4; }", 4, 9},
		{"if (z > 0) { one() } else { one() } return z;", 0, 7},
		{"let k = 0; if (z > 0) { k = 4; } else { k = 6; } k", 6, 4},
		{"let k = 0; match (Some(z)) { Some(v) => { k = v; }, None => { k = 3; } } k + 1", 1, 8},
		{"if (z > 0) { 1 } else { 2 } as i32", 2, 1},
		{"if (z > 0) { 1 } else { 2 } + 4", 6, 5},
	}
	var src strings.Builder
	src.WriteString("import \"std/option\";\nfunction one(): i32 { return 1; }\n@noinline function at(f: (i32) => i32, z: i32): i32 { return f(z); }\nfunction main(): i32 {\n")
	for i, body := range bodies {
		fmt.Fprintf(&src, "  let f%d = (z: i32): i32 => { %s };\n", i, body.text)
		fmt.Fprintf(&src, "  if (at(f%d, 0) != %d || at(f%d, 7) != %d) { return %d; }\n", i, body.zero, i, body.seven, i+1)
	}
	src.WriteString("  return 0;\n}\n")
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if stderr, code := cli.exitOfFileArgs(t, path, "x86-64-linux", nil, nil); code != 0 {
		t.Errorf("exit %d, want 0: that body gives a wrong value\n%s", code, stderr)
	}
}
