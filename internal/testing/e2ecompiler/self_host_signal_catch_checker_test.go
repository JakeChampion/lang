package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

var signalCatchCheckerCases = []struct {
	name string
	src  string
	ok   bool
}{
	{"catch answers a result", `import "std/signal";
function main(): i32 { let r: Result[(), IoError] = signal.catch(signal.sigusr1()); return 0; }`, true},
	{"catch is not a boolean", `import "std/signal";
function main(): i32 { if (signal.catch(signal.sigusr1())) { return 1; } return 0; }`, false},
	{"catch takes a signal", `import "std/signal";
function main(): i32 { let _ = signal.catch("USR1"); return 0; }`, false},
	{"taken answers a boolean", `import "std/signal";
function main(): i32 { if (signal.taken(signal.sigusr1())) { return 1; } return 0; }`, true},
	{"taken is not an i32", `import "std/signal";
function main(): i32 { let n: i32 = signal.taken(signal.sigusr1()); return n; }`, false},
	{"taken takes a signal", `import "std/signal";
function main(): i32 { if (signal.taken(true)) { return 1; } return 0; }`, false},
	{"interrupting catch answers a result", `import "std/signal";
function main(): i32 { let r: Result[(), IoError] = signal.catch_interrupting(signal.SIGINT); return 0; }`, true},
	{"interrupting catch is not a boolean", `import "std/signal";
function main(): i32 { if (signal.catch_interrupting(signal.SIGINT)) { return 1; } return 0; }`, false},
	{"interrupting catch takes a signal", `import "std/signal";
function main(): i32 { let _ = signal.catch_interrupting("INT"); return 0; }`, false},
	{"raise answers a result", `import "std/signal";
function main(): i32 { let r: Result[(), IoError] = signal.raise(signal.SIGTERM); return 0; }`, true},
	{"raise is not a boolean", `import "std/signal";
function main(): i32 { if (signal.raise(signal.SIGTERM)) { return 1; } return 0; }`, false},
	{"a status is not an i32", `import "std/signal";
function main(): i32 { let r: i32 = signal.ignore(signal.SIGPIPE); return r; }`, false},
	{"raise does not take a number", `import "std/signal";
function main(): i32 { let _ = signal.raise(15); return 0; }`, false},
	{"raise takes a signal", `import "std/signal";
function main(): i32 { let _ = signal.raise("TERM"); return 0; }`, false},
}

func TestSelfHostCheckerSignalCatch(t *testing.T) {
	primary := e2eharness.SelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	for _, tc := range signalCatchCheckerCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(path, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			nativeOut, _ := exec.Command(oracle, "-check", path).CombinedOutput()
			shOut, _ := exec.Command(primary, "-check", path, stdlib).CombinedOutput()
			got, want := checkErrorLines(string(shOut)), checkErrorLines(string(nativeOut))
			if !equalStrings(got, want) {
				t.Errorf("the two checkers disagree.\nnative:    %s\nself-host: %s\nsrc: %s", joinOrNone(want), joinOrNone(got), tc.src)
			}
			if tc.ok != (len(got) == 0) {
				t.Errorf("self-host accepted = %v, want %v: %s\nsrc: %s", len(got) == 0, tc.ok, joinOrNone(got), tc.src)
			}
		})
	}
}

// checkErrorLines gives each `error[CODE]: message` of a -check run as
// "CODE: message", sorted.
func checkErrorLines(out string) []string {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		_, rest, ok := strings.Cut(line, "error[")
		if !ok {
			continue
		}
		code, msg, ok := strings.Cut(rest, "]: ")
		if ok {
			lines = append(lines, code+": "+msg)
		}
	}
	sort.Strings(lines)
	return lines
}
