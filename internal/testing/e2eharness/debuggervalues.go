package e2eharness

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

//go:embed testdata/debugger_values.fern
var debuggerValues string

// A builder makes an image of the source src with -g.
type builder func(t *testing.T, src, out string)

// ValuesInGDB compares the values that gdb shows with those that the program
// testdata/debugger_values.fern gives.
func ValuesInGDB(t *testing.T, gdb string, build builder) {
	valuesInDebugger(t, gdb, build, func(script string, stops []debuggerStop) []string {
		args := []string{"-nx", "-batch", "-iex", "set width 0", "-x", script}
		for _, stop := range stops {
			args = append(args, "-ex", fmt.Sprintf("break values.fern:%d", stop.line))
		}
		next := "run"
		for i, stop := range stops {
			args = append(args, "-ex", next)
			next = "continue"
			for _, v := range stop.values {
				args = append(args, "-ex", fmt.Sprintf("echo %s", mark(i, v[0])), "-ex", "output "+v[0], "-ex", `echo \n`)
			}
		}
		return args
	})
}

// ValuesInLLDB is ValuesInGDB for LLDB.
func ValuesInLLDB(t *testing.T, lldb string, build builder) {
	valuesInDebugger(t, lldb, build, func(script string, stops []debuggerStop) []string {
		args := []string{"--no-lldbinit", "--batch", "-o", "command script import " + script}
		for _, stop := range stops {
			args = append(args, "-o", fmt.Sprintf("breakpoint set --file values.fern --line %d", stop.line))
		}
		next := "run"
		for i, stop := range stops {
			args = append(args, "-o", next)
			next = "continue"
			for _, v := range stop.values {
				args = append(args, "-o", fmt.Sprintf(`script v = lldb.frame.FindVariable("%s"); print("%s" + str(v.GetSummary() or v.GetValue()))`, v[0], mark(i, v[0])))
			}
		}
		return args
	})
}

// mark is the text before a value, because one name has more than one value in
// the program.
func mark(stop int, name string) string {
	return fmt.Sprintf("stop-%d-%s:", stop, name)
}

// valuesInDebugger stops the program at each line that has stop in a comment.
// show gives the arguments of the debugger that load the script and print each
// variable after its mark.
func valuesInDebugger(t *testing.T, debugger string, build builder, show func(script string, stops []debuggerStop) []string) {
	t.Helper()
	dir := t.TempDir()
	src, bin := filepath.Join(dir, "values.fern"), filepath.Join(dir, "values")
	if err := os.WriteFile(src, []byte(debuggerValues), 0o644); err != nil {
		t.Fatal(err)
	}
	build(t, src, bin)
	stops := debuggerStops(debuggerValues)
	if len(stops) != 10 {
		t.Fatalf("the program has %d stops, want 10", len(stops))
	}
	_, here, _, _ := runtime.Caller(0)
	script := filepath.Join(filepath.Dir(here), "../../../scripts/fern_debugger.py")
	o, err := exec.Command(debugger, append(show(script, stops), bin)...).CombinedOutput()
	got := string(o)
	if err != nil {
		t.Fatalf("%s: %v\n%s", debugger, err, got)
	}
	for i, stop := range stops {
		for _, v := range stop.values {
			_, after, found := strings.Cut(got, "\n"+mark(i, v[0]))
			value, _, _ := strings.Cut(after, "\n")
			if !found || value != v[1] {
				t.Errorf("line %d: %s is %q, want %q", stop.line, v[0], value, v[1])
			}
		}
	}
	if t.Failed() {
		t.Logf("%s", got)
	}
}

// A debuggerStop is a line of the program where a debugger stops, and the name and the
// text of each variable there.
type debuggerStop struct {
	line   int
	values [][2]string
}

func debuggerStops(src string) []debuggerStop {
	var out []debuggerStop
	open := false
	for i, line := range strings.Split(src, "\n") {
		name, value, found := strings.Cut(strings.TrimSpace(line), " = ")
		switch {
		case strings.HasSuffix(line, "// stop"):
			out = append(out, debuggerStop{line: i + 1})
			open = true
		case open && found && strings.HasPrefix(name, "// "):
			last := &out[len(out)-1]
			last.values = append(last.values, [2]string{strings.TrimPrefix(name, "// "), value})
		default:
			open = false
		}
	}
	return out
}
