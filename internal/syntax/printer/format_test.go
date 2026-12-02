package printer

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func formatSrc(t *testing.T, src string) string {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return Format(prog)
}

func TestFormatSimpleFunction(t *testing.T) {
	got := formatSrc(t, `function f(): i32 { return 42; }`)
	want := "function f(): i32 {\n  return 42;\n}\n"
	if got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatKeepsFunctionModifiers(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{`fip function f(x: i32): i32 { return x; }`, "fip function f(x: i32): i32 {\n  return x;\n}\n"},
		{`fbip function f(x: i32): i32 { return x; }`, "fbip function f(x: i32): i32 {\n  return x;\n}\n"},
		{`pub fip(2) function f(x: i32): i32 { return x; }`, "pub fip(2) function f(x: i32): i32 {\n  return x;\n}\n"},
		{`fbip(1) function f(x: i32): i32 { return x; }`, "fbip(1) function f(x: i32): i32 {\n  return x;\n}\n"},
		{`async function f(): i32 { return 0; }`, "async function f(): i32 {\n  return 0;\n}\n"},
	} {
		if got := formatSrc(t, tc.in); got != tc.want {
			t.Errorf("format(%q):\ngot  %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatKeepsStreamType(t *testing.T) {
	in := "@import(\"test:dep/d\", \"prod\") async function body(): Stream[u8];\n@import(\"test:dep/d\", \"sink\") async function sink(s: Stream[i32]): i32;\n"
	want := "@import(\"test:dep/d\", \"prod\")\nasync function body(): Stream[u8];\n\n@import(\"test:dep/d\", \"sink\")\nasync function sink(s: Stream[i32]): i32;\n"
	if got := formatSrc(t, in); got != want {
		t.Errorf("format:\ngot  %q\nwant %q", got, want)
	}
}

func TestFormatConstParams(t *testing.T) {
	in := "struct Ring[const N: i32, T] { items: T[] }\nfunction count[const N: i32, T](x: T): i32 { return N; }\nfunction main(): i32 { let r: Ring[0x4, i32] = Ring { items: [] }; return count[0x10, string](\"a\") + count[3, i32](1); }\n"
	want := "struct Ring[const N: i32, T] { items: T[] }\n\nfunction count[const N: i32, T](x: T): i32 {\n  return N;\n}\n\nfunction main(): i32 {\n  let r: Ring[0x4, i32] = Ring { items: [] };\n  return count[0x10, string](\"a\") + count[3, i32](1);\n}\n"
	if got := formatSrc(t, in); got != want {
		t.Errorf("format:\ngot  %q\nwant %q", got, want)
	}
	in = "struct Ring[const N: i32, T] { items: T[] }\nenum Slot[const N: i32, T] { Full(Ring[N, T]), Empty }\ntrait Cap { function (self: Self) cap(): i32; }\nimpl[const N: i32, T] Cap for Ring[N, T] { function (self: Ring[N, T]) cap(): i32 { return N; } }\n"
	in += "struct Gone { n: i32 }\ntype Hold[const N: i32] = Ring[N, i32] | Gone;\ntrait Fixed[const N: i32] { function (self: Self) room(): i32; }\n"
	for _, line := range []string{"enum Slot[const N: i32, T] { Full(Ring[N, T]), Empty }", "impl[const N: i32, T] Cap for Ring[N, T] {", "type Hold[const N: i32] = Ring[N, i32] | Gone;", "trait Fixed[const N: i32] {"} {
		if got := formatSrc(t, in); !strings.Contains(got, line) {
			t.Errorf("format:\ngot  %q\nwant a line %q", got, line)
		}
	}
}

func TestFormatUnsignedLargeLiteral(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{`function main(): i32 { let a: u64 = 9223372036854775808 as u64; return 0; }`,
			"9223372036854775808 as u64"},
		{`function main(): i32 { let a: u64 = 18446744065119617025 as u64; return 0; }`,
			"18446744065119617025 as u64"},
		{`function main(): i32 { let a: u64 = 18446744073709551615 as u64; return 0; }`,
			"18446744073709551615 as u64"},
	} {
		got := formatSrc(t, tc.in)
		if !strings.Contains(got, tc.want) {
			t.Errorf("format(%q):\ngot  %q\nwant substring %q", tc.in, got, tc.want)
		}
		if strings.Contains(got, "--") || strings.Contains(got, "-9223372036854775808") {
			t.Errorf("format(%q) emitted a spurious negation: %q", tc.in, got)
		}
	}
}

// A cast is a postfix, so the parentheses around a prefix operand or a
// negative literal stay: `-x as T` reads as `-(x as T)` (#14102).
func TestFormatIfElseIndents(t *testing.T) {
	got := formatSrc(t, `function f(n: i32): i32 { if (n == 0) { return 1; } else { return n; } }`)
	want := strings.Join([]string{
		"function f(n: i32): i32 {",
		"  if (n == 0) {",
		"    return 1;",
		"  } else {",
		"    return n;",
		"  }",
		"}",
		"",
	}, "\n")
	if got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatKeepsElseIfLetChain(t *testing.T) {
	const src = `enum Box { Full(i32), Half(i32), Empty }

function chain(flag: boolean, box: Box): i32 {
  if let Full(v) = box {
    return v;
  } else if let Half(h) = box {
    return h;
  } else if (flag) {
    return 1;
  } else if let Empty = box {
    return 2;
  } else {
    return 0;
  }
}

function nested(box: Box): i32 {
  if let Full(v) = box {
    return v;
  } else {
    if let Half(h) = box {
      return h;
    }
  }
  return 0;
}
`
	got := formatSrc(t, src)
	if got != src {
		t.Errorf("formatted output differs from source\n--- got ---\n%s\n--- want ---\n%s", got, src)
	}
	if again := formatSrc(t, got); again != got {
		t.Errorf("format is not idempotent\n--- first ---\n%s\n--- second ---\n%s", got, again)
	}
}

func TestFormatKeepsValueElseIfChain(t *testing.T) {
	const src = `enum Box { Full(i32), Half(i32), Empty }

function chain(box: Box, n: i32): i32 {
  let r: i32 = if let Full(v) = box { v } else if let Half(h) = box { h } else if (n > 1) { n } else { 0 };
  let s: i32 = if (n > 1) { 1 } else if (n > 0) { 2 } else { 3 };
  let w: i32 = if (n > 1) { 1 } else if let Half(h) = box { h } else { 3 };
  return r + s + w;
}

function nested(box: Box, n: i32): i32 {
  let t: i32 = if (n > 1) { 1 } else { if (n > 0) { 2 } else { 3 } };
  let u: i32 = if let Full(v) = box { v } else { if let Half(h) = box { h } else { 0 } };
  return t + u;
}
`
	got := formatSrc(t, src)
	if got != src {
		t.Errorf("formatted output differs from source\n--- got ---\n%s\n--- want ---\n%s", got, src)
	}
	if again := formatSrc(t, got); again != got {
		t.Errorf("format is not idempotent\n--- first ---\n%s\n--- second ---\n%s", got, again)
	}
}

func TestFormatEmptyBlockStaysCompact(t *testing.T) {
	got := formatSrc(t, `function f(): void {}`)
	want := "function f(): void {}\n"
	if got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatOmittedReturnTypeAsWritten(t *testing.T) {
	got := formatSrc(t, "function f() {}\nfunction g(): void {}\n")
	want := "function f() {}\n\nfunction g(): void {}\n"
	if got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatMinimalParens(t *testing.T) {
	cases := []struct{ in, want string }{
		{`1 + 2 * 3`, `1 + 2 * 3`},
		{`(1 + 2) * 3`, `(1 + 2) * 3`},
		{`1 * 2 + 3`, `1 * 2 + 3`},
		{`1 - 2 - 3`, `1 - 2 - 3`},
		{`1 - (2 - 3)`, `1 - (2 - 3)`},
		{`a && b || c`, `a && b || c`},
		{`a && (b || c)`, `a && (b || c)`},
	}
	for _, tc := range cases {
		got := formatSrc(t, "function f(a: boolean, b: boolean, c: boolean): i32 { return "+tc.in+"; }")
		if !strings.Contains(got, "return "+tc.want+";") {
			t.Errorf("input %q → expected `return %s;` in:\n%s", tc.in, tc.want, got)
		}
	}
}

func TestFormatBitwiseComparisonGrouping(t *testing.T) {
	cases := []struct{ in, want string }{
		{`(a & b) == 0`, `(a & b) == 0`},
		{`(a | b) == 0`, `(a | b) == 0`},
		{`(a ^ b) == 0`, `(a ^ b) == 0`},
		{`(a & b) != 0`, `(a & b) != 0`},
		{`(a & b) < 16`, `(a & b) < 16`},
		{`a == b & c`, `a == (b & c)`},
		{`(a == b) & c`, `(a == b) & c`},
		{`a & b | c`, `a & b | c`},
		{`a | b & c`, `a | b & c`},
		{`(a | b) & c`, `(a | b) & c`},
	}
	for _, tc := range cases {
		got := formatSrc(t, "function f(a: i32, b: i32, c: i32): i32 { return "+tc.in+"; }")
		if !strings.Contains(got, "return "+tc.want+";") {
			t.Errorf("input %q → expected `return %s;` in:\n%s", tc.in, tc.want, got)
		}
	}
}

func TestFormatNegativeLiterals(t *testing.T) {
	got := formatSrc(t, `function f(): i32 { return -7; }`)
	if !strings.Contains(got, "return -7;") {
		t.Errorf("expected `return -7;` in:\n%s", got)
	}
	got = formatSrc(t, `function f(): f32 { return -1.5; }`)
	if !strings.Contains(got, "return -1.5;") {
		t.Errorf("expected `return -1.5;` in:\n%s", got)
	}
}

func TestFormatFloatLiteralKeepsDecimal(t *testing.T) {
	got := formatSrc(t, `function f(): f32 { return 5.0; }`)
	if !strings.Contains(got, "5.0") {
		t.Errorf("expected `5.0` to survive in:\n%s", got)
	}
}

func TestFormatMethod(t *testing.T) {
	got := formatSrc(t, `struct Point { x: i32, y: i32 }
function (p: Point) sum(): i32 { return p.x + p.y; }`)
	if !strings.Contains(got, "function (p: Point) sum(): i32 {") {
		t.Errorf("expected method receiver clause to survive:\n%s", got)
	}
}

func TestFormatKeepsTheSpellingOfAnItemReceiver(t *testing.T) {
	got := formatSrc(t, `trait Shape {
function (s: Self) area(): i32;
function (own s: Self) scaled[U](by: U): i32 { return s.area(); }
function (self: Self) name(): string;
}
struct Point { x: i32 }
impl Shape for Point {
function (own p: Self) area(): i32 { return p.x; }
function (self: Self) name(): string { return "p"; }
}`)
	for _, want := range []string{
		"  function (s: Self) area(): i32;\n",
		"  function (own s: Self) scaled[U](by: U): i32 {\n",
		"  function (self: Self) name(): string;\n",
		"  function (own p: Self) area(): i32 {\n",
		"  function (self: Self) name(): string {\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in:\n%s", want, got)
		}
	}
}

func TestFormatForEachFormsKeepTheirSugar(t *testing.T) {
	for _, tc := range []struct{ name, loop string }{
		{"range", "for i in 0..4 {\n    t = t + i;\n  }"},
		{"range-inclusive", "for i in 0..=4 {\n    t = t + i;\n  }"},
		{"range-call-bound", "for i in lo()..hi() {\n    t = t + i;\n  }"},
		{"array", "for x in a {\n    t = t + x;\n  }"},
		{"labelled-array", "each: for x in a {\n    break each;\n  }"},
		{"nested", "for x in a {\n    for y in a {\n      t = t + x * y;\n    }\n  }"},
	} {
		src := "function lo(): i32 {\n  return 0;\n}\n\nfunction hi(): i32 {\n  return 4;\n}\n\nfunction f(a: i32[]): i32 {\n  let t: i32 = 0;\n  " +
			tc.loop + "\n  return t;\n}\n"
		if got := formatSrc(t, src); got != src {
			t.Errorf("%s: formatted output differs from source\n--- got ---\n%s\n--- want ---\n%s", tc.name, got, src)
		}
	}
}

func TestFormatPatternForEachKeepsItsSugar(t *testing.T) {
	for _, tc := range []struct{ name, loop string }{
		{"map pair", "for (k, v) in m {\n    t = t + v + k.len();\n  }"},
		{"arity three", "for (a, b, c) in xs {\n    t = t + a + b + c;\n  }"},
		{"nested element", "for ((a, b), c) in ys {\n    t = t + a + b + c;\n  }"},
		{"discard", "for (a, _) in xs {\n    t = t + a;\n  }"},
		{"labelled", "each: for (a, b, c) in xs {\n    break each;\n  }"},
	} {
		src := "function f(m: map[string, i32], xs: (i32, i32, i32)[], ys: ((i32, i32), i32)[]): i32 {\n  let t: i32 = 0;\n  " +
			tc.loop + "\n  return t;\n}\n"
		if got := formatSrc(t, src); got != src {
			t.Errorf("%s: formatted output differs from source\n--- got ---\n%s\n--- want ---\n%s", tc.name, got, src)
		}
	}
}

func TestFormatKeepsOrPatterns(t *testing.T) {
	for _, tc := range []struct{ name, arms string }{
		{"variant", "Col.R | Col.G => {\n      return 1;\n    },\n    Col.B => {\n      return 2;\n    }"},
		{"three-way", "Col.R | Col.G | Col.B => {\n      return 1;\n    }"},
		{"guarded", "Col.R | Col.G when n > 0 => {\n      return 1;\n    },\n    _ => {\n      return 2;\n    }"},
	} {
		src := "enum Col { R, G, B }\n\nfunction f(c: Col, n: i32): i32 {\n  match (c) {\n    " +
			tc.arms + "\n  }\n}\n"
		if got := formatSrc(t, src); got != src {
			t.Errorf("%s: formatted output differs from source\n--- got ---\n%s\n--- want ---\n%s", tc.name, got, src)
		}
	}
}

func TestFormatKeepsUnionLines(t *testing.T) {
	decls := "struct A { n: i32 }\n\nstruct B { n: i32 }\n\nstruct C { n: i32 }\n\n"
	want := decls + "type U = A | B\n  | C;\n"
	for _, src := range []string{
		decls + "type U = A | B\n  | C;\n",
		decls + "type U = A | B |\n    C;\n",
	} {
		if got := formatSrc(t, src); got != want {
			t.Errorf("formatted\n%s\n--- got ---\n%s\n--- want ---\n%s", src, got, want)
		}
	}
	flat := decls + "type U = A | B | C;\n"
	if got := formatSrc(t, flat); got != flat {
		t.Errorf("a one-line union moved\n--- got ---\n%s", got)
	}
}

func TestFormatKeepsOrPatternsInExpressionForm(t *testing.T) {
	src := `enum Col { R, G, B }

function f(c: Col): i32 {
  let v: i32 = match (c) { Col.R | Col.G => 1, Col.B => 2 };
  return v;
}
`
	if got := formatSrc(t, src); got != src {
		t.Errorf("formatted output differs from source\n--- got ---\n%s\n--- want ---\n%s", got, src)
	}
}

func TestFormatKeepsLoopLabels(t *testing.T) {
	src := `function f(a: i32[]): i32 {
  let t: i32 = 0;
  outer: while (t < 10) {
    inner: for i in 0..3 {
      if (i == 2) {
        continue outer;
      }
      break inner;
    }
    t = t + 1;
  }
  spin: loop {
    break spin;
  }
  return t;
}
`
	if got := formatSrc(t, src); got != src {
		t.Errorf("formatted output differs from source\n--- got ---\n%s\n--- want ---\n%s", got, src)
	}
}

func TestFormatIsIdempotent(t *testing.T) {
	src := `struct Point { x: i32, y: i32 }
function (p: Point) magnitude(): i32 { return p.x * p.x + p.y * p.y; }
function factorial(n: i32, acc: i32): i32 {
	if (n == 0) { return acc; }
	return factorial(n - 1, acc * n);
}
function main(): i32 {
	let origin = Point { x: 3, y: 4 };
	return origin.magnitude() + factorial(5, 1);
}`
	first := formatSrc(t, src)
	second := formatSrc(t, first)
	if first != second {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

func TestFormatBlockExprBranches(t *testing.T) {
	if got := formatSrc(t, `function f(a: i32, b: i32): i32 { return if (a < b) { a } else { b }; }`); !strings.Contains(got, "if (a < b) { a } else { b }") {
		t.Errorf("single-expr if-branch changed:\n%s", got)
	}
	if got := formatSrc(t, `function f(e: i32): i32 { return if (e > 0) { let k = e + 1; k } else { 0 }; }`); !strings.Contains(got, "if (e > 0) { let k = e + 1; k } else { 0 }") {
		t.Errorf("block-expr if-branch mis-rendered:\n%s", got)
	}
	if got := formatSrc(t, `function f(tag: i32): i32 { return match (tag) { 0 => { let s = tag + 5; s }, _ => 99 }; }`); !strings.Contains(got, "0 => { let s = tag + 5; s }, _ => 99") {
		t.Errorf("block-expr match-arm mis-rendered:\n%s", got)
	}
}

func TestFormatBlockExprBranchSpansLines(t *testing.T) {
	src := `function f(c: boolean): i32 {
  let x: i32 = if (c) { let s = 0; while (s < 3) { s = s + 1; } s } else { 0 };
  let y: i32 = match (c) { true => { { let q = 4; } 5 }, false => 0 };
  return x + y;
}
`
	want := `function f(c: boolean): i32 {
  let x: i32 = if (c) {
    let s = 0;
    while (s < 3) {
      s = s + 1;
    }
    s
  } else { 0 };
  let y: i32 = match (c) {
    true => {
      {
        let q = 4;
      }
      5
    },
    false => 0,
  };
  return x + y;
}
`
	got := formatSrc(t, src)
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if again := formatSrc(t, got); again != got {
		t.Errorf("not idempotent:\n%s", again)
	}
}

func TestFormatMatchExprLiteralArm(t *testing.T) {
	got := formatSrc(t, `function f(n: i32): i32 { return match (n) { 0 => 10, 1 => 20, _ => 30 }; }`)
	if !strings.Contains(got, "0 => 10, 1 => 20, _ => 30") {
		t.Errorf("literal-pattern match-expr arm mis-rendered:\n%s", got)
	}
	if _, err := parser.Parse(got); err != nil {
		t.Errorf("formatted literal-arm match-expr failed to reparse:\n%s\nerror: %v", got, err)
	}
}

func TestFormatRoundTripsThroughParser(t *testing.T) {
	srcs := []string{
		`function f(): i32 { return 1 + 2 * 3; }`,
		`function f(a: i32, b: i32): i32 { return if (a < b) { a } else { b }; }`,
		`function f(e: i32): i32 { return if (e > 0) { let k = e + 1; k } else { 0 }; }`,
		`function f(tag: i32): i32 { return match (tag) { 0 => { let s = tag + 5; s }, _ => 99 }; }`,
		`function f(): i64 { return 42i64; }`,
		`function f(): u8 { return 7u8; }`,
		`function f(): f64 { return 1.5f64; }`,
		`function f(s: string): boolean { return s == "x"; }`,
		`function f(): i32 { let a: i32[] = [1, 2, 3]; return a[1]; }`,
		`function f(n: i32): i32 {
			if (n == 0) { return 1; }
			while (n > 0) { n = n - 1; }
			return n;
		}`,
		`struct P { x: i32, y: i32 }
function f(p: P): i32 { return p.x + p.y; }`,
	}
	for _, src := range srcs {
		formatted := formatSrc(t, src)
		if _, err := parser.Parse(formatted); err != nil {
			t.Errorf("formatted output failed to reparse:\n%s\nerror: %v", formatted, err)
		}
	}
}

func TestFormatSixteenBitIntegers(t *testing.T) {
	src := "function f(a: u16, b: i16): u16[] {\n  let xs: i16[] = [b, -2i16];\n  return [a, 65535u16, xs.len() as u16];\n}\n"
	got := formatSrc(t, src)
	if got != src {
		t.Errorf("format changed the 16-bit types or suffixes:\n%s", got)
	}
}

func TestFormatResourceHandle(t *testing.T) {
	src := `@import("wasi:io/poll@0.2.0", "pollable")
resource Pollable;

@import("wasi:clocks/monotonic-clock@0.2.0", "subscribe-duration")
function subscribe(ns: u64): own Pollable;

@import("wasi:io/poll@0.2.0", "[method]pollable.ready")
function ready(h: borrow Pollable): boolean;
`
	got := formatSrc(t, src)
	for _, want := range []string{
		"@import(\"wasi:io/poll@0.2.0\", \"pollable\")\nresource Pollable;",
		"function subscribe(ns: u64): own Pollable;",
		"function ready(h: borrow Pollable): boolean;",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("formatted output missing %q:\n%s", want, got)
		}
	}
	if _, err := parser.Parse(got); err != nil {
		t.Errorf("formatted resource/handle output failed to reparse:\n%s\nerror: %v", got, err)
	}
}

func TestFormatJNIAttr(t *testing.T) {
	got := formatSrc(t, `@jni("dev.fern.demo.Native", "static long add(long, int)")
pub function add(env: usize, cls: usize, a: i64, b: i32): i64 { return a + b as i64; }`)
	if !strings.Contains(got, "@jni(\"dev.fern.demo.Native\", \"static long add(long, int)\")\npub function add(") {
		t.Errorf("@jni not preserved:\n%s", got)
	}
}

func TestFormatCallbackAttr(t *testing.T) {
	got := formatSrc(t, `@callback("compare") function compare_entry(): usize;`)
	if !strings.Contains(got, "@callback(\"compare\")\nfunction compare_entry(): usize;") {
		t.Errorf("@callback not preserved:\n%s", got)
	}
}

func TestFormatProvideAttr(t *testing.T) {
	got := formatSrc(t, `@provide("log") pub function uart(data: usize, len: i32): void {}`)
	if !strings.Contains(got, "@provide(\"log\")\npub function uart(") {
		t.Errorf("@provide not preserved:\n%s", got)
	}
}

func TestFormatNoRCAttr(t *testing.T) {
	got := formatSrc(t, `@norc function tick(n: i32): i32 { return n; }`)
	if !strings.Contains(got, "@norc\nfunction tick(") {
		t.Errorf("@norc not preserved:\n%s", got)
	}
}

func TestFormatExportAttr(t *testing.T) {
	got := formatSrc(t, `@export("wasi:cli/run@0.2.0", "run")
function run(): i32 { return 0; }
`)
	if !strings.Contains(got, "@export(\"wasi:cli/run@0.2.0\", \"run\")\nfunction run(): i32 {") {
		t.Errorf("formatted output missing @export binding:\n%s", got)
	}
	if _, err := parser.Parse(got); err != nil {
		t.Errorf("formatted @export output failed to reparse:\n%s\nerror: %v", got, err)
	}
}

func TestFormatEndsWithNewline(t *testing.T) {
	got := formatSrc(t, `function f(): i32 { return 0; }`)
	if !strings.HasSuffix(got, "\n") {
		t.Errorf("output must end with newline; got %q", got)
	}
}

func TestFormatPreservesLeadingComment(t *testing.T) {
	src := `function main(): i32 {
  // why we return 42
  return 42;
}`
	got := formatSrc(t, src)
	if !strings.Contains(got, "  // why we return 42\n  return 42;") {
		t.Errorf("expected leading comment preserved at statement indent:\n%s", got)
	}
}

func TestFormatPreservesTrailingComment(t *testing.T) {
	src := `function main(): void {
  putchar(70);  // F
  putchar(66);  // B
}`
	got := formatSrc(t, src)
	if !strings.Contains(got, "putchar(70);  // F") {
		t.Errorf("expected trailing comment preserved inline:\n%s", got)
	}
	if !strings.Contains(got, "putchar(66);  // B") {
		t.Errorf("expected second trailing comment preserved inline:\n%s", got)
	}
}

func TestFormatPreservesFileLeadingComment(t *testing.T) {
	src := `// program description
function main(): i32 { return 0; }`
	got := formatSrc(t, src)
	if !strings.HasPrefix(got, "// program description\n") {
		t.Errorf("expected leading file comment at top:\n%s", got)
	}
}

func TestFormatPreservesTrailingFileComment(t *testing.T) {
	src := `function main(): i32 { return 0; }
// outro comment`
	got := formatSrc(t, src)
	if !strings.Contains(got, "// outro comment\n") {
		t.Errorf("expected trailing file comment preserved:\n%s", got)
	}
}

func TestFormatIdempotentWithComments(t *testing.T) {
	src := `// header
function f(): i32 {
  // before return
  return 7;  // trailing
}
// outro`
	first := formatSrc(t, src)
	second := formatSrc(t, first)
	if first != second {
		t.Errorf("comment-bearing format not idempotent:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

func TestFormatBlankLineBetweenTopLevelDecls(t *testing.T) {
	got := formatSrc(t, `function a(): i32 { return 1; }
function b(): i32 { return 2; }`)
	if !strings.Contains(got, "}\n\nfunction b") {
		t.Errorf("expected blank line between top-level functions:\n%s", got)
	}
}

func TestFormatPubKeywordRoundTrips(t *testing.T) {
	got := formatSrc(t, `pub struct Point { x: i32, y: i32 }
pub function exposed(): i32 { return 1; }
function hidden(): i32 { return 2; }`)
	if !strings.Contains(got, "pub struct Point") {
		t.Errorf("expected `pub struct Point` in output:\n%s", got)
	}
	if !strings.Contains(got, "pub function exposed") {
		t.Errorf("expected `pub function exposed` in output:\n%s", got)
	}
	if strings.Contains(got, "pub function hidden") {
		t.Errorf("private `function hidden` should not gain a `pub`:\n%s", got)
	}
}

func TestFormatConstDeclRoundTrips(t *testing.T) {
	got := formatSrc(t, `const N: i32 = 42;
pub const PI: f32 = 3.14;
const M = 7;
function main(): i32 { return N; }`)
	for _, want := range []string{
		"const N: i32 = 42;",
		"pub const PI: f32 = 3.14;",
		"const M = 7;",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in output:\n%s", want, got)
		}
	}
	again := formatSrc(t, got)
	if got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatGenericEnumRoundTrip(t *testing.T) {
	got := formatSrc(t, `enum Option[T] { Some(T), None }
function find(): Option[i32] { return None; }`)
	if !strings.Contains(got, "enum Option[T] { Some(T), None }") {
		t.Errorf("expected generic enum decl with [T]; got:\n%s", got)
	}
	if !strings.Contains(got, "Option[i32]") {
		t.Errorf("expected `Option[i32]` in return-type position; got:\n%s", got)
	}
	again := formatSrc(t, got)
	if got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatGenericStructRoundTrip(t *testing.T) {
	got := formatSrc(t, `struct Set[T] { xs: T[] }`)
	if !strings.Contains(got, "struct Set[T] { xs: T[] }") {
		t.Errorf("expected generic struct decl with [T]; got:\n%s", got)
	}
	if again := formatSrc(t, got); got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatGenericFreeFunctionRoundTrip(t *testing.T) {
	for _, want := range []string{
		"function id[T](x: T): T",
		"function eq2[T: Eq + Display](a: T, b: T): boolean",
		"function conv[T: From[i32]](x: T): T",
	} {
		src := want + " { return x; }"
		got := formatSrc(t, src)
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q; got:\n%s", want, got)
		}
		if again := formatSrc(t, got); got != again {
			t.Errorf("format not idempotent for %q:\nfirst:\n%s\nsecond:\n%s", want, got, again)
		}
	}
}

func TestFormatGenericMethodRoundTrip(t *testing.T) {
	cases := []struct{ src, want string }{
		{"struct Box[T] { xs: T[] }\npub function (b: Box[T: Eq]) has(x: T): boolean { return false; }",
			"function (b: Box[T: Eq]) has(x: T): boolean"},
		{"struct Box[T] { xs: T[] }\nfunction (b: Box[T: Eq + Show]) pick[U: Show](u: U): U { return u; }",
			"function (b: Box[T: Eq + Show]) pick[U: Show](u: U): U"},
		{"struct M[K, V] { k: K, v: V }\nfunction (m: M[K, V: Into[string]]) fold[A](a: A): A { return a; }",
			"function (m: M[K, V: Into[string]]) fold[A](a: A): A"},
		{"function (xs: (T: Eq)[]) first(): T { return xs[0]; }",
			"function (xs: (T: Eq)[]) first(): T"},
		{"function (xs: [T: Eq]) first(): T { return xs[0]; }",
			"function (xs: [T: Eq]) first(): T"},
		{"struct Box[T] { xs: T[] }\nfunction (b: Box[T]) tag[U](u: U): U { return u; }",
			"function (b: Box[T]) tag[U](u: U): U"},
	}
	for _, c := range cases {
		got := formatSrc(t, c.src)
		if !strings.Contains(got, c.want) {
			t.Errorf("want %q; got:\n%s", c.want, got)
		}
		if again := formatSrc(t, got); got != again {
			t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
		}
	}
}

func TestFormatOwnReceiverRoundTrip(t *testing.T) {
	got := formatSrc(t, `function (own self: Box) drop(): void {}`)
	if !strings.Contains(got, "function (own self: Box) drop(): void") {
		t.Errorf("expected `own` receiver preserved; got:\n%s", got)
	}
	if again := formatSrc(t, got); got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatTraitRoundTrip(t *testing.T) {
	src := `pub trait Ord[K]: Eq {
  type Item;
  function (self: Self) cmp(other: Self): i32;
  function (self: Self) max(): i32 { return 0; }
}`
	got := formatSrc(t, src)
	for _, w := range []string{
		"pub trait Ord[K]: Eq {",
		"type Item;",
		"function (self: Self) cmp(other: Self): i32;",
		"function (self: Self) max(): i32 {",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("output missing %q; got:\n%s", w, got)
		}
	}
	if again := formatSrc(t, got); got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatImplRoundTrip(t *testing.T) {
	src := `struct Box[T] { xs: T[] }
trait Maker { function make(): Self; }
impl Maker for Box[i32] { function make(): Self { return Box { xs: [] }; } }
trait Sized { function (self: Self) size(): i32; function (self: Self) same(o: Self): Self; }
impl[T] Sized for Box[T] { function (self: Self) size(): i32 { return self.xs.len(); } function (self: Box[T]) same(o: Self): Box[T] { return o; } }`
	got := formatSrc(t, src)
	for _, w := range []string{
		"impl Maker for Box[i32] {",
		"function make(): Self {",
		"impl[T] Sized for Box[T] {",
		"function (self: Self) size(): i32",
		"function (self: Box[T]) same(o: Self): Box[T] {",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("output missing %q; got:\n%s", w, got)
		}
	}
	if strings.Contains(got, "\nfunction make(") || strings.Contains(got, "\nfunction size(") {
		t.Errorf("impl method leaked to top level:\n%s", got)
	}
	if again := formatSrc(t, got); got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatImplAssocTypeBinding(t *testing.T) {
	src := `struct C {}
trait Iter { type Item; function (self: Self) get(): i32; }
impl Iter for C { type Item = i32; function (self: Self) get(): i32 { return 0; } }`
	got := formatSrc(t, src)
	if !strings.Contains(got, "type Item = i32;") {
		t.Errorf("expected assoc-type binding; got:\n%s", got)
	}
	if again := formatSrc(t, got); got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatFStringRoundTrip(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: `function f(): string { return f""; }`, want: `f""`},
		{in: `function f(): string { return f"plain"; }`, want: `f"plain"`},
		{in: `function f(x: i32): string { return f"v={x}"; }`, want: `f"v={x}"`},
		{in: `function f(a: i32, b: i32): string { return f"sum {a + b}"; }`, want: `f"sum {a + b}"`},
		{in: `function f(): string { return f"{{lit}}"; }`, want: `f"{{lit}}"`},
		{in: `function f(): string { return f"hi\nthere"; }`, want: `f"hi\nthere"`},
	}
	for _, c := range cases {
		got := formatSrc(t, c.in)
		if !strings.Contains(got, c.want) {
			t.Errorf("output missing %q for input %q:\n%s", c.want, c.in, got)
		}
		again := formatSrc(t, got)
		if got != again {
			t.Errorf("not idempotent for input %q:\nfirst:\n%s\nsecond:\n%s", c.in, got, again)
		}
	}
}

func TestFormatDeferRoundTrip(t *testing.T) {
	srcs := []string{
		`function f(): void { defer cleanup(); }`,
		`function f(r: Reader): void { defer r.close(); }`,
		`function f(r: Reader, w: Writer): void {
defer r.close();
defer w.close();
}`,
	}
	for _, src := range srcs {
		got := formatSrc(t, src)
		if !strings.Contains(got, "defer ") {
			t.Errorf("`defer` keyword stripped from output for input %q:\n%s", src, got)
		}
		again := formatSrc(t, got)
		if got != again {
			t.Errorf("format not idempotent for input %q:\nfirst:\n%s\nsecond:\n%s", src, got, again)
		}
	}
}

func TestFormatDeferBlockRoundTrip(t *testing.T) {
	srcs := []string{
		`function f(): void { let x = 0; defer { x = x + 1; } }`,
		`function f(): Result[i32, i32] { let x = 0; errdefer { x = x + 2; } return Ok(x); }`,
	}
	for _, src := range srcs {
		got := formatSrc(t, src)
		if !strings.Contains(got, "defer { ") {
			t.Errorf("block defer not formatted as a brace block for %q:\n%s", src, got)
		}
		if strings.Contains(got, "};") {
			t.Errorf("block defer emitted an invalid trailing `;` for %q:\n%s", src, got)
		}
		if _, err := parser.Parse(got); err != nil {
			t.Errorf("formatted block defer does not re-parse for %q:\n%s\nerr: %v", src, got, err)
		}
		if again := formatSrc(t, got); got != again {
			t.Errorf("format not idempotent for %q:\nfirst:\n%s\nsecond:\n%s", src, got, again)
		}
	}
}

func TestFormatErrDeferRoundTrip(t *testing.T) {
	srcs := []string{
		`function f(): Result[i32, i32] { errdefer cleanup(); return Ok(0); }`,
		`function f(r: Reader): Result[i32, i32] {
errdefer r.close();
defer log();
return Ok(0);
}`,
	}
	for _, src := range srcs {
		got := formatSrc(t, src)
		if !strings.Contains(got, "errdefer ") {
			t.Errorf("`errdefer` keyword stripped from output for input %q:\n%s", src, got)
		}
		again := formatSrc(t, got)
		if got != again {
			t.Errorf("format not idempotent for input %q:\nfirst:\n%s\nsecond:\n%s", src, got, again)
		}
	}
}

func TestFormatLambdaArgumentRoundTrip(t *testing.T) {
	srcs := []string{
		`function f(): Option[string] { return check([1, 2, 3], (n: i32): boolean => { return n > 0; }); }`,
		`function f(): i32 { let g = (x: i32): i32 => { return x + 1; }; return g(41); }`,
		`function f(): i32 { let g = (x: i32): i32 => { let y = x * 2; return y + 1; }; return g(20); }`,
	}
	for _, src := range srcs {
		got := formatSrc(t, src)
		if !strings.Contains(got, " => ") {
			t.Errorf("lambda dropped from formatted output for input %q:\n%s", src, got)
		}
		if _, err := parser.Parse(got); err != nil {
			t.Errorf("formatted output failed to re-parse for input %q:\n%s\nerr: %v", src, got, err)
		}
		again := formatSrc(t, got)
		if got != again {
			t.Errorf("format not idempotent for input %q:\nfirst:\n%s\nsecond:\n%s", src, got, again)
		}
	}
}

func TestFormatEnumAndMatchRoundTrip(t *testing.T) {
	got := formatSrc(t, `pub enum Status { Ok, Err(string) }
function f(s: Status): i32 {
match (s) { Ok => { return 0; }, Err(msg) => { return msg.len(); } }
return 0;
}`)
	for _, want := range []string{
		"pub enum Status { Ok, Err(string) }",
		"match (s) {",
		"Ok => {",
		"Err(msg) => {",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in output:\n%s", want, got)
		}
	}
	again := formatSrc(t, got)
	if got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatImportsRoundTrip(t *testing.T) {
	got := formatSrc(t, `import "std/string";
import "std/i32";
function main(): i32 { return 0; }`)
	for _, want := range []string{
		`import "std/string";`,
		`import "std/i32";`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in output:\n%s", want, got)
		}
	}
	again := formatSrc(t, got)
	if got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatQualifiedVariantsRoundTrip(t *testing.T) {
	got := formatSrc(t, `enum A { Foo(i32), Bar }
enum B { Foo(i32), Baz }
function main(): i32 {
	let a: A = A.Foo(11);
	match (a) {
		A.Foo(x) => { return x; },
		A.Bar => { return 0; }
	}
	return 0;
}`)
	for _, want := range []string{
		"let a: A = A.Foo(11);",
		"A.Foo(x) =>",
		"A.Bar =>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in output:\n%s", want, got)
		}
	}
	again := formatSrc(t, got)
	if got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

// A qualified unit variant inside a payload or a tuple prints without `()`,
// as it does at the top of an arm. An unqualified one keeps `()`: a bare name
// there is a binding.
func TestFormatNestedQualifiedUnitVariants(t *testing.T) {
	got := formatSrc(t, `enum A { Foo(i32), Bar }
function f(r: Result[i32, A], k: i32): i32 {
	match (r) { Err(A.Bar()) => { return 1; }, _ => {} }
	match ((r, k)) { (Err(A.Bar), 1) => { return 2; }, _ => {} }
	match ((A.Bar, k)) { (A.Bar(), 1) => { return 3; }, (Bar(), 2) => { return 4; }, _ => {} }
	return 0;
}
function main(): i32 { return f(Err(A.Bar), 1); }`)
	for _, want := range []string{
		"Err(A.Bar) =>",
		"(Err(A.Bar), 1) =>",
		"(A.Bar, 1) =>",
		"(Bar(), 2) =>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in output:\n%s", want, got)
		}
	}
	if strings.Contains(got, "A.Bar()") {
		t.Errorf("a qualified unit variant kept its parentheses:\n%s", got)
	}
	again := formatSrc(t, got)
	if got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatUnionDeclRoundTrip(t *testing.T) {
	got := formatSrc(t, `struct Add { l: i32, r: i32 }
struct Mul { l: i32, r: i32 }
pub type Expr = Add | Mul;
function main(): i32 { return 0; }`)
	for _, want := range []string{
		"struct Add { l: i32, r: i32 }",
		"struct Mul { l: i32, r: i32 }",
		"pub type Expr = Add | Mul;",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in output:\n%s", want, got)
		}
	}
	again := formatSrc(t, got)
	if got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatImportAlias(t *testing.T) {
	out := formatSrc(t, `import "std/test" as t;
import "std/string";
function main(): i32 { return 0; }`)
	if !strings.Contains(out, `import "std/test" as t;`) {
		t.Errorf("formatted output missing aliased import:\n%s", out)
	}
	if !strings.Contains(out, `import "std/string";`) {
		t.Errorf("formatted output missing plain import:\n%s", out)
	}
	prog, err := parser.Parse(out)
	if err != nil {
		t.Fatalf("reparse formatted output: %v\n%s", err, out)
	}
	if prog.Imports[0].Alias != "t" {
		t.Errorf("alias lost on round-trip: %+v", prog.Imports[0])
	}
}

func TestFormatPreservesBlankLines(t *testing.T) {
	src := "function f(): i32 {\n\n  let x = 1;\n  let y = 2;\n\n\n  return x + y;\n}\n"
	got := formatSrc(t, src)
	want := strings.Join([]string{
		"function f(): i32 {",
		"  let x = 1;",
		"  let y = 2;",
		"",
		"  return x + y;",
		"}",
		"",
	}, "\n")
	if got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
	if again := formatSrc(t, got); again != got {
		t.Errorf("not idempotent:\nfirst:\n%q\nsecond:\n%q", got, again)
	}
}

func TestFormatBlankLineAboveComment(t *testing.T) {
	src := "function f(): i32 {\n  let x = 1;\n\n  // next group\n  return x;\n}\n"
	got := formatSrc(t, src)
	want := strings.Join([]string{
		"function f(): i32 {",
		"  let x = 1;",
		"",
		"  // next group",
		"  return x;",
		"}",
		"",
	}, "\n")
	if got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestFormatExternImport(t *testing.T) {
	out := formatSrc(t, `@import("wasi:random/random@0.2.0", "get-random-u64") function r(): u64;`)
	if !strings.Contains(out, `@import("wasi:random/random@0.2.0", "get-random-u64")`) {
		t.Errorf("formatted output dropped the @import attribute:\n%s", out)
	}
	if !strings.Contains(out, "function r(): u64;") {
		t.Errorf("formatted output is not a body-less extern:\n%s", out)
	}
	if strings.Contains(out, "{}") {
		t.Errorf("extern must not gain an empty body:\n%s", out)
	}
}

func TestFormatDeriveAttr(t *testing.T) {
	out := formatSrc(t, `@derive(Eq, Display) struct P { x: i32, y: i32 } function main(): i32 { return 0; }`)
	if !strings.Contains(out, "@derive(Eq, Display)") {
		t.Errorf("formatted output dropped @derive on a struct:\n%s", out)
	}
	eout := formatSrc(t, `@derive(Eq) enum Color { Red, Green } function main(): i32 { return 0; }`)
	if !strings.Contains(eout, "@derive(Eq)") {
		t.Errorf("formatted output dropped @derive on an enum:\n%s", eout)
	}
}

func checkRejects(t *testing.T, src string) bool {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	_, err = checker.Check(prog)
	return err != nil
}

func declIsMustConsume(t *testing.T, src string) bool {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, sd := range prog.Structs {
		if sd.MustConsume {
			return true
		}
	}
	for _, ed := range prog.Enums {
		if ed.MustConsume {
			return true
		}
	}
	return false
}

func TestFormatMustConsumeAttr(t *testing.T) {
	for _, src := range []string{
		"@must_consume struct Res { code: i32 } function main(): i32 { let r: Res = Res { code: 7 }; return r.code; }",
		"@must_consume enum R { Ok, Bad } function main(): i32 { let r: R = Ok; return 0; }",
	} {
		out := formatSrc(t, src)
		if !strings.Contains(out, "@must_consume") {
			t.Errorf("formatted output dropped @must_consume:\n%s", out)
		}
		if !declIsMustConsume(t, out) {
			t.Errorf("the formatted file has no @must_consume declaration:\n%s", out)
		}
	}
}

func TestFormatTryAttr(t *testing.T) {
	src := "struct A { n: i32 } struct B { m: i32 } @try enum R { Good(A), Bad(B) } function twice(r: R): R { let a = r?; return Good(A { n: a.n * 2 }); }"
	out := formatSrc(t, src)
	prog, err := parser.Parse(out)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(prog.Enums) != 1 || !prog.Enums[0].Try {
		t.Errorf("the formatted file has no @try enum:\n%s", out)
	}
	if _, err := checker.Check(prog); err != nil {
		t.Errorf("the formatted file does not check: %v\n%s", err, out)
	}
}

func TestFormatOpaqueStruct(t *testing.T) {
	for _, src := range []string{
		"pub opaque struct E { a: i32 }\n",
		"pub(package) opaque struct E { a: i32 }\n",
		"opaque struct E { a: i32 }\n",
	} {
		prog, err := parser.Parse(src)
		if err != nil {
			t.Fatalf("parse %q: %v", src, err)
		}
		for name, out := range map[string]string{"Format": Format(prog), "Print": Print(prog)} {
			re, err := parser.Parse(out)
			if err != nil {
				t.Fatalf("%s output does not re-parse: %v\n%s", name, err, out)
			}
			if len(re.Structs) != 1 || !re.Structs[0].Opaque {
				t.Errorf("%s dropped `opaque` from %q:\n%s", name, src, out)
			}
		}
	}
}

func TestFormatTodoRoundTrip(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{`function f(): i32 { todo; }`, "todo;"},
		{`function f(): i32 { todo("port the wide-K case"); }`, `todo("port the wide-K case");`},
		{`function f(): i32 { todo(); }`, "todo;"},
	}
	for _, c := range cases {
		got := formatSrc(t, c.src)
		if !strings.Contains(got, c.want) {
			t.Errorf("formatted output for %q lost the todo sugar (want %q):\n%s", c.src, c.want, got)
		}
		if strings.Contains(got, "loop") || strings.Contains(got, "eprint") {
			t.Errorf("formatted output for %q leaked the desugared body:\n%s", c.src, got)
		}
		again := formatSrc(t, got)
		if got != again {
			t.Errorf("format not idempotent for %q:\nfirst:\n%s\nsecond:\n%s", c.src, got, again)
		}
	}
}

func TestFormatPipeHoleRoundTrip(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{`function main(): i32 { let x: i32 = 3; return x |> sub(10, _); }`, `x |> sub(10, _)`},
		{`function main(): i32 { let x: i32 = 3; return x |> sub(_, 1); }`, `x |> sub(_, 1)`},
		{`function main(): i32 { let x: i32 = 3; return 20 |> sub(_, x |> sub(5, _)); }`, `20 |> sub(_, x |> sub(5, _))`},
		{`function main(): i32 { let x: i32 = 3; return x |> sub(10); }`, `x |> sub(10)`},
	}
	for _, c := range cases {
		got := formatSrc(t, c.src)
		if !strings.Contains(got, c.want) {
			t.Errorf("formatted output for %q lost the pipe form (want %q):\n%s", c.src, c.want, got)
		}
		again := formatSrc(t, got)
		if got != again {
			t.Errorf("format not idempotent for %q:\nfirst:\n%s\nsecond:\n%s", c.src, got, again)
		}
	}
}

func TestFormatStructDestructureKeepsFieldNames(t *testing.T) {
	for _, tc := range []struct{ name, src, want, notWant string }{
		{
			name: "rename",
			src:  "struct Point { x: i32, y: i32 }\nfunction f(p: Point): i32 { let Point { x: a, y } = p; return a + y; }",
			want: "let Point { x: a, y } = p;",
		},
		{
			name: "partial",
			src:  "struct Point { x: i32, y: i32 }\nfunction f(p: Point): i32 { let Point { y } = p; return y; }",
			want: "let Point { y } = p;",
		},
		{
			name:    "param_pattern_written_form",
			src:     "struct Point { x: i32, y: i32 }\nfunction f(Point { x: a, y }: Point): i32 { return a + y; }",
			want:    "function f(Point { x: a, y }: Point): i32 {",
			notWant: "__ptuple_",
		},
		{
			name: "tuple_mode_unchanged",
			src:  "function f(t: (i32, i32)): i32 { let (a, b) = t; return a + b; }",
			want: "let (a, b) = t;",
		},
		{
			name: "tuple_nested",
			src:  "function f(t: (i32, (i32, i32))): i32 { let (a, (b, c)) = t; return a + b + c; }",
			want: "let (a, (b, c)) = t;",
		},
		{
			name: "tuple_nested_depth3",
			src:  "function f(t: (i32, (i32, (i32, i32)))): i32 { let (a, (b, (c, d))) = t; return a + b + c + d; }",
			want: "let (a, (b, (c, d))) = t;",
		},
		{
			name: "tuple_nested_discards",
			src:  "function f(t: (i32, (i32, i32))): i32 { let (_, (_, c)) = t; return c; }",
			want: "let (_, (_, c)) = t;",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := formatSrc(t, tc.src)
			if !strings.Contains(got, tc.want) {
				t.Errorf("got:\n%s\nwant it to contain %q", got, tc.want)
			}
			if tc.notWant != "" && strings.Contains(got, tc.notWant) {
				t.Errorf("got:\n%s\nwant it NOT to contain %q", got, tc.notWant)
			}
			if again := formatSrc(t, got); again != got {
				t.Errorf("not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
			}
		})
	}
}

func TestFormatMapLiteral(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"empty", "struct S { m: Map[string, i32] }\nfunction f(): S { return S { m: Map { } }; }", "S { m: Map { } }"},
		{"entries", `function f(): Map[string, i32] { return Map { "a": 1, "b": 2 }; }`, `Map { "a": 1, "b": 2 }`},
		{"expr_values", "function f(k: string, v: i32): Map[string, i32] { return Map { k: v + 1 }; }", "Map { k: v + 1 }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := formatSrc(t, tc.src)
			if !strings.Contains(got, tc.want) {
				t.Errorf("got:\n%s\nwant it to contain %q", got, tc.want)
			}
			if _, err := parser.Parse(got); err != nil {
				t.Errorf("formatted output does not re-parse: %v\n%s", err, got)
			}
			if again := formatSrc(t, got); again != got {
				t.Errorf("not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
			}
		})
	}
}

func TestFormatKeepsDiscardBindingAsUnderscore(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"tuple_destructure", "function t(): (i32, i32) { return (1, 2); }\nfunction f(): i32 { let (_, x) = t(); return x; }", "let (_, x) = t();"},
		{"both_discarded", "function t(): (i32, i32) { return (1, 2); }\nfunction f(): i32 { let (_, _) = t(); return 0; }", "let (_, _) = t();"},
		{"let", "function f(): i32 { let _ = 1; return 0; }", "let _ = 1;"},
		{"param", "function f(_: i32): i32 { return 0; }", "function f(_: i32): i32 {"},
		{"lambda_param", "function f(): i32 { let g = (_: i32): i32 => { return 0; }; return g(1); }", "(_: i32): i32 =>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := formatSrc(t, tc.src)
			if strings.Contains(got, "__discard_") {
				t.Errorf("formatted output leaks the parser's synthesised discard name:\n%s", got)
			}
			if !strings.Contains(got, tc.want) {
				t.Errorf("got:\n%s\nwant it to contain %q", got, tc.want)
			}
			if again := formatSrc(t, got); again != got {
				t.Errorf("not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
			}
		})
	}
}

func TestFormatKeepsHexLiteralBase(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"lowercase", "function f(): i32 { return 0xdead; }", "return 0xdead;"},
		{"uppercase_digits", "function f(): u32 { return 0xFFFFFFFF as u32; }", "0xFFFFFFFF as u32"},
		{"typed_suffix", "function f(): i64 { return 0xffi64; }", "return 0xffi64;"},
		{"decimal_untouched", "function f(): i32 { return 4095; }", "return 4095;"},
		{"separators", "function f(): i64 { return 4_294_967_297i64; }", "return 4_294_967_297i64;"},
		{"hex_separators", "function f(): u32 { return 0xffff_0000u32; }", "return 0xffff_0000u32;"},
		{"usize_suffix", "function f(): usize { return 8usize; }", "return 8usize;"},
		{"float_separators", "function f(): f64 { return 1_000.5; }", "return 1_000.5;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := formatSrc(t, tc.src)
			if !strings.Contains(got, tc.want) {
				t.Errorf("got:\n%s\nwant it to contain %q", got, tc.want)
			}
			if again := formatSrc(t, got); again != got {
				t.Errorf("not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
			}
		})
	}
}

func TestFormatKeepsArrowLambda(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"no_params", "function g(f: () => i32): i32 { return f(); }\nfunction main(): i32 { return g(() => 7); }", "g(() => 7)"},
		{"one_param", "function g(f: (i32) => i32): i32 { return f(1); }\nfunction main(): i32 { return g((x: i32) => x + 1); }", "g((x: i32) => x + 1)"},
		{"annotated_return", "function g(f: (i32) => i32): i32 { return f(1); }\nfunction main(): i32 { return g((x: i32): i32 => x + 1); }", "g((x: i32): i32 => x + 1)"},
		{"braced_body", "function g(f: (i32) => i32): i32 { return f(1); }\nfunction main(): i32 { return g((x: i32): i32 => { return x + 1; }); }", "(x: i32): i32 => x + 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := formatSrc(t, tc.src)
			if strings.Contains(got, "): void {") {
				t.Errorf("formatted output invented a void return type:\n%s", got)
			}
			if !strings.Contains(got, tc.want) {
				t.Errorf("got:\n%s\nwant it to contain %q", got, tc.want)
			}
			if checkRejects(t, got) {
				t.Errorf("formatted output no longer type-checks:\n%s", got)
			}
			if again := formatSrc(t, got); again != got {
				t.Errorf("not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
			}
		})
	}
}

func TestFormatNegativeLiteralPattern(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"plain", `function f(n: i32): i32 { match (n) { -1 => { return 7; }, _ => { return 0; } } }`, "-1 =>"},
		{"range", `function f(n: i32): i32 { match (n) { -3..0 => { return 7; }, _ => { return 0; } } }`, "-3..0 =>"},
		{"or_alt", `function f(n: i32): i32 { match (n) { 1 | -3 => { return 7; }, _ => { return 0; } } }`, "-3 =>"},
		{"float", `function f(n: f64): i32 { match (n) { -1.5 => { return 7; }, _ => { return 0; } } }`, "-1.5 =>"},
		{"tuple_elem", `function f(t: (i32, i32)): i32 { match (t) { (-1, y) => { return 7; }, _ => { return 0; } } }`, "(-1, y) =>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := formatSrc(t, tc.src)
			if strings.Contains(got, "18446744073709551615") {
				t.Errorf("negative pattern rendered as the unsigned bit pattern:\n%s", got)
			}
			if !strings.Contains(got, tc.want) {
				t.Errorf("got:\n%s\nwant it to contain %q", got, tc.want)
			}
			if again := formatSrc(t, got); again != got {
				t.Errorf("not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
			}
		})
	}
}

func TestFormatKeepsNestedArmPatterns(t *testing.T) {
	const decls = "enum Inner { Ok2(i32), Err2(i32) }\nenum Outer { A(Inner), B }\nenum Sm { V(i32), W }\nstruct W2 { e: Outer, n: i32 }\n"
	for _, tc := range []struct{ name, src, want string }{
		{
			name: "nested_payload",
			src:  decls + "function f(o: Outer): i32 {\n match (o) { A(Ok2(n)) => { return n; }, A(Err2(n)) => { return 0 - n; }, _ => { return 0; } }\n}",
			want: "A(Ok2(n)) => {",
		},
		{
			name: "literal_payload",
			src:  decls + "function f(s: Sm): i32 {\n match (s) { V(0) => { return 100; }, V(x) => { return x; }, W() => { return 1; } }\n}",
			want: "V(0) => {",
		},
		{
			name: "depth_three",
			src:  "enum L1 { P(L2) }\nenum L2 { Q(L3) }\nenum L3 { R(i32) }\nfunction f(v: L1): i32 {\n match (v) { P(Q(R(n))) => { return n; } }\n}",
			want: "P(Q(R(n))) => {",
		},
		{
			name: "expression_form",
			src:  decls + "function f(o: Outer): i32 { return match (o) { A(Ok2(n)) => n, A(Err2(n)) => 0 - n, _ => 0 }; }",
			want: "A(Ok2(n)) => n",
		},
		{
			name: "if_let",
			src:  decls + "function f(o: Outer): i32 { if let A(Ok2(n)) = o { return n; } return 0; }",
			want: "if let A(Ok2(n)) = o {",
		},
		{
			name: "struct_field_subpattern",
			src:  decls + "function f(w: W2): i32 {\n match (w) { W2 { e: A(Ok2(n)), n: m } => { return n + m; }, _ => { return 0; } }\n}",
			want: "W2 { e: A(Ok2(n)), n: m } => {",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := formatSrc(t, tc.src)
			if !strings.Contains(got, tc.want) {
				t.Errorf("got:\n%s\nwant it to contain %q", got, tc.want)
			}
			if strings.Contains(got, "__nest") {
				t.Errorf("the desugar's temp reached the formatted source:\n%s", got)
			}
			if again := formatSrc(t, got); again != got {
				t.Errorf("not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
			}
		})
	}
}

func TestFormatMatchExprArmPatterns(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"range", `function f(n: i32): i32 { return match (n) { 3..=4 => 10, _ => 0 }; }`, "3..=4 =>"},
		{"range_exclusive", `function f(n: i32): i32 { return match (n) { 3..5 => 10, _ => 0 }; }`, "3..5 =>"},
		{"at_binding", `function f(n: i32): i32 { return match (n) { k @ 3..=4 => k, _ => 0 }; }`, "k @ 3..=4 =>"},
		{"tuple", `function f(t: (i32, i32)): i32 { return match (t) { (a, b) => a + b }; }`, "(a, b) =>"},
		{"tuple_variant_elem", `enum E { A(i32), B }
function f(t: (E, i32)): i32 { return match (t) { (A(x), y) => x + y, (B(), _) => 1, _ => 0 }; }`, "(A(x), y) =>"},
		{"tuple_variant_elem_payloadless", `enum E { A(i32), B }
function f(t: (E, i32)): i32 { return match (t) { (B(), y) => y, _ => 0 }; }`, "(B(), y) =>"},
		{"tuple_nested_elem", `function f(t: (i32, (i32, i32))): i32 { return match (t) { (a, (b, c)) => a + b + c }; }`, "(a, (b, c)) =>"},
		{"tuple_nested_elem_depth3", `function f(t: ((i32, string), (i32, (i32, i32)))): i32 { return match (t) { ((1, "a"), (b, (c, _))) => b + c, _ => 0 }; }`, `((1, "a"), (b, (c, _))) =>`},
		{"tuple_payload_subpattern", `enum Inner { Ok2(i32), Err2(i32) }
enum Outer { A(Inner), B }
function f(t: (Outer, i32)): i32 { return match (t) { (A(Ok2(n)), y) => n + y, _ => 0 }; }`, "(A(Ok2(n)), y) =>"},
		{"tuple_payload_literal", `enum Outer { A(i32), B }
function f(t: (Outer, i32)): i32 { return match (t) { (A(0), y) => y, _ => 0 }; }`, "(A(0), y) =>"},
		{"tuple_payload_tuple", `enum Wrap { W((i32, i32)), Z(i32) }
function f(t: (Wrap, i32)): i32 { return match (t) { (W((0, b)), y) => b + y, _ => 0 }; }`, "(W((0, b)), y) =>"},
		{"struct_rename", `struct P { x: i32, y: i32 }
function f(p: P): i32 { return match (p) { P { x: a, y: b } => a + b }; }`, "P { x: a, y: b } =>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := formatSrc(t, tc.src)
			if !strings.Contains(got, tc.want) {
				t.Errorf("got:\n%s\nwant it to contain %q", got, tc.want)
			}
			if again := formatSrc(t, got); again != got {
				t.Errorf("not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
			}
		})
	}
}

func TestFormatKeepsControlBytesEscaped(t *testing.T) {
	got := formatSrc(t, "function f(): string { return \"a\\x00b\\x1f\\x7fc\"; }")
	want := `return "a\x00b\x1f\x7fc";`
	if !strings.Contains(got, want) {
		t.Fatalf("want %q in:\n%s", want, got)
	}
	if strings.ContainsRune(got, 0) {
		t.Fatalf("a raw NUL survived the format:\n%q", got)
	}
	if again := formatSrc(t, got); again != got {
		t.Fatalf("not idempotent:\n%s\n---\n%s", got, again)
	}
}

func TestFormatKeepsControlBytesEscapedInFString(t *testing.T) {
	got := formatSrc(t, "function f(s: string): string { return f\"a\\x00b\\x1f{s}\\x7fc\"; }")
	want := `return f"a\x00b\x1f{s}\x7fc";`
	if !strings.Contains(got, want) {
		t.Fatalf("want %q in:\n%s", want, got)
	}
	if strings.ContainsRune(got, 0) {
		t.Fatalf("a raw NUL survived the format:\n%q", got)
	}
	if again := formatSrc(t, got); again != got {
		t.Fatalf("not idempotent:\n%s\n---\n%s", got, again)
	}
}

func TestFormatWritesUnicodeEscapesAsCharacters(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"function f(): string { return \"\\u{7}\\u{e9}é\\u{1F600}\"; }", `return "\x07éé😀";`},
		{"function f(s: string): string { return f\"\\u{e9}{s}\\u{7B}\"; }", `return f"é{s}{{";`},
	} {
		got := formatSrc(t, tc.src)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("want %q in:\n%s", tc.want, got)
		}
		if again := formatSrc(t, got); again != got {
			t.Fatalf("not idempotent:\n%s\n---\n%s", got, again)
		}
	}
}

func TestFormatKeepsListInteriorComments(t *testing.T) {
	src := `struct S { a: i32, b: i32 }
function g(a: i32, b: i32): i32 { return a + b; }
function f(): i32 {
  let xs: i32[] = [
    // group one
    1, 2,
    // group two
    3,  // just three
  ];
  let s: S = S {
    // the a field
    a: 1,
    b: 2,  // trailing
  };
  let t: S = S { ...s,
    // override
    a: 3 };
  let plain: i32[] = [1,
    2];
  let flat: i32[] = [1, 2];
  return g(
    xs[0],  // first
    // second
    t.a + s.b + plain[1] + flat[0],
  );
}
`
	want := `  let xs: i32[] = [
    // group one
    1, 2,
    // group two
    3,  // just three
  ];
  let s: S = S {
    // the a field
    a: 1,
    b: 2,  // trailing
  };
  let t: S = S {
    ...s,
    // override
    a: 3,
  };
  let plain: i32[] = [
    1,
    2,
  ];
  let flat: i32[] = [1, 2];
  return g(
    xs[0],  // first
    // second
    t.a + s.b + plain[1] + flat[0],
  );
`
	got := formatSrc(t, src)
	if !strings.Contains(got, want) {
		t.Fatalf("want\n%s\nin:\n%s", want, got)
	}
	if again := formatSrc(t, got); again != got {
		t.Fatalf("not idempotent:\n%s\n---\n%s", got, again)
	}
}

func TestFormatKeepsBinaryLineBreaks(t *testing.T) {
	src := `function f(a: i32, b: i32): boolean {
  let s: string = "x"
      + "y" + a.to_string()
      + "z";
  let t: i32 = a +
      b;
  let u: i32 = a + b;
  if (a > 0 &&
      b > 0) { return s.len() > t + u; }
  return g(a,
    a == 1
      || b == 2);
}
`
	want := `  let s: string = "x"
    + "y" + a.to_string()
    + "z";
  let t: i32 = a
    + b;
  let u: i32 = a + b;
  if (a > 0
    && b > 0) {
    return s.len() > t + u;
  }
  return g(
    a,
    a == 1
      || b == 2,
  );
`
	got := formatSrc(t, src)
	if !strings.Contains(got, want) {
		t.Fatalf("want\n%s\nin:\n%s", want, got)
	}
	if again := formatSrc(t, got); again != got {
		t.Fatalf("not idempotent:\n%s\n---\n%s", got, again)
	}
}

func TestFormatKeepsBlockEndComments(t *testing.T) {
	src := `function f(x: i32): i32 {
  if (x > 0) {
    x = x + 1;
    // end of then
  } else {
    x = x - 1;
    // end of else
  }
  while (x > 10) { x = x - 1; }  // shrink
  for i in 0..3 {
    x = x + i;
    // end of for
  }
  return x;
  // end of f
}
function g(): i32 { return 1; }  // one
`
	want := `function f(x: i32): i32 {
  if (x > 0) {
    x = x + 1;
    // end of then
  } else {
    x = x - 1;
    // end of else
  }
  while (x > 10) {  // shrink
    x = x - 1;
  }
  for i in 0..3 {
    x = x + i;
    // end of for
  }
  return x;
  // end of f
}

function g(): i32 {  // one
  return 1;
}
`
	got := formatSrc(t, src)
	if got != want {
		t.Fatalf("want\n%s\ngot:\n%s", want, got)
	}
	if again := formatSrc(t, got); again != got {
		t.Fatalf("not idempotent:\n%s\n---\n%s", got, again)
	}
}

func TestFormatKeepsAssertSugar(t *testing.T) {
	src := "function f(x: i32): void {\n  assert(x > 0);\n  assert(x < 10, \"x is \" + x.to_string());\n}\n"
	got := formatSrc(t, src)
	for _, want := range []string{"assert(x > 0);", "assert(x < 10, \"x is \" + x.to_string());"} {
		if !strings.Contains(got, want) {
			t.Fatalf("want %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "assertion failed") {
		t.Fatalf("the desugared if leaked into the output:\n%s", got)
	}
	if again := formatSrc(t, got); again != got {
		t.Fatalf("not idempotent:\n%s\n---\n%s", got, again)
	}
}

func TestFormatKeepsUseSugar(t *testing.T) {
	const prelude = "function maybe_double(n: i32, cb: (i32) => Option[i32]): Option[i32] {\n  return cb(n + n);\n}\n\n"
	cases := []struct{ name, src string }{
		{"unannotated", prelude +
			"function chain(start: i32): Option[i32] {\n" +
			"  use a <- maybe_double(start);\n" +
			"  return Some(a + 1);\n" +
			"}\n"},
		{"annotated", prelude +
			"function chain(start: i32): Option[i32] {\n" +
			"  use a: i32 <- maybe_double(start);\n" +
			"  return Some(a + 1);\n" +
			"}\n"},
		{"nested-two-deep", prelude +
			"function chain(start: i32): Option[i32] {\n" +
			"  use a <- maybe_double(start);\n" +
			"  use b: i32 <- maybe_double(a);\n" +
			"  return Some(b + 1);\n" +
			"}\n"},
		{"comments-and-blank-lines", prelude +
			"function chain(start: i32): Option[i32] {\n" +
			"  // bind the doubled value\n" +
			"  use a <- maybe_double(start);  // trailing\n" +
			"\n" +
			"  let k: i32 = a * 2;\n" +
			"  use b <- maybe_double(k);\n" +
			"  return Some(b + 1);\n" +
			"}\n"},
		{"in-lambda-body", prelude +
			"function chain(start: i32): Option[i32] {\n" +
			"  let f = (n: i32): Option[i32] => {\n" +
			"    use a <- maybe_double(n);\n" +
			"    return Some(a);\n" +
			"  };\n" +
			"  return f(start);\n" +
			"}\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := formatSrc(t, tc.src)
			if got != tc.src {
				t.Errorf("formatting rewrote the source:\n--- want ---\n%s\n--- got ---\n%s", tc.src, got)
			}
			if strings.Contains(got, "__use_") {
				t.Errorf("formatted output leaks the desugar's synthesised callback:\n%s", got)
			}
			again := formatSrc(t, got)
			if again != got {
				t.Errorf("formatter is not idempotent on use:\n--- first ---\n%s\n--- second ---\n%s", got, again)
			}
		})
	}
}

func TestFormatKeepsTraitAndImplMemberCommentsAndBlanks(t *testing.T) {
	src := `trait Shape {
  // The area, in whatever unit the shape was measured in.
  function (self: Self) area(): i32;

  function (self: Self) name(): string;  // for the report
}

struct Sq { s: i32 }

impl Shape for Sq {
  function (self: Sq) area(): i32 {
    return self.s * self.s;
  }

  // A square is named after its side.
  function (self: Sq) name(): string {
    return "square";
  }
}

function main(): i32 {
  return 0;
}
`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := Format(prog); got != src {
		t.Errorf("Format changed the member comments or blank lines:\n%s", got)
	}
}

func TestFormatImplBoundArgsRoundTrip(t *testing.T) {
	src := `trait Iter[T] { function (self: Self) next(): Option[(T, Self)]; }
struct W[I, T] { it: I, k: T }
impl[I: Iter[T], T] Iter[T] for W[I, T] { function (self: Self) next(): Option[(T, Self)] { return None; } }`
	got := formatSrc(t, src)
	if !strings.Contains(got, "impl[I: Iter[T], T] Iter[T] for W[I, T] {") {
		t.Errorf("bound arguments lost:\n%s", got)
	}
	if again := formatSrc(t, got); got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatTraitDefaultOwnTypeParams(t *testing.T) {
	src := `trait Iter[T] {
  function (self: Self) next(): Option[(T, Self)];
  function (self: Self) fold[A](init: A, f: (A, T) => A): A { return init; }
}`
	got := formatSrc(t, src)
	if !strings.Contains(got, "function (self: Self) fold[A](init: A, f: (A, T) => A): A {") {
		t.Errorf("type parameters lost:\n%s", got)
	}
	if again := formatSrc(t, got); got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

func TestFormatGenericSupertraits(t *testing.T) {
	src := `trait Child[U]: api.Parent[Option[U], (string, u8)] + Marker {}`
	got := formatSrc(t, src)
	if !strings.Contains(got, "Child[U]: api.Parent[Option[U], (string, u8)] + Marker") {
		t.Fatal(got)
	}
	if again := formatSrc(t, got); again != got {
		t.Fatalf("format changed on second pass:\n%s\n%s", got, again)
	}
}

func TestFormatSendParamRoundTrip(t *testing.T) {
	got := formatSrc(t, `function spawn(send body: () => i32): i32 { return body(); }`)
	if !strings.Contains(got, "function spawn(send body: () => i32): i32") {
		t.Errorf("expected `send` parameter preserved; got:\n%s", got)
	}
	if again := formatSrc(t, got); got != again {
		t.Errorf("format not idempotent:\nfirst:\n%s\nsecond:\n%s", got, again)
	}
}

// A blank line above a source line is above its first statement only. The
// other statements of that line get no blank line.
func TestFormatBlankLineAboveALineOfStatements(t *testing.T) {
	src := `function main(): i32 {
    let a = 1;

    let f = (x: i32) => { let y: i32 = x + 1; let z: i32 = y + 1; return z * 2; };
    let g = (x: i32) => { let y: i32 = x + 1; y * 2 };

    if (a > 0) { let b = 2; let c = 3; return b + c; }
    return f(a) + g(a);
}

trait T { function (self: Self) a(): i32; function (self: Self) b(): i32; }

struct S { x: i32 }

impl T for S { function (self: Self) a(): i32 { return 1; } function (self: Self) b(): i32 { return 2; } }

function h(o: Option[i32]): i32 {
    let a = 1;

    let Some(v) = o else { return 0; }; let w = v + a; return w;
}

function with_file(path: string, f: (i32) => i32): i32 { return f(1); }

function u(): i32 {
    let a = 1;

    use fd <- with_file("x"); let b = fd + a; return b;
}

function u2(): i32 {
    use fd <- with_file("x");

    let b = fd;

    return b;
}
`
	want := `function main(): i32 {
  let a = 1;

  let f = (x: i32) => {
    let y: i32 = x + 1;
    let z: i32 = y + 1;
    return z * 2;
  };
  let g = (x: i32) => {
    let y: i32 = x + 1;
    return y * 2;
  };

  if (a > 0) {
    let b = 2;
    let c = 3;
    return b + c;
  }
  return f(a) + g(a);
}

trait T {
  function (self: Self) a(): i32;
  function (self: Self) b(): i32;
}

struct S { x: i32 }

impl T for S {
  function (self: Self) a(): i32 {
    return 1;
  }
  function (self: Self) b(): i32 {
    return 2;
  }
}

function h(o: Option[i32]): i32 {
  let a = 1;

  let Some(v) = o else {
    return 0;
  };
  let w = v + a;
  return w;
}

function with_file(path: string, f: (i32) => i32): i32 {
  return f(1);
}

function u(): i32 {
  let a = 1;

  use fd <- with_file("x");
  let b = fd + a;
  return b;
}

function u2(): i32 {
  use fd <- with_file("x");

  let b = fd;

  return b;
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
