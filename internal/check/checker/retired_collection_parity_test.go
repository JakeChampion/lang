package checker

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// retiredCollectionSpellings and retired_collection_spelling in
// compiler/checker.fern are one table: a spelling that only one of them
// retires gets a fix in one checker and a plain E001 or E004 in the other.
func TestRetiredCollectionSpellingsMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "checker.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	const head = "function retired_collection_spelling(ns: string, method: string): string {\n"
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatal("compiler/checker.fern has no retired_collection_spelling")
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatal("retired_collection_spelling has no closing brace")
	}
	body = body[:end]
	arm := regexp.MustCompile(`if \(ns == "([A-Za-z]+)" && ([^{]+)\) \{\n\s*return "([a-z_]+)";\n\s*\}`)
	method := regexp.MustCompile(`^method == "([a-z_]+)"$`)
	got := map[string]string{}
	arms := arm.FindAllStringSubmatch(body, -1)
	for _, m := range arms {
		tests := strings.TrimSuffix(strings.TrimPrefix(m[2], "("), ")")
		for _, test := range strings.Split(tests, " || ") {
			mm := method.FindStringSubmatch(strings.TrimSpace(test))
			if mm == nil {
				t.Fatalf("retired_collection_spelling: cannot read the test %q", test)
			}
			key := m[1] + "." + mm[1]
			if _, dup := got[key]; dup {
				t.Errorf("retired_collection_spelling names %s two times", key)
			}
			got[key] = m[3]
		}
	}
	if len(arms) == 0 {
		t.Fatal("retired_collection_spelling has no `if (ns == ...) { return ...; }` arm")
	}
	if n := strings.Count(body, "if (ns =="); n != len(arms) {
		t.Fatalf("retired_collection_spelling has %d tests of the namespace, but this test reads %d arms", n, len(arms))
	}
	if !maps.Equal(got, retiredCollectionSpellings) {
		for key, want := range retiredCollectionSpellings {
			if got[key] != want {
				t.Errorf("%s: the compiler gives %q, the Go checker %q", key, got[key], want)
			}
		}
		for key, repl := range got {
			if _, ok := retiredCollectionSpellings[key]; !ok {
				t.Errorf("%s: the compiler gives %q, the Go checker has no row", key, repl)
			}
		}
	}
}
