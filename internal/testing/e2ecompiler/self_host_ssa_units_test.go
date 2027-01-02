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

const unitHelpers = `
function find(p: ssaunits.Plan, block: i32, point: i32, target: i32): ssaunits.Step {
    for s in p.steps { if (s.block == block && s.point == point && s.target == target) { return s; } }
    return ssaunits.Step { block: 0 - 1, point: 0 - 1, target: 0 - 1, supplies: [], drops: [], hand_roots: [], hand_fields: [] };
}
function replace(p: ssaunits.Plan, replacement: ssaunits.Step): ssaunits.Plan {
    let steps: ssaunits.Step[] = [];
    for s in p.steps {
        if (s.block == replacement.block && s.point == replacement.point && s.target == replacement.target) {
            steps = steps.append(replacement);
        } else { steps = steps.append(s); }
    }
    return ssaunits.Plan { ...p, steps: steps };
}
function supply(s: ssaunits.Step, at: i32, value: i32, slot: i32, mode: ssaunits.Transfer): bool {
    if (at < 0 || at >= s.supplies.len()) { return false; }
    let item = s.supplies[at];
    return item.value == value && item.slot == slot && item.mode == mode;
}
function drops(s: ssaunits.Step, expected: i32[]): bool {
    if (s.drops.len() != expected.len()) { return false; }
    let i: i32 = 0;
    while (i < expected.len()) { if (s.drops[i] != expected[i]) { return false; } i = i + 1; }
    return true;
}
`

const unitDuplicate = `
let stored: typeinfo.Type = typeinfo.TypeTuple(typeinfo.TypeTuple { elements: [sa, sa] });
params = [sa]; types = [sa, stored]; result = types[1]; modes = [passing.Counted];
graph = ssa.SFunc { name: "duplicate", nparams: 1, nvals: 2, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.TupleNewSem, 1, [0, 0], 0)], term: ret(1) }
] };
`

const unitByteViewHandback = `
let byte: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 8, unsigned: true, is_char: false, polymorphic: false });
let bv: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: byte, view: true });
types = [st, i32t, i32t, view, st, bv]; params = [st]; result = bv; modes = [passing.Borrow];
calls = [contract("borrow_bytes", [st], [passing.Borrow], bv)];
anchors = [ssasem.Anchor { name: "borrow_bytes", params: [0] }];
graph = ssa.SFunc { name: "return_byte_view", nparams: 1, nvals: 6, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ConstIntIns, 1, [], 0), inst(ssa.ConstIntIns, 2, [], 3),
        inst(ssa.SliceSem, 3, [0, 1, 2], 0), inst(ssa.StrAsSem, 4, [3], 0), call_inst(5, "borrow_bytes", [4])], term: ret(5) }
] };
`

const unitLoop = `
params = [sa, bt]; types = [sa, bt, sa]; result = sa; modes = [passing.Counted, passing.Value];
graph = ssa.SFunc { name: "loop", nparams: 2, nvals: 3, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 37, preds: [17], insts: [], term: ret(2) },
    ssa.SBlock { id: 27, preds: [17], insts: [], term: br(17) },
    ssa.SBlock { id: 17, preds: [7, 27], insts: [inst(ssa.PhiIns, 2, [0, 2], 0)], term: ssa.STerm { kind_tag: ssa.BrIfTerm, cond: 1, t: 27, f: 37, target: 0, value: 0, targets: [] } },
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1)], term: br(17) }
] };
`

const unitCall = `
let callee: ssasem.Contract = contract("g", [sa, sa], [passing.Borrow, passing.Counted], sa);
calls = [callee];
params = [sa, sa]; types = [sa, sa, sa, sa]; result = sa; modes = [passing.Counted, passing.Counted];
graph = ssa.SFunc { name: "call", nparams: 2, nvals: 4, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1), call_inst(2, "g", [0, 1]), call_inst(3, "g", [0, 0])], term: ret(3) }
] };
`

const unitString = `
params = [st]; types = [st, st, st]; result = st; modes = [passing.Borrow];
graph = ssa.SFunc { name: "concat", nparams: 1, nvals: 3, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ConstStrIns, result: 1, args: [], imm: 0, str: "a", counted: false }, ssa.semantic_binary(2, [0, 1], 0, ast.AddOp)], term: ret(0) }
] };
`

const unitHeld = `
let pt: typeinfo.Type = typeinfo.TypeTuple(typeinfo.TypeTuple { elements: [sa, st] });
params = [sa, st, i32t]; types = [sa, st, i32t, st, sa, pt]; result = pt; modes = [passing.Counted, passing.Counted, passing.Value];
graph = ssa.SFunc { name: "held", nparams: 3, nvals: 6, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1), inst(ssa.ParamIns, 2, [], 2), inst(ssa.ArrayGetSem, 3, [0, 2], 0), inst(ssa.WithSem, 4, [0, 2, 1], 0), inst(ssa.TupleNewSem, 5, [4, 3], 0)], term: ret(5) }
] };
`

const unitHeldDies = `
params = [sa, i32t]; types = [sa, i32t, st, sa]; result = sa; modes = [passing.Counted, passing.Value];
graph = ssa.SFunc { name: "dies", nparams: 2, nvals: 4, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1), inst(ssa.ArrayGetSem, 2, [0, 1], 0), inst(ssa.WithSem, 3, [0, 1, 2], 0)], term: ret(3) }
] };
`

const unitLentOwner = `
calls = [contract("g", [st, sa], [passing.Borrow, passing.Counted], sa)];
params = [sa, i32t]; types = [sa, i32t, st, sa]; result = sa; modes = [passing.Counted, passing.Value];
graph = ssa.SFunc { name: "lent", nparams: 2, nvals: 4, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1), inst(ssa.ArrayGetSem, 2, [0, 1], 0), call_inst(3, "g", [2, 0])], term: ret(3) }
] };
`

const unitLentOwnerKept = `
calls = [contract("g", [st, sa], [passing.Borrow, passing.Counted], sa)];
params = [sa, i32t]; types = [sa, i32t, st, sa, st]; result = sa; modes = [passing.Counted, passing.Value];
graph = ssa.SFunc { name: "lentkept", nparams: 2, nvals: 5, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1), inst(ssa.ArrayGetSem, 2, [0, 1], 0), call_inst(3, "g", [2, 0]), inst(ssa.ArrayGetSem, 4, [0, 1], 0)], term: ret(3) }
] };
`

const unitLentPhi = `
params = [pair, st, bt]; types = [pair, st, bt, st, st]; result = st; modes = [passing.Borrow, passing.Borrow, passing.Value];
graph = ssa.SFunc { name: "lentphi", nparams: 3, nvals: 5, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 37, preds: [17], insts: [], term: ret(3) },
    ssa.SBlock { id: 27, preds: [17], insts: [inst(ssa.TupleGetSem, 4, [0], 0)], term: br(17) },
    ssa.SBlock { id: 17, preds: [7, 27], insts: [inst(ssa.PhiIns, 3, [1, 4], 0)], term: ssa.STerm { kind_tag: ssa.BrIfTerm, cond: 2, t: 27, f: 37, target: 0, value: 0, targets: [] } },
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1), inst(ssa.ParamIns, 2, [], 2)], term: br(17) }
] };
`

type unitCase struct{ name, setup, check, mutate, want string }

const unitSameDestination = `
params = [bt, st]; types = [bt, st, st]; result = st; modes = [passing.Value, passing.Counted];
graph = ssa.SFunc { name: "same_destination", nparams: 2, nvals: 3, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1)], term: ssa.STerm { ...branch(), t: 17, f: 17 } },
    ssa.SBlock { id: 17, preds: [7], insts: [inst(ssa.PhiIns, 2, [1], 0)], term: ret(2) }
] };
`

func unitCases() []unitCase {
	base := []unitCase{
		{"same-destination", unitSameDestination, `
let edges: i32 = 0;
for s in p.steps { if (s.point == ssaunits.edge_point()) { edges = edges + 1; } }
if (edges != 1 || !supply(find(p, 7, ssaunits.edge_point(), 17), 0, 1, 0, ssaunits.Move)) { return 93; }
`, "", ""},
		{"same-destination-duplicate-edge", unitSameDestination, "", `
let edge = find(p, 7, ssaunits.edge_point(), 17);
p = ssaunits.Plan { ...p, steps: p.steps.append(edge) };
`, "missing or duplicate edge step"},
		{"nested-projections", "", `
if (!p.payloads[2] || !drops(find(p, 7, 7, 0 - 1), [0])) { return 10; }
if (!p.payloads[3] || !drops(find(p, 7, 3, 0 - 1), [2])) { return 16; }
if (!p.held[4] || !drops(find(p, 7, 4, 0 - 1), [3])) { return 66; }
let r = find(p, 7, ssaunits.return_point(), 0 - 1);
if (!supply(r, 0, 5, 0, ssaunits.Retain) || !drops(r, [4])) { return 11; }
let created = find(p, 7, 6, 0 - 1);
if (!supply(created, 0, 5, 0, ssaunits.Retain) || !drops(created, [6])) { return 12; }
if (!drops(find(p, 7, 9, 0 - 1), [8])) { return 13; }
`, "", ""},
		{"borrowed-root", "modes = [passing.Borrow, passing.Value];", `
let r = find(p, 7, ssaunits.return_point(), 0 - 1);
if (!supply(r, 0, 5, 0, ssaunits.Retain) || !drops(r, [])) { return 14; }
`, "", ""},
		{"duplicate-store", unitDuplicate, `
let s = find(p, 7, 1, 0 - 1);
if (!supply(s, 0, 0, 0, ssaunits.Retain) || !supply(s, 1, 0, 1, ssaunits.Move) || !drops(s, [])) { return 15; }
if (!supply(find(p, 7, ssaunits.return_point(), 0 - 1), 0, 1, 0, ssaunits.Move)) { return 16; }
`, "", ""},
		{"borrowed-store", unitDuplicate + "modes = [passing.Borrow];", `
let s = find(p, 7, 1, 0 - 1);
if (!supply(s, 0, 0, 0, ssaunits.Retain) || !supply(s, 1, 0, 1, ssaunits.Retain)) { return 17; }
`, "", ""},
		{"branch-phis", semanticPhi + "modes = [passing.Value, passing.Counted, passing.Counted];", `
if (!drops(find(p, 7, ssaunits.edge_point(), 17), [2]) || !drops(find(p, 7, ssaunits.edge_point(), 27), [1])) { return 18; }
if (!supply(find(p, 17, ssaunits.edge_point(), 37), 0, 1, 0, ssaunits.Move)) { return 19; }
if (!supply(find(p, 27, ssaunits.edge_point(), 37), 0, 2, 0, ssaunits.Move)) { return 20; }
`, "", ""},
		{"loop-phi", unitLoop, `
if (!supply(find(p, 7, ssaunits.edge_point(), 17), 0, 0, 0, ssaunits.Move)) { return 21; }
if (!supply(find(p, 27, ssaunits.edge_point(), 17), 0, 2, 0, ssaunits.Move)) { return 22; }
`, "", ""},
		{"lent-projection-phi", unitLentPhi, `
if (p.owned[3] || p.owned[4]) { return 57; }
if (find(p, 7, ssaunits.edge_point(), 17).supplies.len() != 0 || find(p, 27, ssaunits.edge_point(), 17).supplies.len() != 0) { return 58; }
if (!supply(find(p, 37, ssaunits.return_point(), 0 - 1), 0, 3, 0, ssaunits.Retain)) { return 59; }
`, "", ""},
		{"counted-projection-phi", unitLentPhi + "modes = [passing.Counted, passing.Borrow, passing.Value];", `
if (!p.owned[3] || p.owned[4]) { return 60; }
if (!supply(find(p, 7, ssaunits.edge_point(), 17), 0, 1, 0, ssaunits.Retain)) { return 61; }
if (!supply(find(p, 27, ssaunits.edge_point(), 17), 0, 4, 0, ssaunits.Retain)) { return 62; }
`, "", ""},
		{"unused-parameter", unitDuplicate + `result = typeinfo.TypeVoid(typeinfo.TypeVoid { tag: 0 }); graph = ssa.SFunc { ...graph, nvals: 1, blocks: [ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0)], term: ret(0 - 1) }] }; types = [sa];`, `if (!drops(find(p, 7, ssaunits.entry_point(), 0 - 1), [0])) { return 23; }`, "", ""},
		{"byte-view-handback", unitByteViewHandback, `if (p.frame_views[3]) { return 63; }`, "", ""},
		{"byte-view-static-handback", unitByteViewHandback + `anchors = [ssasem.Anchor { name: "borrow_bytes", params: [] }];`, `if (!p.frame_views[3]) { return 64; }`, "", ""},
		{"byte-view-direct-handback", unitByteViewHandback + `graph = change(graph, 5, inst(ssa.StrByteViewSem, 5, [4], 0));`, `if (p.frame_views[3]) { return 65; }`, "", ""},
		{"missing-supply", unitDuplicate, "", `let s = find(p, 7, 1, 0 - 1); p = replace(p, ssaunits.Step { ...s, supplies: [] });`, "unit supply arity"},
		{"wrong-slot", unitDuplicate, "", `let s = find(p, 7, 1, 0 - 1); let a = s.supplies[0]; p = replace(p, ssaunits.Step { ...s, supplies: [ssaunits.Supply { ...a, slot: 1 }, s.supplies[1]] });`, "unit supply identity or slot"},
		{"double-move", unitDuplicate, "", `let s = find(p, 7, 1, 0 - 1); let a = s.supplies[0]; p = replace(p, ssaunits.Step { ...s, supplies: [ssaunits.Supply { ...a, mode: ssaunits.Move }, s.supplies[1]] });`, "move without counted unit"},
		{"borrowed-move", unitDuplicate + "modes = [passing.Borrow];", "", `let s = find(p, 7, 1, 0 - 1); let a = s.supplies[0]; p = replace(p, ssaunits.Step { ...s, supplies: [ssaunits.Supply { ...a, mode: ssaunits.Move }, s.supplies[1]] });`, "move without counted unit"},
		{"invalid-mode", unitDuplicate, "", `let s = find(p, 7, 1, 0 - 1); let a = s.supplies[0]; p = replace(p, ssaunits.Step { ...s, supplies: [ssaunits.Supply { ...a, mode: ssaunits.Undecided }, s.supplies[1]] });`, "invalid unit supply mode"},
		{"premature-parent-drop", "", "", `let s = find(p, 7, 5, 0 - 1); p = replace(p, ssaunits.Step { ...s, drops: [4] }); let r = find(p, 7, ssaunits.return_point(), 0 - 1); p = replace(p, ssaunits.Step { ...r, drops: [] });`, "borrow outlives container unit"},
		{"leaked-parent", "", "", `let s = find(p, 7, ssaunits.return_point(), 0 - 1); p = replace(p, ssaunits.Step { ...s, drops: [] });`, "counted unit leaks at return"},
		{"drop-moved-value", unitDuplicate, "", `let s = find(p, 7, 1, 0 - 1); p = replace(p, ssaunits.Step { ...s, drops: [0] });`, "drop without counted unit"},
		{"missing-return", unitDuplicate, "", `let steps: ssaunits.Step[] = []; for s in p.steps { if (s.point != ssaunits.return_point()) { steps = steps.append(s); } } p = ssaunits.Plan { ...p, steps: steps };`, "missing or duplicate return step"},
		{"duplicate-step", unitDuplicate, "", `p = ssaunits.Plan { ...p, steps: p.steps.append(p.steps[0]) };`, "missing or duplicate operation step"},
		{"extra-step", unitDuplicate, "", `p = ssaunits.Plan { ...p, steps: p.steps.append(ssaunits.Step { block: 999, point: 0, target: 0 - 1, supplies: [], drops: [], hand_roots: [], hand_fields: [] }) };`, "extra unit plan steps"},
		{"broken-edge-invariant", semanticPhi + "modes = [passing.Value, passing.Counted, passing.Counted];", "", `let s = find(p, 7, ssaunits.edge_point(), 17); p = replace(p, ssaunits.Step { ...s, drops: [] });`, "edge unit invariant mismatch"},
		{"edge-drops-live-unit", semanticPhi + "modes = [passing.Value, passing.Counted, passing.Counted];", "", `let s = find(p, 7, ssaunits.edge_point(), 17); p = replace(p, ssaunits.Step { ...s, drops: [1, 2] });`, "edge unit invariant mismatch"},
		{"changed-parameter-contract", unitDuplicate, "", `modes = [passing.Borrow];`, "move without counted unit"},
		{"missing-entry", unitDuplicate, "", `let steps: ssaunits.Step[] = []; for s in p.steps { if (s.point != ssaunits.entry_point()) { steps = steps.append(s); } } p = ssaunits.Plan { ...p, steps: steps };`, "missing or duplicate entry step"},
		{"invalid-drop-id", unitDuplicate, "", `let s = find(p, 7, 1, 0 - 1); p = replace(p, ssaunits.Step { ...s, drops: [99] });`, "drop value out of range"},
		{"call-supplies", unitCall, `
let first = find(p, 7, 2, 0 - 1);
if (first.supplies.len() != 1 || !supply(first, 0, 1, 1, ssaunits.Move) || !drops(first, [2])) { return 24; }
let second = find(p, 7, 3, 0 - 1);
if (second.supplies.len() != 1 || !supply(second, 0, 0, 1, ssaunits.Retain) || !drops(second, [0])) { return 25; }
if (!supply(find(p, 7, ssaunits.return_point(), 0 - 1), 0, 3, 0, ssaunits.Move)) { return 26; }
`, "", ""},
		{"call-moves-lent-alias", unitCall, "", `let c = find(p, 7, 3, 0 - 1); let a = c.supplies[0]; p = replace(p, ssaunits.Step { ...c, supplies: [ssaunits.Supply { ...a, mode: ssaunits.Move }], drops: [] });`, "a lent call operand borrows from a unit moved into the call"},
		{"call-borrowed-argument", unitCall + "modes = [passing.Borrow, passing.Counted];", `
let second = find(p, 7, 3, 0 - 1);
if (!supply(second, 0, 0, 1, ssaunits.Retain) || !drops(second, [])) { return 27; }
`, "", ""},
		{"changed-call-contract", unitCall, "", `f = ssasem.Func { ...f, calls: ssasem.calls_of([contract("g", [sa, sa], [passing.Borrow, passing.Borrow], sa)]) };`, "unit supply arity"},
		{"call-contract-mode", unitCall, "", `f = ssasem.Func { ...f, calls: ssasem.calls_of([contract("g", [sa, sa], [passing.Value, passing.Counted], sa)]) };`, "reference parameter mode"},
		{"dropped-call-contract", unitCall, "", `f = ssasem.Func { ...f, calls: ssasem.no_calls() };`, "missing call contract"},
		{"call-contract-index-length", unitCall, "", `f = ssasem.Func { ...f, calls: ssasem.Calls { list: f.calls.list, names: ssasem.no_calls().names } };`, "call contract index"},
		{"call-contract-index-name", unitCall, "", `f = ssasem.Func { ...f, calls: ssasem.Calls { list: f.calls.list, names: ssasem.calls_of([contract("h", [sa, sa], [passing.Borrow, passing.Counted], sa)]).names } };`, "call contract index"},
		{"call-lent-operand-owner", unitLentOwner, `
if (!p.held[2]) { return 55; }
let c = find(p, 7, 3, 0 - 1);
if (c.supplies.len() != 1 || !supply(c, 0, 0, 1, ssaunits.Move) || !drops(c, [2])) { return 56; }
`, "", ""},
		{"call-lent-operand-kept", unitLentOwnerKept, `
if (p.held[2]) { return 57; }
let c = find(p, 7, 3, 0 - 1);
if (c.supplies.len() != 1 || !supply(c, 0, 0, 1, ssaunits.Retain) || !drops(c, [])) { return 58; }
if (!drops(find(p, 7, 4, 0 - 1), [0])) { return 59; }
`, "", ""},
		{"call-moves-lent-owner", unitLentOwnerKept, "", `let c = find(p, 7, 3, 0 - 1); let a = c.supplies[0]; p = replace(p, ssaunits.Step { ...c, supplies: [ssaunits.Supply { ...a, mode: ssaunits.Move }], drops: [] });`, "a lent call operand borrows from a unit moved into the call"},
		{"held-element", unitHeld, `
if (!p.held[3] || p.held[4]) { return 35; }
let w = find(p, 7, 4, 0 - 1);
if (!supply(w, 0, 0, 0, ssaunits.Move) || !supply(w, 1, 1, 2, ssaunits.Move) || !drops(w, [])) { return 36; }
let t = find(p, 7, 5, 0 - 1);
if (!supply(t, 0, 4, 0, ssaunits.Move) || !supply(t, 1, 3, 1, ssaunits.Move) || !drops(t, [])) { return 37; }
`, "", ""},
		{"element-read-dies-first", unitHeldDies, `
if (!p.held[2]) { return 38; }
let w = find(p, 7, 3, 0 - 1);
if (!supply(w, 0, 0, 0, ssaunits.Move) || !supply(w, 1, 2, 2, ssaunits.Move) || !drops(w, [])) { return 39; }
`, "", ""},
		{"changed-hold", unitHeld, "", `p = ssaunits.Plan { ...p, held: p.held.with(3, false) };`, "element hold disagrees with the plan"},
		{"string-units", unitString, `
let s = find(p, 7, 2, 0 - 1);
// The append counts its left operand, which the frame still reads at the
// return, so the plan supplies a retain of it; the lowering then defers that
// retain and lends the operand to a plain concatenation (ssarc.deferred_retain),
// which takes nothing. The literal (value 1) is immortal and owns no unit, so
// only the concatenation is dropped.
if (s.supplies.len() != 1 || !supply(s, 0, 0, 0, ssaunits.Retain) || !drops(s, [2]) || p.owned[1] || !p.literal[1]) { return 28; }
if (!supply(find(p, 7, ssaunits.return_point(), 0 - 1), 0, 0, 0, ssaunits.Retain)) { return 29; }
`, "", ""},
	}
	base = append(base, unitRecordCases()...)
	base = append(base, unitReplayCases()...)
	return append(base, unitEnumCases()...)
}

func unitReplayCases() []unitCase {
	base := []unitCase{
		{"indexed-reordered-sparse-loop", unitLoop, "", `let steps: ssaunits.Step[] = []; let i = p.steps.len(); while (i > 0) { i = i - 1; steps = steps.append(p.steps[i]); } p = ssaunits.Plan { ...p, steps: steps };`, ""},
		{"indexed-missing-edge", unitLoop, "", `let steps: ssaunits.Step[] = []; for s in p.steps { if (s.block != 17 || s.point != ssaunits.edge_point() || s.target != 27) { steps = steps.append(s); } } p = ssaunits.Plan { ...p, steps: steps };`, "missing or duplicate edge step"},
	}
	for _, tc := range []struct{ name, setup, point, target, want string }{
		{"entry", unitDuplicate, "ssaunits.entry_point()", "0 - 1", "entry"},
		{"operation", unitDuplicate, "1", "0 - 1", "operation"},
		{"return", unitDuplicate, "ssaunits.return_point()", "0 - 1", "return"},
		{"edge", unitLoop, "ssaunits.edge_point()", "17", "edge"},
	} {
		for _, copies := range []int{2, 3} {
			mutation := fmt.Sprintf("let s = find(p, 7, %s, %s); let steps = p.steps;", tc.point, tc.target)
			for i := 1; i < copies; i++ {
				mutation += " steps = steps.append(s);"
			}
			mutation += " p = ssaunits.Plan { ...p, steps: steps };"
			base = append(base, unitCase{fmt.Sprintf("indexed-duplicate-%s-%d", tc.name, copies), tc.setup, "", mutation, "missing or duplicate " + tc.want + " step"})
		}
	}
	for _, tc := range []struct{ name, block, point, target string }{
		{"negative-block", "0 - 1", "0", "0 - 1"},
		{"large-block", "2147483647", "0", "0 - 1"},
		{"large-point", "7", "2147483647", "0 - 1"},
		{"unknown-point", "7", "0 - 4", "0 - 1"},
		{"parameter-step", "7", "0", "0 - 1"},
		{"entry-target", "7", "ssaunits.entry_point()", "7"},
		{"return-target", "7", "ssaunits.return_point()", "7"},
		{"operation-target", "7", "1", "7"},
		{"nonexistent-edge", "7", "ssaunits.edge_point()", "7"},
	} {
		mutation := fmt.Sprintf("let s = ssaunits.Step { block: %s, point: %s, target: %s, supplies: [], drops: [], hand_roots: [], hand_fields: [] }; p = ssaunits.Plan { ...p, steps: p.steps.append(s) };", tc.block, tc.point, tc.target)
		base = append(base, unitCase{"indexed-extra-" + tc.name, unitDuplicate, "", mutation, "extra unit plan steps"})
	}
	return base
}

func unitSource(indices []int, named bool) (string, string) {
	var source, main, want strings.Builder
	source.WriteString("import \"std/process\";\nimport \"./passing\";\nimport \"./ir\";\nimport \"./ssa\";\nimport \"./ssasem\";\nimport \"./sourcepos\";\nimport \"./semtypes\";\nimport \"./semrecords\";\nimport \"./typeinfo\";\nimport \"./ssaunits\";\nimport \"./ast\";\n")
	source.WriteString(semanticHelpers + unitHelpers)
	main.WriteString("function main(): i32 {\n")
	if named {
		main.WriteString("let name = process.arguments()[1];\n")
	}
	cases := unitCases()
	for _, i := range indices {
		tc := cases[i]
		fmt.Fprintf(&source, "function unit_case_%d(): i32 {\n%s\nlet modes: passing.Mode[] = [passing.Counted, passing.Value];\n%s\n", i, semanticFixture, tc.setup)
		source.WriteString(`
let f = ssasem.Func { env_drops: ssasem.no_env_drops(), shape_slot: false, schema_checked: false, source_positions: sourcepos.no_source(),  envs: [], anchors: anchors, dyns: [], shadows: [], finalizers: [], map_module: true, dbg_vals: [], dbg_names: [], dbg_pieces: [], graph: graph, values: types, params: params, result: result, records: semrecords.records_of(records), enums: semrecords.enums_of(enums), calls: ssasem.calls_of(calls) };
let p = ssaunits.plan(f, modes, ssaunits.no_view());
if (!p.ok) { print(p.why); return 1; }
// A taken payload is a unit of its own at the read; a hold on the same
// read would retain it a second time (the with_through_copy leak).
let hp: i32 = 0;
while (hp < p.held.len()) { if (p.held[hp] && p.payloads[hp]) { return 90; } hp = hp + 1; }
`)
		if i == 0 {
			source.WriteString(`
let bad = ssaunits.plan(f, [], ssaunits.no_view());
if (bad.ok || bad.steps.len() != 0 || bad.why != "parameter mode dimensions") { return 31; }
bad = ssaunits.plan(f, [passing.Value, passing.Value], ssaunits.no_view());
if (bad.ok || bad.steps.len() != 0 || bad.why != "reference parameter mode") { return 32; }
bad = ssaunits.plan(f, [passing.Counted, passing.Counted], ssaunits.no_view());
if (bad.ok || bad.steps.len() != 0 || bad.why != "scalar parameter mode") { return 33; }
let opaque_types: typeinfo.Type[] = [typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Box", args: [] })];
for opaque in opaque_types {
    let g = ssa.SFunc { name: "opaque", nparams: 1, nvals: 1, entry: 7, takes_env: false, blocks: [
        ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0)], term: ret(0) }
    ] };
    bad = ssaunits.plan(ssasem.Func { env_drops: ssasem.no_env_drops(), shape_slot: false, schema_checked: false, source_positions: sourcepos.no_source(),  envs: [], anchors: [], dyns: [], shadows: [], finalizers: [], map_module: true, dbg_vals: [], dbg_names: [], dbg_pieces: [], graph: g, values: [opaque], params: [opaque], result: opaque, records: semrecords.no_records(), enums: semrecords.no_enums(), calls: ssasem.no_calls() }, [passing.Counted], ssaunits.no_view());
    if (bad.ok || bad.steps.len() != 0 || bad.why != "unsupported counted-unit type") { return 34; }
}
`)
		}
		source.WriteString(tc.check + "\n" + tc.mutate + "\n")
		if strings.HasPrefix(tc.name, "indexed-") {
			fmt.Fprintf(&source, "if (ssaunits.verify_planned(f, modes, p) != %q) { return 91; }\n", tc.want)
			fmt.Fprintf(&source, "if (ssaunits.verify(f, modes, p) != %q) { return 92; }\n", tc.want)
		}
		source.WriteString("print(ssaunits.verify(f, modes, p)); return 0; }\n")
		if named {
			fmt.Fprintf(&main, "if (name == %q) { return unit_case_%d(); }\n", tc.name, i)
		} else {
			fmt.Fprintf(&main, "if (unit_case_%d() != 0) { return %d; }\n", i, i+1)
		}
		want.WriteString(tc.want + "\n")
	}
	if named {
		main.WriteString("return 1; }\n")
	} else {
		main.WriteString("return 0; }\n")
	}
	source.WriteString(main.String())
	return source.String(), want.String()
}

func TestSelfHostSSAUnits(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "ssaunits.fern")
	cases := unitCases()
	indices := make([]int, len(cases))
	for i := range cases {
		indices[i] = i
	}
	source, _ := unitSource(indices, true)
	if err := os.WriteFile(filepath.Join(dir, "units.fern"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "units.fern", "units")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := tc.want + "\n"
			got, err := runX86_64Bin(runner, bin, tc.name).CombinedOutput()
			if err != nil || string(got) != want {
				t.Fatalf("unit verification: %v\ngot %q\nwant %q", err, got, want)
			}
		})
	}
}

func TestSelfHostSSAUnitsIRArm64(t *testing.T)  { testUnitsIR(t, "arm64-linux") }
func TestSelfHostSSAUnitsIRX86_64(t *testing.T) { testUnitsIR(t, "x86-64-linux") }
func TestSelfHostSSAUnitsIRWasm(t *testing.T)   { testUnitsIR(t, "wasm32-wasi") }

func TestSelfHostSSAUnitsIndexedReplay(t *testing.T) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "ssaunits.fern")
	var indices []int
	for i, tc := range unitCases() {
		if strings.HasPrefix(tc.name, "indexed-") {
			indices = append(indices, i)
		}
	}
	source, _ := unitSource(indices, false)
	path := filepath.Join(dir, "indexed.fern")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"arm64-linux", "x86-64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, path, target, nil, "FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

func testUnitsIR(t *testing.T, target string) {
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
	copySelfHostDriver(t, dir, "ssaunits.fern")
	driver := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	root, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatal(err)
	}
	var indices []int
	for i := range unitCases() {
		indices = append(indices, i)
	}
	source, want := unitSource(indices, false)
	entry := filepath.Join(dir, "units.fern")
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
		run = runX86_64Bin(runner, buildBin(t, gcc, dir, "units", string(output)))
	case "arm64-linux":
		run = runArm64Bin(armRunner, buildBinArm64(t, armGCC, dir, "units", string(output)))
	case "wasm32-wasi":
		wat := filepath.Join(dir, "units.wat")
		if err := os.WriteFile(wat, output, 0o644); err != nil {
			t.Fatal(err)
		}
		run = exec.Command(wasmtime, "run", "--env", e2eharness.SelfHostVerify, wat)
	}
	got, err := run.CombinedOutput()
	if err != nil || string(got) != want {
		t.Fatalf("unit verification: %v\ngot %q\nwant %q", err, got, want)
	}
}
