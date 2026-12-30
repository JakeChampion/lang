package checker

import (
	"strings"
	"testing"
)

func TestDeriveReadsThePartsOfAStructuralField(t *testing.T) {
	const decls = `trait Eq { function (self: Self) eq(other: Self): bool; }
trait Display { function (self: Self) to_string(): string; }
trait Default { function default(): Self; }
impl Eq for i32 { function (self: i32) eq(other: i32): bool { return self == other; } }
impl[T: Eq] Eq for T[] { function (self: T[]) eq(other: T[]): bool { return self.len() == other.len(); } }
impl[T: Eq] Eq for Option[T] { function (self: Option[T]) eq(other: Option[T]): bool { return true; } }
impl[A: Eq, B: Eq] Eq for (A, B) { function (self: (A, B)) eq(other: (A, B)): bool { return self.0.eq(other.0) && self.1.eq(other.1); } }
struct Plain { a: i32 }
`
	const main = "\nfunction main(): i32 { return 0; }"
	cases := []struct{ name, decl, want string }{
		{"array_part", "@derive(Eq)\nstruct D { all: Plain[] }",
			"cannot @derive(Eq) for D: field all of type Plain[] does not implement Eq, because its part Plain does not — add `impl Eq for Plain` (or remove the derive)"},
		{"tuple_part", "@derive(Eq)\nstruct D { both: (i32, Plain) }",
			"field both of type (i32, Plain) does not implement Eq, because its part Plain does not"},
		{"nested_part", "@derive(Eq)\nstruct D { one: Option[Plain[]] }",
			"field one of type Option[Plain[]] does not implement Eq, because its part Plain does not"},
		{"enum_payload_part", "@derive(Eq)\nenum D { Many(Plain[]), None }",
			"variant Many payload of type Plain[] does not implement Eq, because its part Plain does not"},
		{"function_in_an_array", "@derive(Eq)\nstruct D { fs: ((i32) => i32)[] }",
			"field fs of type ((i32) => i32)[] does not implement Eq, and no module can implement it for that type — remove the derive"},
		{"display_array", "@derive(Display)\nstruct D { ids: i32[] }",
			"field ids of type i32[] does not implement Display, and no module can implement it for that type — remove the derive"},
		{"display_option", "@derive(Display)\nstruct D { one: Option[i32] }",
			"field one of type Option[i32] does not implement Display, and no module can implement it"},
		{"display_tuple", "@derive(Display)\nstruct D { both: (i32, i32) }",
			"field both of type (i32, i32) does not implement Display, and no module can implement it"},
		{"default_option", "@derive(Default)\nstruct D { one: Option[i32] }",
			"cannot @derive(Default) for D: field \"one\" has type Option[i32], which has no default; implement Default by hand"},
		{"default_array", "@derive(Default)\nstruct D { ids: i32[] }",
			"field \"ids\" has type i32[], which has no default"},
		{"array_of_a_type_parameter", "@derive(Eq)\nstruct D[T] { all: T[], n: i32 }", ""},
		{"parts_that_conform", "@derive(Eq)\nstruct D { ids: i32[], one: Option[(i32, i32[])] }", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := checkSrc(t, decls+c.decl+main)
			if c.want == "" {
				if got != "" {
					t.Errorf("want no diagnostic, got:\n%s", got)
				}
				return
			}
			if !strings.Contains(got, c.want) {
				t.Errorf("want a diagnostic containing %q, got:\n%s", c.want, got)
			}
			if strings.Count(got, "type error") != 1 || !strings.Contains(got, "at 10:1:") {
				t.Errorf("want one diagnostic at the declaration, got:\n%s", got)
			}
		})
	}
}
