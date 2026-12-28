package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The file FILE has 2,147,483,640 bytes, one more than the largest file that
// a string or an array can hold. FOUR has more than 4 GiB, so the low 32
// bits of its size are a small number. Each exit code names a function that
// did not give the error.
const readLargeFileSource = `function is_too_large(e: IoError): boolean {
  return match (e) {
    Other(_, _, code) => code == 27,
    _ => false,
  };
}

function main(): i32 {
  for path in ["FILE", "FOUR"] {
    match (read_file(path)) {
      Ok(_) => { return 1; },
      Err(e) => { if (!is_too_large(e)) { return 2; } }
    }
    let read: Result[u8[], IoError] = read_file_bytes(path);
    match (read) {
      Ok(_) => { return 3; },
      Err(e) => { if (!is_too_large(e)) { return 4; } }
    }
    match (unsafe { map_file_unchecked(path) }) {
      Ok(_) => { return 5; },
      Err(e) => { if (!is_too_large(e)) { return 6; } }
    }
  }
  return 0;
}
`

func readLargeFileProgram(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src := readLargeFileSource
	for name, size := range map[string]int64{"FILE": 2147483640, "FOUR": 4400000000} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
		src = strings.ReplaceAll(src, `"`+name+`"`, `"`+path+`"`)
	}
	return src
}

func checkReadLargeFile(t *testing.T, run *exec.Cmd) {
	t.Helper()
	if err := run.Start(); err != nil {
		t.Fatal(err)
	}
	stop := time.AfterFunc(time.Minute, func() { _ = run.Process.Kill() })
	defer stop.Stop()
	_ = run.Wait()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in readLargeFileSource, and -1 is no end after a minute)", code)
	}
}

func TestSelfHostReadLargeFile(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, gcc, runner, driverBin, []byte(readLargeFileProgram(t)))
	progBin := buildBin(t, gcc, dir, "large_file_prog", string(asm))
	command := append(append([]string{}, runner...), progBin)
	checkReadLargeFile(t, exec.Command(command[0], command[1:]...))
}

func TestSelfHostReadLargeFileArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(readLargeFileProgram(t)), "-target", "arm64-linux")
	progBin := buildBinArm64(t, arm64gcc, dir, "large_file_prog", string(asm))
	checkReadLargeFile(t, runArm64Bin(qemu, progBin))
}
