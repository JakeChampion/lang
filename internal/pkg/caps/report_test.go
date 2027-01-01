package caps_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/check/constfold"
	"github.com/jakechampion/lang/internal/pkg/caps"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/syntax/ast"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, src := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func loadChecked(t *testing.T, entry string) *ast.Program {
	t.Helper()
	prog, _, err := modload.Load(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err := constfold.Fold(prog, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := checker.Check(prog); err != nil {
		t.Fatal(err)
	}
	return prog
}

func rootOnly(module string) string {
	if strings.HasPrefix(module, "stdlib://") {
		return ""
	}
	return "(root)"
}

func TestAnalyzeTransitiveAcrossModules(t *testing.T) {
	root := writeTree(t, map[string]string{
		"main.fern": `import "./util";
function main(): i32 {
  util.read_it();
  return 0;
}`,
		"util.fern": `import "std/filesystem";
pub function read_it(): () {
  let _ = filesystem.read("/etc/hostname");
}`,
	})
	prog := loadChecked(t, filepath.Join(root, "main.fern"))
	pkgOf := func(module string) string {
		switch {
		case strings.HasPrefix(module, "stdlib://"):
			return ""
		case strings.HasSuffix(module, "util.fern"):
			return "util"
		default:
			return "(root)"
		}
	}
	rows := caps.Analyze(prog, pkgOf)
	if len(rows) != 2 || rows[0].Package != "(root)" || rows[1].Package != "util" {
		t.Fatalf("want (root) + util rows, got %+v", rows)
	}
	if len(rows[0].Uses) != 1 || rows[0].Uses[0].Capability != "fs" {
		t.Fatalf("want fs only on (root), got %+v", rows[0].Uses)
	}
	wantChain := []string{"main", "util__read_it", "filesystem__read", "read_file"}
	if got := rows[0].Uses[0].Chain; strings.Join(got, "|") != strings.Join(wantChain, "|") {
		t.Fatalf("(root) chain: got %v, want %v", got, wantChain)
	}
	if len(rows[1].Uses) != 1 || strings.Join(rows[1].Uses[0].Chain, "|") != "util__read_it|filesystem__read|read_file" {
		t.Fatalf("util chain: got %+v", rows[1].Uses)
	}
}

func TestAnalyzeClosureDefinitionSiteAttribution(t *testing.T) {
	root := writeTree(t, map[string]string{
		"app/fern.toml": "[package]\nname = \"app\"\n[dependencies]\nhelper = { path = \"../helper\" }\n",
		"app/main.fern": `import "std/net";
import "helper";
function main(): i32 {
  return helper.run((host: i32): i32 => {
    return match net.listen_with(host, net.listen_options()) { Ok(s) => s.fd, Err(_) => -1 };
  });
}`,
		"helper/fern.toml": "[package]\nname = \"helper\"\n",
		"helper/lib.fern": `pub function run(f: (i32) => i32): i32 {
  return f(1);
}`,
	})
	prog := loadChecked(t, filepath.Join(root, "app", "main.fern"))
	pkgOf := func(module string) string {
		switch {
		case strings.HasPrefix(module, "stdlib://"):
			return ""
		case strings.Contains(module, string(filepath.Separator)+"helper"+string(filepath.Separator)):
			return "helper"
		default:
			return "app"
		}
	}
	rows := caps.Analyze(prog, pkgOf)
	if len(rows) != 2 {
		t.Fatalf("want app + helper rows, got %+v", rows)
	}
	app, helper := rows[0], rows[1]
	if app.Package != "app" || helper.Package != "helper" {
		t.Fatalf("row order: got %q, %q", app.Package, helper.Package)
	}
	if len(app.Uses) != 1 || app.Uses[0].Capability != "net" {
		t.Fatalf("app should report net (closure defined there), got %+v", app.Uses)
	}
	wantChain := []string{"main", "net__listen_with", "net__listen_at", "tcp_listen_with"}
	if got := app.Uses[0].Chain; strings.Join(got, "|") != strings.Join(wantChain, "|") {
		t.Fatalf("app chain: got %v, want %v", got, wantChain)
	}
	if len(helper.Uses) != 0 {
		t.Fatalf("helper only invokes the caller's closure; want no uses, got %+v", helper.Uses)
	}
}

func TestAnalyzeUncalledDeclaredFunctionCounts(t *testing.T) {
	root := writeTree(t, map[string]string{
		"main.fern": `import "std/net";
function main(): i32 { return 0; }
function stray(): i32 {
  return match net.listen_with(1, net.listen_options()) { Ok(s) => s.fd, Err(_) => -1 };
}`,
	})
	prog := loadChecked(t, filepath.Join(root, "main.fern"))
	rows := caps.Analyze(prog, rootOnly)
	if len(rows) != 1 || len(rows[0].Uses) != 1 || rows[0].Uses[0].Capability != "net" {
		t.Fatalf("stray() is declared, so net must be reported: %+v", rows)
	}
	wantChain := []string{"stray", "net__listen_with", "net__listen_at", "tcp_listen_with"}
	if got := rows[0].Uses[0].Chain; strings.Join(got, "|") != strings.Join(wantChain, "|") {
		t.Fatalf("chain: got %v, want %v", got, wantChain)
	}
}

func TestAnalyzeFunctionValueEdge(t *testing.T) {
	root := writeTree(t, map[string]string{
		"main.fern": `import "std/net";
function probe(host: i32): i32 {
  return match net.listen_with(host, net.listen_options()) { Ok(s) => s.fd, Err(_) => -1 };
}
function apply(f: (i32) => i32): i32 {
  return f(1);
}
function main(): i32 {
  return apply(probe);
}`,
	})
	prog := loadChecked(t, filepath.Join(root, "main.fern"))
	rows := caps.Analyze(prog, rootOnly)
	if len(rows) != 1 || len(rows[0].Uses) != 1 || rows[0].Uses[0].Capability != "net" {
		t.Fatalf("want net via the probe function value: %+v", rows)
	}
}

func TestFormat(t *testing.T) {
	rows := []caps.Row{
		{Package: "app", Uses: []caps.Use{
			{Capability: "fs", Chain: []string{"main", "lib__save", "write_file"}},
			{Capability: "net", Chain: []string{"main", "fetch__send", "tcp_connect_with"}},
		}},
		{Package: "helper", Uses: nil},
	}
	got := caps.Format(rows)
	want := "app  fs,net  (example: main → lib__save → write_file)\n" +
		"helper  -\n"
	if got != want {
		t.Fatalf("caps.Format:\ngot  %q\nwant %q", got, want)
	}
}

func TestUngatedBuiltinsAreNotCapabilities(t *testing.T) {
	root := writeTree(t, map[string]string{
		"main.fern": `function main(): i32 {
  print("hello");
  return 0;
}`,
	})
	prog := loadChecked(t, filepath.Join(root, "main.fern"))
	rows := caps.Analyze(prog, rootOnly)
	for _, r := range rows {
		for _, u := range r.Uses {
			if u.Capability == "" {
				t.Fatalf("package %q reported a capability with an empty name (chain %v)", r.Package, u.Chain)
			}
		}
		if len(r.Uses) != 0 {
			t.Errorf("package %q: print is ungated, want no capabilities, got %v", r.Package, r.Uses)
		}
	}
}

// std/worker closes its pipe by number, which gives a package no network. A
// package that closes a number itself needs the privileged grant.
func TestAnalyzeDescriptorCloseIsNotNet(t *testing.T) {
	root := writeTree(t, map[string]string{
		"main.fern": `import "./closer";
import "./pool";
function main(): i32 {
  return closer.shut(3) + pool.three();
}`,
		"closer.fern": `pub function shut(fd: i32): i32 {
  return unsafe { __fd_close(fd) };
}`,
		"pool.fern": `import "std/worker";
pub function three(): i32 {
  return worker.spawn((): i32 => 3).join();
}`,
	})
	prog := loadChecked(t, filepath.Join(root, "main.fern"))
	pkgOf := func(module string) string {
		switch {
		case strings.HasPrefix(module, "stdlib://"):
			return ""
		case strings.HasSuffix(module, "closer.fern"):
			return "closer"
		case strings.HasSuffix(module, "pool.fern"):
			return "pool"
		default:
			return "(root)"
		}
	}
	got := map[string]string{}
	for _, r := range caps.Analyze(prog, pkgOf) {
		var names []string
		for _, u := range r.Uses {
			names = append(names, u.Capability)
		}
		got[r.Package] = strings.Join(names, ",")
	}
	if got["closer"] != "privileged" || got["pool"] != "fs,subprocess" {
		t.Fatalf("want closer privileged and pool fs,subprocess, got %v", got)
	}
}

// A raw memory access is a privileged use: a dependency that reads memory the
// kernel owns needs the privileged grant.
func TestAnalyzeRawMemoryAccessIsPrivileged(t *testing.T) {
	root := writeTree(t, map[string]string{
		"main.fern": `import "./tables";
function main(): i32 {
  return tables.entry(4096 as usize) as i32;
}`,
		"tables.fern": `pub function entry(at: usize): i64 {
  unsafe {
    return __mem_load64(at);
  }
}`,
	})
	prog := loadChecked(t, filepath.Join(root, "main.fern"))
	pkgOf := func(module string) string {
		switch {
		case strings.HasPrefix(module, "stdlib://"):
			return ""
		case strings.HasSuffix(module, "tables.fern"):
			return "tables"
		default:
			return "(root)"
		}
	}
	rows := caps.Analyze(prog, pkgOf)
	if len(rows) != 2 || rows[1].Package != "tables" {
		t.Fatalf("want (root) + tables rows, got %+v", rows)
	}
	if len(rows[1].Uses) != 1 || rows[1].Uses[0].Capability != "privileged" {
		t.Fatalf("want privileged on tables, got %+v", rows[1].Uses)
	}
	if got := strings.Join(rows[1].Uses[0].Chain, "|"); got != "tables__entry|__mem_load64" {
		t.Fatalf("tables chain: got %v", got)
	}
}

// A raw builtin in a function of a package counts for that package and for
// each package that reaches it. A call site in the standard library does not
// count for the caller.
func TestAnalyzeRawBuiltinIsPrivilegedOutsideTheStandardLibrary(t *testing.T) {
	root := writeTree(t, map[string]string{
		"main.fern": `import "./dep";
import "./words";
function main(): i32 {
  return dep.peek() + words.shout("a");
}`,
		"dep.fern": `pub function peek(): i32 {
  unsafe {
    let p = __alloc(8);
    __store_u8(p, 33);
    return __load_u8(p) as i32;
  }
}`,
		"words.fern": `import "std/string";
pub function shout(s: string): i32 {
  return s.trim().repeat(2).len();
}`,
	})
	prog := loadChecked(t, filepath.Join(root, "main.fern"))
	pkgOf := func(module string) string {
		switch {
		case strings.HasPrefix(module, "stdlib://"):
			return ""
		case strings.HasSuffix(module, "dep.fern"):
			return "dep"
		case strings.HasSuffix(module, "words.fern"):
			return "words"
		default:
			return "(root)"
		}
	}
	uses := map[string][]caps.Use{}
	for _, r := range caps.Analyze(prog, pkgOf) {
		uses[r.Package] = r.Uses
	}
	if got := uses["dep"]; len(got) != 1 || got[0].Capability != "privileged" || strings.Join(got[0].Chain, "|") != "dep__peek|__alloc" {
		t.Errorf("dep: want privileged through dep__peek|__alloc, got %+v", got)
	}
	if got := uses["words"]; len(got) != 0 {
		t.Errorf("words calls only the standard library, want no capability, got %+v", got)
	}
	if got := uses["(root)"]; len(got) != 1 || got[0].Capability != "privileged" {
		t.Errorf("(root) reaches dep, want privileged, got %+v", got)
	}
}

// A C import of a package is privileged: the C function can do anything.
// The chain ends at the C symbol. A C import of the standard library does
// not count for the caller.
func TestAnalyzeCImportIsPrivileged(t *testing.T) {
	root := writeTree(t, map[string]string{
		"main.fern": `import "./elf";
import "./mac";
function main(): i32 {
  return elf.pid() + mac.display();
}`,
		"elf.fern": `@import("libc.so.6", "getpid")
function c_getpid(): i32;
pub function pid(): i32 {
  return c_getpid();
}`,
		"mac.fern": `@import("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", "CGMainDisplayID")
function main_display(): u32;
pub function display(): i32 {
  return main_display() as i32;
}`,
	})
	prog := loadChecked(t, filepath.Join(root, "main.fern"))
	pkgOf := func(module string) string {
		switch {
		case strings.HasPrefix(module, "stdlib://"):
			return ""
		case strings.HasSuffix(module, "elf.fern"):
			return "elf"
		case strings.HasSuffix(module, "mac.fern"):
			return "mac"
		default:
			return "(root)"
		}
	}
	uses := map[string][]caps.Use{}
	for _, r := range caps.Analyze(prog, pkgOf) {
		uses[r.Package] = r.Uses
	}
	if got := uses["elf"]; len(got) != 1 || got[0].Capability != "privileged" || strings.Join(got[0].Chain, "|") != "elf__c_getpid|getpid" {
		t.Errorf("elf: want privileged through elf__c_getpid|getpid, got %+v", got)
	}
	if got := uses["mac"]; len(got) != 1 || got[0].Capability != "privileged" || got[0].Chain[len(got[0].Chain)-1] != "CGMainDisplayID" {
		t.Errorf("mac: want privileged ending at CGMainDisplayID, got %+v", got)
	}
}
