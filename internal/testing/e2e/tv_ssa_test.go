package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"github.com/jakechampion/lang/internal/testing/fernsmith"
	"github.com/jakechampion/lang/internal/testing/tv"
)

const tvSSASeeds = 32

// Z3 proves each change that the local passes of the machine SSA make to
// fernsmith programs.
func TestDifferential_TranslationValidationSSA(t *testing.T) {
	tv.Z3(t)
	dir := t.TempDir()
	var files []string
	for _, seed := range diffOracleWindow(t, tvSeeds(t, "FERN_TV_SSA_SEEDS", tvSSASeeds)) {
		src := filepath.Join(dir, fmt.Sprintf("seed_%d.fern", seed))
		if err := os.WriteFile(src, []byte(fernsmith.GenMain(seed)), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, src)
	}
	changes := e2eharness.SSAChanges(t, e2eharness.SelfHostCLI(t), files)
	if proved := e2eharness.ProveSSAChanges(t, changes); len(proved) == 0 {
		t.Error("no change is proved, so the test shows nothing")
	}
}
