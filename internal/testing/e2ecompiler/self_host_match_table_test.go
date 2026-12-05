package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Op has seven variants, so each match on it branches on a table of its tags.
// step reuses the box of its subject in each arm. Few has four variants, so
// small tests each one in turn. The variants of Way hold no field, so a value
// of Way is the index of its variant, and turn branches on a table of it.
const matchTableProg = `import "core/cmp";

enum Op {
    Push(i32), Pop, Add(string), Neg(i32[]), Dup(string, string), Swap(i32), Halt,
}

enum Few { P(string), Q(i32), R(string), S }

@derive(cmp.Eq)
enum Way { North, East, South, West, Up, Down }

@noinline function make(k: i32, s: string): Op {
    let t = s + k.to_string();
    return match (k % 7) {
        0 => Push(k), 1 => Pop, 2 => Add(t), 3 => Neg([k, k]), 4 => Dup(t, t + "d"), 5 => Swap(k), _ => Halt,
    };
}

@noinline function cost(v: Op): i32 {
    return match (v) {
        Push(n) => n % 4, Pop => 1, Add(s) => s.len(), Neg(xs) => xs.len(), Dup(a, b) => a.len() + b.len(),
        Swap(n) => n % 3, Halt => 0,
    };
}

@noinline function step(v: Op): Op {
    return match (v) {
        Push(n) => Push(n + 1), Pop => Halt, Add(s) => Add(s + "!"), Neg(xs) => Neg(xs.append(1)),
        Dup(a, b) => Dup(b, a), Swap(n) => Swap(n * 2), Halt => Pop,
    };
}

@noinline function few(k: i32): Few {
    return match (k % 4) { 0 => P("p" + k.to_string()), 1 => Q(k), 2 => R("r"), _ => S };
}

@noinline function small(v: Few): i32 {
    return match (v) { P(s) => s.len(), Q(n) => n % 2, R(s) => s.len() + 1, S => 3 };
}

@noinline function way(k: i32): Way {
    return match (k % 6) { 0 => North, 1 => East, 2 => South, 3 => West, 4 => Up, _ => Down };
}

@noinline function turn(d: Way): i32 {
    return match (d) { North => 1, East => 2, South => 3, West => 4, Up => 5, Down => 6 };
}

function main(): i32 {
    let total = 0;
    for k in 0..140 {
        total += cost(step(make(k, "q"))) + small(few(k)) + turn(way(k));
        if (way(k) == way(k + 6)) {
            total += 1;
        }
    }
    return total % 256;
}
`

func TestSelfHostMatchBranchesOnATable(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "match.fern")
	if err := os.WriteFile(src, []byte(matchTableProg), 0o644); err != nil {
		t.Fatal(err)
	}
	tables := map[string]string{"x86-64-linux": "jmp *%rdx", "arm64-linux": "br x16"}
	for target, jump := range tables {
		out := filepath.Join(dir, target+".s")
		cmd := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", out, src, h.stdlib)
		if combined, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		body := func(name string) string {
			loc := regexp.MustCompile(`(?m)^__fn_` + name + `:\n`).FindIndex(asm)
			if loc == nil {
				t.Fatalf("%s: no function %s in the listing", target, name)
			}
			b := string(asm[loc[1]:])
			if end := strings.Index(b, ".cfi_endproc"); end >= 0 {
				b = b[:end]
			}
			return b
		}
		for _, name := range []string{"cost", "step", "turn"} {
			if b := body(name); !strings.Contains(b, jump) {
				t.Errorf("%s: the match of %s has no table on the tag:\n%s", target, name, b)
			}
		}
		if b := body("small"); strings.Contains(b, jump) {
			t.Errorf("%s: the match of small on four variants has a table:\n%s", target, b)
		}
	}
	// The sum of the costs over the 140 turns, modulo 256.
	const want = 31
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, matchTableProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "match-table", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}
