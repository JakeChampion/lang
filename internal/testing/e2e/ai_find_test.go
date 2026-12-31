package e2e_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// find.fern puts pictures in the order of their scores for a text. The test
// runs it on a CLIP checkpoint with random weights, from the files of the
// checkpoint to the scores, with no download.
func TestAIFind(t *testing.T) {
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	bin := filepath.Join(t.TempDir(), "find")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", bin, e2eharness.RepoPath(aiExamples, "find.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern: %v\n%s", err, o)
	}
	tiny := e2eharness.RepoPath(aiExamples, "testdata", "tiny-finder")
	house := e2eharness.RepoPath(aiExamples, "checkpoints", "house.png")

	raw, err := os.ReadFile(e2eharness.RepoPath(aiExamples, "testdata", "finder-expected.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		score, text, _ := strings.Cut(line, "\t")
		t.Run("text "+text, func(t *testing.T) {
			want, err := strconv.ParseFloat(score, 64)
			if err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(bin, tiny, text, house).CombinedOutput()
			if err != nil {
				t.Fatalf("find: %v\n%s", err, out)
			}
			number, name, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
			got, err := strconv.ParseFloat(number, 64)
			// The tool gives the matrices of the pictures 8 bits.
			if err != nil || got < want-6 || got > want+6 || name != house {
				t.Errorf("want a score near %v for %s, got:\n%s", want, house, out)
			}
		})
	}

	for _, c := range []struct {
		label string
		args  []string
		code  int
		want  string
	}{
		{"usage", []string{tiny, "a"}, 2, "usage: find DIR TEXT FILE..."},
		{"no checkpoint", []string{t.TempDir(), "a", house}, 1, "/config.json"},
		{"no picture", []string{tiny, "a", filepath.Join(tiny, "config.json")}, 1, "the file is not a picture that the module reads"},
	} {
		t.Run(c.label, func(t *testing.T) {
			out, err := exec.Command(bin, c.args...).CombinedOutput()
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != c.code || !bytes.Contains(out, []byte(c.want)) {
				t.Fatalf("want exit %d with %q, got %v\n%s", c.code, c.want, err, out)
			}
		})
	}
}
