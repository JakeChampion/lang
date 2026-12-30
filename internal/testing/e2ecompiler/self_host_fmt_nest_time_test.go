package e2ecompiler

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A formatter that prints a nested value more than one time at each level
// does not end at this depth.
func TestFmtOfNestedValuesEnds(t *testing.T) {
	const depth = 60
	cli := e2eharness.SelfHostCLI(t)
	oracle := buildLangBinForInterp(t)
	for _, tc := range []struct{ name, open, end string }{
		{"match", "match x { 1 => 1, _ => ", " }"},
		{"if", "if x == 1 { 1 } else { ", " }"},
		{"if let", "if let Some(v) = o { v } else { ", " }"},
		{"block with a match", "{ let a = match x { 1 => 1, _ => ", " }; a }"},
		{"block with a loop", "{ let a = 0; while a < 1 { a += 1; } ", " }"},
		{"match in an argument", "id(match x { 1 => 1, _ => ", " })"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "function id(x: i32): i32 {\n  return x;\n}\n\nfunction g(x: i32, o: Option[i32]): i32 {\n  return " +
				strings.Repeat(tc.open, depth) + "x" + strings.Repeat(tc.end, depth) + ";\n}\n"
			path := filepath.Join(t.TempDir(), "nest.fern")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			format := func(bin string) []byte {
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				out, err := exec.CommandContext(ctx, bin, "-fmt", path).CombinedOutput()
				if err != nil {
					t.Fatalf("%s: %v\n%s", filepath.Base(bin), err, out)
				}
				return out
			}
			if ours, theirs := format(cli), format(oracle); !bytes.Equal(ours, theirs) {
				t.Errorf("the compiler prints\n%s\nand the oracle prints\n%s", ours, theirs)
			}
		})
	}
}
