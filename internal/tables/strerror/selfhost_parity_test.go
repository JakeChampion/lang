package strerror

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/tools/literate"
)

const selfHostSrc = "../../../compiler/asmcore.fern"

func readSelfHost(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(selfHostSrc)
	if err != nil {
		t.Fatalf("reading %s: %v", selfHostSrc, err)
	}
	return string(b)
}

func fernListBody(t *testing.T, src, name string) string {
	t.Helper()
	m := regexp.MustCompile(`(?s)(?:pub )?function ` + name + `\(\): (?:string|i32)\[\] \{\s*return \[(.*?)\];`).FindStringSubmatch(src)
	if m == nil {
		t.Fatalf("no %s() list found — the extraction pattern has gone stale, which would make this test vacuous", name)
	}
	return m[1]
}

func fernStrings(t *testing.T, src, name string) []string {
	t.Helper()
	var out []string
	for _, m := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(fernListBody(t, src, name), -1) {
		out = append(out, m[1])
	}
	return out
}

func fernInts(t *testing.T, src, name string) []int {
	t.Helper()
	var out []int
	for _, m := range regexp.MustCompile(`-?\d+`).FindAllString(fernListBody(t, src, name), -1) {
		n, err := strconv.Atoi(m)
		if err != nil {
			t.Fatalf("%s(): %q is not an integer", name, m)
		}
		out = append(out, n)
	}
	return out
}

func TestSelfHostTableMatches(t *testing.T) {
	src := readSelfHost(t)
	texts := fernStrings(t, src, "strerror_texts")
	darwinTexts := fernStrings(t, src, "strerror_texts_darwin")
	lists := map[string][]int{
		Linux:  fernInts(t, src, "strerror_linux"),
		Darwin: fernInts(t, src, "strerror_darwin"),
		Wasi:   fernInts(t, src, "strerror_wasi"),
	}
	carried := fernInts(t, src, "strerror_carried")
	if len(carried) != len(Table) {
		t.Fatalf("strerror_carried() has %d rows, Table has %d — regenerate with `go run ./internal/tables/strerror/gen_selfhost_lists`", len(carried), len(Table))
	}
	if len(texts) != len(Table) {
		t.Fatalf("strerror_texts() has %d rows, Table has %d — regenerate with `go run ./internal/tables/strerror/gen_selfhost_lists`", len(texts), len(Table))
	}
	if len(darwinTexts) != len(Table) {
		t.Fatalf("strerror_texts_darwin() has %d rows, Table has %d — regenerate with `go run ./internal/tables/strerror/gen_selfhost_lists`", len(darwinTexts), len(Table))
	}
	for os, nums := range lists {
		if len(nums) != len(Table) {
			t.Fatalf("strerror_%s() has %d rows, Table has %d — regenerate with `go run ./internal/tables/strerror/gen_selfhost_lists`", os, len(nums), len(Table))
		}
	}
	for i, e := range Table {
		if texts[i] != e.Text {
			t.Errorf("row %d (%s): the self-host says %q, Table says %q", i, e.Name, texts[i], e.Text)
		}
		if want := e.TextFor(Darwin); darwinTexts[i] != want {
			t.Errorf("row %d (%s) on darwin: the self-host says %q, Table says %q", i, e.Name, darwinTexts[i], want)
		}
		for os, nums := range lists {
			if nums[i] != e.Number(os) {
				t.Errorf("row %d (%s) on %s: the self-host says %d, Table says %d", i, e.Name, os, nums[i], e.Number(os))
			}
		}
		if carried[i] != e.Carried() {
			t.Errorf("row %d (%s): the self-host carries %d, Table carries %d", i, e.Name, carried[i], e.Carried())
		}
	}
}

func TestStdErrnoMatches(t *testing.T) {
	const stdErrnoSrc = "../../stdlib/std/errno.fern"
	b, err := literate.ReadFile(stdErrnoSrc)
	if err != nil {
		t.Fatalf("reading %s: %v", stdErrnoSrc, err)
	}
	got := map[string]int{}
	var order []string
	for _, m := range regexp.MustCompile(`(?m)^pub const (\w+): i32 = (\d+);`).FindAllStringSubmatch(string(b), -1) {
		n, err := strconv.Atoi(m[2])
		if err != nil {
			t.Fatalf("%s: %q is not an integer", m[1], m[2])
		}
		if _, dup := got[m[1]]; dup {
			t.Errorf("std/errno declares %s twice", m[1])
		}
		got[m[1]] = n
		order = append(order, m[1])
	}
	if len(got) == 0 {
		t.Fatalf("no `pub const` found in %s — the extraction pattern has gone stale, which would make this test vacuous", stdErrnoSrc)
	}
	for i, e := range Table {
		n, ok := got[e.Name]
		if !ok {
			t.Errorf("std/errno has no %s — regenerate with `go run ./internal/tables/strerror/gen_selfhost_lists`", e.Name)
			continue
		}
		if n != e.Carried() {
			t.Errorf("std/errno says %s = %d, Table carries %d", e.Name, n, e.Carried())
		}
		if i < len(order) && order[i] != e.Name {
			t.Errorf("std/errno's constant %d is %s, Table's row %d is %s — keep the table's order", i, order[i], i, e.Name)
		}
		delete(got, e.Name)
	}
	for name := range got {
		t.Errorf("std/errno declares %s, which Table does not carry", name)
	}
}

func TestStdErrnoFromHostMatches(t *testing.T) {
	b, err := literate.ReadFile("../../stdlib/std/errno.fern")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	lists := map[string][]int{
		Darwin: fernInts(t, src, "__darwin_errnos"),
		Wasi:   fernInts(t, src, "__wasi_errnos"),
	}
	carried := fernInts(t, src, "__carried_errnos")
	if len(carried) != len(Table) || len(lists[Darwin]) != len(Table) || len(lists[Wasi]) != len(Table) {
		t.Fatalf("std/errno's from_host tables have %d, %d and %d rows, Table has %d — regenerate with `go run ./internal/tables/strerror/gen_selfhost_lists`", len(lists[Darwin]), len(lists[Wasi]), len(carried), len(Table))
	}
	for i, e := range Table {
		for os, nums := range lists {
			if nums[i] != e.Number(os) {
				t.Errorf("row %d (%s) on %s: std/errno says %d, Table says %d", i, e.Name, os, nums[i], e.Number(os))
			}
		}
		if carried[i] != e.Carried() {
			t.Errorf("row %d (%s): std/errno carries %d, Table carries %d", i, e.Name, carried[i], e.Carried())
		}
	}
}

func TestStdErrnoTextsMatch(t *testing.T) {
	b, err := literate.ReadFile("../../stdlib/std/errno.fern")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	texts := map[string][]string{
		Linux:  fernStrings(t, src, "__texts"),
		Darwin: fernStrings(t, src, "__darwin_texts"),
	}
	for os, rows := range texts {
		if len(rows) != len(Table) {
			t.Fatalf("std/errno has %d texts for %s, Table has %d rows — regenerate with `go run ./internal/tables/strerror/gen_selfhost_lists`", len(rows), os, len(Table))
		}
		for i, e := range Table {
			if want := e.TextFor(os); rows[i] != want {
				t.Errorf("row %d (%s) on %s: std/errno says %q, Table says %q", i, e.Name, os, rows[i], want)
			}
		}
	}
	m := regexp.MustCompile(`(?s)if \(darwin\) \{\s*return "([^"]*)" \+ n\.to_string\(\);\s*\}\s*return "([^"]*)" \+ n\.to_string\(\);`).FindStringSubmatch(src)
	if m == nil {
		t.Fatal("no unknown-error text found in std/errno — the extraction pattern has gone stale")
	}
	if m[1] != DarwinUnknownPrefix {
		t.Errorf("std/errno says %q on darwin, Go says %q", m[1], DarwinUnknownPrefix)
	}
	if m[2] != UnknownPrefix {
		t.Errorf("std/errno says %q off darwin, Go says %q", m[2], UnknownPrefix)
	}
}

func TestSelfHostUnknownPrefixMatches(t *testing.T) {
	src := readSelfHost(t)
	m := regexp.MustCompile(`(?s)pub function strerror_unknown_prefix\(t: string\): string \{.*?if \(t == "arm64-darwin"\) \{\s*return "([^"]*)";\s*\}\s*return "([^"]*)";`).FindStringSubmatch(src)
	if m == nil {
		t.Fatalf("no strerror_unknown_prefix() found in %s — the extraction pattern has gone stale, which would make this test vacuous", selfHostSrc)
	}
	if m[1] != DarwinUnknownPrefix {
		t.Errorf("the self-host says %q on darwin, Go says %q", m[1], DarwinUnknownPrefix)
	}
	if m[2] != UnknownPrefix {
		t.Errorf("the self-host says %q off darwin, Go says %q", m[2], UnknownPrefix)
	}

	for group, prefix := range map[string]string{"linux": UnknownPrefix, "arm64-darwin": DarwinUnknownPrefix} {
		path := "../../../compiler/runtime/" + group + "/__fern_io_error.fern"
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for index, value := range []byte(prefix) {
			store := regexp.MustCompile(`__raw_store8\(buf,\s*` + strconv.Itoa(index) + `,\s*` + strconv.Itoa(int(value)) + `\)`)
			if !store.Match(body) {
				t.Errorf("%s does not store byte %d of %q", path, index, prefix)
			}
		}
		for _, entry := range Table {
			number := entry.Number(Linux)
			if group == "arm64-darwin" {
				number = entry.Number(Darwin)
			}
			if number == 0 || number == 2 || number == 4 || number == 13 || number == 17 || entry.Name == "EILSEQ" {
				continue
			}
			text := entry.Text
			if group == "arm64-darwin" {
				text = entry.TextFor(Darwin)
			}
			if !strings.Contains(string(body), "return Other(path, "+strconv.Quote(text)+", "+strconv.Itoa(entry.Carried())+");") {
				t.Errorf("%s does not contain the error text and portable number for %s", path, entry.Name)
			}
		}
	}
}

func TestSelfHostWasiErrorCodesMatch(t *testing.T) {
	got := fernInts(t, readSelfHost(t), "wasi_error_code_errnos")
	if len(got) != len(WasiErrorCodes) {
		t.Fatalf("wasi_error_code_errnos() has %d entries, WasiErrorCodes has %d — regenerate with `go run ./internal/tables/strerror/gen_selfhost_lists`", len(got), len(WasiErrorCodes))
	}
	for i, ec := range WasiErrorCodes {
		if want := Number(Wasi, ec.Errno); got[i] != want {
			t.Errorf("error-code %d (%s): the self-host translates to %d, want %s = %d", i, ec.Code, got[i], ec.Errno, want)
		}
	}
}
