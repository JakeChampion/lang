package e2ecompiler

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

var navFiles = map[string]string{
	"shape.fern": `import "core/cmp";

// The area of a shape.
// It is not negative.
pub trait Area {
  function (self: Self) area(): i32;
  function (self: Self) twice(): i32 {
    self.area() * 2
  }
}

@derive(cmp.Eq)
pub struct Box { w: i32, h: i32 }

pub enum Kind { Flat, Solid(Box) }

impl Area for Box {
  function (self: Box) area(): i32 {
    self.w * self.h
  }
}

impl Area for i32 {
  function (self: i32) area(): i32 {
    self
  }
}

pub function (self: Box) wide(): bool {
  self.w > self.h
}

pub function unit(): Box {
  Box { w: 1, h: 1 }
}

pub function total[T: Area](xs: T[]): i32 {
  let n = 0;
  for x in xs {
    n += x.area();
  }
  n
}

pub function first(x: dyn Area): i32 {
  x.area()
}
`,
	"main.fern": `import "./shape";
import "std/option";
import "std/array";
import "std/option";

const SIDE: i32 = 3;

function make(n: i32): shape.Box {
  let b = shape.unit();
  shape.Box { ...b, w: n }
}

function find(k: shape.Kind): Option[shape.Box] {
  if let shape.Solid(b) = k {
    return Some(b);
  }
  None
}

function main(): i32 {
  let b = make(SIDE);
  let boxes = [b, make(2)];
  let found = find(shape.Solid(b));
  let n = shape.total(boxes) + b.area();
  print(f"{n} {found.is_some()} {make(4).wide()}");
  0
}

function other(): i32 {
  let make = 1;
  make
}
`,
	"doc.fern.md":           "# A document\n\nfunction words start this line of prose.\n\n```fern\n<<*>>=\nfunction one(): i32 {\n  <<body>>\n}\n\nfunction main(): i32 {\n  one()\n}\n```\n\nText.\n\n```fern\n<<body>>=\nlet a = [\n  1,\n  2,\n];\na[0]\n```\n",
	"sub/far.fern":          "pub function farBox(): i32 {\n  0\n}\n\npub opaque struct Hidden { a: i32 }\n\nfip function swap_boxes(): i32 {\n  0\n}\n",
	".cache/old.fern":       "function oldBox(): i32 { 0 }\n",
	"node_modules/old.fern": "function oldBox(): i32 { 0 }\n",
	"messy.fern":            "function a():i32{\n  1+2\n}\n\nfunction b(): i32 {\n  3\n}\n\nfunction c():i32{\n  4+5\n}\n\nfunction main(): i32 {\n  a() + b() + c()\n}\n",
}

// at gives the place of the mark `|` in the text around it.
func markAt(t *testing.T, file, around string) lspMsg {
	t.Helper()
	text := navFiles[file]
	i := strings.Index(text, strings.Replace(around, "|", "", 1))
	if i < 0 {
		t.Fatalf("%s does not have %q", file, around)
	}
	i += strings.Index(around, "|")
	return at(strings.Count(text[:i], "\n"), i-strings.LastIndex(text[:i], "\n")-1)
}

func rangeText(r lspRange) string {
	if r.Start.Line == r.End.Line {
		return fmt.Sprintf("%d:%d-%d", r.Start.Line, r.Start.Character, r.End.Character)
	}
	return fmt.Sprintf("%d:%d-%d:%d", r.Start.Line, r.Start.Character, r.End.Line, r.End.Character)
}

func navPlaces(t *testing.T, dir string, result json.RawMessage) []string {
	t.Helper()
	var places []struct {
		URI   string   `json:"uri"`
		Range lspRange `json:"range"`
		Kind  int      `json:"kind"`
	}
	decode(t, result, &places)
	out := []string{}
	for _, p := range places {
		text := rangeText(p.Range)
		if p.URI != "" {
			text = relFile(t, dir, p.URI) + " " + text
		}
		if p.Kind != 0 {
			text += fmt.Sprintf(" kind %d", p.Kind)
		}
		out = append(out, text)
	}
	return out
}

func TestSelfHostLSPNavigationX86_64(t *testing.T) {
	s := buildLSPServers(t)
	dir := t.TempDir()
	writeTree(t, dir, navFiles)
	box := []string{"shape.fern 12:11-14"}
	traitName := []string{"shape.fern 4:10-14", "shape.fern 16:5-9", "shape.fern 22:5-9", "shape.fern 36:22-26", "shape.fern 44:26-30"}
	area := []string{"shape.fern 5:24-28", "shape.fern 7:9-13", "shape.fern 17:23-27", "shape.fern 23:23-27", "shape.fern 39:11-15", "shape.fern 45:4-8"}
	impls := []string{"shape.fern 16:0-4", "shape.fern 22:0-4"}
	methods := []string{"shape.fern 17:23-27", "shape.fern 23:23-27"}
	asks := []struct {
		method, file, around string
		want                 []string
	}{
		{"typeDefinition", "main.fern", "let b| = make", box},
		{"typeDefinition", "main.fern", "let bo|xes", box},
		{"typeDefinition", "main.fern", "[b|, make(2)", box},
		{"typeDefinition", "main.fern", "let fou|nd", box},
		{"typeDefinition", "main.fern", "= ma|ke(SIDE)", box},
		{"typeDefinition", "main.fern", "find(k|: shape", []string{"shape.fern 14:9-13"}},
		{"typeDefinition", "main.fern", "shape.B|ox {", box},
		{"typeDefinition", "main.fern", "let n| = shape", []string{}},
		{"typeDefinition", "shape.fern", "(x|: dyn Area)", []string{"shape.fern 4:10-14"}},
		{"typeDefinition", "shape.fern", "  x|.area()\n}", []string{"shape.fern 4:10-14"}},
		{"implementation", "shape.fern", "trait Ar|ea", impls},
		{"implementation", "shape.fern", "T: Ar|ea", impls},
		{"implementation", "shape.fern", "struct Bo|x", impls[:1]},
		{"implementation", "shape.fern", "(self: Self) ar|ea", methods},
		{"implementation", "shape.fern", "n += x.ar|ea()", methods},
		{"implementation", "shape.fern", "function un|it", []string{}},
		{"references", "shape.fern", "trait Ar|ea", traitName},
		{"references", "shape.fern", "dyn Ar|ea", traitName},
		{"references", "shape.fern", "(self: Self) ar|ea", area},
		{"references", "shape.fern", "(self: i32) ar|ea", area},
		{"references", "shape.fern", "x.area|()\n}", area},
		{"documentHighlight", "main.fern", "function ma|ke", []string{"7:9-13 kind 3", "20:10-14 kind 2", "21:18-22 kind 2", "24:33-37 kind 2"}},
		{"documentHighlight", "main.fern", "let ma|ke = 1", []string{"29:6-10 kind 3", "30:2-6 kind 2"}},
		{"documentHighlight", "main.fern", "shape.uni|t()", []string{"8:16-20 kind 2"}},
	}
	var probes []lspProbe
	for _, a := range asks {
		probes = append(probes, lspProbe{a.method + "/" + a.around, "textDocument/" + a.method, a.file, markAt(t, a.file, a.around), func(t *testing.T, result json.RawMessage) {
			if got := navPlaces(t, dir, result); !reflect.DeepEqual(got, a.want) {
				t.Errorf("got %q, want %q", got, a.want)
			}
		}})
	}
	definition := func(around, want string) {
		probes = append(probes, lspProbe{"definition/" + around, "textDocument/definition", "shape.fern", markAt(t, "shape.fern", around), func(t *testing.T, result json.RawMessage) {
			if got := navPlaces(t, dir, json.RawMessage("["+string(result)+"]")); len(got) != 1 || got[0] != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}})
	}
	definition("impl Ar|ea for Box", "shape.fern 4:10-14")
	definition("dyn Ar|ea", "shape.fern 4:10-14")
	definition("n += x.ar|ea", "shape.fern 5:24-28")
	definition("x.ar|ea()\n}", "shape.fern 5:24-28")
	hover := func(around, want string) {
		probes = append(probes, lspProbe{"hover/" + around, "textDocument/hover", "shape.fern", markAt(t, "shape.fern", around), func(t *testing.T, result json.RawMessage) {
			if !strings.Contains(string(result), want) {
				t.Errorf("got %s, want %q in it", result, want)
			}
		}})
	}
	hover("T: Ar|ea", `trait Area { function area(): i32; function twice(): i32 }`)
	hover("n += x.ar|ea", `(method on T) function area(): i32`)
	hover("x.ar|ea()\n}", `(method on dyn Area) function area(): i32`)
	rename := func(file, around, want string) {
		probes = append(probes, lspProbe{"prepareRename/" + around, "textDocument/prepareRename", file, markAt(t, file, around), func(t *testing.T, result json.RawMessage) {
			var r struct {
				Range       lspRange `json:"range"`
				Placeholder string   `json:"placeholder"`
			}
			got := "null"
			if string(result) != "null" {
				decode(t, result, &r)
				got = rangeText(r.Range) + " " + r.Placeholder
			}
			if got != want {
				t.Errorf("got %s, want %s", got, want)
			}
		}})
	}
	rename("main.fern", "= mak|e(SIDE)", "20:10-14 make")
	rename("main.fern", "shape.to|tal", "23:16-21 total")
	rename("main.fern", "found.is_s|ome", "null")
	rename("main.fern", "Some|(b)", "null")
	rename("shape.fern", "cmp.E|q", "null")
	probeLSP(t, s, dir, []string{"main.fern", "shape.fern"}, probes)
}

type navItem struct {
	Name   string          `json:"name"`
	Detail string          `json:"detail"`
	Kind   int             `json:"kind"`
	URI    string          `json:"uri"`
	Range  lspRange        `json:"range"`
	Name0  lspRange        `json:"selectionRange"`
	Data   json.RawMessage `json:"data"`
}

func TestSelfHostLSPCallHierarchyX86_64(t *testing.T) {
	s := buildLSPServers(t)
	dir := t.TempDir()
	writeTree(t, dir, navFiles)
	asks := []struct {
		around   string
		file     string
		item     string
		in, outs []string
	}{
		{"function ma|ke", "main.fern", "make function make(i32): shape.Box 12 main.fern 7:0-10:1 7:9-13",
			[]string{"main main.fern 20:10-14 21:18-22 24:33-37"}, []string{"unit shape.fern 8:16-20"}},
		{"function ma|in", "main.fern", "main function main(): i32 12 main.fern 19:0-26:1 19:9-13",
			[]string{}, []string{"make main.fern 20:10-14 21:18-22 24:33-37", "find main.fern 22:14-18", "total shape.fern 23:16-21", "area shape.fern 23:33-37", "is_some option.fern.md 24:21-28", "wide shape.fern 24:41-45"}},
		{"b.ar|ea()", "main.fern", "area function area(): i32 6 shape.fern 17:2-19:3 17:23-27",
			[]string{"main main.fern 23:33-37", "twice shape.fern 7:9-13", "total shape.fern 39:11-15", "first shape.fern 45:4-8"}, []string{}},
		{"(self: Self) ar|ea", "shape.fern", "area function area(): i32 6 shape.fern 5:2-36 5:24-28",
			[]string{"twice shape.fern 7:9-13", "total shape.fern 39:11-15", "first shape.fern 45:4-8"}, []string{}},
		{"let b|oxes", "main.fern", "", nil, nil},
		{"struct Bo|x", "shape.fern", "", nil, nil},
	}
	var probes []lspProbe
	items := make([][]navItem, len(asks))
	for i, a := range asks {
		probes = append(probes, lspProbe{"prepare/" + a.around, "textDocument/prepareCallHierarchy", a.file, markAt(t, a.file, a.around), func(t *testing.T, result json.RawMessage) {
			if string(result) != "null" {
				decode(t, result, &items[i])
			}
			got := ""
			for _, it := range items[i] {
				got += fmt.Sprintf("%s %s %d %s %s %s", it.Name, it.Detail, it.Kind, relFile(t, dir, it.URI), rangeText(it.Range), rangeText(it.Name0))
			}
			if got != a.item {
				t.Errorf("got %q, want %q", got, a.item)
			}
		}})
	}
	probeLSP(t, s, dir, []string{"main.fern", "shape.fern"}, probes)
	if t.Failed() {
		return
	}
	probes = nil
	for i, a := range asks {
		if a.item == "" {
			continue
		}
		side := func(name, key string, want []string) {
			probes = append(probes, lspProbe{name + "/" + a.around, "callHierarchy/" + name, a.file, lspMsg{"item": items[i][0]}, func(t *testing.T, result json.RawMessage) {
				var calls []struct {
					From       navItem    `json:"from"`
					To         navItem    `json:"to"`
					FromRanges []lspRange `json:"fromRanges"`
				}
				decode(t, result, &calls)
				got := []string{}
				for _, c := range calls {
					it := c.From
					if key == "to" {
						it = c.To
					}
					text := it.Name + " " + filepath.Base(it.URI)
					for _, r := range c.FromRanges {
						text += " " + rangeText(r)
					}
					got = append(got, text)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("got %q, want %q", got, want)
				}
			}})
		}
		side("incomingCalls", "from", a.in)
		side("outgoingCalls", "to", a.outs)
	}
	probeLSP(t, s, dir, []string{"main.fern", "shape.fern"}, probes)
}

func TestSelfHostLSPFoldingAndEditsX86_64(t *testing.T) {
	s := buildLSPServers(t)
	dir := t.TempDir()
	writeTree(t, dir, navFiles)
	type fold struct {
		Start int    `json:"startLine"`
		End   int    `json:"endLine"`
		Kind  string `json:"kind"`
	}
	var probes []lspProbe
	folds := func(file string, want ...string) {
		probes = append(probes, lspProbe{"fold/" + file, "textDocument/foldingRange", file, nil, func(t *testing.T, result json.RawMessage) {
			var rs []fold
			decode(t, result, &rs)
			slices.SortFunc(rs, func(a, b fold) int { return a.Start - b.Start })
			got := []string{}
			for _, r := range rs {
				got = append(got, strings.TrimSpace(fmt.Sprintf("%d-%d %s", r.Start, r.End, r.Kind)))
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		}})
	}
	folds("main.fern", "0-3 imports", "7-9", "12-16", "13-14", "19-25", "28-30")
	folds("shape.fern", "2-3 comment", "4-8", "6-7", "16-19", "17-18", "22-25", "23-24", "28-29", "32-33", "36-41", "38-39", "44-45")
	folds("doc.fern.md", "6-7", "10-11", "19-21")

	// edits applies the edits of a request to the text of a file.
	edits := func(name, method, file string, params lspMsg, want string, edits func(*testing.T, json.RawMessage) []lspEdit) {
		probes = append(probes, lspProbe{name, method, file, params, func(t *testing.T, result json.RawMessage) {
			lines := strings.SplitAfter(navFiles[file], "\n")
			es := edits(t, result)
			slices.SortFunc(es, func(a, b lspEdit) int { return b.Range.Start.Line - a.Range.Start.Line })
			for _, e := range es {
				if e.Range.Start.Character != 0 || e.Range.End.Character != 0 {
					t.Fatalf("the edit %+v does not have whole lines", e)
				}
				lines = slices.Replace(lines, e.Range.Start.Line, e.Range.End.Line, e.NewText)
			}
			if got := strings.Join(lines, ""); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}})
	}
	format := func(name string, l0, l1, c1 int, want string) {
		params := lspMsg{"range": lspRange{lspPos{l0, 0}, lspPos{l1, c1}}, "options": lspMsg{"tabSize": 2, "insertSpaces": true}}
		edits(name, "textDocument/rangeFormatting", "messy.fern", params, want, func(t *testing.T, result json.RawMessage) []lspEdit {
			var es []lspEdit
			decode(t, result, &es)
			return es
		})
	}
	messy := navFiles["messy.fern"]
	first := strings.Replace(strings.Replace(messy, "a():i32{", "a(): i32 {", 1), "1+2", "1 + 2", 1)
	format("format/first", 0, 2, 1, first)
	format("format/second", 4, 6, 1, messy)
	format("format/one-line", 9, 10, 0, strings.Replace(strings.Replace(messy, "c():i32{", "c(): i32 {", 1), "4+5", "4 + 5", 1))
	format("format/all", 0, 15, 0, strings.Replace(strings.Replace(first, "c():i32{", "c(): i32 {", 1), "4+5", "4 + 5", 1))

	organize := func(name, file string, only []string, want string) {
		context := lspMsg{"diagnostics": []lspMsg{}}
		if only != nil {
			context["only"] = only
		}
		edits(name, "textDocument/codeAction", file, lspMsg{"range": rng(0, 0, 0), "context": context}, want, func(t *testing.T, result json.RawMessage) []lspEdit {
			var actions []struct {
				Kind string `json:"kind"`
				Edit struct {
					Changes map[string][]lspEdit `json:"changes"`
				} `json:"edit"`
			}
			decode(t, result, &actions)
			var es []lspEdit
			for _, a := range actions {
				if a.Kind != "source.organizeImports" {
					t.Errorf("the action has the kind %q", a.Kind)
				}
				es = append(es, a.Edit.Changes[fileURI(filepath.Join(dir, file))]...)
			}
			return es
		})
	}
	sorted := "import \"std/array\";\nimport \"std/option\";\nimport \"./shape\";\n" + navFiles["main.fern"][strings.Index(navFiles["main.fern"], "\nconst"):]
	organize("organize/any", "main.fern", nil, sorted)
	organize("organize/source", "main.fern", []string{"source"}, sorted)
	organize("organize/quickfix", "main.fern", []string{"quickfix"}, navFiles["main.fern"])
	organize("organize/in-order", "shape.fern", nil, navFiles["shape.fern"])
	probeLSP(t, s, dir, []string{"main.fern", "shape.fern", "doc.fern.md", "messy.fern"}, probes)
}

func TestSelfHostLSPWorkspaceSymbolX86_64(t *testing.T) {
	s := buildLSPServers(t)
	dir := t.TempDir()
	writeTree(t, dir, navFiles)
	asks := []struct {
		query string
		want  []string
	}{
		{"Box", []string{"Box 23 shape.fern 12:11-14 in shape.fern", "farBox 12 sub/far.fern 0:13-19 in far.fern", "liveBox 12 messy.fern 0:9-16 in messy.fern", "swap_boxes 12 sub/far.fern 6:13-23 in far.fern"}},
		{"hdn", []string{"Hidden 23 sub/far.fern 4:18-24 in far.fern"}},
		{"wide", []string{"wide 6 shape.fern 28:25-29 in Box"}},
		{"SIDE", []string{"SIDE 14 main.fern 5:6-10 in main.fern"}},
		{"Kind", []string{"Kind 10 shape.fern 14:9-13 in shape.fern"}},
		{"Area", []string{"Area 11 shape.fern 4:10-14 in shape.fern", "area 6 shape.fern 5:24-28 in Self", "area 6 shape.fern 17:23-27 in Box", "area 6 shape.fern 23:23-27 in i32"}},
		{"one", []string{"one 12 doc.fern.md 6:9-12 in doc.fern.md"}},
		{"words", []string{}},
	}
	// An open document has its own text, and not the one of its file.
	msgs := []lspMsg{
		{"id": 1, "method": "initialize", "params": lspMsg{"rootUri": fileURI(dir)}},
		lspOpen(fileURI(filepath.Join(dir, "messy.fern")), "function liveBox(): i32 { 0 }\n"),
	}
	for i, a := range asks {
		msgs = append(msgs, lspMsg{"id": 100 + i, "method": "workspace/symbol", "params": lspMsg{"query": a.query}})
	}
	frames, code := runLSP(t, s.selfHost(), append(msgs, lspShutdownExit()...))
	if code != 0 {
		t.Fatalf("server exited %d", code)
	}
	for i, a := range asks {
		t.Run(a.query, func(t *testing.T) {
			var found []struct {
				Name      string `json:"name"`
				Kind      int    `json:"kind"`
				Container string `json:"containerName"`
				Location  struct {
					URI   string   `json:"uri"`
					Range lspRange `json:"range"`
				} `json:"location"`
			}
			decode(t, response(t, frames, jsonInt(100+i)).Result, &found)
			got := []string{}
			for _, f := range found {
				got = append(got, fmt.Sprintf("%s %d %s %s in %s", f.Name, f.Kind, relFile(t, dir, f.Location.URI), rangeText(f.Location.Range), f.Container))
			}
			if !reflect.DeepEqual(got, a.want) {
				t.Errorf("got %q, want %q", got, a.want)
			}
		})
	}
}
