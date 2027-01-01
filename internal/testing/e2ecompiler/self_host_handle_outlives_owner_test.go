package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A `usize` read from a value with `mem.Drop` must not live past the block
// of that value (#22375). The lowering reports E112, so only `fern -check`
// of the compiler has it.
func TestSelfHostHandleOutlivesOwner(t *testing.T) {
	const decls = `import "core/mem";
` + rawTextDecls + `struct Blk { h: usize }
impl mem.Drop for Blk { function (self: Blk) drop(): () { raw_free(self.h); } }
@noinline function make(n: i32): Blk { return Blk { h: raw_new(n) }; }
@noinline function same(h: usize): usize { return h; }
`
	cases := []struct {
		name, body string
		reject     bool
	}{
		{"branch-value", `let b: Blk = make(8); let h: usize = if (n > 5) { let a: Blk = make(8); a.h } else { b.h }; raw_push(h, "x"); return raw_take(h).len();`, true},
		{"loop-value", `let b: Blk = make(8); let h: usize = b.h; for k in 0..n { let a: Blk = make(8); h = a.h; } raw_push(h, "x"); return raw_take(h).len();`, true},
		{"call-result-of-a-branch-value", `let b: Blk = make(8); let h: usize = if (n > 5) { let a: Blk = make(8); same(a.h) } else { b.h }; raw_push(h, "x"); return raw_take(h).len();`, true},
		{"outer-values", `let a: Blk = make(8); let b: Blk = make(8); let h: usize = if (n > 5) { a.h } else { b.h }; raw_push(h, "x"); return raw_take(h).len();`, false},
		{"outer-values-in-a-loop", `let a: Blk = make(8); let b: Blk = make(8); let h: usize = a.h; for k in 0..n { h = if (k % 2 == 0) { b.h } else { a.h }; } raw_push(h, "x"); return raw_take(h).len();`, false},
		{"call-result", `let b: Blk = make(8); let h = same(b.h); raw_push(h, "x"); return raw_take(h).len();`, false},
		{"use-in-the-block-of-the-value", `let total = 0; for k in 0..n { let a: Blk = make(8); let h: usize = a.h; raw_push(h, "x"); total += raw_take(h).len(); } return total;`, false},
	}
	bin := buildSelfHostCLI(t).bin
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			source := decls + "function work(n: i32): i32 { " + tc.body + " }\nimport \"std/process\";\nfunction main(): i32 { return work(process.arguments().len()); }\n"
			if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(bin, "-check", src, stdlib).CombinedOutput()
			has := strings.Contains(string(out), "error[E112]")
			if has != tc.reject || !tc.reject && err != nil {
				t.Errorf("reject = %v, want %v (%v)\n%s", has, tc.reject, err, out)
			}
		})
	}
}
