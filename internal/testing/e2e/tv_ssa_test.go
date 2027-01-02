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

// Z3 proves each change that the passes of the machine SSA make to
// fernsmith programs.
func TestDifferential_TranslationValidationSSA(t *testing.T) {
	proveSeeds(t, "FERN_TV_SSA_SEEDS", e2eharness.SSAChanges)
}

// Z3 proves each change that the semantic passes make to fernsmith programs.
func TestDifferential_TranslationValidationSem(t *testing.T) {
	proveSeeds(t, "FERN_TV_SEM_SEEDS", e2eharness.SemChanges)
}

func proveSeeds(t *testing.T, seeds string, changesOf func(*testing.T, string, []string) []tv.SSAChange) {
	tv.Z3(t)
	dir := t.TempDir()
	var files []string
	for _, seed := range diffOracleWindow(t, tvSeeds(t, seeds, tvSSASeeds)) {
		src := filepath.Join(dir, fmt.Sprintf("seed_%d.fern", seed))
		if err := os.WriteFile(src, []byte(fernsmith.GenMain(seed)), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, src)
	}
	changes := changesOf(t, e2eharness.SelfHostCLI(t), files)
	if proved := e2eharness.ProveSSAChanges(t, changes); len(proved) == 0 {
		t.Error("no change is proved, so the test shows nothing")
	}
}
