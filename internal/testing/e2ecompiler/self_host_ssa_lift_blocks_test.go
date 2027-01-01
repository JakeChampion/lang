package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

const ssaLiftBlockIDProg = `// Assert the lift never returns two blocks with one id.
import "./ir";
import "./ssa";
import "./ssa_lift";

function distinct_block_ids(name: string, ops: ir.Op[]): i32 {
    let r = match (ssa_lift.lift_from_ir_prod(name, 0, 0, ops, false)) { Ok(l) => l, Err(_) => { return 2; } };
    if (ssa.repeated_block_id(r.func) >= 0) { return 3; }
    return 0;
}

function main(): i32 {
    // loop { 0; return } end   0; return
    let returning_loop: ir.Op[] = [
        ir.op_loop(0),
        ir.op_const_i32(0),
        ir.op_return(),
        ir.op_end(),
        ir.op_const_i32(0),
        ir.op_return()
    ];
    let rc: i32 = distinct_block_ids("returning_loop", returning_loop);
    if (rc != 0) { return rc; }

    // The same loop followed by an ` + "`if`" + `, the other unconditional append.
    let loop_then_if: ir.Op[] = [
        ir.op_loop(0),
        ir.op_const_i32(0),
        ir.op_return(),
        ir.op_end(),
        ir.op_const_i32(1),
        ir.op_if(0),
        ir.op_const_i32(2),
        ir.op_return(),
        ir.op_end(),
        ir.op_const_i32(0),
        ir.op_return()
    ];
    rc = distinct_block_ids("loop_then_if", loop_then_if);
    if (rc != 0) { return rc + 10; }
    return 0;
}
`

func TestSelfHostSSALiftGivesEachBlockOneID(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := copySelfHostTree(t)
	if err := os.WriteFile(filepath.Join(dir, "ssa_lift_blocks.fern"), []byte(ssaLiftBlockIDProg), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "ssa_lift_blocks.fern", "ssa-lift-blocks")
	cmd := runX86_64Bin(runner, bin)
	output, err := cmd.CombinedOutput()
	if err == nil {
		return
	}
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("driver did not exit normally: %v\n%s", err, output)
	}
	switch code := cmd.ProcessState.ExitCode(); code {
	case 2, 12:
		t.Fatalf("the lift declined the op stream, so it proved nothing (exit %d)", code)
	case 3, 13:
		t.Fatalf("the lift returned two blocks with one id (exit %d) — one .Lssa_ label would be written twice", code)
	default:
		t.Fatalf("driver exit %d: %s", code, output)
	}
}

const ssaLiftNoKindProg = `import "./ir";
import "./ssa_lift";

function main(): i32 {
    let ops: ir.Op[] = [ir.Op { ...ir.op_const_i32(0), kind_tag: ir.NoKind }, ir.op_return()];
    match (ssa_lift.lift_from_ir_prod("no_kind", 0, 0, ops, false)) {
      Ok(_) => { return 2; },
      Err(message) => { if (message != "invalid") { return 3; } }
    }
    return 0;
}
`

func TestSelfHostSSALiftNamesAnOpWithNoKind(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := copySelfHostTree(t)
	if err := os.WriteFile(filepath.Join(dir, "ssa_lift_no_kind.fern"), []byte(ssaLiftNoKindProg), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "ssa_lift_no_kind.fern", "ssa-lift-no-kind")
	cmd := runX86_64Bin(runner, bin)
	output, err := cmd.CombinedOutput()
	if err == nil {
		return
	}
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("driver did not exit normally: %v\n%s", err, output)
	}
	switch code := cmd.ProcessState.ExitCode(); code {
	case 2:
		t.Fatal("the lift accepted an op with no kind")
	case 3:
		t.Fatal("the lift refused an op with no kind and did not name it")
	default:
		t.Fatalf("driver exit %d: %s", code, output)
	}
}

const ssaLiftArmOperandProg = `import "./ir";
import "./ssa_lift";
import "./ssacheck";

// if 1 { 5; 0; return } end; return. The arm leaves the 5 on the stack.
function main(): i32 {
    let ops: ir.Op[] = [
        ir.op_const_i32(7),
        ir.op_const_i32(1),
        ir.op_if(0),
        ir.op_const_i32(5),
        ir.op_const_i32(0),
        ir.op_return(),
        ir.op_end(),
        ir.op_return()
    ];
    match (ssa_lift.lift_from_ir_prod("arm_operand", 0, 0, ops, false)) {
      Ok(l) => { if (ssacheck.fault(l.func) != "") { return 3; } },
      Err(_) => { return 2; }
    }
    return 0;
}
`

func TestSelfHostSSALiftDropsTheOperandsOfAnArmThatReturns(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := copySelfHostTree(t)
	if err := os.WriteFile(filepath.Join(dir, "ssa_lift_arm_operand.fern"), []byte(ssaLiftArmOperandProg), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "ssa_lift_arm_operand.fern", "ssa-lift-arm-operand")
	cmd := runX86_64Bin(runner, bin)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("driver: %v (2: the lift refused the ops, 3: a read of a value of the arm)\n%s", err, output)
	}
}
