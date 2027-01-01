//go:build linux

package coreutils

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// posixACL is an ACL in which the user 1 can read the file.
func posixACL() []byte {
	const noID = 0xffffffff
	acl := binary.LittleEndian.AppendUint32(nil, 2)
	for _, e := range []struct {
		tag, perm uint16
		id        uint32
	}{{0x01, 6, noID}, {0x02, 4, 1}, {0x04, 4, noID}, {0x10, 4, noID}, {0x20, 4, noID}} {
		acl = binary.LittleEndian.AppendUint16(acl, e.tag)
		acl = binary.LittleEndian.AppendUint16(acl, e.perm)
		acl = binary.LittleEndian.AppendUint32(acl, e.id)
	}
	return acl
}

func TestLsAccessMark(t *testing.T) {
	marks := t.TempDir()
	plain := filepath.Join(marks, "plain")
	for _, dir := range []string{plain, filepath.Join(marks, "default")} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"access", "file", "plain/file"} {
		if err := os.WriteFile(filepath.Join(marks, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, target := range map[string]string{"link": "access", "dangling": "nowhere"} {
		if err := os.Symlink(target, filepath.Join(marks, name)); err != nil {
			t.Fatal(err)
		}
	}
	for name, attr := range map[string]string{"access": "system.posix_acl_access", "default": "system.posix_acl_default"} {
		if err := syscall.Setxattr(filepath.Join(marks, name), attr, posixACL(), 0); err != nil {
			t.Fatalf("set %s: %v", attr, err)
		}
	}
	var cases []invocation
	for _, args := range [][]string{
		{"-l"}, {"-la"}, {"-lL"}, {"-lR"}, {"-lD"}, {"-lZ"}, {"-lis"}, {"-lF"}, {"-l", "--author"}, {"-C"},
		{"-ld", "default", "plain"}, {"-l", "file", "link"}, {"-lH", "link", "file"}, {"-l", "plain", "access"},
	} {
		cases = append(cases, invocation{name: strings.Join(args, " "), args: args, dir: marks})
	}
	requireParity(t, "ls", cases)
}

// The reference build has no SELinux, so the corpus cannot show this mark.
func TestLsContextMark(t *testing.T) {
	if !canLabel(t) {
		t.Skip("this user cannot set a security context")
	}
	dir := t.TempDir()
	for _, name := range []string{"labeled", "plain"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := setEntryContext(filepath.Join(dir, "labeled"), chconLabel); err != nil {
		t.Fatal(err)
	}
	argv := crossArgv(fernBin(t, "ls"), "-l", dir)
	out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput()
	if err != nil {
		t.Fatalf("ls -l: %v\n%s", err, out)
	}
	for _, want := range []string{"-rw-r--r--. 1 ", "-rw-r--r--  1 "} {
		if strings.Count(string(out), want) != 1 {
			t.Errorf("want one line that starts with %q:\n%s", want, out)
		}
	}
}
