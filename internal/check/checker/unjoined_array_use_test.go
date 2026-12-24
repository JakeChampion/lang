package checker

import (
	"strings"
	"testing"
)

// An array literal whose elements do not join has the E034. A use of its
// local that has no fault of its own adds no diagnostic (#20926).
func TestUseOfAnUnjoinedArrayAddsNoDiagnostic(t *testing.T) {
	head := `function main(): i32 { let owned = [1]; let borrowed: [i32] = owned[:]; `
	for _, body := range []string{
		`let rows = [([], 0), (borrowed, 1)]; let n = rows.len();`,
		`let rows = [([], 0), (borrowed, 1)]; for r in rows { print(r.1); }`,
		`let rows = [([], 0), (borrowed, 1)]; let n = rows[0].0.len();`,
		`let rows = [([], 0), (borrowed, 1)]; let r = rows.append(([], 2));`,
		`let rows = [[], borrowed]; let n = rows.len();`,
		`let rows = [Some([]), Some(borrowed)]; let n = rows.len();`,
		`let rows = [Ok([]), Ok(borrowed)]; let n = rows.len();`,
	} {
		err := checkSource(t, head+body+` return 0; }`)
		if err == nil || !strings.Contains(err.Error(), "array element: expected") {
			t.Errorf("%s: want the E034 of the array, got: %v", body, err)
			continue
		}
		for _, text := range []string{"no method", "empty array literal", "argument 1"} {
			if strings.Contains(err.Error(), text) {
				t.Errorf("%s: the use must add no %q diagnostic, got: %v", body, text, err)
			}
		}
	}
	// A method that no array has is a fault of the use.
	err := checkSource(t, head+`let rows = [([], 0), (borrowed, 1)]; let n = rows.nope();`+` return 0; }`)
	if err == nil || !strings.Contains(err.Error(), `no method "nope"`) {
		t.Errorf("an unknown method must keep its E043, got: %v", err)
	}
	// An empty array literal that is the receiver keeps its E020.
	err = checkSource(t, `function main(): i32 { let n = ([], 1).0.len(); return 0; }`)
	if err == nil || !strings.Contains(err.Error(), "empty array literal needs a type annotation") {
		t.Errorf("a literal receiver must keep its E020, got: %v", err)
	}
}
