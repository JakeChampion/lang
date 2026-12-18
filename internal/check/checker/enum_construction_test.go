package checker

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestEnumConstructionContracts(t *testing.T) {
	cases := []struct {
		name, source string
		want         []string
	}{
		{"bare and qualified", `function f(): Option[i64] { let a: Option[string] = Option.None; return None; }`,
			[]string{"Option[i64]/None()", "Option[string]/None()"}},
		{"partial and phantom arguments", `enum Mark[T, P] { Marked(T), Blank }
function f(): Result[i64, string] { let m: Mark[i32, boolean] = Marked(1); let b: Mark[string, i64] = Blank; return Ok(2); }`,
			[]string{"Mark[i32, boolean]/Marked(i32)", "Mark[string, i64]/Blank()", "Result[i64, string]/Ok(i64)"}},
		{"qualified constructor", `enum Wide[T] { Value(T) } function f(): Wide[f32] { return Wide.Value(3.14); }`,
			[]string{"Wide[f32]/Value(f32)"}},
		{"qualified builtin behind function", `function Ok(n: i32): Result[u8, string] { return Result.Ok(1u8); }
function f(): Result[u8, string] { return Ok(300); }`,
			[]string{"Result[u8, string]/Ok(u8)"}},
		{"qualified builtin beside a user variant", `enum Opt { Some(i32), None } enum Outcome { Ok(i32), Err(i32) }
function f(): Option[i32[]] { return Option.Some([1]); }
function g(): Result[i32[], string] { return Result.Err("e"); }`,
			[]string{"Option[i32[]]/Some(i32[])", "Result[i32[], string]/Err(string)"}},
		{"qualified variant behind function", `enum Box[T] { Packed(T) }
function Packed(n: i32): i32 { return n; }
function f(): Box[string] { let n = Packed(3); return Box.Packed("value"); }`,
			[]string{"Box[string]/Packed(string)"}},
		{"qualified variant behind local", `enum Box[T] { Packed(T) }
function f(): Box[string] { let Packed = 3; return Box.Packed("value"); }`,
			[]string{"Box[string]/Packed(string)"}},
		{"qualified variant with ambiguous bare function", `enum A { Value(i32) } enum B { Value(string) }
function Value(n: i32): B { return B.Value("value"); }
function f(): B { let direct = Value(3); let call = Value; return call(3); }`,
			[]string{"B/Value(string)"}},
		{"nested enum payloads", `function f(): Option[Option[i64]] { return Some(None); }`,
			[]string{"Option[Option[i64]]/Some(Option[i64])", "Option[i64]/None()"}},
		{"declared payload context without destination", `enum Outer { Wrap((Option[i64], Option[string][])) }
function f(): i32 { let value = Wrap((None, [None])); return 0; }`,
			[]string{"Outer/Wrap((Option[i64], Option[string][]))", "Option[i64]/None()", "Option[string]/None()"}},
		{"nested array and tuple", `function f(): (Option[i64][], Result[string, boolean]) { return ([None, Some(2)], Err(true)); }`,
			[]string{"Option[i64]/None()", "Option[i64]/Some(i64)", "Result[string, boolean]/Err(boolean)"}},
		{"inferred array join", `function f(): i32 { let values = [None, Some(2i64)]; return 0; }`,
			[]string{"Option[i64]/None()", "Option[i64]/Some(i64)"}},
		{"inferred if join", `function f(b: boolean): i32 { let value = if (b) { None } else { Some(2i64) }; return 0; }`,
			[]string{"Option[i64]/None()", "Option[i64]/Some(i64)"}},
		{"match destination", `function f(b: boolean): Result[i64, string] { return match (b) { true => Ok(2), _ => Err("no") }; }`,
			[]string{"Result[i64, string]/Ok(i64)", "Result[i64, string]/Err(string)"}},
		{"arguments assignment and fields", `struct Holder { value: Option[i64] }
function take(x: Option[i64]): i32 { return 0; }
function f(): i32 { let x: Option[i64] = None; x = Some(2); let h = Holder { value: None }; return take(Some(3)); }`,
			[]string{"Option[i64]/None()", "Option[i64]/None()", "Option[i64]/Some(i64)", "Option[i64]/Some(i64)"}},
		{"ordinary enum values are not constructors", `function Some(x: i32): Option[i64] { return None; }
function f(): Option[i64] { let None: Option[i64] = Option.None; let value = Some(1); return None; }`,
			[]string{"Option[i64]/None()", "Option[i64]/None()"}},
		{"generic declaration remains truthful", `function wrap[T](x: T): Option[T] { return Some(x); }`,
			[]string{"Option[T]/Some(T)"}},
		{"checked arithmetic rewrite", `function f(a: i64, b: i64): Option[i64] { return a +? b; }`,
			[]string{"Option[i64]/Some(i64)", "Option[i64]/None()"}},
		{"destination gives the argument to each payload", `enum Pair[T] { Two(T, T), Zero } enum Chain[T] { Cons(T, Chain[T]), End }
function take(p: Pair[str]): i32 { return 0; }
function f(s: string, t: str, rest: Chain[str]): i32 { let p: Pair[str] = Pair.Two(s, t); let c: Chain[str] = Chain.Cons(s, rest); return take(Pair.Two(s, t)); }`,
			[]string{"Pair[str]/Two(str, str)", "Pair[str]/Two(str, str)", "Chain[str]/Cons(str, Chain[str])"}},
		{"uninferred constructor remains incomplete", `function f(): i32 { let x = Ok(1); let n = None; return 0; }`,
			[]string{"Result[i32, _]/Ok(i32)", "Option/None()"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			info, err := Check(prog)
			if err != nil {
				t.Fatal(err)
			}
			reachable := make(map[ast.Expr]bool)
			ast.WalkProgram(prog, func(n ast.Node) bool {
				if e, ok := n.(ast.Expr); ok {
					reachable[e] = true
				}
				return true
			})
			var got []string
			for expr, construction := range info.EnumConstructions {
				if !reachable[expr] {
					t.Errorf("contract for unreachable %T", expr)
				}
				variant := info.Enums[construction.Type.Name].Variants[construction.VariantIndex]
				payloads := make([]string, len(construction.Payloads))
				for i, payload := range construction.Payloads {
					payloads[i] = payload.String()
				}
				got = append(got, fmt.Sprintf("%s/%s(%s)", construction.Type, variant.Name, strings.Join(payloads, ", ")))
			}
			slices.Sort(got)
			slices.Sort(tc.want)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("contracts:\n got %v\nwant %v", got, tc.want)
			}
		})
	}
}

func TestEnumConstructionRequiresResolution(t *testing.T) {
	info := checkInfo(t, `function f(None: i32): i32 { return None; }`)
	if info.EnumConstructions != nil {
		t.Fatalf("ordinary expressions allocated constructor metadata: %v", info.EnumConstructions)
	}
}

func TestEnumConstructionContextDoesNotSettleOrdinaryCallArguments(t *testing.T) {
	prog, err := parser.Parse(`function f(Some: (i32) => Option[i64]): i32 {
    let values = [Some(1), None];
    let value: Option[i64] = Some(2);
    return 0;
}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := Check(prog)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	ast.WalkProgram(prog, func(n ast.Node) bool {
		if call, ok := n.(*ast.Call); ok {
			calls++
			if _, constructed := info.EnumConstructions[call]; constructed {
				t.Errorf("ordinary call classified as constructor")
			}
			if arg := call.Args[0].(*ast.NumberLit); arg.Width != 32 {
				t.Errorf("enum result context changed i32 argument to width %d", arg.Width)
			}
		}
		return true
	})
	if calls != 2 {
		t.Fatalf("checked %d calls, want 2", calls)
	}
}

// Each type argument that the destination settles is the type argument of the
// variant constructor, also of a nested one. With no destination, the first
// payload settles it (#20620).
func TestVariantPayloadTakesTheDestinationTypeArgument(t *testing.T) {
	const decls = "enum Pair[T] { Two(T, T), Zero }\nenum Chain[T] { Cons(T, Chain[T]), End }\nenum Link[T] { Node { head: T, tail: Link[T] }, Nil }\nfunction take(p: Pair[str]): i32 { return 0; }\n" +
		"trait Area { function (s: Self) area(): i32; }\nstruct Sq { side: i32 }\nstruct Rect { w: i32, h: i32 }\n" +
		"impl Area for Sq { function (s: Self) area(): i32 { return s.side; } }\nimpl Area for Rect { function (s: Self) area(): i32 { return s.w; } }\n"
	for _, tc := range []struct{ name, body, msg string }{
		{"let", "let p: Pair[str] = Pair.Two(s, t);", ""},
		{"argument", "let n = take(Pair.Two(s, t));", ""},
		{"payload of the enum", "let c: Chain[str] = Chain.Cons(s, rest);", ""},
		{"nested", "let c: Chain[str] = Chain.Cons(t, Chain.Cons(s, Chain.End));", ""},
		{"variant literal", "let nil: Link[str] = Link.Nil; let l: Link[str] = Link.Node { head: s, tail: nil };", ""},
		{"dyn payloads of two types", "let d: Pair[dyn Area] = Pair.Two(Sq { side: 2 }, Rect { w: 2, h: 3 });", ""},
		{"payload that does not fit", "let p: Pair[str] = Pair.Two(true, s);", "variant Two payload 0 type boolean, expected str"},
		{"nested payload that does not fit", "let c: Chain[str] = Chain.Cons(s, Chain.Cons(1.5, Chain.End));", "variant Cons payload 0 type f64, expected str"},
		{"dyn payload that does not box", "let d: Pair[dyn Area] = Pair.Two(Sq { side: 2 }, 3);", "variant Two payload 1 type i32, expected dyn Area"},
		{"variant literal field that does not fit", "let l: Link[str] = Link.Node { head: true, tail: Link.Nil };", "variant Node field \"head\" type boolean, expected str"},
		{"nested variant literal field that does not fit", "let l: Link[str] = Link.Node { head: s, tail: Link.Node { head: true, tail: Link.Nil } };", "variant Node field \"head\" type boolean, expected str"},
		{"no destination", "let w: i32 = 3; let r: Chain[i64] = Chain.End; let c = Chain.Cons(w, r);", "variant Cons payload 1 type Chain[i64], expected Chain[i32]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := decls + "function main(): i32 { let s = \"a\" + \"b\"; let t: str = \"c\"; let rest: Chain[str] = Chain.End; " + tc.body + " return 0; }"
			errs := checkErrors(t, src)
			if tc.msg == "" {
				if len(errs) != 0 {
					t.Fatalf("%s: rejected, want accepted: %v", tc.body, errs)
				}
				return
			}
			if len(errs) != 1 || errs[0].ErrCode != "E036" || errs[0].Msg != tc.msg {
				t.Fatalf("%s: got %v, want one E036 %q", tc.body, errs, tc.msg)
			}
		})
	}
}
