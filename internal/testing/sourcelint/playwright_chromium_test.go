package sourcelint

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A bare install has no time limit, no retry and no cache of the .debs, so
// one unreachable mirror stops the job.
func TestWorkflowsInstallUbuntuPackagesWithTheSharedAction(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", ".github", "workflows", "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflow found: %v", err)
	}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			code, _, _ := strings.Cut(line, "#")
			for _, bare := range []string{"apt-get", "--with-deps", "install-deps"} {
				if strings.Contains(code, bare) {
					t.Errorf("%s:%d: `%s` in a workflow. Use .github/actions/apt-install, or .github/actions/playwright-chromium for a Playwright suite.", filepath.Base(file), i+1, bare)
				}
			}
		}
	}
}

func TestPlaywrightMissingPackages(t *testing.T) {
	script, err := filepath.Abs(filepath.Join("..", "..", "..", ".github", "actions", "playwright-chromium", "missing-packages.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, report, want string
		npxExit, exit      int
	}{
		{"missing", "Missing system dependencies (3):\n  fonts-wqy-zenhei\n  libasound2t64\n  libstdc++6:amd64\n", "packages=fonts-wqy-zenhei libasound2t64 libstdc++6:amd64\n", 1, 0},
		{"npm-notice-first", "npm notice\nMissing system dependencies (1):\n  xfonts-utils\n", "packages=xfonts-utils\n", 1, 0},
		{"all-installed", "All system dependencies are installed.\n", "packages=\n", 0, 0},
		{"count-differs", "Missing system dependencies (2):\n  libasound2t64\n", "", 1, 1},
		{"command-line-of-an-older-playwright", "sudo -- sh -c \"apt-get update&& apt-get install -y --no-install-recommends libasound2t64\"\n", "", 0, 1},
		{"simulation-failed", "'apt-get install -s' exited with code 100:\nE: Unable to locate package libasound2t64\n", "", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			npx := "#!/bin/sh\n[ \"$*\" = \"playwright install-deps --dry-run chromium\" ] || exit 64\ncat \"$REPORT\"\nexit \"$NPX_EXIT\"\n"
			if err := os.WriteFile(filepath.Join(dir, "npx"), []byte(npx), 0o755); err != nil {
				t.Fatal(err)
			}
			report := filepath.Join(dir, "report")
			if err := os.WriteFile(report, []byte(tc.report), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", script)
			cmd.Env = ciEnv("PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "REPORT="+report, "NPX_EXIT="+string(rune('0'+tc.npxExit)))
			var stderr strings.Builder
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			exit := 0
			if err != nil {
				failure, ok := err.(*exec.ExitError)
				if !ok {
					t.Fatalf("script did not exit: %v", err)
				}
				exit = failure.ExitCode()
			}
			if exit != tc.exit || string(out) != tc.want {
				t.Fatalf("exit=%d output=%q, want exit=%d output=%q\n%s", exit, out, tc.exit, tc.want, stderr.String())
			}
		})
	}
}
