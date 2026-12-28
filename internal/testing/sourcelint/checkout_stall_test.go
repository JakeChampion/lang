package sourcelint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A fetch with no low-speed limit waits for a silent server until the time
// limit of the job.
func TestCheckoutStopsAStalledFetch(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		if !strings.Contains(src, "uses: actions/checkout@") {
			continue
		}
		seen++
		env, _ := topLevelBlock(src, "env")
		for _, name := range []string{"GIT_HTTP_LOW_SPEED_LIMIT:", "GIT_HTTP_LOW_SPEED_TIME:"} {
			if !strings.Contains(env, name) {
				t.Errorf("%s uses actions/checkout and its top-level env has no %s", filepath.Base(file), name)
			}
		}
	}
	if seen < 20 {
		t.Fatalf("only %d workflows use actions/checkout; did the pattern change?", seen)
	}
}
