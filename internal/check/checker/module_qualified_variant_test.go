package checker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/pkg/modload"
)

func loadCheckFiles(t *testing.T, files map[string]string, entry string) error {
	t.Helper()
	dir := t.TempDir()
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prog, _, err := modload.Load(filepath.Join(dir, entry))
	if err != nil {
		return err
	}
	_, err = Check(prog)
	return err
}

func TestModuleQualifiedVariant(t *testing.T) {
	const lib = "pub enum Shape { Circle(i32), Unit, Other(i32) }\n" +
		"pub function area(s: Shape): i32 { match (s) { Circle(r) => { return r * r; }, Unit => { return 1; }, Shape.Other(n) => { return n; } } }\n" +
		"pub function Unit(): i32 { return 7; }\n"

	t.Run("constructs and matches through the module", func(t *testing.T) {
		err, _ := checkFiles(t, map[string]string{
			"lib.fern": lib,
			"main.fern": "import \"./lib\";\n" +
				"function main(): i32 {\n" +
				"    let c: lib.Shape = lib.Circle(3);\n" +
				"    let o: lib.Shape = lib.Other(5);\n" +
				"    let total: i32 = 0;\n" +
				"    match (c) { lib.Circle(r) => { total = total + r; }, _ => { return 1; } }\n" +
				"    match (o) { lib.Other(n) => { total = total + n; }, _ => { return 2; } }\n" +
				"    match (Some(o)) { Some(lib.Other(n)) => { total = total + n; }, _ => { return 3; } }\n" +
				"    match ((c, 1)) { (lib.Circle(r), 1) => { total = total + r; }, _ => { return 4; } }\n" +
				"    return total + lib.area(o);\n" +
				"}\n",
		}, "main.fern")
		if err != nil {
			t.Fatalf("mod.Variant must resolve in every position:\n%v", err)
		}
	})

	t.Run("a public function of the same name wins", func(t *testing.T) {
		err, _ := checkFiles(t, map[string]string{
			"lib.fern": lib,
			"main.fern": "import \"./lib\";\n" +
				"function main(): i32 { return lib.Unit(); }\n",
		}, "main.fern")
		if err != nil {
			t.Fatalf("lib.Unit() is lib's function:\n%v", err)
		}
	})

	t.Run("a private enum's variant is reported as not exported", func(t *testing.T) {
		err := loadCheckFiles(t, map[string]string{
			"lib.fern": "enum Hidden { H(i32) }\npub function q(): i32 { return 0; }\n",
			"main.fern": "import \"./lib\";\n" +
				"function main(): i32 { let h = lib.H(1); return lib.q(); }\n",
		}, "main.fern")
		if err == nil {
			t.Fatal("expected an error for a private enum's variant")
		}
		if !strings.Contains(err.Error(), "variant of enum Hidden, which is not exported") {
			t.Errorf("want the private-enum wording, got:\n%v", err)
		}
	})

	t.Run("a private enum's variant in a pattern is reported the same way", func(t *testing.T) {
		err := loadCheckFiles(t, map[string]string{
			"lib.fern": "enum Hidden { H(i32) }\npub function q(): i32 { return 0; }\n",
			"main.fern": "import \"./lib\";\n" +
				"function main(): i32 { match (Some(1)) { Some(lib.H(n)) => { return n; }, _ => { return 0; } } }\n",
		}, "main.fern")
		if err == nil {
			t.Fatal("expected an error for a private enum's variant")
		}
		if !strings.Contains(err.Error(), "variant of enum Hidden, which is not exported") {
			t.Errorf("want the private-enum wording, got:\n%v", err)
		}
	})

	t.Run("a name no enum declares still reports the function path", func(t *testing.T) {
		err := loadCheckFiles(t, map[string]string{
			"lib.fern": lib,
			"main.fern": "import \"./lib\";\n" +
				"function main(): i32 { let s = lib.Square(2); return 0; }\n",
		}, "main.fern")
		if err == nil || !strings.Contains(err.Error(), "module \"lib\" has no function \"Square\"") {
			t.Errorf("want the unchanged no-such-function report, got:\n%v", err)
		}
	})

	const shared = "pub enum A { Same, Key(i32), Pair { l: i32, r: i32 } }\n" +
		"pub enum B { Same, Key(i32), Pair { l: i32, r: i32 } }\n" +
		"pub function q(): i32 { return 0; }\n"

	t.Run("a variant two exported enums share takes the expected enum", func(t *testing.T) {
		err := loadCheckFiles(t, map[string]string{
			"lib.fern": shared,
			"main.fern": "import \"./lib\";\n" +
				"function pick(b: lib.B): lib.A { match (b) { lib.Same => { return lib.Same; }, lib.Key(n) => { return lib.Key(n); }, lib.Pair { l, r } => { return lib.Pair { l: r, r: l }; } } }\n" +
				"function main(): i32 { let a: lib.A = pick(lib.Key(1)); let b: lib.B = lib.Pair { l: 1, r: 2 }; return 0; }\n",
		}, "main.fern")
		if err != nil {
			t.Errorf("want each shared variant to take the enum of its position, got:\n%v", err)
		}
	})

	t.Run("a shared variant with no expected enum names the enums of the module", func(t *testing.T) {
		for form, want := range map[string]string{
			"lib.Same":                `variant "Same" is declared in multiple enums (lib.A, lib.B) — qualify the reference, e.g. ` + "`lib.A.Same` or `lib.B.Same`",
			"lib.Key(1)":              "`lib.A.Key(...)` or `lib.B.Key(...)`",
			"lib.Pair { l: 1, r: 2 }": "`lib.A.Pair { ... }` or `lib.B.Pair { ... }`",
		} {
			err := loadCheckFiles(t, map[string]string{
				"lib.fern": shared,
				"main.fern": "import \"./lib\";\n" +
					"enum Mine { Same, Key(i32), Pair { l: i32, r: i32 } }\n" +
					"function main(): i32 { let x = " + form + "; let m: Mine = " + form + "; return 0; }\n",
			}, "main.fern")
			if err == nil || !strings.Contains(err.Error(), want) || strings.Count(err.Error(), "is declared in multiple enums") != 2 {
				t.Errorf("%s: want two reports with %q, got:\n%v", form, want, err)
			}
		}
	})

	t.Run("a shared variant of re-exported enums takes the expected enum", func(t *testing.T) {
		files := map[string]string{
			"one.fern":   "pub enum A { Same, OnlyA }\n",
			"two.fern":   "pub enum B { Same, OnlyB }\n",
			"lib.fern":   "pub use \"./one\".{A};\npub use \"./two\".{B};\npub enum C { Same, OnlyC }\n",
			"other.fern": "pub enum D { Same }\n",
			"main.fern": "import \"./lib\";\n" +
				"function f(b: lib.B): lib.A { match (b) { lib.Same => { return lib.Same; }, lib.OnlyB => { return lib.OnlyA; } } }\n" +
				"function main(): i32 { let c: lib.C = lib.Same; let a = f(lib.Same); return 0; }\n",
		}
		if err := loadCheckFiles(t, files, "main.fern"); err != nil {
			t.Errorf("want the facade's shared variant to take the enum of its position, got:\n%v", err)
		}
		files["main.fern"] = "import \"./lib\";\nimport \"./other\";\n" +
			"function main(): i32 { let x = lib.Same; let d: other.D = other.Same; match (d) { lib.Same => { return 1; } } }\n"
		err := loadCheckFiles(t, files, "main.fern")
		if err == nil || !strings.Contains(err.Error(), "(lib.C, lib.A, lib.B)") || !strings.Contains(err.Error(), "variant pattern qualifier names module") {
			t.Errorf("want the facade's enums in the E036 report and an E029 for the pattern, got:\n%v", err)
		}
	})

	t.Run("a local does not hide a module-qualified variant", func(t *testing.T) {
		err := loadCheckFiles(t, map[string]string{
			"lib.fern": shared,
			"main.fern": "import \"./lib\";\n" +
				"function main(): i32 { let Same = 1; let Key = 2; let a: lib.A = lib.Same; let b: lib.B = lib.Key(Key); let f = (): lib.A => lib.Same; return Same; }\n",
		}, "main.fern")
		if err != nil {
			t.Errorf("want the variants, got:\n%v", err)
		}
	})

	t.Run("the module qualifier must name the enum's module", func(t *testing.T) {
		err, _ := checkFiles(t, map[string]string{
			"lib.fern":   lib,
			"other.fern": "pub enum Shape { Circle(i32) }\n",
			"main.fern": "import \"./lib\";\nimport \"./other\";\n" +
				"function main(): i32 { let c: lib.Shape = lib.Circle(1); match (c) { other.Circle(r) => { return r; }, _ => { return 0; } } }\n",
		}, "main.fern")
		if err == nil || !strings.Contains(err.Error(), "variant pattern qualifier names module") {
			t.Errorf("want E029 for a qualifier naming the wrong module, got:\n%v", err)
		}
	})

	t.Run("the E036 hint spells the module form for an imported enum", func(t *testing.T) {
		err, _ := checkFiles(t, map[string]string{
			"lib.fern": lib,
			"main.fern": "import \"./lib\";\n" +
				"function main(): i32 { let o = Other(1); return 0; }\n",
		}, "main.fern")
		if err == nil {
			t.Fatal("expected E036 for the ambiguous bare variant")
		}
		msg := err.Error()
		for _, want := range []string{"`IoError.Other(...)`", "`lib.Other(...)`"} {
			if !strings.Contains(msg, want) {
				t.Errorf("hint should offer %s:\n%s", want, msg)
			}
		}
	})
}

func TestVariantPatternSharesStructName(t *testing.T) {
	const lib = `pub struct Group { n: i32 }
pub struct Quiet { n: i32 }
pub enum Event { Group(Group), Quiet }
pub function event(): Event { return Event.Group(Group { n: 7 }); }
`
	for _, tc := range []struct{ name, body string }{
		{"statement", `match (e) { events.Group(g) => { return g.n; }, events.Quiet => { return 0; } } return 0;`},
		{"value", `return match (e) { events.Group(g) => g.n, events.Quiet => 0 };`},
		{"nested-payload", `match (Some(e)) { Some(events.Group(g)) => { return g.n; }, _ => { return 0; } } return 0;`},
		{"nested-tuple", `match ((e, 1)) { (events.Group(g), 1) => { return g.n; }, _ => { return 0; } } return 0;`},
		{"if-let", `if let events.Group(g) = e { return g.n; } return 0;`},
		{"struct-statement", `match (events.Group { n: 7 }) { events.Group { n } => { return n; } } return 0;`},
		{"struct-value", `return match (events.Group { n: 7 }) { events.Group { n } => n };`},
		{"nested-struct", `match (Some(events.Group { n: 7 })) { Some(events.Group { n }) => { return n; }, _ => { return 0; } } return 0;`},
		{"nested-struct-rest", `match (Some(events.Group { n: 7 })) { Some(events.Group { .. }) => { return 1; }, _ => { return 0; } } return 0;`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := loadCheckFiles(t, map[string]string{
				"events.fern": lib,
				"main.fern": "import \"./events\";\nfunction f(e: events.Event): i32 { " + tc.body + " }\n" +
					"function main(): i32 { return f(events.event()); }\n",
			}, "main.fern")
			if err != nil {
				t.Fatalf("pattern shape must distinguish a variant from a struct:\n%v", err)
			}
		})
	}

	t.Run("inside-imported-module", func(t *testing.T) {
		err := loadCheckFiles(t, map[string]string{
			"events.fern": lib + `pub function local(e: Event): i32 {
  return match (e) { Group(g) => g.n, Quiet => 0 };
}
`,
			"main.fern": "import \"./events\";\nfunction main(): i32 { return events.local(events.event()); }\n",
		}, "main.fern")
		if err != nil {
			t.Fatalf("a module's own variant must keep its variant name:\n%v", err)
		}
	})

	t.Run("private-variant", func(t *testing.T) {
		err := loadCheckFiles(t, map[string]string{
			"events.fern": "pub struct Group { n: i32 }\nenum Hidden { Group(Group) }\n",
			"main.fern":   "import \"./events\";\nfunction main(): i32 { match (Some(1)) { Some(events.Group(g)) => { return 1; }, _ => { return 0; } } }\n",
		}, "main.fern")
		if err == nil || !strings.Contains(err.Error(), "variant of enum Hidden, which is not exported") {
			t.Fatalf("a public struct must not hide the private-variant diagnostic:\n%v", err)
		}
	})

	t.Run("union-member-inside-imported-module", func(t *testing.T) {
		err := loadCheckFiles(t, map[string]string{
			"events.fern": `pub struct Joined { n: i32 }
pub struct Left { n: i32 }
pub enum Event { Joined(Joined), Left(Left) }
pub function value(e: Event): i32 {
  return match (e) { Joined(g) => g.n, Left(g) => g.n };
}
pub function nested(e: Event): i32 {
  match (Some(e)) { Some(Joined(g)) => { return g.n; }, _ => { return 0; } }
  return 0;
}
pub function event(): Event { return Joined(Joined { n: 7 }); }
`,
			"main.fern": "import \"./events\";\nfunction main(): i32 { return events.value(events.event()) + events.nested(events.event()); }\n",
		}, "main.fern")
		if err != nil {
			t.Fatalf("variant patterns must keep their qualified struct names:\n%v", err)
		}
	})
}
