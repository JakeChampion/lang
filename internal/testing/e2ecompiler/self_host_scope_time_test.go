package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The time to check a function with N locals must grow with N. A body that
// binds a local can share the scope of the function, so the bind must not copy
// all the locals. The literal pass must not give a type to all the locals for
// each literal that it reads.
func TestSelfHostScopesOfOneFunctionCheckInLinearTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	for _, tc := range []struct{ name, item string }{
		{"if let", "let o%[1]d = Some(k + %[1]d); if let Some(x) = o%[1]d { t = t ^ x; }"},
		{"if and else", "let p%[1]d = k; if k > %[1]d { let z = k; t = t ^ z; } else { let y = k; t = t ^ y; }"},
		{"match", "let p%[1]d = k; match k { 1 => { let z = k; t = t ^ z; }, _ => { let y = k; t = t ^ y; } }"},
		{"value block", "let b%[1]d = { let z = k + %[1]d; z ^ 2 }; t = t ^ b%[1]d;"},
		{"value of a match", "let p%[1]d = match Some(k) { Some(x) => x, None => 2 }; t = t ^ p%[1]d;"},
		{"value of an if, an array literal", "let b%[1]d = if k > %[1]d { [1] } else { [2, 3] }; t = t ^ b%[1]d.len();"},
		{"tuple literal", "let (a%[1]d, b%[1]d) = (k, %[1]d); t = t ^ a%[1]d ^ b%[1]d;"},
		{"array literal", "let a%[1]d = [%[1]d, 2]; t = t ^ a%[1]d[k %% 2];"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const items = 1000
			dir := t.TempDir()
			var paths []string
			for i, n := range []int{0, items, 4 * items} {
				var b strings.Builder
				b.WriteString("import \"std/process\";\n\nfunction main(): i32 {\n  let k = process.arguments().len();\n  let t = 0;\n")
				for j := range n {
					fmt.Fprintf(&b, "  "+tc.item+"\n", j)
				}
				b.WriteString("  return t % 7;\n}\n")
				path := filepath.Join(dir, fmt.Sprintf("p%d.fern", i))
				if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
					t.Fatal(err)
				}
				paths = append(paths, path)
			}
			base, short, long, over := growthTimes(8, func(i int) time.Duration {
				return compilerTime(t, cli, "-check", paths[i], stdlib)
			})
			t.Logf("no items: %v, %d items: +%v, %d items: +%v", base, items, short, 4*items, long)
			if over {
				t.Errorf("%d items take %v and %d items take %v: the time grows faster than the count", items, short, 4*items, long)
			}
		})
	}
}
