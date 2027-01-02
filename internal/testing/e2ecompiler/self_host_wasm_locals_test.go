package e2ecompiler

import (
	"os/exec"
	"testing"
)

func TestSelfHostWasmLocals(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("wasm_locals_run driver runs natively; skipping under an exec runner")
	}
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_locals_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_locals_run.fern", "wasm_locals_run")

	const want = "" +
		"straight_line: const_i32 1 ; tee_local 1 ; load_local 1 ; add ; store_local 0 ; const_i32 2 ; tee_local 1 ; load_local 1 ; add ; store_local 0 ; const_i32 3 ; tee_local 1 ; load_local 1 ; add ; load_local 0 ; add ; return | n_locals=2 i64=[] f64=[] f32=[]\n" +
		"read_before_store: const_i32 1 ; tee_local 1 ; load_local 1 ; add ; drop ; load_local 0 ; const_i32 5 ; add ; tee_local 0 ; load_local 0 ; add ; return | n_locals=2 i64=[] f64=[] f32=[]\n" +
		"store_in_if_read_after: const_i32 1 ; tee_local 1 ; load_local 1 ; add ; if ; const_i32 7 ; store_local 0 ; end ; load_local 0 ; return | n_locals=2 i64=[] f64=[] f32=[]\n" +
		"live_around_back_edge: const_i32 4 ; store_local 0 ; block ; loop ; load_local 0 ; const_i32 1 ; add ; tee_local 1 ; load_local 1 ; add ; drop ; const_i32 0 ; brif 0 ; end ; end ; const_i32 9 ; tee_local 0 ; load_local 0 ; add ; return | n_locals=2 i64=[] f64=[] f32=[]\n" +
		"stored_each_iteration: block ; loop ; const_i32 1 ; tee_local 0 ; load_local 0 ; add ; drop ; const_i32 2 ; tee_local 0 ; load_local 0 ; add ; brif 0 ; end ; end ; const_i32 0 ; return | n_locals=1 i64=[] f64=[] f32=[]\n" +
		"types_apart: const_i32 1 ; tee_local 0 ; load_local 0 ; add ; drop ; const_i32 2 ; tee_local 1 ; load_local 1 ; add ; drop ; const_i32 3 ; tee_local 2 ; load_local 2 ; add ; drop ; const_i32 4 ; tee_local 0 ; load_local 0 ; add ; return | n_locals=3 i64=[1] f64=[2] f32=[]\n" +
		"single_apart: const_i32 1 ; tee_local 0 ; load_local 0 ; add ; drop ; const_i32 2 ; tee_local 1 ; load_local 1 ; add ; drop ; const_i32 3 ; tee_local 2 ; load_local 2 ; add ; drop ; const_i32 4 ; tee_local 1 ; load_local 1 ; add ; return | n_locals=3 i64=[] f64=[2] f32=[1]\n" +
		"dyn_dispatch_run: const_i32 1 ; tee_local 3 ; load_local 3 ; add ; store_local 0 ; const_i32 5 ; store_local 1 ; const_i32 6 ; store_local 2 ; dyn_dispatch from 1 ; tee_local 3 ; load_local 3 ; add ; return | n_locals=4 i64=[] f64=[] f32=[]\n" +
		"one_read_stays_on_the_stack: const_i32 1 ; const_i32 2 ; add ; return | n_locals=0 i64=[] f64=[] f32=[]\n" +
		"copy_of_a_dead_source: const_i32 4 ; tee_local 0 ; load_local 0 ; add ; drop ; load_local 0 ; load_local 0 ; add ; return | n_locals=1 i64=[] f64=[] f32=[]\n" +
		"copy_of_a_live_source: const_i32 4 ; tee_local 0 ; load_local 0 ; add ; drop ; load_local 0 ; tee_local 1 ; load_local 1 ; add ; load_local 0 ; add ; return | n_locals=2 i64=[] f64=[] f32=[]\n" + "\n"

	cmd := exec.Command(bin)
	out, _ := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 0 {
		t.Fatalf("wasm_locals_run did not exit 0")
	}
	if got := string(out); got != want {
		t.Errorf("coalescing report mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}
