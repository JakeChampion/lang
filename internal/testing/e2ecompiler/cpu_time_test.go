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

// growthTimes compiles three programs: one with no items, one with n items and
// one with 4n. It gives the time of the first, and the time that each of the
// others takes above it.
//
// Each round compiles the three in turn, and the fastest time of each counts.
// Load on the machine only adds time. Thus, while the long program looks
// slower than linear, more rounds find a quiet moment for it. A square law
// gives 16 in each round and gets no gain.
func growthTimes(compile func(i int) time.Duration) (base, short, long time.Duration) {
	var best [3]time.Duration
	for round := 1; ; round++ {
		for i := range best {
			if took := compile(i); best[i] == 0 || took < best[i] {
				best[i] = took
			}
		}
		base, short, long = best[0], max(best[1]-best[0], time.Millisecond), best[2]-best[0]
		if round >= 3 && long <= 8*short || round == 9 {
			return base, short, long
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
		{"square law", func(int) time.Duration { return 1600 }, 9, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			round := 0
			_, short, long := growthTimes(func(i int) time.Duration {
				if i == 0 {
					round++
				}
				return time.Millisecond * []time.Duration{1, 101, 1 + tc.long(round)}[i]
			})
			if round != tc.rounds || (long <= 8*short) != tc.linear {
				t.Errorf("%d rounds give %v and %v, want %d rounds and linear %v", round, short, long, tc.rounds, tc.linear)
			}
		})
	}
}
