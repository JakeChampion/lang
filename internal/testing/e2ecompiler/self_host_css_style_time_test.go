package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const cssStyleTimeSource = `import "std/css";
import "std/process";
import "std/xml";

function main(): i32 {
  let a = process.arguments();
  let count = if a[1] == "short" { 4096 } else { 16384 };
  let text = "<r>";
  for k in 0..count {
    text += if k % 3 == 0 { "<b/>" } else { "<i/>" };
  }
  let Ok(d) = xml.parse(text + "</r>") else {
    return 2;
  };
  let sheet = css.parse(a[2] + " { color: red }");
  let s = css.styler(css.screen(800.0, 600.0)).add(sheet, css.Author).style(d);
  if s.value(d.root(), "color").is_none() { 0 } else { 3 }
}
`

// The style pass finds the place of each element in its siblings in time that
// grows with the count of the siblings.
func TestSelfHostCssSiblingPlacesInLinearTime(t *testing.T) {
	target := e2eharness.HostSelfHostTarget()
	if target == "" {
		t.Skip("no native self-host target")
	}
	dir := t.TempDir()
	src, bin := filepath.Join(dir, "style.fern"), filepath.Join(dir, "style")
	if err := os.WriteFile(src, []byte(cssStyleTimeSource), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := buildSelfHostCLI(t).compileCmd(target, bin, src).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	for _, selector := range []string{"b:last-child", "b:nth-last-child(2n)", "b:nth-of-type(2n)", "b:only-of-type", "i:nth-of-type(2n) + b"} {
		t.Run(selector, func(t *testing.T) {
			fastest := func(size string) time.Duration {
				var best time.Duration
				for range 3 {
					start := time.Now()
					if out, err := exec.Command(bin, size, selector).CombinedOutput(); err != nil {
						t.Fatalf("%v\n%s", err, out)
					}
					if d := time.Since(start); best == 0 || d < best {
						best = d
					}
				}
				return best
			}
			short, long := fastest("short"), fastest("long")
			t.Logf("4096 siblings: %v, 16384 siblings: %v", short, long)
			if long > 8*short+50*time.Millisecond {
				t.Errorf("4 times the siblings take %v, and not %v", long, short)
			}
		})
	}
}
