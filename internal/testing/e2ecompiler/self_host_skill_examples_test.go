package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

var skillBlock = regexp.MustCompile("(?s)```fern( E[0-9]+)?\n(.*?)```")

// Each `fern` block of skills/fern/SKILL.md is a complete program. A block
// with no code checks clean, runs to exit 0 and is in the layout of the
// formatter. A block with a code after `fern` gets that code from -check.
func TestSelfHostSkillExamples(t *testing.T) {
	fern := e2eharness.ShippedFern(t)
	doc, err := os.ReadFile(e2eharness.RepoPath("skills", "fern", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	blocks := skillBlock.FindAllStringSubmatch(string(doc), -1)
	if len(blocks) < 10 {
		t.Fatalf("found %d fern blocks in the skill; want 10 or more", len(blocks))
	}
	if n := strings.Count(string(doc), "```fern"); n != len(blocks) {
		t.Fatalf("the skill has %d fern fences, and %d of them are blocks that this test reads", n, len(blocks))
	}
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	for i, b := range blocks {
		code := strings.TrimSpace(b[1])
		src := b[2]
		t.Run(fmt.Sprintf("block%02d%s", i, code), func(t *testing.T) {
			path := writeShippedSrc(t, dir, fmt.Sprintf("block%02d.fern", i), src)
			check, status := runFern(t, fern, cache, "-check", path)
			if code != "" {
				if status == 0 || !strings.Contains(check, "error["+code+"]") {
					t.Fatalf("-check: exit %d, want %s\n%s\n%s", status, code, check, src)
				}
				return
			}
			if status != 0 || check != "" {
				t.Fatalf("-check: exit %d\n%s\n%s", status, check, src)
			}
			if out, status := runFern(t, fern, cache, "-interp", path); status != 0 {
				t.Errorf("-interp: exit %d\n%s\n%s", status, out, src)
			}
			if out, status := runFern(t, fern, cache, "-fmt", "-d", path); status != 0 || out != "" {
				t.Errorf("-fmt -d: exit %d, the block is not in the layout of the formatter\n%s", status, out)
			}
		})
	}
}
