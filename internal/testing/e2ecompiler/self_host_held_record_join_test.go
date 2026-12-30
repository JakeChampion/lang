package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A phi can join a record that the function builds with a record that a
// field or a tuple holds. A read of a scalar field of the phi then reads the
// field of the held record after the held record, and the built record has
// no box. A read of a counted field keeps the phi whole, and so does a whole
// use of the phi.
//
// A loop that carries the record to a whole use builds the record of a turn
// in the box of the turn before. A split of its reads loses that box: such a
// loop made 528 boxes in 200 calls, and it makes 220 with the phi whole.
const heldRecordJoinLib = `pub struct Color { r: i32, g: i32, b: i32, none: bool }

pub struct Lookup { parts: i32, data: u8[], flat: Color }

pub struct Named { name: string, at: i32 }

pub struct Shelf { first: Named, count: i32 }

@inline function (l: Lookup) color(i: i32): Color {
  if (l.parts == 1) {
    let v = l.data[i] as i32;
    return Color { r: v, g: v, b: v, none: false };
  }
  if (l.parts == 0) {
    return l.flat;
  }
  return Color { r: l.data[3 * i] as i32, g: l.data[3 * i + 1] as i32, b: l.data[3 * i + 2] as i32, none: true };
}

@noinline pub function level(l: Lookup, i: i32): i32 {
  let c = l.color(i);
  return c.r + 2 * c.g + 3 * c.b + if (c.none) { 1000 } else { 0 };
}

@noinline pub function two(l: Lookup, i: i32): i32 {
  let (a, b) = (l.color(i), l.color(i + 1));
  return a.r * 7 + b.g;
}

@noinline pub function of_pair(held: (Color, i32), fresh: bool): i32 {
  let c = if (fresh) { Color { r: held.1, g: 2, b: 3, none: false } } else { held.0 };
  return c.r + c.g + c.b;
}

// A loop carries the record. The record of a turn is new or is the held one.
@noinline pub function carried(l: Lookup, count: i32): i32 {
  let c = Color { r: 1, g: 1, b: 1, none: false };
  let sum = 0;
  for k in 0..count {
    c = if (k % 3 == 0) { l.flat } else { Color { r: c.r + k, g: c.g + 1, b: k, none: false } };
    sum += c.r + c.g + c.b;
  }
  return sum;
}

// The result has the record whole, so the loop keeps the record whole.
@noinline pub function again(l: Lookup, count: i32): (Color, i32) {
  let c = Color { r: 0, g: 0, b: 0, none: false };
  let acc = 0;
  for k in 0..count {
    c = if (k % 4 == 0) { l.flat } else { Color { r: c.r + 1, g: c.g, b: k, none: false } };
    acc += c.r + c.g;
  }
  return (c, acc);
}

@noinline function whole(c: Color): i32 {
  return c.r - c.b;
}

// One read of the phi is a field, and one use is the whole record.
@noinline pub function kept(l: Lookup, i: i32): i32 {
  let c = l.color(i);
  return c.g + whole(c);
}

// The scalar field has no box to read. The string keeps the record whole.
@noinline pub function named(s: Shelf, fresh: bool, text: string): i32 {
  let n = if (fresh) { Named { name: text, at: 5 } } else { s.first };
  return n.at + n.name.len();
}

@noinline pub function at_of(s: Shelf, fresh: bool, at: i32): i32 {
  let n = if (fresh) { Named { name: "new", at: at } } else { s.first };
  return n.at;
}
`

const heldRecordJoinMain = `import "std/bench";
import "./lib";

function main(): i32 {
  let data: u8[] = [];
  for i in 0..64 {
    data = data.append((i * 5 + 1) as u8);
  }
  let flat = lib.Color { r: 40, g: 50, b: 60, none: false };
  let gray = lib.Lookup { parts: 1, data: data, flat: flat };
  let held = lib.Lookup { parts: 0, data: data, flat: flat };
  let rgb = lib.Lookup { parts: 3, data: data, flat: flat };
  let shelf = lib.Shelf { first: lib.Named { name: "held", at: 9 }, count: 1 };
  let text = "text" + data.len().to_string();
  let pair = (flat, 7);
  let total = 0;
  let a0: i64 = bench.alloc_count();
  for k in 0..200 {
    let i = k % 10;
    total += lib.level(gray, i) + lib.level(held, i) + lib.level(rgb, i);
    total += lib.two(gray, i) + lib.two(held, i) + lib.two(rgb, i);
    total += lib.of_pair(pair, k % 2 == 0) + lib.carried(held, k % 7);
    total += lib.at_of(shelf, k % 2 == 0, k);
  }
  let a1: i64 = bench.alloc_count();
  for k in 0..200 {
    total += lib.kept(gray, k % 10) + lib.kept(held, k % 10) + lib.named(shelf, k % 2 == 0, text);
  }
  let a2: i64 = bench.alloc_count();
  for k in 0..200 {
    let (c, v) = lib.again(held, k % 9);
    total += v + c.b;
  }
  let a3: i64 = bench.alloc_count();
  print(total.to_string() + " " + (a3 - a2).to_string());
  if (lib.level(gray, 2) != 66 || lib.level(held, 2) != 320 || lib.level(rgb, 2) != 1226) {
    return 1;
  }
  if (lib.two(gray, 2) != 93 || lib.two(held, 2) != 330 || lib.two(rgb, 2) != 268) {
    return 1;
  }
  if (lib.of_pair(pair, true) != 12 || lib.of_pair(pair, false) != 150 || lib.carried(held, 6) != 695) {
    return 1;
  }
  if (lib.kept(gray, 2) != 11 || lib.kept(held, 2) != 30 || lib.kept(rgb, 2) != 26) {
    return 1;
  }
  if (lib.named(shelf, true, text) != 11 || lib.named(shelf, false, text) != 13 || lib.at_of(shelf, true, 3) != 3 || lib.at_of(shelf, false, 3) != 9) {
    return 1;
  }
  if (a1 - a0 != 0) {
    print("allocs " + (a1 - a0).to_string());
    return 2;
  }
  if (a3 - a2 > 260) {
    return 3;
  }
  return 0;
}
`

func TestSelfHostHeldRecordJoin(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "lib.fern"), []byte(heldRecordJoinLib), 0o644); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(src, []byte(heldRecordJoinMain), 0o644); err != nil {
				t.Fatal(err)
			}
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value, 2: a record that a phi joins with a held record took a box, 3: a loop that carries a record lost the reuse of its box)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}
