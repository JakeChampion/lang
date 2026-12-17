package checker

import (
	"slices"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// holdsNoHandle reports a type that cannot hold a handle: a number, a
// boolean, a char, a string, a function, or an array, slice, tuple, option,
// result, struct or enum whose parts are all such types. Reader, Writer and
// Dir are handles, and so is a type with a method that consumes its
// receiver. A function cannot consume what it captures, so it cannot close
// a handle.
func (c *checker) holdsNoHandle(t ast.Type) bool {
	if c.handleFreeTypes == nil {
		return c.noHandleIn(t, nil, map[string]bool{})
	}
	var key handleTypeKey
	var args []ast.Type
	switch x := t.(type) {
	case ast.ArrayType:
		return c.holdsNoHandle(x.Elem)
	case ast.SliceType:
		return c.holdsNoHandle(x.Elem)
	case ast.TupleType:
		return !slices.ContainsFunc(x.Elems, func(t ast.Type) bool { return !c.holdsNoHandle(t) })
	case ast.StructType:
		key, args = handleTypeKey{name: x.Name}, x.Args
	case ast.EnumType:
		key, args = handleTypeKey{name: x.Name, enum: true}, x.Args
	default:
		return c.noHandleIn(t, nil, map[string]bool{})
	}
	for _, arg := range args {
		if !c.holdsNoHandle(arg) {
			return false
		}
	}
	if result, ok := c.handleFreeTypes[key]; ok {
		return result
	}
	// Cache only a complete root traversal. A recursive child can depend on
	// an ancestor whose remaining fields have not been checked yet.
	result := c.noHandleIn(t, nil, map[string]bool{})
	c.handleFreeTypes[key] = result
	return result
}

type handleTypeKey struct {
	name string
	enum bool
}

// structLitOwned says a struct literal owns what it holds: each
// field value is owned or holds no handle, and each field that the literal

// noHandleIn decides t inside a declaration whose type parameters in free
// stand for arguments that hold no handle. seen holds the declarations on
// the path, so a recursive type is decided by its other parts.
func (c *checker) noHandleIn(t ast.Type, free map[string]bool, seen map[string]bool) bool {
	switch x := t.(type) {
	case ast.NumberType, ast.FloatType, ast.BoolType, ast.VoidType, ast.StringType, ast.StrType, ast.CharType, ast.NeverType, ast.LanesType:
		return true
	case ast.ParamType:
		return free[x.Name]
	case *ast.FuncType:
		return true
	case ast.ArrayType:
		return c.noHandleIn(x.Elem, free, seen)
	case ast.SliceType:
		return c.noHandleIn(x.Elem, free, seen)
	case ast.TupleType:
		return c.allNoHandleIn(x.Elems, free, seen)
	case ast.EnumType:
		if !c.allNoHandleIn(x.Args, free, seen) {
			return false
		}
		if x.Name == "Option" || x.Name == "Result" {
			return true
		}
		ed, ok := c.info.Enums[x.Name]
		if !ok || c.consumingTypes[x.Name] {
			return false
		}
		if seen[x.Name] {
			return true
		}
		seen[x.Name] = true
		inner := paramSet(ed.TypeParams)
		for _, v := range ed.Variants {
			if !c.allNoHandleIn(v.Payloads, inner, seen) {
				return false
			}
		}
		return true
	case ast.StructType:
		sd, ok := c.info.Structs[x.Name]
		if !ok || builtinHandle(x.Name) || c.consumingTypes[x.Name] || !c.allNoHandleIn(x.Args, free, seen) {
			return false
		}
		if seen[x.Name] {
			return true
		}
		seen[x.Name] = true
		inner := paramSet(sd.TypeParams)
		for _, f := range sd.Fields {
			if !c.noHandleIn(f.Type, inner, seen) {
				return false
			}
		}
		return true
	}
	return false
}

func (c *checker) allNoHandleIn(ts []ast.Type, free map[string]bool, seen map[string]bool) bool {
	for _, t := range ts {
		if t == nil || !c.noHandleIn(t, free, seen) {
			return false
		}
	}
	return true
}

// fdHandleNames are the built-in types that own a descriptor. Only the
// call that opens one makes it, and its close consumes it.
var fdHandleNames = []string{"Reader", "Writer", "Dir", "Socket"}

// handleConstructor is the builtin that makes a Map or a Cell, the two
// generic handles that have no fields. It is "" for each other name.
func handleConstructor(name string) string {
	switch name {
	case "Map":
		return "map_new"
	case "Cell":
		return "cell_new"
	}
	return ""
}

func builtinHandle(name string) bool {
	return slices.Contains(fdHandleNames, name)
}

// builtinBoxMaker names the call that makes a built-in Map or Cell, and is
// empty for any other type.
func builtinBoxMaker(name string) string {
	switch name {
	case "Map":
		return "map_new"
	case "Cell":
		return "cell_new"
	}
	return ""
}

func paramSet(names []string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}
