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

// A check reads the bodies that the build gate reads, and each body of the
// program.
func TestSelfHostCheckReadsReachedBodies(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"root/std/parts.fern": "pub function good(): i32 { return 1; }\npub function bad(): i32 { return \"text\"; }\n",
		"good.fern":           "import \"std/parts\";\nfunction main(): i32 { return parts.good(); }\n",
		"bad.fern":            "import \"std/parts\";\nfunction main(): i32 { return parts.bad(); }\n",
		"uncalled.fern":       "import \"std/parts\";\nfunction uncalled(): i32 { return parts.bad(); }\nfunction main(): i32 { return 0; }\n",
	})
	for _, c := range []struct {
		name, env, want string
	}{
		{"good.fern", "", ""},
		{"good.fern", "FERN_DEBUG_GATE_ALL=1", "parts.fern:2:"},
		{"bad.fern", "", "parts.fern:2:"},
		{"uncalled.fern", "", "parts.fern:2:"},
	} {
		cmd := runnerCommand(cli.runner, cli.bin, "-check", filepath.Join(dir, c.name), filepath.Join(dir, "root"))
		cmd.Env = append(os.Environ(), c.env)
		out, err := cmd.CombinedOutput()
		if (err != nil) != (c.want != "") || !strings.Contains(string(out), c.want) {
			t.Errorf("%s %s: %v\n%s\nwant %q", c.name, c.env, err, out, c.want)
		}
	}
}
