package checker

import (
	"strings"
	"testing"
)

const constShapedHead = "const LIMIT: i32 = 5;\nenum Colour { RED, GREEN }\nstruct P { x: i32, y: i32 }\nfunction main(): i32 {\n  let x = Some(3);\n  let t = (1, 2);\n  let p = P { x: 1, y: 2 };\n  let n = 4;\n  let c = Colour.RED;\n  "

func TestConstShapedBinderIsE110(t *testing.T) {
	cases := []struct {
		name, line, binder, hint string
	}{
		{"variant-payload", "match (x) { Some(LIMTI) => {}, _ => {} }", "LIMTI", "LIMIT"},
		{"tuple-element", "match (t) { (LIMTI, 2) => {}, _ => {} }", "LIMTI", "LIMIT"},
		{"nested-tuple", "match (Some(t)) { Some((1, LIMTI)) => {}, _ => {} }", "LIMTI", "LIMIT"},
		{"struct-field", "match (p) { P { x: LIMTI, y: 2 } => {}, _ => {} }", "LIMTI", "LIMIT"},
		{"if-let", "if let Some(LIMTI) = x { print(\"a\"); }", "LIMTI", "LIMIT"},
		{"let-else", "let Some(LIMTI) = x else { return 1; };", "LIMTI", "LIMIT"},
		{"bare-arm", "match (n) { 1 => {}, LIMTI => {} }", "LIMTI", "LIMIT"},
		{"match-value", "let v = match (x) { Some(LIMTI) => 1, _ => 2 };", "LIMTI", "LIMIT"},
		{"no-near-const", "match (x) { Some(OTHER_NAME) => {}, _ => {} }", "OTHER_NAME", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := checkErrors(t, constShapedHead+tc.line+"\n  return 0;\n}\n")
			if len(errs) != 1 || errs[0].ErrCode != "E110" {
				t.Fatalf("got %v, want one E110", errs)
			}
			want := "pattern binds the new name `" + tc.binder + "` and matches every value: no const `" + tc.binder + "` is declared in this file"
			if tc.hint != "" {
				want += " — did you mean `" + tc.hint + "`?"
			}
			if !strings.HasSuffix(errs[0].Msg, want) {
				t.Errorf("got %q, want %q", errs[0].Msg, want)
			}
		})
	}
}

func TestBinderThatIsNotConstShapedIsAccepted(t *testing.T) {
	for name, line := range map[string]string{
		"const":               "match (x) { Some(LIMIT) => {}, _ => {} }",
		"lower-case-binder":   "match (x) { Some(v) => { print(v); }, None => {} }",
		"enum-variant":        "match (c) { RED => {}, GREEN => {} }",
		"one-letter":          "match (x) { Some(N) => { print(N); }, None => {} }",
		"mixed-case":          "match (x) { Some(Limit) => { print(Limit); }, None => {} }",
		"name-before-at":      "match (n) { LOW @ 1..=3 => { print(LOW); }, _ => {} }",
		"destructuring-let":   "let (AA, bb) = t; print(AA + bb);",
		"destructuring-for":   "for (CC, dd) in [(1, 2)] { print(CC + dd); }",
		"const-in-a-tuple":    "match (t) { (LIMIT, 2) => {}, _ => {} }",
		"const-as-a-bare-arm": "match (n) { LIMIT => {}, _ => {} }",
	} {
		t.Run(name, func(t *testing.T) {
			if errs := checkErrors(t, constShapedHead+line+"\n  return 0;\n}\n"); len(errs) != 0 {
				t.Errorf("got %v, want no error", errs)
			}
		})
	}
}
