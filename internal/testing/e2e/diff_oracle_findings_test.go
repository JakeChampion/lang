package e2e

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type selfHostFinding struct {
	Test  string `json:"test"`
	Seed  uint64 `json:"seed"`
	Class string `json:"class"`
	Pass  string `json:"pass"`
	Repro string `json:"repro,omitempty"`
}

var findingsMu sync.Mutex

func recordFinding(t *testing.T, f selfHostFinding) {
	t.Helper()
	path := os.Getenv("FERN_FINDINGS")
	if path == "" {
		return
	}
	line, err := json.Marshal(f)
	if err != nil {
		t.Fatalf("finding: %v", err)
	}
	findingsMu.Lock()
	defer findingsMu.Unlock()
	fh, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		_, err = fh.Write(append(line, '\n'))
		if cerr := fh.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		t.Errorf("FERN_FINDINGS: %v", err)
	}
}

// oracleRefused fails a test whose program the interpreter oracle cannot
// take. A seed of a differential leg also records the refusal as a finding.
func oracleRefused(t *testing.T, stage string, err error, src string) {
	t.Helper()
	if f, ok := oracleFinding(t.Name(), stage); ok {
		recordFinding(t, f)
	}
	t.Fatalf("%s: %v\nsrc:\n%s", stage, err, src)
}

func oracleFinding(name, stage string) (selfHostFinding, bool) {
	leg, rest, _ := strings.Cut(name, "/")
	v, ok := strings.CutPrefix(rest, "seed=")
	if !ok {
		return selfHostFinding{}, false
	}
	v, _, _ = strings.Cut(v, "/")
	seed, err := strconv.ParseUint(v, 10, 64)
	if err != nil {
		return selfHostFinding{}, false
	}
	return selfHostFinding{Test: leg, Seed: seed, Class: "the oracle refused: " + stage}, true
}

func failureClass(format string) string {
	line, _, _ := strings.Cut(format, "\n")
	if i := strings.IndexByte(line, '%'); i >= 0 {
		line = line[:i]
	}
	return strings.TrimRight(line, " =(—-:,")
}

func refusalClass(gap string) string {
	switch {
	case strings.Contains(gap, " emits unbalanced reference counting"):
		return "refused: unbalanced reference counting"
	case strings.Contains(gap, " lowered to malformed IR"):
		return "refused: malformed IR"
	}
	if _, rest, ok := strings.Cut(gap, "FERN_DEBUG_CHECK_PASSES: the pass `"); ok {
		pass, _, _ := strings.Cut(rest, "`")
		return "refused: the pass " + pass + " broke the graph"
	}
	for _, line := range strings.Split(gap, "\n") {
		rest, ok := strings.CutPrefix(line, "FERN_SEM_IR: ")
		if !ok || strings.HasPrefix(rest, "the typed lowering refused") {
			continue
		}
		if _, why, ok := strings.Cut(rest, ": "); ok {
			rest = why
		}
		return "refused: " + rest
	}
	return "refused"
}

func legName(t *testing.T) string {
	leg, _, _ := strings.Cut(t.Name(), "/")
	return leg
}

func TestFailureClass(t *testing.T) {
	for format, want := range map[string]string{
		"self-host exit = %d, interp = %d%s\nstdout: %q":                         "self-host exit",
		"the self-host-compiled binary HUNG — killed at %s\nstdout so far: %q":   "the self-host-compiled binary HUNG — killed at",
		"the sanitizer reported on the self-host-compiled binary:\n%s\nsrc:\n%s": "the sanitizer reported on the self-host-compiled binary",
		"the self-host compiler did not finish in %v:\nsrc:\n%s":                 "the self-host compiler did not finish in",
	} {
		if got := failureClass(format); got != want {
			t.Errorf("failureClass(%q) = %q, want %q", format, got, want)
		}
	}
	gap := "exit status 70\nFERN_SEM_IR: main: copy or phi type\nfern: internal error: FERN_SEM_IR: the typed lowering refused 1 declarations and instances; the FERN_SEM_IR lines above name each\n"
	if got := refusalClass(gap); got != "refused: copy or phi type" || !compilerRefused(gap) {
		t.Errorf("refusalClass = %q, compilerRefused = %v", got, compilerRefused(gap))
	}
	for gap, want := range map[string]string{
		"exit status 70\nfern: internal error: FERN_RC_CERTIFY: gen_f0 emits unbalanced reference counting (#11908):\n    v3 released twice": "refused: unbalanced reference counting",
		"exit status 70\nfern: internal error: FERN_IR_VERIFY: main lowered to malformed IR (#6639):\n    op 7 pops past the stack":          "refused: malformed IR",
		"exit status 70\nfern: internal error: FERN_DEBUG_CHECK_PASSES: the pass `cse` broke `gen_f0`: v4 is used before its definition":     "refused: the pass cse broke the graph",
	} {
		if got := refusalClass(gap); got != want || !compilerRefused(gap) {
			t.Errorf("refusalClass(%q) = %q, compilerRefused = %v; want %q and a refusal", gap, got, compilerRefused(gap), want)
		}
	}
	if compilerRefused("exit status 3\nFERN_STRICT_IR: main: an op the subset does not lower") {
		t.Error("a coverage gap read as a compiler refusal")
	}
}

func TestOracleFindingNamesTheSeed(t *testing.T) {
	f, ok := oracleFinding("TestDifferential_SelfHostX86_64/seed=164889", "check")
	if !ok || f.Test != "TestDifferential_SelfHostX86_64" || f.Seed != 164889 || f.Class != "the oracle refused: check" {
		t.Errorf("got %+v, %v", f, ok)
	}
	f, ok = oracleFinding("TestDifferential_SelfHostEMIX86_64/seed=7/strconcat", "load")
	if !ok || f.Seed != 7 || f.Test != "TestDifferential_SelfHostEMIX86_64" {
		t.Errorf("a seed with a case name: got %+v, %v", f, ok)
	}
	for _, name := range []string{"TestInterpOracleRunsGenericBodies/Eq-bounded_body", "TestX", "TestX/seed=x"} {
		if f, ok := oracleFinding(name, "check"); ok {
			t.Errorf("%s is no seed, got %+v", name, f)
		}
	}
}

func TestRecordFindingAppendsJSONLines(t *testing.T) {
	path := t.TempDir() + "/findings.jsonl"
	t.Setenv("FERN_FINDINGS", path)
	recordFinding(t, selfHostFinding{Test: "TestDifferential_SelfHostX86_64", Seed: 3, Class: "refused: copy or phi type", Pass: "inline", Repro: "function main(): i32 { return 0; }"})
	recordFinding(t, selfHostFinding{Test: "TestDifferential_SelfHostWasm", Seed: 9, Class: "self-host wasm exit", Pass: "none"})
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2:\n%s", len(lines), data)
	}
	var f selfHostFinding
	if err := json.Unmarshal([]byte(lines[0]), &f); err != nil || f.Seed != 3 || f.Pass != "inline" || f.Repro == "" {
		t.Fatalf("first line %q decodes to %+v, %v", lines[0], f, err)
	}
	if strings.Contains(lines[1], "repro") {
		t.Errorf("a finding with no repro writes one: %s", lines[1])
	}
}
