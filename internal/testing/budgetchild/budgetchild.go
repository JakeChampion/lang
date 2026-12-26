// Package budgetchild makes a test binary its own small child process, which
// runs one command and reports its status and its memory.
//
// Linux can include the parent's RSS before exec in the child's high-water
// mark, so the target is a child of this fresh process and not of the test.
package budgetchild

import (
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

const flag = "--fern-budget-child"

// Status is the outcome of the command.
type Status struct {
	Exited bool
	Code   int
	State  string
	MaxRSS int64
}

// Args gives the arguments with which the test binary runs cmd. The child
// writes a Status as JSON to file descriptor 3.
func Args(cmd *exec.Cmd) []string {
	return append([]string{flag, cmd.Path}, cmd.Args[1:]...)
}

// The child exits here, before the variables of the package that imports this
// one get their values. Those of e2ecompiler take longer than most targets.
func init() {
	if len(os.Args) > 1 && os.Args[1] == flag {
		os.Exit(run(os.Args[2:]))
	}
}

func run(args []string) int {
	if len(args) == 0 {
		return 2
	}
	syscall.CloseOnExec(3)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	r := Status{Code: -1}
	if ps := cmd.ProcessState; ps != nil {
		r.Exited, r.Code, r.State = ps.Exited(), ps.ExitCode(), ps.String()
		ru, ok := ps.SysUsage().(*syscall.Rusage)
		if !ok {
			return 2
		}
		r.MaxRSS = ru.Maxrss
		if runtime.GOOS != "darwin" {
			r.MaxRSS <<= 10
		}
	} else if err != nil {
		r.State = err.Error()
	}
	if err := json.NewEncoder(os.NewFile(3, "budget-status")).Encode(r); err != nil {
		return 2
	}
	return 0
}
