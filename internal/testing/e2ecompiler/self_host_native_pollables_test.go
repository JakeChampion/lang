package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfHostNativePollables(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "pollables.fern")
	const program = `
import "std/builder";
import "std/poll";
@noinline
function mark(h: builder.Builder, value: i32): i32 { h.push_byte(65); return value; }
function main(): i32 {
 let h = builder.new(8);
 let live: i32 = mark(h, 37);
 let fd: i32 = poll.socket(mark(h, -1)).token;
 let low: i32 = poll.socket(mark(h, -2147483647 - 1)).token;
 let high: i32 = poll.socket(mark(h, 2147483647)).token;
 let _ = poll.socket(mark(h, 3)).token;
 let count: i32 = h.len();
 let text: string = h.take();
 if (fd != -1 || low != -2147483647 - 1 || high != 2147483647 || poll.socket(0).token != 0) { return 91; }
 if (live != 37 || count != 5 || text.len() != 5) { return 93; }
 for b in text { if (b != 65 as u8) { return 94; } }
 return 0;
}`
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-darwin"} {
		t.Run("emit/"+target, func(t *testing.T) {
			path := filepath.Join(dir, target+".s")
			if out, err := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", path, src, h.stdlib).CombinedOutput(); err != nil {
				t.Fatalf("emit: %v\n%s", err, out)
			}
			asm, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(asm), "__fern_tcp_pollable") {
				t.Errorf("retired native helper tcp_pollable remains")
			}
		})
	}
	for _, tg := range h.targets {
		for _, mode := range []string{"normal", "debug", "sanitize"} {
			t.Run(tg.target+"/"+mode, func(t *testing.T) {
				binary := filepath.Join(dir, tg.target+"-"+mode)
				args := []string{"-target", tg.target, "-o", binary, src, h.stdlib}
				if mode == "debug" {
					args = append([]string{"-g"}, args...)
				}
				compile := exec.Command(h.cli, args...)
				compile.Env = append(os.Environ(), "FERN_STRICT_IR=1")
				if mode == "sanitize" {
					compile.Env = append(compile.Env, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
				}
				if out, err := compile.CombinedOutput(); err != nil {
					t.Fatalf("compile: %v\n%s", err, out)
				}
				run := exec.Command(binary)
				if len(tg.runner) > 0 {
					run = exec.Command(tg.runner[0], append(tg.runner[1:], binary)...)
				}
				out, err := run.CombinedOutput()
				if err != nil {
					t.Fatalf("run: %v\n%s", err, out)
				}
				if mode == "sanitize" {
					assertBalancedCensus(t, string(out))
				}
			})
		}
	}
}
