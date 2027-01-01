package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const compilerCensusProgram = `function label(n: i32): string {
  if (n % 2 == 0) {
    return "an even number of items";
  }
  return "an odd number of items";
}

function sum(xs: i32[]): i32 {
  let t: i32 = 0;
  for x in xs {
    t = t + x;
  }
  return t;
}

function main(): i32 {
  let xs: i32[] = [];
  let i: i32 = 0;
  while (i < 10) {
    xs = xs.append(i);
    i = i + 1;
  }
  print(label(xs.len()) + " in the list");
  return sum(xs);
}
`

func TestSelfHostCompilerFreesWhatItAllocatesX86_64(t *testing.T) {
	_, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "fern.fern", "drivers/checker_check_run.fern")
	stdlib := e2eharness.SelfHostStdlibRoot(t)

	compiler := filepath.Join(dir, "fern-leakcheck")
	stage0 := e2eharness.Stage0Compiler(t)
	err := withBuildMemoryMB(e2eharness.DriverBuildWeightMB("fern.fern"), func() error {
		cmd := exec.Command(stage0, "-target", e2eharness.TargetX86_64Linux, "-o", compiler,
			filepath.Join(dir, "fern.fern"), stdlib)
		cmd.Env = e2eharness.ChildEnv("FERN_LEAKCHECK=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("build the leakcheck compiler: %v\n%s", err, out)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	prog := filepath.Join(dir, "census_prog.fern")
	if err := os.WriteFile(prog, []byte(compilerCensusProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	x86Bin := filepath.Join(out, "prog-x86")
	for _, c := range []struct {
		name string
		args []string
		src  string
	}{
		{"x86-64 binary", []string{"-target", "x86-64-linux", "-o", x86Bin}, prog},
		{"x86-64 asm", []string{"-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(out, "x86.s")}, prog},
		{"x86-64 binary -g", []string{"-target", "x86-64-linux", "-g", "-o", filepath.Join(out, "x86-g")}, prog},
		{"arm64 binary", []string{"-target", "arm64-linux", "-o", filepath.Join(out, "arm64")}, prog},
		{"arm64 asm", []string{"-target", "arm64-linux", "-emit", "asm", "-o", filepath.Join(out, "arm64.s")}, prog},
		{"arm64-android binary", []string{"-target", "arm64-android", "-o", filepath.Join(out, "android")}, prog},
		{"arm64-darwin binary", []string{"-target", "arm64-darwin", "-o", filepath.Join(out, "darwin")}, prog},
		{"wasm core module", []string{"-target", "wasm32-wasi", "-emit", "core-module", "-o", filepath.Join(out, "prog.wasm")}, prog},
		// More than one process emits a module of this size in parts, and the compiler emits some of them itself.
		{"x86-64 asm of checker driver", []string{"-jobs", "4", "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(out, "checker.s")}, filepath.Join(dir, "drivers", "checker_check_run.fern")},
		{"x86-64 binary of checker driver", []string{"-jobs", "4", "-target", "x86-64-linux", "-o", filepath.Join(out, "checker")}, filepath.Join(dir, "drivers", "checker_check_run.fern")},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			compilerCensus(t, runnerCommand(runner, compiler, append(c.args, c.src, stdlib)...), 0)
		})
	}

	// A mode that is not a compile, and the output that shows that it did its work.
	broken := filepath.Join(dir, "broken.fern")
	ugly := filepath.Join(dir, "ugly.fern")
	doc := filepath.Join(dir, "doc.fern.md")
	pkg := filepath.Join(dir, "app")
	writeTree(t, dir, map[string]string{
		"broken.fern":   strings.Replace(compilerCensusProgram, "return sum(xs);", `return sum("text") + absent;`, 1),
		"ugly.fern":     strings.ReplaceAll(compilerCensusProgram, "  ", " "),
		"doc.fern.md":   "# A document\n\n```fern\n<<*>>=\npub function one(): i32 {\n  return 1;\n}\n```\n",
		"dep/fern.toml": "[package]\nname = \"dep\"\n",
		"dep/lib.fern":  "pub function two(): i32 {\n  return 2;\n}\n",
		"app/fern.toml": "[package]\nname = \"app\"\n\n[dependencies]\ndep = { path = \"../dep\" }\n",
		"app/main.fern": "import \"dep\";\n\nfunction main(): i32 {\n  return dep.two();\n}\n",
	})
	uri := fileURI(prog)
	at := func(id int, method string, line, character int) lspMsg {
		return lspMsg{"id": id, "method": "textDocument/" + method, "params": lspMsg{
			"textDocument": lspMsg{"uri": uri}, "position": lspMsg{"line": line, "character": character},
			"context": lspMsg{"includeDeclaration": true}, "newName": "renamed"}}
	}
	whole := func(id int, method string) lspMsg {
		return lspMsg{"id": id, "method": "textDocument/" + method, "params": lspMsg{
			"textDocument": lspMsg{"uri": uri}, "context": lspMsg{"diagnostics": []lspMsg{}},
			"range": lspMsg{"start": lspMsg{"line": 0, "character": 0}, "end": lspMsg{"line": 27, "character": 0}}}}
	}
	var editor strings.Builder
	for _, m := range session(
		lspOpen(uri, compilerCensusProgram),
		at(2, "hover", 23, 9), at(3, "completion", 23, 11), at(4, "definition", 23, 9),
		at(5, "references", 7, 10), at(6, "signatureHelp", 23, 13), at(7, "rename", 7, 10),
		whole(8, "documentSymbol"), whole(9, "semanticTokens/full"), whole(10, "inlayHint"), whole(11, "codeAction"),
		lspFormat(12, uri),
		lspChange(uri, strings.Replace(compilerCensusProgram, "return sum(xs);", "return sum(absent);", 1)),
		at(13, "hover", 23, 9),
		lspChange(uri, "function main(: i32 {"),
		lspChange(uri, compilerCensusProgram),
		lspClose(uri),
	) {
		editor.Write(lspFrameBytes(t, m))
	}
	for _, c := range []struct {
		name  string
		args  []string
		stdin string
		code  int
		want  string
	}{
		{"check", []string{"-check", prog, stdlib}, "", 0, ""},
		{"check of a program with errors", []string{"-check", broken, stdlib}, "", 1, "absent"},
		{"check of a package", []string{"-check", pkg, stdlib}, "", 0, ""},
		{"interp", []string{"-interp", prog, stdlib}, "", 45, "an even number of items in the list"},
		{"repl", []string{"-repl", stdlib}, "let s = \"a string for the heap of the session\";\ns + s\nabsent\n1 +\n", 0, "session"},
		{"language server", []string{"-lsp", stdlib}, editor.String(), 0, `"id":13`},
		{"fmt", []string{"-fmt", ugly}, "", 0, "  let t: i32 = 0;"},
		{"lint", []string{"-lint", prog}, "", 0, ""},
		{"doc", []string{"-doc", doc}, "", 0, "one"},
		{"tangle", []string{"-tangle", doc}, "", 0, "return 1;"},
		{"weave", []string{"-weave", doc}, "", 0, "A document"},
		{"vendor", []string{"-vendor", pkg}, "", 0, "1 package(s)"},
		{"explain", []string{"-explain", "E043", stdlib}, "", 0, "E043"},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			cmd := runnerCommand(runner, compiler, c.args...)
			cmd.Stdin = strings.NewReader(c.stdin)
			if out := compilerCensus(t, cmd, c.code); !strings.Contains(out, c.want) {
				t.Errorf("output has no %q:\n%s", c.want, out)
			}
		})
	}

	t.Run("signed_index", func(t *testing.T) {
		reg := filepath.Join(dir, "registry")
		key, index := filepath.Join(reg, "key.pem"), filepath.Join(reg, "index.toml")
		const entries = "serial = 3\n[dep]\n\"1.0.0\" = { path = \"pkgs/dep-1.0.0\" }\n"
		writeTree(t, reg, map[string]string{"index.toml": entries, "pkgs/dep-1.0.0/fern.toml": "[package]\nname = \"dep\"\n"})
		mode := func(code int, want string, args ...string) string {
			t.Helper()
			out := compilerCensus(t, runnerCommand(runner, compiler, args...), code)
			if !strings.Contains(out, want) {
				t.Errorf("%v: output has no %q:\n%s", args, want, out)
			}
			return out
		}
		mode(0, "index_key = ", "-index-keygen", key)
		mode(1, "already exists", "-index-keygen", key)
		keyLine, _, _ := strings.Cut(mode(0, "index_key = ", "-sign-index", "-key", key, index), "\n")
		mode(1, "needs -key FILE", "-sign-index", index)
		writeTree(t, reg, map[string]string{"fern.toml": "[package]\nname = \"app\"\nindex = \"index.toml\"\n" + keyLine + "\n[dependencies]\ndep = \"1.0.0\"\n"})
		mode(0, "1 package(s) pinned", "-resolve", reg)
		writeTree(t, reg, map[string]string{"index.toml": strings.Replace(entries, "serial = 3", "serial = 2", 1)})
		mode(1, "does not verify against index_key", "-resolve", reg)
		mode(0, "index_key = ", "-sign-index", "-key", key, index)
		mode(1, "is below index serial 3", "-resolve", reg)
	})

	run := runnerCommand(runner, x86Bin)
	got, _ := run.Output()
	if code := run.ProcessState.ExitCode(); code != 45 || string(got) != "an even number of items in the list\n" {
		t.Errorf("compiled program exited %d with %q, want 45 and its line", code, got)
	}
}

// compilerCensus runs a compiler that has the leak census, and gives its output.
func compilerCensus(t *testing.T, cmd *exec.Cmd, code int) string {
	t.Helper()
	if cmd.Env == nil {
		cmd.Env = e2eharness.ChildEnv()
	}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
		t.Fatalf("exit %v, want %d\n%s%s", err, code, stdout.String(), stderr.String())
	}
	var allocs, frees, live int64
	if _, err := fmtSscan(leakSummaryLine(stderr.String()), &allocs, &frees, &live); err != nil || allocs == 0 {
		t.Fatalf("no leakcheck summary from the compiler: %v\n%s", err, stderr.String())
	}
	if allocs != frees || live != 0 {
		t.Errorf("compiler census allocs=%d frees=%d live_bytes=%d, want every allocation freed", allocs, frees, live)
	}
	return stdout.String() + stderr.String()
}

func runnerCommand(runner []string, bin string, args ...string) *exec.Cmd {
	argv := append(append(append([]string{}, runner...), bin), args...)
	return exec.Command(argv[0], argv[1:]...)
}
