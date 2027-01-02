package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSelfHostArm64LitPoolGas(t *testing.T) {
	if _, err := exec.LookPath("wasmtime"); err != nil {
		t.Skip("wasmtime not on PATH; skipping self-host arm64 litpool gas e2e")
	}
	gcc, runner := x86_64Tooling(t)

	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_run.fern", "wasm_run")

	source := arm64NativeSrc(t) + "\n" + arm64LitPoolGasSelfTestMain

	wat := runCapture(t, gcc, runner, driverBin, []byte(source))
	if len(wat) == 0 {
		t.Fatal("wasm emitter produced 0 bytes for the arm64 litpool gas self-test")
	}
	watPath := filepath.Join(dir, "arm64_litpool_gas_selftest.wat")
	if err := os.WriteFile(watPath, wat, 0o644); err != nil {
		t.Fatalf("write wat: %v", err)
	}
	cmd := exec.Command("wasmtime", "run", watPath)
	_ = cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != 0 {
		t.Errorf("arm64 litpool gas self-test failed at check %d\n--- WAT ---\n%s", code, wat)
	}
}

const arm64LitPoolGasSelfTestMain = `
function main(): i32 {
    // ldr x0, =42 + .ltorg: the ldr becomes an LDR-literal pointing 8 bytes
    // ahead (imm19=2 -> 0x58000040 -> 40 00 00 58); the pool is 8-aligned
    // (one 4-byte pad) then the value 42 as a little-endian quad.
    let a: Arm64Asm = arm64_gas_assemble("ldr x0, =42\n.ltorg\n");
    if (a.text.len() != 16) { return 1; }
    if (a.text[0] != 64 || a.text[1] != 0 || a.text[2] != 0 || a.text[3] != 88) { return 2; }
    if (a.text[4] != 0 || a.text[5] != 0 || a.text[6] != 0 || a.text[7] != 0) { return 3; }
    if (a.text[8] != 42 || a.text[9] != 0 || a.text[10] != 0 || a.text[11] != 0) { return 4; }
    if (a.text[12] != 0 || a.text[13] != 0 || a.text[14] != 0 || a.text[15] != 0) { return 5; }
    // A pending literal flushes even without an explicit .ltorg (end of
    // program): ldr x9, =256 -> the value 256 little-endian at offset 8.
    let b: Arm64Asm = arm64_gas_assemble("ldr x9, =256\n");
    if (b.text.len() != 16) { return 6; }
    if (b.text[0] != 73 || b.text[3] != 88) { return 7; } // x9, LDR-literal (0x58000049)
    if (b.text[8] != 0 || b.text[9] != 1 || b.text[10] != 0 || b.text[11] != 0) { return 8; } // 256 = 0x0100
    // str x0, [x29, #-8] -> stur (unscaled signed imm9) -> 0xF81F83A0 -> A0 83 1F F8
    let c: Arm64Asm = arm64_gas_assemble("str x0, [x29, #-8]");
    if (c.text[0] != 160 || c.text[1] != 131 || c.text[2] != 31 || c.text[3] != 248) { return 9; }
    // ldr x0, [x29, #-8] -> ldur -> 0xF85F83A0 -> A0 83 5F F8
    let d: Arm64Asm = arm64_gas_assemble("ldr x0, [x29, #-8]");
    if (d.text[0] != 160 || d.text[1] != 131 || d.text[2] != 95 || d.text[3] != 248) { return 10; }
    // positive 8-aligned offset still uses the scaled unsigned form:
    // str x0, [x29, #8] -> 0xF90007A0 -> A0 07 00 F9
    let e: Arm64Asm = arm64_gas_assemble("str x0, [x29, #8]");
    if (e.text[0] != 160 || e.text[1] != 7 || e.text[2] != 0 || e.text[3] != 249) { return 11; }
    // register-offset (array indexing) ldr x0, [x0, x1, lsl #3] -> 0xF8617800
    let f: Arm64Asm = arm64_gas_assemble("ldr x0, [x0, x1, lsl #3]");
    if (f.text[0] != 0 || f.text[1] != 120 || f.text[2] != 97 || f.text[3] != 248) { return 12; }
    // register-offset str x0, [x2, x3, lsl #3] -> 0xF8237840
    let g: Arm64Asm = arm64_gas_assemble("str x0, [x2, x3, lsl #3]");
    if (g.text[0] != 64 || g.text[1] != 120 || g.text[2] != 35 || g.text[3] != 248) { return 13; }
    // register-offset, no shift: ldr x0, [x1, x2] -> 0xF8626820
    let h: Arm64Asm = arm64_gas_assemble("ldr x0, [x1, x2]");
    if (h.text[0] != 32 || h.text[1] != 104 || h.text[2] != 98 || h.text[3] != 248) { return 14; }
    // post-index byte copy: ldrb w4, [x1], #1 -> 0x38401424
    let i: Arm64Asm = arm64_gas_assemble("ldrb w4, [x1], #1");
    if (i.text[0] != 36 || i.text[1] != 20 || i.text[2] != 64 || i.text[3] != 56) { return 15; }
    // strb w4, [x2], #1 -> 0x38001444
    let j: Arm64Asm = arm64_gas_assemble("strb w4, [x2], #1");
    if (j.text[0] != 68 || j.text[1] != 20 || j.text[2] != 0 || j.text[3] != 56) { return 16; }
    // SIMD&FP load: ldr d0, [x0] -> 0xFD400000
    let k: Arm64Asm = arm64_gas_assemble("ldr d0, [x0]");
    if (k.text[0] != 0 || k.text[1] != 0 || k.text[2] != 64 || k.text[3] != 253) { return 17; }
    // ldr d0, [x0, #8] -> 0xFD400400
    let l: Arm64Asm = arm64_gas_assemble("ldr d0, [x0, #8]");
    if (l.text[0] != 0 || l.text[1] != 4 || l.text[2] != 64 || l.text[3] != 253) { return 18; }
    // str d1, [x2, #16] -> 0xFD000841
    let m: Arm64Asm = arm64_gas_assemble("str d1, [x2, #16]");
    if (m.text[0] != 65 || m.text[1] != 8 || m.text[2] != 0 || m.text[3] != 253) { return 19; }
    // The literal-load opcode selects both the width and the register file.
    let ws = arm64_gas_assemble("ldr w3, =+0x12345678\nldr s4, =-1\nldr d5, =0xffffffffffffffff");
    if (ws.text[3] != 0x18 || ws.text[7] != 0x1c || ws.text[11] != 0x5c) { return 20; }
    if (ws.text[16] != 0x78 || ws.text[19] != 0x12 || ws.text[24] != 255 || ws.text[31] != 255) { return 21; }
    // The last two loads have one value, so they share its quad.
    if (ws.text.len() != 32 || ws.text[4] != 164 || ws.text[8] != 133) { return 23; }
    for line in ["ldr =2", "ldr x0, =", "ldr x0, =12x3", "ldr x0, =0x", "ldr sp, =9", "ldr q1, =1", "ldr x4294967296, =2", "ldr s4294967327, =3", "ldr x0, =1, x2", "ldr x0, =18446744073709551616"] {
      let bad = arm64_gas_program(line);
      if (bad.unknown.len() == 0 || bad.asm.text.len() != 0) { return 22; }
    }
    return 0;
}
`
