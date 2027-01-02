//go:build linux || darwin

package interp

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestListxattrBytes(t *testing.T) {
	dir := t.TempDir()
	file, link := filepath.Join(dir, "f"), filepath.Join(dir, "l")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f", link); err != nil {
		t.Fatal(err)
	}
	before, err := listxattrBytes(file, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := setxattrBytes(file, "user.one", []byte("1"), true); err != nil {
		t.Skipf("the file system refuses user attributes: %v", err)
	}
	after, err := listxattrBytes(link, true)
	if err != nil || len(after) != len(before)+len("user.one\x00") {
		t.Errorf("through the link: %q, %v, before %q", after, err, before)
	}
	own, err := listxattrBytes(link, false)
	if err != nil || len(own) != len(before) {
		t.Errorf("the link itself: %q, %v", own, err)
	}
	if _, err := listxattrBytes(filepath.Join(dir, "missing"), true); err != syscall.ENOENT {
		t.Errorf("a missing file: %v, want ENOENT", err)
	}
}
