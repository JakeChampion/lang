package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const nestedFloatCallBefore = "struct Box[T] {\n  v: T,\n}\nfunction pr[T](x: T, y: T): T { return y; }\nfunction tw[T](x: T, y: T): T { return y; }\nfunction id[T](x: T): T { return x; }\nfunction main(): i32 {\n  "

const nestedFloatCallAfter = "\n  return 0;\n}\n"

// An integer destination binds the type parameter of a generic call that
// only literals bind, at each argument position and through each nested
// call. The call that holds the float literal refuses it (#21110).
func TestSelfHostCheckNestedFloatCallAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, nestedFloatCallBefore, nestedFloatCallAfter, []string{
		"let f: u8 = pr(2.5, 1);",
		"let f: u8 = pr(1, 2.5);",
		"let f: u8 = id(2.5);",
		"let f: u8 = pr(id(2.5), 1);",
		"let f: u8 = pr(1, id(2.5));",
		"let f: u8 = pr(id(1), 2.5);",
		"let f: u8 = pr(2.5, id(1));",
		"let f: u8 = id(id(2.5));",
		"let f: u8 = id(id(id(2.5)));",
		"let f: u8 = pr(id(id(2.5)), 1);",
		"let f: u8 = pr(id(2.5), id(1));",
		"let f: u8 = pr(id(1), id(2.5));",
		"let f: u8 = pr(id(2.5), 2.5);",
		"let f: u8 = pr(2.5, id(2.5));",
		"let f: u8 = pr(id(2.5), id(2.5));",
		"let f: u8 = id(pr(2.5, 1));",
		"let f: u8 = id(pr(1, 2.5));",
		"let f: u8 = pr(tw(2.5, 1), 1);",
		"let f: u8 = pr(tw(1, 2.5), 1);",
		"let f: u8 = pr(1, tw(2.5, 1));",
		"let f: u8 = id(-id(2.5));",
		"let f: u8 = pr(-id(2.5), 1);",
		"let f: u8 = pr(1, -id(2.5));",
		"let f: i64 = pr(id(2.5), 1);",
		"let f: u8 = 0; f = pr(id(2.5), 1);",
		"let f: u8 = 0; f = pr(1, id(2.5));",
		"let f: Box[u8] = Box { v: pr(1, id(2.5)) };",
		"let f: (u8, u8) = (pr(1, id(2.5)), 1);",
		"let f: (u8, f64) = (pr(1, id(2)), pr(1, id(2.5)));",
		// A float destination, a fit and a range fault are not this refusal.
		"let f: f32 = id(id(2.5));",
		"let f: f32 = pr(1, id(2.5));",
		"let f: f64 = pr(1, id(2.5));",
		"let f: u8 = id(id(1));",
		"let f: u8 = pr(id(250), id(1));",
		"let f: u8 = id(id(300));",
		"let f: u8 = pr(id(300), id(1));",
		"let f: u8 = id(id(2.5) + 1);",
		"let f: u8 = pr(id(\"s\"), 1);",
		// A typed value binds the type parameter, and the destination refuses the call.
		"let y: f64 = 2.5; let f: u8 = pr(1, id(y));",
		"let y: f64 = 2.5; let f: u8 = pr(id(y), 1);",
		// With no destination the call is a float.
		"let f = pr(1, id(2.5)); let g: boolean = f;",
		"let f = pr(id(2.5), 1); let g: boolean = f;",
		// An element of an array and a payload of a constructor keep the float,
		// and the destination refuses the whole value.
		"let f: u8[] = [id(2.5)];",
		"let f: u8[] = [pr(1, 2.5)];",
		"let f: u8[] = [pr(1, 2.5), 3];",
		"let f: u8[] = [pr(1, id(2.5))];",
		"let f: u8[] = [id(id(2.5))];",
		"let f: u8[] = [id(id(2.5)), 1];",
		"let f: u8[][] = [[pr(1, 2.5)]];",
		"let f: u8[] = [pr(1, 2)];",
		"let f: Option[u8] = Some(id(2.5));",
		"let f: Option[u8] = Some(pr(2.5, 1));",
		"let f: Option[u8] = Some(pr(id(2.5), 1));",
		"let f: Option[u8] = Some(id(id(2.5)));",
		"let f: Option[u8] = Some(pr(1, 2));",
		"let f: Option[u8][] = [Some(id(2.5))];",
		"let f: Result[u8, string] = Ok(pr(1, id(2.5)));",
	})
}

// The refusal is an E038 at the float literal, and it names the call that
// holds the literal.
func TestSelfHostCheckNestedFloatCallNamesTheInnerCall(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	lead := regexp.MustCompile(`(?m)^[^\s:]+:\d+:(\d+: error\[E\d+\].*)$`)
	cases := []struct{ line, want string }{
		{"let f: u8 = pr(id(2.5), 1);", `21: error[E038]: argument 1 to "id": expected u8, got f64`},
		{"let f: u8 = pr(1, id(2.5));", `24: error[E038]: argument 1 to "id": expected u8, got f64`},
		{"let f: u8 = pr(1, tw(2.5, 1));", `24: error[E038]: argument 1 to "tw": expected u8, got f64`},
		{"let f: u8 = id(pr(1, 2.5));", `24: error[E038]: argument 2 to "pr": expected u8, got f64`},
		{"let f: u8 = id(id(id(2.5)));", `24: error[E038]: argument 1 to "id": expected u8, got f64`},
		{"let f: u8 = pr(1, -id(2.5));", `25: error[E038]: argument 1 to "id": expected u8, got f64`},
		{"let f: u8[] = [pr(1, id(2.5))];", `3: error[E003]: variable "f": expected u8[], got f64[]`},
		{"let f: Option[u8] = Some(id(id(2.5)));", `3: error[E003]: variable "f": expected Option[u8], got Option[f64]`},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "prog.fern")
			if err := os.WriteFile(p, []byte(nestedFloatCallBefore+tc.line+nestedFloatCallAfter), 0o644); err != nil {
				t.Fatal(err)
			}
			for name, cmd := range map[string]*exec.Cmd{"Go": exec.Command(oracle, "-check", p), "self-host": exec.Command(cli, "-check", p, root)} {
				out, _ := cmd.CombinedOutput()
				var got []string
				for _, m := range lead.FindAllStringSubmatch(string(out), -1) {
					got = append(got, m[1])
				}
				if strings.Join(got, "\n") != tc.want {
					t.Errorf("%s: got\n%s\nwant\n%s", name, strings.Join(got, "\n"), tc.want)
				}
			}
		})
	}
}

// With no destination, a float literal in one nested call makes the integer
// literal of the other nested call a float (#21235).
func TestSelfHostCheckLiteralCallsOfTwoKindsAgreeWithGo(t *testing.T) {
	linesAgreeWithGo(t, nestedFloatCallBefore, nestedFloatCallAfter, []string{
		"let f = pr(id(1), id(2.5)); let g: boolean = f;",
		"let f = pr(id(2.5), id(1)); let g: boolean = f;",
		"let f = pr(id(1), 2.5); let g: boolean = f;",
		"let f = pr(2.5, id(1)); let g: boolean = f;",
		"let f = pr(id(id(1)), id(2.5)); let g: boolean = f;",
		"let f = pr(tw(1, 2), id(2.5)); let g: boolean = f;",
		"let f = pr(-id(1), id(2.5)); let g: boolean = f;",
		"let f = pr(id(2.5), -id(1)); let g: boolean = f;",
		"let f: f32 = pr(id(1), id(2.5));",
		"let f = pr(id(1), id(2.5)); let g: f64 = f;",
		"let f = Some(pr(id(1), id(2.5))); let g: boolean = f;",
		"let f = [pr(id(1), id(2.5))]; let g: boolean = f;",
		"let f = [pr(1, 2.5)]; let g: boolean = f;",
		"let f = [pr(1, id(2.5))]; let g: boolean = f;",
		"let f = (pr(id(1), id(2.5)), 1); let g: boolean = f;",
		"let f = pr(id(2.5), id(1)) + 1.0; let g: boolean = f;",
		"let f = pr(-id(3), id(2.5)) * 2.0; let g: boolean = f;",
		"let h: u8[] = [pr(id(1), id(2.5))];",
		"let f: u8 = pr(id(1), id(2.5));",
		// A later use gives the call its float width.
		"let f = pr(id(1), id(2.5)); let g: f32 = f;",
		"let f = pr(id(1), 2.5); let g: f32 = f;",
		"let f = pr(-id(1), 2.5); let g: f32 = f;",
		"let f = pr(id(1), 2.5); let g: u8 = f;",
		// Integers only keep the integer.
		"let f = pr(id(1), id(2)); let g: u8 = f;",
		"let u: u8 = 1; let f = pr(-id(1), u);",
	})
}

// A float literal makes a generic call a float. A typed integer operand
// beside the call does not give the call its type: the operator refuses the
// two types (#21288).
func TestSelfHostCheckFloatCallBesideATypedIntegerAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, nestedFloatCallBefore, nestedFloatCallAfter, []string{
		"let u: u8 = 1; let f = id(2.5) + u;",
		"let u: u8 = 1; let f = pr(1, 2.5) + u;",
		"let u: u8 = 1; let f = pr(id(1), id(2.5)) + u;",
		"let u: u8 = 1; let f = u + pr(id(1), id(2.5));",
		"let u: u8 = 1; let f = u * pr(1, 2.5);",
		"let u: u8 = 1; if (pr(1, 2.5) > u) { }",
		// An integer call takes the type of the operand.
		"let u: u8 = 1; let f = pr(1, 2) + u; let g: boolean = f;",
		"let x: f32 = 1.0; let f = pr(1, 2.5) + x; let g: boolean = f;",
		"let x: f32 = 1.0; let f = pr(1, 2) + x; let g: boolean = f;",
		// An integer literal beside the call is refused, and the local takes no type.
		"let f = id(2.5) + 1; let g: boolean = f;",
		"let f = pr(1, 2.5) + 1; let g: boolean = f;",
		"let f = 1 + id(2.5); let g: boolean = f;",
		"let f = id(2.5) * 2; let g: string = f;",
		"let f = -id(2.5) + 1; let g: boolean = f;",
		"let f = 1 + 2 + id(2.5); let g: boolean = f;",
		"let f = id(2.5) + 1.0 + 1; let g: boolean = f;",
		"let f = id(2.5) - 1; let g: f64 = f;",
		"let f = id(2.5) + id(1); let g: boolean = f;",
		"let f = 2.5 + 1; let g: boolean = f;",
		// An arm of a value block is no operand.
		"let f = if (true) { id(2.5) } else { 1 }; let g: boolean = f;",
		"let f = id(2.5) + 1.0; let g: boolean = f;",
	})
}

func TestSelfHostLiteralCallsOfTwoKindsRun(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, `function pr[T](x: T, y: T): T {
  return y;
}

function tw[T](x: T, y: T): T {
  return x;
}

function id[T](x: T): T {
  return x;
}

function main(): i32 {
  let f = pr(id(1), id(2.5));
  if (f != 2.5) {
    return 1;
  }
  let h = pr(id(2.5), id(1));
  if (h != 1.0) {
    return 2;
  }
  let k = tw(id(1), id(2.5));
  if (k != 1.0) {
    return 3;
  }
  let m = tw(-id(3), id(2.5));
  if (m != -3.0) {
    return 4;
  }
  let n = pr(id(2.5), -id(3));
  if (n != -3.0) {
    return 5;
  }
  let a = [pr(id(1), id(2.5))];
  if (a[0] != 2.5) {
    return 6;
  }
  let t = (pr(id(2.5), id(1)), 1);
  if (t.0 != 1.0) {
    return 7;
  }
  let d: f32 = pr(id(2.5), id(1));
  if (d != 1.0f32) {
    return 8;
  }
  let s = pr(id(2.5), id(1)) + 1.0;
  if (s != 2.0) {
    return 9;
  }
  let e = [pr(1, 2.5)];
  if (e[0] != 2.5) {
    return 10;
  }
  return 0;
}
`)
}
