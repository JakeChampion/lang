package coreutils

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func init() {
	registerCorpus("printenv", printenvCases)
}

func printenvCases(t *testing.T) []invocation {
	dup := []string{"FERN_DUP=first", "FERN_DUP=second"}
	one := []string{"FERN_A=1", "FERN_B=", "FERN_EQ=a=b"}
	return []invocation{
		{name: "full stdout on record separator", args: []string{"B", "A"}, env: []string{"B=z", "A=" + strings.Repeat("x", 4094)}, stdout: stdoutFull},
		{name: "whole environment", env: one},
		{name: "whole environment with a duplicate name", env: dup},
		{name: "whole environment NUL terminated", args: []string{"-0"}, env: one},
		{name: "whole environment long null", args: []string{"--null"}, env: one},
		{name: "whole environment long prefix", args: []string{"--nu"}, env: one},
		{name: "whole environment after dashdash", args: []string{"--"}, env: one},

		{name: "one name", args: []string{"FERN_A"}, env: one},
		{name: "an empty value", args: []string{"FERN_B"}, env: one},
		{name: "a value containing an equals sign", args: []string{"FERN_EQ"}, env: one},
		{name: "a name containing an equals sign", args: []string{"FERN_EQ=a"}, env: one},
		{name: "two names", args: []string{"FERN_A", "FERN_B"}, env: one},
		{name: "the same name twice", args: []string{"FERN_A", "FERN_A"}, env: one},
		{name: "a duplicate name", args: []string{"FERN_DUP"}, env: dup},
		{name: "a name that is not set", args: []string{"FERN_NOPE"}, env: one},
		{name: "set then unset", args: []string{"FERN_A", "FERN_NOPE"}, env: one},
		{name: "unset then set", args: []string{"FERN_NOPE", "FERN_A"}, env: one},
		{name: "unset between two set", args: []string{"FERN_A", "FERN_NOPE", "FERN_B"}, env: one},
		{name: "empty name", args: []string{""}, env: one},
		{name: "lone dash is a name", args: []string{"-"}, env: one},
		{name: "name that is not valid UTF-8", args: []string{"\xff\xfe"}, env: one},
		{name: "name after dashdash", args: []string{"--", "FERN_A"}, env: one},
		{name: "option-looking name after dashdash", args: []string{"--", "--null"}, env: one},
		{name: "names NUL terminated", args: []string{"-0", "FERN_A", "FERN_B"}, env: one},
		{name: "unset name NUL terminated", args: []string{"-0", "FERN_NOPE"}, env: one},

		{name: "option after an operand is an operand", args: []string{"FERN_A", "-0"}, env: one},
		{name: "long option after an operand is an operand", args: []string{"FERN_A", "--null"}, env: one},
		{name: "option twice", args: []string{"-0", "-0", "FERN_A"}, env: one},
		{name: "clustered with itself", args: []string{"-00", "FERN_A"}, env: one},

		{name: "invalid short option", args: []string{"-x"}, env: one},
		{name: "invalid short option cluster", args: []string{"-0x"}, env: one},
		{name: "digit option that is not zero", args: []string{"-1"}, env: one},
		{name: "unrecognized long option", args: []string{"--foo"}, env: one},
		{name: "long option with a value it does not take", args: []string{"--null=x"}, env: one},
		{name: "empty long option is ambiguous", args: []string{"--=x"}, env: one},
		{name: "help with a value", args: []string{"--help=x"}, env: one},
		{name: "version with a value", args: []string{"--version=1"}, env: one},
		{name: "bad option before help", args: []string{"--foo", "--help"}, env: one},
		{name: "POSIXLY_CORRECT changes nothing for an in-order scan",
			args: []string{"FERN_A", "-0"}, env: append(one, "POSIXLY_CORRECT=1")},

		{name: "stdout closed", stdout: stdoutClosed, env: one},
		{name: "stdout full", stdout: stdoutFull, env: one},
		{name: "stdout closed with a name", args: []string{"FERN_A"}, stdout: stdoutClosed, env: one},
		{name: "stdout full with a name", args: []string{"FERN_A"}, stdout: stdoutFull, env: one},
		{name: "stdout closed on a fault", args: []string{"-x"}, stdout: stdoutClosed, env: one},
		{name: "stdout closed on help", args: []string{"--help"}, stdout: stdoutClosed, env: one},
		{name: "stdout closed on version", args: []string{"--version"}, stdout: stdoutClosed, env: one},
		{name: "stdout full on help", args: []string{"--help"}, stdout: stdoutFull, env: one},
	}
}

func TestPrintenvParity(t *testing.T) {
	requireParity(t, "printenv", printenvCases(t))
}

func TestPrintenvHelpVersion(t *testing.T) {
	requireHelp(t, "printenv", []string{"--help"}, 0)
	requireHelp(t, "printenv", []string{"--hel"}, 0)
	requireHelp(t, "printenv", []string{"--help", "x"}, 0)
	requireVersion(t, "printenv", []string{"--version"}, 0)
	requireVersion(t, "printenv", []string{"--vers"}, 0)
	requireVersion(t, "printenv", []string{"--version", "x"}, 0)
}

// os/exec deduplicates environment names before launching a command.
func TestPrintenvRawEnvironment(t *testing.T) {
	if len(crossPrefix()) != 0 {
		t.Skip("requires a native process environment")
	}
	bin := fernBin(t, "printenv")
	path := filepath.Join(t.TempDir(), "stdout")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	args := []string{"printenv", "-0", "A", "", "A"}
	env := []string{"A=first", "=ignored", "AB=other", "A=second=value", "A="}
	for i := 0; i < 40; i++ {
		env = append(env, "unused"+strconv.Itoa(i)+"=value")
		args = append(args, "missing"+strconv.Itoa(i))
	}
	proc, err := os.StartProcess(bin, args, &os.ProcAttr{
		Env:   env,
		Files: []*os.File{os.Stdin, out, os.Stderr},
	})
	if err != nil {
		t.Fatal(err)
	}
	status, err := proc.Wait()
	if err != nil || status.ExitCode() != 1 {
		t.Fatalf("wait returned %v, %v", status, err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const values = "first\x00second=value\x00\x00"
	if string(got) != values+values {
		t.Fatalf("stdout = %q, want %q", got, values+values)
	}
}
