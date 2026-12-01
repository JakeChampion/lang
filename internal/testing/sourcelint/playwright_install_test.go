package sourcelint

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The fake install command adds a line to a file on each call, and fails
// until the file holds failures+1 lines.
func runPlaywrightInstall(t *testing.T, failures string) (calls int, out string, err error) {
	t.Helper()
	script, absErr := filepath.Abs("../../../.github/actions/playwright-install/install.sh")
	if absErr != nil {
		t.Fatal(absErr)
	}
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	fake := filepath.Join(dir, "install")
	body := "#!/usr/bin/env bash\necho call >> \"" + count + "\"\n[ \"$(wc -l < \"" + count + "\")\" -gt " + failures + " ]\n"
	if writeErr := os.WriteFile(fake, []byte(body), 0o755); writeErr != nil {
		t.Fatal(writeErr)
	}
	cmd := exec.Command("bash", script)
	cmd.Env = ciEnv("PLAYWRIGHT_INSTALL="+fake, "RETRY_DELAY=0")
	combined, err := cmd.CombinedOutput()
	data, _ := os.ReadFile(count)
	return strings.Count(string(data), "\n"), string(combined), err
}

func TestPlaywrightInstallTriesAgainAfterAFailure(t *testing.T) {
	calls, out, err := runPlaywrightInstall(t, "2")
	if err != nil {
		t.Fatalf("the third attempt passes, but the script failed: %v\n%s", err, out)
	}
	if calls != 3 {
		t.Errorf("the install command ran %d times, want 3\n%s", calls, out)
	}
}

func TestPlaywrightInstallStopsAfterFourFailures(t *testing.T) {
	calls, out, err := runPlaywrightInstall(t, "99")
	if err == nil {
		t.Fatalf("each attempt fails, but the script passed\n%s", out)
	}
	if calls != 4 {
		t.Errorf("the install command ran %d times, want 4\n%s", calls, out)
	}
	if !strings.Contains(out, "::error::Playwright did not install Chromium") {
		t.Errorf("the output does not name the failure:\n%s", out)
	}
}
