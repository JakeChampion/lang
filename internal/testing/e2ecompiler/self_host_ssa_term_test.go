package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Every terminator kind has a name, so a refusal that names one is never
// "ssa terminator " with nothing after it. Only `ret` and `brif` read a
// value: the zero in the value field of `br` and `unreachable` is not a use
// of v0, for the certifier as for every other pass.
func TestSelfHostSsaTerminators(t *testing.T) {
	const src = `import "./ast";
import "./ir";
import "./ssa";
function main(): i32 {
  let names = "";
  for k in [ssa.NoTerm, ssa.RetTerm, ssa.BrTerm, ssa.BrIfTerm, ssa.UnreachableTerm, ssa.SwitchTerm] {
    names = names + ssa.term_name(k) + " ";
  }
  if (names != "none ret br brif unreachable switch ") {
    print(names);
    return 1;
  }
  let one = ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ConstIntIns, result: 0, args: [], imm: 0, str: "1", counted: false };
  let enter = ssa.SBlock { id: 0, preds: [], insts: [one], term: ssa.STerm { kind_tag: ssa.BrTerm, cond: 0, target: 1, t: 0, f: 0, value: 0, targets: [] } };
  let leave = ssa.SBlock { id: 1, preds: [0], insts: [], term: ssa.STerm { kind_tag: ssa.UnreachableTerm, cond: 0, target: 0, t: 0, f: 0, value: 0, targets: [] } };
  let f = ssa.SFunc { name: "jump", nparams: 0, nvals: 1, entry: 0, takes_env: false, blocks: [enter, leave] };
  let uses = ssa.use_counts(f);
  if (uses[0] != 0) {
    return 20 + uses[0];
  }
  return 0;
}`
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "ssa.fern")
	if err := os.WriteFile(filepath.Join(dir, "term-names.fern"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "term-names.fern", "term-names")
	if out, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
		t.Fatalf("term names: %v\n%s", err, out)
	}
}
