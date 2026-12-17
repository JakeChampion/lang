package e2ecompiler

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSelfHostExampleRemoteUnit(t *testing.T) {
	for _, name := range []string{"protocol", "record", "queue", "session", "invite", "clients", "discovery", "pipeline", "android/screen", "android/input", "android/kept", "android/again", "mac/keys"} {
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

// TestSelfHostExampleRemoteBeacon runs the beacon of a host and a browser
// in one process, with the multicast group on the loopback interface. WASI
// has no multicast group.
func TestSelfHostExampleRemoteBeacon(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path, err := filepath.Abs("../../../examples/remote/discovery_net_test.fern")
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, path, target, nil, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// TestSelfHostExampleRemoteDiscovery runs a host that announces itself and
// the program that asks the multicast DNS group for hosts. The two
// processes use the group at port 5353 on the loopback interface, which
// has the index 1.
func TestSelfHostExampleRemoteDiscovery(t *testing.T) {
	cli := buildSelfHostCLI(t)
	binary := func(name string) string {
		path, err := filepath.Abs("../../../examples/remote/" + name + ".fern")
		if err != nil {
			t.Fatal(err)
		}
		return cli.x86Binary(t, path, "FERN_SANITIZE=1")
	}
	hostBin, findBin := binary("remote_host"), binary("remote_find")
	name := "Fern Discovery Test"
	host := runX86_64Bin(cli.runner, hostBin, "127.0.0.1", "0", strings.Repeat("02", 32), strings.Repeat("ab", 32), "0", name, "1")
	out, err := host.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var hostErr bytes.Buffer
	host.Stderr = &hostErr
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = host.Process.Kill()
		_ = host.Wait()
	})
	lines := bufio.NewScanner(out)
	field := func(name string) string {
		if !lines.Scan() || !strings.HasPrefix(lines.Text(), name+" ") {
			t.Fatalf("the host did not print %q: %q %s", name, lines.Text(), hostErr.String())
		}
		return strings.TrimPrefix(lines.Text(), name+" ")
	}
	port, hostPublic := field("listening"), field("key")
	if announced := field("announced"); announced != name {
		t.Fatalf("the host announced %q", announced)
	}

	find := runX86_64Bin(cli.runner, findBin, "1500", "1")
	var stdout, stderr bytes.Buffer
	find.Stdout, find.Stderr = &stdout, &stderr
	if err := find.Run(); err != nil {
		t.Fatalf("remote_find: %v\n%s%s", err, stdout.String(), stderr.String())
	}
	var found []string
	for _, line := range strings.Split(stdout.String(), "\n") {
		if strings.HasPrefix(line, "found "+name+" ") {
			found = append(found, line)
		}
	}
	if len(found) != 1 || !strings.HasSuffix(found[0], " "+port+" "+hostPublic) {
		t.Fatalf("remote_find did not show the host at port %s with the key %s:\n%s%s", port, hostPublic, stdout.String(), stderr.String())
	}
}

// remoteHost is a running `remote_host` process.
type remoteHost struct {
	port, public string
	// kill stops the host in the middle of a session.
	kill func()
	// log waits for the host to stop and gives the rest of its output.
	log func() string
}

func startRemoteHost(t *testing.T, cli *selfHostCLI, hostBin string, args ...string) remoteHost {
	t.Helper()
	host := runX86_64Bin(cli.runner, hostBin, args...)
	out, err := host.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var hostErr bytes.Buffer
	host.Stderr = &hostErr
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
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
	h := remoteHost{port: field("listening"), public: field("key")}
	h.kill = func() {
		_ = host.Process.Kill()
		_ = host.Wait()
	}
	h.log = func() string {
		var rest []string
		done := make(chan error, 1)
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
			t.Fatal("the host did not stop after its sessions")
		}
		return strings.Join(rest, "\n")
	}
	return h
}

func remoteBinary(t *testing.T, cli *selfHostCLI, name string) string {
	path, err := filepath.Abs("../../../examples/remote/" + name + ".fern")
	if err != nil {
		t.Fatal(err)
	}
	return cli.x86Binary(t, path, "FERN_SANITIZE=1")
}

// remoteView runs the client program against the host at port and gives its
// output and its exit code.
func remoteView(cli *selfHostCLI, viewBin, port, clientKey, mode, other, pictures string) (string, string, int) {
	cmd := runX86_64Bin(cli.runner, viewBin, "127.0.0.1", port, clientKey, mode, other, pictures)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}

// TestSelfHostExampleRemoteProcesses runs the host program and the client
// program as two processes: a pairing, a session with the kept key, and a
// second pairing that the host refuses because it used its secret.
func TestSelfHostExampleRemoteProcesses(t *testing.T) {
	cli := buildSelfHostCLI(t)
	hostBin, viewBin := remoteBinary(t, cli, "remote_host"), remoteBinary(t, cli, "remote_view")
	clientKey, hostKey, secret := strings.Repeat("01", 32), strings.Repeat("02", 32), strings.Repeat("ab", 32)

	host := startRemoteHost(t, cli, hostBin, "127.0.0.1", "0", hostKey, secret, "3")
	view := func(mode, other, pictures string) (string, string, int) {
		return remoteView(cli, viewBin, host.port, clientKey, mode, other, pictures)
	}
	if stdout, stderr, code := view("pair", secret, "12"); code != 0 || !strings.Contains(stdout, "host "+host.public) || !strings.Contains(stdout, "shown 12") {
		t.Fatalf("pairing: exit %d\n%s%s", code, stdout, stderr)
	}
	if stdout, stderr, code := view("known", host.public, "8"); code != 0 || !strings.Contains(stdout, "shown 8") {
		t.Fatalf("known key: exit %d\n%s%s", code, stdout, stderr)
	}
	if stdout, stderr, code := view("pair", secret, "1"); code != 1 || strings.Contains(stdout, "shown") {
		t.Fatalf("a second pairing with a used secret: exit %d\n%s%s", code, stdout, stderr)
	}

	log := host.log()
	// Each client holds one key down. The host releases it when the session
	// ends.
	if strings.Count(log, "key 458756 down") != 2 || strings.Count(log, "key 458756 up") != 2 || strings.Count(log, "paired ") != 1 || strings.Count(log, "ended ") != 3 {
		t.Fatalf("the host log is not as expected:\n%s", log)
	}
}

// TestSelfHostExampleRemoteKeptClients runs a host that keeps the keys of
// its clients in a file. The host writes the key of a client while the
// session of the pairing is open, so a host that stops in that session has
// the key when it starts again. A host that starts with no file refuses the
// key.
func TestSelfHostExampleRemoteKeptClients(t *testing.T) {
	cli := buildSelfHostCLI(t)
	hostBin, viewBin := remoteBinary(t, cli, "remote_host"), remoteBinary(t, cli, "remote_view")
	clientKey, hostKey, secret := strings.Repeat("01", 32), strings.Repeat("02", 32), strings.Repeat("ab", 32)
	kept := filepath.Join(t.TempDir(), "clients")

	first := startRemoteHost(t, cli, hostBin, "127.0.0.1", "0", hostKey, secret, "1", "", "0", kept)
	long := runX86_64Bin(cli.runner, viewBin, "127.0.0.1", first.port, clientKey, "pair", secret, "100000")
	if err := long.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = long.Process.Kill()
		_ = long.Wait()
	})
	written := false
	for deadline := time.Now().Add(30 * time.Second); !written && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		bytes, err := os.ReadFile(kept)
		written = err == nil && len(bytes) == 32
	}
	if !written {
		t.Fatal("the host did not write the key of the client while the session of the pairing was open")
	}
	first.kill()

	second := startRemoteHost(t, cli, hostBin, "127.0.0.1", "0", hostKey, secret, "1", "", "0", kept)
	if stdout, stderr, code := remoteView(cli, viewBin, second.port, clientKey, "known", second.public, "4"); code != 0 || !strings.Contains(stdout, "shown 4") {
		t.Fatalf("the kept key after the host started again: exit %d\n%s%s", code, stdout, stderr)
	}
	if log := second.log(); strings.Count(log, "paired ") != 0 || strings.Count(log, "ended ") != 1 {
		t.Fatalf("the second host log is not as expected:\n%s", log)
	}

	third := startRemoteHost(t, cli, hostBin, "127.0.0.1", "0", hostKey, secret, "1")
	if stdout, stderr, code := remoteView(cli, viewBin, third.port, clientKey, "known", third.public, "1"); code != 1 || strings.Contains(stdout, "shown") {
		t.Fatalf("the kept key at a host with no file: exit %d\n%s%s", code, stdout, stderr)
	}
	third.log()
}
