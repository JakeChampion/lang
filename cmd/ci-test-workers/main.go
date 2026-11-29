package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/token"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type config struct {
	binary, output, pattern, weights, format string
	workers, cpus                            int
	timeout, stuck                           time.Duration
}

// A test is stuck when it runs the `-stuck` time, or stuckFactor times its
// recorded duration when that is longer.
const stuckFactor = 4

type result struct {
	Worker   int               `json:"worker"`
	Tests    []string          `json:"tests"`
	CPUs     int               `json:"cpus"`
	Seconds  float64           `json:"seconds"`
	Outcomes map[string]string `json:"outcomes,omitempty"`
	Error    string            `json:"error,omitempty"`
}

type lockedWriter struct {
	sync.Mutex
	w io.Writer
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.Lock()
	defer w.Unlock()
	return w.w.Write(p)
}

func main() {
	var c config
	flag.StringVar(&c.binary, "binary", "", "absolute path of a compiled Go test binary")
	flag.StringVar(&c.output, "output", "", "new directory for inventories and test JSON")
	flag.StringVar(&c.pattern, "run", "", "top-level test selection regular expression")
	flag.StringVar(&c.weights, "weights", "", "optional `TestName seconds` file; tests are assigned longest-first to the least-loaded worker")
	flag.StringVar(&c.format, "format", "pkgname-and-test-fails", "gotestsum console format for each worker; standard-verbose streams every test's RUN/PASS line, so a reclaimed runner's log still names the test in flight")
	flag.IntVar(&c.workers, "workers", 2, "number of isolated processes")
	flag.IntVar(&c.cpus, "cpus", runtime.GOMAXPROCS(0), "total CPU budget")
	flag.DurationVar(&c.timeout, "timeout", 10*time.Minute, "test timeout per worker")
	flag.DurationVar(&c.stuck, "stuck", 0, "time after which a test is stopped as stuck, or 4 times its recorded duration when that is longer: the worker ends, the test fails by name, and the other tests of the worker run again; 0 never stops a test")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, terminationSignal())
	defer cancel()
	if err := run(ctx, c, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "ci-test-workers:", err)
		os.Exit(1)
	}
}

func readWeights(path string) (map[string]float64, error) {
	weights := map[string]float64{}
	if path == "" {
		return weights, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("weights %s: want `TestName seconds`, got %q", path, line)
		}
		w, err := strconv.ParseFloat(fields[1], 64)
		if err != nil || w <= 0 {
			return nil, fmt.Errorf("weights %s: %q is not a positive duration", path, line)
		}
		weights[fields[0]] = w
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return weights, nil
}

func inventory(output []byte, workers int, weights map[string]float64) ([][]string, error) {
	names := strings.Fields(string(output))
	if workers < 1 || len(names) < workers {
		return nil, fmt.Errorf("%d tests cannot fill %d workers", len(names), workers)
	}
	seen := make(map[string]bool)
	for _, name := range names {
		if !token.IsIdentifier(name) || !strings.HasPrefix(name, "Test") || seen[name] {
			return nil, fmt.Errorf("invalid or duplicate test name %q", name)
		}
		seen[name] = true
	}
	weight := func(name string) float64 {
		if w, ok := weights[name]; ok {
			return w
		}
		return 1
	}
	sort.SliceStable(names, func(i, j int) bool {
		wi, wj := weight(names[i]), weight(names[j])
		if wi != wj {
			return wi > wj
		}
		return names[i] < names[j]
	})
	groups := make([][]string, workers)
	load := make([]float64, workers)
	for _, name := range names {
		least := 0
		for i := 1; i < workers; i++ {
			if load[i] < load[least] {
				least = i
			}
		}
		groups[least] = append(groups[least], name)
		load[least] += weight(name)
	}
	return groups, nil
}

func exactPattern(names []string) string {
	escaped := make([]string, len(names))
	for i, name := range names {
		escaped[i] = regexp.QuoteMeta(name)
	}
	return "^(" + strings.Join(escaped, "|") + ")$"
}

// verify reads the test events of one worker process. With cut, a stuck test
// ended the process, so a test with no outcome and a missing package outcome
// are not errors, and each failed test is reported.
func verify(r io.Reader, expected []string, cut bool) (map[string]string, error) {
	wanted := make(map[string]bool, len(expected))
	for _, name := range expected {
		wanted[name] = true
	}
	started := make(map[string]bool)
	outcomes := make(map[string]string)
	packagePassed := false
	var failed []error
	decoder := json.NewDecoder(r)
	for {
		var event struct{ Action, Test string }
		err := decoder.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			return outcomes, fmt.Errorf("invalid test JSON: %w", err)
		}
		if event.Test == "" {
			if cut {
				continue
			}
			switch event.Action {
			case "fail", "skip":
				return outcomes, fmt.Errorf("test package reported %s", event.Action)
			case "pass":
				if packagePassed {
					return outcomes, errors.New("duplicate package outcome")
				}
				packagePassed = true
			}
			continue
		}
		parent, _, _ := strings.Cut(event.Test, "/")
		if !wanted[parent] {
			return outcomes, fmt.Errorf("unexpected test %s", event.Test)
		}
		switch event.Action {
		case "run":
			if started[event.Test] {
				return outcomes, fmt.Errorf("duplicate test start %s", event.Test)
			}
			started[event.Test] = true
		case "pass", "skip", "fail":
			if !started[event.Test] || outcomes[event.Test] != "" {
				return outcomes, fmt.Errorf("missing start or duplicate outcome for %s", event.Test)
			}
			outcomes[event.Test] = event.Action
			if event.Action == "fail" {
				if !cut {
					return outcomes, fmt.Errorf("failed test %s", event.Test)
				}
				failed = append(failed, fmt.Errorf("failed test %s", event.Test))
			}
		}
	}
	if cut {
		return outcomes, errors.Join(failed...)
	}
	for _, name := range expected {
		if outcomes[name] == "" {
			return outcomes, fmt.Errorf("missing test outcome %s", name)
		}
	}
	for name := range started {
		if outcomes[name] == "" {
			return outcomes, fmt.Errorf("unfinished test %s", name)
		}
	}
	if !packagePassed {
		return outcomes, errors.New("missing successful package outcome")
	}
	return outcomes, nil
}

func run(ctx context.Context, c config, output io.Writer) error {
	if !filepath.IsAbs(c.binary) || c.output == "" || c.pattern == "" || c.format == "" || c.workers < 1 || c.cpus < c.workers || c.timeout <= 0 {
		return errors.New("require absolute binary, new output directory, run pattern, console format, positive timeout and 1 <= workers <= cpus")
	}
	if _, err := regexp.Compile(c.pattern); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout+30*time.Second)
	defer cancel()
	list := exec.CommandContext(ctx, c.binary, "-test.list="+c.pattern)
	isolate(list)
	listed, err := list.Output()
	if err != nil {
		return fmt.Errorf("list tests: %w", err)
	}
	weights, err := readWeights(c.weights)
	if err != nil {
		return err
	}
	groups, err := inventory(listed, c.workers, weights)
	if err != nil {
		return err
	}
	if err := os.Mkdir(c.output, 0o755); err != nil {
		return err
	}
	console := &lockedWriter{w: output}
	results := make([]result, c.workers)
	var wg sync.WaitGroup
	for i, names := range groups {
		wg.Go(func() {
			cpus := c.cpus / c.workers
			if i < c.cpus%c.workers {
				cpus++
			}
			r := result{Worker: i, Tests: names, CPUs: cpus, Outcomes: map[string]string{}}
			start := time.Now()
			var errs []error
			// Each pass runs the tests that have no outcome yet. A pass ends
			// early when it stops a stuck test, and the next pass runs the rest.
			for part, remaining := 0, names; len(remaining) > 0; part++ {
				path := filepath.Join(c.output, fmt.Sprintf("worker-%d.jsonl", i))
				if part > 0 {
					path = filepath.Join(c.output, fmt.Sprintf("worker-%d-part%d.jsonl", i, part))
				}
				stuck, runErr := runTestStream(ctx, c, remaining, cpus, i, path, console, weights)
				outcomes, readErr := map[string]string(nil), error(nil)
				f, openErr := os.Open(path)
				if openErr == nil {
					outcomes, readErr = verify(f, remaining, stuck != "")
					readErr = errors.Join(readErr, f.Close())
				}
				for name, outcome := range outcomes {
					r.Outcomes[name] = outcome
				}
				if stuck == "" {
					errs = append(errs, runErr, openErr, readErr)
					break
				}
				limit := stuckLimit(weights, stuck, c.stuck)
				fmt.Fprintf(console, "worker %d: %s ran more than %s and was stopped\n", i, stuck, limit)
				if os.Getenv("GITHUB_ACTIONS") != "" {
					fmt.Fprintf(console, "::error title=%s is stuck::it ran more than %s, the limit of the lane or %d times its recorded duration, and the worker stopped it\n", stuck, limit, stuckFactor)
				}
				errs = append(errs, fmt.Errorf("stuck test %s", stuck), openErr, readErr)
				r.Outcomes[stuck] = "fail"
				var next []string
				for _, name := range remaining {
					if r.Outcomes[name] == "" {
						next = append(next, name)
					}
				}
				remaining = next
			}
			r.Seconds = time.Since(start).Seconds()
			if err := errors.Join(errs...); err != nil {
				r.Error = err.Error()
			}
			results[i] = r
		})
	}
	wg.Wait()
	var failures []error
	for _, r := range results {
		fmt.Fprintf(console, "worker %d: %d tests, %d CPUs, %.3fs, error=%q\n", r.Worker, len(r.Tests), r.CPUs, r.Seconds, r.Error)
		if r.Error != "" {
			failures = append(failures, fmt.Errorf("worker %d: %s", r.Worker, r.Error))
		}
	}
	data, err := json.MarshalIndent(results, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(c.output, "summary.json"), append(data, '\n'), 0o644)
	}
	return errors.Join(append(failures, err)...)
}

// stuckLimit is the time after which a test is stuck, or 0 when least is 0.
func stuckLimit(weights map[string]float64, name string, least time.Duration) time.Duration {
	if least <= 0 {
		return 0
	}
	return max(least, time.Duration(weights[name]*stuckFactor*float64(time.Second)))
}

// A watch follows the top-level tests of one worker process from the lines
// that the test binary writes, and finds a test that ran past its limit. A
// test that waits at t.Parallel does not run.
type watch struct {
	sync.Mutex
	running map[string]time.Time
	limit   func(name string) time.Duration
}

var testMarker = regexp.MustCompile(`^\x16?(=== RUN|=== CONT|=== PAUSE|--- PASS:|--- FAIL:|--- SKIP:)\s+(\S+)`)

func (w *watch) line(line []byte, now time.Time) {
	m := testMarker.FindSubmatch(line)
	if m == nil || strings.Contains(string(m[2]), "/") {
		return
	}
	w.Lock()
	defer w.Unlock()
	switch name := string(m[2]); string(m[1]) {
	case "=== RUN", "=== CONT":
		w.running[name] = now
	default:
		delete(w.running, name)
	}
}

func (w *watch) stuck(now time.Time) string {
	w.Lock()
	defer w.Unlock()
	for name, since := range w.running {
		if limit := w.limit(name); limit > 0 && now.Sub(since) > limit {
			return name
		}
	}
	return ""
}

// runTestStream runs the tests in one process. It returns the name of a test
// that it stopped as stuck, or "".
func runTestStream(ctx context.Context, c config, names []string, cpus, worker int, path string, console io.Writer, weights map[string]float64) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reader, writer, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer reader.Close()
	defer writer.Close()
	test := exec.CommandContext(ctx, c.binary,
		"-test.run="+exactPattern(names), "-test.v=test2json", "-test.count=1",
		"-test.timeout="+c.timeout.String(), "-test.parallel="+strconv.Itoa(cpus))
	test.Env = append(os.Environ(), "GOMAXPROCS="+strconv.Itoa(cpus))
	test.Stdout, test.Stderr = writer, writer
	isolate(test)
	formatter := exec.CommandContext(context.WithoutCancel(ctx), "gotestsum", "--format", c.format, "--jsonfile", path, "--raw-command", "--",
		"go", "tool", "test2json", "-t", "-p", fmt.Sprintf("worker-%d", worker))
	formatter.Env = test.Env
	lines, err := formatter.StdinPipe()
	if err != nil {
		return "", err
	}
	formatter.Stdout, formatter.Stderr = console, console
	isolate(formatter)
	if err := formatter.Start(); err != nil {
		return "", fmt.Errorf("start test formatter: %w", err)
	}
	if err := test.Start(); err != nil {
		lines.Close()
		return "", errors.Join(fmt.Errorf("start test binary: %w", err), formatter.Wait())
	}
	writer.Close()
	w := &watch{running: map[string]time.Time{}, limit: func(name string) time.Duration { return stuckLimit(weights, name, c.stuck) }}
	copied := make(chan error, 1)
	go func() {
		in := bufio.NewReader(reader)
		for {
			line, err := in.ReadBytes('\n')
			if len(line) > 0 {
				w.line(line, time.Now())
				if _, werr := lines.Write(line); werr != nil {
					copied <- werr
					return
				}
			}
			if err != nil {
				copied <- nil
				return
			}
		}
	}()
	stuck := ""
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var copyErr error
	for done := false; !done; {
		select {
		case copyErr = <-copied:
			done = true
		case now := <-tick.C:
			if stuck == "" {
				if stuck = w.stuck(now); stuck != "" {
					cancel()
				}
			}
		}
	}
	lines.Close()
	return stuck, errors.Join(test.Wait(), copyErr, formatter.Wait())
}
