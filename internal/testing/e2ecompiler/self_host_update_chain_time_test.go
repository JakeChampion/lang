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

// Each record in the chain is an update of the record before it. The
// ownership check must not walk the full chain again for each pair of names.
// With no kept answers, four times the links take 256 times the time.
func TestSelfHostUpdateChainChecksInPolynomialTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	for _, tc := range []struct{ name, field, value string }{
		{"a number", "i32", "i"},
		{"a string", "string", `"a"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := func(links int) time.Duration {
				var b strings.Builder
				fmt.Fprintf(&b, "struct W { j: i32, k: %s }\nfunction f(w0: W, i: i32): i32 {\n", tc.field)
				for i := range links {
					fmt.Fprintf(&b, "  let a%d: %s = %s;\n  let w%d = W { ...w%d, k: a%d };\n", i, tc.field, tc.value, i+1, i, i)
				}
				fmt.Fprintf(&b, "  w%d.j + i\n}\nfunction main(): i32 { f(W { j: 0, k: %s }, 0) }\n", links, strings.Replace(tc.value, "i", "0", 1))
				path := filepath.Join(t.TempDir(), "chain.fern")
				if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
					t.Fatal(err)
				}
				best := time.Duration(0)
				for range 3 {
					if took := compilerTime(t, cli, "-check", path, stdlib); best == 0 || took < best {
						best = took
					}
				}
				return best
			}
			short, long := check(40), check(160)
			if long > 40*short {
				t.Fatalf("a chain of 160 updates took %v and a chain of 40 took %v: more than 40 times the time", long, short)
			}
		})
	}
}
