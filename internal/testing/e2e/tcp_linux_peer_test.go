package e2e

import (
	"os"
	"os/exec"
	"testing"

	"github.com/jakechampion/lang/internal/envflag"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// scripts/net-tcp connects the TCP stack of std/tcp/conn to the one of Linux
// over a TUN device, also with packets that the link loses. The device needs
// the rights of root, which a CI runner gives through sudo.
func TestTCPAgainstLinux(t *testing.T) {
	argv := []string{e2eharness.RepoPath("scripts", "net-tcp"), e2eharness.SelfHostCLI(t)}
	missing := ""
	if _, err := os.Stat("/dev/net/tun"); err != nil {
		missing = "the kernel has no TUN device"
	} else if os.Geteuid() != 0 {
		if exec.Command("sudo", "-n", "true").Run() != nil {
			missing = "a TUN device needs the rights of root"
		}
		argv = append([]string{"sudo", "-n"}, argv...)
	}
	if missing != "" {
		if envflag.On("FERN_REQUIRE_TUN") {
			t.Fatalf("FERN_REQUIRE_TUN=1 and %s", missing)
		}
		t.Skip(missing + ": FERN_REQUIRE_TUN=1 to fail here")
	}
	o, err := exec.Command(argv[0], argv[1:]...).CombinedOutput()
	if err != nil {
		t.Fatalf("net-tcp: %v\n%s", err, o)
	}
}
