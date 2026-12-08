package e2ecompiler

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The std/net multicast test and the std/mdns socket test on Darwin, where
// the sender selects lo0 with IP_MULTICAST_IFINDEX and the members join
// through MCAST_JOIN_GROUP.
func TestSelfHostArm64DarwinNetMulticast(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Apple Silicon")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	cli := buildSelfHostBinArm64Darwin(t, dir, "fern.fern", "fern")
	for _, name := range []string{"net_multicast", "mdns_net"} {
		t.Run(name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), name)
			compile := exec.Command(cli, "-target", "arm64-darwin", "-o", bin, langSrcAbs(t, "tests/stdlib/"+name+"_test.fern"), e2eharness.SelfHostStdlibRoot(t))
			if out, err := compile.CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, out)
			}
			if out, err := exec.Command(bin).CombinedOutput(); err != nil {
				t.Fatalf("run: %v\n%s", err, out)
			}
		})
	}
}
