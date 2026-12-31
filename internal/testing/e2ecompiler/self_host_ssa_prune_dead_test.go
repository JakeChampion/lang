package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// ssa.prune_dead keeps each instruction with an effect, and each value that
// such an instruction, a return or a branch reads, directly or through other
// values. A chain that nothing reads goes. Two phis that only read each other
// across the back edge of a loop go too.
func TestSelfHostSSAPruneDead(t *testing.T) {
	const src = `import "./drivers/liftedinst";
import "./ssa";

function inst(kind: ssa.InstKind, result: i32, args: i32[], imm: i32, op: string): ssa.SInst {
  return liftedinst.inst(kind, result, args, imm, op);
}

function results(insts: ssa.SInst[]): i32[] {
  return insts.map((i: ssa.SInst): i32 => i.result);
}

function same(a: i32[], b: i32[]): bool {
  if (a.len() != b.len()) {
    return false;
  }
  for i in 0..a.len() {
    if (a[i] != b[i]) {
      return false;
    }
  }
  return true;
}

function main(): i32 {
  let entry = [inst(ssa.ParamIns, 0, [], 0, ""), inst(ssa.ParamIns, 1, [], 1, ""), inst(ssa.ConstIntIns, 2, [], 5, ""), inst(ssa.BinaryIns, 3, [2, 0], 32, "add")];
  let head = [inst(ssa.PhiIns, 4, [1, 7], 0, ""), inst(ssa.PhiIns, 5, [0, 8], 0, ""), inst(ssa.BinaryIns, 6, [4, 1], 32, "lt_s")];
  let body = [inst(ssa.BinaryIns, 7, [4, 1], 32, "add"), inst(ssa.BinaryIns, 8, [5, 0], 32, "add"), inst(ssa.StAtIns, -1, [0, 4], 0, "")];
  let blocks = [
    ssa.SBlock { id: 0, preds: [], insts: entry, term: ssa.t_br(1) },
    ssa.SBlock { id: 1, preds: [0, 2], insts: head, term: ssa.t_brif(6, 2, 3) },
    ssa.SBlock { id: 2, preds: [1], insts: body, term: ssa.t_br(1) },
    ssa.SBlock { id: 3, preds: [1], insts: [], term: ssa.t_ret(4) }
  ];
  let f = ssa.prune_dead(ssa.SFunc { name: "pruned", nparams: 2, nvals: 9, blocks: blocks, entry: 0, takes_env: false });
  if (!same(results(f.blocks[0].insts), [0, 1])) {
    return 1;
  }
  if (!same(results(f.blocks[1].insts), [4, 6])) {
    return 2;
  }
  if (!same(results(f.blocks[2].insts), [7, -1])) {
    return 3;
  }
  let kept = ssa.prune_dead(f);
  if (kept.blocks[0].insts.len() != 2 || kept.blocks[1].insts.len() != 2 || kept.blocks[2].insts.len() != 2) {
    return 4;
  }
  return 0;
}`
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/liftedinst.fern")
	if err := os.WriteFile(filepath.Join(dir, "prune-dead.fern"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "prune-dead.fern", "prune-dead")
	if out, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
		t.Fatalf("prune dead: %v\n%s", err, out)
	}
}
