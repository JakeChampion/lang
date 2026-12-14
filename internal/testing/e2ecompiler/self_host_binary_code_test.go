package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestSelfHostBinaryCode checks ast.binary_code against the operator table
// that ast.binary_text reads. Each operator spelling gets its own code, and
// a spelling that is not an operator gets 0. It also checks which codes
// ast.int_literal_code accepts.
func TestSelfHostBinaryCode(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	notOps := []string{"", "=", "!", "?", "a", "<<<", ">>|", ">>>", "&|", "|&", "+-", "++", "!!", "=>", "|>", "..", "<<=", "+=", "%|", "^?", "&?", "__named_arg"}
	var src strings.Builder
	src.WriteString(`import "./ast";
function main(): i32 {
    for code in 1..30 {
        let op = ast.binary_text(code);
        print(op + " " + ast.binary_code(op).to_string());
    }
`)
	for _, op := range notOps {
		fmt.Fprintf(&src, "    print(%s + \" \" + ast.binary_code(%s).to_string());\n", strconv.Quote(op), strconv.Quote(op))
	}
	src.WriteString(`    let ints: string = "";
    for code in 0..31 {
        if (ast.int_literal_code(code)) { ints = ints + code.to_string() + ","; }
    }
    print(ints);
    return 0;
}
`)
	dir := t.TempDir()
	copySelfHostFiles(t, dir, "ast.fern")
	if err := os.WriteFile(filepath.Join(dir, "binary_code.fern"), []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "binary_code.fern", "binary_code")
	out, err := runX86_64Bin(runner, bin).CombinedOutput()
	if err != nil {
		t.Fatalf("binary_code: %v\n%s", err, out)
	}
	ops := []string{"+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>", "<", "<=", ">", ">=", "==", "!=", "&&", "||", "+|", "-|", "*|", "<<|", "+?", "-?", "*?", "/?", "%?", "<<?", ">>?"}
	var want []string
	for i, op := range ops {
		want = append(want, op+" "+strconv.Itoa(i+1))
	}
	for _, op := range notOps {
		want = append(want, op+" 0")
	}
	want = append(want, "1,2,3,4,5,6,7,8,9,10,19,20,21,22,")
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(want) {
		t.Fatalf("got %d rows, want %d:\n%s", len(lines), len(want), out)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, lines[i], want[i])
		}
	}
}
