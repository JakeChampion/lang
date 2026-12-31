package e2e

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func unameFieldProbeSource() string {
	return `import "std/system";
function main(): i32 {
    let i: i32 = 0;
    while (i < 5) {
        print(system.uname(i));
        i = i + 1;
    }
    print("[" + system.uname(5) + "]");
    print("[" + system.uname(0 - 1) + "]");
    return 0;
}
`
}

func checkUnameFieldOutput(t *testing.T, out string, wantMachine string) {
	t.Helper()
	want := hostUtsname(t)
	want[4] = wantMachine
	got := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(got) != 7 {
		t.Fatalf("uname_field probe printed %d lines, want 7:\n%s", len(got), out)
	}
	names := [5]string{"sysname", "nodename", "release", "version", "machine"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("uname_field(%d) [%s] = %q, want %q", i, names[i], got[i], want[i])
		}
	}
	for i, line := range got[5:] {
		if line != "[]" {
			t.Errorf("uname_field out-of-range probe %d = %s, want []", i, line)
		}
	}
}

func TestX86_64UnameField(t *testing.T) {
	out, code := compileAndRunX86_64(t, unameFieldProbeSource())
	if code != 0 {
		t.Fatalf("probe exited %d:\n%s", code, out)
	}
	checkUnameFieldOutput(t, out, hostUtsname(t)[4])
}

func TestArm64UnameField(t *testing.T) {
	out, code := compileAndRunArm64(t, unameFieldProbeSource())
	if code != 0 {
		t.Fatalf("probe exited %d:\n%s", code, out)
	}
	checkUnameFieldOutput(t, out, "aarch64")
}

const getcwdProbeSource = `import "std/filesystem";
import "std/workdir";
function main(): i32 {
    let here: string = "";
    match (workdir.current()) {
        Ok(p) => { here = p; },
        Err(e) => { return 1; }
    }
    print(here);
    match (filesystem.remove_directory(here)) {
        Ok(v) => {},
        Err(e) => { return 2; }
    }
    match (workdir.current()) {
        Ok(p) => {
            print(p);
            return 3;
        },
        Err(e) => {
            match (e) {
                NotFound(_) => { print("ENOENT"); },
                Other(_, m, _) => { print(m); },
                _ => { print("another IoError"); }
            }
        }
    }
    return 0;
}
`

func checkGetcwdProbe(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve temp dir: %v", err)
	}
	dir = filepath.Join(dir, "cwd")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	cmd.Dir = dir
	out, _ := cmd.CombinedOutput()
	want := dir + "\nENOENT\n"
	if code := cmd.ProcessState.ExitCode(); code != 0 || string(out) != want {
		t.Errorf("getcwd probe (exit %d):\n got: %q\nwant: %q", code, out, want)
	}
}

func hostCwd(t *testing.T) string {
	t.Helper()
	wd, err := syscall.Getwd()
	if err != nil {
		t.Fatalf("getcwd: %v", err)
	}
	return wd
}

func TestX86_64Getcwd(t *testing.T) {
	bin, runner := compileX86_64Bin(t, getcwdProbeSource)
	checkGetcwdProbe(t, runX86_64Bin(runner, bin))
}

func TestArm64Getcwd(t *testing.T) {
	bin, qemu := compileArm64Bin(t, getcwdProbeSource)
	checkGetcwdProbe(t, runArm64Bin(qemu, bin))
}

func TestInterpGetcwd(t *testing.T) {
	src := filepath.Join(t.TempDir(), "prog.fern")
	if err := os.WriteFile(src, []byte(getcwdProbeSource), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	checkGetcwdProbe(t, exec.Command(buildLangBinForInterp(t), "-interp", src))
}

const cpuCountProbeSource = `import "std/system";
function main(): i32 {
    return system.cpus();
}
`

func wantCPUCount(t *testing.T) int {
	t.Helper()
	n := runtime.NumCPU()
	if n < 1 || n > 255 {
		t.Skipf("%d CPUs does not fit an exit status; the probe cannot report it", n)
	}
	return n
}

func TestX86_64CPUCount(t *testing.T) {
	want := wantCPUCount(t)
	if _, code := compileAndRunX86_64(t, cpuCountProbeSource); code != want {
		t.Errorf("cpu_count() = %d, want %d", code, want)
	}
}

func TestArm64CPUCount(t *testing.T) {
	want := wantCPUCount(t)
	if _, code := compileAndRunArm64(t, cpuCountProbeSource); code != want {
		t.Errorf("cpu_count() = %d, want %d", code, want)
	}
}

func TestInterpSysinfo(t *testing.T) {
	want := hostUtsname(t)
	src := fmt.Sprintf(`import "std/system";
import "std/workdir";
function main(): i32 {
    if (system.uname(0) != %q) { return 1; }
    if (system.uname(4) != %q) { return 2; }
    if (system.uname(5) != "") { return 3; }
    match (workdir.current()) {
        Ok(wd) => { if (wd != %q) { return 4; } },
        Err(e) => { return 6; }
    }
    if (system.cpus() != %d) { return 5; }
    return 0;
}
`, want[0], want[4], hostCwd(t), runtime.NumCPU())
	if code := runInterpExit(t, src); code != 0 {
		t.Errorf("interp sysinfo probe exited %d (the code names the case)", code)
	}
}

func TestWasmSysinfoIsRefused(t *testing.T) {
	bin := buildLangBinForInterp(t)
	dir := t.TempDir()
	for _, tc := range []struct{ name, call, capability string }{
		{"uname_field", "let n: i32 = system.uname(0).len()", "sysinfo"},
		{"cpu_count", "let n: i32 = system.cpus()", "sysinfo"},
		{"getcwd", "let r: Result[string, IoError] = workdir.current()", "cwd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := fmt.Sprintf("import \"std/system\";\nimport \"std/workdir\";\nfunction main(): i32 {\n    %s;\n    return 0;\n}\n", tc.call)
			path := filepath.Join(dir, tc.name+".fern")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatalf("write %s: %v", path, err)
			}
			out, err := exec.Command(bin, "-target", "wasm32-wasi", "-o", filepath.Join(dir, tc.name+".wasm"), path).CombinedOutput()
			if err == nil {
				t.Fatalf("%s compiled for wasm32-wasi; it has no answer to give there", tc.name)
			}
			for _, want := range []string{"E066", "`" + tc.capability + "`", "`" + tc.name + "`"} {
				if !bytes.Contains(out, []byte(want)) {
					t.Errorf("rejection does not mention %s:\n%s", want, out)
				}
			}
		})
	}
}
