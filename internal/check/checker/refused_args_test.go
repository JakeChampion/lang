package checker

import "testing"

// An argument that a destination refuses has one error, which names the type
// that the destination gives each type parameter.
func TestRefusedArgumentNamesEachTypeArgument(t *testing.T) {
	const before = "function tid[A, B](p: (A, B)): (A, B) { return p; }\n" +
		"function same[A, B](x: (A, B), y: (A, B)): (A, B) { return y; }\n" +
		"function two[A, B](x: A, y: B): (A, B) { return (x, y); }\n" +
		"function main(): i32 {\n  let w: (u8, i64) = "
	for _, tc := range []struct {
		call string
		want []string
	}{
		{"tid((1, 2.5))", []string{`argument 1 to "tid": expected (u8, i64), got (u8, f64)`}},
		{"tid((1.5, 2.5))", []string{`argument 1 to "tid": expected (u8, i64), got (f64, f64)`}},
		{"same((1, 2.5), (1.5, 2))", []string{
			`argument 1 to "same": expected (u8, i64), got (u8, f64)`,
			`argument 2 to "same": expected (u8, i64), got (f64, i64)`,
		}},
		{"two(1.5, 2.5)", []string{
			`argument 1 to "two": expected u8, got f64`,
			`argument 2 to "two": expected i64, got f64`,
		}},
	} {
		t.Run(tc.call, func(t *testing.T) {
			errs := checkErrors(t, before+tc.call+";\n  return 0;\n}\n")
			if len(errs) != len(tc.want) {
				t.Fatalf("got %d errors %v, want %d", len(errs), errs, len(tc.want))
			}
			for i, want := range tc.want {
				if errs[i].Code() != "E038" || errs[i].Msg != want {
					t.Errorf("error %d: got %s %q, want E038 %q", i, errs[i].Code(), errs[i].Msg, want)
				}
			}
		})
	}
}
