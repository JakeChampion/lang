package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// An area read or write runs in registers and calls nothing, so a value can
// stay in a caller register across it. five keeps each value in a caller
// register, saves no callee register and needs no frame.
func TestSelfHostAreaLeaf(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(resultAreaStoreMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for target, saved := range map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`pushq %(rbx|rbp|r12|r13|r14|r15)\b`),
		"arm64-linux":  regexp.MustCompile(`\b(stp|str) x(19|2[0-9])\b`),
	} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		body := condBranchBody(t, string(asm), "five")
		if m := saved.FindString(body); m != "" {
			t.Errorf("%s five: %q saves a callee register\n%s", target, m, body)
		}
	}
}
