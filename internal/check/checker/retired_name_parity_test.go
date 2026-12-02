package checker

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// retiredNames and retired_name in compiler/checker.fern are one table: a
// builtin that only one of them retires gets a fix in one checker and a
// plain E001 in the other.
func TestRetiredNamesMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "checker.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	const head = "function retired_name(name: string): RetiredName {\n"
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatal("compiler/checker.fern has no retired_name")
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatal("retired_name has no closing brace")
	}
	body = body[:end]
	str := `("(?:[^"\\]|\\.)*")`
	arm := regexp.MustCompile(`if \(name == ` + str + `\) \{\n\s*return RetiredName \{ to: ` + str + `, note: ` + str + ` \};\n\s*\}`)
	unquote := func(q string) string {
		s, err := strconv.Unquote(q)
		if err != nil {
			t.Fatalf("retired_name: %s: %v", q, err)
		}
		return s
	}
	got := map[string]retiredName{}
	for _, m := range arm.FindAllStringSubmatch(body, -1) {
		name := unquote(m[1])
		if _, dup := got[name]; dup {
			t.Errorf("retired_name names %q two times", name)
		}
		got[name] = retiredName{unquote(m[2]), unquote(m[3])}
	}
	if len(got) == 0 {
		t.Fatal("retired_name has no `if (name == ...) { return RetiredName { ... }; }` arm")
	}
	if n := strings.Count(body, "if (name =="); n != len(got) {
		t.Fatalf("retired_name has %d tests of the name, but this test reads %d arms", n, len(got))
	}
	if !maps.Equal(got, retiredNames) {
		for name, want := range retiredNames {
			if got[name] != want {
				t.Errorf("%s: the compiler gives %+v, the Go checker %+v", name, got[name], want)
			}
		}
		for name, r := range got {
			if _, ok := retiredNames[name]; !ok {
				t.Errorf("%s: the compiler gives %+v, the Go checker has no row", name, r)
			}
		}
	}
}
