package e2ecompiler

import (
	"testing"
)

func TestSelfHostEnumStructPayloadDropIRArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")

	prog := `struct Inner { items: i32[] }
enum Box { Full(Inner), Empty }
@noinline function runtime(n: i32): i32 { return n; }
@noinline function made(n: i32): Box {
    if (n == 0) { return Empty; }
    return Full(Inner { items: [n,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16] });
}
function f(): i32 {
    return match (made(runtime(1))) {
        Full(inner) => inner.items[0] + inner.items[runtime(15)],
        Empty => 0,
    };
}
function main(): i32 { return f() - 17; }`
	if code := arm64CensusRun(t, x86runner, driverBin, arm64gcc, qemu, "enum_struct_payload_arm64", prog); code != 0 {
		t.Errorf("enum struct payload exited %d, want 0 (f()=17) — reclaim corrupted the live buffer?", code)
	}
}
