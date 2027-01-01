package e2e

import (
	"bufio"
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTLSClientAgainstGo(t *testing.T) {
	bin := buildFernCLI(t)
	// More than the window of a stream, so the client must open it again.
	w := startTLSWorld(t, 5000000)
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "tls_client.fern")
	if err := os.WriteFile(srcPath, []byte(w.source(time.Minute)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, be := range nativeBackends() {
		be := be
		t.Run(be.target, func(t *testing.T) {
			qemu := be.qemu(t)
			out := filepath.Join(dir, be.target+"_tls_client.bin")
			if o, err := exec.Command(bin, "-target", be.target, "-o", out, srcPath).CombinedOutput(); err != nil {
				t.Fatalf("build failed: %v\n%s", err, o)
			}
			before := w.mainConns.Load()
			cmd := be.run(qemu, out)
			cmd.Env = w.env()
			got, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("run: %v\n%s", err, got)
			}
			w.check(t, string(got), w.mainConns.Load()-before)
		})
	}
}

func TestTLSClientAgainstGoInterp(t *testing.T) {
	w := startTLSWorld(t, 300000)
	p := filepath.Join(t.TempDir(), "tls_client.fern")
	// The interpreter executes cryptographic arithmetic as Fern operations.
	// Give interop requests a separate budget from the native clients.
	if err := os.WriteFile(p, []byte(w.source(4*time.Minute)), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(buildLangBinForInterp(t), "-interp", p)
	cmd.Env = w.env()
	got, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, got)
	}
	w.check(t, string(got), w.mainConns.Load())
}

type tlsWorld struct {
	caFile, clientCert, clientKey       string
	main, retry, rsa, ed, bad, echo, px int
	mtls, h2, big                       int
	tls12ec, tls12rsa, tls12chacha      int
	greet, early, cut, sink             int
	mainConns, h2Conns, sunk            atomic.Int64
	mu                                  sync.Mutex
	tunnels                             []string
}

func startTLSWorld(t *testing.T, big int) *tlsWorld {
	t.Helper()
	w := &tlsWorld{big: big}
	ca := newTestCA(t, mustKey(t, "p384"), "Fern TLS Interop CA")
	other := newTestCA(t, mustKey(t, "p256"), "Fern TLS Interop Other CA")
	w.caFile = filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(w.caFile, ca.pem, 0o644); err != nil {
		t.Fatal(err)
	}
	names := []string{"localhost", "tls.test"}
	ecLeaf := ca.leaf(t, mustKey(t, "p256"), names, true)
	w.main = serveTLS(t, ecLeaf, nil, func(c net.Conn, s http.ConnState) {
		if s == http.StateNew {
			w.mainConns.Add(1)
		}
	})
	w.retry = serveTLS(t, ecLeaf, []tls.CurveID{tls.X25519}, nil)
	w.h2 = serveTLSH2(t, ecLeaf, big, func(c net.Conn, s http.ConnState) {
		if s == http.StateNew {
			w.h2Conns.Add(1)
		}
	})
	w.rsa = serveTLS(t, ca.leaf(t, mustKey(t, "rsa"), []string{"localhost"}, false), nil, nil)
	w.tls12ec = serveTLS12(t, ecLeaf, tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256, nil)
	pkcs1Leaf := ca.leaf(t, mustKey(t, "rsa"), []string{"localhost"}, false)
	pkcs1Leaf.SupportedSignatureAlgorithms = []tls.SignatureScheme{tls.PKCS1WithSHA256}
	w.tls12rsa = serveTLS12(t, pkcs1Leaf, tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384, []tls.CurveID{tls.CurveP256})
	w.tls12chacha = serveTLS12(t, ca.leaf(t, mustKey(t, "rsa"), []string{"localhost"}, false), tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256, nil)
	w.ed = serveTLS(t, ca.leaf(t, mustKey(t, "ed25519"), []string{"localhost"}, false), nil, nil)
	w.bad = serveTLS(t, other.leaf(t, mustKey(t, "p256"), names, true), nil, nil)
	w.echo = serveEcho(t, ecLeaf, nil)
	clientLeaf := ca.clientLeaf(t, mustKey(t, "ed25519"), "fern-client")
	w.clientCert = filepath.Join(t.TempDir(), "client.pem")
	if err := os.WriteFile(w.clientCert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: clientLeaf.Certificate[0]}), 0o644); err != nil {
		t.Fatal(err)
	}
	w.clientKey = filepath.Join(t.TempDir(), "client-key.pem")
	if err := os.WriteFile(w.clientKey, keyPEM(t, clientLeaf.PrivateKey.(crypto.Signer), false), 0o600); err != nil {
		t.Fatal(err)
	}
	clients := x509.NewCertPool()
	clients.AddCert(ca.cert)
	w.mtls = serveEcho(t, ecLeaf, clients)
	w.px = w.serveProxy(t)
	w.greet = serveGreeter(t, ecLeaf, "greeting\n", false)
	w.early = serveGreeter(t, ecLeaf, "HTTP/1.1 200 OK\r\nContent-Length: 5\r\n\r\nearly", true)
	w.cut = serveCut(t, ecLeaf)
	w.sink = serveSink(t, ecLeaf, &w.sunk)
	return w
}

func (w *tlsWorld) env() []string {
	var out []string
	for _, kv := range os.Environ() {
		name := strings.ToLower(strings.SplitN(kv, "=", 2)[0])
		if name == "http_proxy" || name == "https_proxy" || name == "no_proxy" || name == "ssl_cert_file" {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "SSL_CERT_FILE="+w.caFile)
}

func (w *tlsWorld) source(total time.Duration) string {
	return strings.NewReplacer(
		"@TOTAL@", strconv.Itoa(int(total/time.Second)),
		"@MAIN@", strconv.Itoa(w.main), "@RETRY@", strconv.Itoa(w.retry), "@RSA@", strconv.Itoa(w.rsa),
		"@ED@", strconv.Itoa(w.ed), "@BAD@", strconv.Itoa(w.bad), "@ECHO@", strconv.Itoa(w.echo), "@PROXY@", strconv.Itoa(w.px),
		"@MTLS@", strconv.Itoa(w.mtls), "@CLIENT_CERT@", w.clientCert, "@CLIENT_KEY@", w.clientKey, "@H2@", strconv.Itoa(w.h2),
		"@TLS12EC@", strconv.Itoa(w.tls12ec), "@TLS12RSA@", strconv.Itoa(w.tls12rsa), "@TLS12CHACHA@", strconv.Itoa(w.tls12chacha),
		"@GREET@", strconv.Itoa(w.greet), "@EARLY@", strconv.Itoa(w.early), "@CUT@", strconv.Itoa(w.cut), "@SINK@", strconv.Itoa(w.sink),
	).Replace(tlsClientSource)
}

const tlsClientSource = `import "std/filesystem";
import "std/fetch";
import "std/http";
import "std/string";
import "std/time";
import "std/tls";
import "std/tls/client";
import "std/tls/identity";
import "std/tls/verify";

function interop_get(url: string): fetch.Request {
  return fetch.get(url).with_timeouts(fetch.Timeouts { ...fetch.timeouts(), connect: time.duration_seconds(@TOTAL@), total: time.duration_seconds(@TOTAL@) });
}

// A file of 300000 bytes: more than four times the first window of an
// HTTP/2 stream.
function upload_file(): string {
  let path = "fern-tls-client-upload.bin";
  if let Ok(dir) = filesystem.make_temporary_directory("fern_tls_client") {
    path = dir + "/upload.bin";
  }
  let data: u8[] = [];
  for i in 0..300000 {
    data = data.append((i % 251) as u8);
  }
  if let Err(e) = write_file_bytes(path, data) {
    return "";
  }
  return path;
}

function show(label: string, r: Result[HttpResponse, fetch.FetchError]): () {
  match (r) {
    Ok(resp) => {
      print(label + ": " + resp.status.to_string() + " " + unsafe { string_from_bytes_unchecked(resp.body_bytes()) });
    },
    Err(e) => {
      print(label + ": error " + e.message());
    }
  }
}

function sized(label: string, r: Result[HttpResponse, fetch.FetchError]): () {
  match (r) {
    Ok(resp) => {
      print(label + ": " + resp.status.to_string() + " bytes=" + resp.body_bytes().len().to_string());
    },
    Err(e) => {
      print(label + ": error " + e.message());
    }
  }
}

// opened reads the body of a response a piece at a time.
function opened(label: string, r: Result[fetch.Reply, fetch.FetchError]): () {
  let Ok(reply) = r else {
    print(label + ": did not open");
    return;
  };
  let all: u8[] = [];
  while (true) {
    match (reply.next()) {
      Ok(Some(piece)) => {
        all = all.concat(piece);
      },
      Ok(None()) => {
        break;
      },
      Err(e) => {
        print(label + ": error " + e.message());
        return;
      }
    }
  }
  print(label + ": " + reply.status.to_string() + " " + unsafe { string_from_bytes_unchecked(all) });
}

// counted reads the body of a response a piece at a time, and prints the
// number of its bytes and of its pieces.
function counted(label: string, r: Result[fetch.Reply, fetch.FetchError]): () {
  let Ok(reply) = r else {
    print(label + ": did not open");
    return;
  };
  let bytes = 0;
  let pieces = 0;
  while (true) {
    match (reply.next()) {
      Ok(Some(piece)) => {
        bytes += piece.len();
        pieces += 1;
      },
      Ok(None()) => {
        break;
      },
      Err(e) => {
        print(label + ": error " + e.message());
        return;
      }
    }
  }
  print(label + ": " + reply.status.to_string() + " bytes=" + bytes.to_string() + " pieces>1=" + (pieces > 1).to_string());
}

// left opens a response, reads one piece of its body, and closes it.
function left(label: string, r: Result[fetch.Reply, fetch.FetchError]): () {
  let Ok(reply) = r else {
    print(label + ": did not open");
    return;
  };
  let first = reply.next();
  reply.close();
  let after = reply.next();
  print(label + ": " + reply.status.to_string() + " " + (if let Ok(Some(piece)) = first { piece.len() > 0 } else { false }).to_string() + " " + (if let Ok(None()) = after { true } else { false }).to_string());
}

function proxies(https_proxy: string): fetch.Policy {
  return fetch.Policy { public_only: false, proxies: fetch.proxies("", https_proxy, ""), roots: None, jar: None, allow: None };
}

// trusting is a policy with its own roots in place of the machine's.
function trusting(roots: verify.Roots): fetch.Policy {
  return fetch.Policy { ...proxies(""), roots: Some(roots) };
}

// socket runs one line through the echo server, then another on a session
// resumed from the ticket the first was issued.
function socket(roots: verify.Roots): string {
  let first: client.Config = client.config("localhost", roots).with_alpn(["fern-echo"]);
  match (connected(first)) {
    Ok(c) => {
      match (c.write("ping\n".bytes())) {
        Ok(sent) => {
          match (sent.read(time.duration_seconds(10 as i64))) {
            Ok(got) => {
              let _ = got.conn.close();
              let line: string = sent.session.alpn() + " " + unsafe { string_from_bytes_unchecked(got.data) }.trim();
              return line + " / " + resumed_line(first, got.conn.tickets);
            },
            Err(e) => {
              return "recv " + e.message();
            }
          }
        },
        Err(e) => {
          return "send " + e.message();
        }
      }
    },
    Err(e) => {
      return e.message();
    }
  }
  return "";
}

// connected is a handshake with the echo server.
function connected(cfg: client.Config): Result[client.Connection, tls.TlsError] {
  return client.connect("localhost", @ECHO@, cfg, time.duration_seconds(@TOTAL@ as i64));
}

// mtls echoes a line at the server requiring a client certificate, with
// the identity read from the files, and without one.
function mtls(roots: verify.Roots): string {
  let cfg: client.Config = client.config("localhost", roots).with_alpn(["fern-echo"]);
  let cert: string = "";
  let key: string = "";
  match (filesystem.read("@CLIENT_CERT@")) {
    Ok(t) => {
      cert = t;
    },
    Err(_) => {
      return "no cert file";
    }
  }
  match (filesystem.read("@CLIENT_KEY@")) {
    Ok(t) => {
      key = t;
    },
    Err(_) => {
      return "no key file";
    }
  }
  match (identity.from_pem(cert, key)) {
    Ok(id) => {
      return echoed(cfg.with_identity(id)) + " / " + echoed(cfg);
    },
    Err(e) => {
      return e.message();
    }
  }
  return "";
}

function echoed(cfg: client.Config): string {
  match (client.connect("localhost", @MTLS@, cfg, time.duration_seconds(@TOTAL@ as i64))) {
    Ok(c) => {
      match (c.write("hello\n".bytes())) {
        Ok(sent) => {
          match (sent.read(time.duration_seconds(10 as i64))) {
            Ok(got) => {
              let _ = got.conn.close();
              return unsafe { string_from_bytes_unchecked(got.data) }.trim();
            },
            Err(e) => {
              return "recv " + e.message();
            }
          }
        },
        Err(e) => {
          return "send " + e.message();
        }
      }
    },
    Err(e) => {
      return e.message();
    }
  }
  return "";
}

// resumed_line echoes a line on a session resumed from the first ticket.
function resumed_line(cfg: client.Config, tickets: client.Ticket[]): string {
  if (tickets.len() == 0) {
    return "no ticket";
  }
  match (connected(cfg.with_ticket(tickets[0]))) {
    Ok(c) => {
      let mode: string = "fresh";
      if (c.session.resumed()) {
        mode = "resumed";
      }
      match (c.write("again\n".bytes())) {
        Ok(sent) => {
          match (sent.read(time.duration_seconds(10 as i64))) {
            Ok(got) => {
              let _ = got.conn.close();
              return mode + " " + unsafe { string_from_bytes_unchecked(got.data) }.trim();
            },
            Err(e) => {
              return "recv " + e.message();
            }
          }
        },
        Err(e) => {
          return "send " + e.message();
        }
      }
    },
    Err(e) => {
      return e.message();
    }
  }
  return "";
}

// drained reads a connection to its end. It answers the data, then how the
// stream ended.
function drained(c: client.Connection): string {
  let conn = c;
  let text = "";
  while (true) {
    match (conn.read(time.duration_seconds(10 as i64))) {
      Ok(got) => {
        text = text + unsafe { string_from_bytes_unchecked(got.data) }.trim();
        if (got.ended) {
          let _ = got.conn.close();
          return text + " / ended";
        }
        if (got.data.len() == 0) {
          return text + " / nothing came";
        }
        conn = got.conn;
      },
      Err(e) => {
        let _ = conn.close();
        return text + " / " + e.message();
      }
    }
  }
  return text;
}

// sunk writes 256 KiB to a server that sends a line the client does not
// read, and finishes the connection.
function sunk(roots: verify.Roots): string {
  let data: u8[] = [];
  for i in 0..262144 {
    data = data.append((i % 251) as u8);
  }
  match (client.connect("localhost", @SINK@, client.config("localhost", roots), time.duration_seconds(@TOTAL@ as i64))) {
    Ok(conn) => {
      match (conn.write(data)) {
        Ok(after) => {
          return match (after.finish(time.duration_seconds(@TOTAL@ as i64))) {
            Ok(_) => "finished",
            Err(e) => "finish " + e.message(),
          };
        },
        Err(e) => {
          return "send " + e.message();
        }
      }
    },
    Err(e) => {
      return e.message();
    }
  }
  return "";
}

function tls13_only(roots: verify.Roots): string {
  let cfg = client.config("localhost", roots).without_tls12();
  match (client.connect("localhost", @TLS12EC@, cfg, time.duration_seconds(@TOTAL@ as i64))) {
    Err(e) => {
      return e.message();
    },
    Ok(c) => {
      let _ = c.close();
      return "connected";
    }
  }
  return "";
}

// greeted reads from a server that writes at once after its handshake.
function greeted(roots: verify.Roots): string {
  match (client.connect("localhost", @GREET@, client.config("localhost", roots), time.duration_seconds(@TOTAL@ as i64))) {
    Ok(c) => {
      return drained(c);
    },
    Err(e) => {
      return e.message();
    }
  }
  return "";
}

// cut reads from a server that closes with no close_notify.
function cut(roots: verify.Roots): string {
  match (client.connect("localhost", @CUT@, client.config("localhost", roots), time.duration_seconds(@TOTAL@ as i64))) {
    Ok(c) => {
      match (c.write("cut\n".bytes())) {
        Ok(sent) => {
          return drained(sent);
        },
        Err(e) => {
          return "send " + e.message();
        }
      }
    },
    Err(e) => {
      return e.message();
    }
  }
  return "";
}

function main(): i32 {
  let tr: fetch.Sockets = fetch.sockets();
  show("first", fetch.send_on(tr, interop_get("https://localhost:@MAIN@/a"), proxies("")));
  show("again", fetch.send_on(tr, interop_get("https://localhost:@MAIN@/b"), proxies("")));
  fetch.close_idle(tr);
  show("address", fetch.send(interop_get("https://127.0.0.1:@MAIN@/c")));
  show("retry", fetch.send(interop_get("https://localhost:@RETRY@/d")));
  show("rsa", fetch.send(interop_get("https://localhost:@RSA@/e")));
  show("ed25519", fetch.send(interop_get("https://localhost:@ED@/f")));
  show("tls12 ecdsa", fetch.send(interop_get("https://localhost:@TLS12EC@/m")));
  show("tls12 rsa pkcs1 p256", fetch.send(interop_get("https://localhost:@TLS12RSA@/n")));
  let kept: fetch.Sockets = fetch.sockets();
  show("tls12 chacha", fetch.send_on(kept, interop_get("https://localhost:@TLS12CHACHA@/o"), proxies("")));
  show("tls12 chacha again", fetch.send_on(kept, interop_get("https://localhost:@TLS12CHACHA@/p").with_body(BodyText("twelve")), proxies("")));
  fetch.close_idle(kept);
  show("untrusted", fetch.send(interop_get("https://localhost:@BAD@/")));
  show("wrongname", fetch.send(interop_get("https://127.0.0.1:@RSA@/")));
  show("tunnel", fetch.send_on(fetch.sockets(), interop_get("https://tls.test:@MAIN@/g"), proxies("http://127.0.0.1:@PROXY@")));
  let over_h2: fetch.Sockets = fetch.sockets();
  show("h2", fetch.send_on(over_h2, interop_get("https://localhost:@H2@/k").with_header("X-Fern", "yes"), proxies("")));
  show("h2 again", fetch.send_on(over_h2, interop_get("https://localhost:@H2@/l").with_body(BodyText("body-bytes")), proxies("")));
  show("h2 file", fetch.send_on(over_h2, interop_get("https://localhost:@H2@/m").with_body(BodyFile(upload_file())), proxies("")));
  opened("open over h2", fetch.open_on(over_h2, interop_get("https://localhost:@H2@/q"), proxies("")));
  counted("open big over h2", fetch.open_on(over_h2, interop_get("https://localhost:@H2@/big"), proxies("")));
  opened("open beside h2", fetch.open_on(over_h2, interop_get("https://localhost:@H2@/s").with_http1(), proxies("")));
  sized("h2 big", fetch.send_on(over_h2, interop_get("https://localhost:@H2@/big").with_limits(http.HttpLimits { ...http.limits(), body: 8000000 }), proxies("")));
  sized("h2 kept beside", fetch.send_on(over_h2, interop_get("https://localhost:@H2@/u"), proxies("")));
  show("h2 past the limit", fetch.send_on(fetch.sockets(), interop_get("https://localhost:@H2@/big").with_limits(http.HttpLimits { ...http.limits(), body: 200000 }), proxies("")));
  show("h2 kept", fetch.send_on(over_h2, interop_get("https://localhost:@H2@/r"), proxies("")));
  left("open left over h2", fetch.open_on(over_h2, interop_get("https://localhost:@H2@/big"), proxies("")));
  show("after left", fetch.send_on(over_h2, interop_get("https://localhost:@H2@/t"), proxies("")));
  fetch.close_idle(over_h2);
  match (verify.system_roots()) {
    Some(roots) => {
      print("TLS 1.3 only: " + tls13_only(roots));
      let held: fetch.Sockets = fetch.sockets();
      show("given", fetch.send_on(held, interop_get("https://localhost:@RSA@/h"), trusting(roots)));
      show("none", fetch.send_on(held, interop_get("https://localhost:@RSA@/i"), trusting(verify.roots([]))));
      show("given again", fetch.send_on(held, interop_get("https://localhost:@RSA@/j"), trusting(roots)));
      fetch.close_idle(held);
      print("socket: " + socket(roots));
      print("mtls: " + mtls(roots));
      print("greeted: " + greeted(roots));
      print("cut: " + cut(roots));
      print("sink: " + sunk(roots));
    },
    None => {
      print("socket: no roots");
    }
  }
  show("early body", fetch.send(interop_get("https://localhost:@EARLY@/early")));
  show("cut body", fetch.send(interop_get("https://localhost:@CUT@/cut")));
  show("clean body", fetch.send(interop_get("https://localhost:@CUT@/clean")));
  return 0;
}
`

func (w *tlsWorld) check(t *testing.T, got string, mainConns int64) {
	t.Helper()
	ok := func(path, curve string) string {
		return "200 " + path + " HTTP/1.1 http/1.1 " + curve
	}
	want := strings.Join([]string{
		"first: " + ok("/a", "X25519MLKEM768"),
		"again: " + ok("/b", "X25519MLKEM768"),
		"address: " + ok("/c", "X25519MLKEM768"),
		"retry: " + ok("/d", "X25519"),
		"rsa: " + ok("/e", "X25519MLKEM768"),
		"ed25519: " + ok("/f", "X25519MLKEM768"),
		"tls12 ecdsa: 200 /m TLS 1.2 TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256 http/1.1 X25519 body=0",
		"tls12 rsa pkcs1 p256: 200 /n TLS 1.2 TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384 http/1.1 CurveP256 body=0",
		"tls12 chacha: 200 /o TLS 1.2 TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256 http/1.1 X25519 body=0",
		"tls12 chacha again: 200 /p TLS 1.2 TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256 http/1.1 X25519 body=6",
		"untrusted: error TLS: the peer's certificate is not trusted: tls verify: no path from the certificate reaches a trusted root",
		"wrongname: error TLS: the peer's certificate is not trusted: tls verify: the certificate is not valid for 127.0.0.1",
		"tunnel: " + ok("/g", "X25519MLKEM768"),
		"h2: 200 /k HTTP/2.0 h2 body=0 x-fern=yes",
		"h2 again: 200 /l HTTP/2.0 h2 body=10 x-fern=-",
		"h2 file: 200 /m HTTP/2.0 h2 body=300000 x-fern=-",
		"open over h2: 200 /q HTTP/2.0 h2 body=0 x-fern=-",
		fmt.Sprintf("open big over h2: 200 bytes=%d pieces>1=true", w.big),
		"open beside h2: 200 /s HTTP/1.1 http/1.1 body=0 x-fern=-",
		fmt.Sprintf("h2 big: 200 bytes=%d", w.big),
		"h2 kept beside: 200 bytes=30",
		"h2 past the limit: error response body past its limit",
		"h2 kept: 200 /r HTTP/2.0 h2 body=0 x-fern=-",
		"open left over h2: 200 true true",
		"after left: 200 /t HTTP/1.1 http/1.1 body=0 x-fern=-",
		"TLS 1.3 only: tls handshake: the peer sent alert 70",
		"given: " + ok("/h", "X25519MLKEM768"),
		"none: error TLS: the peer's certificate is not trusted: tls verify: no path from the certificate reaches a trusted root",
		"given again: " + ok("/j", "X25519MLKEM768"),
		"socket: fern-echo echo ping / resumed resumed-echo again",
		"mtls: echo fern-client hello / recv tls handshake: the peer sent alert 116",
		"greeted: greeting / ended",
		"cut: partial / the peer closed the connection with no close_notify",
		"sink: finished",
		"early body: 200 early",
		"cut body: error TLS: the peer closed the connection with no close_notify",
		"clean body: 200 partial",
	}, "\n") + "\n"
	if got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
	if mainConns != 3 {
		t.Errorf("the main server took %d connections, want 3", mainConns)
	}
	if n := w.sunk.Swap(0); n != 262144 {
		t.Errorf("the sink server read %d bytes, want 262144", n)
	}
	// One for HTTP/2, one for the request past its limit, and one for the
	// request for HTTP/1.1. The request after
	// the response that the client closed takes the idle HTTP/1.1 connection.
	if n := w.h2Conns.Swap(0); n != 3 {
		t.Errorf("the HTTP/2 server took %d connections, want 3", n)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if want := []string{"CONNECT tls.test:" + strconv.Itoa(w.main) + " HTTP/1.1"}; strings.Join(w.tunnels, "|") != strings.Join(want, "|") {
		t.Errorf("tunnels asked for: %q, want %q", w.tunnels, want)
	}
	w.tunnels = nil
}

func serveTLS(t *testing.T, cert tls.Certificate, curves []tls.CurveID, state func(net.Conn, http.ConnState)) int {
	t.Helper()
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(rw, "%s %s %s %s", r.URL.Path, r.Proto, r.TLS.NegotiatedProtocol, r.TLS.CurveID)
	}))
	s.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13, CurvePreferences: curves, NextProtos: []string{"http/1.1"}}
	s.Config.ConnState = state
	s.StartTLS()
	t.Cleanup(s.Close)
	return s.Listener.Addr().(*net.TCPAddr).Port
}

// serveTLS12 is a server that speaks only TLS 1.2, with one cipher suite.
func serveTLS12(t *testing.T, cert tls.Certificate, suite uint16, curves []tls.CurveID) int {
	t.Helper()
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fmt.Fprintf(rw, "%s %s %s %s %s body=%d", r.URL.Path, tls.VersionName(r.TLS.Version), tls.CipherSuiteName(r.TLS.CipherSuite), r.TLS.NegotiatedProtocol, r.TLS.CurveID, len(body))
	}))
	s.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MaxVersion: tls.VersionTLS12, CipherSuites: []uint16{suite}, CurvePreferences: curves, NextProtos: []string{"http/1.1"}}
	s.StartTLS()
	t.Cleanup(s.Close)
	return s.Listener.Addr().(*net.TCPAddr).Port
}

func serveTLSH2(t *testing.T, cert tls.Certificate, big int, state func(net.Conn, http.ConnState)) int {
	t.Helper()
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fern := r.Header.Get("X-Fern")
		if fern == "" {
			fern = "-"
		}
		if r.URL.Path == "/big" {
			rw.Write(bytes.Repeat([]byte{'b'}, big))
			return
		}
		fmt.Fprintf(rw, "%s %s %s body=%d x-fern=%s", r.URL.Path, r.Proto, r.TLS.NegotiatedProtocol, len(body), fern)
	}))
	s.EnableHTTP2 = true
	s.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13, NextProtos: []string{"h2", "http/1.1"}}
	s.Config.ConnState = state
	s.StartTLS()
	t.Cleanup(s.Close)
	return s.Listener.Addr().(*net.TCPAddr).Port
}

func serveEcho(t *testing.T, cert tls.Certificate, clients *x509.CertPool) int {
	t.Helper()
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13, NextProtos: []string{"fern-echo"}}
	if clients != nil {
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
		cfg.ClientCAs = clients
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(time.Minute))
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					st := c.(*tls.Conn).ConnectionState()
					echo := "echo "
					if st.DidResume {
						echo = "resumed-echo "
					}
					if len(st.PeerCertificates) > 0 {
						echo += st.PeerCertificates[0].Subject.CommonName + " "
					}
					_, _ = io.WriteString(c, echo+line)
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// serveGreeter is a TLS 1.2 server that writes `text` at once after its
// handshake, then closes with a close_notify. With awaitRequest it reads
// one HTTP request head before the close.
func serveGreeter(t *testing.T, cert tls.Certificate, text string, awaitRequest bool) int {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MaxVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(4 * time.Minute))
				if c.(*tls.Conn).Handshake() != nil {
					return
				}
				_, _ = io.WriteString(c, text)
				r := bufio.NewReader(c)
				for awaitRequest {
					if h, err := r.ReadString('\n'); err != nil || h == "\r\n" {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// serveCut answers one line or one HTTP request, then closes. A request
// that names "cut" gets no close_notify before the TCP close.
// serveSink sends a line that no client reads, waits, and then counts the
// bytes that it reads to the end of the stream. A client that closes its
// socket with the line unread resets the stream, and bytes are lost.
func serveSink(t *testing.T, cert tls.Certificate, total *atomic.Int64) int {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(4 * time.Minute))
				if c.(*tls.Conn).Handshake() != nil {
					return
				}
				_, _ = io.WriteString(c, "unread\n")
				time.Sleep(500 * time.Millisecond)
				n, _ := io.Copy(io.Discard, c)
				total.Store(n)
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func serveCut(t *testing.T, cert tls.Certificate) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	go func() {
		for {
			raw, err := ln.Accept()
			if err != nil {
				return
			}
			go answerCut(raw, tls.Server(raw, cfg))
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func answerCut(raw net.Conn, c *tls.Conn) {
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(time.Minute))
	r := bufio.NewReader(c)
	first, err := r.ReadString('\n')
	if err != nil {
		return
	}
	answer := "partial\n"
	if strings.HasPrefix(first, "GET ") {
		answer = "HTTP/1.1 200 OK\r\n\r\npartial"
		for {
			h, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if h == "\r\n" {
				break
			}
		}
	}
	_, _ = io.WriteString(c, answer)
	if !strings.Contains(first, "cut") {
		_ = c.Close()
	}
}

func (w *tlsWorld) serveProxy(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go w.tunnel(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func (w *tlsWorld) tunnel(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	line, err := r.ReadString('\n')
	if err != nil {
		return
	}
	for {
		h, err := r.ReadString('\n')
		if err != nil {
			return
		}
		if h == "\r\n" {
			break
		}
	}
	line = strings.TrimRight(line, "\r\n")
	w.mu.Lock()
	w.tunnels = append(w.tunnels, line)
	w.mu.Unlock()
	parts := strings.Split(line, " ")
	if len(parts) != 3 || parts[0] != "CONNECT" {
		_, _ = io.WriteString(c, "HTTP/1.1 400 Bad Request\r\n\r\n")
		return
	}
	_, port, _ := net.SplitHostPort(parts[1])
	up, err := net.Dial("tcp", "127.0.0.1:"+port)
	if err != nil {
		_, _ = io.WriteString(c, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		return
	}
	defer up.Close()
	_, _ = io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n")
	go func() { _, _ = io.Copy(up, r) }()
	_, _ = io.Copy(c, up)
}

type testCA struct {
	cert *x509.Certificate
	key  crypto.Signer
	pem  []byte
}

func mustKey(t *testing.T, kind string) crypto.Signer {
	t.Helper()
	var k crypto.Signer
	var err error
	switch kind {
	case "p256":
		k, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case "p384":
		k, err = ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	case "rsa":
		k, err = rsa.GenerateKey(rand.Reader, 2048)
	case "ed25519":
		_, k, err = ed25519.GenerateKey(rand.Reader)
	}
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func newTestCA(t *testing.T, key crypto.Signer, name string) *testCA {
	t.Helper()
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &testCA{cert: cert, key: key, pem: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}

func (ca *testCA) clientLeaf(t *testing.T, key crypto.Signer, name string) tls.Certificate {
	t.Helper()
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, key.Public(), ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func (ca *testCA) leaf(t *testing.T, key crypto.Signer, names []string, withIP bool) tls.Certificate {
	t.Helper()
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: names[0]},
		DNSNames:     names,
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if withIP {
		tmpl.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1)}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, key.Public(), ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
