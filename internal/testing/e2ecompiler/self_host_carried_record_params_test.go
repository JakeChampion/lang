package e2ecompiler

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// fill lends its record to probe, gives it to emit on one path, and carries it
// through a loop on the other. The loop carries the fields apart. The record
// that probe and emit take is the parameter itself, so fill allocates nothing,
// as its fip claim requires.
const carriedRecordLentSrc = `struct Db { capacity: i32, key_bytes: i32, value_bytes: i32, batch: i32, slots: i32, live: i32, out_count: i32, refused: boolean, used: i32[], hashes: i64[], keys: u8[], values: u8[], output: u8[] }
@noinline fip function probe(db: Db, k: i32): i32 { return db.used[0] + k; }
fip function emit(own db: Db, x: i32): Db {
  return Db { ...db, out_count: db.out_count + x };
}
fip function fill(own db: Db, k: i32): Db {
  let s = probe(db, k);
  if (s < 0) {
    return emit(db, 3);
  }
  let i = 0;
  while (i < k) {
    db = Db { ...db, used: db.used.with(i, s) };
    i += 1;
  }
  return db;
}
function db_of(first: i32): Db {
  return Db { capacity: 1, key_bytes: 1, value_bytes: 8, batch: 1, slots: 2, live: 0, out_count: 0, refused: false, used: [first, 0, 0], hashes: [0i64], keys: [0 as u8], values: [0 as u8], output: [] };
}
function main(): i32 {
  let db = fill(db_of(1), 3);
  if (db.used[2] != 4 || db.out_count != 0) { return 1; }
  let refused = fill(db_of(-10), 3);
  if (refused.out_count != 3 || refused.used[1] != 0) { return 2; }
  print("carried record lent ok");
  return 0;
}`

// wire calls itself in tail position, so a loop carries its borrowed record.
// A record built from the fields of a borrowed parameter has no box to reuse,
// so the loop keeps the record whole and a call allocates nothing.
const carriedRecordBorrowedSrc = `struct Resp { status: i32, headers: string[], body: string, trailers: string[], a: i32, b: i32, c: i32, d: i32, e: i64, f: i64, g: boolean, h: string }
@noinline function sink(r: Resp): i32 { return r.status + r.headers.len() + r.body.len(); }
@noinline function wire(r: Resp, tries: i32): i32 {
  if (r.status < 0 || r.trailers.len() > 2) {
    return wire(Resp { status: 500, headers: [], body: "", trailers: [], a: 0, b: 0, c: 0, d: 0, e: 0i64, f: 0i64, g: false, h: "" }, tries + 1);
  }
  if (r.status == 304) {
    return -sink(r);
  }
  return sink(r) + tries;
}
@noinline function names(n: i32): string[] {
  let out: string[] = [];
  for i in 0..n { out = out.append("h"); }
  return out;
}
function main(): i32 {
  let ok = Resp { status: 200, headers: names(2), body: "hello", trailers: [], a: 1, b: 2, c: 3, d: 4, e: 5i64, f: 6i64, g: true, h: "x" };
  let bad = Resp { status: -1, headers: [], body: "", trailers: [], a: 0, b: 0, c: 0, d: 0, e: 0i64, f: 0i64, g: false, h: "" };
  let before = __heap_alloc_count();
  let total = 0;
  for i in 0..100 { total += wire(ok, 0); }
  let allocs = __heap_alloc_count() - before;
  if (total != 20700) { return 1; }
  if (wire(bad, 0) != 501) { return 2; }
  if (allocs != 0) { return 3; }
  print("carried record borrowed ok");
  return 0;
}`

func TestSelfHostCarriedRecordLentParam(t *testing.T) {
	runCarriedRecordParam(t, carriedRecordLentSrc, "carried record lent ok")
}

func TestSelfHostCarriedRecordBorrowedParam(t *testing.T) {
	runCarriedRecordParam(t, carriedRecordBorrowedSrc, "carried record borrowed ok")
}

func runCarriedRecordParam(t *testing.T, src, done string) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			bin := e2eharness.CompileSelfHostSource(t, target, src, []string{"FERN_SANITIZE=1", "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1"})
			out, err := runScaleTarget(t, target, bin).CombinedOutput()
			if err != nil {
				t.Fatalf("carried record: %v\n%s", err, out)
			}
			if !strings.Contains(string(out), done) {
				t.Errorf("missing completed checks: %s", out)
			}
			assertBalancedCensus(t, string(out))
		})
	}
}
