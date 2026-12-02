package coreutils

import (
	"bytes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// seedRepeats gives two files named a and two directories named e, each pair in two directories, and the target dir.
func seedRepeats(t *testing.T, dir string) {
	t.Helper()
	seedMkdir(t, dir, "e")
	seedMkdir(t, dir, "x/e")
	seedWrite(t, dir, "a", "A\n")
	seedWrite(t, dir, "x/a", "X A\n")
	seedWrite(t, dir, "e/q", "E Q\n")
	seedWrite(t, dir, "x/e/q", "X E Q\n")
	seedHardlink(t, dir, "a", "h")
	seedSymlink(t, dir, "a", "sl")
	seedMkdir(t, dir, "z")
	seedMkdir(t, dir, "x/z")
	seedMkdir(t, dir, "dir")
}

func seedWrite(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func seedMkdir(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", name, err)
	}
}

func seedSymlink(t *testing.T, dir, target, name string) {
	t.Helper()
	if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
		t.Fatalf("symlink %s: %v", name, err)
	}
}

func seedHardlink(t *testing.T, dir, old, name string) {
	t.Helper()
	if err := os.Link(filepath.Join(dir, old), filepath.Join(dir, name)); err != nil {
		t.Fatalf("link %s: %v", name, err)
	}
}

func seedTouch(t *testing.T, dir, name string, sec int64, nsec int64) {
	t.Helper()
	when := time.Unix(sec, nsec)
	if err := os.Chtimes(filepath.Join(dir, name), when, when); err != nil {
		t.Fatalf("chtimes %s: %v", name, err)
	}
}

func seedFifo(t *testing.T, path string) {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Fatalf("mkfifo %s: %v", path, err)
	}
}

// seedSocket makes a Unix socket at path. Darwin lets only root mknod a
// socket, and a socket path has a short length limit, so the socket is bound
// in a short directory and then moved to path.
func seedSocket(t *testing.T, path string) {
	t.Helper()
	shortDir, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(shortDir) })
	ln, err := net.Listen("unix", filepath.Join(shortDir, "s"))
	if err != nil {
		t.Fatalf("unix socket: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	if err := os.Rename(filepath.Join(shortDir, "s"), path); err != nil {
		t.Fatalf("move the socket to %s: %v", path, err)
	}
}

// seedExecutable writes a file that a test then runs. A child process writes
// it. If this process wrote it, a child of a parallel test could hold the
// write descriptor between its fork and its exec, and the kernel would
// refuse to run the file with ETXTBSY.
func seedExecutable(t *testing.T, path string, content []byte) {
	t.Helper()
	cmd := exec.Command("sh", "-c", `cat > "$1" && chmod 755 "$1"`, "sh", path)
	cmd.Stdin = bytes.NewReader(content)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("write %s: %v\n%s", path, err, out)
	}
}

// seedBusy puts the executable "busy" in dir and keeps it open for a write,
// so the kernel refuses to run it with ETXTBSY.
func seedBusy(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "busy")
	seedExecutable(t, path, []byte("#!/bin/sh\n"))
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
}
