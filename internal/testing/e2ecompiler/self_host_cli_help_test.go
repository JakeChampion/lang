package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func runHelp(t *testing.T, bin string, env []string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = e2eharness.ChildEnv(env...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("fern %s did not exit normally\n%s", strings.Join(args, " "), stderr.String())
	}
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}

func TestSelfHostCLIHelp(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	for _, args := range [][]string{{"-h"}, {"-help"}, {"--help"}, {"-check", "-target", "x86-64-linux", "-h"}} {
		stdout, stderr, code := runHelp(t, cli, nil, args...)
		if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "usage: fern [FLAG...] FILE.fern [STDLIB [--] [ARG...]]\n") {
			t.Errorf("fern %s: exit %d, stderr %q, stdout:\n%s", strings.Join(args, " "), code, stderr, stdout)
		}
	}
	help, _, _ := runHelp(t, cli, nil, "-h")
	stdout, stderr, code := runHelp(t, cli, nil)
	if code != 2 || stdout != "" || stderr != help {
		t.Errorf("no arguments: exit %d, stdout %q; want exit 2 and the help on stderr, got:\n%s", code, stdout, stderr)
	}
}

var usageRowRe = regexp.MustCompile(`^  (-\S.*?)\s{2,}\S`)

func usageFlags(t *testing.T, help string) map[string]string {
	t.Helper()
	flags := map[string]string{}
	for _, line := range strings.Split(help, "\n") {
		m := usageRowRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		for _, spelling := range strings.Split(m[1], ", ") {
			name, value := spelling, ""
			if i := strings.IndexAny(spelling, " ["); i >= 0 {
				name, value = spelling[:i], strings.TrimSpace(spelling[i:])
			}
			if _, dup := flags[name]; dup {
				t.Errorf("the help lists %s twice", name)
			}
			flags[name] = value
		}
	}
	if len(flags) == 0 {
		t.Fatalf("no flag rows in the help:\n%s", help)
	}
	return flags
}

var parserFlagRe = regexp.MustCompile(`\bf\.name == "(-[^"]+)"|(?m)^\s*"(-[^"]+)" =>|[\[ ]"(-[^"]+)"[,\]]`)

func parserFlags(t *testing.T) []string {
	t.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("compiler", "fern.fern"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	// parse_cli_flags gives each flag to a function that takes it as f, command_of
	// names the flags that select a command, and tool_flag lists the tool flags.
	dispatch := regexp.MustCompile(`(?m)^function \w+\([^)]*\bf: CliArg\b`).FindAllString(string(src), -1)
	if len(dispatch) == 0 {
		t.Fatal("compiler/fern.fern has no function that takes a flag as f: CliArg")
	}
	for _, d := range append([]string{"function parse_cli_flags(", "function command_of(", "function tool_flag("}, dispatch...) {
		fn := d[:strings.Index(d, "(")+1]
		start := strings.Index(string(src), "\n"+fn)
		if start < 0 {
			t.Fatalf("compiler/fern.fern has no %s...", fn)
		}
		body := string(src[start:])
		body = body[:strings.Index(body, "\n}\n")]
		for _, m := range parserFlagRe.FindAllStringSubmatch(body, -1) {
			seen[m[1]+m[2]+m[3]] = true
		}
	}
	var out []string
	for f := range seen {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

func TestSelfHostCLIUsageListsEveryFlag(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	help, _, _ := runHelp(t, cli, nil, "-h")
	listed := usageFlags(t, help)
	dispatched := map[string]bool{}
	for _, f := range parserFlags(t) {
		dispatched[f] = true
		if _, ok := listed[f]; !ok {
			t.Errorf("the dispatch has a case for %s but the help does not list it", f)
		}
	}
	for _, line := range strings.Split(help, "\n") {
		m := usageRowRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := strings.Split(m[1], ", ")[0]
		if i := strings.IndexAny(name, " ["); i >= 0 {
			name = name[:i]
		}
		if !dispatched[name] {
			t.Errorf("the help lists %s but the dispatch has no case for it", name)
		}
	}
	const sentinel = "-no-such-flag-sentinel"
	for name, value := range listed {
		if name == "-h" || name == "-help" {
			continue
		}
		args := []string{name}
		switch {
		case name == "-color":
			args = append(args, "auto")
		case name == "-diag-format":
			args = append(args, "json")
		case value != "" && !strings.HasPrefix(value, "["):
			args = append(args, "x")
		}
		args = append(args, sentinel)
		_, stderr, code := runHelp(t, cli, nil, args...)
		if code != 2 || stderr != "fern: unknown flag: "+sentinel+"\n" {
			t.Errorf("fern %s: exit %d, stderr:\n%s\nwant the sentinel refused, showing %s parsed", strings.Join(args, " "), code, stderr, name)
		}
	}
}

func TestSelfHostShippedFernHelpHasNoStdlibPositional(t *testing.T) {
	shipped := e2eharness.ShippedFern(t)
	dev := e2eharness.SelfHostCLI(t)
	cache := filepath.Join(t.TempDir(), "cache")
	prog := writeShippedSrc(t, t.TempDir(), "args.fern", shippedArgsSrc)

	help, stderr, code := runHelp(t, shipped, []string{"FERN_CACHE_DIR=" + cache}, "--help")
	if code != 0 || stderr != "" || !strings.HasPrefix(help, "usage: fern [FLAG...] FILE.fern [--] [ARG...]\n") || strings.Contains(help, "STDLIB") {
		t.Errorf("shipped --help: exit %d, stderr %q, stdout:\n%s", code, stderr, help)
	}
	devHelp, _, _ := runHelp(t, dev, nil, "--help")
	if !strings.Contains(devHelp, "STDLIB") {
		t.Errorf("the help of a build without an embedded stdlib does not name the stdlib root:\n%s", devHelp)
	}
	if a, b := usageFlags(t, help), usageFlags(t, devHelp); len(a) != len(b) {
		t.Errorf("the shipped help lists %d flags, the other build %d", len(a), len(b))
	}

	for _, c := range []struct {
		bin, want string
		env       []string
	}{
		{shipped, "    fern FILE.fern -- -x\n", []string{"FERN_CACHE_DIR=" + cache}},
		{dev, "    fern FILE.fern STDLIB -- -x\n", nil},
	} {
		_, stderr, code := runHelp(t, c.bin, c.env, "-interp", prog, "-x")
		if code != 2 || !strings.HasSuffix(stderr, c.want) {
			t.Errorf("%s -interp FILE -x: exit %d, stderr:\n%s\nwant a hint ending %q", c.bin, code, stderr, c.want)
		}
	}
}
