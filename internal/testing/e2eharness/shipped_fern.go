package e2eharness

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

type shippedFern struct {
	once sync.Once
	path string
	err  string
}

var shipped, shippedCensus shippedFern

func ShippedFern(t testing.TB) string {
	t.Helper()
	return shipped.build(t)
}

// ShippedFernCensus is ShippedFern built with FERN_LEAKCHECK. Each run prints
// a leakcheck summary on stderr.
func ShippedFernCensus(t testing.TB) string {
	t.Helper()
	return shippedCensus.build(t, "FERN_LEAKCHECK=1")
}

func (s *shippedFern) build(t testing.TB, env ...string) string {
	t.Helper()
	host := HostSelfHostTarget()
	if host == "" {
		t.Skip("no self-host target runs natively on this host")
	}
	s.once.Do(func() {
		dir, err := os.MkdirTemp("", "fern-shipped-")
		if err != nil {
			s.err = err.Error()
			return
		}
		stage := filepath.Join(dir, "embed")
		if out, err := exec.Command(RepoPath("scripts", "fern-embed-stage"), stage).CombinedOutput(); err != nil {
			s.err = "fern-embed-stage: " + err.Error() + "\n" + string(out)
			return
		}
		s.path = CachedCLIBuild(t, CLIBuild{Target: host, Dir: RepoPath("compiler"), Entry: "fern_main.fern", Embed: stage, Env: env})
	})
	if s.err != "" {
		t.Fatal(s.err)
	}
	return s.path
}
