package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const mteRequestSrc = `import "std/mitigations";

function main(): i32 {
  for row in mitigations.manifest() {
    if (row.name == "mte") {
      print(row.line());
    }
  }
  print("ctl " + prctl_query(56).to_string());
  return 0;
}
`

// A hardened arm64-linux program asks the kernel for the tagged address ABI
// and synchronous tag-check faults at startup. Where the kernel refuses, the
// program runs as before. A plain build does not ask.
func TestSelfHostMteRequest(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the MTE request needs a Linux host")
	}
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	_, qemu := arm64Tooling(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(mteRequestSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	// movz x1, #0xfff3 and movk x1, #0x7, lsl #16: the tagged address ABI,
	// the synchronous check mode and the tag mask 0xfffe.
	request := []byte{0x61, 0xfe, 0x9f, 0xd2, 0xe1, 0x00, 0xa0, 0xf2}
	for _, tc := range []struct {
		name, flag, harden string
	}{
		{"plain", "", "no"},
		{"hard", "-harden", "yes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := filepath.Join(dir, tc.name)
			args := []string{"-target", "arm64-linux", "-o", bin, src, stdlib}
			if tc.flag != "" {
				args = append([]string{tc.flag}, args...)
			}
			if msg, err := exec.Command(cli, args...).CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, msg)
			}
			img, err := os.ReadFile(bin)
			if err != nil {
				t.Fatal(err)
			}
			if got := bytes.Contains(img, request); got != (tc.harden == "yes") {
				t.Fatalf("the image asks for MTE: %t, want %t", got, tc.harden == "yes")
			}
			out, err := runArm64Bin(qemu, bin).CombinedOutput()
			if err != nil {
				t.Fatalf("run: %v\n%s", err, out)
			}
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if len(lines) != 2 {
				t.Fatalf("output %q, want the mte row and the control word", out)
			}
			row, ctl := lines[0], lines[1]
			t.Logf("%s; %s", row, ctl)
			for _, cell := range []string{"compiled=" + tc.harden, "requested=" + tc.harden} {
				if !strings.Contains(row, " "+cell+" ") {
					t.Errorf("row %q lacks %s", row, cell)
				}
			}
			if !strings.Contains(row, " supported=yes ") {
				// The kernel refuses the request and the program runs as before.
				if strings.Contains(row, " enabled=yes ") {
					t.Errorf("row %q: MTE is enabled where it is not supported", row)
				}
				return
			}
			wantCtl, wantEnabled := "ctl 0", "enabled=no"
			if tc.harden == "yes" {
				wantCtl, wantEnabled = "ctl 524275", "enabled=yes"
			}
			if ctl != wantCtl || !strings.Contains(row, " "+wantEnabled+" ") {
				t.Errorf("got %q and %q, want %s and %s", row, ctl, wantEnabled, wantCtl)
			}
		})
	}
}
