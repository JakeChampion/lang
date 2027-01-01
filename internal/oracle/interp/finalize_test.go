package interp

import "testing"

// A walk for the held values looks at one element of an array of values that
// hold nothing, and at each element of an array of structs.
func TestReachSkipsElementsThatHoldNothing(t *testing.T) {
	box := &Struct{TypeName: "Box"}
	for _, tc := range []struct {
		name string
		vals []Value
		want bool
	}{
		{"strings", []Value{String("a"), String("b")}, false},
		{"numbers", []Value{Number(1), Number(2)}, false},
		{"structs", []Value{&Struct{TypeName: "Box"}, box}, true},
		{"enums", []Value{&Enum{EnumName: "E"}, &Enum{EnumName: "E", Payloads: []Value{box}}}, true},
		{"no value first", []Value{nil, box}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReach()
			r.elements(tc.vals)
			if got := len(r.open) > 0; got != tc.want {
				t.Fatalf("the walk reads the elements: %v, want %v", got, tc.want)
			}
		})
	}
}

// A map keeps its keys and its values, so a walk must find a struct that only
// a value of the map holds.
func TestReachFindsAValueOfAMap(t *testing.T) {
	box := &Struct{TypeName: "Box"}
	r := newReach()
	r.value(&Map{keys: []Value{String("k")}, vals: []Value{box}})
	r.run()
	if !r.seen[box] {
		t.Fatal("the walk did not find the value of the map")
	}
}
