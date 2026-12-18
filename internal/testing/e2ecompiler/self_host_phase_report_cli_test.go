package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const phaseReportHeader = "phase        wall_ms    cpu_ms  peak_rss_mb   heap_mb"

type phaseRow struct {
	name                  string
	wall, cpu, peak, heap float64
	cpuKnown, peakKnown   bool
}

func phaseReportRun(t *testing.T, cli, dir string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(cli, args...)
	cmd.Dir = dir
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("fern %s did not exit normally\n%s", strings.Join(args, " "), stderr.String())
	}
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}

var phaseRatesRe = regexp.MustCompile(`^lines (\d+)  lines_per_s (\d+)  peak_rss_mb_per_kline (\d+\.\d|-)$`)

// phaseRows parses the report and checks each row against the header. It
// gives the rows and the cells of the last line, the rates of the compile.
func phaseRows(t *testing.T, report string) ([]phaseRow, []string) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(report, "\n"), "\n")
	if len(lines) < 3 || lines[0] != phaseReportHeader {
		t.Fatalf("the report does not start with the header %q:\n%s", phaseReportHeader, report)
	}
	rates := phaseRatesRe.FindStringSubmatch(lines[len(lines)-1])
	if rates == nil {
		t.Fatalf("the last line of the report is not the rates of the compile:\n%s", report)
	}
	lines = lines[:len(lines)-1]
	num := func(cell, line string) (float64, bool) {
		if cell == "-" {
			return 0, false
		}
		v, err := strconv.ParseFloat(cell, 64)
		if err != nil || v < 0 {
			t.Fatalf("cell %q of row %q is not a number of 0 or more", cell, line)
		}
		return v, true
	}
	var rows []phaseRow
	for _, line := range lines[1:] {
		f := strings.Fields(line)
		if len(f) != 5 {
			t.Fatalf("row %q has %d cells, want 5", line, len(f))
		}
		r := phaseRow{name: f[0]}
		var known bool
		if r.wall, known = num(f[1], line); !known {
			t.Fatalf("row %q has no wall time", line)
		}
		r.cpu, r.cpuKnown = num(f[2], line)
		r.peak, r.peakKnown = num(f[3], line)
		if r.heap, known = num(f[4], line); !known {
			t.Fatalf("row %q has no heap growth", line)
		}
		rows = append(rows, r)
	}
	return rows, rates[1:]
}

// checkPhaseRows checks the phases of the report and that the rates agree
// with the total row and with the source lines of the compile.
func checkPhaseRows(t *testing.T, report string, want []string, lines int) {
	t.Helper()
	rows, rates := phaseRows(t, report)
	var names []string
	for _, r := range rows {
		names = append(names, r.name)
	}
	if strings.Join(names, " ") != strings.Join(want, " ") {
		t.Fatalf("phases %v, want %v:\n%s", names, want, report)
	}
	total := rows[len(rows)-1]
	var wall, heap, peak float64
	for _, r := range rows[:len(rows)-1] {
		wall += r.wall
		heap += r.heap
		if r.peakKnown && r.peak < peak {
			t.Errorf("the peak RSS falls to %v at %s; it is a high-water mark:\n%s", r.peak, r.name, report)
		}
		peak = r.peak
		if runtime.GOOS == "linux" && (!r.cpuKnown || !r.peakKnown) {
			t.Errorf("row %s has no processor time or peak RSS, which Linux gives in /proc:\n%s", r.name, report)
		}
	}
	// Each row rounds down to a tenth, so the rows can sum to less than the total.
	slack := 0.1 * float64(len(rows))
	if wall > total.wall+slack || total.wall > wall+slack+1 {
		t.Errorf("the phases take %.1f ms and the total %.1f ms:\n%s", wall, total.wall, report)
	}
	if heap > total.heap+slack || total.heap > heap+slack {
		t.Errorf("the heap grows %.1f MB in the phases and %.1f MB in the total:\n%s", heap, total.heap, report)
	}
	// One thread runs the compile, so its processor time cannot pass its wall
	// time by more than the 10 ms ticks of /proc/self/stat round up.
	if total.cpuKnown && total.cpu > total.wall+10*float64(len(rows)+1) {
		t.Errorf("the compile takes %.0f ms of processor time in %.1f ms:\n%s", total.cpu, total.wall, report)
	}
	if total.peak != peak {
		t.Errorf("the total peak RSS %v is not the peak at the last phase %v:\n%s", total.peak, peak, report)
	}
	if rates[0] != strconv.Itoa(lines) {
		t.Errorf("the report counts %s source lines, want %d:\n%s", rates[0], lines, report)
	}
	// The table rounds the wall time down to a tenth of a millisecond.
	perS, _ := strconv.ParseFloat(rates[1], 64)
	low := float64(lines) * 1000 / (total.wall + 0.1)
	if perS < low-1 || (total.wall > 0 && perS > float64(lines)*1000/total.wall+1) {
		t.Errorf("%s lines per second, but the total row gives %d lines in %.1f ms:\n%s", rates[1], lines, total.wall, report)
	}
	if perKline, err := strconv.ParseFloat(rates[2], 64); total.peakKnown && (err != nil || perKline < total.peak*1000/float64(lines)*0.9) {
		t.Errorf("%s MB of peak RSS per 1000 lines, but the peak is %.1f MB for %d lines:\n%s", rates[2], total.peak, lines, report)
	}
}

func TestSelfHostPhaseReportCLI(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	prog := "function main(): i32 {\n  print(\"hi\");\n  return 0;\n}\n"
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	build := []string{"load", "check", "prepare", "plan", "emit", "link", "write", "total"}

	t.Run("native", func(t *testing.T) {
		out := filepath.Join(dir, "native")
		stdout, stderr, code := phaseReportRun(t, cli, dir, "-phase-report", "-o", out, src, stdlib)
		if code != 0 || stdout != "" {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
		checkPhaseRows(t, stderr, build, 4)
		got, err := exec.Command(out).Output()
		if err != nil || string(got) != "hi\n" {
			t.Errorf("the program prints %q (%v), want \"hi\\n\"", got, err)
		}
	})

	t.Run("wasm", func(t *testing.T) {
		stdout, stderr, code := phaseReportRun(t, cli, dir, "-phase-report", "-target", "wasm32-wasi", "-emit", "asm", src, stdlib)
		if code != 0 || !strings.Contains(stdout, "(module") {
			t.Fatalf("exit %d, stdout without a module, stderr:\n%s", code, stderr)
		}
		checkPhaseRows(t, stderr, build, 4)
	})

	t.Run("check", func(t *testing.T) {
		stdout, stderr, code := phaseReportRun(t, cli, dir, "-check", "-phase-report", src, stdlib)
		if code != 0 || stdout != "" {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
		checkPhaseRows(t, stderr, []string{"load", "check", "total"}, 4)
	})

	t.Run("imported lines", func(t *testing.T) {
		sub := t.TempDir()
		files := map[string]string{
			"main.fern":   "import \"./helper\";\n\nfunction main(): i32 {\n  return helper.zero();\n}\n",
			"helper.fern": "pub function zero(): i32 {\n  return 0;\n}",
		}
		for name, text := range files {
			if err := os.WriteFile(filepath.Join(sub, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		_, stderr, code := phaseReportRun(t, cli, sub, "-check", "-phase-report", filepath.Join(sub, "main.fern"), stdlib)
		if code != 0 {
			t.Fatalf("exit %d, stderr:\n%s", code, stderr)
		}
		checkPhaseRows(t, stderr, []string{"load", "check", "total"}, 8)
	})

	t.Run("off", func(t *testing.T) {
		_, stderr, code := phaseReportRun(t, cli, dir, "-o", filepath.Join(dir, "quiet"), src, stdlib)
		if code != 0 || stderr != "" {
			t.Fatalf("without -phase-report: exit %d, stderr:\n%s", code, stderr)
		}
	})

	// The kernel puts the name of the link in field 2 of /proc/self/stat, so
	// a space and a parenthesis there must not move the fields after it.
	t.Run("parenthesis in the command name", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("only Linux has /proc/self/stat")
		}
		link := filepath.Join(dir, "f) 1 2 3 4")
		if err := os.Symlink(cli, link); err != nil {
			t.Fatal(err)
		}
		_, stderr, code := phaseReportRun(t, link, dir, "-check", "-phase-report", src, stdlib)
		if code != 0 {
			t.Fatalf("exit %d, stderr:\n%s", code, stderr)
		}
		checkPhaseRows(t, stderr, []string{"load", "check", "total"}, 4)
	})
}
