package coreutils

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/tables/strerror"
)

func TestNoUtilitySpellsAGlibcOnlyErrnoText(t *testing.T) {
	root := repoRoot(t)
	darwinWordings := map[string]bool{}
	for _, e := range strerror.Table {
		if e.Darwin != 0 {
			darwinWordings[e.TextFor(strerror.Darwin)] = true
		}
	}
	glibcOnly := map[string]string{}
	for _, e := range strerror.Table {
		if e.TextFor(strerror.Darwin) != e.Text && !darwinWordings[e.Text] {
			glibcOnly[e.Text] = "errno.text(errno." + e.Name + ")"
		}
	}
	if len(glibcOnly) == 0 {
		t.Fatal("no glibc-only wordings derived from strerror.Table — this test would pass vacuously")
	}
	err := filepath.Walk(filepath.Join(root, "coreutils"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".fern") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		for i, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for d := range darwinWordings {
				line = strings.ReplaceAll(line, d, "")
			}
			for text, helper := range glibcOnly {
				if strings.Contains(line, text) {
					t.Errorf("%s:%d writes %q, which is glibc's wording and not Darwin's — call %s", rel, i+1, text, helper)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking coreutils/: %v", err)
	}
}
