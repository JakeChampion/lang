package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// V has nine variants with a counted field and five with none, in mixed
// order. The drop of V finds the variant with a search on the tag: 13 bounds,
// and no test of one tag. Few has four variants with a counted field, so its
// drop tests each one in turn.
const variantDropSearchProg = `enum V {
    N0, A(string), N1(i32), B(string), C(i32[]), N2, D(string, string),
    E(string), F(i32[]), N3(i64), G(string), H(string), I(string), N4,
}

enum Few { P(string), Q(string), R(i32[]), S(string), T }

@noinline function make(k: i32, s: string): V {
    let t = s + "x";
    return match (k % 14) {
        0 => N0, 1 => A(t), 2 => N1(k), 3 => B(t), 4 => C([k, k]), 5 => N2,
        6 => D(t, t + "y"), 7 => E(t), 8 => F([k]), 9 => N3(k as i64),
        10 => G(t), 11 => H(t), 12 => I(t), _ => N4,
    };
}

@noinline function weigh(v: V): i32 {
    return match (v) {
        A(s) => s.len(), B(s) => s.len() + 1, C(xs) => xs.len(), D(a, b) => a.len() + b.len(),
        E(s) => s.len(), F(xs) => xs.len(), G(s) => s.len(), H(s) => s.len(), I(s) => s.len(),
        N1(n) => n % 3, N3(n) => (n % 5i64) as i32, _ => 0,
    };
}

@noinline function few(k: i32, s: string): Few {
    let t = s + "z";
    return match (k % 5) { 0 => P(t), 1 => Q(t), 2 => R([k]), 3 => S(t), _ => T };
}

@noinline function light(v: Few): i32 {
    return match (v) { P(s) => s.len(), Q(s) => s.len(), R(xs) => xs.len(), S(s) => s.len(), T => 0 };
}

function main(): i32 {
    let total = 0;
    for k in 0..280 {
        total += weigh(make(k, "ab")) + light(few(k, "c"));
    }
    return if (total == 1033) { 42 } else { 1 };
}
`

func TestSelfHostVariantDropSearchesTheTag(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "search.fern")
	if err := os.WriteFile(src, []byte(variantDropSearchProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "search.s")
	cmd := exec.Command(h.cli, "-target", "x86-64-linux", "-emit", "asm", "-o", out, src, h.stdlib)
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("emitting: %v\n%s", err, combined)
	}
	asm, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	helper := func(name string) string {
		loc := regexp.MustCompile(`(?m)^__fn___sem_drop_\w*` + name + `\.r:\n`).FindIndex(asm)
		if loc == nil {
			t.Fatalf("no drop helper for %s in the listing", name)
		}
		body := string(asm[loc[1]:])
		if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
			body = body[:end]
		}
		return body
	}
	// A test of the tag is a compare with the tag as an immediate. A tag is
	// 65536 times the index of the shape plus the number of its fields.
	tagTest := regexp.MustCompile(`cmpq \$\d{5,}, %r\w+\n\s+(j\w+)`)
	jumps := func(body string) (below, equal int) {
		for _, m := range tagTest.FindAllStringSubmatch(body, -1) {
			if m[1] == "jae" || m[1] == "jb" {
				below++
			} else {
				equal++
			}
		}
		return below, equal
	}
	if below, equal := jumps(helper("V")); below != 13 || equal != 0 {
		t.Errorf("the drop of V has %d tests of the tag order and %d tests of one tag, want 13 and 0:\n%s", below, equal, helper("V"))
	}
	if below, equal := jumps(helper("Few")); below != 0 || equal != 4 {
		t.Errorf("the drop of Few has %d tests of the tag order and %d tests of one tag, want 0 and 4:\n%s", below, equal, helper("Few"))
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != 42 {
			t.Errorf("%s: exit %d, want 42", tg.target, got)
		}
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, variantDropSearchProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != 42 {
			t.Fatalf("%s: exit %d, want 42\n%s", target, code, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "variant-drop-search", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}
