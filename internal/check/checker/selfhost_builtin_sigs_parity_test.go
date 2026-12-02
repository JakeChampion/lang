package checker

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestSelfHostBuiltinSigsMatch(t *testing.T) {
	native := nativeBuiltinSigRows(t)
	selfHost := selfHostBuiltinSigRows(t)
	var missing, extra []string
	for name, row := range native {
		if got, ok := selfHost[name]; !ok || got != row {
			missing = append(missing, row)
		}
	}
	for name, row := range selfHost {
		if _, ok := native[name]; !ok {
			extra = append(extra, row)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 {
		t.Errorf("%d native builtin signature(s) compiler/builtinsigs.fern's BUILTIN_SIGS "+
			"lacks or spells differently; the rows native renders are:\n  %s,",
			len(missing), strings.Join(missing, ",\n  "))
	}
	if len(extra) > 0 {
		t.Errorf("%d BUILTIN_SIGS row(s) for a name native does not register: %s",
			len(extra), strings.Join(extra, "; "))
	}
}

func nativeBuiltinSigRows(t *testing.T) map[string]string {
	t.Helper()
	prog, err := parser.Parse(`function main(): i32 { return 0; }`)
	if err != nil {
		t.Fatalf("parse probe: %v", err)
	}
	info, err := Check(prog)
	if err != nil {
		t.Fatalf("check probe: %v", err)
	}
	names := nativeBuiltinNames(t)
	for name, sig := range info.FuncSigs {
		if strings.HasPrefix(name, "__method_") && !sigNamesTypeParam(sig) || strings.HasPrefix(name, "__c_call") || isScalarBuiltinMethod(name) {
			names = append(names, name)
		}
	}
	out := map[string]string{}
	for _, name := range names {
		sig := info.FuncSigs[name]
		var ps []string
		for _, p := range sig.Params {
			ps = append(ps, sigSpelling(p))
		}
		out[name] = builtinSigRow(name, ps, sigSpelling(sig.Result))
	}
	return out
}

func sigNamesTypeParam(sig *ast.FuncType) bool {
	found := false
	var walk func(ast.Type)
	walk = func(t ast.Type) {
		switch x := t.(type) {
		case ast.ParamType:
			found = true
		case ast.ArrayType:
			walk(x.Elem)
		case ast.SliceType:
			walk(x.Elem)
		case ast.StructType:
			for _, a := range x.Args {
				walk(a)
			}
		case ast.EnumType:
			for _, a := range x.Args {
				walk(a)
			}
		case ast.TupleType:
			for _, e := range x.Elems {
				walk(e)
			}
		}
	}
	for _, p := range sig.Params {
		walk(p)
	}
	if sig.Result != nil {
		walk(sig.Result)
	}
	return found
}

func sigSpelling(t ast.Type) string {
	if t == nil {
		return "void"
	}
	return t.String()
}

// builtinSigRow spells a row of BUILTIN_SIGS as compiler/builtinsigs.fern writes it.
func builtinSigRow(name string, params []string, result string) string {
	quoted := make([]string, len(params))
	for i, p := range params {
		quoted[i] = `"` + p + `"`
	}
	return `BuiltinSig { name: "` + name + `", params: [` + strings.Join(quoted, ", ") + `], result: "` + result + `" }`
}

var (
	selfHostBuiltinSigsRE = regexp.MustCompile(
		`(?s)const BUILTIN_SIGS: BuiltinSig\[\] = \[\n(.*?)\n\];`)
	sigRowRE   = regexp.MustCompile(`BuiltinSig \{ name: "([^"]*)", params: \[(.*?)\], result: "([^"]*)" \}`)
	sigParamRE = regexp.MustCompile(`"([^"]*)"`)
)

// selfHostBuiltinSigList reads BUILTIN_SIGS in source order: the names, and
// each row as builtinSigRow spells it.
func selfHostBuiltinSigList(t *testing.T) (names, rows []string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "builtinsigs.fern"))
	if err != nil {
		t.Fatalf("read self-host builtinsigs.fern: %v", err)
	}
	m := selfHostBuiltinSigsRE.FindStringSubmatch(string(b))
	if m == nil {
		t.Fatal("cannot find BUILTIN_SIGS in compiler/builtinsigs.fern — " +
			"the pattern no longer matches, so this test proves nothing")
	}
	lines := strings.Split(m[1], "\n")
	for _, line := range lines {
		q := sigRowRE.FindStringSubmatch(line)
		if q == nil {
			t.Fatalf("BUILTIN_SIGS row %q does not match the row pattern", line)
		}
		var ps []string
		for _, p := range sigParamRE.FindAllStringSubmatch(q[2], -1) {
			ps = append(ps, p[1])
		}
		names = append(names, q[1])
		rows = append(rows, builtinSigRow(q[1], ps, q[3]))
	}
	if len(rows) < 100 {
		t.Fatalf("BUILTIN_SIGS parsed to %d rows; the pattern no longer matches", len(rows))
	}
	return names, rows
}

func selfHostBuiltinSigRows(t *testing.T) map[string]string {
	t.Helper()
	names, rows := selfHostBuiltinSigList(t)
	out := map[string]string{}
	for i, name := range names {
		out[name] = rows[i]
	}
	return out
}

// builtin_index binary-searches the rows by name, so the table must stay in
// byte order. A row out of place hides every neighbour the search steps over.
func TestSelfHostBuiltinSigsSorted(t *testing.T) {
	names, _ := selfHostBuiltinSigList(t)
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Errorf("BUILTIN_SIGS row %q sorts before its predecessor %q; builtin_index's binary search needs byte order", names[i], names[i-1])
		}
	}
}
