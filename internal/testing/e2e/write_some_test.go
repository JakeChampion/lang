package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func writeSomeSource(path string) string {
	return fmt.Sprintf(`import "std/filesystem";
import "std/i64";
import "std/io";

function main(): i32 {
    match (filesystem.writer(%[1]q)) {
        Err(_) => { return 1; },
        Ok(w) => {
            match (w.write_some("hello world")) {
                Err(_) => { let _ = w.close(); return 2; },
                Ok(n) => { if (n != 11 as i64) { let _ = w.close(); return 3; } }
            }
            // Nothing asked for is nothing written, and not an error.
            match (w.write_some("")) {
                Err(_) => { let _ = w.close(); return 4; },
                Ok(n) => { if (n != 0 as i64) { let _ = w.close(); return 5; } }
            }
            // The offset moved with the bytes, so the second write lands
            // after the first rather than over it.
            match (w.write_some("!")) {
                Err(_) => { let _ = w.close(); return 6; },
                Ok(n) => { if (n != 1 as i64) { let _ = w.close(); return 7; } }
            }
            let _ = w.close();
        }
    }
    match (filesystem.read(%[1]q)) {
        Err(_) => { return 8; },
        Ok(s) => { if (s != "hello world!") { return 9; } }
    }
    // A stdio Writer answers the same way; the bytes go to the test's
    // stdout, which is a pipe.
    match (io.stdout().write_some("ok\n")) {
        Err(_) => { return 10; },
        Ok(n) => { if (n != 3 as i64) { return 11; } }
    }
    return 0;
}
`, path)
}

func writeSomeTarget(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "out.txt")
}

func writeSomePartialSource(fifo string) string {
	return fmt.Sprintf(`import "std/filesystem";
import "std/i64";

function main(): i32 {
    // A megabyte, which is far past Linux's 64 KiB default pipe buffer and
    // past any grown one a caller is likely to have set.
    let big: string = "x";
    let i: i32 = 0;
    while (i < 20) {
        big = big + big;
        i = i + 1;
    }
    // 2 is the non-blocking bit of the open_*_with flags word; the FIFO
    // exists already, so nothing asks for CREATE.
    match (filesystem.writer_with(%[1]q, 2)) {
        Err(_) => { return 1; },
        Ok(w) => {
            match (w.write_some(big)) {
                Err(_) => { let _ = w.close(); return 2; },
                Ok(n) => {
                    // Zero would be the standstill a full pipe gives, and
                    // the whole length would be an echo of what was asked.
                    if (n <= 0 as i64) { let _ = w.close(); return 3; }
                    if (n >= big.len() as i64) { let _ = w.close(); return 4; }
                }
            }
            let _ = w.close();
        }
    }
    return 0;
}
`, fifo)
}

func writeSomeFifo(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Fatal(err)
	}
	fd, err := syscall.Open(p, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Close(fd) })
	return p
}

func TestX86_64WriteSomePartial(t *testing.T) {
	bin, runner := compileX86_64Bin(t, writeSomePartialSource(writeSomeFifo(t)))
	out, code := runWithPipes(t, runX86_64Bin(runner, bin))
	if code != 0 {
		t.Errorf("exit = %d, want 0 (1=open, 2=Err, 3=count 0, 4=count is the whole length)\n%s", code, out)
	}
}

func TestArm64WriteSomePartial(t *testing.T) {
	bin, qemu := compileArm64Bin(t, writeSomePartialSource(writeSomeFifo(t)))
	out, code := runWithPipes(t, runArm64Bin(qemu, bin))
	if code != 0 {
		t.Errorf("exit = %d, want 0 (1=open, 2=Err, 3=count 0, 4=count is the whole length)\n%s", code, out)
	}
}

func TestInterpWriteSomePartial(t *testing.T) {
	src := writeSomePartialSource(writeSomeFifo(t))
	p := filepath.Join(t.TempDir(), "prog.fern")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := runWithPipes(t, exec.Command(buildLangBinForInterp(t), "-interp", p))
	if code != 0 {
		t.Errorf("exit = %d, want 0 (1=open, 2=Err, 3=count 0, 4=count is the whole length)\n%s", code, out)
	}
}

func TestX86_64WriteSome(t *testing.T) {
	bin, runner := compileX86_64Bin(t, writeSomeSource(writeSomeTarget(t)))
	out, code := runWithPipes(t, runX86_64Bin(runner, bin))
	if code != 0 {
		t.Errorf("exit = %d, want 0 — the code names the case (see writeSomeSource)\n%s", code, out)
	}
}

func TestArm64WriteSome(t *testing.T) {
	bin, qemu := compileArm64Bin(t, writeSomeSource(writeSomeTarget(t)))
	out, code := runWithPipes(t, runArm64Bin(qemu, bin))
	if code != 0 {
		t.Errorf("exit = %d, want 0 — the code names the case (see writeSomeSource)\n%s", code, out)
	}
}

func TestInterpWriteSome(t *testing.T) {
	src := writeSomeSource(writeSomeTarget(t))
	p := filepath.Join(t.TempDir(), "prog.fern")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := runWithPipes(t, exec.Command(buildLangBinForInterp(t), "-interp", p))
	if code != 0 {
		t.Errorf("exit = %d, want 0 — the code names the case (see writeSomeSource)\n%s", code, out)
	}
}

func TestWASMPreview1WriteSome(t *testing.T) {
	stdout, stderr, ec, _ := runWasmInDirOpts(t, writeSomeSource("out.txt"), nil, runOpts{})
	if ec != 0 {
		t.Fatalf("wasmtime exit %d\nstdout:\n%s\nstderr:\n%s", ec, stdout, stderr)
	}
	if got := parseMainResult(t, stdout); got != 0 {
		t.Errorf("main = %d, want 0 — the code names the case (see writeSomeSource)\nstdout:\n%s\nstderr:\n%s",
			got, stdout, stderr)
	}
}

func TestWASMWriteSome(t *testing.T) {
	out := runResultStdout(t, writeSomeSource("out.txt"), runOpts{workDir: t.TempDir()})
	if got := parseMainResult(t, out); got != 0 {
		t.Errorf("main = %d, want 0 — the code names the case (see writeSomeSource)\nstdout:\n%s", got, out)
	}
}
