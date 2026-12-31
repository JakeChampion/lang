package e2ecompiler

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
)

func handleOpRegisterCallSource(dir string) string {
	return fmt.Sprintf(`function main(): i32 {
    match (open_writer(%[1]q)) {
        Err(_) => { return 1; },
        Ok(w) => {
            match (w.write("0123456789")) { Ok(_) => {}, Err(_) => { return 2; } }
            match (w.truncate(4i64)) { Ok(_) => {}, Err(_) => { return 3; } }
            match (w.truncate(0i64 - 1i64)) { Ok(_) => { return 4; }, Err(_) => {} }
            match (w.set_nonblocking(true)) { Ok(_) => {}, Err(_) => { return 5; } }
            match (w.set_nonblocking(false)) { Ok(_) => {}, Err(_) => { return 6; } }
            let _ = w.close();
        }
    }
    match (open_reader(%[1]q)) {
        Err(_) => { return 7; },
        Ok(r) => {
            match (r.seek(1i64, 0)) {
                Ok(at) => { if (at != 1i64) { return 8; } },
                Err(_) => { return 9; }
            }
            match (r.seek(0i64, 9)) { Ok(_) => { return 10; }, Err(_) => {} }
            match (open_writer(%[2]q)) {
                Err(_) => { return 11; },
                Ok(w) => {
                    match (r.copy_range_to(w, 2)) { Ok(n) => { if (n > 2i64) { return 12; } }, Err(_) => {} }
                    match (r.splice_to(w, 2)) { Ok(n) => { if (n > 2i64) { return 13; } }, Err(_) => {} }
                    let _ = w.close();
                }
            }
            let _ = r.close();
        }
    }
    match (reader_from_fd(0)) {
        Ok(_) => {},
        Err(_) => { return 14; }
    }
    match (reader_from_fd(0 - 1)) {
        Ok(_) => { return 15; },
        Err(_) => {}
    }
    let Ok(dir) = open_dir(%[3]q) else { return 16; };
    let Ok(child) = dir.open_dir(".") else { return 17; };
    match (child.access("file", 0)) { Ok(_) => {}, Err(_) => { return 18; } }
    match (child.chmod("file", 384, true)) { Ok(_) => {}, Err(_) => { return 19; } }
    match (child.chown("file", -1, -1, false)) { Ok(_) => {}, Err(_) => { return 20; } }
    match (child.stat("file")) { Ok(st) => { if ((st.mode & 4095u32) != 384u32) { return 21; } }, Err(_) => { return 22; } }
    let Ok(names) = child.entries() else { return 23; };
    let Ok(raw) = child.entries_bytes() else { return 24; };
    let Ok(inodes) = child.entries_ino() else { return 25; };
    let Ok(raw_inodes) = child.entries_ino_bytes() else { return 26; };
    if (names.len() < 2 || names.len() != raw.len() || names.len() != inodes.len() || names.len() != raw_inodes.len()) { return 27; }
    let Ok(w) = child.open_writer("written") else { return 28; };
    match (w.write("ok")) { Ok(_) => {}, Err(_) => { return 29; } }
    let _ = w.close();
    let Ok(r) = child.open_reader("written") else { return 30; };
    match (r.read_chunk(2)) { Ok(text) => { if (text != "ok") { return 31; } }, Err(_) => { return 32; } }
    let _ = r.close();
    match (child.remove_dir("written")) { Ok(_) => { return 33; }, Err(_) => {} }
    match (child.remove_file("written")) { Ok(_) => {}, Err(_) => { return 34; } }
    return 0;
}
`, filepath.Join(dir, "file"), filepath.Join(dir, "copy"), dir)
}

// The handle ops pass their operands in registers. A call of the stack
// entry shows that the emitter captured a stack arm.
func checkHandleOpRegisterCalls(t *testing.T, asm []byte, call string) {
	t.Helper()
	helpers := []string{"reader_from_fd", "reader_seek", "reader_splice", "reader_copy_range", "writer_truncate", "writer_nonblocking", "open_dir", "dir_open", "dir_access", "dir_chmod", "dir_chown", "dir_entries", "dir_entries_bytes", "dir_entries_ino", "dir_entries_ino_bytes", "dir_stat", "dir_unlink", "dir_open_file"}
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

func TestSelfHostHandleOpRegisterCalls(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, gcc, runner, driverBin, []byte(handleOpRegisterCallSource(t.TempDir())))
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkHandleOpRegisterCalls(t, asm, "call")
	if len(runner) != 0 {
		return
	}
	progBin := buildBin(t, gcc, dir, "handle_op_prog", string(asm))
	run := exec.Command(progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in handleOpRegisterCallSource)", code)
	}
}

func TestSelfHostHandleOpRegisterCallsArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(handleOpRegisterCallSource(t.TempDir())), "-target", "arm64-linux")
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkHandleOpRegisterCalls(t, asm, "bl")
	progBin := buildBinArm64(t, arm64gcc, dir, "handle_op_prog", string(asm))
	run := runArm64Bin(qemu, progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in handleOpRegisterCallSource)", code)
	}
}
