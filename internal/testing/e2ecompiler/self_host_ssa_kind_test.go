package e2ecompiler

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func TestSelfHostSSAKinds(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("ssa_kind_run driver runs natively; skipping under an exec runner")
	}
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/ssa_kind_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/ssa_kind_run.fern", "ssa_kind_run")
	if out, err := exec.Command(bin).CombinedOutput(); err != nil {
		t.Errorf("ssa_kind_run: %v\n%s", err, out)
	}
}

// The compiler checks that kind_name covers each variant. This checks that
// each name agrees with its variant.
func TestSelfHostSSAKindNames(t *testing.T) {
	src := compilerSource(t, "ssa.fern")
	body := regexp.MustCompile(`(?s)pub function kind_name\(.*?\{(.*?)\n\}`).FindStringSubmatch(src)
	if body == nil {
		t.Fatal("ssa.fern has no kind_name")
	}
	arms := regexp.MustCompile(`(\w+)(Ins|Sem) => "(\w+)"`).FindAllStringSubmatch(body[1], -1)
	if len(arms) < 100 {
		t.Fatalf("found %d arms in kind_name, want at least 100 — the pattern no longer matches", len(arms))
	}
	for _, m := range arms {
		if want := kindVariant(m[3], m[2]); m[1]+m[2] != want && !strings.HasPrefix(m[0], "NoIns") {
			t.Errorf("kind_name(%s%s) is %q, the name of %s", m[1], m[2], m[3], want)
		}
	}
}
