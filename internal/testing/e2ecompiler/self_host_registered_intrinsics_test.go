package e2ecompiler

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// checkerNameList returns the names of the const string list `list` in
// compiler/checker.fern.
func checkerNameList(t *testing.T, list string) []string {
	t.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("compiler", "checker.fern"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	start := strings.Index(text, "\nconst "+list+": string[] = [\n")
	if start < 0 {
		t.Fatalf("compiler/checker.fern has no %s", list)
	}
	body := text[start:]
	body = body[:strings.Index(body, "\n];\n")]
	var names []string
	for _, m := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(body, -1) {
		names = append(names, m[1])
	}
	if len(names) < 100 {
		t.Fatalf("found %d names in %s, want the whole list", len(names), list)
	}
	return names
}

// checker.is_registered_intrinsic skips the list for a name without the
// "__" prefix, so every name in REGISTERED_INTRINSICS must carry it.
func TestSelfHostRegisteredIntrinsicsStartWithUnderscores(t *testing.T) {
	for _, name := range checkerNameList(t, "REGISTERED_INTRINSICS") {
		if !strings.HasPrefix(name, "__") {
			t.Errorf("intrinsic %q does not start with __", name)
		}
	}
}

// util.sorted_has finds a name by binary search, so the names of each list
// it reads must be in byte order, each name once.
func TestSelfHostIntrinsicListsSorted(t *testing.T) {
	for _, list := range []string{"REGISTERED_INTRINSICS", "UNSAFE_INTRINSICS"} {
		names := checkerNameList(t, list)
		for i := 1; i < len(names); i++ {
			if names[i-1] >= names[i] {
				t.Errorf("%s: %q is not after %q in byte order", list, names[i], names[i-1])
			}
		}
	}
}
