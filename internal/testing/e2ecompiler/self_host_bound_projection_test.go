package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

const boundProjectionSrc = `trait Holder { type Item; function (self: Self) get(): Self::Item; }
struct SBox { v: string }
struct ABox { xs: string[] }
struct Box[T] { v: T }
impl Holder for SBox {
    type Item = string;
    function (self: Self) get(): Self::Item { return self.v; }
}
impl Holder for ABox {
    type Item = string[];
    function (self: Self) get(): Self::Item { return self.xs; }
}
impl[T] Holder for Box[T] {
    type Item = T;
    function (self: Self) get(): Self::Item { return self.v; }
}
function first[H: Holder](h: H): H::Item { return h.get(); }
function main(): i32 {
    let b: SBox = SBox { v: "hello" };
    let a: ABox = ABox { xs: ["p", "q", "r"] };
    let g: Box[string] = Box { v: "seven!!" };
    return first(b).len() + first(a).len() * 10 + first(a)[1].len() * 40 + first(g).len();
}
`

const boundProjectionWant = 82

func TestSelfHostBoundProjectionResult(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "bound_projection.fern")
	if err := os.WriteFile(src, []byte(boundProjectionSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Run("x86-64", func(t *testing.T) {
		bin := cli.x86Binary(t, src, "FERN_LEAKCHECK=1")
		stderr, exit := runWithStdin(t, cli.runner, bin, nil)
		if exit != boundProjectionWant {
			t.Fatalf("exit=%d, want %d (stderr %q)", exit, boundProjectionWant, stderr)
		}
	})
	t.Run("wasm32-wasi", func(t *testing.T) {
		stderr, exit := runWasmCensus(t, cli.emit(t, src, "wasm32-wasi", "FERN_LEAKCHECK=1"))
		if exit != boundProjectionWant {
			t.Fatalf("exit=%d, want %d\n%s", exit, boundProjectionWant, stderr)
		}
	})
}
