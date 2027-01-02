package e2ecompiler

import (
	"bufio"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// lspLive is a server with FERN_DEBUG_LSP, which writes to stderr what each
// check changed.
type lspLive struct {
	lspTalk
	trace chan string
	// near counts the quick checks that read only the changed functions and the
	// facts of the others.
	near *int
}

func startLiveLSP(t *testing.T, cmd *exec.Cmd) lspLive {
	t.Helper()
	r, w := io.Pipe()
	cmd.Env = append(os.Environ(), "FERN_DEBUG_LSP=1")
	cmd.Stderr = w
	trace := make(chan string, 1024)
	t.Cleanup(func() { _ = w.Close() })
	go func() {
		for lines := bufio.NewScanner(r); lines.Scan(); {
			trace <- lines.Text()
		}
	}()
	return lspLive{lspTalk: startLSP(t, cmd), trace: trace, near: new(int)}
}

func (l lspLive) traced() string {
	l.t.Helper()
	select {
	case s := <-l.trace:
		return s
	case <-time.After(2 * time.Minute):
		l.t.Fatal("the server wrote no trace for two minutes")
	}
	panic("unreachable")
}

// checks sends a change, and gives what the quick check and the full check of
// it published. quick is nil when no quick check ran. A check that publishes
// nothing gives the diagnostics before it.
func (l lspLive) checks(m lspMsg, before []placed) (quick, full []placed) {
	l.t.Helper()
	l.send(m)
	now := before
	for {
		kind := l.traced()
		if kind == "lsp: near" {
			*l.near++
			continue
		}
		if kind == "lsp: loaded" {
			continue
		}
		switch l.traced() {
		case "lsp: new diagnostics":
			now = placements([]lspPublish{l.publish()})[0]
		case "lsp: no change":
		default:
			l.t.Fatalf("the trace after %q does not say what changed", kind)
		}
		if kind != "lsp: quick check" {
			return quick, now
		}
		quick = now
	}
}

// loaded reads the trace of the load that makes a document live.
func (l lspLive) loaded() {
	l.t.Helper()
	if s := l.traced(); s != "lsp: loaded" {
		l.t.Fatalf("the trace is %q, want a load", s)
	}
}

func lspChangeRange(uri string, r lspRange, text string) lspMsg {
	return lspMsg{"method": "textDocument/didChange", "params": lspMsg{"textDocument": lspMsg{"uri": uri, "version": 2}, "contentChanges": []lspMsg{{"range": r, "text": text}}}}
}

const liveLib = `pub function shown(n: i32): string {
  f"<{n}>"
}

function hidden(): i32 {
  1
}

pub function last[T](xs: T[], other: T): T {
  if xs.len() == 0 { other } else { xs[xs.len() - 1] }
}
`

const liveMain = `import "std/array";
import "./lib";

struct Item { name: string, size: i32 }

function total(items: Item[]): i32 {
  let n = 0;
  for it in items {
    n += it.size;
  }
  n
}

function (own it: Item) renamed(name: string): Item {
  Item { ...it, name: name }
}

function names(items: Item[]): string[] {
  items.map((it: Item): string => it.name)
}

function main(): i32 {
  let one = Item { name: "a", size: 1 };
  let items = [one.renamed("b")];
  print(lib.shown(total(items)));
  print(names(items)[0]);
  lib.last([1, 2], 0) - 2
}
`

// An edit in the body of a function or of a declaration gets a quick check,
// which finds what the full check finds. An edit of a declaration and a parse
// error need a new load of the document.
func TestSelfHostLSPQuickCheckX86_64(t *testing.T) {
	s := buildLSPServers(t)
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"lib.fern": liveLib, "main.fern": liveMain})
	uri := fileURI(filepath.Join(dir, "main.fern"))
	talk := startLiveLSP(t, s.selfHost())
	if _, got := talk.checks(lspOpen(uri, liveMain), []placed{}); len(got) != 0 {
		t.Fatalf("the program has findings: %+v", got)
	}
	talk.loaded()

	with := func(old, new string) string {
		if strings.Count(liveMain, old) != 1 {
			t.Fatalf("%q is not in the program once", old)
		}
		return strings.Replace(liveMain, old, new, 1)
	}
	at := func(code string, l0, c0, l1, c1 int) placed { return placed{span(l0, c0, l1, c1), 1, "fern", code} }
	before := []placed{}
	for _, c := range []struct {
		name  string
		msg   lspMsg
		quick bool
		load  bool
		want  []placed
	}{
		{"a wrong type", lspChange(uri, with("    n += it.size;\n", "    n += it.name;\n")), true, false, []placed{at("E009", 8, 6, 8, 7)}},
		{"its repair", lspChange(uri, liveMain), true, false, []placed{}},
		{"two lines and an unknown name", lspChange(uri, with("  let n = 0;\n", "  let n = 0;\n  let m = 1;\n  n += k;\n")), true, false, []placed{at("E001", 8, 7, 8, 8)}},
		{"the next function keeps its findings", lspChange(uri, strings.Replace(with("  let n = 0;\n", "  let n = 0;\n  let m = 1;\n  n += k;\n"), "=> it.name", "=> it.nam", 1)), true, false, []placed{at("E001", 8, 7, 8, 8), at("E043", 20, 36, 20, 37)}},
		{"the repair of the first moves the second", lspChange(uri, with("=> it.name", "=> it.nam")), true, false, []placed{at("E043", 18, 36, 18, 37)}},
		{"both are good", lspChange(uri, liveMain), true, false, []placed{}},
		{"a moved value", lspChange(uri, with("  print(lib.shown", "  print(one.name);\n  print(lib.shown")), true, false, []placed{at("E051", 23, 15, 23, 16)}},
		{"a private name", lspChange(uri, with("lib.last([1, 2], 0)", "lib.hidden()")), true, false, []placed{at("E087", 26, 5, 26, 6)}},
		{"a parse error", lspChange(uri, with("  let n = 0;\n", "  let n = ;\n")), true, false, []placed{at("P001", 6, 10, 6, 11)}},
		{"a good text", lspChange(uri, liveMain), true, false, []placed{}},
		{"a range", lspChangeRange(uri, span(22, 36, 22, 37), "x"), true, false, []placed{at("E001", 22, 36, 22, 37)}},
		{"its repair as a range", lspChangeRange(uri, span(22, 36, 22, 37), "1"), true, false, []placed{}},
		{"a brace that is not closed", lspChange(uri, with("  for it in items {\n", "  if n == 0 {\n  for it in items {\n")), true, false, nil},
		{"the brace closed", lspChange(uri, with("    n += it.size;\n  }\n", "    n += it.siz;\n  }\n")), true, false, []placed{at("E043", 8, 11, 8, 12)}},
		{"a signature", lspChange(uri, with("function total(items: Item[])", "function total(items: i32[])")), true, true, []placed{at("E043", 8, 11, 8, 12), at("E038", 24, 24, 24, 25)}},
		{"a space in its body", lspChange(uri, with("function total(items: Item[]): i32 {", "function total(items: i32[]): i32 { ")), true, false, []placed{at("E043", 8, 11, 8, 12), at("E038", 24, 24, 24, 25)}},
		{"a field", lspChange(uri, with("size: i32 }", "sizes: i32 }")), true, true, nil},
		{"a struct twice", lspChange(uri, with("struct Item {", "struct Item { name: string, size: i32 }\n\nstruct Item {")), true, true, []placed{at("E006", 5, 0, 5, 1)}},
		{"a result of main", lspChange(uri, with("main(): i32 {", "main(): Item {")), true, true, nil},
		{"and a space in main", lspChange(uri, with("main(): i32 {", "main(): Item { ")), true, false, nil},
		{"a function twice", lspChange(uri, with("function main()", "function names(): i32 { 1 }\n\nfunction main()")), true, true, nil},
		{"a new import", lspChange(uri, with("import \"./lib\";", "import \"./lib\";\nimport \"std/option\";")), false, true, nil},
		{"live again", lspChange(uri, with("  let n = 0;\n", "  let n = q;\n")), false, true, []placed{at("E001", 6, 10, 6, 11)}},
		{"and quick", lspChange(uri, liveMain), true, false, []placed{}},
	} {
		quick, full := talk.checks(c.msg, before)
		if c.load {
			talk.loaded()
		}
		before = full
		if (quick != nil) != c.quick {
			t.Errorf("%s: a quick check ran: %v, want %v", c.name, quick != nil, c.quick)
		}
		if c.quick && !reflect.DeepEqual(quick, full) {
			t.Errorf("%s: the quick check published %+v\nthe full check      %+v", c.name, quick, full)
		}
		if c.want != nil && !reflect.DeepEqual(full, c.want) {
			t.Errorf("%s: published %+v\nwant      %+v", c.name, full, c.want)
		}
	}
	if code := talk.end(); code != 0 {
		t.Errorf("exit after shutdown = %d, want 0", code)
	}
}

const factsMain = `struct Pair { a: string[], b: string[] }

function first(p: Pair): string[] {
  p.a
}

function kept(own p: Pair, n: i32): string[] {
  if n > 0 {
    return kept(p, n - 1);
  }
  let out = first(p);
  out.append("x")
}

function stop(n: i32): i32 {
  if n > 3 {
    exit(n);
  }
  n
}

struct Row { cell: string }

function (r: Row) to_string(): string {
  r.cell
}

function counted(n: i32): string {
  if n > 2 {
    return counted(n - 2);
  }
  n.to_string()
}

function main(): i32 {
  let p = Pair { a: ["a"], b: ["b"] };
  print(f"{Row { cell: "c" }.to_string()} {counted(4)}");
  print(f"{kept(p, 2).len()}");
  stop(1) - 1
}
`

// A quick check takes what it needs of the unchanged functions from the last
// full check. It reads their bodies when a changed function calls a function
// that reaches it, and its facts are not the same any more.
func TestSelfHostLSPNearCheckX86_64(t *testing.T) {
	s := buildLSPServers(t)
	uri := fileURI(filepath.Join(t.TempDir(), "main.fern"))
	talk := startLiveLSP(t, s.selfHost())
	_, before := talk.checks(lspOpen(uri, factsMain), []placed{})
	if len(before) != 0 {
		t.Fatalf("the program has findings: %+v", before)
	}
	talk.loaded()
	with := func(edits ...string) string {
		text := factsMain
		for i := 0; i < len(edits); i += 2 {
			if strings.Count(text, edits[i]) != 1 {
				t.Fatalf("%q is not in the program once", edits[i])
			}
			text = strings.Replace(text, edits[i], edits[i+1], 1)
		}
		return text
	}
	added := []string{"function main()", "struct More { n: i32 }\n\nfunction main()", "stop(1) - 1", "stop(1) - \"a\""}
	for _, c := range []struct {
		name string
		text string
		near bool
		load bool
	}{
		{"a caller", with("stop(1) - 1", "stop(1) - 2"), true, false},
		{"its repair", factsMain, true, false},
		{"other facts that no other function sees", with("  p.a\n", "  [p.b[0]]\n"), true, false},
		{"its repair", factsMain, true, false},
		{"other facts that reach the function itself", with("  p.a\n", "  kept(p, 0)\n"), false, false},
		{"its repair", factsMain, true, false},
		{"a call of a method that shares its name", with("counted(n - 2)", "counted(n - 3)"), true, false},
		{"its repair", factsMain, true, false},
		{"a struct and an error", with(added...), true, true},
		{"an edit of a document with an error", with(append(added, "  let out = first(p);", "  let out = first(q);")...), true, false},
		{"its repair", with(added...), true, false},
	} {
		n := *talk.near
		quick, full := talk.checks(lspChange(uri, c.text), before)
		if c.load {
			talk.loaded()
		} else if !reflect.DeepEqual(quick, full) {
			t.Errorf("%s: the quick check published %+v\nthe full check      %+v", c.name, quick, full)
		}
		if got := *talk.near > n; got != c.near {
			t.Errorf("%s: the quick check used the facts: %v, want %v", c.name, got, c.near)
		}
		t.Logf("%s: %+v", c.name, full)
		before = full
	}
	if code := talk.end(); code != 0 {
		t.Errorf("exit after shutdown = %d, want 0", code)
	}
}

// An edit that takes the result `never` from a function changes the findings of
// its callers.
func TestSelfHostLSPQuickCheckNeverX86_64(t *testing.T) {
	const good = `function stop(n: i32): never {
  exit(n)
}

function main(): i32 {
  stop(3);
}
`
	s := buildLSPServers(t)
	uri := fileURI(filepath.Join(t.TempDir(), "main.fern"))
	talk := startLiveLSP(t, s.selfHost())
	if _, got := talk.checks(lspOpen(uri, good), []placed{}); len(got) != 0 {
		t.Fatalf("the program has findings: %+v", got)
	}
	talk.loaded()
	before := []placed{}
	for _, c := range []struct {
		text, code string
	}{{strings.Replace(good, "never", "()", 1), "E052"}, {good, ""}} {
		quick, full := talk.checks(lspChange(uri, c.text), before)
		talk.loaded()
		before = full
		if !reflect.DeepEqual(quick, full) {
			t.Errorf("the quick check published %+v\nthe full check      %+v", quick, full)
		}
		if (c.code == "") != (len(full) == 0) || len(full) > 0 && full[0].Code != c.code {
			t.Errorf("published %+v, want the code %q", full, c.code)
		}
	}
	if code := talk.end(); code != 0 {
		t.Errorf("exit after shutdown = %d, want 0", code)
	}
}

var liveToken = regexp.MustCompile(`[A-Za-z_]\w*|\d+|"[^"]*"|[=!<>]=|&&|\|\||[+\-*/<>]`)

// A line of a function, or of a variant of an enum.
var liveDecl = regexp.MustCompile(`function|^  [A-Z]\w*(\(.*\))?,`)

// liveEdit gives a text with one changed line: a word that another word of its
// kind replaced, or a line that went, came or came twice. The line is in a body,
// or in a declaration with decl.
func liveEdit(r *rand.Rand, text string, decl bool) string {
	kind := func(w string) int {
		switch {
		case slices.Contains([]string{"let", "if", "for", "while", "in", "return", "else", "match", "function"}, w):
			return 0
		case regexp.MustCompile(`^[A-Za-z_]`).MatchString(w):
			return 1
		case regexp.MustCompile(`^\d`).MatchString(w):
			return 2
		}
		return 3
	}
	lines := strings.Split(text, "\n")
	for {
		i := r.Intn(len(lines))
		body := strings.HasPrefix(lines[i], "  ") && !liveDecl.MatchString(lines[i])
		if body == decl || len(lines[i]) < 2 || strings.HasPrefix(lines[i], "//") {
			continue
		}
		switch n := r.Intn(8); n {
		case 0:
			lines = slices.Delete(lines, i, i+1)
		case 1:
			lines = slices.Insert(lines, i, lines[i])
		case 2:
			if other := lines[r.Intn(len(lines))]; strings.HasPrefix(other, "  ") {
				lines = slices.Insert(lines, i, other)
			}
		default:
			words := liveToken.FindAllStringIndex(lines[i], -1)
			near := liveToken.FindAllString(strings.Join(lines[max(0, i-20):min(len(lines), i+20)], "\n"), -1)
			if len(words) == 0 {
				continue
			}
			w, by := words[r.Intn(len(words))], near[r.Intn(len(near))]
			if old := lines[i][w[0]:w[1]]; old == by || kind(old) == 0 || kind(old) != kind(by) {
				continue
			}
			lines[i] = lines[i][:w[0]] + by + lines[i][w[1]:]
		}
		return strings.Join(lines, "\n")
	}
}

// The quick check of a random edit finds what the full check finds. The edits
// build on each other until one does not parse or needs more than the facts.
func TestSelfHostLSPRandomEditsX86_64(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "lsp", "live.fern"))
	if err != nil {
		t.Fatal(err)
	}
	s := buildLSPServers(t)
	uri := fileURI(filepath.Join(t.TempDir(), "live.fern"))
	talk := startLiveLSP(t, s.selfHost())
	good := string(src)
	_, found := talk.checks(lspOpen(uri, good), []placed{})
	if len(found) != 0 {
		t.Fatalf("the program has findings: %+v", found)
	}
	talk.loaded()

	r := rand.New(rand.NewSource(1))
	text, quick := good, 0
	for i := range 250 {
		next := liveEdit(r, text, i%3 == 0)
		if next == text {
			continue
		}
		before := *talk.near
		got, full := talk.checks(lspChange(uri, next), found)
		found = full
		if got != nil {
			quick++
			if !reflect.DeepEqual(got, full) {
				t.Errorf("edit %d: the quick check published %+v\nthe full check %+v\nof the text\n%s", i, got, full, next)
			}
			text = next
		}
		if *talk.near == before || i%12 == 11 {
			if back, full := talk.checks(lspChange(uri, good), found); len(back)+len(full) > 0 {
				t.Fatalf("edit %d: the good text has the findings %+v and %+v", i, back, full)
			}
			text, found = good, []placed{}
		}
	}
	if *talk.near < 80 {
		t.Errorf("%d of 250 edits had a quick check that used the facts, want 80 or more", *talk.near)
	}
	if quick < 125 {
		t.Errorf("%d of 250 edits had a quick check, want 125 or more", quick)
	}
	if code := talk.end(); code != 0 {
		t.Errorf("exit after shutdown = %d, want 0", code)
	}
}
