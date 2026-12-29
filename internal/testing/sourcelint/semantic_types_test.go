package sourcelint

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestSelfHostSemanticTypeBoundary(t *testing.T) {
	src, err := os.ReadFile("../../../compiler/typeinfo.fern")
	if err != nil {
		t.Fatal(err)
	}
	p, err := parser.Parse(string(src))
	if err != nil {
		t.Fatal(err)
	}
	// A module of the standard library is not a part of the compiler, so
	// it does not break the boundary.
	for _, im := range p.Imports {
		if !strings.HasPrefix(im.Path, "std/") && !strings.HasPrefix(im.Path, "core/") {
			t.Fatalf("semantic types must not depend on AST, checker, parser or physical lowering: import %q", im.Path)
		}
	}
	if len(p.PubUses) != 0 {
		t.Fatal("semantic types must not export the names of another module")
	}
	wantNames := []string{"TypeI32", "TypeBool", "TypeString", "TypeFloat", "TypeLanes", "TypeArray", "TypeStruct", "TypeEnv", "TypeTuple", "TypeFunc", "TypeMap", "TypeUnion", "TypeDyn", "TypeHandle", "TypeDescriptor", "TypeVoid", "TypeUnknown", "TypeVar", "TypeUnbound", "TypePending", "TypeErased", "TypeNever", "TypeConst"}
	wantFields := [][]string{
		{"is_char:boolean", "width:i32", "unsigned:boolean", "polymorphic:boolean"},
		{"tag:i32"}, {"tag:i32"}, {"width:i32", "polymorphic:boolean"}, {"width:i32", "kind:LaneKind"}, {"elem:Type", "view:boolean"},
		{"name:string", "args:Type[]"}, {"body:string", "takes:boolean", "captures:Type[]", "name:string"}, {"elements:Type[]"},
		{"param_types:Type[]", "param_own:boolean[]", "ret_own:boolean", "ret_type:Type", "params_known:boolean", "once:boolean"},
		{"key:Type", "value:Type"}, {"name:string", "args:Type[]"},
		{"traits:string"}, {"resource:string", "borrowed:boolean"}, {"name:string"}, {"tag:i32"}, {"reason:string"}, {"name:string", "declared:boolean"}, {"param:string"}, {"kind:i32", "id:i32", "name:string", "ids:i32[]"}, {"name:string"}, {"tag:i32"},
		{"value:string"},
	}
	if len(p.Structs) != len(wantNames) || len(p.Enums) != 2 || p.Enums[0].Name != "LaneKind" || p.Enums[1].Name != "Type" {
		t.Fatal("semantic type declarations changed; audit all semantic consumers")
	}
	var laneKinds []string
	for _, v := range p.Enums[0].Variants {
		if len(v.Payloads) != 0 {
			t.Errorf("lane kind %s must carry no value", v.Name)
		}
		laneKinds = append(laneKinds, v.Name)
	}
	if want := []string{"FloatLane", "SignedLane", "UnsignedLane"}; !slices.Equal(laneKinds, want) {
		t.Fatalf("lane kinds = %v, want %v", laneKinds, want)
	}
	var variants []string
	for _, v := range p.Enums[1].Variants {
		if len(v.Payloads) != 1 || len(v.FieldNames) != 0 || !ast.Equal(v.Payloads[0], ast.StructType{Name: v.Name}) {
			t.Errorf("semantic variant %s must carry the struct %s", v.Name, v.Name)
		}
		variants = append(variants, v.Name)
	}
	if !slices.Equal(variants, wantNames) {
		t.Fatalf("semantic enum order = %v, want %v", variants, wantNames)
	}
	for i, d := range p.Structs {
		var fields []string
		for _, f := range d.Fields {
			fields = append(fields, f.Name+":"+f.Type.String())
		}
		if d.Name != wantNames[i] || !d.Public || !slices.Equal(fields, wantFields[i]) {
			t.Errorf("semantic declaration %s fields = %v, want public %s %v", d.Name, fields, wantNames[i], wantFields[i])
		}
	}
	checker := parseSelfHostChecker(t)
	for _, d := range checker.Structs {
		if slices.Contains(wantNames, d.Name) {
			t.Errorf("checker duplicates shared semantic type %s", d.Name)
		}
	}
	for _, d := range checker.Enums {
		if d.Name == "Type" {
			t.Error("checker duplicates the shared Type enum")
		}
	}
	found := false
	for _, d := range checker.Structs {
		if d.Name != "CheckResult" {
			continue
		}
		for _, f := range d.Fields {
			if f.Name == "ty" {
				found = ast.Equal(f.Type, ast.StructType{Name: "typeinfo.Type"})
			}
		}
	}
	if !found {
		t.Fatal("CheckResult must use the shared typeinfo.Type")
	}
}
