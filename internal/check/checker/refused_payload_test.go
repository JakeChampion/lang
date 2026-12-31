package checker

import (
	"strings"
	"testing"
)

// An array literal that a payload refuses has its E036. It does not change
// the type argument that the destination gives (#22157).
func TestRefusedArrayPayloadGivesOnlyTheE036(t *testing.T) {
	const decl = "enum Two[A, B] { Both(A, B), Neither }\n"
	for _, tc := range []struct{ name, body, want string }{
		{"an array of strings", `let u: Two[i32[], i64] = Both(["a"], 1);`, "variant Both payload 0 type string[], expected i32[]"},
		{"an array of tuples", `let u: Two[i32[], i64] = Both([("a", "b")], 1);`, "variant Both payload 0 type (string, string)[], expected i32[]"},
		{"the second payload", `let u: Two[i64, bool[]] = Both(1, ["a"]);`, "variant Both payload 1 type string[], expected bool[]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errs := checkErrors(t, decl+"function main(): i32 { "+tc.body+" return 0; }")
			if len(errs) != 1 || errs[0].Code() != "E036" || !strings.Contains(errs[0].Error(), tc.want) {
				t.Errorf("got %v, want one E036 with %q", errs, tc.want)
			}
		})
	}
	for _, body := range []string{
		`let a: Two[i64[], i64] = Both([1, 2], 1);`,
		`let b = Both([1, 2], 3); let c: Two[i64[], u8] = b;`,
		`let d: Two[f64[], i64] = Both([1, 2.5], 1);`,
		`let g: Two[Option[i64][], i64] = Both([Some(1), None], 1);`,
	} {
		if err := checkSource(t, decl+"function main(): i32 { "+body+" return 0; }"); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
}
