package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const literalPartSrc = `import "std/string";

@noinline
function prefixed(s: string): i32 { if s.starts_with("abcd") { 1 } else { 2 } }

@noinline
function suffixed(s: string): i32 { if s.ends_with("abcd") { 1 } else { 2 } }

function main(): i32 { prefixed("abcde") + suffixed("xabcd") - 2 }
`

// A short literal at the start or the end of a string is one test of the
// length and one compare, with no kernel of __mismatch. The conformance case
// a_string_starts_or_ends_with_a_literal_of_each_length checks the results.
func TestSelfHostLiteralPartIsInline(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(literalPartSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux} {
		t.Run(target, func(t *testing.T) {
			asm := e2eharness.EmitAsmWithSelfHost(t, e2eharness.SelfHostCLI(t), target, src)
			for _, name := range []string{"prefixed", "suffixed"} {
				body := fmaSection(t, asm, ".Lssa_"+name+"_0:", ".cfi_endproc")
				if n := strings.Count(body, "cmp"); n != 2 {
					t.Errorf("%s has %d compares, want 2:\n%s", name, n, body)
				}
			}
		})
	}
}
