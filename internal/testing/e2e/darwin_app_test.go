package e2e

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const appSrc = `function main(): i32 {
  print("hello from the bundle");
  return 0;
}
`

// The extensions that mark the leaf of a Developer ID Application
// certificate and of an Apple Development certificate.
var (
	developerIDLeaf = asn1.ObjectIdentifier{1, 2, 840, 113635, 100, 6, 1, 13}
	developmentLeaf = asn1.ObjectIdentifier{1, 2, 840, 113635, 100, 6, 1, 12}
)

// writeIdentity writes a self-signed certificate and its PKCS#8 key as PEM
// files in dir, and gives their paths and the DER of the certificate.
func writeIdentity(t *testing.T, dir, name string, key crypto.Signer, subject pkix.Name, ext asn1.ObjectIdentifier) (string, string, []byte) {
	t.Helper()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      subject,
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
	}
	if ext != nil {
		tmpl.ExtraExtensions = []pkix.Extension{{Id: ext, Value: []byte{5, 0}}}
	}
	cert, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, name+".pem")
	keyPath := filepath.Join(dir, name+".key")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert}), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certPath, keyPath, cert
}

func buildApp(t *testing.T, dir, src string, flags ...string) string {
	t.Helper()
	out := filepath.Join(dir, "Hi.app")
	args := append([]string{"-app", out}, flags...)
	cmd := exec.Command(e2eharness.SelfHostCLI(t), append(args, src, e2eharness.SelfHostStdlibRoot(t))...)
	cmd.Env = e2eharness.ChildEnv()
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern -app %v: %v\n%s", flags, err, b)
	}
	return out
}

func codesign(t *testing.T, args ...string) string {
	t.Helper()
	b, err := exec.Command("codesign", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("codesign %v: %v\n%s", args, err, b)
	}
	return string(b)
}

// The designated requirement that codesign reads from the bundle. codesign
// marks the requirement that it makes for an ad hoc signature with "# ".
func designated(t *testing.T, app string) string {
	t.Helper()
	for _, line := range strings.Split(codesign(t, "-d", "-r-", app), "\n") {
		line = strings.TrimPrefix(line, "# ")
		if strings.HasPrefix(line, "designated => ") {
			return strings.TrimPrefix(line, "designated => ")
		}
	}
	t.Fatalf("codesign shows no designated requirement for %s", app)
	return ""
}

// fern -app writes a bundle with its Info.plist, its resources and their
// seal, and signs the executable ad hoc or with a certificate. codesign
// accepts each signature, and the designated requirement of a certificate
// stays the same across builds.
func TestArm64DarwinAppBundle(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "hi.fern")
	if err := os.WriteFile(src, []byte(appSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "greeting.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := buildApp(t, dir, src, "-app-agent", "-app-local-network", "Find the phone & the TV.", "-app-resource", filepath.Join(dir, "greeting.txt"))
	info, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<key>CFBundleExecutable</key>\n\t<string>hi</string>", "<key>CFBundleIdentifier</key>\n\t<string>dev.fern.hi</string>", "<key>LSUIElement</key>\n\t<true/>", "<string>Find the phone &amp; the TV.</string>"} {
		if !strings.Contains(string(info), want) {
			t.Errorf("Info.plist has no %q:\n%s", want, info)
		}
	}
	for _, f := range []string{"MacOS/hi", "Resources/greeting.txt", "_CodeSignature/CodeResources"} {
		if _, err := os.Stat(filepath.Join(app, "Contents", f)); err != nil {
			t.Errorf("the bundle has no Contents/%s: %v", f, err)
		}
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Logf("structural check only: %s/%s has no codesign", runtime.GOOS, runtime.GOARCH)
		return
	}
	codesign(t, "--verify", "--strict", "--deep", app)
	if out, err := exec.Command(filepath.Join(app, "Contents", "MacOS", "hi")).Output(); err != nil || string(out) != "hello from the bundle\n" {
		t.Fatalf("run: %v, %q", err, out)
	}
	if dr := designated(t, app); !strings.HasPrefix(dr, "cdhash H\"") {
		t.Errorf("the ad hoc signature has the requirement %q, want its cdhash", dr)
	}

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		name string
		key  crypto.Signer
	}{{"rsa", rsaKey}, {"ecdsa", ecKey}} {
		cert, key, der := writeIdentity(t, dir, k.name, k.key, pkix.Name{CommonName: "Fern Test " + k.name}, nil)
		flags := []string{"-app-cert", cert, "-app-key", key, "-app-hardened", "-app-entitlement", "com.apple.security.network.client,com.apple.security.network.server", "-app-resource", filepath.Join(dir, "greeting.txt")}
		app = buildApp(t, dir, src, flags...)
		codesign(t, "--verify", "--strict", "--deep", app)
		sum := sha1.Sum(der)
		want := `identifier "dev.fern.hi" and certificate leaf = H"` + hex.EncodeToString(sum[:]) + `"`
		if dr := designated(t, app); dr != want {
			t.Errorf("%s: the designated requirement is %q, want %q", k.name, dr, want)
		}
		details := codesign(t, "-d", "-vvv", "--entitlements", "-", app)
		for _, w := range []string{"flags=0x10000(runtime)", "Authority=Fern Test " + k.name, "com.apple.security.network.client", "com.apple.security.network.server", "Sealed Resources version=2 rules=13 files=1"} {
			if !strings.Contains(details, w) {
				t.Errorf("%s: codesign -d shows no %q:\n%s", k.name, w, details)
			}
		}
		if out, err := exec.Command(filepath.Join(app, "Contents", "MacOS", "hi")).Output(); err != nil || string(out) != "hello from the bundle\n" {
			t.Fatalf("%s: run: %v, %q", k.name, err, out)
		}
		app = buildApp(t, dir, src, flags...)
		if dr := designated(t, app); dr != want {
			t.Errorf("%s: after a rebuild the designated requirement is %q, want %q", k.name, dr, want)
		}
	}

	// A certificate from Apple gives the requirement that codesign makes for
	// it, on the Apple anchor and the fields that stay the same when Apple
	// issues the certificate again. These certificates only carry the
	// fields, so codesign reads the requirement but cannot verify it.
	for _, c := range []struct {
		name, cn string
		ext      asn1.ObjectIdentifier
		want     string
	}{
		{"developer-id", "Developer ID Application: Fern Test (ABCDE12345)", developerIDLeaf,
			`identifier "dev.fern.hi" and anchor apple generic and certificate 1[field.1.2.840.113635.100.6.2.6] /* exists */ and certificate leaf[field.1.2.840.113635.100.6.1.13] /* exists */ and certificate leaf[subject.OU] = ABCDE12345`},
		{"development", "Apple Development: Fern Test (QWERTY9876)", developmentLeaf,
			`identifier "dev.fern.hi" and anchor apple generic and certificate leaf[subject.CN] = "Apple Development: Fern Test (QWERTY9876)" and certificate 1[field.1.2.840.113635.100.6.2.1] /* exists */`},
	} {
		cert, key, _ := writeIdentity(t, dir, c.name, ecKey, pkix.Name{CommonName: c.cn, OrganizationalUnit: []string{"ABCDE12345"}, Organization: []string{"Fern Test"}}, c.ext)
		app = buildApp(t, dir, src, "-app-cert", cert, "-app-key", key)
		if dr := designated(t, app); dr != c.want {
			t.Errorf("%s: the designated requirement is %q, want %q", c.name, dr, c.want)
		}
		if details := codesign(t, "-d", "-v", app); !strings.Contains(details, "TeamIdentifier=ABCDE12345") {
			t.Errorf("%s: codesign -d shows no team:\n%s", c.name, details)
		}
	}
}

// The [macos] table of fern.toml gives the settings that no flag gives, with
// paths relative to the directory of fern.toml.
func TestArm64DarwinAppManifest(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "hi.fern")
	files := map[string]string{
		"hi.fern":   appSrc,
		"logo.txt":  "logo\n",
		"fern.toml": "[package]\nname = \"hi\"\n\n[macos]\nid = \"dev.example.hello\"\nname = \"Hello\"\nversion = \"2.1\"\nbuild = \"7\"\nresources = [\"logo.txt\"]\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app := buildApp(t, dir, src, "-app-name", "Flag Name")
	info, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<string>dev.example.hello</string>", "<string>Flag Name</string>", "<string>2.1</string>", "<string>7</string>"} {
		if !strings.Contains(string(info), want) {
			t.Errorf("Info.plist has no %q:\n%s", want, info)
		}
	}
	if _, err := os.Stat(filepath.Join(app, "Contents", "Resources", "logo.txt")); err != nil {
		t.Errorf("the [macos] resource is not in the bundle: %v", err)
	}
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		codesign(t, "--verify", "--strict", "--deep", app)
	}
}
