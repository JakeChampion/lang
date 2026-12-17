package checker

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const pairDecl = "function pair[T](x: T): (T, T) {\n\treturn (x, x);\n}\n"

// nestedPairs is a call of pair that nests to depth levels.
func nestedPairs(depth int) string {
	return pairDecl + "function main(): i32 {\n\tlet x = " +
		strings.Repeat("pair(", depth) + "1" + strings.Repeat(")", depth) +
		";\n\treturn 0;\n}\n"
}

// tupleLets is a chain of lets that each hold the let before two times.
func tupleLets(steps int) string {
	var b strings.Builder
	b.WriteString("function main(): i32 {\n\tlet a0 = (1, 2);\n")
	for i := 1; i <= steps; i++ {
		fmt.Fprintf(&b, "\tlet a%d = (a%d, a%d);\n", i, i-1, i-1)
	}
	b.WriteString("\treturn 0;\n}\n")
	return b.String()
}

// A type of 4095 parts checks. The call that doubles it is the one E106, and
// no call around it reports a diagnostic.
func TestTypeSizeLimitOnNestedGenericCalls(t *testing.T) {
	if msg := checkSrc(t, nestedPairs(11)); msg != "" {
		t.Fatalf("11 levels: %s", msg)
	}
	start := time.Now()
	msg := checkSrc(t, nestedPairs(40))
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("40 levels took %v", took)
	}
	if n := strings.Count(msg, "type has more than 4096 parts"); n != 1 {
		t.Errorf("want one E106, got %d:\n%s", n, msg)
	}
	if strings.Contains(msg, "could not infer") {
		t.Errorf("an outer call reported E040:\n%s", msg)
	}
}

func TestTypeSizeLimitOnTupleLets(t *testing.T) {
	if msg := checkSrc(t, tupleLets(10)); msg != "" {
		t.Fatalf("10 steps: %s", msg)
	}
	msg := checkSrc(t, tupleLets(40))
	if n := strings.Count(msg, "type has more than 4096 parts"); n != 1 {
		t.Errorf("want one E106, got %d:\n%s", n, msg)
	}
}

// An empty array literal whose type comes from a written type over the depth
// limit adds no E106 of its own (#20372).
func TestTypeDepthLimitOnAnEmptyArrayOfAWrittenType(t *testing.T) {
	deep := "i32" + strings.Repeat("[]", 66)
	for _, body := range []string{
		"let b = Box[" + deep + "] { v: [] };",
		"let c: " + deep + " = [];",
		"let d: Box[" + deep + "] = Box { v: [] };",
		"let e = Box[" + deep + "] { v: [[]] };",
	} {
		msg := checkSrc(t, "struct Box[T] { v: T }\nfunction main(): i32 {\n\t"+body+"\n\treturn 0;\n}\n")
		if n := strings.Count(msg, "type nests deeper than 64 levels"); n != 1 {
			t.Errorf("%s: want one E106, got %d:\n%s", body, n, msg)
		}
	}
}

// A struct literal has an E106 only when its own type is over the depth limit:
// a written type argument or a destination over the limit has the E106.
func TestTypeDepthLimitOnAStructLiteral(t *testing.T) {
	deep := "i32" + strings.Repeat("[]", 66)
	t63 := "i32" + strings.Repeat("[]", 63)
	for _, tc := range []struct {
		body string
		want int
	}{
		{"let b = Box[" + deep + "] { v: [] };", 1},
		{"let d: Box[" + deep + "] = Box { v: [] };", 1},
		{"let d: Box[Box[" + deep + "]] = Box { v: Box { v: [] } };", 1},
		{"let b = Box[" + t63 + "] { v: x };", 1},
		{"let b = Box { v: x };", 1},
		{"let b: Box[" + t63 + "] = Box { v: x };", 2},
	} {
		msg := checkSrc(t, "struct Box[T] { v: T }\nfunction f(x: "+t63+"): i32 {\n\t"+tc.body+"\n\treturn 0;\n}\nfunction main(): i32 {\n\treturn 0;\n}\n")
		if n := strings.Count(msg, "type nests deeper than 64 levels"); n != tc.want {
			t.Errorf("%s: want %d E106, got %d:\n%s", tc.body, tc.want, n, msg)
		}
	}
}

// A generic call that takes a local over the limit adds no E040 (#20370).
func TestTypeSizeLimitOnTupleLetPassedToAGenericCall(t *testing.T) {
	src := "function id[T](x: T): T { return x; }\n" +
		strings.Replace(tupleLets(12), "\treturn 0;", "\tlet t = id(a11);\n\tlet u = id(a12);\n\treturn 0;", 1)
	msg := checkSrc(t, src)
	if n := strings.Count(msg, "type has more than 4096 parts"); n != 1 || strings.Contains(msg, "could not infer") {
		t.Errorf("want one E106 and no E040, got:\n%s", msg)
	}
}

// A generic call does not report its type parameter when the argument that
// binds the parameter has an error of its own.
func TestFailedArgumentDoesNotReportTypeParameter(t *testing.T) {
	msg := checkSrc(t, pairDecl+"function main(): i32 {\n\tlet x = pair(pair(nope));\n\treturn 0;\n}\n")
	if !strings.Contains(msg, `cannot find "nope"`) {
		t.Errorf("want E001, got:\n%s", msg)
	}
	if strings.Contains(msg, "could not infer") {
		t.Errorf("want no E040, got:\n%s", msg)
	}
}

// nested is a main function whose let has depth levels of open and close
// around core, with the annotation written before the value.
func nested(annotation, open, core, close string, depth int) string {
	return "function main(): i32 {\n\tlet x" + annotation + " = " +
		strings.Repeat(open, depth) + core + strings.Repeat(close, depth) + ";\n\treturn 0;\n}\n"
}

// A type of 64 levels checks. One level more is the one E106, on the first
// value that is over the limit, and the check of a much deeper value ends.
func TestTypeDepthLimit(t *testing.T) {
	deepType := func(depth int) string {
		return ": " + strings.Repeat("Option[", depth) + "i32" + strings.Repeat("]", depth)
	}
	cases := []struct {
		name   string
		accept string
		refuse string
		deep   string
	}{
		{"constructor", nested("", "Some(", "1", ")", 63), nested("", "Some(", "1", ")", 64), nested("", "Some(", "1", ")", 2000)},
		{"array literal", nested("", "[", "1", "]", 63), nested("", "[", "1", "]", 64), nested("", "[", "1", "]", 2000)},
		{"tuple", nested("", "(1, ", "2", ")", 63), nested("", "(1, ", "2", ")", 64), nested("", "(1, ", "2", ")", 2000)},
		{"written type", nested(deepType(63), "", "None", "", 0), nested(deepType(64), "", "None", "", 0), nested(deepType(2000), "", "None", "", 0)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if msg := checkSrc(t, tc.accept); msg != "" {
				t.Fatalf("64 levels: %s", msg)
			}
			msg := checkSrc(t, tc.refuse)
			if n := strings.Count(msg, "type nests deeper than 64 levels"); n != 1 {
				t.Errorf("65 levels: want one E106 for the depth, got %d:\n%s", n, msg)
			}
			start := time.Now()
			msg = checkSrc(t, tc.deep)
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("2000 levels took %v", took)
			}
			if n := strings.Count(msg, "type nests deeper than 64 levels"); n != 1 {
				t.Errorf("2000 levels: want one E106, got %d", n)
			}
		})
	}
}

const pDecl = "struct P[A, B] { a: A, b: B }\n"

// structLets is a chain of lets that each hold the let before in one more
// level of P.
func structLets(steps int) string {
	var b strings.Builder
	b.WriteString(pDecl + "function main(): i32 {\n\tlet a0 = 3;\n")
	for i := 1; i <= steps; i++ {
		fmt.Fprintf(&b, "\tlet a%d = P { a: 1, b: a%d };\n", i, i-1)
	}
	fmt.Fprintf(&b, "\tprint(a%d.a);\n\treturn 0;\n}\n", steps)
	return b.String()
}

// A struct literal whose type is over the depth limit has the E106 at the
// literal. A literal or a let that holds it has no diagnostic.
func TestTypeDepthLimitOnStructLiterals(t *testing.T) {
	if msg := checkSrc(t, structLets(63)); msg != "" {
		t.Fatalf("64 levels: %s", msg)
	}
	msg := checkSrc(t, structLets(70))
	if n := strings.Count(msg, "error"); n != 1 {
		t.Errorf("want one diagnostic, got %d:\n%s", n, msg)
	}
	if !strings.Contains(msg, "67:12: type nests deeper than 64 levels") {
		t.Errorf("want the E106 at the literal of a64, got:\n%s", msg)
	}
	msg = checkSrc(t, pDecl+nested("", "P { a: 1, b: ", "2", " }", 70))
	if n := strings.Count(msg, "error"); n != 1 {
		t.Errorf("want one diagnostic, got %d:\n%s", n, msg)
	}
	if !strings.Contains(msg, "3:88: type nests deeper than 64 levels") {
		t.Errorf("want the E106 at the literal of 64 levels, got:\n%s", msg)
	}
}

// A struct literal whose type holds a type parameter has no limit: a larger
// type at each call is the E107 of the generic function.
func TestStructLiteralWithATypeParameterHasNoLimit(t *testing.T) {
	src := pDecl + "function f[T](x: T): i32 {\n\tlet v = " +
		strings.Repeat("P { a: 1, b: ", 70) + "x" + strings.Repeat(" }", 70) +
		";\n\treturn v.a;\n}\n"
	if msg := checkSrc(t, src); msg != "" {
		t.Errorf("want no diagnostic, got:\n%s", msg)
	}
}

// A call of a function value whose type is over the depth limit has no E106.
// The lambda body that makes the type has it.
func TestCallOfOverLimitFunctionValueHasNoSecondE106(t *testing.T) {
	deep := "i32" + strings.Repeat("[]", 63)
	msg := checkSrc(t, "function g(x: "+deep+"): i32 {\n\tlet k = (v: "+deep+") => [v];\n\tlet z = k(x);\n\treturn 0;\n}\n")
	if n := strings.Count(msg, "type nests deeper than 64 levels"); n != 1 {
		t.Fatalf("want one E106, got %d:\n%s", n, msg)
	}
	if !strings.Contains(msg, "2:") || strings.Contains(msg, "3:") {
		t.Errorf("want the E106 on line 2 only, got:\n%s", msg)
	}
}
