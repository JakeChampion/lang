package checker

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/constfold"
	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

// The const folder has its own list of the built-in variants with no payload.
// Each variant that the checker declares must fold in a const.
func TestBuiltinUnitVariantsFoldInAConst(t *testing.T) {
	for _, ed := range builtinEnumDecls() {
		for _, v := range ed.Variants {
			if len(v.Payloads) > 0 {
				continue
			}
			typ := ed.Name
			if len(ed.TypeParams) > 0 {
				typ += "[i32]"
			}
			t.Run(v.Name, func(t *testing.T) {
				prog, err := parser.Parse("const X: " + typ + " = " + v.Name + ";\n")
				if err != nil {
					t.Fatal(err)
				}
				if err := constfold.Fold(prog, nil); err != nil {
					t.Fatal(err)
				}
				if len(prog.FoldedConsts) != 1 {
					t.Fatalf("%d folded consts, want 1", len(prog.FoldedConsts))
				}
				if id, ok := prog.FoldedConsts[0].Value.(*ast.Ident); !ok || id.EnumName != ed.Name {
					t.Errorf("the initializer is %#v, want a variant of %s", prog.FoldedConsts[0].Value, ed.Name)
				}
			})
		}
	}
}
