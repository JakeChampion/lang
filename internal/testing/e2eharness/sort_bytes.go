package e2eharness

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

type SortByteCase struct {
	Name, Input string
	Args        []string
	Files       map[string]string
	InvalidName bool
}

func SortByteCases() []SortByteCase {
	var cases []SortByteCase
	inputs := []string{
		"",
		"é🙂\n\xff\n\x00\n\xed\xa0\x80\n\xc0\xaf\n\xe2\x82\n\x80\nA\na\n",
		"10\xff\n2\x80\n-3\xed\xa0\x80\n0x1p2\xff\nnan\xff\ninf\x80\n.5\xff\n1K\xff\nJan\xff\nDec\x80\n",
		"p v2.é\np v10.\xff\np .v2\np ..\np v1~\xff\np v1\x80\np v1\x80\n",
	}
	modes := [][]string{nil, {"-r"}, {"-u"}, {"-s"}, {"-n"}, {"-g"}, {"-h"}, {"-M"}, {"-V"}, {"-f"}, {"-d"}, {"-i"}, {"-k2,2V"}, {"-k1.2,1.3"}, {"--debug", "-g"}, {"-z"}}
	for i, input := range inputs {
		for j, mode := range modes {
			cases = append(cases,
				SortByteCase{Name: fmt.Sprintf("input%d mode%d stdin", i, j), Input: input, Args: mode},
				SortByteCase{Name: fmt.Sprintf("input%d mode%d file", i, j), Files: map[string]string{"input": input}, Args: append(append([]string{}, mode...), "input")},
			)
		}
	}
	for _, n := range []int{4095, 4096, 65535, 65536, 262143, 262144, 262145} {
		wide := strings.Repeat("x", n) + "é🙂\xff\n"
		cases = append(cases,
			SortByteCase{Name: fmt.Sprintf("boundary%d sort", n), Input: wide + "a\x80\n" + wide},
			SortByteCase{Name: fmt.Sprintf("boundary%d ordered", n), Input: "a\x80\n" + wide, Args: []string{"-c"}},
			SortByteCase{Name: fmt.Sprintf("boundary%d disorder", n), Input: wide + "a\xff\n", Args: []string{"-c"}},
			SortByteCase{Name: fmt.Sprintf("boundary%d merge", n), Files: map[string]string{"left": "a\x80\n" + wide, "right": "b\xff\n" + wide}, Args: []string{"-m", "-u", "left", "right"}},
		)
	}
	for i, seed := range []string{strings.Repeat("\x00", 16), strings.Repeat("\xff\x80\xc0\xaf", 4), "é🙂\xed\xa0\x80\xffabcdef"} {
		cases = append(cases, SortByteCase{Name: fmt.Sprintf("random%d", i), Input: inputs[1] + inputs[2], Files: map[string]string{"seed": seed}, Args: []string{"-R", "--random-source=seed"}})
	}
	for _, mode := range []string{"-Rfu", "-Rdu", "-Riu", "-k2,2Rf"} {
		cases = append(cases, SortByteCase{Name: "modified random key " + mode, Input: "a a\na A\na a!\na a\x00\na b\n", Files: map[string]string{"seed": strings.Repeat("\x00", 16)}, Args: []string{mode, "--random-source=seed"}})
	}
	for _, mode := range [][]string{{"-c"}, {"-C"}, {"-cu"}, {"-z", "-c"}, {"-V", "-c"}} {
		cases = append(cases, SortByteCase{Name: "check " + strings.Join(mode, " "), Input: "z\xff\na\x80\nz\x00a\n", Args: mode})
	}
	for _, mode := range [][]string{{"-h"}, {"-hu"}, {"-h", "--debug"}, {"-n", "--debug"}} {
		cases = append(cases, SortByteCase{Name: "decimal point " + strings.Join(mode, " "), Input: "1.2.3K\n..2K\n-.K\n1.K\n.5K\n-.0K\n-2.3.4M\n1.2\n", Args: mode})
	}
	cases = append(cases,
		SortByteCase{Name: "fold human numeric units", Input: "1k\n999\n1m\n2K\n", Args: []string{"-hf"}},
		SortByteCase{Name: "version dictionary order", Input: "1 b\n-2 a\nab\na 0\n", Args: []string{"-dV"}},
		SortByteCase{Name: "version nonprinting check", Input: "a\tb\nab\n", Args: []string{"-icV"}},
		SortByteCase{Name: "version folded unique key", Input: "x:v2\ny:V2\nz:v10\n", Args: []string{"-u", "-t:", "-k2,2Vf"}},
		SortByteCase{Name: "version dictionary merge", Files: map[string]string{"left": "-2\n", "right": "10\n"}, Args: []string{"-mdV", "left", "right"}},
		SortByteCase{Name: "merge no newline", Files: map[string]string{"left": "a\xff\nc\x80", "right": "b\xed\xa0\x80\nd\xff"}, Args: []string{"-m", "left", "right"}},
		SortByteCase{Name: "check debug conflict", Args: []string{"-c", "--debug"}},
		SortByteCase{Name: "check extra operand", Args: []string{"-c", "a", "b"}},
		SortByteCase{Name: "quiet check output conflict", Args: []string{"-C", "-o", "out"}},
		SortByteCase{Name: "incompatible key ordering", Args: []string{"-k1,1nV"}},
		SortByteCase{Name: "buffer size overflowing byte count", Args: []string{"-S", "18446744073709551616b"}},
		SortByteCase{Name: "buffer size overflowing percentage", Args: []string{"-S", "18446744073709551616%"}},
		SortByteCase{Name: "buffer size implicit overflow", Args: []string{"-S", "Z"}},
		SortByteCase{Name: "buffer size implicit bad suffix", Args: []string{"-S", "KiB"}},
		SortByteCase{Name: "buffer size whitespace before unit", Args: []string{"-S", "\vK"}},
		SortByteCase{Name: "buffer size quote in argument", Args: []string{"-S", "1'K"}},
		SortByteCase{Name: "missing key field", Args: []string{"-k", "x"}},
		SortByteCase{Name: "zero key field", Args: []string{"-k0"}},
		SortByteCase{Name: "zero key character", Args: []string{"-k1.0"}},
		SortByteCase{Name: "missing key end field", Args: []string{"-k1,"}},
		SortByteCase{Name: "missing key end character", Args: []string{"-k1,2."}},
		SortByteCase{Name: "stray key modifier", Args: []string{"-k1,2x"}},
		SortByteCase{Name: "missing obsolete end character", Args: []string{"+0", "-1."}},
		SortByteCase{Name: "stray obsolete end modifier", Args: []string{"+0", "-1x"}},
		SortByteCase{Name: "large obsolete key fields", Input: "b\na\n", Args: []string{"--debug", "+1000000000", "-1000000001"}},
		SortByteCase{Name: "obsolete key above signed maximum", Input: "b\na\n", Args: []string{"--debug", "+9223372036854775808"}},
		SortByteCase{Name: "overflowing obsolete key", Input: "b\na\n", Args: []string{"--debug", "+18446744073709551616"}},
		SortByteCase{Name: "plus separator spanning general key", Input: "2+1\n1+2\n", Args: []string{"--debug", "-t+", "-k1g"}},
		SortByteCase{Name: "plus separator confined general key", Input: "2+1\n1+2\n", Args: []string{"--debug", "-t+", "-k1,1g", "-k2n"}},
		SortByteCase{Name: "stable ignores global reverse", Input: "2+1\n1+2\n", Args: []string{"--debug", "-rs", "-k1n"}},
		SortByteCase{Name: "unique ignores global fold and reverse", Input: "2+1\n1+2\n", Args: []string{"--debug", "-fru", "-k1n"}},
		SortByteCase{Name: "reverse used for last resort", Input: "2+1\n1+2\n", Args: []string{"--debug", "-r", "-k1n"}},
		SortByteCase{Name: "numeric key starting after leading blank", Input: " 2\n 1\n", Args: []string{"--debug", "-n", "-k1.2"}},
		SortByteCase{Name: "month key starting after leading blank", Input: " Jan\n Feb\n", Args: []string{"--debug", "-M", "-k1.2"}},
		SortByteCase{Name: "obsolete key with maximum end character", Input: "a b\n", Args: []string{"--debug", "+0", "-1.18446744073709551615"}},
		SortByteCase{Name: "large numeric key range", Input: "b\na\n", Args: []string{"--debug", "-k4294967295,4294967296n"}},
		SortByteCase{Name: "obsolete size before input file", Input: "stdin\n", Files: map[string]string{"data": "z\na\n"}, Args: []string{"-y", "data"}},
		SortByteCase{Name: "obsolete size before reverse", Input: "a\nz\n", Args: []string{"-y", "-r"}},
		SortByteCase{Name: "obsolete clustered size before digits", Input: "a\nz\n", Args: []string{"-ry", "123"}},
		SortByteCase{Name: "obsolete size with empty argument", Input: "z\na\n", Args: []string{"-y", ""}},
		SortByteCase{Name: "obsolete size with attached text", Input: "z\na\n", Args: []string{"-ydata"}},
		SortByteCase{Name: "missing obsolete size argument", Args: []string{"-y"}},
		SortByteCase{Name: "empty separator", Args: []string{"-t", ""}},
		SortByteCase{Name: "long separator", Args: []string{"-t", "ab"}},
		SortByteCase{Name: "conflicting separators", Args: []string{"-t:", "-t,"}},
		SortByteCase{Name: "conflicting check modes", Args: []string{"-cC"}},
		SortByteCase{Name: "conflicting output files", Args: []string{"-oa", "-ob"}},
		SortByteCase{Name: "invalid sort mode", Args: []string{"--sort=nope"}},
		SortByteCase{Name: "ambiguous sort mode", Args: []string{"--sort="}},
		SortByteCase{Name: "invalid check mode", Args: []string{"--check=nope"}},
		SortByteCase{Name: "names and file operand", Args: []string{"--files0-from=-", "extra"}},
		SortByteCase{Name: "zero parallelism", Args: []string{"--parallel=0"}},
		SortByteCase{Name: "invalid parallelism", Args: []string{"--parallel=x"}},
		SortByteCase{Name: "parallelism suffix", Args: []string{"--parallel=1k"}},
		SortByteCase{Name: "buffer implicit kilobyte", Input: "b\na\n", Args: []string{"-S", "k"}},
		SortByteCase{Name: "buffer implicit megabyte", Input: "b\na\n", Args: []string{"--buffer-size=M"}},
		SortByteCase{Name: "buffer leading whitespace", Input: "b\na\n", Args: []string{"-S", "\v\r+2K"}},
		SortByteCase{Name: "repeat identical compress program", Input: "b\na\n", Args: []string{"--compress-program=unused", "--compress-program=unused"}},
		SortByteCase{Name: "conflicting compress programs", Args: []string{"--compress-program=", "--compress-program=other"}},
		SortByteCase{Name: "repeat identical random source", Input: "b\na\n", Files: map[string]string{"seed": "0123456789abcdef"}, Args: []string{"-R", "--random-source=seed", "--random-source=seed"}},
		SortByteCase{Name: "conflicting unused random sources", Args: []string{"--random-source=", "--random-source=seed"}},
		SortByteCase{Name: "conflicting random source spellings", Args: []string{"-R", "--random-source=seed", "--random-source=./seed"}},
		SortByteCase{Name: "random missing seed", Args: []string{"-R", "--random-source=missing"}},
		SortByteCase{Name: "random directory seed", Args: []string{"-R", "--random-source=."}},
		SortByteCase{Name: "random short seed", Files: map[string]string{"seed": "short"}, Args: []string{"-R", "--random-source=seed"}},
		SortByteCase{Name: "check missing file", Args: []string{"-c", "missing"}},
		SortByteCase{Name: "quiet check directory", Args: []string{"-C", "."}},
		SortByteCase{Name: "check disorder in file", Files: map[string]string{"data": "b\na\n"}, Args: []string{"-c", "data"}},
		SortByteCase{Name: "directory output", Input: "b\na\n", Args: []string{"-o", "."}},
		SortByteCase{Name: "directory merge input", Files: map[string]string{"data": "a\nb\n"}, Args: []string{"-m", "data", "."}},
		SortByteCase{Name: "directory merge input with output", Files: map[string]string{"data": "a\nb\n"}, Args: []string{"-m", "-o", "out", ".", "data"}},
		SortByteCase{Name: "directory merge output", Files: map[string]string{"data": "a\nb\n"}, Args: []string{"-m", "-o", ".", "data"}},
		SortByteCase{Name: "missing name list", Args: []string{"--files0-from=missing"}},
		SortByteCase{Name: "directory name list", Args: []string{"--files0-from=."}},
		SortByteCase{Name: "directory after data", Files: map[string]string{"data": "b\na\n"}, Args: []string{"data", "."}},
		SortByteCase{Name: "file names Unicode", Files: map[string]string{"names": "é🙂\x00f\x00", "é🙂": "z\xff\n", "f": "a\x80\n"}, Args: []string{"--files0-from=names"}},
		SortByteCase{Name: "file names Unicode stdin", Input: "é🙂\x00f\x00", Files: map[string]string{"é🙂": "z\xff\n", "f": "a\x80\n"}, Args: []string{"--files0-from=-"}},
	)
	for i, name := range []string{"\xff", "\xed\xa0\x80", "é\xe2\x82"} {
		cases = append(cases,
			SortByteCase{Name: fmt.Sprintf("invalid%d file", i), Files: map[string]string{"names": name}, Args: []string{"--files0-from=names"}, InvalidName: true},
			SortByteCase{Name: fmt.Sprintf("invalid%d stdin", i), Input: name, Args: []string{"--files0-from=-"}, InvalidName: true},
		)
	}
	return cases
}

func RunSelfHostSortByteCases(t *testing.T, bin string, runner []string, census func(*testing.T, string)) {
	t.Helper()
	name := "sort"
	if runtime.GOOS == "darwin" {
		name = "gsort"
	}
	oracle, err := exec.LookPath(name)
	for _, dir := range append(filepath.SplitList(os.Getenv("FERN_GNU_COREUTILS")), "/opt/gnu-coreutils/bin") {
		candidate := filepath.Join(dir, "sort")
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			oracle, err = candidate, nil
			break
		}
	}
	if err != nil {
		t.Skip("requires GNU sort")
	}
	version, err := exec.Command(oracle, "--version").Output()
	first := strings.SplitN(string(version), "\n", 2)[0]
	if err != nil || !(strings.HasPrefix(first, "sort (GNU coreutils) ") || strings.HasPrefix(first, "sort (coreutils) ")) {
		t.Skip("requires GNU sort")
	}
	fields := strings.Fields(first)
	parts := strings.Split(fields[len(fields)-1], ".")
	if len(parts) < 2 {
		t.Fatalf("unrecognized version: %s", first)
	}
	major, e1 := strconv.Atoi(parts[0])
	minor, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || major < 9 || major == 9 && minor < 4 {
		t.Skip("requires GNU coreutils 9.4 or newer")
	}
	t.Logf("reference: %s", first)
	// The self-host suite executes Preview 1 modules, which preserve exit status 2.
	runSortByteCasesAgainst(t, bin, runner, []string{oracle}, 2, census)
}

func RunSortByteCasesAgainst(t *testing.T, bin string, runner, oracle []string, census func(*testing.T, string)) {
	t.Helper()
	// The packaged WASI CLI component maps an unsuccessful result to status 1.
	runSortByteCasesAgainst(t, bin, runner, oracle, 1, census)
}

func runSortByteCasesAgainst(t *testing.T, bin string, runner, oracle []string, wasiFailure int, census func(*testing.T, string)) {
	t.Helper()
	if len(oracle) == 0 {
		t.Fatal("missing GNU sort reference command")
	}
	oraclePath := oracle[len(oracle)-1]
	censusTrailer := regexp.MustCompile(`leakcheck: allocs=[0-9]+ frees=[0-9]+ live_bytes=[0-9]+\n$`)
	for _, tc := range SortByteCases() {
		t.Run(tc.Name, func(t *testing.T) {
			dir := t.TempDir()
			for name, data := range tc.Files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			run := func(command []string) ([]byte, string, int) {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				argv := append(append([]string{}, command...), tc.Args...)
				cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
				cmd.Dir, cmd.Env, cmd.Stdin = dir, ChildEnv("LC_ALL=C"), strings.NewReader(tc.Input)
				var out, diagnostic bytes.Buffer
				cmd.Stdout, cmd.Stderr = &out, &diagnostic
				err := cmd.Run()
				if ctx.Err() != nil || cmd.ProcessState == nil {
					t.Fatalf("run: %v\n%s", err, diagnostic.String())
				}
				return out.Bytes(), diagnostic.String(), cmd.ProcessState.ExitCode()
			}
			normalize := func(diagnostic string) string {
				if census != nil {
					diagnostic = censusTrailer.ReplaceAllString(diagnostic, "")
				}
				var out strings.Builder
				for _, line := range strings.SplitAfter(diagnostic, "\n") {
					if strings.HasPrefix(line, "leakcheck:") {
						continue
					}
					for _, program := range []string{bin, filepath.Base(bin), oraclePath, filepath.Base(oraclePath), "sort", "gsort"} {
						if line == "Try '"+program+" --help' for more information.\n" {
							line = "Try 'sort --help' for more information.\n"
							break
						}
						if strings.HasPrefix(line, program+": ") {
							line = strings.TrimPrefix(line, program+": ")
							break
						}
					}
					out.WriteString(line)
				}
				return out.String()
			}
			var want []byte
			var diagnostic string
			var code int
			if tc.InvalidName && isWasiRunner(runner) {
				code = wasiFailure
				label := "names"
				if tc.Input != "" {
					label = "-"
				}
				diagnostic = label + ":1: invalid UTF-8 file name\n"
			} else {
				want, diagnostic, code = run(oracle)
				if code == 2 && isWasiRunner(runner) {
					code = wasiFailure
				}
				diagnostic = normalize(diagnostic)
			}
			out, stderr, gotCode := run(append(append([]string{}, runner...), bin))
			if census != nil {
				census(t, censusTrailer.ReplaceAllString(stderr, "\n$0"))
			}
			if gotCode != code || !bytes.Equal(out, want) || normalize(stderr) != diagnostic {
				t.Fatalf("exit=%d want=%d; output=%q want=%q; diagnostic=%q want=%q", gotCode, code, out, want, normalize(stderr), diagnostic)
			}
		})
	}
}
