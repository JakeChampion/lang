package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The child-exit signal has the number 20 on Darwin and 17 on Linux. Darwin
// reaps each child itself when the signal is ignored. The supervisor of
// std/serve depends on both the event and the exit status.
func TestArm64DarwinWatchChildSignal(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "child.fern")
	prog := `import "std/async";
import "std/signal";
import "std/time";
import "std/process";
import "std/result";

function main(): i32 {
  let drv: async.RealDriver = async.real_driver();
  if (drv.watch_signal(signal.sigchld()).is_err()) { return 10; }
  let Ok(forked) = process.fork() else { return 11; };
  let process.InParent(pid) = forked else { exit(7); };
  let seen: bool = false;
  let tries: i32 = 0;
  while (!seen && tries < 50) {
    let events: i32[] = drv.wait(8, Some(time.duration_millis(100)));
    let at: i32 = 0;
    while (at + 1 < events.len()) {
      if (events[at] == -signal.sigchld().number()) { seen = true; }
      at = at + 2;
    }
    tries = tries + 1;
  }
  if (!seen) { return 12; }
  if (match (process.try_wait(pid)) { Ok(Some(end)) => end != process.Exited(7), _ => true }) { return 13; }
  drv.unwatch_signal(signal.sigchld());
  drv.close();
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	host := e2eharness.HostSelfHostTarget()
	targets := []string{"arm64-darwin"}
	if host != "" && host != "arm64-darwin" {
		targets = append(targets, host)
	}
	for _, target := range targets {
		out := filepath.Join(dir, target)
		if o, err := exec.Command(bin, "-target", target, "-o", out, src).CombinedOutput(); err != nil {
			t.Fatalf("%s build failed: %v\n%s", target, err, o)
		}
		if target != host {
			continue
		}
		cmd := exec.Command(out)
		_ = cmd.Run()
		if ps := cmd.ProcessState; ps == nil || ps.ExitCode() != 0 {
			t.Fatalf("%s: the program exited %v, want 0", target, ps)
		}
	}
}
