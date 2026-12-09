package e2e

import "testing"

// Wide keys that differ only in their high 32 bits, negative keys, u64 keys
// near the top, and i64, f64 and f32 values: lookups, overwrite, copy on
// write, remove, and the keys and values columns.
const mapWideWordProg = `import "core/map";

function wide_keys(): i32 {
  let m: Map[i64, i64] = map_new(8);
  let i: i64 = 0;
  while (i < 64) {
    m = m.insert(i << 32 as i64, i * 3);
    m = m.insert(0 - i - 1, 0 - i);
    i += 1;
  }
  if (m.len() != 128) { return 1; }
  i = 0;
  while (i < 64) {
    if (m.get_or(i << 32 as i64, -1) != i * 3) { return 2; }
    if (m.get_or(0 - i - 1, 1) != 0 - i) { return 3; }
    i += 1;
  }
  if (m.contains((1 << 32 as i64) + 5)) { return 4; }
  m = m.insert(5 << 32 as i64, 99);
  if (m.len() != 128 || m.get_or(5 << 32 as i64, 0) != 99) { return 5; }
  let c = m;
  m = m.insert(7 << 32 as i64, 1000);
  if (c.get_or(7 << 32 as i64, 0) != 21 || m.get_or(7 << 32 as i64, 0) != 1000) { return 6; }
  m = m.remove(0);
  if (m.contains(0) || m.len() != 127 || !c.contains(0)) { return 7; }
  let ks: i64 = 0;
  for k in c.keys() {
    ks += k;
  }
  let want: i64 = 0;
  i = 0;
  while (i < 64) {
    want += (i << 32 as i64) - i - 1;
    i += 1;
  }
  if (ks != want) { return 8; }
  let vs: i64 = 0;
  for v in c.values() {
    vs += v;
  }
  if (vs != 3 * 2016 - 2016 + 99 - 15) { return 9; }
  match (c.get(3 << 32 as i64)) {
    Some(v) => { if (v != 9) { return 10; } },
    None => { return 11; }
  }
  match (c.get(3)) {
    Some(_) => { return 12; },
    None => {}
  }
  return 0;
}

function float_values(): i32 {
  let top: u64 = 18446744073709551615 as u64;
  let m: Map[u64, f64] = map_new(4);
  let i: i32 = 0;
  while (i < 20) {
    m = m.insert(top - i as u64, i as f64 + 0.5);
    i += 1;
  }
  let s: f64 = 0.0;
  for v in m.values() {
    s += v;
  }
  if (s != 200.0) { return 20; }
  match (m.get(top - 3 as u64)) {
    Some(v) => { if (v != 3.5) { return 21; } },
    None => { return 22; }
  }
  if (m.get_or(top - 40 as u64, 1.25) != 1.25) { return 23; }
  let ks: u64 = 0 as u64;
  for k in m.keys() {
    ks = ks ^ k;
  }
  let want: u64 = 0 as u64;
  i = 0;
  while (i < 20) {
    want = want ^ (top - i as u64);
    i += 1;
  }
  if (ks != want) { return 24; }
  let f: Map[i64, f32] = map_new(4);
  f = f.insert(1 << 40 as i64, 2.5 as f32);
  f = f.insert(-7, 0.25 as f32);
  let fs: f32 = 0.0 as f32;
  for v in f.values() {
    fs += v;
  }
  if (fs != 2.75 as f32) { return 25; }
  return 0;
}

function main(): i32 {
  let a = wide_keys();
  if (a != 0) { return a; }
  let b = float_values();
  if (b != 0) { return b; }
  return 42;
}
`

// A 64-bit word holds a wide key or value itself. A lookup then allocates
// nothing, where a cell for each key cost two allocations a lookup.
const mapWideWordLookupProg = `import "core/map";

function main(): i32 {
  let m: Map[i64, i64] = map_new(32);
  let i: i64 = 0;
  while (i < 16) {
    m = m.insert(i << 33 as i64, i);
    i += 1;
  }
  let s: i64 = 0;
  let r = 0;
  while (r < 2000) {
    s += m.get_or((r % 20) as i64 << 33 as i64, 1);
    if (m.contains(r as i64)) { s += 1; }
    r += 1;
  }
  m = m.insert(3 << 33 as i64, 7);
  if (m.len() != 16 || s != 12401) { return 1; }
  return 42;
}
`

func TestMapWideWordInterp(t *testing.T) {
	if got := runInterpExit(t, mapWideWordProg); got != 42 {
		t.Fatalf("interp got %d, want 42", got)
	}
}

func TestMapWideWordX86_64(t *testing.T) {
	if _, got := compileAndRunX86_64(t, mapWideWordProg); got != 42 {
		t.Fatalf("x86-64 got %d, want 42", got)
	}
}

func TestMapWideWordArm64(t *testing.T) {
	if _, got := compileAndRunArm64(t, mapWideWordProg); got != 42 {
		t.Fatalf("arm64 got %d, want 42", got)
	}
}

func TestMapWideWordWasm(t *testing.T) {
	if got := compileAndRunWasmbinMain(t, mapWideWordProg); got != 42 {
		t.Fatalf("wasm got %d, want 42", got)
	}
}

func checkWideLookupAllocs(t *testing.T, stderr string, code int) {
	t.Helper()
	if code != 42 {
		t.Fatalf("exit=%d, want 42\n%s", code, stderr)
	}
	allocs, frees, live := parseLeakCheckLine(t, stderr)
	if allocs != frees || live != 0 {
		t.Errorf("allocs=%d frees=%d live_bytes=%d, want balanced / 0", allocs, frees, live)
	}
	if allocs > 16 {
		t.Errorf("allocs=%d for 4000 lookups, want no allocation a lookup", allocs)
	}
}

func TestMapWideWordLookupAllocsX86_64(t *testing.T) {
	_, stderr, code := runLeakCheckX86_64(t, mapWideWordLookupProg)
	checkWideLookupAllocs(t, stderr, code)
}

func TestMapWideWordLookupAllocsArm64(t *testing.T) {
	_, stderr, code := runLeakCheckArm64(t, mapWideWordLookupProg)
	checkWideLookupAllocs(t, stderr, code)
}
