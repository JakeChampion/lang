package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// def_of is spliced into root. Its result is a join of a static record and
// an element of the borrowed array. entry_or has two callers, so kept calls
// it and keeps both results.
const staticJoinLendsProg = `struct Ins { kind: i32, args: i32[], s: string }
function def_of(defs: Ins[], v: i32): Ins {
    if (v < 0 || v >= defs.len()) { return Ins { kind: 0, args: [], s: "" }; }
    return defs[v];
}
function entry_or(defs: Ins[], v: i32): Ins {
    if (v < 0 || v >= defs.len()) { return Ins { kind: 0, args: [], s: "" }; }
    return defs[v];
}
@noinline function root(defs: Ins[], v: i32): i32 {
    let r = v;
    for steps in 0..defs.len() {
        let d = def_of(defs, r);
        if (d.kind != 7 || d.args.len() != 1) { return r; }
        r = d.args[0];
    }
    return r;
}
@noinline function kept(defs: Ins[], v: i32): Ins[] {
    let a = entry_or(defs, v);
    let b = entry_or(defs, v + 100);
    return [a, b];
}
function main(): i32 {
    let defs: Ins[] = [];
    for i in 0..10 { defs = defs.append(Ins { kind: 7, args: [i - 1], s: "x" }); }
    defs = defs.with(3, Ins { kind: 1, args: [], s: "y" });
    let k = kept(defs, 3);
    return root(defs, 9) + root(defs, 2) + k.len() * 10 + k[0].kind + k[1].kind + k[1].args.len() + defs[2].args[0];
}
`

// A join of a static box and a part of a borrowed parameter is lent, as a
// join with a string constant is. The loop in root counts nothing.
func TestSelfHostStaticJoinLends(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "static_join.fern")
	if err := os.WriteFile(src, []byte(staticJoinLendsProg), 0o644); err != nil {
		t.Fatal(err)
	}
	counted := regexp.MustCompile(`rcuniq[0-9]+:|_rcinc[0-9]+:|rcdec[a-z]*[0-9]+:|__fern_(arr|box|str)_(dec|free)|__sem_release_`)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		out := filepath.Join(dir, target+".s")
		if combined, err := exec.Command(h.cli, "-O", "-target", target, "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		body := regexp.MustCompile(`(?s)\n__fn_root\.r:\n(.*?)\n__fn_`).FindStringSubmatch(string(asm))
		if body == nil {
			t.Fatalf("%s: __fn_root.r not found in the listing", target)
		}
		if counted.MatchString(body[1]) {
			t.Errorf("%s: root counts the join of a static box and a borrowed element:\n%s", target, body[1])
		}
	}
	want := 3 - 1 + 20 + 1 + 0 + 0 + 1
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		run := exec.Command(bin)
		if len(tg.runner) > 0 {
			run = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		_ = run.Run()
		if got := run.ProcessState.ExitCode(); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
}
