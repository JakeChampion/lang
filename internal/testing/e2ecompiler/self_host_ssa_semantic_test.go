package e2ecompiler

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	e2eharness "github.com/jakechampion/lang/internal/testing/e2eharness"
)

const semanticFixture = `
let records: semrecords.Record[] = [];
let enums: semrecords.Enum[] = [];
let calls: ssasem.Contract[] = [];
let anchors: ssasem.Anchor[] = [];
let i32t: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 32, unsigned: false, is_char: false, polymorphic: false });
let i64t: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 64, unsigned: false, is_char: false, polymorphic: false });
let bt: typeinfo.Type = typeinfo.TypeBool(typeinfo.TypeBool { tag: 0 });
let st: typeinfo.Type = typeinfo.TypeString(typeinfo.TypeString { tag: 0 });
let view: typeinfo.Type = typeinfo.TypeString(typeinfo.TypeString { tag: 1 });
let sa: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: st, view: false });
let saa: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: sa, view: false });
let root: typeinfo.Type = typeinfo.TypeTuple(typeinfo.TypeTuple { elements: [saa, bt] });
let ia: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: i32t, view: false });
let pair: typeinfo.Type = typeinfo.TypeTuple(typeinfo.TypeTuple { elements: [st, i32t] });
let types: typeinfo.Type[] = [root, i32t, saa, sa, st, st, sa, bt, ia, i32t, pair];
let params: typeinfo.Type[] = [root, i32t];
let result: typeinfo.Type = st;
let insts: ssa.SInst[] = [
    inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1),
    inst(ssa.TupleGetSem, 2, [0], 0),
    inst(ssa.ArrayGetSem, 3, [2, 1], 0),
    inst(ssa.ArrayGetSem, 4, [3, 1], 0),
    inst(ssa.CopyIns, 5, [4], 0), inst(ssa.ArrayNewSem, 6, [5], 0),
    inst(ssa.TupleGetSem, 7, [0], 1),
    inst(ssa.ArrayNewSem, 8, [1], 0),
    inst(ssa.ArrayGetSem, 9, [8, 1], 0),
    inst(ssa.TupleNewSem, 10, [5, 9], 0)
];
let graph = ssa.SFunc { name: "semantic", nparams: 2, nvals: 11, entry: 7, takes_env: false,
    blocks: [ssa.SBlock { id: 7, insts: insts, preds: [], term: ret(5) }] };
`

const semanticHelpers = `
function field(value: i32, parent: i32, index: i32, name: string): ssa.SInst {
    return ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.RecordGetSem, result: value, args: [parent], imm: index, str: name, counted: false };
}
function inst(kind: ssa.InstKind, value: i32, args: i32[], imm: i32): ssa.SInst {
    return ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: kind, result: value, args: args, imm: imm, str: "", counted: false };
}
function variant_make(value: i32, name: string, args: i32[]): ssa.SInst {
    return ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.VariantNewSem, result: value, args: args, imm: 0, str: name, counted: false };
}
function variant_test(value: i32, subject: i32, name: string): ssa.SInst {
    return ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.VariantIsSem, result: value, args: [subject], imm: 0, str: name, counted: false };
}
function variant_field(value: i32, subject: i32, index: i32, name: string): ssa.SInst {
    return ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.VariantGetSem, result: value, args: [subject], imm: index, str: name, counted: false };
}
function branch_on(cond: i32): ssa.STerm { return ssa.STerm { kind_tag: ssa.BrIfTerm, value: 0, cond: cond, target: 0, t: 17, f: 27, targets: [] }; }
function call_inst(value: i32, callee: string, args: i32[]): ssa.SInst {
    return ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.CallSem, result: value, args: args, imm: 0, str: callee, counted: false };
}
function contract(name: string, params: typeinfo.Type[], modes: passing.Mode[], result: typeinfo.Type): ssasem.Contract {
    return ssasem.Contract { name: name, params: params, modes: modes, result: result };
}
function ret(value: i32): ssa.STerm { return ssa.STerm { kind_tag: ssa.RetTerm, value: value, cond: 0, target: 0, t: 0, f: 0, targets: [] }; }
function br(target: i32): ssa.STerm { return ssa.STerm { kind_tag: ssa.BrTerm, value: 0, cond: 0, target: target, t: 0, f: 0, targets: [] }; }
function branch(): ssa.STerm { return ssa.STerm { kind_tag: ssa.BrIfTerm, value: 0, cond: 0, target: 0, t: 17, f: 27, targets: [] }; }
function change(g: ssa.SFunc, at: i32, ins: ssa.SInst): ssa.SFunc {
    let b = g.blocks[0];
    b = ssa.SBlock { ...b, insts: b.insts.with(at, ins) };
    return ssa.SFunc { ...g, blocks: g.blocks.with(0, b) };
}
function type_checks(): i32 {
    let i: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 32, unsigned: false, is_char: false, polymorphic: false });
    let wide: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 64, unsigned: false, is_char: false, polymorphic: false });
    let u: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 32, unsigned: true, is_char: false, polymorphic: false });
    let c: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 32, unsigned: false, is_char: true, polymorphic: false });
    let s: typeinfo.Type = typeinfo.TypeString(typeinfo.TypeString { tag: 0 });
    let v: typeinfo.Type = typeinfo.TypeString(typeinfo.TypeString { tag: 1 });
    let f: typeinfo.Type = typeinfo.TypeFloat(typeinfo.TypeFloat { width: 64, polymorphic: false });
    let p: typeinfo.Type = typeinfo.TypeFloat(typeinfo.TypeFloat { width: 64, polymorphic: true });
    let n: typeinfo.Type = typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Box", args: [i] });
    let nw: typeinfo.Type = typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Box", args: [wide] });
    let un: typeinfo.Type = typeinfo.TypeUnion(typeinfo.TypeUnion { name: "Option", args: [i] });
    let unw: typeinfo.Type = typeinfo.TypeUnion(typeinfo.TypeUnion { name: "Option", args: [wide] });
    let sig: typeinfo.Type = typeinfo.TypeFunc(typeinfo.TypeFunc { param_types: [s], param_own: [], ret_own: false, ret_type: f, params_known: true, once: false });
    let opaque: typeinfo.Type = typeinfo.TypeFunc(typeinfo.TypeFunc { param_types: [s], param_own: [], ret_own: false, ret_type: f, params_known: false, once: false });
    let sv: typeinfo.Type = typeinfo.TypeFunc(typeinfo.TypeFunc { param_types: [v], param_own: [], ret_own: false, ret_type: f, params_known: true, once: false });
    let tuple: typeinfo.Type = typeinfo.TypeTuple(typeinfo.TypeTuple { elements: [n, sig] });
    let tuple2: typeinfo.Type = typeinfo.TypeTuple(typeinfo.TypeTuple { elements: [nw, sig] });
    let map: typeinfo.Type = typeinfo.TypeMap(typeinfo.TypeMap { key: s, value: un });
    let map2: typeinfo.Type = typeinfo.TypeMap(typeinfo.TypeMap { key: v, value: un });
    if (semtypes.equal(i, wide) || semtypes.equal(i, u) || semtypes.equal(i, c)) { return 1; }
    if (semtypes.equal(s, v) || semtypes.equal(f, p) || typeinfo.spelling(f) != typeinfo.spelling(p)) { return 2; }
    if (semtypes.equal(n, nw) || semtypes.equal(un, unw) || semtypes.equal(n, un)) { return 3; }
    if (semtypes.equal(sig, opaque) || semtypes.equal(sig, sv) || semtypes.equal(tuple, tuple2) || semtypes.equal(map, map2)) { return 4; }
    let array: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: tuple, view: false });
    if (!semtypes.equal(array, array) || !semtypes.equal(map, map) || !semtypes.concrete(array, false)) { return 5; }
    if (semtypes.concrete(p, false) || semtypes.concrete(opaque, false) || semtypes.equal(typeinfo.unchecked(), typeinfo.unchecked())) { return 6; }
    let av: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: tuple, view: true });
    if (ssasem.type_key(array) == ssasem.type_key(av)) { return 7; }
    let never: typeinfo.Type = typeinfo.TypeNever(typeinfo.TypeNever { tag: 0 });
    let unit_type: typeinfo.Type = typeinfo.TypeVoid(typeinfo.TypeVoid { tag: 0 });
    if (!semtypes.equal(never, never) || semtypes.equal(never, unit_type)) { return 8; }
    if (semtypes.concrete(never, false) || semtypes.concrete(never, true)) { return 9; }
    let partial: typeinfo.Type = typeinfo.TypeUnion(typeinfo.TypeUnion { name: "Result", args: [i, never] });
    let unit: typeinfo.Type = typeinfo.TypeUnion(typeinfo.TypeUnion { name: "Result", args: [i, unit_type] });
    if (!semtypes.concrete(partial, false) || semtypes.equal(partial, unit)) { return 10; }
    if (ssasem.type_key(partial) == ssasem.type_key(unit)) { return 11; }
    let literal: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 32, unsigned: false, is_char: false, polymorphic: true });
    let inferred: typeinfo.Type = typeinfo.TypeUnion(typeinfo.TypeUnion { name: "Result", args: [literal, never] });
    if (semtypes.equal(literal, i) || semtypes.concrete(literal, false) || semtypes.concrete(inferred, false)) { return 12; }
    let empty_values: typeinfo.Type = typeinfo.TypeMap(typeinfo.TypeMap { key: s, value: never });
    let empty_keys: typeinfo.Type = typeinfo.TypeMap(typeinfo.TypeMap { key: never, value: i });
    let empty_both: typeinfo.Type = typeinfo.TypeMap(typeinfo.TypeMap { key: never, value: never });
    for m in [empty_values, empty_keys, empty_both] {
        if (!semtypes.concrete(m, false) || !ssasem.is_supported_map(m)) { return 13; }
    }
    if (!ssasem.narrow_map_value(never) || !ssasem.retained_column(never)) { return 14; }
    let unknown: typeinfo.Type = typeinfo.TypeMap(typeinfo.TypeMap { key: s, value: typeinfo.unchecked() });
    if (semtypes.concrete(unknown, false) || ssasem.is_supported_map(unknown)) { return 15; }
    return 0;
}
`

const semanticPhi = `
params = [bt, st, st]; types = [bt, st, st, st]; result = st;
graph = ssa.SFunc { name: "phi", nparams: 3, nvals: 4, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1), inst(ssa.ParamIns, 2, [], 2)], term: branch() },
    ssa.SBlock { id: 27, preds: [7], insts: [], term: br(37) },
    ssa.SBlock { id: 17, preds: [7], insts: [], term: br(37) },
    ssa.SBlock { id: 37, preds: [17, 27], insts: [inst(ssa.PhiIns, 3, [1, 2], 0)], term: ret(3) }
] };
`

const semanticArrayLend = `
let av: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: i32t, view: true });
params = [ia]; types = [ia, av]; result = av;
graph = ssa.SFunc { name: "lend", nparams: 1, nvals: 2, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ArrayLendSem, 1, [0], 0)], term: ret(1) }
] };
`

const semanticByteView = `
let byte: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 8, unsigned: true, is_char: false, polymorphic: false });
let bv: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: byte, view: true });
params = [st]; types = [st, bv]; result = bv;
graph = ssa.SFunc { name: "byte_view", nparams: 1, nvals: 2, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.StrByteViewSem, 1, [0], 0)], term: ret(1) }
] };
`

const semanticProjectedViewPhi = `
let av: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: i32t, view: true });
let stored: typeinfo.Type = typeinfo.TypeTuple(typeinfo.TypeTuple { elements: [ia, ia] });
params = [stored, bt]; types = [stored, bt, i32t, ia, i32t, av, ia, i32t, av, av, i32t]; result = i32t;
graph = ssa.SFunc { name: "projected_view_phi", nparams: 2, nvals: 11, entry: 7, takes_env: false, blocks: [
  ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1), inst(ssa.ConstIntIns, 2, [], 0)], term: branch_on(1) },
  ssa.SBlock { id: 17, preds: [7], insts: [inst(ssa.TupleGetSem, 3, [0], 0), inst(ssa.LengthSem, 4, [3], 0), inst(ssa.ArrSliceSem, 5, [3, 2, 4], 0)], term: br(37) },
  ssa.SBlock { id: 27, preds: [7], insts: [inst(ssa.TupleGetSem, 6, [0], 1), inst(ssa.LengthSem, 7, [6], 0), inst(ssa.ArrSliceSem, 8, [6, 2, 7], 0)], term: br(37) },
  ssa.SBlock { id: 37, preds: [17, 27], insts: [inst(ssa.PhiIns, 9, [5, 8], 0), inst(ssa.LengthSem, 10, [9], 0)], term: ret(10) }
] };
`

const semanticAppendRange = `
params = [st, view, i32t, i32t]; types = [st, view, i32t, i32t, st]; result = st;
graph = ssa.SFunc { name: "append_range", nparams: 4, nvals: 5, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1), inst(ssa.ParamIns, 2, [], 2), inst(ssa.ParamIns, 3, [], 3),
        inst(ssa.AppendRangeSem, 4, [0, 1, 2, 3], 0)], term: ret(4) }
] };
`

const semanticViewMutation = `
let av: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: i32t, view: true });
params = [av, i32t, i32t]; types = [av, i32t, i32t, av]; result = av;
graph = ssa.SFunc { name: "view_mutation", nparams: 3, nvals: 4, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1), inst(ssa.ParamIns, 2, [], 2),
        inst(ssa.AppendSem, 3, [0, 2], 0)], term: ret(3) }
] };
`

func semanticCases() []struct{ name, change, want string } {
	base := []struct{ name, change, want string }{
		{"nested-projections", "", ""},
		{"array-lend", semanticArrayLend, ""},
		{"projected-view-phi", semanticProjectedViewPhi, ""},
		{"branch-local-view-phi", semanticProjectedViewPhi + `
let blocks: ssa.SBlock[] = [];
for block in graph.blocks {
  let code: ssa.SInst[] = [];
  for op in block.insts {
    code = code.append(if (op.result == 3 || op.result == 6) { inst(ssa.ArrayNewSem, op.result, [], 0) } else { op });
  }
  blocks = blocks.append(ssa.SBlock { ...block, insts: code });
}
graph = ssa.SFunc { ...graph, blocks: blocks };
`, "dependency unavailable at use"},
		{"array-view-cannot-append", semanticViewMutation, "append receiver must own storage"},
		{"array-view-cannot-update", semanticViewMutation + "graph = change(graph, 3, inst(ssa.WithSem, 3, [0, 1, 2], 0));", "with receiver must own storage"},
		{"array-view-needs-owned-construction", semanticArrayLend + "graph = change(graph, 1, inst(ssa.ArrayNewSem, 1, [], 0));", "array construction must own storage"},
		{"append-range", semanticAppendRange, ""},
		{"append-range-arity", semanticAppendRange + "graph = change(graph, 4, inst(ssa.AppendRangeSem, 4, [0, 1, 2], 0));", "append range arity"},
		{"append-range-view-receiver", semanticAppendRange + "types = types.with(0, view); params = params.with(0, view);", "append range string type"},
		{"append-range-bound-type", semanticAppendRange + "types = types.with(2, st); params = params.with(2, st);", "append range bound type"},
		{"byte-view", semanticByteView, ""},
		{"byte-view-string-view", semanticByteView + "types = [view, bv]; params = [view];", ""},
		{"byte-view-call", semanticByteView + `calls = [contract("lend", [st], [passing.Borrow], bv)]; anchors = [ssasem.Anchor { name: "lend", params: [0] }]; graph = change(graph, 1, call_inst(1, "lend", [0]));`, ""},
		{"byte-view-literal", semanticByteView + `params = []; graph = ssa.SFunc { ...graph, nparams: 0 }; graph = change(graph, 0, ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ConstStrIns, result: 0, args: [], imm: 0, str: "hello", counted: false });`, ""},
		{"byte-view-local-source", semanticByteView + `params = []; calls = [contract("source", [], [], st)]; graph = ssa.SFunc { ...graph, nparams: 0 }; graph = change(graph, 0, call_inst(0, "source", []));`, ""},
		{"array-view-local-source", semanticByteView + `let owned: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: byte, view: false }); params = []; types = [owned, bv]; graph = ssa.SFunc { ...graph, nparams: 0 }; graph = change(graph, 0, inst(ssa.ArrayNewSem, 0, [], 0)); graph = change(graph, 1, inst(ssa.ArrayLendSem, 1, [0], 0));`, ""},
		{"byte-view-tuple", semanticByteView + `result = typeinfo.TypeTuple(typeinfo.TypeTuple { elements: [bv, bv] }); types = types.append(result); let b = graph.blocks[0]; graph = ssa.SFunc { ...graph, nvals: 3, blocks: [ssa.SBlock { ...b, insts: b.insts.append(inst(ssa.TupleNewSem, 2, [1, 1], 0)), term: ret(2) }] };`, ""},
		{"byte-view-arity", semanticByteView + "graph = change(graph, 1, inst(ssa.StrByteViewSem, 1, [], 0));", "str bytes arity"},
		{"byte-view-receiver", semanticByteView + "types = [ia, bv]; params = [ia];", "str bytes receiver"},
		{"byte-view-cannot-own", semanticByteView + "result = typeinfo.TypeArray(typeinfo.TypeArray { elem: byte, view: false }); types = [st, result];", "str bytes result"},
		{"byte-view-element-type", semanticByteView + "result = typeinfo.TypeArray(typeinfo.TypeArray { elem: i32t, view: true }); types = [st, result];", "str bytes result"},
		{"byte-copy-cannot-view", semanticByteView + "graph = change(graph, 1, inst(ssa.StrBytesSem, 1, [0], 0));", "str bytes result"},
		{"array-view-copy-needs-lend", semanticArrayLend + "graph = change(graph, 1, inst(ssa.CopyIns, 1, [0], 0));", "copy or phi type"},
		{"array-lend-cannot-own", semanticArrayLend + "types = [av, ia]; params = [av]; result = ia;", "array lend type"},
		{"array-lend-element-type", semanticArrayLend + "let wrong: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: st, view: true }); types = [ia, wrong]; result = types[1];", "array lend type"},
		{"array-lend-arity", semanticArrayLend + "graph = change(graph, 1, inst(ssa.ArrayLendSem, 1, [], 0));", "array lend arity"},
		{"phi", semanticPhi, ""},
		{"phi-view-mismatch", semanticPhi + "types = types.with(2, view); params = params.with(2, view);", "copy or phi type"},
		{"branch-needs-bool", semanticPhi + "types = types.with(0, i32t); params = params.with(0, i32t);", "condition type"},
		{"string-view-mismatch", "types = types.with(5, view);", "copy or phi type"},
		{"projection-result", "types = types.with(4, view);", "array projection type"},
		{"projection-arity", "graph = change(graph, 3, inst(ssa.ArrayGetSem, 3, [2], 0));", "array projection arity"},
		{"projection-container", "graph = change(graph, 3, inst(ssa.ArrayGetSem, 3, [0, 1], 0));", "array container type"},
		{"projection-index", "types = types.with(1, i64t); params = params.with(1, i64t);", "array index type"},
		{"tuple-index-negative", "graph = change(graph, 2, inst(ssa.TupleGetSem, 2, [0], 0 - 1));", "tuple projection index"},
		{"tuple-index-large", "graph = change(graph, 2, inst(ssa.TupleGetSem, 2, [0], 2));", "tuple projection index"},
		{"array-element", "graph = change(graph, 6, inst(ssa.ArrayNewSem, 6, [1], 0));", "array element type"},
		{"tuple-element", "graph = change(graph, 10, inst(ssa.TupleNewSem, 10, [9, 5], 0));", "tuple element type"},
		{"tuple-arity", "graph = change(graph, 10, inst(ssa.TupleNewSem, 10, [5], 0));", "tuple construction arity"},
		{"parameter-type", "params = params.with(1, i64t);", "parameter type or identity"},
		{"missing-parameter", "graph = change(graph, 1, inst(ssa.ConstIntIns, 1, [], 0));", "missing parameter definition"},
		{"return-type", "result = view;", "return type"},
		{"missing-return", "let b = graph.blocks[0]; b = ssa.SBlock { ...b, term: ret(0 - 1) }; graph = ssa.SFunc { ...graph, blocks: [b] };", "missing return value"},
		{"unknown-type", "types = types.with(5, typeinfo.unchecked());", "unresolved value type"},
		{"never-value", "types = types.with(5, typeinfo.TypeNever(typeinfo.TypeNever { tag: 0 }));", "unresolved value type"},
		{"polymorphic-type", "types = types.with(5, typeinfo.TypeFloat(typeinfo.TypeFloat { width: 64, polymorphic: true }));", "unresolved value type"},
		{"opaque-signature", "types = types.with(5, typeinfo.TypeFunc(typeinfo.TypeFunc { param_types: [], param_own: [], ret_own: false, ret_type: st, params_known: false, once: false }));", "unresolved value type"},
		{"string-constant", `graph = change(graph, 5, ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ConstStrIns, result: 5, args: [], imm: 0, str: "a", counted: false });`, ""},
		{"string-constant-type", `graph = change(graph, 9, ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ConstStrIns, result: 9, args: [], imm: 0, str: "a", counted: false });`, "string constant type"},
		{"string-concat", `graph = change(graph, 5, ssa.semantic_binary(5, [4, 4], 0, ast.AddOp));`, ""},
		{"string-equality", `graph = change(graph, 7, ssa.semantic_binary(7, [4, 5], 0, ast.EqOp));`, ""},
		{"string-ordering", `graph = change(graph, 7, ssa.semantic_binary(7, [4, 5], 0, ast.LtOp));`, ""},
		{"string-concat-type", `graph = change(graph, 9, ssa.semantic_binary(9, [4, 4], 0, ast.AddOp));`, "binary operator contract"},
		{"physical-allocation", "graph = change(graph, 6, inst(ssa.AllocIns, 6, [5], 0));", "unsupported semantic operation"},
		{"physical-load", "graph = change(graph, 4, inst(ssa.LoadElemIns, 4, [3, 1], 32));", "unsupported semantic operation"},
		{"call", `calls = [contract("g", [sa], [passing.Borrow], st)]; graph = change(graph, 5, call_inst(5, "g", [3]));`, ""},
		{"call-argument-type", `calls = [contract("g", [ia], [passing.Counted], st)]; graph = change(graph, 5, call_inst(5, "g", [3]));`, "call argument type"},
		{"call-arity", `calls = [contract("g", [sa, i32t], [passing.Borrow, passing.Value], st)]; graph = change(graph, 5, call_inst(5, "g", [3]));`, "call arity"},
		{"call-result-type", `calls = [contract("g", [sa], [passing.Borrow], ia)]; graph = change(graph, 5, call_inst(5, "g", [3]));`, "call result type"},
		{"missing-call-contract", `graph = change(graph, 5, call_inst(5, "g", [3]));`, "missing call contract"},
		{"duplicate-call-contract", `calls = [contract("g", [sa], [passing.Borrow], st), contract("g", [], [], st)];`, "duplicate call contract"},
		{"call-contract-modes", `calls = [contract("g", [sa], [], st)];`, "call contract mode dimensions"},
		{"call-contract-unresolved", `calls = [contract("g", [typeinfo.unchecked()], [passing.Borrow], st)];`, "unresolved call parameter type"},
	}
	base = append(base, semanticRecordCases()...)
	return append(base, semanticEnumCases()...)
}

func semanticSource(indices []int) (string, string) {
	var source, main, want strings.Builder
	source.WriteString("import \"./passing\";\nimport \"./ir\";\nimport \"./ssa\";\nimport \"./ssasem\";\nimport \"./sourcepos\";\nimport \"./semtypes\";\nimport \"./semrecords\";\nimport \"./typeinfo\";\nimport \"./ast\";\n")
	source.WriteString(semanticHelpers)
	main.WriteString("function main(): i32 { if (type_checks() != 0) { return 90; }\n")
	for _, i := range indices {
		tc := semanticCases()[i]
		fmt.Fprintf(&source, "function semantic_case_%d(): i32 {\n%s\n%s\n", i, semanticFixture, tc.change)
		source.WriteString(`
let before = ssa.print_func(graph);
let checked = ssasem.analyze(ssasem.Func { env_drops: ssasem.no_env_drops(), shape_slot: false, schema_checked: false, source_positions: sourcepos.no_source(),  envs: [], anchors: anchors, dyns: [], shadows: [], finalizers: [], map_module: true, dbg_vals: [], dbg_names: [], dbg_pieces: [], graph: graph, values: types, params: params, result: result, records: semrecords.records_of(records), enums: semrecords.enums_of(enums), calls: ssasem.calls_of(calls) });
if (checked.ok != (checked.why == "") || checked.flow.ok != checked.ok) { return 2; }
if (before != ssa.print_func(graph)) { return 3; }
if (!checked.ok && (checked.dependencies.len() != 0 || checked.flow.live_in.at.len() != 0 || checked.flow.live_out.at.len() != 0)) { return 4; }
`)
		if i == 0 {
			source.WriteString(`
if (!checked.ok) { print(checked.why); return 5; }
let expected: i32[][] = [[], [], [0], [2, 0], [3, 2, 0], [4, 3, 2, 0], [], [], [], [], []];
let at: i32 = 0;
while (at < expected.len()) {
    if (checked.dependencies[at].len() != expected[at].len()) { return 6; }
    let dep: i32 = 0;
    while (dep < expected[at].len()) {
        if (checked.dependencies[at][dep] != expected[at][dep]) { return 7; }
        dep = dep + 1;
    }
    at = at + 1;
}
`)
		}
		if tc.name == "projected-view-phi" {
			source.WriteString(`
if (!checked.ok || checked.parents[9].len() != 1 || checked.parents[9][0] != 0) { return 18; }
if (checked.dependencies[9].len() != 1 || checked.dependencies[9][0] != 0) { return 19; }
`)
		}
		if tc.name == "record-replacement" {
			source.WriteString(`
if (!checked.ok) { print(checked.why); return 8; }
if (checked.dependencies[1].len() != 1 || checked.dependencies[1][0] != 0) { return 9; }
if (checked.dependencies[3].len() != 0 || checked.dependencies[4].len() != 1 || checked.dependencies[4][0] != 3) { return 10; }
if (checked.dependencies[6].len() != 0) { return 11; }
`)
		}
		if tc.want == "" && (strings.HasPrefix(tc.name, "byte-view") || tc.name == "array-lend" || tc.name == "array-view-local-source") {
			source.WriteString(`
if (!checked.ok) { print(checked.why); return 12; }
if (checked.dependencies[1].len() != 1 || checked.dependencies[1][0] != 0) { return 13; }
let f = ssasem.Func { env_drops: ssasem.no_env_drops(), shape_slot: false, schema_checked: false, source_positions: sourcepos.no_source(),  envs: [], anchors: anchors, dyns: [], shadows: [], finalizers: [], map_module: true, dbg_vals: [], dbg_names: [], dbg_pieces: [], graph: graph, values: types, params: params, result: result, records: semrecords.records_of(records), enums: semrecords.enums_of(enums), calls: ssasem.calls_of(calls) };
let anchor = ssasem.result_anchor(f, anchors, []);
if (!ssasem.holds_view(f, result) || anchor.pending) { return 14; }
`)
			switch tc.name {
			case "byte-view-local-source", "array-view-local-source":
				source.WriteString("if (!anchor.escapes || anchor.params.len() != 0) { return 15; }\n")
			case "byte-view-literal":
				source.WriteString("if (anchor.escapes || anchor.params.len() != 0) { return 16; }\n")
			default:
				source.WriteString("if (anchor.escapes || anchor.params.len() != 1 || anchor.params[0] != 0) { return 17; }\n")
			}
		}
		source.WriteString("print(checked.why); return 0; }\n")
		fmt.Fprintf(&main, "if (semantic_case_%d() != 0) { return %d; }\n", i, i+1)
		want.WriteString(tc.want + "\n")
	}
	main.WriteString("return 0; }\n")
	source.WriteString(main.String())
	return source.String(), want.String()
}

func TestSelfHostSSASemantic(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	t.Run("cases", func(t *testing.T) {
		for i, tc := range semanticCases() {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				copySelfHostDriver(t, dir, "ssasem.fern")
				source, want := semanticSource([]int{i})
				if err := os.WriteFile(filepath.Join(dir, "semantic.fern"), []byte(source), 0o644); err != nil {
					t.Fatal(err)
				}
				bin := buildSelfHostBin(t, gcc, dir, "semantic.fern", "semantic")
				got, err := runX86_64Bin(runner, bin).CombinedOutput()
				if err != nil || string(got) != want {
					t.Fatalf("semantic verification: %v\ngot %q\nwant %q", err, got, want)
				}
			})
		}
	})
}

func TestSelfHostSSASemanticIRArm64(t *testing.T)  { testSemanticIR(t, "arm64-linux") }
func TestSelfHostSSASemanticIRX86_64(t *testing.T) { testSemanticIR(t, "x86-64-linux") }
func TestSelfHostSSASemanticIRWasm(t *testing.T)   { testSemanticIR(t, "wasm32-wasi") }

func testSemanticIR(t *testing.T, target string) {
	t.Helper()
	gcc, runner := x86_64Tooling(t)
	var armGCC, armRunner, wasmtime string
	if target == "arm64-linux" {
		armGCC, armRunner = arm64Tooling(t)
	}
	if target == "wasm32-wasi" {
		var err error
		wasmtime, err = exec.LookPath("wasmtime")
		if err != nil {
			t.Skip("wasmtime not on PATH")
		}
	}
	dir := copySelfHostTree(t)
	copySelfHostDriver(t, dir, "ssasem.fern")
	driver := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	root, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatal(err)
	}
	var indices []int
	for i := range semanticCases() {
		indices = append(indices, i)
	}
	source, want := semanticSource(indices)
	entry := filepath.Join(dir, "semantic.fern")
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := runX86_64Bin(runner, driver, "-target", target, "-emit", "asm", entry, root)
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	output, err := cmd.Output()
	if err != nil || len(output) == 0 {
		t.Fatalf("self-host compile: %v\n%s", err, diagnostics.String())
	}
	var run *exec.Cmd
	switch target {
	case "x86-64-linux":
		run = runX86_64Bin(runner, buildBin(t, gcc, dir, "semantic", string(output)))
	case "arm64-linux":
		run = runArm64Bin(armRunner, buildBinArm64(t, armGCC, dir, "semantic", string(output)))
	case "wasm32-wasi":
		wat := filepath.Join(dir, "semantic.wat")
		if err := os.WriteFile(wat, output, 0o644); err != nil {
			t.Fatal(err)
		}
		run = exec.Command(wasmtime, "run", "--env", e2eharness.SelfHostVerify, wat)
	}
	got, err := run.CombinedOutput()
	if err != nil || string(got) != want {
		t.Fatalf("semantic verification: %v\ngot %q\nwant %q", err, got, want)
	}
}
