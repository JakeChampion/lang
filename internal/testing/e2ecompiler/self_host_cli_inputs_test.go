package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfHostOutputThatIsASourceIsRefused(t *testing.T) {
	cli := newStrictCLI(t)
	dir := t.TempDir()
	const prog = "import \"./lib\";\nfunction main(): i32 { print(lib.word()); return 0; }\n"
	const lib = "pub function word(): string { return \"w\"; }\n"
	src := filepath.Join(dir, "prog.fern")
	libPath := filepath.Join(dir, "lib.fern")
	link := filepath.Join(dir, "link.fern")
	for path, text := range map[string]string{src: prog, libPath: lib} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(src, link); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		out  string
	}{
		{"entry", src},
		{"entry_through_another_spelling", filepath.Join(dir, ".", "sub", "..", "prog.fern")},
		{"entry_through_a_link", link},
		{"imported_module", libPath},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "entry_through_another_spelling" {
				if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := runX86_64Bin(cli.runner, cli.bin, "-target", "x86-64-linux", "-o", tc.out, src, cli.stdlib)
			var stderr strings.Builder
			cmd.Stderr = &stderr
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != 2 {
				t.Errorf("exit %d, want 2\nstderr:\n%s", code, stderr.String())
			}
			if !strings.Contains(stderr.String(), "fern: the output \""+tc.out+"\" is the source file") {
				t.Errorf("stderr does not name the output and the source file:\n%s", stderr.String())
			}
			for path, text := range map[string]string{src: prog, libPath: lib} {
				got, err := os.ReadFile(path)
				if err != nil || string(got) != text {
					t.Errorf("%s changed: %q, %v", path, got, err)
				}
			}
		})
	}

	out := filepath.Join(dir, "prog.bin")
	cmd := runX86_64Bin(cli.runner, cli.bin, "-target", "x86-64-linux", "-o", out, src, cli.stdlib)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("an output that is not a source: %v\n%s", err, msg)
	}
	if msg, err := runX86_64Bin(cli.runner, cli.bin, "-target", "x86-64-linux", "-o", out, src, cli.stdlib).CombinedOutput(); err != nil {
		t.Fatalf("a second build to the same output: %v\n%s", err, msg)
	}
}

func TestSelfHostSecondProgramIsRefused(t *testing.T) {
	cli := newStrictCLI(t)
	dir := t.TempDir()
	ok := filepath.Join(dir, "ok.fern")
	bad := filepath.Join(dir, "bad.fern")
	if err := os.WriteFile(ok, []byte("import \"std/process\";\n\nfunction main(): i32 {\n  for a in process.arguments() { print(a); }\n  return 0;\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("function main(): i32 { return \"text\"; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "ok.bin")
	for _, argv := range [][]string{
		{"-check", ok, cli.stdlib, bad},
		{"-target", "x86-64-linux", "-o", out, ok, cli.stdlib, "extra"},
		{"-target", "x86-64-linux", "-o", out, ok, cli.stdlib, "--", "extra"},
	} {
		cmd := runX86_64Bin(cli.runner, cli.bin, argv...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		_ = cmd.Run()
		if code := cmd.ProcessState.ExitCode(); code != 2 {
			t.Errorf("fern %s: exit %d, want 2\nstderr:\n%s", strings.Join(argv, " "), code, stderr.String())
		}
		want := "fern: one program expected, got \"" + ok + "\" and \"" + argv[len(argv)-1] + "\""
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("fern %s: stderr does not have %q:\n%s", strings.Join(argv, " "), want, stderr.String())
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("fern %s: wrote %s although it was refused", strings.Join(argv, " "), out)
		}
	}

	got, err := runX86_64Bin(cli.runner, cli.bin, "-interp", ok, cli.stdlib, bad).Output()
	if err != nil {
		t.Fatalf("-interp with an argument for the program: %v", err)
	}
	if !strings.HasSuffix(string(got), bad+"\n") {
		t.Errorf("-interp did not pass the argument to the program: %q", got)
	}
}
