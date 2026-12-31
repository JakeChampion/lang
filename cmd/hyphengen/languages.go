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
	{"da", "da", "Danish", "1994 Frank Jensen", "MIT", 2, 2, "23e0a50f0c20d632be06f973e700323463961eac737bb14f6c3787675a4f5575", "54f274308aea72f0f38a7952f81a7b264b3654648cd1feae062178ac5ab8375c"},
	{"de", "de-1996", "German, in the spelling of 1996", "2013-2024 Stephan Hennig, Werner Lemberg, Günter Milde, Sander van Geloven, Georg Pfeiffer, Gisbert W. Selke, Tobias Wendorf, Keno Wehr", "MIT", 2, 2, "374ad1ce3263f8a2791ec070ef9b516c532dae64456f3fb656e617e8ae53a9d3", "d1144d10214884ed999d355b4fdd0a4432a0745d1b3f39fa8738137203fbc12f"},
	{"en_gb", "en-gb", "British English", "1992, 1996, 2005, 2016 Dominik Wujastyk, Graham Toal", "MIT", 2, 3, "e95bb4ab350f620c41c231c4785d7bdb4f91949d3e631b30e08b3ead3c340a52", "36f6b1beea124071c63dbc8a6029a58ab055a20f5888882a74dbde562107bba5"},
	{"es", "es", "Spanish", "1993, 1997 Javier Bezos, 2001-2019 Javier Bezos, CervanTeX", "MIT", 2, 2, "6a2e5f39a991a23d1cd8a23dbd0f6fe96a9f07561a6695f4f3320f47030e236c", "e48d15bf243123d786fe9bf90f463d07fd7e42240499a2159ba2f721e99eea9b"},
	{"fr", "fr", "French", "1994-2002 Daniel Flipo, Bernard Gaulle, 2016 Arthur Reutenauer", "MIT", 2, 2, "526cad6fe8f52fcd3caa3fcaf667cb1740cfc14bca198680e00dc343a84594de", "b309c11554bf468fa3db7da56685d09f669621cd0e7b372b9f5ab21ee90ac828"},
	{"it", "it", "Italian", "2008-2011 Claudio Beccari", "MIT", 2, 2, "6ce56ed6ed2ca7c0688838e366e6595e0429f984f4fc6e96ec045cebb1e76a47", "8697eff496a4d25d4722d0701e9b7f32bd29c2141f618b98ddde2534bdf1ede1"},
	{"nl", "nl", "Dutch", "1996 Piet Tutelaers", "MIT", 2, 2, "d21499bfbee53e4d50e867ef92a41fd28b65725d7c91c980e4f8f02889bf6b2a", "95643361face9b51342902016190361c348643f318fd50b8be9fe9b8fa22d88f"},
	{"pl", "pl", "Polish", "1987-1995 Hanna Kołodziejska, Bogusław Jackowski, Marek Ryćko", "MIT", 2, 2, "83ddbbd21bc06a44bc4f4a4c49c38782e809cff5f026b764c044daa29e818843", "53ecb8eb7aaff7018e988e82fe13a355a1fc4a65d2409fda3955b196bf6833fc"},
	{"pt", "pt", "Portuguese", "1987, 1994, 1996, 2015 Pedro J. de Rezende, 1996, 2015 J. Joao Dias Almeida, 2024 Leonardo Araujo and Aline Benevides", "BSD 3-clause", 2, 3, "c110a39e501db372d1d755e1c64464321a2efa7d8e9617f66001000389b941f2", "7e4a32afcf1daff98ac286424f4172dde818267dc1939b3f259754ee11fe42e9"},
	{"uk", "uk", "Ukrainian", "1998-2001 Maksym Polyakov", "MIT", 2, 2, "9f57d9593f4b8a93e033f7f9649aaf3abb49d17117cbd987692b626e13374c55", "bf3da9104c1ece8f998e414d815501118dd29c82c663b14fe7623f67adeea49f"},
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
  return match hyphen.compile(PATTERNS, EXCEPTIONS) { Ok(p) => p.with_min(%d, %d), Err(_) => hyphen.none() };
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
