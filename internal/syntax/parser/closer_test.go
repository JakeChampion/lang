package parser

import "testing"

// A missing closer is an error where it is missing. After a fault in a
// statement, the parse skips the blocks that the statement opened, so the
// fault does not close the function too early.
func TestMissingClosers(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{"match-arm-pattern", "function main(): i32 { match ((1, 2)) { (a, b => a, }; return 0; })\n",
			[]string{`1:47: expected ")", got "=>"`, `1:67: expected "function", got ")"`}},
		{"let-match-arm", "function main(): i32 {\n  let y = match (1) {\n    1 => 2 ;\n    _ => 3,\n  };\n  return y;\n}\n",
			[]string{`3:12: expected "}", got ";"`}},
		{"record-variant-colon", "enum E { A { x i32 } }\nfunction main(): i32 { return 0; }\n",
			[]string{`1:16: expected ":", got "i32"`}},
		{"record-variant-no-fields", "enum E { A { } }\nfunction main(): i32 { return 0; }\n",
			[]string{`1:10: named-field variant A must declare at least one field`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { wantFaults(t, tc.src, tc.want) })
	}
}
