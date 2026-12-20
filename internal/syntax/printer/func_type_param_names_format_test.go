package printer

import "testing"

func TestFormatKeepsTheParameterNamesOfAFunctionType(t *testing.T) {
	const source = `struct Holder { cb: (x: i64, y: string) => i64 }

function call2(f: (a: i64, own b: string) => i64, g: (i64, n: i64) => (m: i64) => i64, h: once (k: i64) => i64): i64 {
  return f(1, "s");
}

function main(): i32 {
  let f: (x: i64, own y: string) => i64 = (x: i64, own y: string) => x + y.len();
  let fs: ((q: i64) => i64)[] = [];
  let g = f as (p: i64, own s: string) => i64;
  return (g(1, "s") + fs.len()) as i32;
}
`
	if got := formatSrc(t, source); got != source {
		t.Fatalf("the format changed the source:\n%s", got)
	}
	mustCheck(t, source, "source")
}

func TestFormatPutsASpaceAfterTheColonOfAFunctionTypeParameter(t *testing.T) {
	const source = "function ap(f: (x:i64, own y:string) => i64): i64 {\n  return f(1, \"a\");\n}\n"
	const want = "function ap(f: (x: i64, own y: string) => i64): i64 {\n  return f(1, \"a\");\n}\n"
	if got := formatSrc(t, source); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
