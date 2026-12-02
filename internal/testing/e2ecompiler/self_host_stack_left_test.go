package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A process owns a stack of 1 GiB with a guard of 1 MiB. Its top is 16 bytes
// below the end of the mapping, and each active call takes 16 bytes or more.
const stackLeftProgram = `function down(n: i32): i64 {
  if (n == 0) {
    return __stack_left();
  }
  let below = down(n - 1);
  if (__stack_left() <= below) {
    return -2i64;
  }
  return below;
}

function main(): i32 {
  let top = __stack_left();
  if (top == -1i64) {
    return 9;
  }
  let depth = 1073741824i64 - 1048576i64 - 16i64;
  if (top > depth || top < depth - 65536i64) {
    return 1;
  }
  let low = down(10000);
  if (low < 0i64 || top - low < 160000i64 || top - low > 40960000i64) {
    return 2;
  }
  return 7;
}
`

func TestSelfHostStackLeft(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct {
		target string
		want   int
	}{
		{"x86-64-linux", 7},
		{"arm64-linux", 7},
		{"wasm32-wasi", 9},
	} {
		t.Run(tc.target, func(t *testing.T) {
			if stderr, code := cli.exitOf(t, stackLeftProgram, tc.target); code != tc.want {
				t.Fatalf("exit = %d, want %d\n%s", code, tc.want, stderr)
			}
		})
	}
}

// An interpreted program has no stack of its own.
func TestStackLeftInterpreters(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(stackLeftProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, run := range []struct {
		name string
		cmd  *exec.Cmd
	}{
		{"self-host", runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib)},
		{"oracle", exec.Command(oracle, "-interp", src)},
	} {
		out, _ := run.cmd.CombinedOutput()
		if code := run.cmd.ProcessState.ExitCode(); code != 9 {
			t.Errorf("%s: exit %d, want 9\n%s", run.name, code, out)
		}
	}
}

// A shared object runs on the stack of its host, so the size is not known.
func TestSelfHostStackLeftShared(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux shared objects require a Linux host")
	}
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "lib.fern")
	if err := os.WriteFile(src, []byte("function left(): i64 { return __stack_left(); }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	host := filepath.Join(dir, "host.c")
	if err := os.WriteFile(host, []byte(`#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 100; }
  int64_t (*left)(void) = dlsym(lib, "left");
  if (!left) { return 101; }
  return left() == -1 ? 0 : 102;
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			gcc, runner := freestandingTooling(t, cli, strings.Replace(target, "linux", "freestanding", 1))
			bin := filepath.Join(dir, target+"-host")
			if msg, err := exec.Command(gcc, "-o", bin, host, "-ldl").CombinedOutput(); err != nil {
				t.Fatalf("build C host: %v\n%s", err, msg)
			}
			so := filepath.Join(t.TempDir(), "lib.so")
			if msg, err := cli.compileCmd(target, so, src, "-shared", "-export", "left").CombinedOutput(); err != nil {
				t.Fatalf("compile shared object: %v\n%s", err, msg)
			}
			cmd := runner(bin)
			cmd.Args = append(cmd.Args, so)
			if target == "arm64-linux" && runtime.GOARCH != "arm64" {
				cmd.Env = append(os.Environ(), "QEMU_LD_PREFIX=/usr/aarch64-linux-gnu")
			}
			if target == "x86-64-linux" && runtime.GOARCH != "amd64" {
				cmd.Env = append(os.Environ(), "QEMU_LD_PREFIX=/usr/x86_64-linux-gnu")
			}
			if msg, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("call export: %v\n%s", err, msg)
			}
		})
	}
}
