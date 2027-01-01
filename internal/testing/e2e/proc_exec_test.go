package e2e

import "testing"

const procExecSpawnSrc = `
import "std/process";
function main(): i32 {
    let Ok(forked) = process.fork() else { return 70; };
    let process.InParent(pid) = forked else {
        let _ = process.exec("/bin/sh", ["-c", "exit 23"]);
        return 71;
    };
    return match (process.wait_for(pid)) { Ok(end) => end.code(), Err(_) => 80 };
}`

const procExecFailAndArgvSrc = `
import "std/process";
function main(): i32 {
    let NotFound(_) = process.exec("/nonexistent/binary", ["x"]) else { return 70; };
    let Ok(forked) = process.fork() else { return 71; };
    let process.InParent(pid) = forked else {
        let _ = process.exec("/bin/sh", ["-c", "test \"$0\" = zeroname && test \"$1\" = one && exit 17", "zeroname", "one"]);
        return 72;
    };
    return match (process.wait_for(pid)) { Ok(end) => end.code(), Err(_) => 80 };
}`

const procExecEmptyArgsSrc = `
import "std/process";
function main(): i32 {
    let NotFound(_) = process.exec("/nonexistent/binary", []) else { return 70; };
    let Ok(forked) = process.fork() else { return 71; };
    let process.InParent(pid) = forked else {
        let _ = process.exec("/bin/true", []);
        return 72;
    };
    return match (process.wait_for(pid)) { Ok(end) => end.code(), Err(_) => 80 };
}`

func runProcExecChecks(t *testing.T, run func(*testing.T, string) int) {
	t.Helper()
	for _, c := range []struct {
		name string
		src  string
		want int
	}{
		{"spawn", procExecSpawnSrc, 23},
		{"failure-path-and-argv-order", procExecFailAndArgvSrc, 17},
		{"empty-args", procExecEmptyArgsSrc, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			switch got := run(t, c.src); got {
			case c.want:
			case 70:
				t.Fatalf("exit 70: process.exec did not report the failure (or fork failed)")
			case 71, 72:
				t.Fatalf("exit %d: process.exec returned instead of replacing the process — exec failed", got)
			default:
				t.Fatalf("exit %d, want %d", got, c.want)
			}
		})
	}
}

func TestX86_64ProcExec(t *testing.T) {
	runProcExecChecks(t, func(t *testing.T, src string) int {
		_, exit := compileAndRunX86_64(t, src)
		return exit
	})
}

func TestArm64ProcExec(t *testing.T) {
	runProcExecChecks(t, func(t *testing.T, src string) int {
		_, exit := compileAndRunArm64(t, src)
		return exit
	})
}

func TestInterpProcExecENOSYS(t *testing.T) {
	src := `
import "std/process";
import "std/errno";
function main(): i32 {
    let why = process.exec("/bin/true", []);
    if (errno.of(why) == 38) { return 9; }
    return 8;
}`
	if got := runInterpExit(t, src); got != 9 {
		t.Errorf("interp process.exec = exit %d, want 9 (-38/ENOSYS)", got)
	}
}
