package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const constantArgumentSrc = `import "std/process";
enum Shape { Dot, Box(i32), Line(i32, i32) }
struct Options { level: i32, strict: bool }
@noinline function mode(x: i32, m: i32): i32 {
  if m == 1 { return x * 3; }
  let t = 0;
  for i in 0..x { t += i * m; }
  t
}
@noinline function two(x: i32, m: i32): i32 { if m == 1 { x + 1 } else { x * m } }
@noinline function taken(x: i32, flag: bool): i32 { if flag { x + 7 } else { x * 7 } }
@noinline function apply(f: (i32, bool) => i32, x: i32): i32 { f(x, x > 3) }
@noinline function arm(o: Option[i32], x: i32): i32 { match o { Some(v) => v * x, None => x + 5 } }
@noinline function arms(o: Option[i32], x: i32): i32 { match o { Some(v) => v * x, None => x + 5 } }
@noinline function area(s: Shape, x: i32): i32 { match s { Dot => x, Box(a) => a * x, Line(a, b) => a + b * x } }
@noinline function areas(s: Shape, x: i32): i32 { match s { Dot => x, Box(a) => a * x, Line(a, b) => a + b * x } }
@noinline function field(o: Options, x: i32): i32 { if o.strict { x * 9 } else { x + o.level } }
function main(): i32 {
  let n = process.arguments().len();
  let r = mode(n, 1) + mode(n + 4, 1) + two(n, 1) + two(n, 2) + taken(n, true) + apply(taken, n);
  r = r + arm(Some(n), 3) + arm(Some(r), n) + arms(Some(n), 3) + arms(None, n);
  r = r + area(Box(n), 3) + area(Box(r), n) + areas(Box(n), 3) + areas(Line(n, r), n);
  r + field(Options { level: 3, strict: false }, n) + field(Options { level: 3, strict: false }, r)
}
`

// A parameter that each call gives the same constant is gone, with its test
// and the arm that cannot run. A parameter with two constants stays, and so
// does a parameter of a function that a function value calls. An Option that is
// Some at each call keeps one arm, and so does an enum with one variant.
func TestSelfHostConstantArgument(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(constantArgumentSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tg := range []struct{ target, branch string }{
		{"x86-64-linux", `(?m)^\s+(j[a-z]+|cmov[a-z]+) `},
		{"arm64-linux", `(?m)^\s+(b\.[a-z]+|cbn?z|tbn?z|csel|csinc) `},
		{"wasm32-wasi", `\b(if|br_if|select)\b`},
	} {
		t.Run(tg.target, func(t *testing.T) {
			text, err := os.ReadFile(cli.emit(t, src, tg.target))
			if err != nil {
				t.Fatal(err)
			}
			body := func(fn string) string {
				if tg.target != "wasm32-wasi" {
					return selfHostFnBody(t, text, fn)
				}
				_, rest, found := strings.Cut(string(text), "(func $"+fn+" ")
				if !found {
					t.Fatalf("no function %s in the module", fn)
				}
				out, _, _ := strings.Cut(rest, "\n  (func ")
				return out
			}
			branches := regexp.MustCompile(tg.branch)
			for _, fn := range []string{"mode", "field", "arm", "area"} {
				if b := body(fn); branches.MatchString(b) {
					t.Errorf("%s tests a constant argument:\n%s", fn, b)
				}
			}
			for _, fn := range []string{"two", "taken", "arms", "areas"} {
				if b := body(fn); !branches.MatchString(b) {
					t.Errorf("%s has no test of its argument:\n%s", fn, b)
				}
			}
			if tg.target == "wasm32-wasi" {
				if n := strings.Count(strings.SplitN(body("mode"), "\n", 2)[0], "i32"); n != 2 {
					t.Errorf("mode takes more than one parameter: %s", strings.SplitN(body("mode"), "\n", 2)[0])
				}
			}
		})
	}
}
