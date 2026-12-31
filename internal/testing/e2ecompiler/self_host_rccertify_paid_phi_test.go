package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Each loop walks down from the parameter `e`, and keeps each call that it
// meets in an array. The phi of the walk pays for each push with a retain, so
// it holds no unit, and the caller keeps the unit of `e`.
func TestSelfHostRcCertifyPhiThatPaysForItsSpends(t *testing.T) {
	const header = `struct Call { callee: Expr, line: i32 }
struct Field { obj: Expr }
struct Ident { name: string }
enum Expr { ECall(Call), EField(Field), EIdent(Ident) }
struct Typed { e: Expr, n: i32 }

@inline
function long(e: Expr): bool {
  let read: Call[] = [];
  let at = e;
  while true {
    let ECall(c) = at else {
      break;
    };
    let EField(fa) = c.callee else {
      break;
    };
    read = read.append(c);
    at = fa.obj;
  }
  return read.len() > 2;
}

@noinline
function size(e: Expr): i32 {
  return match e {
    ECall(c) => 1 + size(c.callee),
    EField(f) => size(f.obj),
    EIdent(_) => 1,
  };
}

`
	const main = `
function main(): i32 {
  let e: Expr = EIdent(Ident { name: "m" });
  for i in 0..4 {
    e = ECall(Call { callee: EField(Field { obj: e }), line: i + 1 });
  }
  return outer(e).n + outer(e).n + size(e) - 15;
}
`
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct{ name, outer string }{
		{"a release after the walk", `@noinline
function outer(e: Expr): Typed {
  let n = if long(e) { size(e) } else { 0 };
  return Typed { e: EIdent(Ident { name: "x" }), n: n };
}
`},
		{"a return after the walk", `@noinline
function outer(e: Expr): Typed {
  let n = if long(e) { 5 } else { 0 };
  return Typed { e: e, n: n };
}
`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(header+tc.outer+main), 0o644); err != nil {
				t.Fatal(err)
			}
			out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
			if code != 0 {
				t.Fatalf("mutate compile: exit %d\n%s", code, out)
			}
			if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census outer tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
				t.Fatalf("outer: want every value proved and no finding:\n%s", out)
			}
			m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants outer refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
			if m == nil || m[1] != "0" {
				t.Fatalf("mutants of outer: want none missed:\n%s", out)
			}
		})
	}
}
