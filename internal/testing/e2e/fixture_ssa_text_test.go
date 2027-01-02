package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/ssatext"
)

// The text that the SSA emitters write for each fixture agrees with its SSA,
// on the two native targets.
func TestFernFixturesSelfHostSSAText(t *testing.T) {
	requireSelfHostFixtureLeg(t)
	for _, tg := range []struct {
		target, backend string
		isa             *ssatext.ISA
	}{
		{"x86-64-linux", "x86_64", ssatext.X86},
		{"arm64-linux", "arm64", ssatext.ARM64},
	} {
		t.Run(tg.target, func(t *testing.T) {
			runSelfHostFixtureLeg(t, selfHostLeg{
				backend: tg.backend,
				check: func(t *testing.T, fernBin, stdlibRoot string, f *fixtureSpec, failf failFunc) {
					t.Parallel()
					asmPath := filepath.Join(t.TempDir(), "prog.s")
					cmd := fixtureCompile(fernBin, "-target", tg.target, "-emit", "asm", "-o", asmPath, f.mainPath, stdlibRoot)
					cmd.Env = append(os.Environ(), ssatext.Notes)
					if out, err := cmd.CombinedOutput(); err != nil {
						failf("self-host compile failed: %v\n%s", err, out)
						return
					}
					checkSSAText(t, asmPath, tg.isa, f.mainPath, failf)
				},
			})
		})
	}
}
