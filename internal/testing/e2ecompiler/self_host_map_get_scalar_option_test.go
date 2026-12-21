package e2ecompiler

import (
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A get of a map with scalar values reads the slot of its key. A call site
// that tests or matches the result makes no Option box, for a key that the
// map has and for a key that it does not have. A result that a function
// returns is still a box with the same value.
const mapGetScalarOptionProgram = `import "core/cmp";
import "core/map";
import "std/option";

@derive(cmp.Eq, cmp.Hash)
struct Point { x: i32, y: i32 }
struct Row { name: string, n: i32 }

@noinline function next_of(m: Map[string, i32], k: string): Option[i32] {
  let n = m.get(k)?;
  return Some(n + 1);
}
@noinline function escaped(m: Map[i32, i32], k: i32): Option[i32] { return m.get(k); }
@noinline function inspect(o: Option[i32], want: i32): boolean {
  match (o) { Some(v) => { return v == want; }, None => { return want == -1; } }
}
// The value of the first read stays after the map changes.
@noinline function read_then_write(m: Map[i32, i32], k: i32): i32 {
  let got = m.get(k);
  m = m.insert(k, 99).insert(k + 1000, 98);
  for i in 0..64 { m = m.insert(2000 + i, i); }
  match (got) { Some(n) => { return n + m.get_or(k, 0); }, None => { return -1 - m.get_or(k, 0); } }
}
@noinline function count_words(words: string[]): Map[string, i32] {
  let counts: Map[string, i32] = Map {};
  for w in words {
    match (counts.get(w)) {
      Some(n) => { counts = counts.insert(w, n + 1); },
      None => { counts = counts.insert(w, 1); }
    }
  }
  return counts;
}

function main(): i32 {
  let ints: Map[i32, i32] = Map {};
  ints = ints.insert(1, 0).insert(2, -7);
  let wide_vals: Map[i32, i64] = Map {};
  wide_vals = wide_vals.insert(1, 0i64).insert(2, -9000000000i64);
  let text: Map[string, i32] = Map {};
  text = text.insert("alpha-long-key", 7).insert("beta", 0);
  let flags: Map[i32, boolean] = Map {};
  flags = flags.insert(1, false).insert(2, true);
  let bytes: Map[i32, u8] = Map {};
  bytes = bytes.insert(1, 0u8).insert(2, 255u8);
  let reals: Map[i32, f64] = Map {};
  reals = reals.insert(1, 0.0).insert(2, 2.5);
  let singles: Map[i32, f32] = Map {};
  singles = singles.insert(1, 0.0f32).insert(2, 1.5f32);
  let sizes: Map[string, u64] = Map {};
  sizes = sizes.insert("alpha-long-key", 0u64).insert("beta", 18446744073709551615u64);
  let keyed: Map[Point, i32] = Map {};
  let here = Point { x: 3, y: 4 };
  let nowhere = Point { x: 5, y: 6 };
  keyed = keyed.insert(Point { x: 1, y: 2 }, 0).insert(here, 12);
  let wide_keys: Map[i64, i32] = Map {};
  wide_keys = wide_keys.insert(5i64, 1).insert(-9000000000i64, 0);

  let total = 0i64;
  let mark = __heap_alloc_count();
  for i in 0..100 {
    let k = 1 + i % 3;
    if let Some(n) = ints.get(k) { total += n as i64 + 1i64; }
    match (wide_vals.get(k)) { Some(n) => { total += n; }, None => { total += 3i64; } }
    total += text.get("alpha-long-key").unwrap_or(-5) as i64;
    total += text.get("gamma").unwrap_or(-5) as i64;
    if (text.get("beta").is_some()) { total += 11i64; }
    if (text.get("delta").is_none()) { total += 13i64; }
    if let Some(b) = flags.get(k) { if (b) { total += 17i64; } else { total += 19i64; } }
    if let Some(b) = bytes.get(k) { total += b as i64; }
    if let Some(x) = reals.get(k) { total += (x * 2.0) as i64 + 1i64; }
    if let Some(x) = singles.get(k) { total += (x * 2.0f32) as i64 + 1i64; }
    match (sizes.get("beta")) {
      Some(n) => { if (n == 18446744073709551615u64) { total += 23i64; } },
      None => { total += 1000000i64; }
    }
    if let Some(n) = sizes.get("alpha-long-key") { total += n as i64 + 1i64; }
    if let Some(n) = keyed.get(here) { total += n as i64; }
    if let Some(n) = keyed.get(nowhere) { total += 1000000i64; }
    let got = ints.get(k);
    let merged = if (i % 4 == 0) { None } else { got };
    if let Some(n) = merged { total += n as i64 + 31i64; }
  }
  if (__heap_alloc_count() != mark) { print("a matched get of a scalar value made a box"); return 1; }
  if (total != -296999982470i64) { print(f"total {total}"); return 2; }

  // A wide key is a cell on a target with 4-byte addresses. The lookup makes
  // the cell, so a get costs what a contains costs.
  let found = 0;
  mark = __heap_alloc_count();
  for i in 0..100 {
    if (wide_keys.contains(5i64)) { found += 1; }
    if (wide_keys.contains(6i64)) { found += 1000; }
    if (wide_keys.contains(-9000000000i64)) { found += 1; }
  }
  let key_cells = __heap_alloc_count() - mark;
  mark = __heap_alloc_count();
  for i in 0..100 {
    if let Some(n) = wide_keys.get(5i64) { found += n; }
    if let Some(n) = wide_keys.get(6i64) { found += 1000; }
    if let Some(n) = wide_keys.get(-9000000000i64) { found += n + 1; }
  }
  if (__heap_alloc_count() - mark != key_cells) { print("a matched get of a wide key made a box"); return 3; }
  if (found != 400) { return 4; }

  let names: Map[string, string] = Map {};
  names = names.insert("alpha-long-key", "a value that is long").insert("beta", "");
  let rows: Map[i32, Row] = Map {};
  rows = rows.insert(1, Row { name: "a row with a long name", n: 4 });
  let lens = 0;
  mark = __heap_alloc_count();
  for i in 0..100 {
    if let Some(s) = names.get("alpha-long-key") { lens += s.len(); }
    if let Some(s) = names.get("gamma") { lens += 1000; }
    match (names.get("beta")) { Some(s) => { lens += s.len() + 1; }, None => { lens += 1000; } }
    if let Some(r) = rows.get(1 + i % 2) { lens += r.name.len() + r.n; }
  }
  if (__heap_alloc_count() != mark) { print("a matched get of a boxed value made a box"); return 5; }
  if (lens != 100 * 20 + 100 + 50 * 26) { return 6; }

  match (next_of(text, "alpha-long-key")) { Some(n) => { if (n != 8) { return 7; } }, None => { return 8; } }
  match (next_of(text, "gamma")) { Some(_) => { return 9; }, None => {} }
  let kept = [escaped(ints, 2), escaped(ints, 9), escaped(ints, 1)];
  if (!inspect(kept[0], -7) || !inspect(kept[1], -1) || !inspect(kept[2], 0)) { return 10; }
  let fresh: Map[i32, i32] = Map {};
  fresh = fresh.insert(4, 40);
  if (read_then_write(fresh, 4) != 139) { return 11; }
  let empty: Map[i32, i32] = Map {};
  if (read_then_write(empty, 4) != -100) { return 12; }
  let counts = count_words(["to", "be", "or", "not", "to", "be"]);
  if (counts.get_or("to", 0) != 2 || counts.get_or("or", 0) != 1 || counts.len() != 4) { return 13; }
  // A key that the call builds is released after the lookup.
  let prefix = "alpha";
  let built = 0;
  for i in 0..10 {
    if let Some(n) = keyed.get(Point { x: 3, y: 4 + i % 2 }) { built += n; }
    if let Some(n) = text.get(prefix + "-long-key") { built += n; }
  }
  if (built != 5 * 12 + 10 * 7) { return 14; }
  if (__rc_underflow_count() != 0) { return 15; }
  return 0;
}
`

func TestSelfHostMapGetScalarOption(t *testing.T) {
	for _, target := range selfHostFusionTargets {
		t.Run(target, func(t *testing.T) {
			bin := e2eharness.CompileSelfHostSource(t, target, mapGetScalarOptionProgram, []string{"FERN_LEAKCHECK=1", "FERN_IR_VERIFY=1"})
			out, err := runScaleTarget(t, target, bin).CombinedOutput()
			if err != nil {
				t.Fatalf("map get: %v\n%s", err, out)
			}
			var allocs, frees, live int64
			if _, err := fmtSscan(leakSummaryLine(string(out)), &allocs, &frees, &live); err != nil || allocs == 0 || allocs != frees || live != 0 {
				t.Fatalf("map get ownership: %v\n%s", err, out)
			}
		})
	}
}
