package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"github.com/jakechampion/lang/internal/testing/ssatext"
)

var ssaTextTargets = []struct {
	target, comment string
	isa             *ssatext.ISA
}{
	{"x86-64-linux", "#@", ssatext.X86},
	{"arm64-linux", "//@", ssatext.ARM64},
}

func emitWithNotes(t *testing.T, cli *selfHostCLI, target, src string, env ...string) string {
	t.Helper()
	return cli.emit(t, src, target, append([]string{ssatext.Notes}, env...)...)
}

// The text of a large program agrees with its SSA, with all the registers and
// with few of them. The notes change no other line.
func TestSelfHostSSATextAgrees(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := e2eharness.RepoPath("coreutils/sort.fern")
	for _, tg := range ssaTextTargets {
		for _, deny := range []string{"0", "16383"} {
			t.Run(tg.target+"/"+deny, func(t *testing.T) {
				t.Parallel()
				env := "FERN_DEBUG_SSA_DENY=" + deny
				noted := emitWithNotes(t, cli, tg.target, src, env)
				ssatext.Require(t, noted, tg.isa)
				with, err := os.ReadFile(noted)
				if err != nil {
					t.Fatal(err)
				}
				without, err := os.ReadFile(cli.emit(t, src, tg.target, env))
				if err != nil {
					t.Fatal(err)
				}
				var kept []byte
				for line := range bytes.Lines(with) {
					if !bytes.HasPrefix(line, []byte(tg.comment)) {
						kept = append(kept, line...)
					}
				}
				if !bytes.Equal(kept, without) {
					t.Error("the notes change the text of the program")
				}
			})
		}
	}
}

// An error of an emitter in correct text is a fault. Some of the changes have
// no effect: an exchange of the two sides of a comparison, and a change of a
// register that the text does not read.
func TestSelfHostSSATextFindsPlantedErrors(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := e2eharness.RepoPath("coreutils/sort.fern")
	for _, tg := range ssaTextTargets {
		for _, k := range []struct {
			name           string
			kind           ssatext.Kind
			step, least    int
			percentNoticed int
		}{
			{"swapped moves", ssatext.SwapMoves, 1, 200, 90},
			{"missing save", ssatext.LoseSave, 5, 20, 100},
			{"extra clobber", ssatext.Clobber, 20, 300, 95},
		} {
			t.Run(tg.target+"/"+k.name, func(t *testing.T) {
				t.Parallel()
				text, err := os.ReadFile(emitWithNotes(t, cli, tg.target, src))
				if err != nil {
					t.Fatal(err)
				}
				got, err := ssatext.Plant(string(text), tg.isa, k.kind, k.step)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("found %d of %d", got.Count-len(got.Missed), got.Count)
				if got.Count < k.least {
					t.Errorf("planted %d errors, want %d or more", got.Count, k.least)
				}
				if (got.Count-len(got.Missed))*100 < got.Count*k.percentNoticed {
					t.Errorf("missed %d of %d errors: %q", len(got.Missed), got.Count, got.Missed)
				}
			})
		}
	}
}

// The text of the compiler agrees with its SSA.
func TestSelfHostSSATextOfTheCompiler(t *testing.T) {
	fern := e2eharness.ShippedFern(t)
	stage := filepath.Join(t.TempDir(), "embed")
	if msg, err := exec.Command(e2eharness.RepoPath("scripts/fern-embed-stage"), stage).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, msg)
	}
	for _, tg := range ssaTextTargets {
		t.Run(tg.target, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "fern.s")
			cmd := exec.Command(fern, "-target", tg.target, "-emit", "asm", "-embed", stage, "-o", out, e2eharness.RepoPath("compiler/fern_main.fern"))
			cmd.Env = append(os.Environ(), ssatext.Notes)
			if msg, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, msg)
			}
			r := ssatext.Require(t, out, tg.isa)
			if r.Functions < 10000 {
				t.Errorf("checked %d functions, want the whole compiler", r.Functions)
			}
		})
	}
}
