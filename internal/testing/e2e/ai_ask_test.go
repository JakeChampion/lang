package e2e_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const aiExamples = "examples/ai"

// expectedAskTokens gives the tokens that the reference library gives for
// the checkpoint of testdata/tiny, from the line of expected.txt that
// starts with label.
func expectedAskTokens(t *testing.T, label string) string {
	t.Helper()
	raw, err := os.ReadFile(e2eharness.RepoPath(aiExamples, "testdata", "expected.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if _, tokens, found := strings.Cut(line, ": "); found && strings.HasPrefix(line, label+" ") {
			return tokens
		}
	}
	t.Fatalf("expected.txt has no line for %q", label)
	return ""
}

// ask.fern gives a question to a language model. The test runs it on a
// checkpoint with random weights: the complete path from the files of a
// checkpoint to the tokens of an answer, with no download.
func TestAIAsk(t *testing.T) {
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	bin := filepath.Join(t.TempDir(), "ask")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", bin, e2eharness.RepoPath(aiExamples, "ask.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern: %v\n%s", err, o)
	}
	tiny := e2eharness.RepoPath(aiExamples, "testdata", "tiny")
	sums := filepath.Join(tiny, "SHA256SUMS")

	t.Run("usage", func(t *testing.T) {
		out, err := exec.Command(bin).CombinedOutput()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 2 || !bytes.Contains(out, []byte("usage: ask ")) {
			t.Fatalf("ask with no arguments: %v\n%s", err, out)
		}
	})

	for _, mode := range []struct {
		label string
		flags []string
	}{{"chat", nil}, {"raw", []string{"--raw"}}} {
		t.Run(mode.label, func(t *testing.T) {
			args := append([]string{"--sums", sums, "--limit", "24", "--tokens", "--stats"}, mode.flags...)
			out, err := exec.Command(bin, append(args, tiny, "What is a fern?")...).CombinedOutput()
			if err != nil {
				t.Fatalf("ask: %v\n%s", err, out)
			}
			if want := "tokens: " + expectedAskTokens(t, mode.label) + "\n"; !bytes.Contains(out, []byte(want)) {
				t.Errorf("the answer does not have the tokens of the reference\nwant %s got:\n%s", want, out)
			}
			if !bytes.Contains(out, []byte("stop at the token limit")) {
				t.Errorf("--stats does not name the stop:\n%s", out)
			}
		})
	}

	// A copy of the checkpoint whose answers also stop at the token 9, with
	// the sums of its files.
	stops := filepath.Join(t.TempDir(), "stops")
	if err := os.Mkdir(stops, 0o755); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, name := range []string{"config.json", "generation_config.json", "model.safetensors", "tokenizer.json"} {
		raw, err := os.ReadFile(filepath.Join(tiny, name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "generation_config.json" {
			raw = []byte(`{"eos_token_id": [2, 9]}`)
		}
		if err := os.WriteFile(filepath.Join(stops, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, fmt.Sprintf("%x  %s\n", sha256.Sum256(raw), name))
	}
	stopSums := filepath.Join(t.TempDir(), "SHA256SUMS")
	if err := os.WriteFile(stopSums, []byte(strings.Join(lines, "")), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("stop token", func(t *testing.T) {
		// The token 9 is the ninth token of the chat answer of the
		// reference, so the answer has its first eight tokens.
		out, err := exec.Command(bin, "--sums", stopSums, "--tokens", "--stats", stops, "What is a fern?").CombinedOutput()
		if err != nil {
			t.Fatalf("ask: %v\n%s", err, out)
		}
		want := "tokens: " + strings.Join(strings.Fields(expectedAskTokens(t, "chat"))[:8], " ") + "\n"
		if !bytes.Contains(out, []byte(want)) || !bytes.Contains(out, []byte("stop at the stop token 9")) {
			t.Errorf("the answer does not stop at the token 9\nwant %s got:\n%s", want, out)
		}
	})

	t.Run("changed file", func(t *testing.T) {
		out, err := exec.Command(bin, "--sums", sums, stops, "What is a fern?").CombinedOutput()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || !bytes.Contains(out, []byte("generation_config.json is not the file of the checkpoint: its SHA-256 is ")) {
			t.Fatalf("ask with a changed file: %v\n%s", err, out)
		}
	})

	t.Run("wrong checkpoint", func(t *testing.T) {
		out, err := exec.Command(bin, tiny, "What is a fern?").CombinedOutput()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || !bytes.Contains(out, []byte("config.json is not the file of the checkpoint: its SHA-256 is ")) {
			t.Fatalf("ask with the sums of a different checkpoint: %v\n%s", err, out)
		}
	})
}
