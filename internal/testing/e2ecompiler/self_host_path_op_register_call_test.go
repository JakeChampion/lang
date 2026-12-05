package e2ecompiler

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
)

func pathOpRegisterCallSource(dir string) string {
	p := func(name string) string { return filepath.Join(dir, name) }
	return fmt.Sprintf(`function main(): i32 {
    match (create_dir(%[1]q, 493)) { Ok(_) => {}, Err(_) => { return 1; } }
    match (write_file(%[2]q, "a")) { Ok(_) => {}, Err(_) => { return 2; } }
    match (access(%[2]q, 4)) { Ok(_) => {}, Err(_) => { return 3; } }
    match (access(%[3]q, 0)) { Ok(_) => { return 4; }, Err(_) => {} }
    match (create_link(%[2]q, %[3]q)) { Ok(_) => {}, Err(_) => { return 5; } }
    match (create_symlink(%[2]q, %[4]q)) { Ok(_) => {}, Err(_) => { return 6; } }
    let Ok(target) = read_link(%[4]q) else { return 22; };
    if (target != %[2]q) { return 23; }
    let Ok(raw) = read_link_bytes(%[4]q) else { return 24; };
    if (raw.len() != target.len()) { return 25; }
    for i in 0..raw.len() { if (raw[i] != target[i]) { return 26; } }
    match (read_file(%[4]q)) { Ok(text) => { if (text != "a") { return 7; } }, Err(_) => { return 8; } }
    match (rename(%[3]q, %[5]q)) { Ok(_) => {}, Err(_) => { return 9; } }
    match (rename_noreplace(%[5]q, %[2]q)) { Ok(_) => { return 10; }, Err(_) => {} }
    match (write_file(%[3]q, "b")) { Ok(_) => {}, Err(_) => { return 11; } }
    match (rename_exchange(%[3]q, %[5]q)) { Ok(_) => {}, Err(_) => { return 12; } }
    match (read_file(%[5]q)) { Ok(text) => { if (text != "b") { return 13; } }, Err(_) => { return 14; } }
    // The file system of the test directory decides if a clone is possible.
    match (clone_file(%[2]q, %[6]q)) { Ok(_) => {}, Err(_) => {} }
    match (remove_dir(%[2]q)) { Ok(_) => { return 15; }, Err(_) => {} }
    match (chroot(%[7]q)) { Ok(_) => { return 16; }, Err(_) => {} }
    match (setgid(getgid() as i64)) { Ok(_) => {}, Err(_) => { return 17; } }
    match (setuid(getuid() as i64)) { Ok(_) => {}, Err(_) => { return 18; } }
    match (chdir(%[1]q)) { Ok(_) => {}, Err(_) => { return 19; } }
    match (create_dir("inner", 493)) { Ok(_) => {}, Err(_) => { return 20; } }
    match (remove_dir(%[8]q)) { Ok(_) => {}, Err(_) => { return 21; } }
    return 0;
}
`, p("sub"), p("file"), p("link"), p("symlink"), p("moved"), p("clone"), p("absent"), p("sub/inner"))
}

// The path ops pass their operands in registers. A call of the stack entry
// shows that the emitter captured a stack arm.
func checkPathOpRegisterCalls(t *testing.T, asm []byte, call string) {
	t.Helper()
	helpers := []string{
		"remove_dir", "chdir", "chroot", "setuid", "setgid",
		"create_dir", "create_link", "create_symlink", "read_link", "read_link_bytes", "clone_file",
		"rename", "rename_noreplace", "rename_exchange", "access",
	}
	for _, helper := range helpers {
		sym := call + " __fn___fern_" + helper
		if !bytes.Contains(asm, []byte(sym+".r\n")) {
			t.Errorf("no `%s.r` in the emitted asm", sym)
		}
		if bytes.Contains(asm, []byte(sym+"\n")) {
			t.Errorf("`%s` calls the stack entry", sym)
		}
	}
}

func TestSelfHostPathOpRegisterCalls(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, gcc, runner, driverBin, []byte(pathOpRegisterCallSource(t.TempDir())))
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkPathOpRegisterCalls(t, asm, "call")
	if len(runner) != 0 {
		return
	}
	progBin := buildBin(t, gcc, dir, "path_op_prog", string(asm))
	run := exec.Command(progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in pathOpRegisterCallSource)", code)
	}
}

func TestSelfHostPathOpRegisterCallsArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(pathOpRegisterCallSource(t.TempDir())), "-target", "arm64-linux")
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkPathOpRegisterCalls(t, asm, "bl")
	progBin := buildBinArm64(t, arm64gcc, dir, "path_op_prog", string(asm))
	run := runArm64Bin(qemu, progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in pathOpRegisterCallSource)", code)
	}
}
