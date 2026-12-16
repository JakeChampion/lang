package e2ecompiler

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func registeredIntrinsicNames(t *testing.T) []string {
	t.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("compiler", "checker.fern"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	start := strings.Index(text, "\nconst REGISTERED_INTRINSICS: string[] = [\n")
	if start < 0 {
		t.Fatal("compiler/checker.fern has no REGISTERED_INTRINSICS")
	}
	body := text[start:]
	body = body[:strings.Index(body, "\n];\n")]
	var names []string
	for _, m := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(body, -1) {
		names = append(names, m[1])
	}
	if len(names) < 100 {
		t.Fatalf("found %d names, want the whole list", len(names))
	}
	return names
}

// checker.is_registered_intrinsic skips the list for a name without the
// "__" prefix, so every name in REGISTERED_INTRINSICS must carry it.
func TestSelfHostRegisteredIntrinsicsStartWithUnderscores(t *testing.T) {
	for _, name := range registeredIntrinsicNames(t) {
		if !strings.HasPrefix(name, "__") {
			t.Errorf("intrinsic %q does not start with __", name)
		}
	}
}

// checker.registered_listed finds a name by binary search, so the names of
// REGISTERED_INTRINSICS must be in byte order, each name once.
func TestSelfHostRegisteredIntrinsicsSorted(t *testing.T) {
	names := registeredIntrinsicNames(t)
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Errorf("intrinsic %q is not after %q in byte order", names[i], names[i-1])
		}
	}
}
