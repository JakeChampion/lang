package e2ecompiler

import (
	"os"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostNestedOwnedFields(t *testing.T) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			copySelfHostDriver(t, dir, "drivers/checker_codes_run.fern")
			bin := buildSelfHostBinFor(t, dir, "drivers/checker_codes_run.fern", "nested_owned_fields", target)
			for _, name := range []string{
				"handle_nested_fields_close_from_owned_root",
				"diag_e051_nested_field_borrowed_root",
				"diag_e051_nested_field_retained_alias",
				"diag_e051_nested_field_reassigned_owner",
				"diag_e051_nested_field_repeated_loop",
				"diag_e051_nested_field_captured_owner",

				"diag_e051_nested_field_borrowed_local",
				"diag_e051_nested_field_field_read_later",
				"diag_e051_nested_field_closed_twice",
				"diag_e051_nested_field_deferred_close",
				"diag_e051_nested_field_whole_read_later",

				"handle_fields_taken_after_whole_read",
				"diag_e051_field_taken_in_loop",
				"diag_e051_field_taken_after_live_loan",
				"diag_e051_field_taken_after_cell_store",
				"diag_e051_field_taken_after_alias",
				"diag_e051_field_taken_while_field_borrowed",
				"diag_e051_field_taken_then_whole_read",
				"handle_field_taken_after_dead_result",
				"diag_e051_field_taken_after_copied_result",
				"diag_e051_field_taken_after_result_in_lambda",
				"diag_e051_field_taken_after_live_result_chain",
				"diag_e051_foreach_field_local_inner_loop",
				"handle_field_taken_after_slotless_call",
				"diag_e051_field_taken_after_function_value_call",
				"diag_e051_field_taken_after_method_cell_store",
				"handle_field_taken_after_last_run",
				"diag_e051_field_taken_before_lambda_runs",
				"diag_e051_field_taken_after_lambda_result",
				"diag_e051_field_taken_before_deferred_read",
				"diag_e051_field_taken_in_round_of_deferred_read",

				"handle_loans_end_before_the_move",
			} {
				t.Run(name, func(t *testing.T) {
					source, err := os.ReadFile(e2eharness.RepoPath("conformance", "cases", name, "main.fern"))
					if err != nil {
						t.Fatal(err)
					}
					cmd := mvsDriverCommand(t, target, bin)
					cmd.Stdin = strings.NewReader(string(source))
					for label, ds := range map[string][]driverDiag{
						"Fern": driverDiags(runCheckerDriver(t, cmd, name)),
					} {
						if strings.HasPrefix(name, "diag_") != (len(ds) > 0) {
							t.Fatalf("%s: unexpected diagnostics: %v", label, ds)
						}
						for _, d := range ds {
							if d.code != "E051" {
								t.Fatalf("%s: expected E051, got %v", label, ds)
							}
						}
					}
				})
			}
		})
	}
}
