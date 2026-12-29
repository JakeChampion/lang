package sourcelint

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestCheckerCorpusMatricesCoverEveryShard(t *testing.T) {
	readJobs := func(file string) map[string]string {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", ".github", "workflows", file))
		if err != nil {
			t.Fatal(err)
		}
		return jobBlocks(string(data))
	}
	units := readJobs("test-units.yml")
	if !strings.Contains(units["test"], `FERN_CHECK_CORPUS_SHARD: "0/4"`) {
		t.Fatal("the regular unit jobs must run corpus shard 0/4")
	}
	for _, required := range []string{
		`contains(fromJSON(inputs.groups || '["heavy","rest"]'), 'rest')`,
		`inputs.packages == '' || inputs.packages == '[]' || contains(fromJSON(inputs.packages), './cmd/fern')`,
		`host: [x86_64, aarch64]`,
		`-run '^TestEveryExampleChecks$' ./cmd/fern`,
		`-timeout 25m`,
	} {
		if !strings.Contains(units["check-corpus"], required) {
			t.Errorf("unit corpus jobs omit %q", required)
		}
	}
	selfhost := readJobs("test-e2e-selfhost.yml")
	for _, tc := range []struct {
		name  string
		job   string
		first int
		hosts string
	}{
		{"unit corpus", units["check-corpus"], 1, `host: [x86_64, aarch64]`},
		{"stdlib checker", selfhost["checker-stdlib"], 0, `host: ${{ fromJSON(inputs.extras && '["x86_64","aarch64"]' || '["x86_64"]') }}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(tc.job, tc.hosts) {
				t.Fatalf("corpus jobs must run on both native hosts: want %s", tc.hosts)
			}
			denom := regexp.MustCompile(`FERN_CHECK_CORPUS_SHARD: "\$\{\{ matrix.shard \}\}/([0-9]+)"`).FindStringSubmatch(tc.job)
			matrix := regexp.MustCompile(`shard: \[([^\]]+)\]`).FindStringSubmatch(tc.job)
			if denom == nil || matrix == nil {
				t.Fatal("missing corpus denominator or shard matrix")
			}
			count, _ := strconv.Atoi(denom[1])
			values := strings.Split(matrix[1], ",")
			if count != 4 || len(values)+tc.first != count {
				t.Fatalf("matrix %v and first %d do not cover denominator %d", values, tc.first, count)
			}
			for i, value := range values {
				if strings.TrimSpace(value) != strconv.Itoa(i+tc.first) {
					t.Fatalf("matrix does not select each corpus shard once: %v", values)
				}
			}
			if strings.Contains(tc.job, "- shard:") || strings.Contains(tc.job, "- { shard:") {
				t.Fatal("corpus matrix excludes a shard")
			}
		})
	}
	if !strings.Contains(selfhost["checker-stdlib"], "-test.timeout 28m") {
		t.Fatal("stdlib checker timeout changed")
	}
}

func TestStdTestCorpusMatrixCoversEveryShard(t *testing.T) {
	jobs := jobBlocks(readWorkflow(t, mustRepoRoot(t), "test-e2e-selfhost.yml"))
	job, mainOnly := jobs["selfhost-stdtest"], jobs["selfhost-stdtest-main-only"]
	for _, required := range []string{
		`FERN_STDTEST_SHARD: "${{ matrix.shard }}/${{ matrix.count }}"`,
		`name: selfhost-stdtest-${{ matrix.leg }}-${{ matrix.shard }}`,
	} {
		if !strings.Contains(job, required) || !strings.Contains(mainOnly, required) {
			t.Errorf("stdlib corpus jobs omit %q", required)
		}
	}
	if !strings.Contains(job, `slot: stdtest-${{ matrix.leg }}-${{ matrix.shard }}`) {
		t.Error("stdlib corpus jobs share a verdict cache slot")
	}
	if !strings.Contains(job, "steps: &stdtest-steps\n") || !strings.Contains(mainOnly, "steps: *stdtest-steps\n") {
		t.Error("the main-only stdlib legs do not run the steps of the other legs")
	}
	if strings.Contains(job, "inputs.extras") || !strings.Contains(mainOnly, "if: ${{ !cancelled() && inputs.extras && ") {
		t.Error("only the main-only stdlib legs may depend on inputs.extras")
	}
	expected := map[string]int{"x86-64": 8, "arm64": 8, "arm64-bidi": 1, "interp": 4, "x86-64-tls": 1, "x86-64-harden": 2, "arm64-harden": 4, "arm64-harden-bidi": 1, "x86-64-few-registers": 2, "arm64-tls": 1, "crypto-wasm": 1, "wasm": 7, "wasm-sanitize": 7, "wasm-harden": 7}
	onlyOnMain := map[string]bool{"x86-64-harden": true, "arm64-harden": true, "arm64-harden-bidi": true, "x86-64-few-registers": true, "wasm": true, "wasm-harden": true}
	rowRE := regexp.MustCompile(`\{ leg: ([a-z0-9-]+), shard: ([0-9]+), count: ([0-9]+) \}`)
	for _, row := range rowRE.FindAllStringSubmatch(job, -1) {
		if onlyOnMain[row[1]] {
			t.Errorf("a pull request starts the main-only leg %s", row[0])
		}
	}
	for _, row := range rowRE.FindAllStringSubmatch(mainOnly, -1) {
		if !onlyOnMain[row[1]] {
			t.Errorf("a pull request does not run the leg %s", row[0])
		}
	}
	rows := rowRE.FindAllStringSubmatch(job+mainOnly, -1)
	seen := map[string]bool{}
	for _, row := range rows {
		count, _ := strconv.Atoi(row[3])
		index, _ := strconv.Atoi(row[2])
		want, ok := expected[row[1]]
		key := row[1] + "/" + row[2]
		if !ok || count != want || index >= count || seen[key] {
			t.Errorf("invalid or duplicate stdlib corpus row %s", row[0])
		}
		seen[key] = true
	}
	for leg, count := range expected {
		for index := 0; index < count; index++ {
			key := leg + "/" + strconv.Itoa(index)
			if !seen[key] {
				t.Errorf("missing stdlib corpus shard %s", key)
			}
		}
	}
	if strings.Count(job, "-test.timeout 33m") != 12 {
		t.Error("stdlib corpus timeouts changed")
	}
}
