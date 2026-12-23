package e2ecompiler

import (
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// An Option of a tuple, of a map or of a boxed Option is its payload or
// null, so a get of a map with such values makes no box, and a function can
// return the result with no box. An Option of an enum of unit variants that
// stays in one body is a flag and a payload. The program returns the number
// of its first wrong count or value.
const mapGetBoxlessOptionProgram = `import "core/map";
import "std/option";

enum Color { Red, Green, Blue }
struct Row { color: Option[Color], pair: Option[(i32, i32)], tags: Option[Map[i32, i32]], deep: Option[Option[i32]] }

@noinline function color_of(m: Map[i32, Color], k: i32): Option[Color] { return m.get(k); }
@noinline function pair_of(m: Map[i32, (i32, i32)], k: i32): Option[(i32, i32)] { return m.get(k); }
@noinline function tags_of(m: Map[i32, Map[i32, i32]], k: i32): Option[Map[i32, i32]] { return m.get(k); }
@noinline function deep_of(m: Map[i32, Option[i32]], k: i32): Option[Option[i32]] { return m.get(k); }
@noinline function text_of(m: Map[i32, Option[string]], k: i32): Option[Option[string]] { return m.get(k); }
@noinline function first_of(m: Map[i32, (i32, i32)], k: i32): Option[i32] {
  let p = m.get(k)?;
  return Some(p.0);
}
@noinline function color_score(o: Option[Color]): i32 {
  match (o) { Some(Red()) => { return 1; }, Some(Green()) => { return 2; }, Some(Blue()) => { return 3; }, None => { return 10; } }
}
@noinline function deep_score(o: Option[Option[i32]]): i32 {
  match (o) { Some(Some(n)) => { return 100 + n; }, Some(None()) => { return 50; }, None => { return 1; } }
}
@noinline function text_score(o: Option[Option[string]]): i32 {
  match (o) { Some(Some(s)) => { return 100 + s.len(); }, Some(None()) => { return 50; }, None => { return 1; } }
}
@noinline function row_score(r: Row): i32 {
  let n = color_score(r.color) + deep_score(r.deep);
  match (r.pair) { Some(p) => { n += p.0 * 10 + p.1; }, None => { n += 7; } }
  match (r.tags) { Some(m) => { n += 1000 + m.len(); }, None => { n += 2000; } }
  return n;
}

function main(): i32 {
  let colors: Map[i32, Color] = Map {};
  // Red is the variant of index 0, so the map has a stored zero.
  colors = colors.insert(1, Red).insert(2, Green).insert(3, Blue);
  let pairs: Map[i32, (i32, i32)] = Map {};
  pairs = pairs.insert(1, (0, 0)).insert(2, (3, 4));
  let inner: Map[i32, i32] = Map {};
  let nested: Map[i32, Map[i32, i32]] = Map {};
  nested = nested.insert(1, inner).insert(2, inner.insert(4, 5));
  let deep: Map[i32, Option[i32]] = Map {};
  deep = deep.insert(1, None).insert(2, Some(0)).insert(3, Some(7));
  let texts: Map[i32, Option[string]] = Map {};
  texts = texts.insert(1, None).insert(2, Some("")).insert(3, Some("x"));

  let total = 0;
  let a = __heap_alloc_count();
  for i in 0..100 {
    match (colors.get(i % 5)) { Some(Red()) => { total += 1; }, Some(Green()) => { total += 2; }, Some(Blue()) => { total += 3; }, None => { total += 10; } }
  }
  if (__heap_alloc_count() != a) { return 1; }
  if (total != 20 * (10 + 1 + 2 + 3 + 10)) { return 2; }

  total = 0;
  for i in 0..100 {
    if let Some(p) = pairs.get(i % 4) { total += 1 + p.0 * 10 + p.1; }
    if (pairs.get(i % 4).is_none()) { total += 1000; }
  }
  if (__heap_alloc_count() != a) { return 3; }
  if (total != 25 * (1000 + 1 + 35 + 1000)) { return 4; }

  total = 0;
  for i in 0..100 {
    match (nested.get(i % 4)) { Some(m) => { total += 10 + m.len(); }, None => { total += 1; } }
  }
  if (__heap_alloc_count() != a) { return 5; }
  if (total != 25 * (1 + 10 + 11 + 1)) { return 6; }

  total = 0;
  for i in 0..100 {
    match (deep.get(i % 5)) { Some(Some(n)) => { total += 100 + n; }, Some(None()) => { total += 50; }, None => { total += 1; } }
  }
  if (__heap_alloc_count() != a) { return 7; }
  if (total != 20 * (1 + 50 + 100 + 107 + 1)) { return 8; }

  // A result that a function returns has the same value.
  total = 0;
  for i in 0..100 {
    total += deep_score(deep_of(deep, i % 5));
    match (pair_of(pairs, i % 4)) { Some(p) => { total += p.0 * 10 + p.1; }, None => { total += 3; } }
    match (tags_of(nested, i % 4)) { Some(m) => { total += m.len(); }, None => { total += 2; } }
    total += first_of(pairs, i % 4).unwrap_or(-5);
  }
  if (__heap_alloc_count() != a) { return 9; }
  if (total != 20 * (1 + 50 + 100 + 107 + 1) + 25 * (3 + 0 + 34 + 3) + 25 * (2 + 0 + 1 + 2) + 25 * (-5 + 0 + 3 - 5)) { return 10; }

  total = 0;
  for i in 0..100 {
    total += color_score(color_of(colors, i % 5)) + text_score(text_of(texts, i % 5));
  }
  if (total != 20 * (10 + 1 + 2 + 3 + 10) + 20 * (1 + 50 + 100 + 101 + 1)) { return 11; }

  let rows: Row[] = [
    Row { color: None, pair: None, tags: None, deep: None },
    Row { color: Some(Red), pair: Some((0, 0)), tags: Some(inner), deep: Some(None) },
    Row { color: colors.get(3), pair: pairs.get(2), tags: nested.get(2), deep: deep.get(2) },
  ];
  total = 0;
  for r in rows {
    total += row_score(r);
  }
  if (total != (10 + 1 + 7 + 2000) + (1 + 50 + 0 + 1000) + (3 + 100 + 34 + 1001)) { return 12; }
  print(f"ok {total}");
  return 0;
}
`

func TestSelfHostMapGetBoxlessOption(t *testing.T) {
	for _, target := range selfHostFusionTargets {
		t.Run(target, func(t *testing.T) {
			bin := e2eharness.CompileSelfHostSource(t, target, mapGetBoxlessOptionProgram, []string{"FERN_LEAKCHECK=1", "FERN_IR_VERIFY=1"})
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
