package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelfHostSemanticOptionAdmission(t *testing.T) {
	const src = `import "./passing"; import "./ast";
import "./ir";
import "./ssa";
import "./ssasem";
import "./sourcepos";
import "./semrecords";
import "./semoption";
import "./typeinfo";
function fixture(row: i32): ssasem.Func {
  let word: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 32, unsigned: false, is_char: false, polymorphic: false });
  let flag: typeinfo.Type = typeinfo.TypeBool(typeinfo.TypeBool { tag: 0 });
  let payload = word;
  if (row == 6) { payload = typeinfo.TypeString(typeinfo.TypeString { tag: 0 }); }
  let whole: typeinfo.Type = typeinfo.TypeUnion(typeinfo.TypeUnion { name: "Option", args: [payload] });
  let variants = [semrecords.Variant { name: "Some", fields: [semrecords.Field { name: "value", ty: payload }] },
    semrecords.Variant { name: "None", fields: [] }];
  let layout = semrecords.BuiltinSum;
  if (row == 8) { layout = semrecords.OwnVariants; }
  let enums = [semrecords.Enum { ty: whole, variants: variants, layout: layout, views: false, nests_func: false, names: semrecords.no_names(), bare: false, id: 0, needs: semrecords.unknown_needs() }];
  let constant = ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ConstIntIns, result: 0, args: [], imm: 7, str: "", counted: false };
  if (row == 6) { constant = ssa.SInst { ...constant, kind_tag: ssa.ConstStrIns, str: "payload" }; }
  let fallback = constant;
  let cons = ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.VariantNewSem, result: 1, args: [0], imm: 0, str: "Some", counted: false };
  if (row == 9 || row == 10) {
    cons = ssa.SInst { ...cons, kind_tag: ssa.BinaryIns, args: [0, 0], str: "", op: ast.CheckedAddOp };
  }
  let params: typeinfo.Type[] = [];
  if (row == 7) {
    constant = ssa.SInst { ...constant, kind_tag: ssa.ParamIns, imm: 0 };
    cons = ssa.SInst { ...cons, kind_tag: ssa.ParamIns, args: [], imm: 1, str: "" };
    params = [payload, whole];
  }
  let insts = [constant, cons];
  let values = [payload, whole, flag, payload, payload];
  let calls: ssasem.Contract[] = [];
  if (row == 1) {
    insts = insts.append(ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.CallSem, result: 5, args: [1], imm: 0, str: "observe", counted: false });
    values = values.append(word);
    calls = [ssasem.Contract { name: "observe", params: [whole], modes: [passing.Borrow], result: word }];
  }
  if (row == 2) {
    insts = insts.append(ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ArrayNewSem, result: 5, args: [1], imm: 0, str: "", counted: false });
    values = values.append(typeinfo.TypeArray(typeinfo.TypeArray { elem: whole, view: false }));
  }
  insts = insts.append(ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.VariantIsSem, result: 2, args: [1], imm: 0, str: "Some", counted: false });
  let blocks = [ssa.SBlock { id: 0, preds: [], insts: insts,
    term: ssa.STerm { kind_tag: ssa.BrIfTerm, cond: 2, target: 0, t: 1, f: 2, value: 0, targets: [] } },
    ssa.SBlock { id: 1, preds: [0], insts: [ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.VariantGetSem, result: 3, args: [1], imm: 0, str: "Some", counted: false }],
      term: ssa.STerm { kind_tag: ssa.RetTerm, cond: 0, target: 0, t: 0, f: 0, value: 3, targets: [] } },
    ssa.SBlock { id: 2, preds: [0], insts: [ssa.SInst { ...fallback, result: 4 }],
      term: ssa.STerm { kind_tag: ssa.RetTerm, cond: 0, target: 0, t: 0, f: 0, value: 4, targets: [] } }];
  let result = payload;
  if (row == 3 || row == 10) {
    result = whole;
    blocks = [ssa.SBlock { ...blocks[0], term: ssa.STerm { kind_tag: ssa.RetTerm, cond: 0, target: 0, t: 0, f: 0, value: 1, targets: [] } }];
  }
  let debug: i32[] = [];
  let names: ssasem.DebugName[] = [];
  if (row == 4) { debug = [1]; names = [ssasem.DebugName { name: "out", source: values[1], param: false, known: [] }]; }
  let finalizers: ssasem.Finalizer[] = [];
  if (row == 5) { finalizers = [ssasem.Finalizer { receiver: "Option", symbol: "Option.drop", writes: true }]; }
  return ssasem.Func { env_drops: ssasem.no_env_drops(), shape_slot: false, schema_checked: false, source_positions: sourcepos.no_source(),  graph: ssa.SFunc { name: "option", nparams: params.len(), nvals: values.len(), entry: 0, takes_env: false, blocks: blocks },
    values: values, params: params, result: result, records: semrecords.no_records(), enums: semrecords.enums_of(enums),
    calls: ssasem.calls_of(calls), envs: [], anchors: [], dyns: [], shadows: [], finalizers: finalizers,
    map_module: false, dbg_vals: debug, dbg_names: names, dbg_pieces: [] };
}
function main(): i32 {
  let row: i32 = 0;
  while (row < 11) {
    let before = fixture(row);
    let checked = ssasem.analyze(before);
    if (!checked.ok) { print(checked.why); return row + 1; }
    let after = semoption.split(before);
    checked = ssasem.analyze(after);
    if (!checked.ok) { print(checked.why); return row + 11; }
    if ((after.graph.nvals > before.graph.nvals) != (row == 0 || row == 4 || row == 9)) { return row + 21; }
    if (row == 4 && (after.dbg_vals.len() != 0 || after.dbg_names.len() != 0)) { return 40; }
    row = row + 1;
  }
  return 0;
}`
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "semoption.fern")
	if err := os.WriteFile(filepath.Join(dir, "option-admission.fern"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "option-admission.fern", "option-admission")
	if out, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
		t.Fatalf("option admission: %v\n%s", err, out)
	}
}
