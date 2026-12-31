package e2ecompiler

import (
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const printerAssignmentContract = `import "./printer";
import "./parser";
import "./astbuild";
import "./lexer";
import "./ast";

function tagged(body: ast.Stmt[], origin: ast.IfOrigin): ast.Stmt {
  return astbuild.s_if_tagged(body, origin);
}

function format(body: ast.Stmt[]): string {
  let mod = parser.parse_module(lexer.tokenize("function main(): i32 { return 0; }"));
  let fd = ast.FuncDecl { ...mod.funcs[0], body: body };
  return printer.print_module(ast.Module { ...mod, funcs: [fd] });
}

function unchanged(body: ast.Stmt[]): bool {
  return format([tagged(body, ast.ChainAssignIf)]) == format([tagged(body, ast.BlockIf)]);
}

function main(): i32 {
  let value = astbuild.e_number("7", "", false);
  let valid = astbuild.s_assign("x", value);
  let ret = astbuild.s_return(value);
  let expr = astbuild.s_expr(value);
  let wrong_name = astbuild.s_expr(astbuild.e_call(astbuild.e_ident("call"), [value, value]));
  let wrong_arity = astbuild.s_expr(astbuild.e_call(astbuild.e_ident("__set_field"), [value]));
  if (!unchanged([])) { return 1; }
  if (!unchanged([ret])) { return 2; }
  if (!unchanged([expr])) { return 3; }
  if (!unchanged([valid, ret])) { return 4; }
  if (!unchanged([ret, valid])) { return 5; }
  if (!unchanged([wrong_name, valid])) { return 6; }
  if (!unchanged([valid, wrong_arity])) { return 7; }
  return 0;
}
`

func TestSelfHostPrinterAssignmentFallback(t *testing.T) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "printer.fern")
	writeResolveProject(t, dir, map[string]string{"assignment_contract.fern": printerAssignmentContract})
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			bin := buildSelfHostBinFor(t, dir, "assignment_contract.fern", "assignment_contract", target)
			out, err := mvsDriverCommand(t, target, bin).CombinedOutput()
			if err != nil || len(out) != 0 {
				t.Fatalf("printer assignment fallback: %v\n%s", err, out)
			}
		})
	}
}
