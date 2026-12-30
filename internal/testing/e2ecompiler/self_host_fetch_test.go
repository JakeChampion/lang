package e2ecompiler

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

type tarEntry struct {
	name, body string
	typeflag   byte
	pax        map[string]string
}

func tarGz(t *testing.T, entries []tarEntry) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), Typeflag: tar.TypeReg, PAXRecords: e.pax}
		switch e.typeflag {
		case tar.TypeDir:
			h.Typeflag, h.Size, h.Mode = tar.TypeDir, 0, 0o755
		case tar.TypeXGlobalHeader:
			h = &tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: e.pax}
		case tar.TypeSymlink:
			h.Typeflag, h.Size, h.Linkname = tar.TypeSymlink, 0, e.body
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), sha256Ref(buf.Bytes())
}

func sha256Ref(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func serve(t *testing.T, body []byte) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

type fetchEnv struct {
	dir, cache string
	t          *testing.T
	env        []string // more settings for a run of census
}

// census runs the shipped compiler that has the leak census. The run must
// exit with code, and it must free each allocation.
func (e fetchEnv) census(code int, args ...string) string {
	e.t.Helper()
	cmd := exec.Command(e2eharness.ShippedFernCensus(e.t), args...)
	cmd.Dir = e.dir
	cmd.Env = append(e2eharness.ChildEnv("FERN_CACHE_DIR="+e.cache), e.env...)
	return compilerCensus(e.t, cmd, code)
}

func newFetchEnv(t *testing.T, files map[string]string) fetchEnv {
	t.Helper()
	e := fetchEnv{dir: t.TempDir(), cache: t.TempDir(), t: t}
	for name, src := range files {
		p := filepath.Join(e.dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func (e fetchEnv) run(args ...string) (string, int) {
	e.t.Helper()
	if args[0] == "-run" {
		args = append([]string{"-run", "-target", e2eharness.HostSelfHostTarget()}, args[1:]...)
	}
	cmd := exec.Command(e2eharness.ShippedFern(e.t), args...)
	cmd.Dir = e.dir
	cmd.Env = append(os.Environ(), "FERN_CACHE_DIR="+e.cache)
	out, _ := cmd.CombinedOutput()
	return string(out), cmd.ProcessState.ExitCode()
}

// oversizedArchive is helperArchive with the size field of its second entry
// set to 2^31-1, far past the end of the archive.
func oversizedArchive(t *testing.T) []byte {
	t.Helper()
	packed, _ := helperArchive(t)
	zr, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	if _, err := raw.ReadFrom(zr); err != nil {
		t.Fatal(err)
	}
	b := raw.Bytes()
	header := b[1024:1536]
	copy(header[124:136], "17777777777\x00")
	copy(header[148:156], "        ")
	sum := 0
	for _, c := range header {
		sum += int(c)
	}
	copy(header[148:156], []byte{byte('0' + sum>>15&7), byte('0' + sum>>12&7), byte('0' + sum>>9&7), byte('0' + sum>>6&7), byte('0' + sum>>3&7), byte('0' + sum&7), 0, ' '})
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	if _, err := gz.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func helperArchive(t *testing.T, extra ...tarEntry) ([]byte, string) {
	return tarGz(t, append(extra,
		tarEntry{name: "helper/fern.toml", body: "[package]\nname = \"helper\"\n"},
		tarEntry{name: "helper/lib.fern", body: "pub function nine(): i32 { return 9; }\n"},
	))
}

const helperMain = "import \"helper\";\nfunction main(): i32 { return helper.nine(); }\n"

func TestShippedFernFetch(t *testing.T) {
	archive, hash := helperArchive(t, tarEntry{typeflag: tar.TypeXGlobalHeader, pax: map[string]string{"comment": "0123abcd"}})
	url := serve(t, archive) + "/helper.tar.gz"
	e := newFetchEnv(t, map[string]string{
		"fern.toml": "[package]\nname = \"app\"\n[dependencies]\nhelper = { url = \"" + url + "\", hash = \"" + hash + "\" }\n",
		"main.fern": helperMain,
	})
	if out, code := e.run("-run", "main.fern"); code == 0 || !strings.Contains(out, "is not in the package store — run `fern -fetch") {
		t.Fatalf("before fetching: exit %d\n%s", code, out)
	}
	if out, code := e.run("-fetch"); code != 0 || out != "fern: -fetch: fetching helper ("+url+")\nfern: -fetch: 1 downloaded, 2 package(s) checked\n" {
		t.Fatalf("-fetch: exit %d\n%s", code, out)
	}
	store := filepath.Join(e.cache, "pkgs", strings.TrimPrefix(hash, "sha256:"))
	if _, err := os.Stat(filepath.Join(store, "lib.fern")); err != nil {
		t.Fatalf("the archive's one top-level directory was not unpacked as the package: %v", err)
	}
	if out, code := e.run("-run", "main.fern"); code != 9 {
		t.Fatalf("after fetching: exit %d\n%s", code, out)
	}
	if out, code := e.run("-fetch", e.dir); code != 0 || out != "fern: -fetch: 0 downloaded, 2 package(s) checked\n" {
		t.Errorf("second -fetch: exit %d\n%s", code, out)
	}
}

func TestShippedFernFetchRefusals(t *testing.T) {
	good, _ := helperArchive(t)
	_, other := helperArchive(t, tarEntry{name: "helper/extra.fern", body: "\n"})
	escaping, escHash := helperArchive(t, tarEntry{name: "../evil.fern", body: "x"})
	linked, linkHash := helperArchive(t, tarEntry{name: "helper/link", body: "/etc/passwd", typeflag: tar.TypeSymlink})
	plain := []byte("not an archive\n")
	cut := good[:len(good)/2]
	oversized := oversizedArchive(t)
	for _, c := range []struct {
		name, hash, want string
		body             []byte
	}{
		{"hash-mismatch", other, "hash mismatch — manifest declares " + other, good},
		{"escaping-entry", escHash, `archive entry "../evil.fern" escapes the package directory`, escaping},
		{"symlink", linkHash, `archive entry "helper/link" has unsupported type 50 (only files and directories)`, linked},
		{"not-gzip", sha256Ref(plain), "cannot gunzip the archive: unsupported compressed data: not gzip", plain},
		{"truncated", sha256Ref(cut), "cannot gunzip the archive: the compressed data ends early", cut},
		{"entry-size-past-the-archive", sha256Ref(oversized), "reading tar: truncated archive", oversized},
	} {
		t.Run(c.name, func(t *testing.T) {
			url := serve(t, c.body)
			e := newFetchEnv(t, map[string]string{
				"fern.toml": "[package]\nname = \"app\"\n[dependencies]\nhelper = { url = \"" + url + "\", hash = \"" + c.hash + "\" }\n",
			})
			if out, code := e.run("-fetch"); code != 1 || !strings.Contains(out, c.want) {
				t.Errorf("exit %d\n%s", code, out)
			}
			if entries, _ := os.ReadDir(filepath.Join(e.cache, "pkgs")); len(entries) != 0 {
				t.Errorf("the store holds %d entries after a refusal", len(entries))
			}
		})
	}
}

func TestShippedFernFetchFlatArchive(t *testing.T) {
	longName := strings.Repeat("a", 104) + ".txt"
	archive, hash := tarGz(t, []tarEntry{
		{name: "fern.toml", body: "[package]\nname = \"helper\"\n"},
		{name: "lib.fern", body: "pub function nine(): i32 { return 9; }\n"},
		{name: longName, body: "PAX path\n"},
		{name: "sub/", typeflag: tar.TypeDir},
		{name: "sub/more.fern", body: "\n"},
	})
	e := newFetchEnv(t, map[string]string{
		"fern.toml": "[package]\nname = \"app\"\n[dependencies]\nhelper = { url = \"" + serve(t, archive) + "\", hash = \"" + hash + "\" }\n",
		"main.fern": helperMain,
	})
	if out, code := e.run("-fetch"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	path := filepath.Join(e.cache, "pkgs", strings.TrimPrefix(hash, "sha256:"), longName)
	if body, err := os.ReadFile(path); err != nil || string(body) != "PAX path\n" {
		t.Fatalf("long PAX filename: body %q, error %v", body, err)
	}
	if out, code := e.run("-run", "main.fern"); code != 9 {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestShippedFernAddURL(t *testing.T) {
	archive, hash := helperArchive(t)
	url := serve(t, archive) + "/helper.tar.gz"
	e := newFetchEnv(t, map[string]string{
		"fern.toml": "[package]\nname = \"app\"\n",
		"main.fern": helperMain,
	})
	if out, code := e.run("-add", "helper", "url:"+url); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	got, _ := os.ReadFile(filepath.Join(e.dir, "fern.toml"))
	if want := "helper = { url = \"" + url + "\", hash = \"" + hash + "\" }"; !strings.Contains(string(got), want) {
		t.Errorf("fern.toml lacks %q:\n%s", want, got)
	}
	if out, code := e.run("-run", "main.fern"); code != 9 {
		t.Errorf("exit %d\n%s", code, out)
	}
	if out, code := e.run("-add", "other", "url:ftp://example.com/x.tar.gz"); code != 1 || !strings.Contains(out, "add: url must be http(s)") {
		t.Errorf("a non-http url: exit %d\n%s", code, out)
	}
}

func TestShippedFernResolveURL(t *testing.T) {
	archive, hash := helperArchive(t)
	url := serve(t, archive) + "/helper-1.0.0.tar.gz"
	e := newFetchEnv(t, map[string]string{
		"fern.toml":  "[package]\nname = \"app\"\nindex = \"index.toml\"\n[dependencies]\nhelper = \"1.0.0\"\n",
		"index.toml": "[helper]\n\"1.0.0\" = { url = \"" + url + "\", hash = \"" + hash + "\" }\n",
		"main.fern":  helperMain,
	})
	if out, code := e.run("-resolve"); code != 0 {
		t.Fatalf("-resolve: exit %d\n%s", code, out)
	}
	lock, _ := os.ReadFile(filepath.Join(e.dir, "fern.lock"))
	if !strings.Contains(string(lock), "url = \""+url+"\"\nhash = \""+hash+"\"") {
		t.Errorf("fern.lock:\n%s", lock)
	}
	if out, code := e.run("-run", "main.fern"); code != 9 {
		t.Fatalf("after -resolve: exit %d\n%s", code, out)
	}
	if err := os.RemoveAll(filepath.Join(e.cache, "pkgs")); err != nil {
		t.Fatal(err)
	}
	if out, code := e.run("-fetch"); code != 0 || !strings.Contains(out, "fetching helper@1.0.0 ("+url+")\n") {
		t.Errorf("-fetch from the lock: exit %d\n%s", code, out)
	}
	if out, code := e.run("-run", "main.fern"); code != 9 {
		t.Errorf("after -fetch: exit %d\n%s", code, out)
	}
}

func TestShippedFernPackageDownloadsFreeWhatTheyAllocate(t *testing.T) {
	archive, hash := helperArchive(t)
	base := serve(t, archive)
	manifest := func(url, hash string) map[string]string {
		return map[string]string{
			"fern.toml": "[package]\nname = \"app\"\n[dependencies]\nhelper = { url = \"" + url + "\", hash = \"" + hash + "\" }\n",
			"main.fern": helperMain,
		}
	}

	t.Run("fetch", func(t *testing.T) {
		e := newFetchEnv(t, manifest(base+"/helper.tar.gz", hash))
		if out := e.census(0, "-fetch"); !strings.Contains(out, "1 downloaded, 2 package(s) checked") {
			t.Errorf("first -fetch:\n%s", out)
		}
		if out := e.census(0, "-fetch"); !strings.Contains(out, "0 downloaded, 2 package(s) checked") {
			t.Errorf("second -fetch:\n%s", out)
		}
	})
	t.Run("add", func(t *testing.T) {
		e := newFetchEnv(t, map[string]string{"fern.toml": "[package]\nname = \"app\"\n", "main.fern": helperMain})
		if out := e.census(0, "-add", "helper", "url:"+base+"/helper.tar.gz"); !strings.Contains(out, hash) {
			t.Errorf("-add:\n%s", out)
		}
		if out := e.census(1, "-add", "other", "url:ftp://example.com/x.tar.gz"); !strings.Contains(out, "add: url must be http(s)") {
			t.Errorf("-add of a url that is not http:\n%s", out)
		}
	})
	t.Run("resolve", func(t *testing.T) {
		url := base + "/helper-1.0.0.tar.gz"
		e := newFetchEnv(t, map[string]string{
			"fern.toml":  "[package]\nname = \"app\"\nindex = \"index.toml\"\n[dependencies]\nhelper = \"1.0.0\"\n",
			"index.toml": "[helper]\n\"1.0.0\" = { url = \"" + url + "\", hash = \"" + hash + "\" }\n",
			"main.fern":  helperMain,
		})
		if out := e.census(0, "-resolve"); !strings.Contains(out, "1 package(s) pinned") {
			t.Errorf("-resolve:\n%s", out)
		}
		if err := os.RemoveAll(filepath.Join(e.cache, "pkgs")); err != nil {
			t.Fatal(err)
		}
		if out := e.census(0, "-fetch"); !strings.Contains(out, "fetching helper@1.0.0 ("+url+")") {
			t.Errorf("-fetch from the lock:\n%s", out)
		}
		absent := newFetchEnv(t, map[string]string{
			"fern.toml":  "[package]\nname = \"app\"\nindex = \"index.toml\"\n[dependencies]\nhelper = \"2.0.0\"\n",
			"index.toml": "[helper]\n\"1.0.0\" = { url = \"" + url + "\", hash = \"" + hash + "\" }\n",
		})
		if out := absent.census(1, "-resolve"); !strings.Contains(out, "has no version 2.0.0 in the index") {
			t.Errorf("-resolve of a version that the index does not have:\n%s", out)
		}
		if err := os.Remove(filepath.Join(absent.dir, "index.toml")); err != nil {
			t.Fatal(err)
		}
		if out := absent.census(1, "-resolve"); !strings.Contains(out, "index.toml: cannot read") {
			t.Errorf("-resolve without its index:\n%s", out)
		}
	})

	_, other := helperArchive(t, tarEntry{name: "helper/extra.fern", body: "\n"})
	escaping, escHash := helperArchive(t, tarEntry{name: "../evil.fern", body: "x"})
	linked, linkHash := helperArchive(t, tarEntry{name: "helper/link", body: "/etc/passwd", typeflag: tar.TypeSymlink})
	plain := []byte("not an archive\n")
	cut := archive[:len(archive)/2]
	absent := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(absent.Close)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	for _, c := range []struct{ name, url, hash, want string }{
		{"hash mismatch", base, other, "hash mismatch"},
		{"escaping entry", serve(t, escaping), escHash, "escapes the package directory"},
		{"symlink", serve(t, linked), linkHash, "has unsupported type 50"},
		{"not gzip", serve(t, plain), sha256Ref(plain), "cannot gunzip the archive"},
		{"truncated", serve(t, cut), sha256Ref(cut), "the compressed data ends early"},
		{"status 404", absent.URL, hash, "HTTP 404"},
		{"no server", closed.URL, hash, "connect: "},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			e := newFetchEnv(t, manifest(c.url, c.hash))
			if out := e.census(1, "-fetch"); !strings.Contains(out, c.want) {
				t.Errorf("output has no %q:\n%s", c.want, out)
			}
		})
	}
}

func TestShippedFernTLSAndProxyDownloadsFreeWhatTheyAllocate(t *testing.T) {
	archive, hash := helperArchive(t)
	manifest := func(url string) map[string]string {
		return map[string]string{
			"fern.toml": "[package]\nname = \"app\"\n[dependencies]\nhelper = { url = \"" + url + "\", hash = \"" + hash + "\" }\n",
		}
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(archive) })

	secure := httptest.NewTLSServer(handler)
	t.Cleanup(secure.Close)
	roots := filepath.Join(t.TempDir(), "roots.pem")
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: secure.Certificate().Raw})
	if err := os.WriteFile(roots, cert, 0o644); err != nil {
		t.Fatal(err)
	}
	direct := []string{"no_proxy=127.0.0.1", "NO_PROXY=127.0.0.1"}
	t.Run("TLS", func(t *testing.T) {
		e := newFetchEnv(t, manifest(secure.URL+"/helper.tar.gz"))
		e.env = append(direct, "SSL_CERT_FILE="+roots)
		if out := e.census(0, "-fetch"); !strings.Contains(out, "1 downloaded, 2 package(s) checked") {
			t.Errorf("-fetch through TLS:\n%s", out)
		}
	})
	t.Run("TLS_without_trust", func(t *testing.T) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "another root"},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		wrong := filepath.Join(t.TempDir(), "wrong.pem")
		if err := os.WriteFile(wrong, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
			t.Fatal(err)
		}
		e := newFetchEnv(t, manifest(secure.URL+"/helper.tar.gz"))
		e.env = append(direct, "SSL_CERT_FILE="+wrong)
		if out := e.census(1, "-fetch"); !strings.Contains(out, "fetch "+secure.URL+"/helper.tar.gz: TLS") {
			t.Errorf("-fetch from a server without trust:\n%s", out)
		}
	})

	var through atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		through.Add(1)
		if r.URL.Host != "origin.invalid" {
			http.Error(w, "the proxy does not know "+r.URL.Host, http.StatusBadGateway)
			return
		}
		w.Write(archive)
	}))
	t.Cleanup(proxy.Close)
	viaProxy := []string{"http_proxy=" + proxy.URL, "no_proxy=", "NO_PROXY="}
	t.Run("proxy", func(t *testing.T) {
		e := newFetchEnv(t, manifest("http://origin.invalid/helper.tar.gz"))
		e.env = viaProxy
		if out := e.census(0, "-fetch"); !strings.Contains(out, "1 downloaded, 2 package(s) checked") || through.Load() != 1 {
			t.Errorf("-fetch through a proxy, which got %d requests:\n%s", through.Load(), out)
		}
	})
	t.Run("proxy_refusal", func(t *testing.T) {
		e := newFetchEnv(t, manifest("http://other.invalid/helper.tar.gz"))
		e.env = viaProxy
		if out := e.census(1, "-fetch"); !strings.Contains(out, "HTTP 502") {
			t.Errorf("-fetch of a host that the proxy refuses:\n%s", out)
		}
	})
}

func TestSelfHostCLIFetchNeedsTheShippedFern(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fern.toml"), []byte("[package]\nname = \"app\"\n[dependencies]\nhelper = { url = \"http://127.0.0.1:1/x.tar.gz\", hash = \"sha256:"+strings.Repeat("0", 64)+"\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-fetch", dir)
	cmd.Env = append(os.Environ(), "FERN_CACHE_DIR="+t.TempDir())
	out, _ := cmd.CombinedOutput()
	if cmd.ProcessState.ExitCode() != 1 || !strings.Contains(string(out), "needs the shipped `fern`; this build has no HTTP client") {
		t.Errorf("exit %d\n%s", cmd.ProcessState.ExitCode(), out)
	}
}
