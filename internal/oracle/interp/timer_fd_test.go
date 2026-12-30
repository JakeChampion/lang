package interp

import (
	"runtime"
	"testing"
)

func TestTimerFdBecomesReady(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("timerfd is Linux's; elsewhere timer_fd answers -1")
	}
	src := `import "std/poll";
function main(): i32 {
    let t: i32 = poll.timer(5).token;
    if (t < 0) { return 1; }
    if (poll.wait([t], 2000) != 0) { return 2; }
    let first: i32 = 0;
    let second: i32 = 0;
    unsafe {
        first = __fd_close(t);
        second = __fd_close(t);
    }
    if (first != 0) { return 3; }
    if (second != 0 - 1) { return 4; }
    return 0;
}`
	if val, _ := runCapture(t, src); val != "0" {
		t.Errorf("timer_fd program = %s, want 0 (1 = no timer, 2 = poll did not see it fire, 3 = close failed, 4 = a closed handle closed again)", val)
	}
}
