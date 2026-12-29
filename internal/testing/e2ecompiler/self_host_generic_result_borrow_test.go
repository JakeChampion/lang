package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func genericResultBorrowCases(t *testing.T, bin string, runner []string, dir string) {
	t.Helper()
	for _, name := range []string{
		"associated_factory_result_is_owned",
		"diag_e051_associated_factory_borrowed_argument",
		"diag_e051_associated_factory_shadowed_type",
		"diag_e051_generic_result_identity",
		"diag_e051_cell_constructor_borrowed_payload",
		"diag_e051_cell_constructor_payload_alias",
		"diag_e051_cell_setter_borrowed_result",
		"diag_e051_cell_setter_alias",
		"diag_e051_cell_setter_local",
		"diag_e051_borrowing_call_own_argument",
		"diag_e051_cell_setter_own_parameter",
		"diag_e051_generic_result_index",
		"diag_e051_generic_result_for",
		"diag_e051_generic_callback_capture",
		"diag_e051_generic_callback_owned",
		"diag_e051_generic_callback_local",
		"diag_e051_generic_callback_forward",
		"diag_e051_generic_callback_capture_helper",
		"diag_e051_method_callback_keeps_capture",
		"diag_e051_method_callback_shadow_let",
		"diag_e051_method_callback_shadow_if_let",
		"diag_e051_method_callback_shadow_match",
		"generic_result_owned_and_handle_free",
		"cell_constructor_result_ownership",
		"cell_setter_owned_payloads",
		"fresh_call_own_argument",
		"generic_callback_copies_and_shared_results",
		"method_callback_captured_argument",
	} {
		t.Run(name, func(t *testing.T) {
			path := e2eharness.RepoPath("conformance", "cases", name, "main.fern")
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			check := func(label string, ds []driverDiag) {
				t.Helper()
				if !strings.HasPrefix(name, "diag_") {
					if len(ds) != 0 {
						t.Fatalf("%s: want no diagnostics, got %v", label, ds)
					}
					return
				}
				if len(ds) == 0 {
					t.Fatalf("%s: want E051, got no diagnostics", label)
				}
				for _, d := range ds {
					if d.code != "E051" {
						t.Fatalf("%s: want only E051, got %v", label, ds)
					}
				}
			}
			command := exec.Command(bin)
			if len(runner) > 0 {
				args := append(append([]string{}, runner[1:]...), bin)
				command = exec.Command(runner[0], args...)
			}
			command.Stdin = strings.NewReader(string(source))
			check("self-host", driverDiags(runCheckerDriver(t, command, filepath.Base(name))))
		})
	}
	sources := map[string]string{"diag_builtin_shadow": callbackBuiltinShadowSource, "scalar_builtin_shadow": callbackBuiltinScalarShadowSource, "owned_callback_result": callbackOwnedResultSource, "diag_nested_callback_capture": callbackNestedCaptureSource, "diag_aggregate_callback_capture": callbackAggregateCaptureSource, "diag_array_callback_capture": callbackArrayCaptureSource}
	for name, source := range localLambdaResultSources {
		sources[name] = source
	}
	for name, source := range sources {
		t.Run(name, func(t *testing.T) {
			command := exec.Command(bin)
			if len(runner) > 0 {
				command = exec.Command(runner[0], append(append([]string{}, runner[1:]...), bin)...)
			}
			command.Stdin = strings.NewReader(source)
			for label, ds := range map[string][]driverDiag{"self-host": driverDiags(runCheckerDriver(t, command, name))} {
				negative := strings.HasPrefix(name, "diag_")
				if negative != (len(ds) > 0) {
					t.Fatalf("%s: unexpected diagnostics: %v", label, ds)
				}
				for _, d := range ds {
					if d.code != "E051" {
						t.Fatalf("%s: expected E051: %v", label, ds)
					}
				}
			}
		})
	}

}

func TestSelfHostGenericResultBorrowX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/checker_codes_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/checker_codes_run.fern", "generic_result_checker")
	genericResultBorrowCases(t, bin, runner, dir)
}

func TestSelfHostGenericResultBorrowWasm(t *testing.T) {
	wasmtime, err := exec.LookPath("wasmtime")
	if err != nil {
		t.Skip("wasmtime not on PATH")
	}
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/checker_codes_run.fern")
	bin := buildSelfHostBinFor(t, dir, "drivers/checker_codes_run.fern", "generic_result_checker.wasm", e2eharness.TargetWasm32Wasi)
	genericResultBorrowCases(t, bin, []string{wasmtime, "run"}, dir)
}
