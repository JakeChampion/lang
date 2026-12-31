package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestSelfHostOperator checks ast.operator_of against ast.binary_text: each
// operator has a spelling that gives it back, and a spelling that is not an
// operator gives ast.NoOp. It also checks the group of each operator, and
// which operators ast.gives_integer and ast.is_total accept, and which
// spellings ast.prefix_operator accepts.
func TestSelfHostOperator(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	groups := []struct {
		name  string
		spell []string
		flags string
	}{
		{"arithmetic", []string{"+", "-", "*"}, "integer total"},
		{"arithmetic", []string{"/", "%"}, "integer"},
		{"bit", []string{"&", "|", "^", "<<", ">>"}, "integer total"},
		{"order", []string{"<", "<=", ">", ">="}, ""},
		{"equal", []string{"==", "!="}, ""},
		{"logic", []string{"&&", "||"}, ""},
		{"saturating", []string{"+|", "-|", "*|", "<<|"}, "integer"},
		{"checked", []string{"+?", "-?", "*?", "/?", "%?", "<<?", ">>?"}, ""},
		{"none", []string{"", "=", "!", "?", "a", "<<<", ">>|", ">>>", "&|", "|&", "+-", "++", "!!", "=>", "|>", "..", "<<=", "+=", "%|", "^?", "&?", "__named_arg"}, ""},
	}
	var src strings.Builder
	src.WriteString(`import "./ast";
function group_name(g: ast.OperatorGroup): string {
    return match (g) {
        ast.NoGroup => "none",
        ast.ArithmeticGroup => "arithmetic",
        ast.BitGroup => "bit",
        ast.OrderGroup => "order",
        ast.EqualGroup => "equal",
        ast.LogicGroup => "logic",
        ast.SaturatingGroup => "saturating",
        ast.CheckedGroup => "checked",
    };
}
function row(spelling: string): () {
    let op = ast.operator_of(spelling);
    let out = "[" + ast.binary_text(op) + "] " + group_name(ast.group_of(op));
    if (ast.gives_integer(op)) { out = out + " integer"; }
    if (ast.is_total(op)) { out = out + " total"; }
    print(out);
}
function prefix_row(spelling: string): () {
    print(match (ast.prefix_operator(spelling)) {
        Some(op) => "prefix " + ast.unary_text(op),
        None => "no prefix",
    });
}
function main(): i32 {
`)
	var want []string
	for _, op := range []string{"-", "!", "~"} {
		fmt.Fprintf(&src, "    prefix_row(%s);\n", strconv.Quote(op))
		want = append(want, "prefix "+op)
	}
	for _, op := range []string{"", "+", "?", "as", "as?", "--"} {
		fmt.Fprintf(&src, "    prefix_row(%s);\n", strconv.Quote(op))
		want = append(want, "no prefix")
	}
	for _, g := range groups {
		for _, op := range g.spell {
			fmt.Fprintf(&src, "    row(%s);\n", strconv.Quote(op))
			back := op
			if g.name == "none" {
				back = ""
			}
			want = append(want, strings.TrimSpace("["+back+"] "+g.name+" "+g.flags))
		}
	}
	src.WriteString("    return 0;\n}\n")
	dir := t.TempDir()
	copySelfHostFiles(t, dir, "ast.fern")
	if err := os.WriteFile(filepath.Join(dir, "operator.fern"), []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "operator.fern", "operator")
	out, err := runX86_64Bin(runner, bin).CombinedOutput()
	if err != nil {
		t.Fatalf("operator: %v\n%s", err, out)
	}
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
