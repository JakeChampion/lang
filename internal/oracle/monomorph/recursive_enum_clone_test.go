package monomorph_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/pkg/modload"
)

// The check of the program after monomorph sees a clone of a recursive
// generic enum for each instance (#20570).
func TestRecursiveGenericEnumCloneInRecheck(t *testing.T) {
	const chain = "import \"std/string\";\n" +
		"enum Chain[T] { Cons(T, Chain[T]), Nil }\n" +
		"function count(l: Chain[WANT]): i32 { match (l) { Chain.Cons(v, rest) => { return 1 + count(rest); }, Chain.Nil => { return 0; } } }\n" +
		"function main(): i32 { let l: Chain[GOT] = Chain.Cons(VALUE, Chain.Nil); let m: Chain[WANT] = Chain.Nil; return count(l) + count(m); }\n"
	for _, tc := range []struct {
		name, want, got, value, err string
	}{
		{"qualified-pattern", "i32", "i32", "3", ""},
		{"string-lends-to-str", "str", "string", "\"x\".to_owned()", ""},
		{"str-does-not-own", "string", "str", "\"x\"", "expected Chain[string], got Chain[str]"},
		{"no-widening-of-an-argument", "i64", "i32", "3", "expected Chain[i64], got Chain[i32]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.NewReplacer("WANT", tc.want, "GOT", tc.got, "VALUE", tc.value).Replace(chain)
			path := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			prog, _, err := modload.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			info, err := checker.Check(prog)
			if err == nil {
				err = monomorph.Run(prog, info)
			}
			if tc.err == "" && err != nil {
				t.Fatalf("want no error, got:\n%v", err)
			}
			if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
				t.Fatalf("want %q, got:\n%v", tc.err, err)
			}
		})
	}
}
