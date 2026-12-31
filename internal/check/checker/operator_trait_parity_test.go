package checker

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// fernFunctionBody returns the body of the function that starts with head.
func fernFunctionBody(t *testing.T, src, head string) string {
	t.Helper()
	at := strings.Index(src, head)
	if at < 0 {
		t.Fatalf("no function starts with %q", head)
	}
	body := src[at+len(head):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		t.Fatalf("%q has no closing brace", head)
	}
	return body[:end]
}

// arithOpMethod and arithOpTrait, and operator_method and operator_trait in
// compiler/ast.fern, give each checker the method and the core/ops trait of
// an operator.
func TestOperatorTraitsMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "ast.fern"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)

	spelling := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^\s*([A-Za-z]+) => "([^"]+)",$`).
		FindAllStringSubmatch(fernFunctionBody(t, src, "pub function binary_text(op: Operator): string {\n"), -1) {
		spelling[m[1]] = m[2]
	}

	body := fernFunctionBody(t, src, "pub function operator_method(op: Operator): string {\n")
	arm := regexp.MustCompile(`(?m)^\s*([A-Za-z]+) => "([a-z]+)",$`)
	methods := map[string]string{}
	for _, m := range arm.FindAllStringSubmatch(body, -1) {
		op, ok := spelling[m[1]]
		if !ok {
			t.Fatalf("binary_text gives no spelling for %s", m[1])
		}
		if _, dup := methods[op]; dup {
			t.Errorf("operator_method names %q two times", op)
		}
		methods[op] = m[2]
	}
	if n := strings.Count(body, " => "); n != len(methods)+1 {
		t.Fatalf("operator_method has %d arms, but this test reads %d and the default", n, len(methods))
	}
	if !maps.Equal(methods, arithOpMethod) {
		t.Errorf("operator_method gives %v, arithOpMethod gives %v", methods, arithOpMethod)
	}

	body = fernFunctionBody(t, src, "pub function operator_trait(method: string): string {\n")
	list := regexp.MustCompile(`let (methods|traits): string\[\] = \[([^\]]*)\];`)
	quoted := regexp.MustCompile(`"([A-Za-z]+)"`)
	cols := map[string][]string{}
	for _, m := range list.FindAllStringSubmatch(body, -1) {
		for _, q := range quoted.FindAllStringSubmatch(m[2], -1) {
			cols[m[1]] = append(cols[m[1]], q[1])
		}
	}
	if len(cols["methods"]) == 0 || len(cols["methods"]) != len(cols["traits"]) {
		t.Fatalf("operator_trait: cannot pair %d methods with %d traits", len(cols["methods"]), len(cols["traits"]))
	}
	traits := map[string]string{}
	for i, method := range cols["methods"] {
		if _, dup := traits[method]; dup {
			t.Errorf("operator_trait names %q two times", method)
		}
		traits[method] = cols["traits"][i]
	}
	if !maps.Equal(traits, arithOpTrait) {
		t.Errorf("operator_trait gives %v, arithOpTrait gives %v", traits, arithOpTrait)
	}
}
