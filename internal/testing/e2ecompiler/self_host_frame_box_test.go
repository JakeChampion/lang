package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each `f` runs four times. `allocs` counts the boxes that stay on the heap.
func TestSelfHostFrameBox(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const calls = `
function main(): i32 { let s = 0; for i in 0..4 { s += f(i); } s }`
	for _, tc := range []struct {
		name, src string
		want      int
		allocs    int64
	}{
		{"array", `@noinline function sum3(xs: i32[]): i32 { xs[0] + xs[1] + xs[2] }
@noinline function f(i: i32): i32 { sum3([i, i + 1, i + 2]) }`, 30, 0},
		{"array-of-bytes", `@noinline function ends(xs: u8[]): i32 { xs[0] as i32 + xs[xs.len() - 1] as i32 }
@noinline function f(i: i32): i32 { ends([i as u8, 1, i as u8]) }`, 12, 0},
		{"array-of-floats", `@noinline function pick(xs: f64[], i: i32): i32 { xs[i % 2] as i32 }
@noinline function f(i: i32): i32 { let x = i as f64; pick([x, x + 1.0], i) }`, 8, 0},
		{"closure", `@noinline function run(g: (i32) => i32, x: i32): i32 { g(x) }
@noinline function f(i: i32): i32 { run((x: i32): i32 => x * i, 3) }`, 18, 0},
		{"record", `struct P { a: i32, b: i32 }
@noinline function read(p: P): i32 { p.a + p.b }
@noinline function f(i: i32): i32 { read(P { a: i, b: 1 }) }`, 10, 0},
		{"variant", `enum E { A(i32, i32), B(i32) }
@noinline function read(e: E): i32 { match e { A(x, y) => x + y, B(x) => x * 2 } }
@noinline function f(i: i32): i32 { if i < 2 { read(A(i, 1)) } else { read(B(i)) } }`, 13, 0},
		// The array of strings has no box, and each of its two strings has one.
		{"array-with-counted-parts", `@noinline function text(i: i32): string { if i % 2 == 0 { "abcdefghijkl" } else { "mnopqrstuvwx" } + "!" }
@noinline function total(xs: string[]): i32 { xs[0].len() + xs[1].len() }
@noinline function f(i: i32): i32 { total([text(i), text(i + 1)]) }`, 104, 8},
		{"lent-on", `struct P { a: i32, b: i32 }
@noinline function deep(p: P, n: i32): i32 { if n == 0 { p.a } else { deep(p, n - 1) + p.b } }
@noinline function f(i: i32): i32 { deep(P { a: i, b: 1 }, 2) }`, 14, 0},
		{"returned-kept", `@noinline function either(p: i32[], q: i32[], k: i32): i32[] { if k % 2 == 0 { p } else { q } }
@noinline function f(i: i32): i32 { let r = either([i, 1], [7, i], i); r[i % 2] }`, 6, 8},
		{"stored-kept", `@noinline function put(xs: i32[], out: i32[][]): i32[][] { out.append(xs) }
@noinline function f(i: i32): i32 { put([i, 1], [])[0][0] }`, 6, 8},
		{"captured-kept", `struct P { a: i32, b: i32 }
@noinline function later(p: P): () => i32 { () => p.a + p.b }
@noinline function f(i: i32): i32 { let g = later(P { a: i, b: 1 }); g() }`, 10, 8},
		{"carried-to-the-next-turn-kept", `@noinline function read(p: i32[], q: i32[], k: i32): i32 { p[k % 2] + q[k % 2] }
@noinline function f(i: i32): i32 { let last = [i, i]; let s = 0; for k in 0..i + 1 { let p = [k, i]; s += read(p, last, k); last = p; } s }`, 30, 14},
		// A function has 32 words for its boxes.
		{"over-the-limit-kept", `@noinline function ends(xs: i32[]): i32 { xs[0] + xs[xs.len() - 1] }
@noinline function f(i: i32): i32 { ends([i, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19]) + ends([i, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 1]) }`, 92, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				t.Run(target, func(t *testing.T) {
					stderr, code := cli.exitOf(t, tc.src+calls, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
					if code != tc.want {
						t.Fatalf("exit %d, want %d\n%s", code, tc.want, stderr)
					}
					allocs, frees, live := parseLeakcheck(t, tc.name, stderr)
					if allocs != tc.allocs || frees != allocs || live != 0 {
						t.Errorf("allocs=%d frees=%d live_bytes=%d, want %d balanced", allocs, frees, live, tc.allocs)
					}
				})
			}
		})
	}
}

// Only a function that drops an array in its frame needs the function that
// drops the parts. An array of constants has no drop.
func TestSelfHostFrameBoxPartsDropOnlyWithACaller(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct {
		name, src string
		want      bool
	}{
		{"constants", `struct Row { names: string[], size: i32 }
function rows(): Row[] { [Row { names: ["a", "b"], size: 1 }, Row { names: ["c", "d"], size: 2 }] }
function main(): i32 { rows()[1].size }`, false},
		{"made-in-the-frame", `@noinline function text(i: i32): string { if i % 2 == 0 { "abcdefghijkl" } else { "mnopqrstuvwx" } + "!" }
@noinline function total(xs: string[]): i32 { xs[0].len() + xs[1].len() }
function main(): i32 { total([text(0), text(1)]) }`, true},
	} {
		for _, target := range []string{"x86-64-linux", "arm64-linux"} {
			t.Run(tc.name+"/"+target, func(t *testing.T) {
				src := filepath.Join(t.TempDir(), "main.fern")
				if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
					t.Fatal(err)
				}
				asm, err := os.ReadFile(cli.emit(t, src, target))
				if err != nil {
					t.Fatal(err)
				}
				if got := strings.Contains(string(asm), "__sem_drop_"); got != tc.want {
					t.Errorf("the program has a function that drops parts: %v, want %v", got, tc.want)
				}
			})
		}
	}
}

// The host of a wasm program refuses a splice with an error that has no field.
// That variant is a static box, so its drop has no code.
func TestSelfHostWasmRefusalIsAStaticBox(t *testing.T) {
	cli := buildSelfHostCLI(t)
	stderr, code := cli.exitOf(t, `import "std/io";
@noinline function named(e: IoError): i64 {
  match e { NotFound(_) => 1, Unsupported => 2, _ => 3 }
}
@noinline function copy(r: Reader, w: Writer): i64 {
  match r.splice_to(w, 65536) {
    Ok(n) => n,
    Err(e) => match e { Unsupported => 7, _ => named(e) },
  }
}
function main(): i32 { copy(io.stdin(), io.stdout()) as i32 }`, "wasm32-wasi", "FERN_LEAKCHECK=1")
	if code != 7 {
		t.Fatalf("exited %d, want 7\n%s", code, stderr)
	}
	assertBalancedCensus(t, stderr)
}
