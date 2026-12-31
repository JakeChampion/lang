package checker

import (
	"strings"
	"testing"
)

const discardedResultHead = "struct S { n: i32 }\nfunction (s: S) go(): Result[i32, string] { return Ok(s.n); }\nfunction f(): Result[i32, string] { return Ok(1); }\nfunction opt(): Option[i32] { return Some(1); }\nfunction main(): i32 {\n  let s = S { n: 1 };\n  "

func TestDiscardedResultIsE111(t *testing.T) {
	for name, line := range map[string]string{
		"call":           "f();",
		"method-call":    "s.go();",
		"call-in-branch": "if s.n > 0 { f(); }",
		"call-in-loop":   "for i in 0..2 { f(); }",
		"call-in-lambda": "let g = () => { f(); return 1; }; print(g());",
	} {
		t.Run(name, func(t *testing.T) {
			errs := checkErrors(t, discardedResultHead+line+"\n  return 0;\n}\n")
			if len(errs) != 1 || errs[0].ErrCode != "E111" {
				t.Fatalf("got %v, want one E111", errs)
			}
			if !strings.Contains(errs[0].Msg, "the `Result` of this call is unused, so its error is lost") {
				t.Errorf("got %q", errs[0].Msg)
			}
		})
	}
}

func TestUsedOrDeferredResultIsAccepted(t *testing.T) {
	for name, line := range map[string]string{
		"underscore":   "let _ = f();",
		"bound":        "let r = f(); match r { Ok(v) => { print(v); }, Err(e) => { print(e); } }",
		"defer":        "defer f();",
		"errdefer":     "errdefer s.go();",
		"block-value":  "let r = { f() }; match r { Ok(v) => { print(v); }, Err(e) => { print(e); } }",
		"lambda-value": "let g = () => f(); let _ = g();",
		"option":       "opt();",
	} {
		t.Run(name, func(t *testing.T) {
			if errs := checkErrors(t, discardedResultHead+line+"\n  return 0;\n}\n"); len(errs) != 0 {
				t.Fatalf("got %v, want no error", errs)
			}
		})
	}
}
