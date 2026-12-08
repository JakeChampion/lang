package e2ecompiler

import (
	"bufio"
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSelfHostExampleRemoteUnit(t *testing.T) {
	for _, name := range []string{"protocol", "record", "queue", "session", "invite", "pipeline", "android/screen", "android/input", "mac/keys"} {
		t.Run(name, func(t *testing.T) {
			path, err := filepath.Abs("../../../examples/remote/" + name + "_test.fern")
			if err != nil {
				t.Fatal(err)
			}
			testCensusTargets(t, path)
		})
	}
}

// TestSelfHostExampleRemoteLink runs sessions on real TCP sockets on the
// loopback address: the records of the link, the two peers, and the two
// ends.
func TestSelfHostExampleRemoteLink(t *testing.T) {
	for _, name := range []string{"link", "peer", "endpoint", "android/settings"} {
		t.Run(name, func(t *testing.T) {
			path, err := filepath.Abs("../../../examples/remote/" + name + "_test.fern")
			if err != nil {
				t.Fatal(err)
			}
			testCensusTargets(t, path, true)
		})
	}
}

// TestSelfHostExampleRemoteProcesses runs the host program and the client
// program as two processes: a pairing, a session with the kept key, and a
// second pairing that the host refuses because it used its secret.
func TestSelfHostExampleRemoteProcesses(t *testing.T) {
	cli := buildSelfHostCLI(t)
	binary := func(name string) string {
		path, err := filepath.Abs("../../../examples/remote/" + name + ".fern")
		if err != nil {
			t.Fatal(err)
		}
		return cli.x86Binary(t, path, "FERN_SANITIZE=1")
	}
	hostBin, viewBin := binary("remote_host"), binary("remote_view")
	clientKey, hostKey, secret := strings.Repeat("01", 32), strings.Repeat("02", 32), strings.Repeat("ab", 32)

	host := runX86_64Bin(cli.runner, hostBin, "127.0.0.1", "0", hostKey, secret, "3")
	out, err := host.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var hostErr bytes.Buffer
	host.Stderr = &hostErr
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	t.Cleanup(func() {
		_ = host.Process.Kill()
	})
	lines := bufio.NewScanner(out)
	field := func(name string) string {
		if !lines.Scan() || !strings.HasPrefix(lines.Text(), name+" ") {
			t.Fatalf("the host did not print %q: %q %s", name, lines.Text(), hostErr.String())
		}
		return strings.TrimPrefix(lines.Text(), name+" ")
	}
	port, hostPublic := field("listening"), field("key")

	view := func(mode, other, pictures string) (string, string, int) {
		cmd := runX86_64Bin(cli.runner, viewBin, "127.0.0.1", port, clientKey, mode, other, pictures)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		_ = cmd.Run()
		return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
	}
	if stdout, stderr, code := view("pair", secret, "12"); code != 0 || !strings.Contains(stdout, "host "+hostPublic) || !strings.Contains(stdout, "shown 12") {
		t.Fatalf("pairing: exit %d\n%s%s", code, stdout, stderr)
	}
	if stdout, stderr, code := view("known", hostPublic, "8"); code != 0 || !strings.Contains(stdout, "shown 8") {
		t.Fatalf("known key: exit %d\n%s%s", code, stdout, stderr)
	}
	if stdout, stderr, code := view("pair", secret, "1"); code != 1 || strings.Contains(stdout, "shown") {
		t.Fatalf("a second pairing with a used secret: exit %d\n%s%s", code, stdout, stderr)
	}

	var rest []string
	go func() {
		for lines.Scan() {
			rest = append(rest, lines.Text())
		}
		done <- host.Wait()
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the host: %v\n%s", err, hostErr.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the host did not stop after 3 sessions")
	}
	log := strings.Join(rest, "\n")
	// Each client holds one key down. The host releases it when the session
	// ends.
	if strings.Count(log, "key 458756 down") != 2 || strings.Count(log, "key 458756 up") != 2 || strings.Count(log, "paired ") != 1 || strings.Count(log, "ended ") != 3 {
		t.Fatalf("the host log is not as expected:\n%s", log)
	}
}
