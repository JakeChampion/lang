package coreutils

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/tables/strerror"
)

var (
	gnuFernHelper = regexp.MustCompile(
		`(?m)^pub function (\w+)_text\(\): string \{\s*\n\s*if \(target_os\(\) == "darwin"\) \{\s*\n\s*return "([^"]*)";\s*\n\s*\}\s*\n\s*return "([^"]*)";\s*\n\}`)
	gnuFernHelperDecl = regexp.MustCompile(`(?m)^pub function \w+_text\(\): string \{`)
)

func gnuFernSource(t *testing.T) string {
	t.Helper()
	p := filepath.Join(repoRoot(t), "coreutils", "lib", "gnu.fern")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("reading %s: %v", p, err)
	}
	return string(b)
}

func TestGnuFernErrnoTextMatchesStrerrorTable(t *testing.T) {
	src := gnuFernSource(t)
	ms := gnuFernHelper.FindAllStringSubmatch(src, -1)
	if len(ms) == 0 {
		t.Fatal("no <errno>_text() helpers found in coreutils/lib/gnu.fern — the extraction pattern has gone stale, which would make this test vacuous")
	}
	if n := len(gnuFernHelperDecl.FindAllString(src, -1)); n != len(ms) {
		t.Fatalf("coreutils/lib/gnu.fern declares %d <errno>_text() helpers but %d match the body pattern — reshaped helpers are not being checked", n, len(ms))
	}
	byName := map[string]strerror.Entry{}
	for _, e := range strerror.Table {
		byName[e.Name] = e
	}
	for _, m := range ms {
		helper, gotDarwin, gotHost := m[1], m[2], m[3]
		errno := strings.ToUpper(helper)
		e, ok := byName[errno]
		if !ok {
			t.Errorf("%s_text() names %s, which internal/tables/strerror's Table does not carry", helper, errno)
			continue
		}
		if want := e.Text; gotHost != want {
			t.Errorf("%s_text() says %q off Darwin, Table says %q", helper, gotHost, want)
		}
		if want := e.TextFor(strerror.Darwin); gotDarwin != want {
			t.Errorf("%s_text() says %q on Darwin, Table says %q", helper, gotDarwin, want)
		}
		if e.Text == e.TextFor(strerror.Darwin) {
			t.Errorf("%s_text() branches on the target for an errno both platforms word the same (%q) — write the string", helper, e.Text)
		}
	}
}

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
			glibcOnly[e.Text] = strings.ToLower(e.Name) + "_text()"
		}
	}
	if len(glibcOnly) == 0 {
		t.Fatal("no glibc-only wordings derived from strerror.Table — this test would pass vacuously")
	}
	helpers := filepath.Join(root, "coreutils", "lib", "gnu.fern")
	err := filepath.Walk(filepath.Join(root, "coreutils"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".fern") || p == helpers {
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
					t.Errorf("%s:%d writes %q, which is glibc's wording and not Darwin's — call gnu.%s", rel, i+1, text, helper)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking coreutils/: %v", err)
	}
}
