package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// A language of the hyph-utf8 package of CTAN. source and module are the
// SHA-256 digests of the pattern file and of the module that this command
// writes from it.
type language struct {
	module, tag, name  string
	owner              string
	licence            string
	left, right        int
	source, moduleHash string
}

const sourceDir = "hyph-utf8/tex/patterns/tex/"

var languages = []language{
	{"da", "da", "Danish", "1994 Frank Jensen", "MIT", 2, 2, "23e0a50f0c20d632be06f973e700323463961eac737bb14f6c3787675a4f5575", "f6a31309309e4e8cbad3e8638961ee1b733781ef904f7353b345fa63777cc817"},
	{"de", "de-1996", "German, in the spelling of 1996", "2013-2024 Stephan Hennig, Werner Lemberg, Günter Milde, Sander van Geloven, Georg Pfeiffer, Gisbert W. Selke, Tobias Wendorf, Keno Wehr", "MIT", 2, 2, "374ad1ce3263f8a2791ec070ef9b516c532dae64456f3fb656e617e8ae53a9d3", "a94b2ec54346ae80996d8449d7ecabd131b043c82c4c97213e667f55e64ae387"},
	{"en_gb", "en-gb", "British English", "1992, 1996, 2005, 2016 Dominik Wujastyk, Graham Toal", "MIT", 2, 3, "e95bb4ab350f620c41c231c4785d7bdb4f91949d3e631b30e08b3ead3c340a52", "535f13777b70bd8349a9bd2d45d718c2d1070375d0e86fcde3eca35cea979eba"},
	{"es", "es", "Spanish", "1993, 1997 Javier Bezos, 2001-2019 Javier Bezos, CervanTeX", "MIT", 2, 2, "6a2e5f39a991a23d1cd8a23dbd0f6fe96a9f07561a6695f4f3320f47030e236c", "d84f0fbac7b2c5b8d6fdb06097108fcb3ecae56e91e01abd3fcb60f2da52c00e"},
	{"fr", "fr", "French", "1994-2002 Daniel Flipo, Bernard Gaulle, 2016 Arthur Reutenauer", "MIT", 2, 2, "526cad6fe8f52fcd3caa3fcaf667cb1740cfc14bca198680e00dc343a84594de", "a745a95d008c014cd8169a38ab1a6f2c4b1f1f92b808b5b29b3356738fe2ae59"},
	{"it", "it", "Italian", "2008-2011 Claudio Beccari", "MIT", 2, 2, "6ce56ed6ed2ca7c0688838e366e6595e0429f984f4fc6e96ec045cebb1e76a47", "d9387afa35e791a38142a8804ef560cefbe0b9e93639b3818e9071f41f918d9f"},
	{"nl", "nl", "Dutch", "1996 Piet Tutelaers", "MIT", 2, 2, "d21499bfbee53e4d50e867ef92a41fd28b65725d7c91c980e4f8f02889bf6b2a", "25a9920b5b6902f0ec2e33e76974b9b5e5bf020bf93eec84ca7a47c23489bea9"},
	{"pl", "pl", "Polish", "1987-1995 Hanna Kołodziejska, Bogusław Jackowski, Marek Ryćko", "MIT", 2, 2, "83ddbbd21bc06a44bc4f4a4c49c38782e809cff5f026b764c044daa29e818843", "d99a92246399e5fb97b7aa4f50f270aa1146371584b235fd488d3c0d8f11d5ef"},
	{"pt", "pt", "Portuguese", "1987, 1994, 1996, 2015 Pedro J. de Rezende, 1996, 2015 J. Joao Dias Almeida, 2024 Leonardo Araujo and Aline Benevides", "BSD 3-clause", 2, 3, "c110a39e501db372d1d755e1c64464321a2efa7d8e9617f66001000389b941f2", "268349c7ba9323167d5853673ab3197b7940a47a941374d75e216ed5a640e040"},
	{"uk", "uk", "Ukrainian", "1998-2001 Maksym Polyakov", "MIT", 2, 2, "9f57d9593f4b8a93e033f7f9649aaf3abb49d17117cbd987692b626e13374c55", "1538d4b396c806826de05cf55e72be6718a765e5b816737457bbadbea72950c0"},
}

func (l language) path() string { return "internal/stdlib/std/hyphen/" + l.module + ".fern" }

var anyWord = regexp.MustCompile(`^[\p{L}0-9.'-]+$`)

// words gives the words of the group of the TeX command name in source. A
// file with no such group gives none.
func words(source, name string) ([]string, error) {
	_, rest, found := strings.Cut(strings.ReplaceAll(source, `\`+name+" {", `\`+name+"{"), `\`+name+"{")
	if !found {
		return nil, nil
	}
	body, _, closed := strings.Cut(rest, "}")
	if !closed {
		return nil, fmt.Errorf("the \\%s group has no end", name)
	}
	out := strings.Fields(body)
	for _, w := range out {
		if !anyWord.MatchString(w) {
			return nil, fmt.Errorf("the \\%s group has the word %q", name, w)
		}
	}
	return out, nil
}

// curly adds a copy with a typographic apostrophe for each pattern that has
// an apostrophe. Text has the two forms, and TeX gives them one code.
func curly(patterns []string) []string {
	out := patterns
	for _, p := range patterns {
		if strings.Contains(p, "'") {
			out = append(out, strings.ReplaceAll(p, "'", "’"))
		}
	}
	return out
}

func (l language) generate(data []byte) (string, error) {
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != l.source {
		return "", fmt.Errorf("hyph-%s.tex is not the file of this generator: sha256 %x", l.tag, sum)
	}
	return l.write(string(data))
}

func (l language) write(source string) (string, error) {
	source = comment.ReplaceAllString(source, " ")
	patterns, err := words(source, "patterns")
	if err != nil {
		return "", err
	}
	if len(patterns) == 0 {
		return "", fmt.Errorf("hyph-%s.tex has no pattern", l.tag)
	}
	exceptions, err := words(source, "hyphenation")
	if err != nil {
		return "", err
	}
	patterns = curly(patterns)
	return fmt.Sprintf(`// This module provides the hyphenation patterns of %s.
//
// The %d patterns and the %d exceptions are those of hyph-%s.tex of the
// hyph-utf8 package of CTAN.
// Copyright (C) %s.
// The licence is %s. The notice is in licenses/hyphen/NOTICE.txt.
//
// Generator: cmd/hyphengen.
// Source: https://mirrors.ctan.org/language/hyph-utf8.zip.
// SHA-256 of hyph-%s.tex: %s.
//
// Use `+"`go run ./cmd/hyphengen hyph-utf8.zip`"+` to regenerate this file.

import "std/hyphen";
import "std/result";

pub const PATTERNS: string = "%s";

pub const EXCEPTIONS: string = "%s";

// The patterns of the language. A break has %d characters at the least
// before it, and %d after it.
pub function patterns(): hyphen.Patterns {
  match hyphen.compile(PATTERNS, EXCEPTIONS) { Ok(p) => p.with_min(%d, %d), Err(_) => hyphen.none() }
}
`, l.name, len(patterns), len(exceptions), l.tag, l.owner, l.licence, l.tag, l.source,
		strings.Join(patterns, " "), strings.Join(exceptions, " "), l.left, l.right, l.left, l.right), nil
}

// writeLanguages writes the module of each language from the archive of
// hyph-utf8 at path, under the directory root.
func writeLanguages(path, root string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, l := range languages {
		f, err := z.Open(sourceDir + "hyph-" + l.tag + ".tex")
		if err != nil {
			return err
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			return err
		}
		out, err := l.generate(data)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, l.path()), []byte(out), 0o644); err != nil {
			return err
		}
		if sum := fmt.Sprintf("%x", sha256.Sum256([]byte(out))); sum != l.moduleHash {
			fmt.Printf("%s has the sha256 %s. Set it in languages.go.\n", l.path(), sum)
		}
	}
	return nil
}
