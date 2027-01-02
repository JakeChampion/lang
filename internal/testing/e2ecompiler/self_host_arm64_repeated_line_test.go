package e2ecompiler

import (
	"strings"
	"testing"
)

// The arm64 assembler checks the operands of one line text one time. A line
// with a fault is refused at each place it stands, and a sound line between
// them is assembled at each place.
func TestSelfHostArm64AssemblerRefusesEachRepeatedFault(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_refusals_run.fern")
	driver := buildSelfHostBin(t, gcc, dir, "drivers/asm_refusals_run.fern", "asm_refusals_run")
	src := ".text\nf:\n    add x0, x1\n    mov x0, x1\n    add x0, x1\n    mov x0, x1\n    ret\n"
	out, err := runX86_64Bin(runner, driver, "arm64", mustWrite(t, dir, "repeated.s", src)).Output()
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if want := strings.Repeat("add: no form takes the operands x0, x1\n", 2); string(out) != want {
		t.Errorf("refusals %q, want %q", out, want)
	}
}
