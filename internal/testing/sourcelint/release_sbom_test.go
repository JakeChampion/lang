package sourcelint

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type spdxChecksum struct{ Algorithm, ChecksumValue string }

type spdxDocument struct {
	SPDXVersion string
	Packages    []struct {
		SPDXID, Name, VersionInfo, DownloadLocation, LicenseDeclared, Comment string
		Checksums                                                             []spdxChecksum
	}
	Files []struct {
		SPDXID, FileName string
		Checksums        []spdxChecksum
	}
	Relationships []struct{ SPDXElementID, RelationshipType, RelatedSPDXElement string }
}

// sumOf is the SHA-256 in a list of checksums.
func sumOf(cs []spdxChecksum) string {
	for _, c := range cs {
		if c.Algorithm == "SHA256" {
			return c.ChecksumValue
		}
	}
	return ""
}

func TestReleaseSBOM(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	dir := t.TempDir()
	files := map[string]string{
		"fern-linux-arm64.tar.gz":            "arm64",
		"fern-linux-arm64.tar.gz.sha256":     "sum",
		"fern-coreutils-linux-x86_64.tar.gz": "coreutils",
		"fern-plex.apk":                      "plex",
		"fern-tune.apk":                      "tune",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The output is in the directory of the release, as in release.yml, and a
	// second run must not list the first output.
	out := filepath.Join(dir, "fern.spdx.json")
	var first []byte
	for range 2 {
		cmd := exec.Command("python3", filepath.Join(root, "scripts", "release-sbom"), dir, "--commit", "HEAD", "--tag", "nightly", "--out", out)
		if msg, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("release-sbom: %v\n%s", err, msg)
		}
		got, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if first != nil && string(first) != string(got) {
			t.Error("two runs on the same files give different documents")
		}
		first = got
	}
	var doc spdxDocument
	if err := json.Unmarshal(first, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.SPDXVersion != "SPDX-2.3" {
		t.Errorf("spdxVersion = %q, want SPDX-2.3", doc.SPDXVersion)
	}

	ids := map[string]string{"SPDXRef-DOCUMENT": "document"}
	sums := map[string]string{}
	for _, f := range doc.Files {
		if ids[f.SPDXID] != "" {
			t.Errorf("two elements have the identifier %s", f.SPDXID)
		}
		name := strings.TrimPrefix(f.FileName, "./")
		ids[f.SPDXID], sums[name] = name, sumOf(f.Checksums)
	}
	for _, p := range doc.Packages {
		if ids[p.SPDXID] != "" {
			t.Errorf("two elements have the identifier %s", p.SPDXID)
		}
		ids[p.SPDXID] = p.Name
	}
	related := map[string]bool{}
	for _, r := range doc.Relationships {
		if ids[r.SPDXElementID] == "" || ids[r.RelatedSPDXElement] == "" {
			t.Errorf("a relationship names an element that does not exist: %+v", r)
		}
		related[ids[r.SPDXElementID]+" "+r.RelationshipType+" "+ids[r.RelatedSPDXElement]] = true
	}

	for name, text := range files {
		want := sha256.Sum256([]byte(text))
		if sums[name] != hex.EncodeToString(want[:]) {
			t.Errorf("%s has the SHA-256 %q, want %x", name, sums[name], want)
		}
		if !related["document DESCRIBES "+name] {
			t.Errorf("the document does not describe %s", name)
		}
	}
	for _, path := range []string{"compiler/fern_main.fern", "internal/stdlib/std/unicode.fern", "coreutils/multicall/fern-coreutils.fern"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		if want := sha256.Sum256(data); sums[path] != hex.EncodeToString(want[:]) {
			t.Errorf("%s has the SHA-256 %q, want %x", path, sums[path], want)
		}
	}
	lock, err := os.ReadFile(filepath.Join(root, "bootstrap", "stage0.lock"))
	if err != nil {
		t.Fatal(err)
	}
	media3 := 0
	for _, p := range doc.Packages {
		if host, ok := strings.CutPrefix(p.Name, "fern-selfhost-"); ok {
			if sum := sumOf(p.Checksums); sum == "" || !strings.Contains(string(lock), host+" "+sum+"\n") {
				t.Errorf("%s has the SHA-256 %q, which is not that of stage0.lock", p.Name, sum)
			}
		}
		if strings.Contains(p.DownloadLocation, "androidx/media3") {
			media3++
			if !related["fern-plex.apk CONTAINS "+p.Name] || related["fern-tune.apk CONTAINS "+p.Name] {
				t.Errorf("%s is not in fern-plex.apk alone", p.Name)
			}
		}
	}
	if media3 == 0 {
		t.Error("the document has no Media3 artifact")
	}
	for _, want := range []string{
		"fern-selfhost-arm64-linux BUILD_TOOL_OF fern-linux-arm64.tar.gz",
		"fern-selfhost-x86-64-linux BUILD_TOOL_OF fern-coreutils-linux-x86_64.tar.gz",
		"fern-selfhost-x86-64-linux BUILD_TOOL_OF fern-tune.apk",
		"fern-linux-arm64.tar.gz GENERATED_FROM fern",
		"fern CONTAINS symphonia",
	} {
		if !related[want] {
			t.Errorf("the document has no relationship %q", want)
		}
	}
}

// The release publishes, attests and verifies one set of files. A narrower
// list in one of these steps leaves a published file with no attestation.
func TestReleaseAttestsEachFile(t *testing.T) {
	src := workflowSource(t, "release.yml")
	order := []string{
		"scripts/release-sbom artifacts ",
		"uses: jdx/packslip@",
		"uses: actions/attest-build-provenance@",
		"gh release delete nightly",
		"uses: softprops/action-gh-release@",
		"diff -r artifacts published",
		`gh attestation verify "$f"`,
	}
	at := 0
	for _, step := range order {
		i := strings.Index(src[at:], step)
		if i < 0 {
			t.Fatalf("release.yml has no %q after the step before it", step)
		}
		at += i
	}
	for _, list := range []string{`(?m)^ +subject-path: artifacts/\*$`, `(?m)^ +files: artifacts/\*$`, `(?m)^ +upload: false$`} {
		if !regexp.MustCompile(list).MatchString(src) {
			t.Errorf("release.yml has no line for %s", list)
		}
	}
	if n := strings.Count(src, "gh release upload"); n != 0 {
		t.Errorf("release.yml adds files to the release in %d more places", n)
	}
}
