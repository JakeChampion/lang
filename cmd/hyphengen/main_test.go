package main

import (
	"os"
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
