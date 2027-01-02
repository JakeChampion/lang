package e2eharness

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
)

var stdlibOnlyWrapper = regexp.MustCompile(`^(\w+)\.(\w+) from "([\w/]+)"$`)

// StdlibAsProgram makes the source of a standard library module compile as a
// user program. Each call of a builtin that checker.StdlibOnlyBuiltins
// reserves becomes a call of the std function the table names, unless the
// module declares its own function of that name.
func StdlibAsProgram(t *testing.T, src string) string {
	t.Helper()
	imports := ""
	for builtin, wrapper := range checker.StdlibOnlyBuiltins {
		call := regexp.MustCompile(`(^|[^\w.])` + builtin + `\(`)
		if !call.MatchString(src) || strings.Contains(src, "function "+builtin+"(") {
			continue
		}
		m := stdlibOnlyWrapper.FindStringSubmatch(wrapper)
		if m == nil {
			t.Fatalf("builtin %q has no single std function (%s); replace its calls in the fixture", builtin, wrapper)
		}
		src = call.ReplaceAllString(src, "${1}"+m[1]+"."+m[2]+"(")
		line := "import \"" + m[3] + "\";\n"
		if !strings.Contains(src, line) && !strings.Contains(imports, line) {
			imports += line
		}
	}
	return imports + src
}
