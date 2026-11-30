package e2ecompiler

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The build gate does not read the body of a standard library function that
// the program cannot reach. FERN_DEBUG_GATE_ALL=1 makes the gate read each
// body. The two modes must emit the same bytes.
func TestSelfHostGateReadsReachedBodies(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, name := range []string{"json_detail_test.fern", "http_body_json_test.fern", "montgomery_test.fern", "map_verbs_test.fern"} {
		for _, target := range []string{"x86-64-linux", "wasm32-wasi"} {
			t.Run(name+"/"+target, func(t *testing.T) {
				t.Parallel()
				src := e2eharness.RepoPath(filepath.Join("tests", "stdlib", name))
				read := func(env ...string) []byte {
					out, err := os.ReadFile(cli.emit(t, src, target, env...))
					if err != nil {
						t.Fatal(err)
					}
					return out
				}
				if reached, all := read(), read("FERN_DEBUG_GATE_ALL=1"); !bytes.Equal(reached, all) {
					t.Errorf("the output has %d bytes, and %d bytes when the gate reads each body", len(reached), len(all))
				}
			})
		}
	}
}

// A function of the program that nothing calls is not in the standard
// library, so the gate reads its body.
func TestSelfHostGateReadsUncalledProgramBody(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	program := `import "std/json";

function uncalled(): i32 {
  return "text";
}

function main(): i32 {
  return 0;
}
`
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	msg, err := cli.compileCmd("x86-64-linux", filepath.Join(dir, "out"), src).CombinedOutput()
	if err == nil {
		t.Fatal("the compile passed, want an error in `uncalled`")
	}
	if !strings.Contains(string(msg), "main.fern:4:") {
		t.Errorf("no error at line 4 of main.fern:\n%s", msg)
	}
}
