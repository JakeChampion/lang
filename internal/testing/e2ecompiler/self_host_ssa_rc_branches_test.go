package e2ecompiler

const physicalBranchValues = `
let bt: typeinfo.Type = typeinfo.TypeBool(typeinfo.TypeBool { tag: 0 });
params = [bt]; types = [bt, i, i, row, row, row];
ops = [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ConstIntIns, 1, [], 7), inst(ssa.ConstIntIns, 2, [], 8),
    inst(ssa.ArrayNewSem, 3, [1], 0), inst(ssa.ArrayNewSem, 4, [2], 0)];
let entry = ssa.SBlock { id: 7, preds: [], insts: ops, term: ssa.STerm { kind_tag: ssa.BrIfTerm, cond: 0, t: 17, f: 27, value: 0, target: 0, targets: [] } };
let left = ssa.SBlock { id: 17, preds: [7], insts: [], term: ssa.STerm { kind_tag: ssa.BrTerm, target: 37, value: 0, cond: 0, t: 0, f: 0, targets: [] } };
let right = ssa.SBlock { ...left, id: 27 };
let join = ssa.SBlock { id: 37, preds: [17, 27], insts: [inst(ssa.PhiIns, 5, [3, 4], 0)], term: ret(5) };
blocks = [join, right, entry, left];
`

const physicalBranchProjections = physicalBranchValues + `
let owner: typeinfo.Type = typeinfo.TypeTuple(typeinfo.TypeTuple { elements: [row, row] });
types = [bt, i, i, row, row, owner, row, row, row];
entry = ssa.SBlock { ...entry, insts: ops.append(inst(ssa.TupleNewSem, 5, [3, 4], 0)) };
left = ssa.SBlock { ...left, insts: [inst(ssa.TupleGetSem, 6, [5], 0)] };
right = ssa.SBlock { ...right, insts: [inst(ssa.TupleGetSem, 7, [5], 1)] };
join = ssa.SBlock { ...join, insts: [inst(ssa.PhiIns, 8, [6, 7], 0)], term: ret(8) };
blocks = [join, left, right, entry];
`

func physicalRCBranchCases() []physicalRCCase {
	return []physicalRCCase{
		{"branch-phi", physicalBranchValues, "[passing.Value]"},
		{"edge-parent-drop", physicalBranchProjections, "[passing.Value]"},
		{"duplicate-phis", physicalBranchProjections + `
types = types.append(row); join = ssa.SBlock { ...join, insts: [inst(ssa.PhiIns, 8, [6, 7], 0), inst(ssa.PhiIns, 9, [6, 7], 0)] };
blocks = [right, join, left, entry];`, "[passing.Value]"},
		{"scalar-phis", physicalBranchValues + `
types = [bt, i, i, i, bt, row];
entry = ssa.SBlock { ...entry, insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ConstIntIns, 1, [], 7), inst(ssa.ConstIntIns, 2, [], 8)] };
join = ssa.SBlock { ...join, insts: [inst(ssa.PhiIns, 3, [1, 2], 0), inst(ssa.PhiIns, 4, [0, 0], 0), inst(ssa.ArrayNewSem, 5, [3], 0)] };
blocks = [join, right, entry, left];`, "[passing.Value]"},
		{"early-returns", physicalBranchValues + `
left = ssa.SBlock { ...left, term: ret(3) }; right = ssa.SBlock { ...right, term: ret(4) };
blocks = [right, entry, left];`, "[passing.Value]"},
		{"same-target", `
let bt: typeinfo.Type = typeinfo.TypeBool(typeinfo.TypeBool { tag: 0 });
types = [i, row, bt, row]; ops = [inst(ssa.ConstIntIns, 0, [], 7), inst(ssa.ArrayNewSem, 1, [0], 0), inst(ssa.ConstBoolIns, 2, [], 1)];
blocks = [ssa.SBlock { id: 27, preds: [7], insts: [inst(ssa.PhiIns, 3, [1], 0)], term: ret(3) },
    ssa.SBlock { id: 7, preds: [], insts: ops, term: ssa.STerm { kind_tag: ssa.BrIfTerm, cond: 2, t: 27, f: 27, value: 0, target: 0, targets: [] } }];`, ""},
		{"unreachable-predecessor", physicalBranchValues + `
types = types.append(i); types = types.append(row);
let dead = ssa.SBlock { id: 47, preds: [], insts: [inst(ssa.ConstIntIns, 6, [], 99), inst(ssa.ArrayNewSem, 7, [6], 0)], term: left.term };
join = ssa.SBlock { ...join, preds: [47, 27, 17], insts: [inst(ssa.PhiIns, 5, [7, 4, 3], 0)] };
blocks = [dead, join, right, entry, left];`, "[passing.Value]"},
		{"nested-joins", `
let bt: typeinfo.Type = typeinfo.TypeBool(typeinfo.TypeBool { tag: 0 });
params = [bt, bt]; types = [bt, bt, i, i, i, i, row, row, row, row, row];
ops = [inst(ssa.ParamIns, 0, [], 0), inst(ssa.ParamIns, 1, [], 1), inst(ssa.ConstIntIns, 2, [], 7), inst(ssa.ConstIntIns, 3, [], 8), inst(ssa.ConstIntIns, 4, [], 9), inst(ssa.ConstIntIns, 5, [], 10),
    inst(ssa.ArrayNewSem, 6, [2], 0), inst(ssa.ArrayNewSem, 7, [3], 0), inst(ssa.ArrayNewSem, 8, [4], 0), inst(ssa.ArrayNewSem, 9, [5], 0)];
let leaf = ssa.SBlock { id: 37, preds: [17], insts: [], term: ssa.STerm { kind_tag: ssa.BrTerm, target: 77, value: 0, cond: 0, t: 0, f: 0, targets: [] } };
blocks = [ssa.SBlock { id: 77, preds: [37, 47, 57, 67], insts: [inst(ssa.PhiIns, 10, [6, 8, 7, 9], 0)], term: ret(10) },
    ssa.SBlock { ...leaf, id: 67, preds: [27] }, ssa.SBlock { ...leaf, id: 47 },
    ssa.SBlock { id: 27, preds: [7], insts: [], term: ssa.STerm { kind_tag: ssa.BrIfTerm, cond: 1, t: 57, f: 67, value: 0, target: 0, targets: [] } },
    ssa.SBlock { id: 7, preds: [], insts: ops, term: ssa.STerm { kind_tag: ssa.BrIfTerm, cond: 0, t: 17, f: 27, value: 0, target: 0, targets: [] } },
    ssa.SBlock { id: 17, preds: [7], insts: [], term: ssa.STerm { kind_tag: ssa.BrIfTerm, cond: 1, t: 37, f: 47, value: 0, target: 0, targets: [] } },
    ssa.SBlock { ...leaf, id: 57, preds: [27] }, leaf];`, "[passing.Value, passing.Value]"},
	}
}
