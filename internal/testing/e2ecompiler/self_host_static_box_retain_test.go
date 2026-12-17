package e2ecompiler

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// Each loop appends a static box. A static box has an immortal count, so the
// loop needs no retain for it. filled appends the result of a call, which can
// be any box, so it keeps a retain: its own, or the retain of the reference
// fill kernel.
const staticBoxRetainSrc = `struct Rec { name: string, n: i32, tags: i32[] }
enum Shape { Dot, Box(i32, i32) }
@noinline function blank(): Rec { return Rec { name: "none", n: -1, tags: [] }; }
@noinline function filled(n: i32): Rec[] {
  let out: Rec[] = [];
  let none = blank();
  for i in 0..n { out = out.append(none); }
  return out;
}
@noinline function local_filled(n: i32): Rec[] {
  let out: Rec[] = [];
  let none = Rec { name: "none", n: -1, tags: [] };
  for i in 0..n { out = out.append(none); }
  return out;
}
@noinline function chosen(n: i32, wide: boolean): Shape[] {
  let out: Shape[] = [];
  let fill = if (wide) { Shape.Box(4, 5) } else { Shape.Dot };
  for i in 0..n { out = out.append(fill); }
  return out;
}
@noinline function rows(n: i32): i32[][] {
  let out: i32[][] = [];
  for i in 0..n { out = out.append([1, 2, 3]); }
  return out;
}
@noinline function shapes(n: i32): Shape[] {
  let out: Shape[] = [];
  for i in 0..n { out = out.append(if (i % 3 == 0) { Shape.Box(2, 3) } else { Shape.Dot }); }
  return out;
}
@noinline function picked(n: i32): Rec[] {
  let out: Rec[] = [];
  for i in 0..n {
    let r = if (i % 2 == 0) { Rec { name: "even", n: 0, tags: [7] } } else { Rec { name: "odd", n: 1, tags: [] } };
    out = out.append(r);
  }
  return out;
}
@noinline function bumped(r: Rec): Rec {
  return Rec { ...r, n: r.n + 10, tags: r.tags.append(9) };
}
@noinline function taken(own r: Rec): Rec {
  return Rec { ...r, n: r.n + 10, tags: r.tags.append(9) };
}
function main(): i32 {
  let a = filled(1000);
  let l = local_filled(1000);
  if (l.len() != 1000 || l[999].name != "none" || l[0].tags.len() != 0) { return 7; }
  for i in 0..a.len() {
    if (a[i].n != -1 || a[i].name != "none" || a[i].tags.len() != 0) { return 1; }
  }
  a = a.with(3, bumped(a[3]));
  if (a[3].n != 9 || a[3].tags.len() != 1 || a[4].n != -1 || a[4].tags.len() != 0) { return 2; }
  let t = taken(blank());
  if (t.n != 9 || t.tags.len() != 1 || blank().n != -1 || blank().tags.len() != 0) { return 3; }
  let r = rows(500);
  let row = r[7].with(1, 20);
  r = r.with(7, row);
  if (r[7][1] != 20 || r[8][1] != 2 || rows(1)[0][1] != 2) { return 4; }
  let s = shapes(30);
  let boxes = 0;
  for sh in s {
    match (sh) {
      Shape.Box(w, h) => { boxes += w * h; },
      Shape.Dot => {},
    }
  }
  if (boxes != 60) { return 5; }
  let c = chosen(10, true);
  let d = chosen(10, false);
  match (c[9]) {
    Shape.Box(w, h) => { if (w * h != 20) { return 8; } },
    Shape.Dot => { return 9; },
  }
  match (d[9]) {
    Shape.Box(w, h) => { return 10; },
    Shape.Dot => {},
  }
  let p = picked(40);
  let q = bumped(p[0]);
  if (q.n != 10 || q.tags.len() != 2 || p[0].n != 0 || p[0].tags.len() != 1 || p[2].tags.len() != 1 || p[1].name != "odd") { return 6; }
  print("static boxes ok");
  return 0;
}`

func TestSelfHostStaticBoxRetain(t *testing.T) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			bin := e2eharness.CompileSelfHostSource(t, target, staticBoxRetainSrc, []string{"FERN_SANITIZE=1", "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1"})
			out, err := runScaleTarget(t, target, bin).CombinedOutput()
			if err != nil {
				t.Fatalf("static boxes: %v\n%s", err, out)
			}
			if !strings.Contains(string(out), "static boxes ok") {
				t.Errorf("missing completed checks: %s", out)
			}
			assertBalancedCensus(t, string(out))
		})
	}
	cli := newStrictCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm := cli.emit(t, target, staticBoxRetainSrc)
		for _, name := range []string{"local_filled", "chosen", "rows", "shapes", "picked"} {
			if n := rcIncSites(fnText(t, asm, name)); n != 0 {
				t.Errorf("%s: %s retains a static box at %d sites", target, name, n)
			}
		}
		filled := fnText(t, asm, "filled")
		kernel := strings.Contains(filled, "__fn___fern_arr_fill_ref") && rcIncSites(fnText(t, asm, "__fern_arr_fill_ref")) != 0
		if rcIncSites(filled) == 0 && !kernel {
			t.Errorf("%s: filled does not retain the box that a call returns", target)
		}
	}
}
