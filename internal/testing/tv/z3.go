package tv

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/envflag"
)

func Z3(t testing.TB) string {
	t.Helper()
	p, err := exec.LookPath("z3")
	if err == nil {
		return p
	}
	if envflag.On("FERN_REQUIRE_Z3") {
		t.Fatal("z3 not on PATH and FERN_REQUIRE_Z3=1: this lane installs it, so a skip here covers nothing")
	}
	t.Skip("z3 not on PATH; skipping translation validation")
	return ""
}

const timeoutMs = 30000

func Prove(z3 string, queries []string) ([]string, error) {
	if len(queries) == 0 {
		return nil, nil
	}
	var in strings.Builder
	in.WriteString("(set-logic QF_BV)\n")
	for _, q := range queries {
		in.WriteString("(push)\n" + q + "(pop)\n")
	}
	out, err := run(z3, in.String())
	if err != nil {
		return nil, err
	}
	answers := strings.Fields(out)
	if len(answers) != len(queries) {
		return nil, fmt.Errorf("z3 answered %d of %d queries:\n%s", len(answers), len(queries), out)
	}
	for _, a := range answers {
		if a != "sat" && a != "unsat" && a != "unknown" {
			return nil, fmt.Errorf("z3 answered %q:\n%s", a, out)
		}
	}
	return answers, nil
}

func Counterexample(z3, query string) (string, error) {
	return run(z3, "(set-logic QF_BV)\n"+query+"(get-model)\n")
}

// Verdict is what Z3 says of a claim.
type Verdict int

const (
	Proved Verdict = iota
	// Z3 found a path of the model to an access out of range.
	Refuted
	// Z3 reached the time limit.
	Undecided
)

func (v Verdict) String() string { return [...]string{"proved", "refuted", "undecided"}[v] }

// ProveClaim proves the claim `c` of `f`. It starts with the clauses that say
// the least and adds more when they do not prove it. Each try stops after
// `limitMs`.
func ProveClaim(z3 string, f BoundsFunc, c Claim, limitMs int) (Verdict, error) {
	last := Undecided
	for _, rounds := range []int{1, 2, 3, 6} {
		q := EncodeClaim(f, c, rounds)
		out, err := runFor(z3, q, limitMs, "fp.spacer.global=true")
		if err != nil {
			// Z3 4.15 can stop with a failed assertion in its global mode.
			out, err = runFor(z3, q, limitMs)
		}
		if err != nil {
			return Undecided, err
		}
		switch a := strings.TrimSpace(out); a {
		case "sat":
			return Proved, nil
		case "unsat":
			last = Refuted
		case "unknown", "timeout":
			last = Undecided
		default:
			return Undecided, fmt.Errorf("z3 answered %q", a)
		}
	}
	return last, nil
}

func run(z3, input string) (string, error) { return runFor(z3, input, timeoutMs) }

func runFor(z3, input string, limitMs int, options ...string) (string, error) {
	cmd := exec.Command(z3, append([]string{"-smt2", "-in", fmt.Sprintf("-t:%d", limitMs)}, options...)...)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("z3: %v\n%s", err, out)
	}
	return string(out), nil
}
