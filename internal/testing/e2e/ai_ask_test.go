package e2e_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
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

// ggufNames gives the name that llama.cpp has for a tensor of a checkpoint.
var ggufNames = strings.NewReplacer(
	"model.embed_tokens.", "token_embd.", "model.norm.", "output_norm.", "model.layers.", "blk.",
	".self_attn.q_proj.", ".attn_q.", ".self_attn.k_proj.", ".attn_k.", ".self_attn.v_proj.", ".attn_v.", ".self_attn.o_proj.", ".attn_output.",
	".input_layernorm.", ".attn_norm.", ".post_attention_layernorm.", ".ffn_norm.",
	".mlp.gate_proj.", ".ffn_gate.", ".mlp.up_proj.", ".ffn_up.", ".mlp.down_proj.", ".ffn_down.")

// ggufOfSafetensors gives a GGUF file with the F32 tensors of the
// safetensors file raw, under the names of llama.cpp.
func ggufOfSafetensors(t *testing.T, raw []byte) []byte {
	t.Helper()
	size := binary.LittleEndian.Uint64(raw[:8])
	var head map[string]struct {
		Dtype   string    `json:"dtype"`
		Shape   []uint64  `json:"shape"`
		Offsets [2]uint64 `json:"data_offsets"`
	}
	if err := json.Unmarshal(raw[8:8+size], &head); err != nil {
		t.Fatal(err)
	}
	delete(head, "__metadata__")
	names := make([]string, 0, len(head))
	for name := range head {
		names = append(names, name)
	}
	sort.Strings(names)
	text := func(out []byte, s string) []byte {
		return append(binary.LittleEndian.AppendUint64(out, uint64(len(s))), s...)
	}
	out := binary.LittleEndian.AppendUint32([]byte("GGUF"), 3)
	out = binary.LittleEndian.AppendUint64(out, uint64(len(names)))
	out = binary.LittleEndian.AppendUint64(out, 0)
	var data []byte
	for _, name := range names {
		e := head[name]
		if e.Dtype != "F32" {
			t.Fatalf("the tensor %s is %s, not F32", name, e.Dtype)
		}
		out = text(out, ggufNames.Replace(name))
		out = binary.LittleEndian.AppendUint32(out, uint32(len(e.Shape)))
		// The file has the last extent first.
		for i := len(e.Shape) - 1; i >= 0; i-- {
			out = binary.LittleEndian.AppendUint64(out, e.Shape[i])
		}
		out = binary.LittleEndian.AppendUint32(out, 0)
		out = binary.LittleEndian.AppendUint64(out, uint64(len(data)))
		data = append(data, raw[8+size+e.Offsets[0]:8+size+e.Offsets[1]]...)
		for len(data)%32 != 0 {
			data = append(data, 0)
		}
	}
	for len(out)%32 != 0 {
		out = append(out, 0)
	}
	return append(out, data...)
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
			if !bytes.Contains(out, []byte("stop: the token limit\nstats: load_ms=")) {
				t.Errorf("--stats does not give the stop and the measurements:\n%s", out)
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

	// The checkpoint with its weights in a GGUF file, and no safetensors
	// file.
	packed := filepath.Join(t.TempDir(), "packed")
	if err := os.Mkdir(packed, 0o755); err != nil {
		t.Fatal(err)
	}
	var packedLines []string
	for _, name := range []string{"config.json", "generation_config.json", "model.gguf", "tokenizer.json"} {
		from := name
		if name == "model.gguf" {
			from = "model.safetensors"
		}
		raw, err := os.ReadFile(filepath.Join(tiny, from))
		if err != nil {
			t.Fatal(err)
		}
		if name == "model.gguf" {
			raw = ggufOfSafetensors(t, raw)
		}
		if err := os.WriteFile(filepath.Join(packed, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		packedLines = append(packedLines, fmt.Sprintf("%x  %s\n", sha256.Sum256(raw), name))
	}
	packedSums := filepath.Join(t.TempDir(), "SHA256SUMS")
	if err := os.WriteFile(packedSums, []byte(strings.Join(packedLines, "")), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("weights in a GGUF file", func(t *testing.T) {
		out, err := exec.Command(bin, "--sums", packedSums, "--limit", "24", "--tokens", packed, "What is a fern?").CombinedOutput()
		if err != nil {
			t.Fatalf("ask: %v\n%s", err, out)
		}
		if want := "tokens: " + expectedAskTokens(t, "chat") + "\n"; !bytes.Contains(out, []byte(want)) {
			t.Errorf("the answer does not have the tokens of the reference\nwant %s got:\n%s", want, out)
		}
	})

	t.Run("stop token", func(t *testing.T) {
		// The token 9 is the ninth token of the chat answer of the
		// reference, so the answer has its first eight tokens.
		out, err := exec.Command(bin, "--sums", stopSums, "--tokens", "--stats", stops, "What is a fern?").CombinedOutput()
		if err != nil {
			t.Fatalf("ask: %v\n%s", err, out)
		}
		want := "tokens: " + strings.Join(strings.Fields(expectedAskTokens(t, "chat"))[:8], " ") + "\n"
		if !bytes.Contains(out, []byte(want)) || !bytes.Contains(out, []byte("stop: the stop token 9\n")) {
			t.Errorf("the answer does not stop at the token 9\nwant %s got:\n%s", want, out)
		}
	})

	t.Run("room", func(t *testing.T) {
		out, err := exec.Command(bin, "--sums", sums, "--limit", "4", "--room", "200", "--stats", tiny, "What is a fern?").CombinedOutput()
		// A cache for 200 tokens of this model has 26400 bytes.
		if err != nil || !bytes.Contains(out, []byte(" cache_kb=25 ")) {
			t.Errorf("ask with --room 200: %v\n%s", err, out)
		}
		out, err = exec.Command(bin, "--sums", sums, "--limit", "4", "--room", "5", tiny, "What is a fern?").CombinedOutput()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || !bytes.Contains(out, []byte("--room must not be less than ")) {
			t.Errorf("ask with a room smaller than the prompt: %v\n%s", err, out)
		}
	})

	t.Run("sampling", func(t *testing.T) {
		tokens := func(flags ...string) string {
			t.Helper()
			args := append([]string{"--sums", sums, "--limit", "12", "--raw", "--tokens"}, flags...)
			out, err := exec.Command(bin, append(args, tiny, "What is a fern?")...).CombinedOutput()
			if err != nil {
				t.Fatalf("ask %v: %v\n%s", flags, err, out)
			}
			at := bytes.LastIndex(out, []byte("tokens: "))
			if at < 0 {
				t.Fatalf("ask %v prints no tokens:\n%s", flags, out)
			}
			return strings.TrimSpace(string(out[at:]))
		}
		greedy := tokens()
		if got := tokens("--top-k", "5", "--top-p", "0.9", "--seed", "4"); got != greedy {
			t.Errorf("a temperature of 0 is not greedy: %s, want %s", got, greedy)
		}
		drawn := []string{"--temperature", "1.5", "--top-k", "20", "--top-p", "0.95", "--repeat", "1.2", "--seed", "4"}
		first := tokens(drawn...)
		if again := tokens(drawn...); again != first {
			t.Errorf("one seed gives two answers: %s and %s", first, again)
		}
		if first == greedy {
			t.Errorf("the draws give the greedy answer %s", first)
		}
		out, err := exec.Command(bin, "--sums", sums, "--top-p", "half", tiny, "What is a fern?").CombinedOutput()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || !bytes.Contains(out, []byte("--top-p must be a number")) {
			t.Errorf("ask with a top-p that is not a number: %v\n%s", err, out)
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

	// Each name has the sums of its checkpoint, so the small checkpoint is
	// not the checkpoint of a name.
	t.Run("checkpoint names", func(t *testing.T) {
		for _, name := range []string{"smollm2", "qwen3", "qwen3-q8", "qwen3-1.7b-q8"} {
			out, err := exec.Command(bin, "--checkpoint", name, tiny, "What is a fern?").CombinedOutput()
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || !bytes.Contains(out, []byte("config.json is not the file of the checkpoint: its SHA-256 is ")) {
				t.Errorf("ask --checkpoint %s with the small checkpoint: %v\n%s", name, err, out)
			}
		}
		out, err := exec.Command(bin, "--checkpoint", "qwen3-4b", tiny, "What is a fern?").CombinedOutput()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || !bytes.Contains(out, []byte("--checkpoint must be smollm2, smolvlm, qwen3-vl-2b-q8, qwen3, qwen3-q8, qwen3-1.7b-q8, qwen3-1.7b-q4 or qwen3-4b-q4")) {
			t.Errorf("ask with a name that is not a checkpoint: %v\n%s", err, out)
		}
	})
}

// A record of the harness: the facts, and the spread of each measurement.
type aiBenchRecord struct {
	Facts    map[string]string `json:"facts"`
	Command  string            `json:"command"`
	Warm     int               `json:"warm"`
	Runs     int               `json:"runs"`
	Measures map[string]struct {
		Median float64 `json:"median"`
		Least  float64 `json:"least"`
		Most   float64 `json:"most"`
	} `json:"measures"`
}

func TestAIBench(t *testing.T) {
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	dir := t.TempDir()
	built := map[string]string{}
	for _, name := range []string{"ask", "bench"} {
		built[name] = filepath.Join(dir, name)
		cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", built[name], e2eharness.RepoPath(aiExamples, name+".fern"), e2eharness.SelfHostStdlibRoot(t))
		cmd.Env = e2eharness.ChildEnv()
		if o, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fern: %v\n%s", err, o)
		}
	}
	tiny := e2eharness.RepoPath(aiExamples, "testdata", "tiny")
	ask := []string{built["ask"], "--sums", filepath.Join(tiny, "SHA256SUMS"), "--limit", "6", "--stats", tiny, "What is a fern?"}

	t.Run("record", func(t *testing.T) {
		args := append([]string{"--runs", "3", "--warm", "1", "--fact", "model=a small model", "--fact", "commit=0123abcd", "--fact", "arch=mine", "--fact", "arch=changed"}, ask...)
		var stderr bytes.Buffer
		cmd := exec.Command(built["bench"], args...)
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("bench: %v\n%s%s", err, out, stderr.Bytes())
		}
		if bytes.Count(out, []byte("\n")) != 1 {
			t.Fatalf("the record is not one line:\n%s", out)
		}
		var r aiBenchRecord
		if err := json.Unmarshal(out, &r); err != nil {
			t.Fatalf("the record is not JSON: %v\n%s", err, out)
		}
		if r.Runs != 3 || r.Warm != 1 || r.Command != strings.Join(ask, " ") || r.Facts["model"] != "a small model" || r.Facts["commit"] != "0123abcd" {
			t.Errorf("the record does not have the plan and the facts:\n%s", out)
		}
		// A fact that the command line gives two times, and that the
		// harness also reads from the computer, is in the record one time.
		if r.Facts["arch"] != "changed" || bytes.Count(out, []byte(`"arch":`)) != 1 {
			t.Errorf("the fact arch is not one field with its last value:\n%s", out)
		}
		for key, want := range map[string]float64{"prompt_tokens": 89, "answer_tokens": 6} {
			if m, ok := r.Measures[key]; !ok || m.Median != want || m.Least != want || m.Most != want {
				t.Errorf("%s = %+v, want %v in each run", key, m, want)
			}
		}
		for _, key := range []string{"load_ms", "prompt_ms", "prompt_per_s", "first_token_ms", "answer_ms", "answer_per_s", "cache_kb"} {
			if m, ok := r.Measures[key]; !ok || m.Least > m.Median || m.Median > m.Most {
				t.Errorf("%s = %+v, want a spread in order", key, m)
			}
		}
		if runtime.GOOS == "linux" && (r.Measures["peak_kb"].Median <= 0 || r.Facts["cores"] == "" || r.Facts["ram"] == "") {
			t.Errorf("on Linux the record has the peak memory and the computer:\n%s", out)
		}
	})

	for _, tc := range []struct {
		label string
		args  []string
		exit  int
		want  string
	}{
		{"usage", nil, 2, "usage: bench "},
		{"runs not a number", []string{"--runs", "many", "/bin/sh"}, 2, "--runs must be a number"},
		{"no runs", []string{"--runs", "0", "/bin/sh"}, 2, "--runs must not be less than 1"},
		{"no measurements", []string{"--runs", "1", "--warm", "0", "/bin/sh", "-c", "echo text"}, 1, `bench: the command printed no line that starts with "stats: "`},
		{"bad measurement", []string{"--runs", "1", "--warm", "0", "/bin/sh", "-c", "echo stats: a=1 b"}, 1, `bench: the part "b" of the measurements is not KEY=NUMBER`},
		{"different keys", []string{"--runs", "2", "--warm", "0", "/bin/sh", "-c", `echo "stats: k$$=1"`}, 1, "bench: two runs printed different keys"},
		{"command fails", []string{"--runs", "1", "--warm", "0", "/bin/sh", "-c", "echo broken >&2; exit 3"}, 1, "bench: the command ended with the status 3: broken"},
		{"no such command", []string{"--runs", "1", "--warm", "0", filepath.Join(dir, "none")}, 1, "bench: the program cannot run "},
	} {
		t.Run(tc.label, func(t *testing.T) {
			out, err := exec.Command(built["bench"], tc.args...).CombinedOutput()
			code := 0
			if exit, ok := err.(*exec.ExitError); ok {
				code = exit.ExitCode()
			}
			if code != tc.exit || !bytes.Contains(out, []byte(tc.want)) {
				t.Errorf("exit %d, want %d with %q:\n%s", code, tc.exit, tc.want, out)
			}
		})
	}
}

// session_test.fern checks std/ai/session with the small checkpoint: one
// worker for two prompts, a stop in one step, a cancel, a failure, a
// check of the load, the cache that stays between two prompts, the
// memory of the worker, and the tokens of the context. With the small
// checkpoints that read pictures, it checks the tokens of answers about
// pictures, and the cache of a picture.
func TestAISession(t *testing.T) {
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	bin := filepath.Join(t.TempDir(), "session_test")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", bin, e2eharness.RepoPath(aiExamples, "session_test.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern: %v\n%s", err, o)
	}
	out, err := exec.Command(bin, e2eharness.RepoPath(aiExamples, "testdata", "tiny"), e2eharness.RepoPath(aiExamples, "testdata", "tiny-viewer"), e2eharness.RepoPath(aiExamples, "checkpoints", "house.png"), e2eharness.RepoPath(aiExamples, "testdata", "tiny-scene")).CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("# pass 16\n")) || !bytes.Contains(out, []byte("# fail 0\n")) {
		t.Fatalf("session_test: %v\n%s", err, out)
	}
}

// turns.fern measures each turn of a conversation with the cache of the
// turn before it and with a new cache. The context of the small
// checkpoint has room for two turns. Each one has the same text with the
// two caches, and the model reads fewer tokens of the second prompt with
// the kept cache. A third turn fails, and the program tells the cause.
func TestAITurns(t *testing.T) {
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	bin := filepath.Join(t.TempDir(), "turns")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", bin, e2eharness.RepoPath(aiExamples, "turns.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern: %v\n%s", err, o)
	}
	out, err := exec.Command(bin, e2eharness.RepoPath(aiExamples, "testdata", "tiny"), "2").CombinedOutput()
	if err != nil {
		t.Fatalf("turns: %v\n%s", err, out)
	}
	lines := regexp.MustCompile(`(?m)^turn .* prompt_read new=(\d+) kept=(\d+) same_text=true `).FindAllStringSubmatch(string(out), -1)
	if len(lines) != 2 {
		t.Fatalf("turns: %d turns have the same text with the two caches, want 2\n%s", len(lines), out)
	}
	if o, err := exec.Command(bin, e2eharness.RepoPath(aiExamples, "testdata", "tiny"), "3").CombinedOutput(); err == nil || !bytes.Contains(o, []byte("turns: decoder: ")) {
		t.Errorf("turns with a full context: %v\n%s", err, o)
	}
	for i, m := range lines[1:] {
		fresh, _ := strconv.Atoi(m[1])
		kept, _ := strconv.Atoi(m[2])
		if kept >= fresh {
			t.Errorf("turn %d: the model read %d tokens with the kept cache and %d with a new cache", i+2, kept, fresh)
		}
	}
}

// logits.fern compares the scores of a model with a reference file.
// testdata/logits.tsv has the scores of the transformers library for the
// small checkpoint.
func TestAILogits(t *testing.T) {
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "logits")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", bin, e2eharness.RepoPath(aiExamples, "logits.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern: %v\n%s", err, o)
	}
	tiny := e2eharness.RepoPath(aiExamples, "testdata", "tiny")
	reference, err := os.ReadFile(e2eharness.RepoPath(aiExamples, "testdata", "logits.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	// The first score of the first line, moved by 0.4, and the first two
	// tokens of the first line in the other order.
	line, _, _ := strings.Cut(string(reference), "\n")
	prompt, scores, _ := strings.Cut(line, "\t")
	parts := strings.Fields(scores)
	token, score, _ := strings.Cut(parts[0], ":")
	value, err := strconv.ParseFloat(score, 64)
	if err != nil {
		t.Fatal(err)
	}
	rest := strings.Join(parts[2:], " ")
	moved := fmt.Sprintf("%s\t%s:%f %s %s", prompt, token, value+0.4, parts[1], rest)
	swapped := fmt.Sprintf("%s\t%s %s %s", prompt, parts[1], parts[0], rest)
	for _, tc := range []struct {
		label     string
		args      []string
		reference string
		exit      int
		want      string
	}{
		{"within", nil, string(reference), 0, "the largest difference from the reference is "},
		{"a score is far", nil, moved, 1, "logits: the largest difference from the reference is 0.39999"},
		{"a wide bound", []string{"--within", "0.5"}, moved, 0, "the largest difference from the reference is 0.39999"},
		{"a different best token", nil, swapped, 1, "logits: after \"What is a fern?\" the best token is 344, and the reference has 360"},
		{"no lines", nil, "\n", 1, "logits: the reference has no lines"},
		{"a bad part", nil, "A fern is\t12\n", 1, "logits: the part \"12\" is not TOKEN:SCORE"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "reference.tsv")
			if err := os.WriteFile(path, []byte(tc.reference), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(bin, append(tc.args, tiny, path)...).CombinedOutput()
			code := 0
			if exit, ok := err.(*exec.ExitError); ok {
				code = exit.ExitCode()
			}
			if code != tc.exit || !bytes.Contains(out, []byte(tc.want)) {
				t.Errorf("exit %d, want %d with %q:\n%s", code, tc.exit, tc.want, out)
			}
		})
	}
	if out, err := exec.Command(bin).CombinedOutput(); err == nil || !bytes.Contains(out, []byte("usage: logits ")) {
		t.Errorf("logits with no arguments: %v\n%s", err, out)
	}
}
