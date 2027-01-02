package tv

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Solver is one Z3 process that answers many small queries. It keeps each
// answer, because one rewrite comes back in many functions.
type Solver struct {
	cmd   *exec.Cmd
	in    io.WriteCloser
	out   *bufio.Reader
	known map[string]bool
	// start comes before each query. Z3 proves a query in a new context with a
	// faster method than one in a context that push and pop keep.
	start string
}

// solverWork is the limit of Z3 on the work for one query, in its own unit.
const solverWork = 1000000

// StartSolver starts Z3 with a limit of `limitMs` for each query. Stop ends it.
func StartSolver(z3 string, limitMs int) (*Solver, error) {
	cmd := exec.Command(z3, "-smt2", "-in")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	start := fmt.Sprintf("(reset)\n(set-option :timeout %d)\n(set-option :rlimit %d)\n(set-logic QF_UFBV)\n", limitMs, solverWork)
	return &Solver{cmd: cmd, in: in, out: bufio.NewReader(out), known: map[string]bool{}, start: start}, nil
}

func (s *Solver) Stop() error {
	if err := s.in.Close(); err != nil {
		return err
	}
	return s.cmd.Wait()
}

// Holds is whether the query has no model. A query that reaches the time limit
// does not hold.
func (s *Solver) Holds(query string) (bool, error) {
	if was, ok := s.known[query]; ok {
		return was, nil
	}
	if _, err := io.WriteString(s.in, s.start+query+"(check-sat)\n"); err != nil {
		return false, err
	}
	line, err := s.out.ReadString('\n')
	if err != nil {
		return false, fmt.Errorf("z3 stopped: %w", err)
	}
	answer := strings.TrimSpace(line)
	if answer != "sat" && answer != "unsat" && answer != "unknown" && answer != "timeout" {
		return false, fmt.Errorf("z3 answered %q to\n%s", answer, query)
	}
	s.known[query] = answer == "unsat"
	return s.known[query], nil
}
