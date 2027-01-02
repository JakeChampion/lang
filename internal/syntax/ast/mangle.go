package ast

import (
	"slices"
	"strconv"
	"strings"
)

// instSep is in no identifier of a program, so a program cannot declare the
// name of an instance.
const instSep = "$$"

func MangleInst(base string, args []Type) string {
	var b strings.Builder
	b.WriteString(base)
	for _, a := range args {
		b.WriteString(instSep)
		b.WriteString(MangleArg(a))
	}
	return b.String()
}

// MangleArg names t with the head of the type first, and with the count of the
// parts of a tuple or a function type. So `Option[i32][]` and `Option[i32[]]`
// have different names, and so do `((A, B), C, D)` and `((A, B, C), D)`.
func MangleArg(t Type) string {
	switch x := t.(type) {
	case StructType:
		if len(x.Args) > 0 {
			return MangleInst(x.Name, x.Args)
		}
	case EnumType:
		if len(x.Args) > 0 {
			return MangleInst(x.Name, x.Args)
		}
	case ArrayType:
		return "arr_" + MangleArg(x.Elem)
	case SliceType:
		return "slice_" + MangleArg(x.Elem)
	case TupleType:
		return mangleParts("tup", x.Elems)
	case *FuncType:
		if x.Result == nil || slices.Contains(x.Params, nil) {
			break
		}
		head := "fn"
		if x.Once {
			head = "once_fn"
		}
		for i := range x.Params {
			if x.OwnAt(i) {
				head += "_own" + strconv.Itoa(i)
			}
		}
		if x.ResultOwn {
			head += "_own_result"
		}
		return mangleParts(head+"_", append(slices.Clone(x.Params), x.Result))
	}
	return SanitizeName(t.String())
}

func mangleParts(head string, parts []Type) string {
	return MangleInst(head+strconv.Itoa(len(parts)), parts)
}

func SanitizeName(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlnum := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') || c == '_' || c == '$'
		if !isAlnum {
			out = append(out, '_')
			continue
		}
		out = append(out, c)
	}
	return string(out)
}
