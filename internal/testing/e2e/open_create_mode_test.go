package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const openCreateModeSrc = `import "std/filesystem";
function main(): i32 {
    match (filesystem.writer("w.out")) {
        Ok(w) => { let _ = w.close(); },
        Err(e) => { return 2; }
    }
    match (filesystem.appender("a.out")) {
        Ok(w) => { let _ = w.close(); },
        Err(e) => { return 3; }
    }
    match (filesystem.new_writer("x.out")) {
        Ok(w) => { let _ = w.close(); },
        Err(e) => { return 4; }
    }
    return 0;
}
`

func TestOpenHelpersCreateThroughTheUmask(t *testing.T) {
	bin := buildFernCLI(t)
	x86Qemu, haveX86 := x86Runner()
	arm64Qemu, haveArm64 := arm64Runner()
	for _, tc := range []struct {
		name   string
		target []string
		arm64  bool
	}{
		{"x86-64", []string{"-target", "x86-64-linux"}, false},
		{"arm64", []string{"-target", "arm64-linux"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner, have := x86Qemu, haveX86
			if tc.arm64 {
				runner, have = arm64Qemu, haveArm64
			}
			if !have {
				t.Skipf("no way to run a %s binary here", tc.name)
			}
			build := t.TempDir()
			srcPath := filepath.Join(build, "opens.fern")
			if err := os.WriteFile(srcPath, []byte(openCreateModeSrc), 0o644); err != nil {
				t.Fatal(err)
			}
			prog := filepath.Join(build, "opens")
			args := append(append([]string{}, tc.target...), "-o", prog, srcPath)
			if o, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, o)
			}

			for _, m := range []struct {
				umask int
				write os.FileMode
				excl  os.FileMode
			}{
				{0o000, 0o666, 0o600},
				{0o002, 0o664, 0o600},
				{0o022, 0o644, 0o600},
				{0o077, 0o600, 0o600},
				{0o111, 0o666, 0o600},
				{0o222, 0o444, 0o400},
			} {
				t.Run(fmt.Sprintf("umask %03o", m.umask), func(t *testing.T) {
					dir := t.TempDir()
					argv := []string{prog}
					if runner != "" {
						argv = []string{runner, prog}
					}
					shell := append([]string{"-c",
						fmt.Sprintf("umask %03o; exec \"$0\" \"$@\"", m.umask)}, argv...)
					cmd := exec.Command("sh", shell...)
					cmd.Dir = dir
					if o, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("run: %v\n%s", err, o)
					}
					for _, f := range []struct {
						name string
						want os.FileMode
					}{
						{"w.out", m.write},
						{"a.out", m.write},
						{"x.out", m.excl},
					} {
						st, err := os.Stat(filepath.Join(dir, f.name))
						if err != nil {
							t.Fatalf("stat %s: %v", f.name, err)
						}
						if got := st.Mode().Perm(); got != f.want {
							t.Errorf("%s under umask %03o is %04o, want %04o", f.name, m.umask, got, f.want)
						}
					}
				})
			}
		})
	}
}
