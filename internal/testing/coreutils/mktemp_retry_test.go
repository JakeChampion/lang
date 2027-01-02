package coreutils

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

type mktempRetryFault struct {
	lib, fern string
}

func newMktempRetryFault(t *testing.T) *mktempRetryFault {
	t.Helper()
	lib := filepath.Join(t.TempDir(), "collision.dylib")
	cmd := exec.Command("cc", "-O2", "-dynamiclib", "testdata/mktemp_retry_darwin.c", "-o", lib)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build collision interposer: %v\n%s", err, out)
	}
	return &mktempRetryFault{lib: lib, fern: mktempRetryBin(t)}
}

// mktempRetryBin builds mktemp with a candidate that always collides, and that
// fails at attempt FERN_PROBE_STOP.
func mktempRetryBin(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	source, err := os.ReadFile(filepath.Join(repoRoot(t), "coreutils", "mktemp.fern"))
	if err != nil {
		t.Fatal(err)
	}
	s := "import \"std/number_parse\";\n" + string(source)
	const candidate = "function make(s: Settings, head: string, run: i32, tail: string): Attempt {"
	const attempt = "try_once(s, head + random_run(run) + tail)"
	if strings.Count(s, candidate) != 1 || strings.Count(s, attempt) != 1 {
		t.Fatal("mktemp candidate boundary changed")
	}
	s = strings.Replace(s, candidate, candidate+`
  let stop: i32 = 0;
  match (process.variable("FERN_PROBE_STOP")) {
    Some(v) => { match (v.parse[i32]()) { Ok(n) => { stop = n; }, Err(_) => { exit(91); } } },
    None => {}
  }
  `, 1)
	s = strings.Replace(s, attempt, "retry_fixture_candidate(tries, stop)", 1) + `
function retry_fixture_candidate(at: i32, stop: i32): (Attempt, bool) {
  assert(at <= attempt_limit());
  if (at == stop || at == attempt_limit()) {
    print("attempts:" + at.to_string());
  }
  if (stop > 0 && at == stop) {
    return (Attempt { name: "fixed", ok: false, text: "Input/output error" }, false);
  }
  return (Attempt { name: "fixed", ok: false, text: "File exists" }, true);
}
`
	if err := os.CopyFS(filepath.Join(dir, "lib"), os.DirFS(filepath.Join(repoRoot(t), "coreutils", "lib"))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "mktemp.fern")
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return e2eharness.CompileSelfHostFile(t, fernTarget(t), path, []string{"FERN_STRICT_IR=1"})
}

func (f *mktempRetryFault) run(t *testing.T, inv invocation, stop int) (outcome, outcome) {
	t.Helper()
	report := filepath.Join(t.TempDir(), "calls")
	if err := os.WriteFile(report, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	gnu := inv
	gnu.env = append(append([]string{}, inv.env...), "DYLD_INSERT_LIBRARIES="+f.lib, "FERN_PROBE_REPORT="+report, "FERN_PROBE_STOP="+strconv.Itoa(stop))
	want := gnu.run(t, referenceBin(t, "mktemp"), "mktemp")
	if want.exit != 1 || want.overran || want.flooded {
		t.Fatalf("GNU fault run: %s, want exit 1", want.how())
	}
	count := 308915776
	if stop > 0 {
		count = stop
	}
	calls, err := os.ReadFile(report)
	if err != nil || strings.TrimSpace(string(calls)) != strconv.Itoa(count) {
		t.Fatalf("GNU attempts: got %q (%v), want %d", calls, err, count)
	}
	got := runMktempRetry(t, f.fern, inv, stop, count)
	if len(want.stdout) != 0 || want.how() != got.how() || string(want.stderr) != string(got.stderr) {
		t.Fatalf("retry parity: GNU %s stdout=%q stderr=%q; Fern %s stderr=%q", want.how(), want.stdout, want.stderr, got.how(), got.stderr)
	}
	return want, got
}

// runMktempRetry runs the binary of mktempRetryBin and requires attempts tries.
func runMktempRetry(t *testing.T, bin string, inv invocation, stop, attempts int) outcome {
	t.Helper()
	inv.env = append(append([]string{}, inv.env...), "FERN_PROBE_STOP="+strconv.Itoa(stop))
	got := inv.run(t, bin, "mktemp")
	if marker := fmt.Sprintf("attempts:%d\n", attempts); string(got.stdout) != marker {
		t.Fatalf("Fern attempt report: got %q, want %q", got.stdout, marker)
	}
	got.stdout = nil
	return got
}

// Darwin compares the run with GNU mktemp under a loader probe. Each
// other host checks the Fern run alone.
func TestMktempRetryFaultStop(t *testing.T) {
	// Each stop is below the attempt limit of its host.
	stop := 100000
	var fault *mktempRetryFault
	var bin string
	if runtime.GOOS == "darwin" {
		stop = 1000000
		fault = newMktempRetryFault(t)
	} else {
		bin = mktempRetryBin(t)
	}
	for _, args := range [][]string{{"XXX"}, {"-d", "XXX"}, {"-u", "XXX"}, {"-u", "-d", "XXX"}, {"-q", "XXX"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			inv := invocation{args: args, dir: t.TempDir()}
			if fault != nil {
				fault.run(t, inv, stop)
				return
			}
			got := runMktempRetry(t, bin, inv, stop, stop)
			quiet := args[0] == "-q"
			if got.exit != 1 || quiet != (len(got.stderr) == 0) || !quiet && !strings.HasSuffix(string(got.stderr), ": Input/output error\n") {
				t.Errorf("%s, stderr %q; want exit 1 and the error of the attempt", got.how(), got.stderr)
			}
		})
	}
}
