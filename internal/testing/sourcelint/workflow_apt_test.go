package sourcelint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A bare install has no time limit, no retry and no cache of the .debs, so
// one unreachable mirror stops the job.
func TestWorkflowsInstallUbuntuPackagesWithTheSharedAction(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", ".github", "workflows", "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflow found: %v", err)
	}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			code, _, _ := strings.Cut(line, "#")
			if strings.Contains(code, "apt-get") {
				t.Errorf("%s:%d: `apt-get` in a workflow. Use .github/actions/apt-install.", filepath.Base(file), i+1)
			}
		}
	}
}
