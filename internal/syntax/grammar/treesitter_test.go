package grammar

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/envflag"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

const treeSitterDir = "../../../editors/tree-sitter-fern"

// treeSitter gives a function that runs the parser generator in a directory.
func treeSitter(t *testing.T) func(dir string, args ...string) (string, error) {
	t.Helper()
	bin, err := exec.LookPath("tree-sitter")
	if err != nil {
		if envflag.On("FERN_REQUIRE_TREE_SITTER") {
			t.Fatal("tree-sitter is not on the PATH and FERN_REQUIRE_TREE_SITTER=1")
		}
		t.Skip("tree-sitter is not on the PATH: see scripts/toolchain-env")
	}
	cache := t.TempDir()
	return func(dir string, args ...string) (string, error) {
		cmd := exec.Command(bin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "XDG_CACHE_HOME="+cache, "NO_COLOR=1")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

func TestTreeSitterParserIsGenerated(t *testing.T) {
	run := treeSitter(t)
	dir := t.TempDir()
	for _, name := range []string{"grammar.js", "tree-sitter.json"} {
		data, err := os.ReadFile(filepath.Join(treeSitterDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := run(dir, "generate", "--abi", "14"); err != nil {
		t.Fatalf("generate: %v\n%s", err, out)
	}
	err := filepath.WalkDir(filepath.Join(dir, "src"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		got, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if want, err := os.ReadFile(filepath.Join(treeSitterDir, rel)); err != nil || !bytes.Equal(got, want) {
			t.Errorf("editors/tree-sitter-fern/%s is not up to date: run `tree-sitter generate --abi 14` there", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTreeSitterCorpus(t *testing.T) {
	if out, err := treeSitter(t)(treeSitterDir, "test"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestTreeSitterParsesEveryParsedSource(t *testing.T) {
	run := treeSitter(t)
	dir := t.TempDir()
	names := map[string]string{}
	var paths []string
	for _, path := range fernSources(t, "../../..") {
		sources, err := grammarSources(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, source := range sources {
			if _, perr := parser.Parse(source.Code); perr != nil {
				continue
			}
			file, err := filepath.Abs(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(path, ".fern.md") {
				file = filepath.Join(dir, fmt.Sprintf("%d.fern", len(paths)))
				if err := os.WriteFile(file, []byte(source.Code), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			names[file] = relPath(path) + " " + source.Path
			paths = append(paths, file)
		}
	}
	if len(paths) == 0 {
		t.Fatal("no parseable .fern sources found: the gate is not running")
	}
	list := filepath.Join(dir, "paths")
	if err := os.WriteFile(list, []byte(strings.Join(paths, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(treeSitterDir, "parse", "--quiet", "--stat", "--paths", list)
	if !strings.Contains(out, fmt.Sprintf("Total parses: %d;", len(paths))) {
		t.Fatalf("tree-sitter did not parse %d files: %v\n%.2000s", len(paths), err, out)
	}
	failed := 0
	for _, line := range strings.Split(out, "\n") {
		if file, rest, ok := strings.Cut(line, "\t"); ok && (strings.Contains(rest, "(ERROR") || strings.Contains(rest, "(MISSING")) {
			failed++
			t.Errorf("%s: %s", names[strings.TrimSpace(file)], rest[strings.Index(rest, "("):])
		}
	}
	if err != nil && failed == 0 {
		t.Errorf("tree-sitter: %v\n%.2000s", err, out)
	}
	t.Logf("tree-sitter parsed %d sources", len(paths))
}
