package e2ecompiler

import (
	"os/exec"
	"testing"
)

// A call_word copies a word of a call's result out of its register. The
// decode of a view must not come between the call and its call_words. The
// IR verifier refuses a call_word that does not follow its call.
func TestSelfHostCallWordFollowsItsCall(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("call_word_run driver runs natively; skipping under an exec runner")
	}
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/call_word_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/call_word_run.fern", "call_word_run")

	const want = "" +
		"view_first: call_direct g/0 ; store_local 0 ; call_word ; store_local 1 ; load_local 0 ; const_i32 2 ; and ; if ; load_local 0 ; const_i32 -2 ; raw_addr ; str_data ; store_local 2 ; load_local 0 ; const_i32 -2 ; raw_addr ; str_len ; store_local 3 ; else ; load_local 0 ; const_i32 8 ; raw_addr ; store_local 2 ; const_i32 0 ; store_local 3 ; load_local 0 ; const_i32 0 ; ne ; if ; load_local 0 ; arr_len ; store_local 3 ; end ; end ; load_local 0 ; drop ; load_local 3 ; load_local 1 ; add ; return\n" +
		"view_first: verified\n" +
		"view_captured: call_direct g/0 ; store_local 0 ; call_word ; store_local 2 ; call_word ; store_local 1 ; load_local 2 ; const_i32 2 ; and ; if ; load_local 2 ; const_i32 -2 ; raw_addr ; str_data ; store_local 3 ; load_local 2 ; const_i32 -2 ; raw_addr ; str_len ; store_local 4 ; else ; load_local 2 ; const_i32 8 ; raw_addr ; store_local 3 ; const_i32 0 ; store_local 4 ; load_local 2 ; const_i32 0 ; ne ; if ; load_local 2 ; arr_len ; store_local 4 ; end ; end ; load_local 2 ; drop ; load_local 4 ; load_local 1 ; add ; return\n" +
		"view_captured: verified\n" +
		"split: f: op 5 (call_word): the op before the stores of the result words is end, not a call\n" +
		"alone: f: op 2 (call_word): the op before the stores of the result words is const_i32, not a call\n"

	cmd := exec.Command(bin)
	out, _ := cmd.Output()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() || cmd.ProcessState.ExitCode() != 0 {
		t.Fatalf("call_word_run did not exit with 0")
	}
	if got := string(out); got != want {
		t.Errorf("call_word report mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}
