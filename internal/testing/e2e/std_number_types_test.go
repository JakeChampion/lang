package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The number of a pool input, of a waiting HTTP/2 request, of an HTTP/2
// stream and of a TCP connection each have a type, so a count, a descriptor, an
// error code or a port in their place is an error of the checker.
func TestStdWrongNumberIsRefused(t *testing.T) {
	bin := buildFernCLI(t)
	for _, tc := range []struct{ name, module, body, want string }{
		{"a descriptor taken as a request", "fetch", "function f(sh: fetch.Shared, fd: i32): bool { return sh.take(fd).is_some(); }", "expected fetch.MailId, got i32"},
		{"a request closed as a descriptor", "fetch", "function f(sh: fetch.Shared): i32 { return sh.close(sh.await_connection(\"a\")); }", "expected i32, got fetch.MailId"},
		{"a request that was not sent", "fetch", "function f(sh: fetch.Shared, fd: i32, out: http.Outgoing): () { sh.abandon(sh.submit(fd, out)); }", "expected fetch.MailId, got Option[fetch.MailId]"},
		{"a port as a connection", "tcp", "function f(l: tcp.Listener): tcp.Listener { return l.close(80); }", "expected tcp.ConnectionId, got i32"},
		{"a connection that lost its generation", "user_net", "import \"std/tcp\";\nfunction f(n: user_net.Net, id: tcp.ConnectionId): user_net.Net { return n.close(id); }", "expected user_net.Socket, got tcp.ConnectionId"},
		{"a stream and an error code in the wrong order", "http/h2", "import \"std/http/h2/frame\";\nfunction f(c: h2.Conn, id: frame.StreamId): h2.Step { return c.reset(8, id); }", "expected frame.StreamId, got i32"},
		{"a stream reset frame with its numbers in the wrong order", "http/h2/frame", "function f(id: i32): frame.Frame { return frame.RstStream(frame.Cancel, id); }", "variant RstStream payload 0 type frame.ErrorCode, expected frame.StreamId"},
		{"the connection window as a stream", "http/h2/frame", "function f(): frame.Frame { return frame.WindowUpdate(0, 4096); }", "variant WindowUpdate payload 0 type i32, expected frame.StreamId"},
		{"a signal and a process in the wrong order", "signal", "import \"std/process\";\nfunction f(pid: process.Pid): () { let _ = signal.send(signal.SIGTERM, pid); }", "expected child.Pid, got names.Signal"},
		{"a number that is perhaps no signal", "signal", "function f(n: i32): () { let _ = signal.raise(signal.of(n)); }", "expected names.Signal, got Option[names.Signal]"},
		{"a number as a process", "signal", "function f(): () { let _ = signal.send(0, signal.SIGTERM); }", "expected child.Pid, got i32"},
		{"a process that perhaps did not start", "process", "function f(): () { let _ = process.wait_for(process.fork()); }", "expected child.Pid, got Result[child.Forked, IoError]"},
		{"a mask of bits as a set of signals", "signal", "function f(): signal.Set { return signal.block(2); }", "expected signal.Set, got i32"},
		{"a size as the push setting", "http/h2/frame", "function f(): frame.Setting { return frame.EnablePush(4096); }", "variant EnablePush payload 0 type i32, expected bool"},
		{"a number as a TLS alert", "tls/ktls", "function f(s: Socket): () { ktls.send_alert(s, 20); }", "expected alert.Alert, got i32"},
		{"a stream identifier as an HTTP/3 error", "http/h3", "function f(s: h3.Session, id: i64): h3.Session { return s.abort(id, id); }", "expected h3.ErrorCode, got i64"},
		{"a frame type as a QUIC error", "quic/frames", "function f(): frames.CloseCode { return frames.TransportClose(frames.CRYPTO); }", "variant TransportClose payload 0 type i64, expected frames.TransportError"},
		{"a DNS class as a record type", "dns", "function f(): dns.Message { return dns.query(1, \"example.org\", dns.CLASS_IN); }", "expected dns.RecordType, got i32"},
		{"a cipher suite as a signature scheme", "tls/message", "function f(h: message.ServerHello): message.Extension { return message.ext_signature_algorithms([h.cipher_suite]); }", "sigscheme.SignatureScheme"},
		{"a handshake message as an extension", "tls/message", "function f(m: message.ClientHello): Option[u8[]] { return message.find(m.extensions, message.KindFinished); }", "expected message.ExtensionKind, got message.HandshakeKind"},
		{"an HTTP status as a close code", "http/websocket", "function f(c: websocket.Conn): () { c.close(500, \"failed\"); }", "expected websocket.CloseCode, got i32"},
		{"a cipher suite in the place of a group", "tls/message", "import \"std/tls/keyschedule\"; import \"std/tls/keyshare\"; function f(): message.Extension { message.ext_retry_group(keyschedule.Aes128GcmSha256) }", "expected keyshare.Group, got keyschedule.CipherSuite"},
		{"a ticket as a number", "worker", "function f(own p: worker.Pool): i32 {\n  let (rest, ticket, _) = worker.wait_pool(p);\n  worker.close(rest);\n  let n: i32 = ticket;\n  return n;\n}", "expected i32, got worker.Ticket"},
	} {
		src := filepath.Join(t.TempDir(), "a.fern")
		text := "import \"std/http\";\nimport \"std/" + tc.module + "\";\n" + tc.body + "\nfunction main(): i32 { return 0; }\n"
		if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(bin, "-check", src).CombinedOutput()
		if err == nil || !strings.Contains(string(out), tc.want) {
			t.Errorf("%s: got %v, want %q\n%s", tc.name, err, tc.want, out)
		}
	}
}
