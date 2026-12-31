package ast

import "testing"

func TestMangleArgNamesEachTypeOnce(t *testing.T) {
	i32 := NumberType{Width: 32, Signed: true}
	tup := func(elems ...Type) Type { return TupleType{Elems: elems} }
	fn := func(result Type, params ...Type) Type { return &FuncType{Params: params, Result: result} }
	option := func(arg Type) Type { return EnumType{Name: "Option", Args: []Type{arg}} }
	seen := map[string]Type{}
	for _, typ := range []Type{
		i32,
		option(i32),
		ArrayType{Elem: option(i32)},
		option(ArrayType{Elem: i32}),
		SliceType{Elem: option(i32)},
		option(SliceType{Elem: i32}),
		tup(tup(i32, i32), i32, i32),
		tup(tup(i32, i32, i32), i32),
		tup(i32, tup(i32, i32), i32),
		fn(i32, fn(i32, i32), i32),
		fn(i32, fn(i32, i32, i32)),
		fn(i32, ArrayType{Elem: option(i32)}),
		fn(i32, option(ArrayType{Elem: i32})),
		&FuncType{Params: []Type{ArrayType{Elem: i32}}, ParamOwn: []bool{true}, Result: i32},
		&FuncType{Params: []Type{ArrayType{Elem: i32}}, Result: i32},
		&FuncType{Params: []Type{i32}, Result: i32, Once: true},
		fn(i32, i32),
	} {
		name := MangleArg(typ)
		if other, ok := seen[name]; ok {
			t.Errorf("%s and %s have the name %q", other, typ, name)
		}
		seen[name] = typ
	}
}
