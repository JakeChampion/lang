package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestCommittedFileIsUpToDate(t *testing.T) {
	const path = "../../" + outputPath
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("hyphen.tex")
	if err != nil {
		t.Fatal(err)
	}
	got, err := generate(data)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Fatalf("%s is out of date for cmd/hyphengen/hyphen.tex. Re-run: go run ./cmd/hyphengen", path)
	}
}

func TestRefusesAnotherFile(t *testing.T) {
	data, err := os.ReadFile("hyphen.tex")
	if err != nil {
		t.Fatal(err)
	}
	data[100] ^= 1
	if _, err := generate(data); err == nil {
		t.Fatal("a changed pattern file was accepted")
	}
}

// The archive of the sources is not in the repository, so a digest shows
// that a module is what the generator wrote.
func TestLanguageModulesHaveNoChange(t *testing.T) {
	for _, l := range languages {
		data, err := os.ReadFile("../../" + l.path())
		if err != nil {
			t.Fatal(err)
		}
		if sum := fmt.Sprintf("%x", sha256.Sum256(data)); sum != l.moduleHash {
			t.Errorf("%s has the sha256 %s, and languages.go has %s. Re-run: go run ./cmd/hyphengen hyph-utf8.zip", l.path(), sum, l.moduleHash)
		}
	}
}

func TestLanguageGenerator(t *testing.T) {
	l := language{module: "xx", tag: "xx", name: "Test", left: 2, right: 3}
	out, err := l.write("% a comment {\n\\patterns{ % more\n.ab1c d'2e\n1й }\n\\hyphenation {\nta-ble\n}")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`PATTERNS: string = ".ab1c d'2e 1й d’2e";`, `EXCEPTIONS: string = "ta-ble";`, "with_min(2, 3)"} {
		if !strings.Contains(out, want) {
			t.Errorf("the module does not have %s:\n%s", want, out)
		}
	}
	for _, bad := range []string{"", `\patterns{}`, `\patterns{ab1c`, `\patterns{a"b}`, `\patterns{a1b} \hyphenation{a\b}`} {
		if _, err := l.write(bad); err == nil {
			t.Errorf("the generator accepted %q", bad)
		}
	}
	if _, err := l.generate([]byte(`\patterns{a1b}`)); err == nil {
		t.Error("the generator accepted a source with a different digest")
	}
}
