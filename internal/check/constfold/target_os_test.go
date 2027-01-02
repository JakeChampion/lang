package constfold

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func targetOSCalls(prog *ast.Program) int {
	n := 0
	ast.WalkProgram(prog, func(node ast.Node) bool {
		if c, ok := node.(*ast.Call); ok {
			if id, ok := c.Callee.(*ast.Ident); ok && id.Name == "target_os" {
				n++
			}
		}
		return true
	})
	return n
}

func TestFoldWithResolvesTargetOS(t *testing.T) {
	prog, err := parser.Parse(`function os(): string { return target_os(); }
function main(): i32 {
    let n: i32 = 0;
    while (n < 1) {
        let here: string = target_os();
        if (target_os() == "darwin" && here == "darwin") { n = n + 1; }
        n = n + 1;
    }
    return n;
}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := FoldWith(prog, Inputs{TargetOS: "darwin"}); err != nil {
		t.Fatalf("fold: %v", err)
	}
	if left := targetOSCalls(prog); left != 0 {
		t.Fatalf("%d target_os() calls survived the fold", left)
	}
	if got := firstStringLit(t, prog); got != "darwin" {
		t.Fatalf("os() returns %q, want the target's environment \"darwin\"", got)
	}
}

func TestFoldWithLeavesALocalNamedLikeATargetBuiltin(t *testing.T) {
	prog, err := parser.Parse(`function f(target_arch: () => string): string {
    let out: string = target_arch();
    if (out == "x") {
        function target_os(): string { return "mine"; }
        out = target_os();
    }
    return target_os();
}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := FoldWith(prog, Inputs{TargetOS: "darwin", TargetArch: "arm64"}); err != nil {
		t.Fatalf("fold: %v", err)
	}
	if left := targetOSCalls(prog); left != 1 {
		t.Errorf("%d target_os() calls are left, want the call of the local function only", left)
	}
	if left := targetArchCalls(prog); left != 1 {
		t.Errorf("%d target_arch() calls are left, want the call of the parameter", left)
	}
}

func TestFoldWithoutTargetLeavesTargetOS(t *testing.T) {
	prog, err := parser.Parse(`function os(): string { return target_os(); }`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := Fold(prog, nil); err != nil {
		t.Fatalf("fold: %v", err)
	}
	if left := targetOSCalls(prog); left != 1 {
		t.Fatalf("expected the call to survive an untargeted fold, found %d", left)
	}
}

func TestFoldWithLeavesTargetOSWithArguments(t *testing.T) {
	prog, err := parser.Parse(`function os(): string { return target_os(1); }`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := FoldWith(prog, Inputs{TargetOS: "linux"}); err != nil {
		t.Fatalf("fold: %v", err)
	}
	if left := targetOSCalls(prog); left != 1 {
		t.Fatalf("expected target_os(1) to survive, found %d calls", left)
	}
}

func TestPruneDeadArmsDropsTargetBranches(t *testing.T) {
	const src = `function main(): i32 {
    if (target_os() == "wasi-http") {
        hosted();
    } else {
        dialled();
    }
    if (target_os() != "linux" && target_arch() == "wasm32") {
        wasm_only();
    }
    return 0;
}`
	for _, tc := range []struct{ os, arch, kept, dropped string }{
		{"wasi-http", "wasm32", "hosted", "dialled"},
		{"linux", "x86-64", "dialled", "hosted"},
	} {
		prog, err := parser.Parse(src)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if err := FoldWith(prog, Inputs{TargetOS: tc.os, TargetArch: tc.arch}); err != nil {
			t.Fatalf("fold: %v", err)
		}
		PruneDeadArms(prog)
		calls := map[string]bool{}
		ifs := 0
		ast.WalkProgram(prog, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.Call:
				if id, ok := n.Callee.(*ast.Ident); ok {
					calls[id.Name] = true
				}
			case *ast.If:
				ifs++
				if b, ok := n.Cond.(*ast.BoolLit); !ok || !b.Value || n.Else != nil {
					t.Errorf("%s: an if on the target survived as %T with else %v", tc.os, n.Cond, n.Else != nil)
				}
			}
			return true
		})
		if !calls[tc.kept] || calls[tc.dropped] {
			t.Errorf("%s: calls after the fold are %v, want %s and not %s", tc.os, calls, tc.kept, tc.dropped)
		}
		if wasm := tc.arch == "wasm32"; calls["wasm_only"] != wasm {
			t.Errorf("%s/%s: wasm_only call present = %v", tc.os, tc.arch, calls["wasm_only"])
		}
		if ifs != 2 {
			t.Errorf("%s: %d ifs after the fold, want 2", tc.os, ifs)
		}
	}
}

func TestPruneDeadArmsDropsAnArmThatOneSideDecides(t *testing.T) {
	for _, tc := range []struct{ cond, calls string }{
		{`first() && target_os() == "none"`, "first other"},
		{`target_os() == "none" && first()`, "other"},
		{`first() || target_os() != "none"`, "first arm"},
		{`target_os() != "none" || first()`, "arm"},
		{`target_os() != "none" && first()`, "first arm other"},
		{`first() && (second() && target_os() == "none")`, "first second arm other"},
		{`first() && second() && target_os() == "none"`, "first second other"},
		{`first() || target_os() == "none"`, "first arm other"},
	} {
		prog, err := parser.Parse(`function main(): i32 { if ` + tc.cond + ` { arm(); } else { other(); } return 0; }`)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if err := FoldWith(prog, Inputs{TargetOS: "linux"}); err != nil {
			t.Fatalf("fold: %v", err)
		}
		PruneDeadArms(prog)
		var calls []string
		ast.WalkProgram(prog, func(node ast.Node) bool {
			if c, ok := node.(*ast.Call); ok {
				if id, ok := c.Callee.(*ast.Ident); ok && id.Name != "target_os" {
					calls = append(calls, id.Name)
				}
			}
			return true
		})
		if got := strings.Join(calls, " "); got != tc.calls {
			t.Errorf("%s: the calls after the prune are %q, want %q", tc.cond, got, tc.calls)
		}
	}
}

func TestPruneDeadArmsReplacesAnIfExpression(t *testing.T) {
	prog, err := parser.Parse(`function main(): i32 {
    let n = if target_os() == "none" { 1 } else if target_os() == "linux" { if target_arch() == "arm64" { 2 } else { 3 } } else { 4 };
    if first() && target_os() == "none" { 6 } else { 5 }
}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := FoldWith(prog, Inputs{TargetOS: "linux", TargetArch: "x86-64"}); err != nil {
		t.Fatalf("fold: %v", err)
	}
	PruneDeadArms(prog)
	var left []string
	ast.WalkProgram(prog, func(node ast.Node) bool {
		if n, ok := node.(*ast.NumberLit); ok {
			left = append(left, fmt.Sprint(n.Value))
		}
		return true
	})
	if got := strings.Join(left, " "); got != "3 5" {
		t.Errorf("the numbers after the prune are %q", got)
	}
}

func TestFoldWithKeepsIfExpressionArms(t *testing.T) {
	prog, err := parser.Parse(`function main(): i32 {
    let n: i32 = if (target_os() == "linux") { 1 } else { 2 };
    return n;
}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := FoldWith(prog, Inputs{TargetOS: "linux"}); err != nil {
		t.Fatalf("fold: %v", err)
	}
	found := 0
	ast.WalkProgram(prog, func(node ast.Node) bool {
		x, ok := node.(*ast.IfExpr)
		if !ok {
			return true
		}
		found++
		if x.Else == nil {
			t.Error("if-expression lost its else arm")
		}
		return true
	})
	if found != 1 {
		t.Fatalf("found %d if-expressions, want 1", found)
	}
	if left := targetOSCalls(prog); left != 0 {
		t.Fatalf("%d target_os() calls survived the fold", left)
	}
}
