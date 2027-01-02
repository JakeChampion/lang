package sourcelint

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A binary image is not UTF-8, so a function that makes one returns `u8[]`
// or an `elfimage.Image`, whose bytes are `u8[]` (#14441), and a function that reads one hashes the bytes (#15447). A
// `string` of an image needs `string_from_bytes_unchecked`, and these sources
// have no other use for it.
func TestImageWritersReturnBytes(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Fatalf("repo root: %v", err)
	}
	for _, name := range []string{"elfimage.fern", "playground_run.fern", "rcmemo.fern"} {
		src, err := os.ReadFile(filepath.Join(root, "compiler", name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "string_from_bytes_unchecked") {
			t.Errorf("compiler/%s makes a string from the bytes of an image", name)
		}
		if name == "elfimage.fern" && !strings.Contains(string(src), "pub struct Image { bytes: u8[], ") {
			t.Error("elfimage.Image does not hold its bytes as u8[]")
		}
	}
	src, err := os.ReadFile(filepath.Join(root, "compiler", "fern.fern"))
	if err != nil {
		t.Fatal(err)
	}
	for fn, want := range map[string]string{
		"arm64_kernel_image": "elfimage.Image",
		"arm64_linux_image":  "u8[]",
		"x86_kernel_image":   "elfimage.Image",
		"arm64_elf_shared":   "elfimage.Image",
		"x86_elf_shared":     "elfimage.Image",
	} {
		head := regexp.MustCompile(`(?m)^function ` + fn + `\(.*\): (\S+) \{$`).FindSubmatch(src)
		if head == nil {
			t.Errorf("compiler/fern.fern has no function %s", fn)
			continue
		}
		if string(head[1]) != want {
			t.Errorf("%s returns %s, want %s", fn, head[1], want)
		}
	}
}
