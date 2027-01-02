package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var boundsElideCases = []struct {
	name string
	main string
}{
	{"while_sum", `function main(): i32 {
    let xs: i32[] = [3, 5, 7, 11, 13];
    let s: i32 = 0;
    let i: i32 = 0;
    while (i < xs.len()) { s = s + xs[i]; i = i + 1; }
    return s;
}`},
	{"while_step_two", `function main(): i32 {
    let xs: i32[] = [1, 100, 2, 200, 3];
    let s: i32 = 0;
    let i: i32 = 0;
    while (i < xs.len()) { s = s + xs[i]; i = i + 2; }
    return s;
}`},
	{"nested_if_access", `function main(): i32 {
    let xs: i32[] = [4, 9, 2, 7, 6, 1];
    let e: i32 = 0;
    let i: i32 = 0;
    while (i < xs.len()) { if (xs[i] % 2 == 0) { e = e + xs[i]; } i = i + 1; }
    return e;
}`},
	{"two_loops", `function main(): i32 {
    let xs: i32[] = [2, 3, 4];
    let ys: i32[] = [10, 20, 30, 40];
    let a: i32 = 0;
    let i: i32 = 0;
    while (i < xs.len()) { a = a + xs[i]; i = i + 1; }
    let j: i32 = 0;
    while (j < ys.len()) { a = a + ys[j]; j = j + 1; }
    return a;
}`},
	{"i64_elems", `function main(): i32 {
    let xs: i64[] = [10, 20, 30, 40];
    let s: i64 = 0;
    let i: i32 = 0;
    while (i < xs.len()) { s = s + xs[i]; i = i + 1; }
    return s as i32;
}`},
	{"arr_reassigned_not_elided", `function main(): i32 {
    let xs: i32[] = [5, 6, 7];
    let ys: i32[] = [9];
    let s: i32 = 0;
    let i: i32 = 0;
    while (i < xs.len()) { s = s + xs[i]; xs = ys; i = i + 1; }
    return s;
}`},
	{"at_binder_shadow_not_elided", `enum W { One(i32), Two(i32) }
function main(): i32 {
    let xs: i32[] = [1, 2, 3, 4];
    let t: i32 = 0;
    let i: i32 = 0;
    while (i < xs.len()) {
        match (W.One(t)) {
            i @ W.One(v) => { t = t + v; },
            _ => {},
        }
        t = t + xs[i];
        i = i + 1;
    }
    return t;
}`},
	{"destructure_shadow_not_elided", `function pair(): (i32, i32) { return (0, 9); }
function main(): i32 {
    let xs: i32[] = [1, 2, 3, 4];
    let t: i32 = 0;
    let i: i32 = 0;
    while (i < xs.len()) {
        if (t > 100) { let (i, y) = pair(); t = t + i + y; }
        t = t + xs[i];
        i = i + 1;
    }
    return t;
}`},
	{"field_path", `struct R { xs: i32[] }
function main(): i32 {
    let r: R = R { xs: [3, 5, 7] };
    let s: i32 = 0;
    let i: i32 = 0;
    while (i < r.xs.len()) { s = s + r.xs[i]; i = i + 1; }
    return s;
}`},
	{"cached_len", `function main(): i32 {
    let xs: i32[] = [3, 5, 7, 11];
    let i: i32 = 0;
    let n: i32 = xs.len();
    let s: i32 = 0;
    while (i < n) { s = s + xs[i]; i = i + 1; }
    return s;
}`},
	{"cached_str_len", `function main(): i32 {
    let t: string = "abc";
    let n: i32 = t.len();
    let s: i32 = 0;
    let i: i32 = 0;
    while (i < n) { s = s + (t[i] as i32); i = i + 1; }
    return s % 256;
}`},
	{"conjunct_guard", `function main(): i32 {
    let xs: i32[] = [4, 9, 2, 0, 6];
    let i: i32 = 0;
    while (i < xs.len() && xs[i] != 0) { i = i + 1; }
    return i;
}`},
	{"range_sum", `function main(): i32 {
    let xs: i32[] = [3, 5, 7, 11, 13];
    let s: i32 = 0;
    for i in 0..xs.len() { s = s + xs[i]; }
    return s;
}`},
	{"range_cached_str_len", `function main(): i32 {
    let t: string = "abc";
    let n: i32 = t.len();
    let s: i32 = 0;
    for i in 0..n { s = s + (t[i] as i32); }
    return s % 256;
}`},
	{"range_from_a_value", `function main(): i32 {
    let xs: i32[] = [3, 5, 7, 11, 13];
    let k: i32 = xs[0] - 1;
    let s: i32 = 0;
    for i in k..xs.len() { s = s + xs[i]; }
    return s;
}`},
	{"range_break", `function main(): i32 {
    let xs: i32[] = [4, 9, 2, 0, 6];
    let at: i32 = 0;
    for i in 0..xs.len() { if (xs[i] == 0) { at = i; break; } }
    return at;
}`},
	{"field_root_reassigned_not_elided", `struct R { xs: i32[] }
function main(): i32 {
    let r: R = R { xs: [3, 5, 7] };
    let s: i32 = 0;
    let i: i32 = 0;
    while (i < r.xs.len()) { s = s + r.xs[i]; r = R { xs: [1] }; i = i + 1; }
    return s;
}`},
}

func TestSelfHostBoundsElideIRX86_64(t *testing.T) {
	checksJumpToTraps(t)
	gcc, runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")

	emit := func(src string) string {
		var cmd *exec.Cmd
		if len(runner) == 0 {
			cmd = exec.Command(driverBin)
		} else {
			cmd = exec.Command(runner[0], append(append([]string{}, runner[1:]...), driverBin)...)
		}
		cmd.Stdin = bytes.NewReader([]byte(src))
		asm, err := cmd.Output()
		if err != nil || len(asm) == 0 {
			t.Fatalf("driver failed: %v", err)
		}
		return string(asm)
	}
	runExit := func(t *testing.T, bin string) int {
		var run *exec.Cmd
		if len(runner) == 0 {
			run = exec.Command(bin)
		} else {
			run = exec.Command(runner[0], append(runner[1:], bin)...)
		}
		_ = run.Run()
		return run.ProcessState.ExitCode()
	}

	for _, tc := range boundsElideCases {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.main + "\n"
			want := interpExit(t, interpBin, src)
			asm := emit(src)
			if !strings.Contains(asm, ".Lssa_") {
				t.Fatalf("%s: did not lower through the IR (no .Lssa_ labels)", tc.name)
			}
			bin := buildBin(t, gcc, dir, "belide_"+tc.name, asm)
			if code := runExit(t, bin); code != want {
				t.Errorf("%s exited %d, want %d (interp oracle)", tc.name, code, want)
			}
		})
	}

	// The bound comes from the arguments, so no proof covers the reads.
	noElide := `function main(): i32 { let xs: i32[] = [3, 5, 7, 11, 13]; let n: i32 = args().len() + 4; let s: i32 = 0; let i: i32 = 0; while (i < n) { s = s + xs[i]; i = i + 1; } return s; }`
	for _, d := range []struct{ name, src string }{
		{"for_in", `function main(): i32 { let xs: i32[] = [3, 5, 7, 11, 13]; let s: i32 = 0; for x in xs { s = s + x; } return s; }`},
		{"len_guard", `function main(): i32 { let xs: i32[] = [3, 5, 7, 11, 13]; let s: i32 = 0; let i: i32 = 0; while (i < xs.len()) { s = s + xs[i]; i = i + 1; } return s; }`},
		{"cached_len", `function main(): i32 { let xs: i32[] = [3, 5, 7, 11, 13]; let n: i32 = xs.len(); let s: i32 = 0; let i: i32 = 0; while (i < n) { s = s + xs[i]; i = i + 1; } return s; }`},
		{"field_path", `struct R { xs: i32[] } function main(): i32 { let r: R = R { xs: [3, 5, 7, 11, 13] }; let s: i32 = 0; let i: i32 = 0; while (i < r.xs.len()) { s = s + r.xs[i]; i = i + 1; } return s; }`},
		{"conjunct", `function main(): i32 { let xs: i32[] = [3, 5, 7, 11, 13]; let s: i32 = 0; let i: i32 = 0; while (i < xs.len() && s < 100) { s = s + xs[i]; i = i + 1; } return s; }`},
		{"cond_read_after_guard", `function main(): i32 { let xs: i32[] = [3, 5, 7, 11, 13]; let i: i32 = 0; while (i < xs.len() && xs[i] > 0) { i = i + 1; } return i + 34; }`},
		{"range_len", `function main(): i32 { let xs: i32[] = [3, 5, 7, 11, 13]; let s: i32 = 0; for i in 0..xs.len() { s = s + xs[i]; } return s; }`},
		{"unrolled_constant_bound", `function main(): i32 { let xs: i32[] = [3, 5, 7, 11, 13]; let n: i32 = 5; let s: i32 = 0; let i: i32 = 0; while (i < n) { s = s + xs[i]; i = i + 1; } return s; }`},
		{"range_cached_len", `function main(): i32 { let xs: i32[] = [3, 5, 7, 11, 13]; let n: i32 = xs.len(); let s: i32 = 0; for i in 0..n { s = s + xs[i]; } return s; }`},
	} {
		t.Run("elision_fired_differential/"+d.name, func(t *testing.T) {
			got := strings.Count(emit(d.src), "__fern_oob_abort")
			base := strings.Count(emit(noElide), "__fern_oob_abort")
			if got >= base {
				t.Fatalf("elision did not fire: elidable emitted %d __fern_oob_abort, non-elidable %d (want fewer)", got, base)
			}
			for name, prog := range map[string]string{"elide": d.src, "noElide": noElide} {
				if code := runExit(t, buildBin(t, gcc, dir, "beldiff_"+d.name+"_"+name, emit(prog))); code != 39 {
					t.Errorf("%s exited %d, want 39", name, code)
				}
			}
		})
	}

	for _, c := range []struct{ name, src string }{
		{"cached_len_arr_reassigned", `function main(): i32 { let xs: i32[] = [1, 2, 3]; let n: i32 = xs.len(); let s: i32 = 0; let i: i32 = 0; while (i < n) { s = s + xs[i]; xs = [9]; i = i + 1; } return s; }`},
		{"cached_len_arr_reassigned_before", `function main(): i32 { let xs: i32[] = [1, 2, 3]; let n: i32 = xs.len(); xs = [9]; let s: i32 = 0; let i: i32 = 0; while (i < n) { s = s + xs[i]; i = i + 1; } return s; }`},
		{"cached_len_reassigned", `function main(): i32 { let xs: i32[] = [1, 2, 3]; let n: i32 = xs.len(); n = 4; let s: i32 = 0; let i: i32 = 0; while (i < n) { s = s + xs[i]; i = i + 1; } return s; }`},
		{"cached_len_reassigned_between_loops", `function main(): i32 { let xs: i32[] = [1, 2, 3]; let n: i32 = xs.len(); let s: i32 = 0; let i: i32 = 0; while (i < n) { s = s + xs[i]; i = i + 1; } n = 4; let j: i32 = 0; while (j < n) { s = s + xs[j]; j = j + 1; } return s; }`},
		{"cached_len_arr_reassigned_between_loops", `function main(): i32 { let xs: i32[] = [1, 2, 3]; let n: i32 = xs.len(); let s: i32 = 0; let i: i32 = 0; while (i < n) { s = s + xs[i]; i = i + 1; } xs = [9]; let j: i32 = 0; while (j < n) { s = s + xs[j]; j = j + 1; } return s; }`},
		{"field_root_reassigned_before_read", `struct R { xs: i32[] } function main(): i32 { let r: R = R { xs: [1, 2, 3] }; let s: i32 = 0; let i: i32 = 0; while (i < r.xs.len()) { r = R { xs: [] }; s = s + r.xs[i]; i = i + 1; } return s; }`},
		{"index_reset_between", `function main(): i32 { let xs: i32[] = [1, 2, 3]; let i: i32 = 0; let n: i32 = xs.len(); i = 0 - 1; let s: i32 = 0; while (i < n) { s = s + xs[i]; i = i + 1; } return s; }`},
		{"cond_read_before_guard", `function main(): i32 { let xs: i32[] = [1, 2, 3]; let i: i32 = 0; while (xs[i] > 0 && i < xs.len()) { i = i + 1; } return i; }`},
	} {
		t.Run("stays_checked/"+c.name, func(t *testing.T) {
			bin := buildBin(t, gcc, dir, "belide_"+c.name, emit(c.src))
			if code := runExit(t, bin); code != 134 {
				t.Errorf("%s exited %d, want 134 (bounds check must remain)", c.name, code)
			}
		})
	}

	// The write recomputes the index of the read before it, so the write needs
	// no check. A write to another index keeps its check. The start and the
	// count come from args(), so no constant proves an index.
	layer := func(write string, size int) string {
		return `const Q: i32 = 3329;
function csubq(x: i32): i32 { let r = x - Q; return r + (r >> 31 & Q); }
function reduce(x: i32): i32 { return csubq(x - (x as i64 * 1290167 >> 32) as i32 * Q); }
function layer(own f: i32[], zeta: i32, start: i32, len: i32): i32[] {
    let j = start;
    while (j < start + len) {
        let t = reduce(zeta * f[j + len]);
        let a = f[j];
        f = f.with(` + write + `, csubq(a - t + Q));
        f = f.with(j, csubq(a + t));
        j += 1;
    }
    return f;
}
function main(): i32 {
    let m = args().len();
    let f = __alloc_i32(` + strconv.Itoa(size) + `);
    for i in 0..f.len() { f = f.with(i, i * 7 % 13); }
    f = layer(f, 17, m - 1, m + 3);
    return (f[1] + f[5]) % 200;
}
`
	}
	t.Run("recomputed_index_write", func(t *testing.T) {
		recomputed := layer("j + len", 8)
		// An adjacent index can share the read's range check. Round the
		// index up to the next even position to keep a separate write check.
		const otherIndex = "((j + len) | 1) + 1"
		other := layer(otherIndex, 9)
		got := strings.Count(emit(recomputed), "jae __fern_oob_abort")
		base := strings.Count(emit(other), "jae __fern_oob_abort")
		// Only the two reads need checks when both writes reuse their indices.
		if got > 2 || got >= base {
			t.Fatalf("the write to the index of the read kept its check: %d checks, against %d for a write to another index", got, base)
		}
		for name, prog := range map[string]string{"recomputed": recomputed, "other": other} {
			want := interpExit(t, interpBin, prog)
			if code := runExit(t, buildBin(t, gcc, dir, "belide_recomputed_"+name, emit(prog))); code != want {
				t.Errorf("%s exited %d, want %d (interp oracle)", name, code, want)
			}
		}
		if code := runExit(t, buildBin(t, gcc, dir, "belide_recomputed_short", emit(layer(otherIndex, 8)))); code != 134 {
			t.Errorf("a write past the end exited %d, want 134 (bounds check must remain)", code)
		}
	})

	// A write to an array of records reads the old element to release it. That
	// read checks the index, so the write needs no second check.
	update := func(elem, value, read string, offset int) string {
		return `struct P { n: i32, s: string }
function put(own xs: ` + elem + `[], i: i32, x: ` + elem + `): ` + elem + `[] { return xs.with(i, x); }
function main(): i32 {
    let xs: ` + elem + `[] = [` + value + `(1), ` + value + `(2), ` + value + `(3)];
    xs = put(xs, args().len() + ` + strconv.Itoa(offset) + `, ` + value + `(40));
    let s = 0;
    for x in xs { s = s + ` + read + `; }
    return s;
}
function rec(n: i32): P { return P { n: n, s: "v" }; }
function word(n: i32): i32 { return n; }
`
	}
	t.Run("counted_with_checks_once", func(t *testing.T) {
		records := update("P", "rec", "x.n", 0)
		words := update("i32", "word", "x", 0)
		got := strings.Count(emit(records), "jae __fern_oob_abort")
		base := strings.Count(emit(words), "jae __fern_oob_abort")
		if got != base {
			t.Fatalf("a write to an array of records emitted %d checks, against %d for an array of words", got, base)
		}
		for name, prog := range map[string]string{"records": records, "words": words} {
			want := interpExit(t, interpBin, prog)
			if code := runExit(t, buildBin(t, gcc, dir, "belide_counted_"+name, emit(prog))); code != want {
				t.Errorf("%s exited %d, want %d (interp oracle)", name, code, want)
			}
		}
		if code := runExit(t, buildBin(t, gcc, dir, "belide_counted_past_end", emit(update("P", "rec", "x.n", 5)))); code != 134 {
			t.Errorf("a write past the end exited %d, want 134 (bounds check must remain)", code)
		}
	})

	t.Run("read_after_increment_stays_checked", func(t *testing.T) {
		src := `function main(): i32 { let xs: i32[] = [1, 2, 3]; let s: i32 = 0; let i: i32 = 0; while (i < xs.len()) { i = i + 1; s = s + xs[i]; } return s; }`
		bin := buildBin(t, gcc, dir, "belide_after_incr", emit(src))
		if code := runExit(t, bin); code != 134 {
			t.Errorf("read-after-increment exited %d, want 134 (bounds check must remain)", code)
		}
	})
}

func TestSelfHostBoundsElideIRWasm(t *testing.T) {
	if _, err := exec.LookPath("wasmtime"); err != nil {
		t.Skip("wasmtime not on PATH; skipping self-host bounds-elide wasm IR e2e")
	}
	gcc, runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_ir_run.fern", "driver")

	for _, tc := range boundsElideCases {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.main + "\n"
			want := interpExit(t, interpBin, src)
			var cmd *exec.Cmd
			if len(runner) == 0 {
				cmd = exec.Command(driverBin)
			} else {
				cmd = exec.Command(runner[0], append(append([]string{}, runner[1:]...), driverBin)...)
			}
			cmd.Stdin = strings.NewReader(src)
			wat, err := cmd.Output()
			if err != nil || len(wat) == 0 {
				t.Fatalf("driver failed for %q: %v", tc.name, err)
			}
			watFile := filepath.Join(dir, "belide_"+tc.name+".wat")
			if err := os.WriteFile(watFile, wat, 0o644); err != nil {
				t.Fatalf("write wat: %v", err)
			}
			rcmd := exec.Command("wasmtime", "run", watFile)
			_ = rcmd.Run()
			if rcmd.ProcessState == nil || !rcmd.ProcessState.Exited() {
				t.Fatalf("wasmtime did not exit normally for %q", tc.name)
			}
			if got := rcmd.ProcessState.ExitCode(); got != want {
				t.Errorf("bounds-elide wasm IR %q = %d, want %d", tc.name, got, want)
			}
		})
	}
}

func TestSelfHostBoundsElideIRArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")

	for _, tc := range boundsElideCases {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.main + "\n"
			want := interpExit(t, interpBin, src)
			asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(src), "-target", "arm64-linux")
			if len(asm) == 0 {
				t.Fatalf("%s: self-host arm64 compiler emitted 0 bytes", tc.name)
			}
			progBin := buildBin(t, arm64gcc, dir, "belide_arm64_"+tc.name, string(asm))
			cmd := runArm64Bin(qemu, progBin)
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != want {
				t.Errorf("%s exited %d, want %d (interp oracle)", tc.name, code, want)
			}
		})
	}
}
