package e2ecompiler

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const enumKeysDriver = `import "../ast";
import "../astpasses";
import "../checker";
import "./rundriver";

function main(): i32 {
    let m: ast.Module = astpasses.module_with_builtins(checker.annotate_module(rundriver.parse_stdin("enum_keys")));
    for e in m.enums { print(e.name + "|" + e.instance + "\n"); }
    return 0;
}
`

func TestSelfHostGenericEnumTupleKey(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := writeSelfHostAsmProject(t)
	if err := os.WriteFile(filepath.Join(dir, "drivers", "enum_keys.fern"), []byte(enumKeysDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	driver := buildSelfHostBin(t, gcc, dir, "drivers/enum_keys.fern", "enum_keys")

	const decl = "enum Opt[T] { Sm(T), Nn }\n"
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"annotated", `function main(): i32 { let o: Opt[(i32, i32)] = Sm((3, 4)); match (o) { Sm(p) => { return p.0; }, Nn => { return 0; } } }`,
			[]string{"Opt|", "Opt__tup__i32__i32__put|Opt[(i32,i32)]"}},
		{"inferred", `function main(): i32 { let o = Sm((3, 4)); match (o) { Sm(p) => { return p.1; }, Nn => { return 0; } } }`,
			[]string{"Opt|", "Opt__tup__i32__i32__put|Opt[(i32,i32)]"}},
		{"nested-and-array", `function main(): i32 { let o: Opt[(i32[], (i32, string))] = Nn; match (o) { Sm(p) => { return 1; }, Nn => { return 0; } } }`,
			[]string{"Opt|", "Opt__tup__arr__i32__tup__i32__string__put__put|Opt[(i32[],(i32,string))]"}},
		{"simple-and-tuple", `function main(): i32 { let a: Opt[i32] = Sm(3); let b: Opt[(i32, i32)] = Nn; match (a) { Sm(n) => { return n; }, Nn => { return 0; } } }`,
			[]string{"Opt|", "Opt__i32|Opt[i32]", "Opt__tup__i32__i32__put|Opt[(i32,i32)]"}},
		{"tuple-of-a-generic-enum", `function main(): i32 { let o: Opt[(Opt[i32], i32)] = Nn; match (o) { Sm(p) => { return 1; }, Nn => { return 0; } } }`,
			[]string{"Opt|", "Opt__i32|Opt[i32]", "Opt__tup__Opt__i32__i32__put|Opt[(Opt[i32],i32)]"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := strings.ReplaceAll(string(runCapture(t, gcc, runner, driver, []byte(decl+tc.body))), " ", "")
			got := strings.Fields(out)
			sort.Strings(got)
			want := append([]string(nil), tc.want...)
			sort.Strings(want)
			if strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("enums after monomorphisation = %v, want %v", got, tc.want)
			}
		})
	}
}
