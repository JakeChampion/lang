package e2e

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const terminalApp = "examples/android/terminal"

// vt_test.fern checks the parser of escape sequences: each state, the
// parameters, the strings, UTF-8 that is not correct, and chunks that end at
// each byte.
func TestAndroidTerminalParser(t *testing.T) {
	runAppSuite(t, terminalApp, "vt_test.fern")
}

// grid_test.fern checks the screen: the text, the cursor, the erase and
// scroll sequences, the colours and the modes. It checks also the alternate
// screen, the replies, a new size, the damage, and input that is not correct.
func TestAndroidTerminalGrid(t *testing.T) {
	runAppSuite(t, terminalApp, "grid_test.fern")
}

// width_test.fern checks the number of cells of a character against known
// characters and against the properties of std/unicode.
func TestAndroidTerminalWidth(t *testing.T) {
	runAppSuite(t, terminalApp, "width_test.fern")
}

// scrollback_test.fern checks the lines that left the top of the screen:
// their order, the line limit, and the memory that they use.
func TestAndroidTerminalScrollback(t *testing.T) {
	runAppSuite(t, terminalApp, "scrollback_test.fern")
}

// input_test.fern checks the bytes that the terminal sends to the program for
// keys, typed characters, mouse events and a paste, in each mode that changes
// them.
func TestAndroidTerminalInput(t *testing.T) {
	runAppSuite(t, terminalApp, "input_test.fern")
}

// session_test.fern runs programs of the host on a pseudo-terminal and reads
// the screen: the output, the keys, the replies of the terminal, a new size,
// the interrupt key and the hangup.
func TestAndroidTerminalSession(t *testing.T) {
	runAppSuite(t, terminalApp, "session_test.fern")
}

// The view gives the lists that a painter draws: the colours, the runs of
// a row, the rows that changed, and the lines of the scrollback.
func TestAndroidTerminalView(t *testing.T) {
	runAppSuite(t, terminalApp, "view_test.fern")
}

// The painter draws a view on a frame in memory: the cells, the lines, the
// shapes of the cursor, and only the rows that changed.
func TestAndroidTerminalPaint(t *testing.T) {
	runAppSuite(t, terminalApp, "paint_test.fern")
}

// keys_test.fern checks the bytes for the keys of Android and for a change
// of the text of the soft keyboard.
func TestAndroidTerminalKeys(t *testing.T) {
	runAppSuite(t, terminalApp, "keys_test.fern")
}

// control_test.fern gives the app the events of a window, of a shell of the
// host and of a person, with a device that has a frame in memory.
func TestAndroidTerminalControl(t *testing.T) {
	runAppSuite(t, terminalApp, "control_test.fern")
}

// The throughput program runs each type of output through the terminal and
// prints one row for each.
func TestAndroidTerminalThroughputRuns(t *testing.T) {
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	bin := filepath.Join(t.TempDir(), "throughput")
	build := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", bin,
		e2eharness.RepoPath(terminalApp, "throughput.fern"), e2eharness.SelfHostStdlibRoot(t))
	build.Env = e2eharness.ChildEnv()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build throughput.fern: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "1").CombinedOutput()
	if err != nil {
		t.Fatalf("throughput: %v\n%s", err, out)
	}
	for _, name := range []string{"plain", "coloured", "unicode", "screen", "mixed"} {
		if !strings.Contains(string(out), name+": 1 MB in ") {
			t.Errorf("no row for %s in\n%s", name, out)
		}
	}
}
