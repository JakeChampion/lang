package e2e

import "testing"

func TestWasmReactorTimerBlock(t *testing.T) {
	src := `import "std/poll";
function main(): i32 {
    let p = poll.timer(1);
    let r: i32 = poll.wait([p.token], -1);
    if (r != 0) { return 1; }
    return 42;
}`
	if got := runWasmResult(t, src); got != 42 {
		t.Errorf("wasm reactor timer: got %d, want 42", got)
	}
}

func TestWasmReactorTimerWithStdout(t *testing.T) {
	src := `import "std/poll";
function main(): i32 {
    let p = poll.timer(1);
    poll.wait([p.token], -1);
    print("tick\n");
    return 0;
}`
	if got := stripMainResult(runResultStdout(t, src, runOpts{})); got != "tick" {
		t.Errorf("wasm reactor timer + stdout: got %q, want %q", got, "tick")
	}
}

func TestWasmReactorPollFirstReady(t *testing.T) {
	idx1 := `import "std/poll";
function main(): i32 {
    let a = poll.timer(200);
    let b = poll.timer(10);
    let ps: i32[] = [a.token, b.token];
    return poll.wait(ps, -1);
}`
	if got := runWasmResult(t, idx1); got != 1 {
		t.Errorf("poll.wait first-ready (short at idx 1): got %d, want 1", got)
	}
	idx0 := `import "std/poll";
function main(): i32 {
    let a = poll.timer(10);
    let b = poll.timer(200);
    let ps: i32[] = [a.token, b.token];
    return poll.wait(ps, -1);
}`
	if got := runWasmResult(t, idx0); got != 0 {
		t.Errorf("poll.wait first-ready (short at idx 0): got %d, want 0", got)
	}
}

func TestWasmReactorTimerBlockDrop(t *testing.T) {
	src := `import "std/poll";
function main(): i32 {
    let p = poll.timer(1);
    poll.wait([p.token], -1);
    p.close();
    return 42;
}`
	if got := runWasmResult(t, src); got != 42 {
		t.Errorf("wasm timer block drop: got %d, want 42", got)
	}
}
