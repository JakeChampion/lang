package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// ssa.hoisted_invariants moves a pure computation of values that do not
// change in a loop to the block before the loop. It reads a copy of each
// constant of the loop, and the constant stays in the loop. A computation of
// constants only, a division by 0 or by a value that is not a constant, a
// load, and a loop with a second way in stay where they are. Two equal
// computations from different blocks of the loop become one value in front
// of it. So does one that the block in front of the loop has already. When an outer loop moves a value that an inner loop moved, each
// operand of the value is defined in front of it, also a constant copy that
// merged. A length that the loop head loads moves with a division that reads
// it through a cast. It stays when no binary computation reads it, and when
// the loop has a store that is not a store of an element. A load of a field
// of a record defined before the loop moves when the loop head loads that
// record at the same offset or further in. It stays when the loop stores to a
// field or to an address.
func TestSelfHostLoopInvariantHoist(t *testing.T) {
	const src = `import "./ir";
import "./drivers/liftedinst";
import "./ssa";

function inst(kind: ssa.InstKind, result: i32, args: i32[], imm: i32, op: string): ssa.SInst {
  return liftedinst.inst(kind, result, args, imm, op);
}

function graph(side_entry: bool): ssa.SFunc {
  let entry = if (side_entry) { ssa.t_brif(1, 1, 2) } else { ssa.t_br(1) };
  let body = [
    inst(ssa.ConstIntIns, 3, [], 8, ""),
    inst(ssa.BinaryIns, 4, [0, 3], 32, "div_s"),
    inst(ssa.BinaryIns, 5, [4, 2], 32, "add"),
    inst(ssa.ConstIntIns, 6, [], 0, ""),
    inst(ssa.BinaryIns, 8, [0, 6], 32, "div_s"),
    inst(ssa.BinaryIns, 9, [0, 1], 32, "div_s"),
    inst(ssa.LdAtIns, 10, [0], 0, ""),
    inst(ssa.UnaryIns, 11, [4], 0, "int_extend"),
    inst(ssa.BinaryIns, 12, [11, 1], 64, "mul"),
    inst(ssa.BinaryIns, 13, [3, 6], 32, "add"),
    inst(ssa.BinaryIns, 7, [5, 8], 32, "add")
  ];
  let blocks = [
    ssa.SBlock { id: 0, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0, ""), inst(ssa.ParamIns, 1, [], 1, "")], term: entry },
    ssa.SBlock { id: 1, preds: [0, 2], insts: [inst(ssa.PhiIns, 2, [1, 7], 0, "")], term: ssa.t_brif(2, 2, 3) },
    ssa.SBlock { id: 2, preds: if (side_entry) { [1, 0] } else { [1] }, insts: body, term: ssa.t_br(1) },
    ssa.SBlock { id: 3, preds: [1], insts: [], term: ssa.t_ret(2) }
  ];
  return ssa.SFunc { name: "invariant", nparams: 2, nvals: 14, blocks: blocks, entry: 0, takes_env: false };
}

function twin(before: ssa.SInst[]): ssa.SFunc {
  let blocks = [
    ssa.SBlock { id: 0, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0, ""), inst(ssa.ParamIns, 1, [], 1, "")].concat(before), term: ssa.t_br(1) },
    ssa.SBlock { id: 1, preds: [0, 3], insts: [inst(ssa.PhiIns, 2, [1, 9], 0, "")], term: ssa.t_brif(2, 2, 4) },
    ssa.SBlock { id: 2, preds: [1], insts: [inst(ssa.ConstIntIns, 3, [], -8, ""), inst(ssa.BinaryIns, 4, [0, 3], 64, "add"), inst(ssa.StAtIns, -1, [4, 2], 0, "")], term: ssa.t_br(3) },
    ssa.SBlock { id: 3, preds: [2], insts: [inst(ssa.BinaryIns, 6, [0, 3], 64, "add"), inst(ssa.StAtIns, -1, [6, 2], 0, ""), inst(ssa.BinaryIns, 9, [2, 6], 64, "sub")], term: ssa.t_br(1) },
    ssa.SBlock { id: 4, preds: [1], insts: [], term: ssa.t_ret(2) }
  ];
  return ssa.SFunc { name: "twin", nparams: 2, nvals: 10, blocks: blocks, entry: 0, takes_env: false };
}

function nested(): ssa.SFunc {
  let inner = [
    inst(ssa.ConstIntIns, 5, [], 3, ""),
    inst(ssa.ConstIntIns, 6, [], 3, ""),
    inst(ssa.BinaryIns, 7, [0, 5], 32, "add"),
    inst(ssa.BinaryIns, 10, [0, 6], 32, "mul"),
    inst(ssa.BinaryIns, 11, [7, 10], 32, "add"),
    inst(ssa.BinaryIns, 8, [3, 11], 32, "sub")
  ];
  let blocks = [
    ssa.SBlock { id: 0, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0, ""), inst(ssa.ParamIns, 1, [], 1, "")], term: ssa.t_br(1) },
    ssa.SBlock { id: 1, preds: [0, 5], insts: [inst(ssa.PhiIns, 2, [1, 12], 0, "")], term: ssa.t_brif(2, 2, 6) },
    ssa.SBlock { id: 2, preds: [1], insts: [], term: ssa.t_br(3) },
    ssa.SBlock { id: 3, preds: [2, 4], insts: [inst(ssa.PhiIns, 3, [2, 8], 0, "")], term: ssa.t_brif(3, 4, 5) },
    ssa.SBlock { id: 4, preds: [3], insts: inner, term: ssa.t_br(3) },
    ssa.SBlock { id: 5, preds: [3], insts: [inst(ssa.BinaryIns, 12, [2, 3], 32, "sub")], term: ssa.t_br(1) },
    ssa.SBlock { id: 6, preds: [1], insts: [], term: ssa.t_ret(2) }
  ];
  return ssa.SFunc { name: "nested", nparams: 2, nvals: 13, blocks: blocks, entry: 0, takes_env: false };
}

function lengths(stores: bool): ssa.SFunc {
  let head = [
    inst(ssa.PhiIns, 2, [1, 8], 0, ""),
    inst(ssa.LdAtIns, 3, [0], 0, ""),
    inst(ssa.UnaryIns, 4, [3], 0, "int_extend"),
    inst(ssa.ConstIntIns, 5, [], 3, ""),
    inst(ssa.BinaryIns, 6, [4, 5], 32, "div_u"),
    inst(ssa.LdAtIns, 9, [1], 0, ""),
    inst(ssa.UnaryIns, 10, [9], 0, "int_extend"),
    inst(ssa.BinaryIns, 7, [2, 6], 32, "lt_s")
  ];
  let step = [inst(ssa.BinaryIns, 8, [2, 10], 32, "add")];
  if (stores) {
    step = step.append(inst(ssa.StAtIns, -1, [0, 8], 0, ""));
  }
  let blocks = [
    ssa.SBlock { id: 0, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0, ""), inst(ssa.ParamIns, 1, [], 1, "")], term: ssa.t_br(1) },
    ssa.SBlock { id: 1, preds: [0, 2], insts: head, term: ssa.t_brif(7, 2, 3) },
    ssa.SBlock { id: 2, preds: [1], insts: step, term: ssa.t_br(1) },
    ssa.SBlock { id: 3, preds: [1], insts: [], term: ssa.t_ret(2) }
  ];
  return ssa.SFunc { name: "lengths", nparams: 2, nvals: 11, blocks: blocks, entry: 0, takes_env: false };
}

function field(result: i32, base: i32, at: i32): ssa.SInst {
  return ssa.SInst { ...inst(ssa.LdAtIns, result, [base], at, ""), ir_kind: ir.StructGetKind };
}

// The head loads the field at 16 of the record in 0. The body loads the
// fields at 8 and at 24, and the word at 0 with a load that is not of a field.
function fields(store: ssa.SInst[]): ssa.SFunc {
  let head = [inst(ssa.PhiIns, 2, [1, 9], 0, ""), field(3, 0, 16), inst(ssa.BinaryIns, 4, [2, 3], 32, "lt_s")];
  let body = [field(5, 0, 8), field(6, 0, 24), inst(ssa.LdAtIns, 7, [0], 0, ""), inst(ssa.BinaryIns, 8, [5, 6], 32, "add"), inst(ssa.BinaryIns, 9, [8, 7], 32, "add")];
  let blocks = [
    ssa.SBlock { id: 0, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0, ""), inst(ssa.ParamIns, 1, [], 1, "")], term: ssa.t_br(1) },
    ssa.SBlock { id: 1, preds: [0, 2], insts: head, term: ssa.t_brif(4, 2, 3) },
    ssa.SBlock { id: 2, preds: [1], insts: body.concat(store), term: ssa.t_br(1) },
    ssa.SBlock { id: 3, preds: [1], insts: [], term: ssa.t_ret(2) }
  ];
  return ssa.SFunc { name: "fields", nparams: 2, nvals: 10, blocks: blocks, entry: 0, takes_env: false };
}

// Each operand of an instruction of the block is defined in front of it in the block.
function ordered(b: ssa.SBlock): bool {
  let seen: i32[] = [];
  for ins in b.insts {
    for a in ins.args {
      if (!seen.contains(a)) {
        return false;
      }
    }
    seen = seen.append(ins.result);
  }
  return true;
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
  let f = ssa.hoisted_invariants(graph(false)).f;
  if (!same(results(f.blocks[0].insts), [0, 1, 14, 4, 11, 12])) {
    return 1;
  }
  if (!same(results(f.blocks[2].insts), [3, 5, 6, 8, 9, 10, 13, 7])) {
    return 2;
  }
  if (f.nvals != 15 || f.blocks[0].term.kind_tag != ssa.BrTerm) {
    return 3;
  }
  let copy = f.blocks[0].insts[2];
  if (copy.kind_tag != ssa.ConstIntIns || copy.imm != 8 || !same(f.blocks[0].insts[3].args, [0, 14])) {
    return 7;
  }
  let side = ssa.hoisted_invariants(graph(true)).f;
  if (side.blocks[0].insts.len() != 2 || side.blocks[2].insts.len() != 11) {
    return 4;
  }
  let t = ssa.hoisted_invariants(twin([]));
  if (!same(results(t.f.blocks[0].insts), [0, 1, 10, 4])) {
    return 5;
  }
  let st = t.f.blocks[3].insts[0];
  if (st.args[0] != 4 || t.f.blocks[3].insts[1].args[1] != 4 || t.repl.len() != 11 || t.repl[6] != 4) {
    return 6;
  }
  let w = ssa.hoisted_invariants(twin([inst(ssa.ConstIntIns, 5, [], -8, ""), inst(ssa.BinaryIns, 7, [0, 5], 64, "add")]));
  if (!same(results(w.f.blocks[0].insts), [0, 1, 5, 7]) || w.f.blocks[2].insts[1].args[0] != 7 || w.f.blocks[3].insts[0].args[0] != 7) {
    return 16;
  }
  // A load in front of the loop gives no value to a moved instruction.
  let d = ssa.hoisted_invariants(twin([inst(ssa.LdAtIns, 7, [0], 0, "")]));
  if (!same(results(d.f.blocks[0].insts), [0, 1, 7, 10, 4])) {
    return 17;
  }
  let n = ssa.hoisted_invariants(nested()).f;
  if (!ordered(n.blocks[0]) || n.blocks[0].insts.len() < 5) {
    return 8;
  }
  let l = ssa.hoisted_invariants(lengths(false)).f;
  if (!same(results(l.blocks[0].insts), [0, 1, 3, 4, 11, 6])) {
    return 9;
  }
  if (!same(results(l.blocks[1].insts), [2, 5, 9, 10, 7])) {
    return 10;
  }
  let kept = ssa.hoisted_invariants(lengths(true)).f;
  if (kept.blocks[0].insts.len() != 2 || kept.blocks[1].insts.len() != 8) {
    return 11;
  }
  let fl = ssa.hoisted_invariants(fields([])).f;
  if (!same(results(fl.blocks[0].insts), [0, 1, 3, 5]) || !same(results(fl.blocks[1].insts), [2, 4])) {
    return 12;
  }
  if (!same(results(fl.blocks[2].insts), [6, 7, 8, 9])) {
    return 13;
  }
  let stored = ssa.hoisted_invariants(fields([inst(ssa.StAtIns, -1, [8, 2], 0, "")])).f;
  if (stored.blocks[0].insts.len() != 2 || stored.blocks[2].insts.len() != 6) {
    return 14;
  }
  let raw = ssa.hoisted_invariants(fields([inst(ssa.StIdxIns, -1, [8, 2, 1], 0, "")])).f;
  if (raw.blocks[0].insts.len() != 2 || raw.blocks[1].insts.len() != 3) {
    return 15;
  }
  return 0;
}`
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/liftedinst.fern")
	if err := os.WriteFile(filepath.Join(dir, "loop-invariant.fern"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "loop-invariant.fern", "loop-invariant")
	if out, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
		t.Fatalf("loop invariant hoist: %v\n%s", err, out)
	}
}
