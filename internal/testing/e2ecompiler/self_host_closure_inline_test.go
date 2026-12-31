package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelfHostClosureInlineAdmission(t *testing.T) {
	const src = `import "./passing"; import "./drivers/liftedinst";
import "./ssa";
import "./ssasem";
import "./sourcepos";
import "./seminline";
import "./semrecords";
import "./typeinfo";
function word(): typeinfo.Type { return typeinfo.TypeI32(typeinfo.TypeI32 { width: 32, unsigned: false, is_char: false, polymorphic: false }); }
function inst(k: ssa.InstKind, v: i32, args: i32[], imm: i32, text: string): ssa.SInst {
  return liftedinst.inst(k, v, args, imm, text);
}
function body(name: string, params: typeinfo.Type[], types: typeinfo.Type[], ops: ssa.SInst[], ret: i32): ssasem.Func {
  let term = ssa.STerm { kind_tag: ssa.RetTerm, cond: 0, target: 0, t: 0, f: 0, value: ret, targets: [] };
  let graph = ssa.SFunc { name: name, nparams: params.len(), nvals: types.len(), entry: 0, takes_env: params.len() > 0,
    blocks: [ssa.SBlock { id: 0, preds: [], insts: ops, term: term }] };
  return ssasem.Func { env_drops: ssasem.no_env_drops(), shape_slot: false, schema_checked: false, source_positions: sourcepos.no_source(),  graph: graph, values: types, params: params, result: word(), records: semrecords.no_records(),
    enums: semrecords.no_enums(), calls: ssasem.no_calls(), envs: [], anchors: [], dyns: [], shadows: [], finalizers: [], map_module: false, dbg_vals: [], dbg_names: [], dbg_pieces: [] };
}
function callback(captured: bool, reads_env: bool, size: i32): ssasem.Func {
  let env: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: word(), view: false });
  if (captured) { env = typeinfo.env_type("cb", [word()], false); }
  let ops = [inst(ssa.ParamIns, 0, [], 0, ""), inst(ssa.ParamIns, 1, [], 1, "")];
  let types = [env, word()];
  if (reads_env) {
    ops = ops.append(inst(ssa.LengthSem, 2, [0], 0, ""));
    types = types.append(word());
  }
  let i: i32 = 0;
  while (i < size) {
    ops = ops.append(inst(ssa.ConstIntIns, types.len(), [], i, ""));
    types = types.append(word()); i = i + 1;
  }
  return body("cb", [env, word()], types, ops, 1);
}
function caller(cb: ssasem.Func, captured: bool, alias: bool, size: i32, calls: i32): ssasem.Func {
  let contract = ssasem.Contract { name: "cb", params: cb.params, modes: [passing.Borrow, passing.Value], result: word() };
  let fn_ty = ssasem.closure_type(contract);
  let args: i32[] = [];
  if (captured) { args = [1]; }
  let ops = [inst(ssa.ConstIntIns, 1, [], 42, ""), inst(ssa.ClosureNewSem, 0, args, 0, "cb")];
  let types = [fn_ty, word()];
  let target: i32 = 0;
  if (alias) {
    target = types.len(); types = types.append(fn_ty);
    ops = ops.append(inst(ssa.CopyIns, target, [0], 0, ""));
  }
  let i: i32 = 0;
  while (i < size) {
    ops = ops.append(inst(ssa.ConstIntIns, types.len(), [], i, ""));
    types = types.append(word()); i = i + 1;
  }
  i = 0;
  while (i < calls) {
    ops = ops.append(inst(ssa.CallValueSem, types.len(), [target, 1], 0, ""));
    types = types.append(word()); i = i + 1;
  }
  let f = body("caller", [], types, ops, types.len() - 1);
  return ssasem.Func { ...f, calls: ssasem.calls_of([contract]) };
}
function count(f: ssasem.Func, kind: ssa.InstKind): i32 {
  let n: i32 = 0;
  for b in f.graph.blocks { for op in b.insts { if (op.kind_tag == kind) { n = n + 1; } } }
  return n;
}
function main(): i32 {
  // Positive, policy/noinline mask, unchanged caller, captured environment,
  // environment read, alias, leaf budget, caller budget, splice budget,
  // helper exposed by the earlier ordinary pass, and a noinline helper.
  let row: i32 = 0;
  while (row < 11) {
    let leaf_size: i32 = 1;
    if (row == 6) { leaf_size = 41; }
    let caller_size: i32 = 0;
    if (row == 7) { caller_size = 1500; }
    let calls: i32 = 1;
    if (row == 8) { calls = 65; }
    let cb = callback(row == 3, row == 4, leaf_size);
    let helper = body("helper", [word()], [word()], [inst(ssa.ParamIns, 0, [], 0, "")], 0);
    helper = ssasem.Func { ...helper, graph: ssa.SFunc { ...helper.graph, takes_env: false } };
    if (row >= 9) {
      let ops = [inst(ssa.ParamIns, 0, [], 0, ""), inst(ssa.ParamIns, 1, [], 1, ""), inst(ssa.CallSem, 2, [1], 0, "helper")];
      cb = body("cb", cb.params, [cb.params[0], word(), word()], ops, 2);
      cb = ssasem.Func { ...cb, calls: ssasem.calls_of([ssasem.Contract { name: "helper", params: [word()], modes: [passing.Value], result: word() }]) };
    }
    let f = caller(cb, row == 3, row == 5, caller_size, calls);
    let modes = [[passing.Borrow, passing.Value], [], [passing.Value]];
    let out = seminline.inline_closures([cb, f, helper], ["cb", "caller", "helper"], modes, [row != 1, false, row != 10], [false, row != 2, false])[1];
    let want: i32 = 1;
    if (row == 0 || row == 9) { want = 0; }
    if (count(out, ssa.CallValueSem) != want) { return 10 + row; }
    if (want == 0 && count(out, ssa.ClosureNewSem) != 0) { return 30; }
    if (want != 0 && count(out, ssa.ClosureNewSem) != 1) { return 31 + row; }
    let checked = ssasem.analyze(out);
    if (!checked.ok) { print(checked.why); return 50 + row; }
    row = row + 1;
  }
  return 0;
}`
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "seminline.fern", "drivers/liftedinst.fern")
	if err := os.WriteFile(filepath.Join(dir, "closure-inline.fern"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "closure-inline.fern", "closure-inline")
	if out, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
		t.Fatalf("closure admission: %v\n%s", err, out)
	}
}
