package interp

import "testing"

func TestDerivedEnumEq(t *testing.T) {
	cases := []struct {
		name, src string
		want      string
	}{
		{"an enum with no payload compares the variants", `import "core/cmp";
@derive(cmp.Eq)
enum Side { Left, Right, Neither }
function main(): i32 {
let sides = [Left, Right, Neither]; let same = 0;
for a in sides { for b in sides { if a == b { same += 1; } if a.eq(b) != (a == b) { return 90; } if a != b { same += 10; } } }
return same; }`, "63"},
		{"an enum with a payload compares the payloads", `import "core/cmp";
@derive(cmp.Eq)
enum Slot { Empty, Full(i32) }
function main(): i32 {
if Full(1) == Full(2) { return 1; } if Full(1) != Full(1) { return 2; }
if Full(1) == Empty { return 3; } if Empty != Empty { return 4; } return 7; }`, "7"},
		{"a written eq runs", `import "core/cmp";
enum Side { Left, Right }
impl cmp.Eq for Side { function (self: Side) eq(other: Side): bool { return true; } }
function main(): i32 { if Left == Right { return 7; } return 1; }`, "7"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := runCapture(t, tc.src)
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
