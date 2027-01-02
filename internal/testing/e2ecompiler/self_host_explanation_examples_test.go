package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

var explanationExample = regexp.MustCompile("(?s)## Example\\s*\\n+```[a-z]*\\n(.*?)```")

var (
	explanationFence = regexp.MustCompile("(?ms)^```(?:fern)?\\n(.*?)^```")
	fernMain         = regexp.MustCompile(`(?m)^(pub )?function main\b`)
)

// TestSelfHostExplanationsUseTheCurrentLanguage checks each code block of each
// page. A block can be a part of a program, so most errors are permitted. A
// reserved builtin (E097), a function with no result type (E081) and a pointer
// cast outside an unsafe block (E095) come only from an example that is stale.
func TestSelfHostExplanationsUseTheCurrentLanguage(t *testing.T) {
	fern := e2eharness.ShippedFern(t)
	pages, err := filepath.Glob(e2eharness.RepoPath("internal", "syntax", "diag", "explanations", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	checked := 0
	for _, page := range pages {
		code := strings.TrimSuffix(filepath.Base(page), ".md")
		text, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range explanationFence.FindAllSubmatch(text, -1) {
			block := string(m[1])
			if !strings.Contains(block, "function ") {
				continue
			}
			if !fernMain.MatchString(block) {
				block += "\nfunction main(): i32 { return 0; }\n"
			}
			checked++
			out, _ := runFern(t, fern, cache, "-check", writeShippedSrc(t, dir, code+".fern", block))
			for _, stale := range []string{"E081", "E095", "E097"} {
				if stale != code && strings.Contains(out, "error["+stale+"]") {
					t.Errorf("%s: a code block reports %s:\n%s\n%s", filepath.Base(page), stale, block, out)
				}
			}
		}
	}
	if checked < 150 {
		t.Fatalf("checked %d code blocks; the page format moved", checked)
	}
}

// TestSelfHostExplanationExamplesReportTheirCode runs the example of each
// `fern -explain` page that marks a line `error[CODE]` with the page's own
// code, and requires the compiler to report that code. A check that runs
// only when code is lowered (E068) is reached by a compile for the host.
func TestSelfHostExplanationExamplesReportTheirCode(t *testing.T) {
	fern := e2eharness.ShippedFern(t)
	pages, err := filepath.Glob(e2eharness.RepoPath("internal", "syntax", "diag", "explanations", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	checked := 0
	for _, page := range pages {
		code := strings.TrimSuffix(filepath.Base(page), ".md")
		text, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		m := explanationExample.FindSubmatch(text)
		marker := "error[" + code + "]"
		if m == nil || !strings.Contains(string(m[1]), marker) {
			continue
		}
		checked++
		src := writeShippedSrc(t, dir, code+".fern", string(m[1]))
		out, _ := runFern(t, fern, cache, "-check", src)
		if !strings.Contains(out, marker) {
			out, _ = runFern(t, fern, cache, "-target", e2eharness.HostSelfHostTarget(), "-o", filepath.Join(dir, code+".out"), src)
		}
		if !strings.Contains(out, marker) {
			t.Errorf("%s: the example does not report %s:\n%s", filepath.Base(page), code, out)
		}
	}
	if checked < 40 {
		t.Fatalf("checked %d explanation examples; the page format moved", checked)
	}
}
