package e2ecompiler

import (
	"fmt"
	"strings"
	"testing"
)

// writtenSelfUpdateProgram assigns `value` to the local `t` in one branch and
// moves `t` to an `own` receiver in the other. Found has an `own` method, so
// a field of that type can hold a handle. main gives 0 when run gives `want`.
func writtenSelfUpdateProgram(value string, want int) string {
	return fmt.Sprintf(`struct Found { places: i32[], trailer: i32[] }
struct Two { a: Found, b: Found }

function (own t: Two) step(): (Two, i32) {
  return (t, 1);
}

function (own f: Found) count(): i32 {
  return f.places.len();
}

function run(n: i32, other: Two): i32 {
  let t = Two { a: Found { places: [1], trailer: [] }, b: Found { places: [], trailer: [] } };
  let fresh = Found { places: [2, 3], trailer: [] };
  if (n %% 3 == 0) {
    let (after, k) = t.step();
    t = after;
  } else {
    t = %s;
  }
  return t.b.places.len() + t.a.places.len();
}

function main(): i32 {
  return run(40, Two { a: Found { places: [], trailer: [] }, b: Found { places: [], trailer: [] } }) - %d;
}
`, value, want)
}

// A literal that keeps each field of its own target is a self-update, as the
// spread form is, so the local still owns its value at the `own` call (#21357).
func TestSelfHostWrittenSelfUpdateRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, `struct Found { places: i32[], trailer: i32[] }
struct Search { found: Found, waste: i64 }

function (own s: Search) step(i: i32): (Search, i32) {
  return (Search { found: Found { places: s.found.places.append(i), trailer: s.found.trailer }, waste: s.waste }, i + 1);
}

function (own f: Found) count(): i32 {
  return f.places.len();
}

function run(n: i32): i32 {
  let s = Search { found: Found { places: [7], trailer: [] }, waste: 10i64 };
  for k in 0..n {
    if (k % 3 == 0) {
      let (after, to) = s.step(k);
      s = after;
    } else {
      s = Search { found: s.found, waste: s.waste + 1i64 };
    }
  }
  return s.found.places.len() * 100 + s.waste as i32;
}

function main(): i32 {
  if (run(7) != 414) {
    return 1;
  }
  return 0;
}
`)
	for _, value := range []string{"Two { a: t.a, b: t.b }", "Two { a: t.a, b: fresh }", "Two { a: t.b, b: t.a }"} {
		want := 1
		if strings.Contains(value, "fresh") {
			want = 3
		}
		t.Run(value, func(t *testing.T) {
			selfHostExitsZeroOnEveryTarget(t, writtenSelfUpdateProgram(value, want))
		})
	}
}

// The literal takes each field of its target one time at most, and it takes
// no field of a borrowed value.
func TestSelfHostWrittenSelfUpdateRefusals(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, value := range []string{"Two { a: t.a, b: t.a }", "Two { a: other.a, b: t.b }"} {
		t.Run(value, func(t *testing.T) {
			src := writeSelfHostProgram(t, writtenSelfUpdateProgram(value, 0))
			out, err := cli.compileCmd("x86-64-linux", src+".s", src, "-emit", "asm").CombinedOutput()
			if err == nil || !strings.Contains(string(out), "E051") {
				t.Fatalf("want E051, got err=%v\n%s", err, out)
			}
		})
	}
}

// valueArmSelfUpdateProgram assigns `value` to the `own` parameter `s`.
// Shown can hold a part of Program, so the result of a call with a borrowed
// Program can be a loan. main gives 0 when each call gave its outline.
func valueArmSelfUpdateProgram(value string) string {
	return fmt.Sprintf(`struct Path { verbs: u8[], points: f64[] }

function path(): Path {
  return Path { verbs: [], points: [] };
}

function (own p: Path) with_path(q: Path, k: f64): Path {
  let verbs = p.verbs;
  let points = p.points;
  p = Path { verbs: [], points: [] };
  for verb in q.verbs {
    verbs = verbs.append(verb);
  }
  for x in q.points {
    points = points.append(x * k);
  }
  return Path { verbs: verbs, points: points };
}

struct Outlines { outlines: Path[], n: i32 }

enum Program { Absent, Drawn(Outlines) }

function (p: Program) path(g: i32): Path {
  match (p) {
    Absent => {
      return path();
    },
    Drawn(f) => {
      return if (g < f.outlines.len()) { f.outlines[g] } else { path() };
    }
  }
}

struct Shown { path: Path, n: i32 }

function (own s: Shown) with_outline(p: Program, g: i32): Shown {
  let Shown { path, n } = s;
  let outline = p.path(g);
  return Shown { path: path.with_path(outline, 2.0), n: n + outline.verbs.len() };
}

struct Face { program: Program, k: i32 }

function (own s: Shown) with_code(c: Face, g: i32, twice: boolean): Shown {
  if (g >= 0) {
    s = %s;
  }
  return s;
}

function main(): i32 {
  let c = Face { program: Drawn(Outlines { outlines: [Path { verbs: [1u8], points: [1.0, 2.0] }, Path { verbs: [1u8, 2u8], points: [3.0, 4.0, 5.0, 6.0] }], n: 2 }), k: 0 };
  let s = Shown { path: path(), n: 0 };
  s = s.with_code(c, 0, false);
  s = s.with_code(c, 0, true);
  if (s.n != 3 || s.path.points.len() != 6 || s.path.points[5] != 12.0) {
    return 1;
  }
  return 0;
}
`, value)
}

// A value `if`, `match` or block whose arms are each a self-update of the
// target is a self-update, as each arm is when it is a statement (#21624).
func TestSelfHostValueArmSelfUpdateRuns(t *testing.T) {
	for _, value := range []string{
		"s.with_outline(c.program, if (twice) { g + 1 } else { g })",
		"if (twice) { s.with_outline(c.program, g + 1) } else { s.with_outline(c.program, g) }",
		"match (twice) { true => s.with_outline(c.program, g + 1), false => s.with_outline(c.program, g) }",
		"if (twice) { match (g) { 0 => s.with_outline(c.program, 1), _ => s } } else { s.with_outline(c.program, g) }",
		"{ let n = if (twice) { g + 1 } else { g }; s.with_outline(c.program, n) }",
	} {
		t.Run(value, func(t *testing.T) {
			selfHostExitsZeroOnEveryTarget(t, valueArmSelfUpdateProgram(value))
		})
	}
}

// An arm that is not a self-update of the target keeps the diagnostic.
func TestSelfHostValueArmSelfUpdateRefusals(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, value := range []string{
		"if (twice) { s.with_outline(c.program, g + 1) } else { Shown { path: c.program.path(g), n: 1 } }",
		"match (twice) { true => Shown { path: c.program.path(g + 1), n: 2 }, false => s.with_outline(c.program, g) }",
		"{ let n = g + 1; Shown { path: c.program.path(n), n: 1 } }",
	} {
		t.Run(value, func(t *testing.T) {
			src := writeSelfHostProgram(t, valueArmSelfUpdateProgram(value))
			out, err := cli.compileCmd("x86-64-linux", src+".s", src, "-emit", "asm").CombinedOutput()
			if err == nil || !strings.Contains(string(out), "E051") {
				t.Fatalf("want E051, got err=%v\n%s", err, out)
			}
		})
	}
}
