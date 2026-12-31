package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfHostArrayReserveAdmission(t *testing.T) {
	const src = `import "./ast";
import "./ir";
import "./ssa";
import "./ssasem";
import "./sourcepos";
import "./semrecords";
import "./typeinfo";
function main(): i32 {
  let word: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 32, unsigned: false, is_char: false, polymorphic: false });
  let row: i32 = 0;
  while (row < 11) {
    let elem = word;
    if (row == 1) { elem = typeinfo.TypeFloat(typeinfo.TypeFloat { width: 64, polymorphic: false }); }
    if (row == 7) { elem = typeinfo.TypeFloat(typeinfo.TypeFloat { width: 32, polymorphic: false }); }
    if (row == 8) { elem = typeinfo.TypeI32(typeinfo.TypeI32 { width: 8, unsigned: true, is_char: false, polymorphic: false }); }
    if (row == 9) { elem = typeinfo.TypeBool(typeinfo.TypeBool { tag: 0 }); }
    if (row == 10) { elem = typeinfo.TypeI32(typeinfo.TypeI32 { width: 32, unsigned: false, is_char: true, polymorphic: false }); }
    if (row == 5) { elem = typeinfo.TypeString(typeinfo.TypeString { tag: 0 }); }
    let result: typeinfo.Type = typeinfo.TypeArray(typeinfo.TypeArray { elem: elem, view: row == 4 });
    if (row == 6) { result = word; }
    let capacity = word;
    let kind = ssa.ConstIntIns;
    if (row == 2) { capacity = typeinfo.TypeBool(typeinfo.TypeBool { tag: 0 }); kind = ssa.ConstBoolIns; }
    let args = [0];
    if (row == 3) { args = []; }
    let ops = [ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: kind, result: 0, args: [], imm: 0, str: "", counted: false },
      ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ArrayReserveSem, result: 1, args: args, imm: 0, str: "", counted: false }];
    let block = ssa.SBlock { id: 0, preds: [], insts: ops,
      term: ssa.STerm { kind_tag: ssa.RetTerm, cond: 0, target: 0, t: 0, f: 0, value: 1, targets: [] } };
    let graph = ssa.SFunc { name: "reserve", nparams: 0, nvals: 2, entry: 0, takes_env: false, blocks: [block] };
    let f = ssasem.Func { env_drops: ssasem.no_env_drops(), shape_slot: false, schema_checked: false, source_positions: sourcepos.no_source(),  graph: graph, values: [capacity, result], params: [], result: result,
      records: semrecords.no_records(), enums: semrecords.no_enums(), calls: ssasem.no_calls(), envs: [], anchors: [], dyns: [],
      shadows: [], finalizers: [], map_module: false, dbg_vals: [], dbg_names: [], dbg_pieces: [] };
    let checked = ssasem.analyze(f);
    if (checked.ok != (row < 2 || row >= 7 || row == 5)) { print(checked.why); return row + 1; }
    row = row + 1;
  }
  return 0;
}`
	for _, operation := range []string{"ArrayReserveSem", "ArrayZeroSem"} {
		t.Run(operation, func(t *testing.T) {
			gcc, runner := x86_64Tooling(t)
			dir := t.TempDir()
			copySelfHostDriver(t, dir, "ssasem.fern")
			// Both admit counted elements: a reservation makes an empty array, and a
			// fill kernel writes each element of a zeroed array.
			program := strings.ReplaceAll(src, "ssa.ArrayReserveSem", "ssa."+operation)
			if err := os.WriteFile(filepath.Join(dir, "reserve-admission.fern"), []byte(program), 0o644); err != nil {
				t.Fatal(err)
			}
			bin := buildSelfHostBin(t, gcc, dir, "reserve-admission.fern", "reserve-admission")
			if out, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
				t.Fatalf("allocation admission: %v\n%s", err, out)
			}
		})
	}
}
