package e2ecompiler

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// cpuTime runs the command and gives the CPU time of its process and of the
// children that it waited for. The wall time also counts the time that the
// other workers on the machine take, so a growth test reads this time.
func cpuTime(t *testing.T, name string, args ...string) time.Duration {
	t.Helper()
	cmd := exec.Command(name, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", filepath.Base(name), args, err, out)
	}
	return cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
}

// compilerTime is the cpuTime of the compiler cli in one process. A large
// program starts more processes and a small one does not, so their cost would
// look like growth. It certifies each function again: the saved verdicts of an
// earlier round would hide the time of the certifier.
func compilerTime(t *testing.T, cli string, args ...string) time.Duration {
	t.Helper()
	t.Setenv("FERN_RC_CERTIFY_MEMO", "0")
	return cpuTime(t, cli, append([]string{"-jobs", "1"}, args...)...)
}

// growthTimes compiles three programs: one with no items, one with n items and
// one with 4n. It gives the time of the first, and the time that each of the
// others takes above it. `over` is true when the last takes more than `limit`
// times the time of the second.
//
// Each round compiles the three in turn, and the fastest time of each counts.
// Load on the machine only adds time. Thus, while the long program is
// over the limit, more rounds find a quiet moment for it. A square law
// gives 16 in each round and gets no gain.
func growthTimes(limit int, compile func(i int) time.Duration) (base, short, long time.Duration, over bool) {
	var best [3]time.Duration
	for round := 1; ; round++ {
		for i := range best {
			if took := compile(i); best[i] == 0 || took < best[i] {
				best[i] = took
			}
		}
		base, short, long = best[0], max(best[1]-best[0], time.Millisecond), best[2]-best[0]
		over = long > time.Duration(limit)*short
		if round >= 3 && !over || round == 9 {
			return base, short, long, over
		}
	}
}

func TestGrowthTimes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		long   func(round int) time.Duration
		rounds int
		linear bool
	}{
		{"linear", func(int) time.Duration { return 400 }, 3, true},
		{"linear, with load in the first rounds", func(round int) time.Duration {
			if round < 5 {
				return 900
			}
			return 400
		}, 5, true},
		{"over the limit by a little in the first rounds", func(round int) time.Duration {
			if round < 6 {
				return 750
			}
			return 400
		}, 6, true},
		{"square law", func(int) time.Duration { return 1600 }, 9, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			round := 0
			_, short, long, over := growthTimes(7, func(i int) time.Duration {
				if i == 0 {
					round++
				}
				return time.Millisecond * []time.Duration{1, 101, 1 + tc.long(round)}[i]
			})
			if round != tc.rounds || over == tc.linear {
				t.Errorf("%d rounds give %v and %v, want %d rounds and linear %v", round, short, long, tc.rounds, tc.linear)
			}
		})
	}
}
