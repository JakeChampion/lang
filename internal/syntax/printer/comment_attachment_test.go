package printer

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/parser"
)

func commentAnchor(lines []string, i int) string {
	if tok := firstToken(codeBefore(lines[i])); tok != "" {
		return tok
	}
	for j := i + 1; j < len(lines); j++ {
		code := codeBefore(lines[j])
		if strings.TrimSpace(code) == "" {
			continue
		}
		return firstToken(code)
	}
	return ""
}

func codeBefore(line string) string {
	k := strings.Index(line, "//")
	if k < 0 {
		return line
	}
	return line[:k]
}

func firstToken(s string) string {
	start := -1
	for i, r := range s {
		isIdent := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if isIdent && start < 0 {
			start = i
		} else if !isIdent && start >= 0 {
			return s[start:i]
		}
	}
	if start >= 0 {
		return s[start:]
	}
	return ""
}

type anchored struct {
	text   string
	anchor string
}

func commentAnchors(src string) []anchored {
	lines := strings.Split(src, "\n")
	var out []anchored
	for i, line := range lines {
		k := strings.Index(line, "//")
		if k < 0 {
			continue
		}
		out = append(out, anchored{
			text:   strings.TrimSpace(line[k:]),
			anchor: commentAnchor(lines, i),
		})
	}
	return out
}

func commentRunShapes(src string) []string {
	var out []string
	cur, hasComment := "", false
	flush := func() {
		if hasComment {
			out = append(out, strings.Trim(cur, "B"))
		}
		cur, hasComment = "", false
	}
	for _, line := range strings.Split(src, "\n") {
		tl := strings.TrimSpace(line)
		switch {
		case tl == "":
			if !strings.HasSuffix(cur, "B") {
				cur += "B"
			}
		case strings.HasPrefix(tl, "//"):
			cur += "C"
			hasComment = true
		default:
			flush()
		}
	}
	flush()
	return out
}

func TestCommentRunShapesSeesACollapsedGap(t *testing.T) {
	apart := commentRunShapes("// section\n\n\n// doc\nfunction f(): i32 { return 0; }\n")
	merged := commentRunShapes("// section\n// doc\nfunction f(): i32 { return 0; }\n")
	if strings.Join(apart, ",") != "CBC" || strings.Join(merged, ",") != "CC" {
		t.Fatalf("shapes = %v and %v, want [CBC] and [CC]", apart, merged)
	}
}

var commentAttachmentCorpus = []struct {
	name string
	src  string
}{
	{"comment-only-blocks", `struct P { x: i32 }

function f(a: boolean, b: boolean, o: Option[i32]): i32 {
  let n: i32 = 0;
  if (a) {} else if (b) {
    // Only b.
  } else {
    // Neither.
  }
  if (a) {
    if (b) {
      n = 1;
    }
  } else {
    // Outer else.
  }
  if (a) {
    let p: P = P { x: 1 };
    n = p.x;
  } else {}
  while (n > 9) {  // Spin.
  }
  match (o) {
    Some(x) => {
      // Ignore x.
    },
    None => {}
  }
  return n;
}

function g(): void {
  // Nothing yet.
}
`},
	{"lambda-body-comments", `struct P { x: i32, y: i32 }

function apply(f: (i32) => i32, v: i32): i32 {
  return f(v);
}

function main(): i32 {
  let g = (): void => {
    // Two statements.
    print("x");
    print("y");
  };
  let h = (): void => {
    // One statement.
    print("x");
  };
  let k = (x: i32): i32 => {
    // A return.
    return x + 1;
  };
  let t = (): void => {
    print("x");  // Trailing.
  };
  let e = (): void => {
    // Only a comment.
  };
  let o = (): void => {  // On the brace.
    print("o");
  };
  let a = apply((x: i32): i32 => {
    // In an argument.
    return x * 2;
  }, 3);  // After the call.
  let n = (x: i32): i32 => apply((y: i32): i32 => {
    // Nested.
    return y + x;
  }, x);
  let d = (P { x, y }: P): i32 => {
    // Destructured.
    return x + y;
  };
  let s = (x: i32): i32 => x + 1;  // After a folded lambda.
  g();
  h();
  t();
  e();
  o();
  return k(0) + a + n(1) + d(P { x: 1, y: 2 }) + s(0);
}
`},
	{"value-arm-block-comments", `enum E { A, B(i32), C }

function f(n: i32): i32 {
  return match (n) {
    1 => {
      // Before the value.
      n + 1
    },
    2 => { n + 2 },
    3 => {
      n + 3  // After the value, on its line.
    },
    4 | 5 => {
      // Two patterns.
      n + 4
    },
    6 => n + 6,  // After a bare arm.
    _ => 0,
  };
}

function g(e: E): i32 {
  let v = match (e) {
    A => {
      // A variant.
      1
    },
    B(x) when x > 0 => {
      // A guard.
      x
    },
    _ => { 0 },
  };
  return v;
}

function main(): i32 {
  return f(1) + g(A);
}
`},
	{"comment-after-the-value-of-a-block", `function f(n: i32): i32 {
  return if (n > 0) {
    n + 1
    // After the value of a then branch.
  } else {
    0
    // After the value of an else branch.
  };
}

function g(n: i32): i32 {
  return match (n) {
    1 => {
      let m = n;
      m + 1
      // After the value, with a statement before it.
    },
    2 => {
      n + 2
      // After the value of an arm.
    },
    3 => {
      n + 3

      // After a blank line.
      // Two lines.
    },
    _ => 0,
  };
}

function h(n: i32): i32 {
  let v = if (n > 1) {
    // Before.
    1
    // After.
  } else { 2 };
  let w = unsafe {
    n + v
    // After the value of an unsafe block.
  };
  return w;
}

function main(): i32 {
  return f(1) + g(1) + h(1);
}
`},
	{"trait-and-impl-member-comments", `trait Shape {
    // The area, in whatever unit the shape was measured in.
    function (self: Self) area(): i32;

    function (self: Self) name(): string;  // for the report
}

struct Sq { s: i32 }

impl Shape for Sq {
    function (self: Sq) area(): i32 { return self.s * self.s; }

    // A square is named after its side.
    function (self: Sq) name(): string { return "square"; }
}

function main(): i32 { return 0; }
`},
	{"enum-variant-trailing-then-struct", `enum Verdict {
    Balanced,
    Unexpected(i32),        // closer at pos, nothing open
    Unclosed(i32),          // opener never closed
}

struct Report { ok: boolean }

function main(): i32 { return 0; }
`},
	{"struct-field-trailing-then-func", `struct Report {
    ok: boolean,      // did it pass
    n: i32,           // how many
}

function main(): i32 { return 0; }
`},
	{"leading-comments-on-decls", `// about the struct
struct S { a: i32 }

// about the enum
enum E { A, B }

// about main
function main(): i32 { return 0; }
`},
	{"struct-after-enum", `enum E {
    A,      // first
    B,      // second
}

struct S { a: i32 }

function main(): i32 { return 0; }
`},
	{"func-between-types", `struct A { x: i32 }

// helper
function helper(): i32 { return 1; }

enum E {
    One,    // the one
}

function main(): i32 { return helper(); }
`},
	{"record-variant-trailing", `enum Shape {
    Circle { r: i32 },      // round
    Square(i32),            // boxy
}

function main(): i32 { return 0; }
`},
	{"statement-comments-unchanged", `function main(): i32 {
    let x: i32 = 7;  // Trailing comment.
    // leading comment
    return x;
}
`},
	{"const-and-trait-ordering", `const LIMIT: i32 = 10;

// the trait
trait Speak { function speak(): i32; }

struct Dog { age: i32 }

function main(): i32 { return LIMIT; }
`},
	{"match-header-and-arm-trailing", `enum E { A, B(i32), C }

function f(e: E, s: string, t: (i32, i32)): i32 {
  match (e) {  // on the match
    A => {  // on the arm
      return 0;
    },
    B(n) => {
      return n;  // on the statement
    },  // after the arm
    C => {}  // after an empty arm
  }
  match (s) {  // literal patterns
    "a" => {
      return 1;
    },  // after a literal arm
    _ => {}  // after the last arm
  }
  match (t) {  // tuple patterns
    (0, y) => {
      return y;
    },  // after a tuple arm
    (x, _) => {
      return x;
    }  // after the last tuple arm
  }
  return 2;
}
`},
	{"comment-before-a-match-arm", `enum E { A, B(i32), C, D }

function f(e: E, s: string, t: (i32, i32)): i32 {
  match (e) {
    // before the first arm
    A => {
      return 0;
    },
    // before a guarded arm
    B(n) when n > 3 => {
      return n;
    },
    B(_) => {
      return 1;
    },
    // first line of two
    // before an arm of two patterns
    C | D => {
      return 2;
    }
  }
  match (s) {
    "a" => {
      return 1;
    },
    // before the last literal arm
    _ => {}
  }
  match (t) {
    // before a tuple arm
    (0, y) => {
      return y;
    },  // after a tuple arm
    // before the last tuple arm
    (x, _) => {
      return x;
    }
  }
}
`},
	{"late-import", `import "core/map";

// about first
function first(): i32 { return 1; }

// about Pair
struct Pair { a: i32, b: i32 }

// about the late import
import "std/strings"; // trailing on the import
pub use "./util".{helper};

// about second
function second(): i32 { return 2; }
`},
}

func TestFormatPreservesCommentAttachment(t *testing.T) {
	for _, tc := range commentAttachmentCorpus {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(tc.src)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			got := Format(prog)

			want := commentAnchors(tc.src)
			have := commentAnchors(got)
			if len(want) != len(have) {
				t.Fatalf("comment count changed: input %d, output %d\n--- input:\n%s\n--- output:\n%s",
					len(want), len(have), tc.src, got)
			}
			for i := range want {
				if want[i].text != have[i].text {
					t.Errorf("comment %d text changed: %q -> %q", i, want[i].text, have[i].text)
					continue
				}
				if want[i].anchor != have[i].anchor {
					t.Errorf("comment %q moved: attached to %q in the input, %q in the output\n--- output:\n%s",
						want[i].text, want[i].anchor, have[i].anchor, got)
				}
			}
		})
	}
}

func TestFormatKeepsCommentOnLastMemberOfLine(t *testing.T) {
	src := `enum E { A, B(i32), // after B
  C, D // after D
}

struct P { x: i32, y: i32, // after y
  z: i32 // after z
}
`
	want := `enum E {
  A,
  B(i32),  // after B
  C,
  D,  // after D
}

struct P {
  x: i32,
  y: i32,  // after y
  z: i32,  // after z
}
`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := Format(prog); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFormatKeepsCommentOnOneLineDeclaration(t *testing.T) {
	src := `import "std/string"; // why
pub use "./x".{y}; // reexport

const A: i32 = 1; // about A
const B: i32 = 2;

struct P { x: i32 } // about P
struct Q { x: i32 }

enum E { One, Two } // about E

function main(): i32 { return 0; }
`
	want := `import "std/string";  // why
pub use "./x".{y};  // reexport

const A: i32 = 1;  // about A

const B: i32 = 2;

struct P { x: i32 }  // about P

struct Q { x: i32 }

enum E { One, Two }  // about E

function main(): i32 {
  return 0;
}
`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := Format(prog); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFormatKeepsBlockCloserCommentOutOfLastStatement(t *testing.T) {
	src := `function f(a: i32): i32 {
  return f(a, // arg a
    2);
} // end f

function g(a: i32): i32 {
  if (a > 0) {
    let xs = [a,
      2];
  } // end if
  return g(
    a,
    2,
  ); // after the call
}
`
	want := `function f(a: i32): i32 {
  return f(
    a,  // arg a
    2,
  );
}

// end f

function g(a: i32): i32 {
  if (a > 0) {
    let xs = [
      a,
      2,
    ];
  }
  // end if
  return g(
    a,
    2,
  );  // after the call
}
`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := Format(prog); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFormatKeepsCommentOnPatternParameterHeaderAndTypeArgumentCall(t *testing.T) {
	src := `struct P { x: i32 }

function id[T](x: T): T { return x; }

function two[T, U](x: T, y: U): T { return x; }

function param(P { x }: P): i32 { // on the header
  return x;
}

function pair((a, b): (i32, i32)): i32 { // on the header
  // above the statement
  return a + b; // on the statement
}

function main(): i32 {
  let a = id[i32](6); // after one type argument
  let b = two[i32, i32](6, 7); // after two type arguments
  let c = id[i32[]]([1]); // after an array type argument
  return id[i32](a) + b + c[0]; // after a call in a return
}
`
	want := `struct P { x: i32 }

function id[T](x: T): T {
  return x;
}

function two[T, U](x: T, y: U): T {
  return x;
}

function param(P { x }: P): i32 {  // on the header
  return x;
}

function pair((a, b): (i32, i32)): i32 {  // on the header
  // above the statement
  return a + b;  // on the statement
}

function main(): i32 {
  let a = id[i32](6);  // after one type argument
  let b = two[i32, i32](6, 7);  // after two type arguments
  let c = id[i32[]]([1]);  // after an array type argument
  return id[i32](a) + b + c[0];  // after a call in a return
}
`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := Format(prog); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFormatKeepsDeclarationOrder(t *testing.T) {
	src := `function first(): i32 { return 1; }

struct Second { a: i32 }

const THIRD: i32 = 3;

enum Fourth { X }

function fifth(): i32 { return 5; }
`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	got := Format(prog)
	order := []string{"first", "Second", "THIRD", "Fourth", "fifth"}
	at := make([]int, len(order))
	for i, name := range order {
		at[i] = strings.Index(got, name)
		if at[i] < 0 {
			t.Fatalf("%q missing from the formatted output:\n%s", name, got)
		}
	}
	for i := 1; i < len(at); i++ {
		if at[i] < at[i-1] {
			t.Errorf("declarations reordered: %q emitted before %q\n%s", order[i], order[i-1], got)
		}
	}
}

func TestFormatKeepsLateImportInPlace(t *testing.T) {
	src := `import "core/map";
// about first
function first(): i32 { return 1; }
// about the late imports
import "std/strings";
import "./util" as u;
// about second
function second(): i32 { return 2; }
`
	want := `import "core/map";

// about first
function first(): i32 {
  return 1;
}

// about the late imports
import "std/strings";
import "./util" as u;

// about second
function second(): i32 {
  return 2;
}
`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := Format(prog); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFormatKeepsSectionCommentApart(t *testing.T) {
	src := `// --- section one ---

// about first
function first(): i32 { return 1; }

// --- section two ---
//
// prose about the section

// about Pair
struct Pair { a: i32 }

// a note about what follows

const LIMIT: i32 = 3;

// a note above an attribute

@inline
function third(): i32 { return 3; }
`
	want := `// --- section one ---

// about first
function first(): i32 {
  return 1;
}

// --- section two ---
//
// prose about the section

// about Pair
struct Pair { a: i32 }

// a note about what follows

const LIMIT: i32 = 3;

// a note above an attribute

@inline
function third(): i32 {
  return 3;
}
`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := Format(prog); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFormatKeepsCommentGapsBelowTopLevel(t *testing.T) {
	src := `function f(): i32 {
  // section

  // doc of x
  let x: i32 = 1;
  return x;
}

struct S {
  // group

  // doc a
  a: i32,
}

// trailing a

// trailing b
`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := Format(prog); got != src {
		t.Errorf("got:\n%s\nwant:\n%s", got, src)
	}
}

func TestFormatCommentAttachmentIsIdempotent(t *testing.T) {
	for _, tc := range commentAttachmentCorpus {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(tc.src)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			once := Format(prog)
			prog2, err := parser.Parse(once)
			if err != nil {
				t.Fatalf("reparse of formatted output: %v\n%s", err, once)
			}
			twice := Format(prog2)
			if once != twice {
				t.Errorf("not idempotent:\n--- once:\n%s\n--- twice:\n%s", once, twice)
			}
		})
	}
}
