package e2ecompiler

import (
	"os/exec"
	"testing"
)

const mapStructColumnInsertMatchSrc = `import "core/map";
struct S { name: string, k: i32 }
function w(i: i32): string { let t: string = "x"; if (i % 2 == 0) { t = "yy"; } return "v-a-wide-payload-past-any-inline-threshold-" + t; }
function round(i: i32): i32 {
    let t: i32 = 0;
    let m: Map[i32, S] = Map {};
    m = m.insert(i, S { name: w(i), k: i });
    match (m.get(i)) { Some(s) => { t = t + s.k + s.name.len(); }, None => { t = t - 1000; } }
    return t % 101;
}
function main(): i32 { let acc: i32 = 0; let i: i32 = 0; while (i < 100) { acc = acc + round(i); i = i + 1; } if (__rc_underflow_count() != 0) { return 99; } return acc % 83; }
`

const mapStructColumnOverwriteMatchSrc = `import "core/map";
struct S { name: string, k: i32 }
function w(i: i32): string { let t: string = "x"; if (i % 2 == 0) { t = "yy"; } return "v-a-wide-payload-past-any-inline-threshold-" + t; }
function round(i: i32): i32 {
    let t: i32 = 0;
    let m: Map[i32, S] = Map {};
    m = m.insert(i, S { name: w(i), k: i });
    m = m.insert(i, S { name: w(i + 1), k: i + 2 });
    match (m.get(i)) { Some(s) => { t = t + s.k + s.name.len(); }, None => { t = t - 1000; } }
    return t % 101 + m.len();
}
function main(): i32 { let acc: i32 = 0; let i: i32 = 0; while (i < 100) { acc = acc + round(i); i = i + 1; } if (__rc_underflow_count() != 0) { return 99; } return acc % 83; }
`

// An insert over a held key releases the new key: a string key and a cell key in the put, a struct key in the lowering.
const mapKeyOverwriteSrc = `import "core/map";
import "core/cmp";
@derive(cmp.Eq, cmp.Hash)
struct K { name: string, n: i32 }
function w(i: i32): string { let t: string = "x"; if (i % 2 == 0) { t = "yy"; } return "k-a-wide-payload-past-any-inline-threshold-" + t; }
function round(i: i32): i32 {
    let s: Map[string, i32] = Map {};
    s = s.insert(w(i), 1);
    s = s.insert(w(i), 2);
    let c: Map[i64, i32] = Map {};
    c = c.insert(i as i64 * 4000000000, 3);
    c = c.insert(i as i64 * 4000000000, 4);
    let k: Map[K, i32] = Map {};
    k = k.insert(K { name: w(i), n: i }, 5);
    k = k.insert(K { name: w(i), n: i }, 6);
    return s.get_or(w(i), 0) + c.get_or(i as i64 * 4000000000, 0) + k.get_or(K { name: w(i), n: i }, 0) + s.len() + c.len() + k.len();
}
function main(): i32 { let acc: i32 = 0; let i: i32 = 0; while (i < 100) { acc = acc + round(i); i = i + 1; } if (__rc_underflow_count() != 0) { return 99; } return acc % 83; }
`

const mapStructColumnLiteralLenSrc = `import "core/map";
struct S { name: string, k: i32 }
function w(i: i32): string { let t: string = "x"; if (i % 2 == 0) { t = "yy"; } return "v-a-wide-payload-past-any-inline-threshold-" + t; }
function round(i: i32): i32 {
    let m: Map[i32, S] = Map { 1: S { name: w(i), k: i }, 2: S { name: w(i + 1), k: i + 1 } };
    return m.len() + i % 3;
}
function main(): i32 { let acc: i32 = 0; let i: i32 = 0; while (i < 100) { acc = acc + round(i); i = i + 1; } if (__rc_underflow_count() != 0) { return 99; } return acc % 83; }
`

const mapStructColumnArrFieldInsertSrc = `import "core/map";
struct A { xs: i32[], k: i32 }
function round(i: i32): i32 {
    let m: Map[i32, A] = Map {};
    m = m.insert(i, A { xs: [i, i + 1], k: i });
    return m.len() + i % 3;
}
function main(): i32 { let acc: i32 = 0; let i: i32 = 0; while (i < 100) { acc = acc + round(i); i = i + 1; } if (__rc_underflow_count() != 0) { return 99; } return acc % 83; }
`

func TestSelfHostMapStructColumnWasmIR(t *testing.T) {
	if _, err := exec.LookPath("wasmtime"); err != nil {
		t.Skip("wasmtime not on PATH; skipping map struct-column wasm IR e2e")
	}
	gcc, runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_load_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_load_run.fern", "driver")

	for _, tc := range []struct{ name, src string }{
		{"strfield_insert_match", mapStructColumnInsertMatchSrc},
		{"strfield_overwrite_match", mapStructColumnOverwriteMatchSrc},
		{"strfield_literal_len", mapStructColumnLiteralLenSrc},
		{"arrfield_insert_len", mapStructColumnArrFieldInsertSrc},
		{"key_overwrite_get_or", mapKeyOverwriteSrc},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := interpExit(t, interpBin, tc.src)
			wat, stderr, err := loadCompile(t, runner, driverBin, tc.src, []string{"FERN_LEAKCHECK=1"}, "-target", "wasm32-wasi")
			if err != nil {
				t.Fatalf("compile: %v\n%s", err, stderr)
			}
			stderr, exit := wasmLcRun(t, dir, "mapsc_"+tc.name, wat)
			if exit != want {
				t.Fatalf("%s exited %d, want %d (interp oracle; 99 = over-release)", tc.name, exit, want)
			}
			summary := leakSummaryLine(stderr)
			if summary == "" {
				t.Fatalf("%s: no leakcheck summary on stderr (%q)", tc.name, stderr)
			}
			var allocs, frees, live int64
			if _, err := fmtSscan(summary, &allocs, &frees, &live); err != nil {
				t.Fatalf("%s: parse %q: %v", tc.name, summary, err)
			}
			if allocs == 0 {
				t.Errorf("%s: allocs=0 — the probe exercised no allocation", tc.name)
			}
			if allocs != frees || live != 0 {
				t.Errorf("%s: %s — the struct value column must reclaim its boxes AND their fields", tc.name, summary)
			}
		})
	}
}
