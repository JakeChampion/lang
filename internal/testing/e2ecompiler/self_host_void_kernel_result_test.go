package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const voidKernelProg = `@noinline function rt(s: string): string { return s; }
function main(): i32 {
    let a: string = rt("abc");
    let b: string = a + "defgh";
    return b.len();
}
`

// The register path keeps no value for the zero that the stack arm of a
// memcpy pushes: the call is not followed by a push and a pop.
func TestSelfHostVoidKernelLeavesNoStackResult(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "concat.fern")
	if err := os.WriteFile(src, []byte(voidKernelProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "concat.s")
	cmd := exec.Command(h.cli, "-target", "x86-64-linux", "-emit", "asm", "-o", out, src, h.stdlib)
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("emitting: %v\n%s", err, combined)
	}
	asm, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	text := string(asm)
	call := "    call __fern_memcpy\n"
	if !strings.Contains(text, call) {
		t.Fatal("the listing calls __fern_memcpy nowhere; the test no longer reaches the memcpy arm")
	}
	if strings.Contains(text, call+"    pushq $0\n") {
		t.Errorf("a call of __fern_memcpy is followed by pushq $0:\n%s", text)
	}
}
