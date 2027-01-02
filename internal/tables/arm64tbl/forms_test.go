package arm64tbl

import (
	"strings"
	"testing"
)

// Each instruction of the vocabulary must have one entry in Forms, because the
// assembler refuses a line that no form fits.
func TestEachMnemonicHasForms(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range Forms {
		if len(g.Forms) == 0 {
			t.Errorf("%q has no form", g.Mnemonics)
		}
		for _, m := range strings.Fields(g.Mnemonics) {
			if seen[m] {
				t.Errorf("%s has two entries", m)
			}
			seen[m] = true
		}
	}
	known := map[string]bool{}
	for _, f := range Scalar {
		for _, o := range f.Ops {
			known[o.Mnemonic] = true
		}
	}
	for _, v := range VecTables {
		for _, o := range v.Ops {
			known[o.Mnemonic] = true
		}
	}
	for m := range known {
		if !seen[m] {
			t.Errorf("%s has no entry", m)
		}
	}
	for m := range seen {
		if !known[m] {
			t.Errorf("%s is not in the vocabulary", m)
		}
	}
}
