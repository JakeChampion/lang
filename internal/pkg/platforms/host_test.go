package platforms

import (
	"runtime"
	"strings"
	"testing"
)

func TestHostIsATargetOfThisMachine(t *testing.T) {
	got := Host()
	if ForTarget(got) == nil {
		t.Fatalf("Host() = %q, which is no target", got)
	}
	isa := map[string]string{"arm64": "arm64", "amd64": "x86-64"}[runtime.GOARCH]
	if isa == "" || ForTarget(isa+"-"+runtime.GOOS) == nil {
		if got != "arm64-linux" {
			t.Errorf("Host() = %q on a host that is no target, want arm64-linux", got)
		}
		return
	}
	if !strings.HasPrefix(got, isa+"-") || !strings.HasSuffix(got, "-"+runtime.GOOS) {
		t.Errorf("Host() = %q on %s/%s", got, runtime.GOOS, runtime.GOARCH)
	}
}
