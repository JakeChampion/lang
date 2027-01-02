package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostTaskFrame(t *testing.T) {
	cli := buildSelfHostCLI(t)
	t.Run("saves", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(src, []byte(e2eharness.TaskFrameProgram), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := runX86_64Bin(cli.runner, cli.bin, "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(t.TempDir(), "out.s"), src, cli.stdlib)
		cmd.Env = append(os.Environ(), "FERN_DEBUG_SUSPEND_DUMP=rounds")
		msg, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("self-host CLI: %v\n%s", err, msg)
		}
		checkRoundsSaves(t, string(msg))
	})
	t.Run("offsets", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(src, []byte(e2eharness.TaskFrameProgram), 0o644); err != nil {
			t.Fatal(err)
		}
		shapes := map[string][2]string{
			"x86-64-linux": {"call __fn___fern_task_reserve", `movq %\w+, 16\(%rax\)`},
			"arm64-linux":  {"bl __fn___fern_task_reserve", `st[rp] x\d+, (x\d+, )?\[x0, #16\]`},
		}
		for target, shape := range shapes {
			asm, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			body := asmFunction(string(asm), "__fn_rounds:")
			_, save, ok := strings.Cut(body, shape[0])
			if !ok {
				t.Fatalf("%s: rounds does not park:\n%s", target, body)
			}
			save, _, _ = strings.Cut(save, ".cfi_remember_state")
			if !regexp.MustCompile(shape[1]).MatchString(save) || strings.Contains(save, "leaq") || strings.Contains(save, "add x") {
				t.Errorf("%s: the park does not store each slot at an offset from the frame:\n%s", target, save)
			}
		}
	})
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(e2eharness.TaskFrameProgram), 0o644); err != nil {
				t.Fatal(err)
			}
			var cmd *exec.Cmd
			switch target {
			case "x86-64-linux":
				bin := cli.x86Binary(t, src, "FERN_STRICT_IR=1")
				if len(cli.runner) == 0 {
					cmd = exec.Command(bin)
				} else {
					cmd = exec.Command(cli.runner[0], append(append([]string{}, cli.runner[1:]...), bin)...)
				}
			case "arm64-linux":
				armgcc, qemu := arm64Tooling(t)
				asm, err := os.ReadFile(cli.emit(t, src, target, "FERN_STRICT_IR=1"))
				if err != nil {
					t.Fatal(err)
				}
				cmd = runArm64Bin(qemu, buildBinArm64(t, armgcc, filepath.Dir(src), "prog", string(asm)))
			}
			var out, errb bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &errb
			if err := cmd.Run(); err != nil {
				t.Fatalf("run: %v\nstdout:\n%s\nstderr:\n%s", err, out.String(), errb.String())
			}
			if out.String() != e2eharness.TaskFrameWant {
				t.Fatalf("stdout:\n%s\nwant:\n%s\nstderr:\n%s", out.String(), e2eharness.TaskFrameWant, errb.String())
			}
		})
	}
}

func checkRoundsSaves(t *testing.T, dump string) {
	t.Helper()
	before, after, ok := strings.Cut(dump, "== rounds after")
	if !ok {
		t.Fatalf("no dump of rounds after the suspend pass:\n%s", dump)
	}
	array, locals := -1, 0
	lines := strings.Split(before, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "== rounds before n_locals=") {
			locals, _ = strconv.Atoi(strings.TrimPrefix(line, "== rounds before n_locals="))
		}
		if f := strings.Fields(line); array < 0 && len(f) >= 2 && f[1] == "arr_make" && i+1 < len(lines) {
			if g := strings.Fields(lines[i+1]); len(g) >= 3 && g[1] == "store_local" {
				array, _ = strconv.Atoi(g[2])
			}
		}
	}
	if array < 0 || locals == 0 {
		t.Fatalf("no array slot or local count in the dump of rounds:\n%s", before)
	}
	var saved []int
	lines = strings.Split(after, "\n")
	for i, line := range lines {
		if f := strings.Fields(line); len(f) < 2 || f[1] != "store_i64" {
			continue
		}
		j := i - 1
		for j > 0 && (strings.Contains(lines[j], " int_extend") || strings.Contains(lines[j], " f64_bits")) {
			j--
		}
		if f := strings.Fields(lines[j]); len(f) >= 3 && f[1] == "load_local" {
			n, _ := strconv.Atoi(f[2])
			saved = append(saved, n)
		}
	}
	for _, s := range saved {
		if s == array {
			t.Fatalf("the park saves slot %d, the array dead by then (saved %v)", s, saved)
		}
	}
	if len(saved) == 0 || len(saved)*4 > locals {
		t.Fatalf("the park saves %d of the body's %d locals (%v), want the live few", len(saved), locals, saved)
	}
}
