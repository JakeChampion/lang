package sourcelint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A fetch of 300 MB from a slow server can take all the time of the job. The
// usual rate is more than 6 MB a second, and the slow rates seen in CI were
// less than 0.5 MB a second.
func TestCheckoutStopsASlowFetch(t *testing.T) {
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
		for _, name := range []string{"GIT_HTTP_LOW_SPEED_LIMIT: 1000000\n", "GIT_HTTP_LOW_SPEED_TIME: 60\n"} {
			if !strings.Contains(env+"\n", name) {
				t.Errorf("%s uses actions/checkout and its top-level env has no %q", filepath.Base(file), name)
			}
		}
	}
	if seen < 20 {
		t.Fatalf("only %d workflows use actions/checkout; did the pattern change?", seen)
	}
}
