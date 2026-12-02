package checker

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The scalar types, the intrinsics of @norc and the named interrupt slots are
// the same in both checkers.
func TestNoRCListsMatchSelfHost(t *testing.T) {
	b, err := os.ReadFile("../../../compiler/norc.fern")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, c := range []struct {
		fns  []string
		want map[string]bool
	}{
		{[]string{"scalar"}, noRCScalars},
		{[]string{"intrinsics"}, noRCIntrinsics},
		{[]string{"arm64_slots", "x86_exceptions"}, interruptSlots},
	} {
		got := map[string]bool{}
		for _, fn := range c.fns {
			body := regexp.MustCompile(`(?s)\n(?:pub )?function ` + fn + `\([^)]*\): [a-z\[\]]+ \{(.*?)\n\}`).FindStringSubmatch(src)
			if body == nil {
				t.Fatalf("no %s() in compiler/norc.fern; the extraction pattern has gone stale", fn)
			}
			for _, m := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(body[1], -1) {
				if m[1] != "" {
					got[m[1]] = true
				}
			}
		}
		name := strings.Join(c.fns, "+")
		if len(got) != len(c.want) {
			t.Errorf("%s: %d names in the self-host, %d here", name, len(got), len(c.want))
		}
		for k := range c.want {
			if !got[k] {
				t.Errorf("%s: %q is here but not in the self-host", name, k)
			}
		}
	}
}
