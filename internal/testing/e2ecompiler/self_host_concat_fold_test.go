package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// probe joins the spliced body of prefix with two literals, so the joins
// meet only string constants once prefix is spliced. grown appends to the
// folded constant, which must copy it and not write the static box.
const concatFoldProgram = `import "std/string";

function prefix(): string {
    return "tag\t";
}

@noinline function probe(name: string): boolean {
    return name.starts_with(prefix() + ":\n" + "x");
}

@noinline function grown(n: i32): string {
    let s = prefix() + "!";
    for _ in 0..n {
        s = s + "?";
    }
    return s;
}

function main(): i32 {
    if (!probe("tag\t:\nxyz") || probe("tag:x")) {
        return 1;
    }
    if (grown(2) != "tag\t!??" || grown(0) != "tag\t!" || grown(1).len() != 6) {
        return 2;
    }
    if (__rc_underflow_count() != 0) {
        return 3;
    }
    return 42;
}
`

func TestSelfHostConcatFold(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "concat_fold.fern")
	if err := os.WriteFile(src, []byte(concatFoldProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	before := loweredDumpOf(t, h, src, "probe")
	if !strings.Contains(before, "k5 [] imm=0 tag\t") {
		t.Fatalf("probe does not hold the spliced body of prefix, so the fold has nothing to do:\n%s", before)
	}
	if after := semanticDumpOf(t, h, src, "probe"); strings.Contains(after, "binary + ") {
		t.Errorf("probe still joins string constants:\n%s", after)
	}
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
		if got := run.ProcessState.ExitCode(); got != 42 {
			t.Errorf("%s: exit %d, want 42 (1: probe, 2: grown, 3: a count went below zero)", tg.target, got)
		}
	}
}
