// Command hyphengen writes hyphenation patterns as Fern modules. With no
// argument, it writes American English from the pattern file of Plain TeX.
// With the path of the archive hyph-utf8.zip of CTAN, it writes the other
// languages.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const (
	sourcePath = "cmd/hyphengen/hyphen.tex"
	outputPath = "internal/stdlib/std/hyphen/en_us.fern"
	digest     = "2c18acdc04c1a066aeb1759905e7ca449f0616c314b5ed6aebe55b9d4a89b8d4"
)

func main() {
	if len(os.Args) == 2 {
		if err := writeLanguages(os.Args[1], "."); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out, err := generate(data)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(outputPath, []byte(out), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var (
	comment = regexp.MustCompile(`%[^\n]*`)
	word    = regexp.MustCompile(`^[a-z0-9.-]+$`)
)

// group gives the words of the group of the TeX command name in source.
func group(source, name string) ([]string, error) {
	_, rest, found := strings.Cut(source, `\`+name+`{`)
	if !found {
		return nil, fmt.Errorf("hyphen.tex has no \\%s group", name)
	}
	body, _, closed := strings.Cut(rest, "}")
	if !closed {
		return nil, fmt.Errorf("the \\%s group of hyphen.tex has no end", name)
	}
	words := strings.Fields(body)
	for _, w := range words {
		if !word.MatchString(w) {
			return nil, fmt.Errorf("the \\%s group of hyphen.tex has the word %q", name, w)
		}
	}
	return words, nil
}

func generate(data []byte) (string, error) {
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != digest {
		return "", fmt.Errorf("hyphen.tex is not the pattern file of Plain TeX: sha256 %x", sum)
	}
	source := comment.ReplaceAllString(string(data), " ")
	patterns, err := group(source, "patterns")
	if err != nil {
		return "", err
	}
	exceptions, err := group(source, "hyphenation")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`// This module provides the hyphenation patterns of American English.
//
// The %d patterns and the %d exceptions are those of hyphen.tex, the
// pattern file of Plain TeX by Donald E. Knuth and Frank M. Liang. The
// notice of that file is in licenses/hyphen/NOTICE.txt.
//
// Generator: cmd/hyphengen.
// Source: cmd/hyphengen/hyphen.tex.
// SHA-256: %s.
//
// Use `+"`go run ./cmd/hyphengen`"+` to regenerate this file.

import "std/hyphen";
import "std/result";

pub const PATTERNS: string = "%s";

pub const EXCEPTIONS: string = "%s";

// The patterns of American English. A break has 2 characters at the least
// before it, and 3 after it.
pub function patterns(): hyphen.Patterns {
  return match hyphen.compile(PATTERNS, EXCEPTIONS) { Ok(p) => p, Err(_) => hyphen.none() };
}
`, len(patterns), len(exceptions), digest, strings.Join(patterns, " "), strings.Join(exceptions, " ")), nil
}
