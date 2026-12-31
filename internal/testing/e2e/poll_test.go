package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPollBuiltin(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	fileA := filepath.Join(dir, "a.txt")
	fileB := filepath.Join(dir, "b.txt")
	for _, p := range []string{fileA, fileB} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("write probe %s: %v", p, err)
		}
	}

	cases := []struct {
		name, src string
		want      int
	}{
		{
			name: "single_ready",
			src: fmt.Sprintf(`import "std/filesystem";
import "std/poll";
function main(): i32 {
    match (filesystem.reader("%s")) {
        Ok(r) => { let fds: i32[] = [r.fd]; return poll.wait(fds, 0); },
        Err(e) => { return 99; }
    }
}`, fileA),
			want: 0,
		},
		{
			name: "two_ready_first_wins",
			src: fmt.Sprintf(`import "std/filesystem";
import "std/poll";
function main(): i32 {
    match (filesystem.reader("%s")) {
        Ok(ra) => {
            match (filesystem.reader("%s")) {
                Ok(rb) => { let fds: i32[] = [ra.fd, rb.fd]; return poll.wait(fds, 0); },
                Err(e) => { return 98; }
            }
        },
        Err(e) => { return 99; }
    }
}`, fileA, fileB),
			want: 0,
		},
		{
			name: "empty_set",
			src: `import "std/poll";
function main(): i32 {
    let fds: i32[] = [];
    return poll.wait(fds, 0);
}`,
			want: 255,
		},
	}

	backends := []struct {
		target string
		qemu   func(*testing.T) string
		run    func(qemu, bin string, args ...string) *exec.Cmd
	}{
		{"x86-64-linux", x86QemuOrEmpty, runX86Bin},
		{"arm64-linux", arm64QemuOrEmpty, runArm64Bin},
	}

	for _, be := range backends {
		be := be
		t.Run(be.target, func(t *testing.T) {
			qemu := be.qemu(t)
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					src := filepath.Join(dir, be.target+"_"+tc.name+".fern")
					if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
						t.Fatalf("write src: %v", err)
					}
					out := filepath.Join(dir, be.target+"_"+tc.name+".bin")
					if o, err := exec.Command(bin, "-target", be.target, "-o", out, src).CombinedOutput(); err != nil {
						t.Fatalf("build failed: %v\n%s", err, o)
					}
					cmd := be.run(qemu, out)
					_ = cmd.Run()
					if code := cmd.ProcessState.ExitCode(); code != tc.want {
						t.Errorf("%s/%s: exit = %d, want %d", be.target, tc.name, code, tc.want)
					}
				})
			}
		})
	}
}

func TestPollHangupIsReady(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "hangup.fern")
	prog := "import \"std/poll\";\nfunction main(): i32 {\n  let fds: i32[] = [3];\n  return poll.wait(fds, 5000);\n}\n"
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	for _, be := range nativeBackends() {
		be := be
		t.Run(be.target, func(t *testing.T) {
			qemu := be.qemu(t)
			out := filepath.Join(dir, be.target+"_hangup.bin")
			if o, err := exec.Command(bin, "-target", be.target, "-o", out, src).CombinedOutput(); err != nil {
				t.Fatalf("build failed: %v\n%s", err, o)
			}
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			w.Close()
			defer r.Close()
			cmd := be.run(qemu, out)
			cmd.ExtraFiles = []*os.File{r}
			start := time.Now()
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != 0 {
				t.Errorf("exit = %d, want 0 (the hung-up fd ready)", code)
			}
			if d := time.Since(start); d > 4*time.Second {
				t.Errorf("poll waited %v on a hung-up fd", d)
			}
		})
	}
}

func TestPollUnwatchableFdIsReady(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "probe.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	closed := "import \"std/poll\";\nfunction main(): i32 {\n  let fds: i32[] = [1000];\n  return poll.wait(fds, 5000);\n}\n"
	regular := fmt.Sprintf(`import "std/filesystem";
import "std/poll";
function main(): i32 {
    match (filesystem.reader("%s")) {
        Ok(r) => { let fds: i32[] = [-1, r.fd]; return poll.wait(fds, 5000); },
        Err(e) => { return 99; }
    }
}`, file)
	check := func(t *testing.T, name string, cmd *exec.Cmd, want int) {
		t.Helper()
		start := time.Now()
		_ = cmd.Run()
		if code := cmd.ProcessState.ExitCode(); code != want {
			t.Errorf("%s: exit = %d, want %d", name, code, want)
		}
		if d := time.Since(start); d > 4*time.Second {
			t.Errorf("%s: poll waited %v", name, d)
		}
	}
	src := filepath.Join(dir, "closed.fern")
	if err := os.WriteFile(src, []byte(closed), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, be := range nativeBackends() {
		be := be
		t.Run(be.target, func(t *testing.T) {
			qemu := be.qemu(t)
			out := filepath.Join(dir, be.target+"_closed.bin")
			if o, err := exec.Command(bin, "-target", be.target, "-o", out, src).CombinedOutput(); err != nil {
				t.Fatalf("build failed: %v\n%s", err, o)
			}
			check(t, "closed fd", be.run(qemu, out), 0)
		})
	}
	t.Run("interp", func(t *testing.T) {
		for _, tc := range []struct {
			name, prog string
			want       int
		}{{"closed fd", closed, 0}, {"regular file", regular, 1}} {
			cmd := exec.Command(bin, "-interp", "-")
			cmd.Stdin = strings.NewReader(tc.prog)
			check(t, tc.name, cmd, tc.want)
		}
	})
}
