package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const errnoSource = `import "std/filesystem";
import "std/errno";
import "std/i32";

function report(label: string, r: Result[string, IoError]): () {
    match (r) {
        Ok(_) => { print(label + " succeeded"); },
        Err(e) => {
            match (e) {
                Other(_, m, _) => { print(label + " " + errno.of(e).to_string() + " " + m); },
                _ => { print(label + " " + errno.of(e).to_string()); },
            }
        },
    }
}

function unit(label: string, r: Result[(), IoError]): () {
    match (r) {
        Ok(_) => { report(label, Ok("")); },
        Err(e) => { report(label, Err(e)); },
    }
}

function main(): i32 {
    match (filesystem.make_directories("d/sub")) { Err(_) => { return 1; }, Ok(_) => {} }
    match (filesystem.write("f.txt", "x")) { Err(_) => { return 2; }, Ok(_) => {} }
    report("enoent", filesystem.read("missing.txt"));
    report("enotdir", filesystem.read("f.txt/x"));
    unit("eisdir", filesystem.write("d", "x"));
    report("einval", filesystem.make_temporary_directory("a/b"));
    unit("enotempty", filesystem.remove_directory("d"));
    print("unknown " + errno.of(Other("", "Unknown error 4095", 0)).to_string());
    if (errno.of(Unsupported) != errno.EOPNOTSUPP || errno.EOPNOTSUPP != errno.ENOTSUP) { return 3; }
    if (errno.of(PermissionDenied("p")) != errno.EACCES || errno.of(AlreadyExists("p")) != errno.EEXIST) { return 4; }
    if (errno.of(Interrupted) != errno.EINTR || errno.of(InvalidUtf8("p")) != errno.EILSEQ) { return 5; }
    return 0;
}
`

const errnoWant = `enoent 2
enotdir 20 Not a directory
eisdir 21 Is a directory
einval 22 Invalid argument
enotempty 39 Directory not empty
unknown 0
`

const errnoXattrSource = `import "std/errno";
import "std/i32";
import "std/xattr";

function report(label: string, r: Result[string, IoError]): () {
    match (r) {
        Ok(_) => { print(label + " succeeded"); },
        Err(e) => {
            match (e) {
                Other(_, m, _) => { print(label + " " + errno.of(e).to_string() + " " + m); },
                _ => { print(label + " " + errno.of(e).to_string()); },
            }
        },
    }
}

function main(): i32 {
    report("enoent", xattr.get("missing.txt", "user.absent", true));
    report("enotdir", xattr.get("f.txt/x", "user.absent", true));
    report("enodata", xattr.get("f.txt", "user.absent", true));
    return 0;
}
`

const errnoXattrWant = `enoent 2
enotdir 20 Not a directory
enodata 61 No data available
`

func runErrnoProgram(t *testing.T, cmd *exec.Cmd) (string, string) {
	t.Helper()
	return runErrnoProgramWant(t, cmd, errnoWant)
}

func runErrnoProgramWant(t *testing.T, cmd *exec.Cmd, want string) (string, string) {
	t.Helper()
	if cmd.Dir == "" {
		cmd.Dir = t.TempDir()
	}
	var ob, eb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &ob, &eb
	_ = cmd.Run()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("%s did not exit normally\n%s", cmd.Path, eb.String())
	}
	if code := cmd.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (see errnoSource)\nstdout:\n%s\nstderr:\n%s", code, ob.String(), eb.String())
	}
	if got := ob.String(); got != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", got, want)
	}
	return ob.String(), eb.String()
}

func TestSelfHostErrnoOf(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(errnoSource), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Run("interp", func(t *testing.T) {
		runErrnoProgram(t, exec.Command(buildLangBinForInterp(t), "-interp", src))
	})
	xsrc := filepath.Join(t.TempDir(), "xattr.fern")
	if err := os.WriteFile(xsrc, []byte(errnoXattrSource), 0o644); err != nil {
		t.Fatal(err)
	}
	inFileDir := func(cmd *exec.Cmd) *exec.Cmd {
		cmd.Dir = t.TempDir()
		if err := os.WriteFile(filepath.Join(cmd.Dir, "f.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	t.Run("interp-xattr", func(t *testing.T) {
		runErrnoProgramWant(t, inFileDir(exec.Command(buildLangBinForInterp(t), "-interp", xsrc)), errnoXattrWant)
	})
	cli := buildSelfHostCLI(t)
	t.Run("selfhost-interp-xattr", func(t *testing.T) {
		runErrnoProgramWant(t, inFileDir(runX86_64Bin(cli.runner, cli.bin, "-interp", xsrc, cli.stdlib)), errnoXattrWant)
	})
	t.Run("x86-64-linux", func(t *testing.T) {
		_, stderr := runErrnoProgram(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src, "FERN_LEAKCHECK=1")))
		assertBalancedCensus(t, stderr)
	})
	t.Run("arm64-linux", func(t *testing.T) {
		_, qemu := arm64Tooling(t)
		_, stderr := runErrnoProgram(t, runArm64Bin(qemu, cli.arm64Binary(t, src, "FERN_LEAKCHECK=1")))
		assertBalancedCensus(t, stderr)
	})
	t.Run("wasm32-wasi-preview1", func(t *testing.T) {
		wat := cli.emit(t, src, "wasm32-wasi", "FERN_LEAKCHECK=1")
		_, stderr := runErrnoProgram(t, exec.Command(e2eharness.Wasmtime(t), "run", "--dir=.", wat))
		assertBalancedCensus(t, stderr)
	})
	t.Run("wasm32-wasi-preview2", func(t *testing.T) {
		comp := cli.wasmComponent(t, src, "FERN_LEAKCHECK=1")
		_, stderr := runErrnoProgram(t, exec.Command(e2eharness.Wasmtime(t), "run", "--dir=.", comp))
		assertBalancedCensus(t, stderr)
	})
}

const errnoTextSource = `import "std/errno";

function main(): i32 {
    print(errno.text(2));
    print(errno.text(26));
    print(errno.text(74));
    print(errno.text(131));
    print(errno.text(4095));
    print(errno.text(0));
    print(errno.text(-5));
    return 0;
}
`

const errnoTextWantLinux = `No such file or directory
Text file busy
Unknown error 74
State not recoverable
Unknown error 4095
Unknown error 0
Unknown error -5
`

const errnoTextWantWasi = `Permission denied
Operation now in progress
Text file busy
Unknown error 131
Unknown error 4095
Unknown error 0
Unknown error -5
`

func TestSelfHostErrnoText(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(errnoTextSource), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Run("interp", func(t *testing.T) {
		runErrnoProgramWant(t, exec.Command(buildLangBinForInterp(t), "-interp", src), errnoTextWantLinux)
	})
	cli := buildSelfHostCLI(t)
	t.Run("selfhost-interp", func(t *testing.T) {
		runErrnoProgramWant(t, runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib), errnoTextWantLinux)
	})
	t.Run("x86-64-linux", func(t *testing.T) {
		_, stderr := runErrnoProgramWant(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src, "FERN_LEAKCHECK=1")), errnoTextWantLinux)
		assertBalancedCensus(t, stderr)
	})
	t.Run("arm64-linux", func(t *testing.T) {
		_, qemu := arm64Tooling(t)
		_, stderr := runErrnoProgramWant(t, runArm64Bin(qemu, cli.arm64Binary(t, src, "FERN_LEAKCHECK=1")), errnoTextWantLinux)
		assertBalancedCensus(t, stderr)
	})
	t.Run("wasm32-wasi-preview1", func(t *testing.T) {
		wat := cli.emit(t, src, "wasm32-wasi", "FERN_LEAKCHECK=1")
		_, stderr := runErrnoProgramWant(t, exec.Command(e2eharness.Wasmtime(t), "run", wat), errnoTextWantWasi)
		assertBalancedCensus(t, stderr)
	})
}
