package checker

import (
	"slices"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

func unboundEnumArg(t ast.Type) bool {
	_, ok := t.(ast.UnboundType)
	return ok
}

// holdsUnboundEnumArg is true when t holds an enum argument that no
// argument has bound, such as the error type of `Ok(1 as u8)`.
func holdsUnboundEnumArg(t ast.Type) bool {
	switch x := t.(type) {
	case ast.UnboundType:
		return true
	case ast.EnumType:
		return slices.ContainsFunc(x.Args, holdsUnboundEnumArg)
	case ast.StructType:
		return slices.ContainsFunc(x.Args, holdsUnboundEnumArg)
	case ast.TupleType:
		return slices.ContainsFunc(x.Elems, holdsUnboundEnumArg)
	case ast.ArrayType:
		return holdsUnboundEnumArg(x.Elem)
	case ast.SliceType:
		return holdsUnboundEnumArg(x.Elem)
	}
	return false
}

func mergeEnumInference(a, b ast.EnumType) (ast.EnumType, bool) {
	if a.Name != b.Name {
		return ast.EnumType{}, false
	}
	if len(a.Args) == 0 {
		return b, true
	}
	if len(b.Args) == 0 {
		return a, true
	}
	if len(a.Args) != len(b.Args) {
		return ast.EnumType{}, false
	}
	args := make([]ast.Type, len(a.Args))
	for i, x := range a.Args {
		y := b.Args[i]
		switch {
		case unboundEnumArg(x):
			args[i] = y
		case unboundEnumArg(y):
			args[i] = x
		default:
			args[i] = unifyIfArms(x, y)
			if args[i] == nil {
				return ast.EnumType{}, false
			}
		}
	}
	return ast.EnumType{Name: a.Name, Args: args}, true
}
