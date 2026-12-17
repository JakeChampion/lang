package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// The sibling module keeps the escape rows of `without_last` quiet, so the
// parameter of `leaves` stays borrowed. The self tail call then makes a loop
// whose array joins that parameter with an owned array (#20479).
const linkedTakeModule = `pub struct Mark { tail: i32 }

pub enum Expr {
  Name(string),
  Call(Expr[])
}

pub struct ExprStmt { value: Expr }

pub enum Stmt {
  Expr(ExprStmt),
  Break(i32),
  Unknown(Mark)
}

pub function without_last(body: Stmt[]): Stmt[] {
  let out: Stmt[] = [];
  let i = 0;
  while (i + 1 < body.len()) {
    out = out.append(body[i]);
    i += 1;
  }
  return out;
}

pub function is_missing_tail(st: Stmt): boolean {
  if let Stmt.Unknown(m) = st {
    return m.tail == 7;
  }
  return false;
}
`

const linkedTakeMain = `import "./stmts";

struct Func { body: stmts.Stmt[] }

@noinline
function never_returns(e: stmts.Expr, bound: boolean): boolean {
  if let stmts.Expr.Name(n) = e {
    return bound && n == "exit";
  }
  return false;
}

function leaves(body: stmts.Stmt[], jumps: boolean, bound: boolean): boolean {
  if (body.len() == 0) {
    return false;
  }
  let last = body[body.len() - 1];
  match (last) {
    stmts.Stmt.Expr(x) => {
      return never_returns(x.value, bound);
    },
    stmts.Stmt.Break(_) => {
      return jumps;
    },
    stmts.Stmt.Unknown(_) => {
      return stmts.is_missing_tail(last) && leaves(stmts.without_last(body), jumps, bound);
    }
  }
}

@noinline
function exits(f: Func): boolean {
  return leaves(f.body, false, true);
}

@noinline
function trimmed(f: Func): i32 {
  return stmts.without_last(f.body).len();
}

@noinline
function made(tail: i32): Func {
  return Func { body: [stmts.Stmt.Unknown(stmts.Mark { tail: tail }), stmts.Stmt.Expr(stmts.ExprStmt { value: stmts.Expr.Name("x") })] };
}

function main(): i32 {
  let fd = made(7);
  if (exits(fd)) {
    return 1;
  }
  if (trimmed(fd) != 1) {
    return 2;
  }
  if let stmts.Stmt.Expr(x) = fd.body[1] {
    if let stmts.Expr.Name(n) = x.value {
      if (n == "x") {
        return 0;
      }
    }
  }
  return 3;
}
`

// The first pass of the loop reads the last element of the caller's array,
// which has a count of 1. The read must not take the element out of it.
func TestSelfHostTakeFromAnArrayLinkedToItsParameter(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	for name, source := range map[string]string{"main.fern": linkedTakeMain, "stmts.fern": linkedTakeModule} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, target := range selfHostFusionTargets {
		t.Run(target, func(t *testing.T) {
			for _, inline := range []string{"", "0"} {
				t.Run("inline="+inline, func(t *testing.T) {
					out, code := cli.exitOfFile(t, filepath.Join(dir, "main.fern"), target, nil, "FERN_SEM_INLINE="+inline, "FERN_LEAKCHECK=1")
					if code != 0 {
						t.Fatalf("exit %d, want 0\n%s", code, out)
					}
				})
			}
		})
	}
}
