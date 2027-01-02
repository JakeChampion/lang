package e2eharness

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/tv"
)

// SSAChanges compiles each source file for the two native targets and gives
// the changes that the passes of the machine SSA make.
func SSAChanges(t *testing.T, cli string, files []string) []tv.SSAChange {
	t.Helper()
	return passChanges(t, cli, files, "ssa", tv.ParseSSA)
}

// SemChanges gives the changes that the semantic passes make.
func SemChanges(t *testing.T, cli string, files []string) []tv.SSAChange {
	t.Helper()
	return passChanges(t, cli, files, "sem", tv.ParseSem)
}

func passChanges(t *testing.T, cli string, files []string, part string, parse func(string) ([]tv.SSAChange, error)) []tv.SSAChange {
	t.Helper()
	start := time.Now()
	type job struct{ file, target string }
	var jobs []job
	for _, f := range files {
		jobs = append(jobs, job{f, "x86-64-linux"}, job{f, "arm64-linux"})
	}
	dir := t.TempDir()
	var corpus tv.SSACorpus
	work := make(chan int)
	var wg sync.WaitGroup
	for range runtime.NumCPU() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				text, err := passDump(t, cli, jobs[i].file, jobs[i].target, part, filepath.Join(dir, fmt.Sprint(i)))
				var changes []tv.SSAChange
				if err == nil {
					changes, err = parse(text)
				}
				if err != nil {
					t.Errorf("%s for %s: %v", jobs[i].file, jobs[i].target, err)
				}
				corpus.Add(changes)
			}
		}()
	}
	for i := range jobs {
		work <- i
	}
	close(work)
	wg.Wait()
	t.Logf("%d files compiled in %v", len(files), time.Since(start).Round(time.Second))
	return corpus.Changes()
}

func passDump(t *testing.T, cli, file, target, part, out string) (string, error) {
	dump := out + ".dump"
	stderr, err := os.Create(dump)
	if err != nil {
		return "", err
	}
	defer os.Remove(dump)
	defer stderr.Close()
	// One process writes the dump, so that no two writes mix.
	cmd := exec.Command(cli, "-O", "-jobs", "1", "-target", target, "-emit", "asm", "-o", out, file, SelfHostStdlibRoot(t))
	cmd.Env = SelfHostChildEnv("FERN_DEBUG_TV_DUMP=" + part)
	cmd.Stderr = stderr
	runErr := cmd.Run()
	os.Remove(out)
	text, err := os.ReadFile(dump)
	if err != nil {
		return "", err
	}
	if runErr != nil {
		return "", fmt.Errorf("compile: %w\n%.2000s", runErr, text)
	}
	return string(text), nil
}

// ProveSSAChanges fails the test for each change that the prover covers and
// does not prove. It gives the count of proved changes of each pass.
func ProveSSAChanges(t *testing.T, changes []tv.SSAChange) map[string]int {
	t.Helper()
	start := time.Now()
	outcomes, err := tv.ProveSSAAll(tv.Z3(t), changes)
	if err != nil {
		t.Fatal(err)
	}
	proved := map[string]int{}
	outside := map[string]int{}
	for i, o := range outcomes {
		switch c := changes[i]; {
		case o.Proved:
			proved[c.Pass]++
		case o.Outside != "":
			outside[c.Pass+": "+o.Outside]++
		default:
			graphs := ""
			if c.Size() <= 200 {
				graphs = fmt.Sprintf("\nbefore: %v\nafter: %v", c.Before, c.After)
			}
			t.Errorf("pass %s, function %s: not proved: %s%s", c.Pass, c.Before.Name, o.Detail, graphs)
		}
	}
	t.Logf("%d changes in %v, proved %v, outside the model %v", len(changes), time.Since(start).Round(time.Second), proved, outside)
	return proved
}
