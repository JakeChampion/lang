package e2ecompiler

const semanticRecord = `
let recordType: typeinfo.Type = typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Box", args: [i32t] });
let wideRecord: typeinfo.Type = typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Box", args: [i64t] });
let record = semrecords.Record { flat: false, declared: [], secret: false, views: false, nests_func: false, ty: recordType, fields: [
    semrecords.Field { name: "xs", ty: ia }, semrecords.Field { name: "n", ty: i32t }
], checked: false, id: 0, needs: semrecords.unknown_needs() };
records = [record];
params = [recordType]; types = [recordType, ia, i32t, recordType, ia, i32t, i32t]; result = i32t;
graph = ssa.SFunc { name: "replacement", nparams: 1, nvals: 7, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [
        inst(ssa.ParamIns, 0, [], 0), field(1, 0, 0, "xs"), inst(ssa.ConstIntIns, 2, [], 1),
        inst(ssa.RecordNewSem, 3, [1, 2], 0), field(4, 3, 0, "xs"),
        inst(ssa.ConstIntIns, 5, [], 0), inst(ssa.ArrayGetSem, 6, [4, 5], 0)
    ], term: ret(6) }
] };
`

func semanticRecordCases() []struct{ name, change, want string } {
	cases := []struct{ name, change, want string }{
		{"record-replacement", "", ""},
		{"record-generic-instances", `records = records.append(semrecords.Record { flat: false, declared: [], secret: false, views: false, nests_func: false, ty: wideRecord, fields: [semrecords.Field { name: "xs", ty: typeinfo.TypeArray(typeinfo.TypeArray { elem: i64t, view: false }) }, semrecords.Field { name: "n", ty: i64t }], checked: false, id: 0, needs: semrecords.unknown_needs() });`, ""},
		{"record-recursive-schema", `let node: typeinfo.Type = typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Node", args: [] }); records = records.append(semrecords.Record { flat: false, declared: [], secret: false, views: false, nests_func: false, ty: node, fields: [semrecords.Field { name: "children", ty: typeinfo.TypeArray(typeinfo.TypeArray { elem: node, view: false }) }], checked: false, id: 0, needs: semrecords.unknown_needs() });`, ""},
		{"record-missing-schema", "records = [];", "missing record projection schema"},
		{"record-nests-function", `records = [semrecords.Record { ...record, nests_func: true }];`, "function value is not a field"},
		{"record-duplicate-schema", "records = records.append(record);", "duplicate record schema"},
		{"record-duplicate-schema-apart", `records = records.append(semrecords.Record { flat: false, declared: [], secret: false, views: false, nests_func: false, ty: typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Other", args: [] }), fields: [record.fields[1]], checked: false, id: 0, needs: semrecords.unknown_needs() }); records = records.append(record);`, "duplicate record schema"},
		{"record-unresolved-identity", `records = [semrecords.Record { ...record, ty: typeinfo.unchecked() }];`, "unresolved record identity"},
		{"record-nonnominal-identity", `records = [semrecords.Record { ...record, ty: ia }];`, "non-nominal record identity"},
		{"record-duplicate-field", `records = [semrecords.Record { ...record, fields: [record.fields[0], record.fields[0]] }];`, "duplicate record field name"},
		{"record-empty-field", `records = [semrecords.Record { ...record, fields: [semrecords.Field { name: "", ty: ia }] }];`, "empty record field name"},
		{"record-unresolved-field", `records = [semrecords.Record { ...record, fields: [semrecords.Field { name: "xs", ty: typeinfo.unchecked() }] }];`, "unresolved record field type"},
		{"record-void-field", `records = records.append(semrecords.Record { ...record, ty: typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Other", args: [] }), fields: [semrecords.Field { name: "xs", ty: typeinfo.TypeVoid(typeinfo.TypeVoid { tag: 0 }) }] });`, ""},
		{"record-never-field", `records = [semrecords.Record { ...record, fields: [semrecords.Field { name: "xs", ty: typeinfo.TypeNever(typeinfo.TypeNever { tag: 0 }) }] }];`, "unresolved record field type"},
		{"record-missing-nested-schema", `records = [semrecords.Record { ...record, fields: [semrecords.Field { name: "xs", ty: typeinfo.TypeArray(typeinfo.TypeArray { elem: wideRecord, view: false }) }] }];`, "missing nested record schema"},
		{"record-own-checked-keeps-a-fault", `records = [semrecords.own_checked(semrecords.Record { ...record, fields: [record.fields[0], record.fields[0]] })];`, "duplicate record field name"},
		{"record-own-checked-nested-schema", `records = [semrecords.own_checked(semrecords.Record { ...record, fields: [semrecords.Field { name: "xs", ty: typeinfo.TypeArray(typeinfo.TypeArray { elem: wideRecord, view: false }) }] })];`, "missing nested record schema"},
		{"record-own-checked-duplicate-schema", "records = [semrecords.own_checked(record), semrecords.own_checked(record)];", "duplicate record schema"},
		{"record-checked-skips-own-checks", `records = [semrecords.Record { ...record, fields: [record.fields[0], semrecords.Field { name: "", ty: i32t }], checked: true }];`, ""},
		{"record-unchecked-empty-field", `records = [semrecords.Record { ...record, fields: [record.fields[0], semrecords.Field { name: "", ty: i32t }] }];`, "empty record field name"},
		{"record-inconsistent-instance-fields", `records = records.append(semrecords.Record { flat: false, declared: [], secret: false, views: false, nests_func: false, ty: wideRecord, fields: [record.fields[1], record.fields[0]], checked: false, id: 0, needs: semrecords.unknown_needs() });`, "inconsistent record instance schema"},
		{"record-inconsistent-instance-arity", `records = records.append(semrecords.Record { flat: false, declared: [], secret: false, views: false, nests_func: false, ty: typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Box", args: [] }), fields: record.fields, checked: false, id: 0, needs: semrecords.unknown_needs() });`, "inconsistent record instance schema"},
		{"record-projection-arity", `graph = change(graph, 1, inst(ssa.RecordGetSem, 1, [], 0));`, "record projection arity"},
		{"record-negative-field-index", `graph = change(graph, 1, field(1, 0, 0 - 1, "xs"));`, "record projection index"},
		{"record-large-field-index", `graph = change(graph, 1, field(1, 0, 2, "xs"));`, "record projection index"},
		{"record-wrong-field-name", `graph = change(graph, 1, field(1, 0, 0, "n"));`, "record projection field identity"},
		{"record-wrong-field-type", "types = types.with(1, sa);", "record projection type"},
		{"record-scalar-field", `types = types.with(4, i32t); graph = change(graph, 4, field(4, 3, 1, "n")); graph = change(graph, 6, inst(ssa.CopyIns, 6, [4], 0));`, ""},
		{"record-construction-arity", "graph = change(graph, 3, inst(ssa.RecordNewSem, 3, [1], 0));", "record construction arity"},
		{"record-construction-field-type", "graph = change(graph, 3, inst(ssa.RecordNewSem, 3, [2, 1], 0));", "record field type"},
		{"record-construction-missing-instance", "types = types.with(3, wideRecord);", "missing record construction schema"},
		{"record-construction-nonnominal", "types = types.with(3, ia);", "missing record construction schema"},
	}
	for i := range cases {
		cases[i].change = semanticRecord + cases[i].change
	}
	return cases
}

const unitRecordDuplicate = `
let recordType: typeinfo.Type = typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Pair", args: [] });
records = [semrecords.Record { flat: false, declared: [], secret: false, views: false, nests_func: false, ty: recordType, fields: [
    semrecords.Field { name: "left", ty: sa }, semrecords.Field { name: "right", ty: sa }
], checked: false, id: 0, needs: semrecords.unknown_needs() }];
params = [sa]; types = [sa, recordType]; result = recordType; modes = [passing.Counted];
graph = ssa.SFunc { name: "duplicate", nparams: 1, nvals: 2, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), inst(ssa.RecordNewSem, 1, [0, 0], 0)], term: ret(1) }
] };
`

const unitRecordHanded = `
let recordType: typeinfo.Type = typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Box", args: [i32t] });
records = [semrecords.Record { flat: false, declared: [], secret: false, views: false, nests_func: false, ty: recordType, fields: [
    semrecords.Field { name: "xs", ty: ia }, semrecords.Field { name: "n", ty: i32t }
], checked: false, id: 0, needs: semrecords.unknown_needs() }];
calls = [contract("g", [ia], [passing.Borrow], ia), contract("h", [recordType, ia], [passing.Borrow, passing.Borrow], ia)];
params = [recordType]; types = [recordType, ia, ia]; result = ia; modes = [passing.Borrow];
graph = ssa.SFunc { name: "handed", nparams: 1, nvals: 3, entry: 7, takes_env: false, blocks: [
    ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0), field(1, 0, 0, "xs"), call_inst(2, "g", [1])], term: ret(2) }
] };
`

func unitRecordCases() []unitCase {
	return []unitCase{
		{"record-borrowed-replacement", semanticRecord + "modes = [passing.Borrow];", `
let created = find(p, 7, 3, 0 - 1);
if (!supply(created, 0, 1, 0, ssaunits.Retain) || !drops(created, [])) { return 40; }
if (!drops(find(p, 7, 4, 0 - 1), [3]) || !drops(find(p, 7, 6, 0 - 1), [4])) { return 41; }
`, "", ""},
		{"record-counted-replacement", semanticRecord + "modes = [passing.Counted];", `
if (!drops(find(p, 7, 1, 0 - 1), [0])) { return 42; }
let created = find(p, 7, 3, 0 - 1);
if (!supply(created, 0, 1, 0, ssaunits.Move) || !drops(created, [])) { return 43; }
if (!drops(find(p, 7, 4, 0 - 1), [3]) || !drops(find(p, 7, 6, 0 - 1), [4])) { return 50; }
`, "", ""},
		{"record-loop-phi", unitRecordDuplicate + "sa = recordType;\n" + unitLoop, `
if (!supply(find(p, 7, ssaunits.edge_point(), 17), 0, 0, 0, ssaunits.Move)) { return 46; }
if (!supply(find(p, 27, ssaunits.edge_point(), 17), 0, 2, 0, ssaunits.Move)) { return 47; }
`, "", ""},
		{"record-recursive-return", unitRecordDuplicate + `
records = [semrecords.Record { flat: false, declared: [], secret: false, views: false, nests_func: false, ty: recordType, fields: [semrecords.Field { name: "children", ty: typeinfo.TypeArray(typeinfo.TypeArray { elem: recordType, view: false }) }], checked: false, id: 0, needs: semrecords.unknown_needs() }];
params = [recordType]; types = [recordType]; modes = [passing.Borrow];
graph = ssa.SFunc { ...graph, nvals: 1, blocks: [ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.ParamIns, 0, [], 0)], term: ret(0) }] };
`, `if (!supply(find(p, 7, ssaunits.return_point(), 0 - 1), 0, 0, 0, ssaunits.Retain)) { return 48; }`, "", ""},
		{"record-empty-construction", unitRecordDuplicate + `
records = [semrecords.Record { flat: false, declared: [], secret: false, views: false, nests_func: false, ty: recordType, fields: [], checked: false, id: 0, needs: semrecords.unknown_needs() }];
params = []; types = [recordType]; modes = [];
graph = ssa.SFunc { ...graph, nparams: 0, nvals: 1, blocks: [ssa.SBlock { id: 7, preds: [], insts: [inst(ssa.RecordNewSem, 0, [], 0)], term: ret(0) }] };
`, `if (!supply(find(p, 7, ssaunits.return_point(), 0 - 1), 0, 0, 0, ssaunits.Move)) { return 49; }`, "", ""},
		{"record-leaked-replacement", semanticRecord + "modes = [passing.Borrow];", "", `let s = find(p, 7, 6, 0 - 1); p = replace(p, ssaunits.Step { ...s, drops: [] });`, "counted unit leaks at return"},
		{"record-missing-borrowed-supply", semanticRecord + "modes = [passing.Borrow];", "", `let s = find(p, 7, 3, 0 - 1); p = replace(p, ssaunits.Step { ...s, supplies: [] });`, "unit supply arity"},
		{"record-duplicate-stores", unitRecordDuplicate, `
let s = find(p, 7, 1, 0 - 1);
if (!supply(s, 0, 0, 0, ssaunits.Retain) || !supply(s, 1, 0, 1, ssaunits.Move)) { return 44; }
`, "", ""},
		{"record-duplicate-borrowed-stores", unitRecordDuplicate + "modes = [passing.Borrow];", `
let s = find(p, 7, 1, 0 - 1);
if (!supply(s, 0, 0, 0, ssaunits.Retain) || !supply(s, 1, 0, 1, ssaunits.Retain)) { return 45; }
`, "", ""},
		{"record-double-move", unitRecordDuplicate, "", `let s = find(p, 7, 1, 0 - 1); let a = s.supplies[0]; p = replace(p, ssaunits.Step { ...s, supplies: [ssaunits.Supply { ...a, mode: ssaunits.Move }, s.supplies[1]] });`, "move without counted unit"},
		{"record-borrowed-move", unitRecordDuplicate + "modes = [passing.Borrow];", "", `let s = find(p, 7, 1, 0 - 1); let a = s.supplies[0]; p = replace(p, ssaunits.Step { ...s, supplies: [ssaunits.Supply { ...a, mode: ssaunits.Move }, s.supplies[1]] });`, "move without counted unit"},
		{"record-field-handed", unitRecordHanded, `
let c = find(p, 7, 2, 0 - 1);
if (c.hand_roots.len() != 1 || c.hand_roots[0] != 0 || c.hand_fields[0] != 0) { return 57; }
`, "", ""},
		{"record-field-not-handed-beside-its-record", unitRecordHanded + `graph = change(graph, 2, call_inst(2, "h", [0, 1]));`, `
let c = find(p, 7, 2, 0 - 1);
if (c.hand_roots.len() != 2 || c.hand_roots[1] != 0 - 1) { return 58; }
`, "", ""},
		{"record-changed-schema", unitRecordDuplicate, "", `let r = f.records.list[0]; f = ssasem.Func { ...f, records: semrecords.records_of([semrecords.Record { ...r, fields: [r.fields[0]] }]) };`, "record construction arity"},
	}
}
