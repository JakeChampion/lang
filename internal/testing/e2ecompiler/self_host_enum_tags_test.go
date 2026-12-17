package e2ecompiler

import (
	"os/exec"
	"testing"
)

func TestSelfHostEnumTagsContiguous(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("enum_tags_run driver runs natively; skipping under an exec runner")
	}
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/enum_tags_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/enum_tags_run.fern", "enum_tags_run")

	const want = "gap before: E\n" +
		"grouped: E$A E$B E$C E$A X F$P F$Q\n" +
		"gap after: (none)\n" +
		"again: E$A E$B E$C E$A X F$P F$Q\n" +
		"E$A -> 0\n" +
		"E$B -> 1\n" +
		"E$C -> 2\n" +
		"X -> 4\n" +
		"F$P -> 5\n" +
		"F$Q -> 6\n" +
		"order kept: []\n" +
		"order moved: [the tag order of E$B changed after the lowering]\n" +
		"order joined: [the tag order of E$C changed after the lowering]\n" +
		"order lost: [the tag order of E$Z changed after the lowering]\n" +
		"places: 1 1 7\n" +
		"rebased order: []\n" +
		"unrebased order: [the tags of E$A and the shapes before it are not consecutive after the lowering]\n" +
		"kept: X E$A E$B\n" +
		"union: M1 M2 M3 Y Z\n" +
		"union kept: Y M1 M2\n" +
		"union missing: M1 Y M2 Z M3\n" +
		"union shared: M1 M2 Y Z M3\n" +
		"union owned name: E$M1 X M1 M2 Y\n" +
		"union generic: M1 Y M2 Z M3\n" +
		"M1 -> 0\n" +
		"M2 -> 1\n" +
		"M3 -> 2\n" +
		"Y -> 3\n" +
		"Z -> 4\n" +
		"builtin gap: (none)\n"

	cmd := exec.Command(bin)
	out, _ := cmd.Output()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("enum_tags_run did not exit normally")
	}
	if got := string(out); got != want {
		t.Errorf("enum tags mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}
