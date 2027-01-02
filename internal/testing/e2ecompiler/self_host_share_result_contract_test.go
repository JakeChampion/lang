package e2ecompiler

import (
	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSelfHostShareResultContract(t *testing.T) {
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skip("requires a native self-host target")
	}
	cli := e2eharness.SelfHostCLI(t)
	project := t.TempDir()
	copySelfHostDriver(t, project, "drivers/checker_modload_run.fern")
	for _, target := range []string{host, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "checker")
			runner := []string{}
			args := []string{"-target", target}
			if target == e2eharness.TargetWasm32Wasi {
				runner = []string{e2eharness.Wasmtime(t), "run", "--dir=."}
				args = append(args, "-emit", "core-module")
			}
			args = append(args, "-o", bin, filepath.Join(project, "drivers/checker_modload_run.fern"), e2eharness.SelfHostStdlibRoot(t))
			compile := exec.Command(cli, args...)
			compile.Env = childEnv("FERN_IR_VERIFY=1", "FERN_STRICT_IR=1")
			if out, err := compile.CombinedOutput(); err != nil {
				t.Fatalf("compile checker: %v\n%s", err, out)
			}
			for _, tc := range []struct{ name, code string }{
				{"share_owner_result_survives_aliases", ""},
				{"share_unchecked_gives_own_a_shared_value", ""},
				{"diag_e051_unsafe_block_keeps_borrowed_alias", "E051"},
				{"diag_e051_unsafe_helper_keeps_borrowed_result", "E051"},
				{"diag_e095_share_unchecked_outside_unsafe", "E095"},
				{"diag_e051_generic_result_identity", "E051"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					ds := driverDiags(checkFileModload(t, runner, bin, e2eharness.RepoPath("conformance", "cases", tc.name, "main.fern")))
					if tc.code == "" {
						if len(ds) != 0 {
							t.Fatalf("want no diagnostics, got %v", ds)
						}
						return
					}
					if len(ds) == 0 {
						t.Fatalf("want %s, got no diagnostics", tc.code)
					}
					for _, d := range ds {
						if d.code != tc.code {
							t.Fatalf("want only %s, got %v", tc.code, ds)
						}
					}
				})
			}
		})
	}
}
