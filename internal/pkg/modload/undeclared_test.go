package modload

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadWithLib(t *testing.T, src, lib string) error {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lib.fern"), []byte(lib), 0o644); err != nil {
		t.Fatalf("write lib: %v", err)
	}
	entry := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
		t.Fatalf("write entry: %v", err)
	}
	_, _, err := Load(entry)
	return err
}

func TestUndeclaredNameIsNotReportedAsUnexported(t *testing.T) {
	lib := `struct Hidden { v: i32 }
function hidden_fn(): i32 { return 1; }
const HIDDEN_C: i32 = 3;
pub struct Shown { v: i32 }
pub function shown_fn(): i32 { return 1; }
`
	cases := []struct {
		name       string
		src        string
		wantSubstr string
		notSubstr  string
	}{
		{
			name:       "undeclared type",
			src:        `import "./lib";` + "\n" + `function main(): i32 { let q: lib.NoSuchType = 0; return 0; }`,
			wantSubstr: `module "lib" has no type "NoSuchType"`,
			notSubstr:  "is not exported",
		},
		{
			name:       "undeclared function",
			src:        `import "./lib";` + "\n" + `function main(): i32 { return lib.no_such_fn(); }`,
			wantSubstr: `module "lib" has no function "no_such_fn"`,
			notSubstr:  "is not exported",
		},
		{
			name:       "private type still reports not exported",
			src:        `import "./lib";` + "\n" + `function main(): i32 { let q: lib.Hidden = 0; return 0; }`,
			wantSubstr: "lib.Hidden is not exported",
			notSubstr:  "has no type",
		},
		{
			name:       "private function still reports not exported",
			src:        `import "./lib";` + "\n" + `function main(): i32 { return lib.hidden_fn(); }`,
			wantSubstr: "lib.hidden_fn is not exported",
			notSubstr:  "has no function",
		},
		{
			name:       "private const still reports not exported",
			src:        `import "./lib";` + "\n" + `function main(): i32 { return lib.HIDDEN_C; }`,
			wantSubstr: "lib.HIDDEN_C is not exported",
			notSubstr:  "has no",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := loadWithLib(t, tc.src, lib)
			if err == nil {
				t.Fatalf("expected an error")
			}
			got := err.Error()
			if !strings.Contains(got, tc.wantSubstr) {
				t.Fatalf("wanted %q in:\n%s", tc.wantSubstr, got)
			}
			if strings.Contains(got, tc.notSubstr) {
				t.Fatalf("did not want %q in:\n%s", tc.notSubstr, got)
			}
		})
	}
}

// A type has no position of its own. The error for a type that a module does
// not declare has the position of the declaration that holds the type.
func TestUndeclaredTypeHasThePositionOfItsDeclaration(t *testing.T) {
	lib := "pub struct Shown { v: i32 }\n"
	cases := []struct {
		name string
		src  string
		pos  string
	}{
		{"return type", "import \"./lib\";\nfunction f(a: i32): lib.Nope { return a; }\nfunction main(): i32 { return 0; }", "2:1"},
		{"parameter", "import \"./lib\";\n\nfunction f(a: lib.Nope): i32 { return 1; }\nfunction main(): i32 { return 0; }", "3:1"},
		{"struct field", "import \"./lib\";\nstruct P { a: lib.Nope }\nfunction main(): i32 { return 0; }", "2:1"},
		{"local", "import \"./lib\";\nfunction main(): i32 {\n  let q: lib.Nope = 0;\n  return 0;\n}", "3:3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := loadWithLib(t, tc.src, lib)
			if err == nil {
				t.Fatalf("expected an error")
			}
			got := err.Error()
			if !strings.Contains(got, `module "lib" has no type "Nope"`) || !strings.Contains(got, tc.pos) {
				t.Fatalf("wanted the missing type at %s in:\n%s", tc.pos, got)
			}
		})
	}
}

func TestUndeclaredNameSuggestsAnExportedNeighbour(t *testing.T) {
	lib := `pub function shown_fn(): i32 { return 1; }
pub struct Shown { v: i32 }
`
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "near-miss function",
			src:  `import "./lib";` + "\n" + `function main(): i32 { return lib.shown_fnn(); }`,
			want: `did you mean "shown_fn"?`,
		},
		{
			name: "near-miss type",
			src:  `import "./lib";` + "\n" + `function main(): i32 { let q: lib.Shwon = 0; return 0; }`,
			want: `did you mean "Shown"?`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := loadWithLib(t, tc.src, lib)
			if err == nil {
				t.Fatalf("expected an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wanted %q in:\n%s", tc.want, err.Error())
			}
		})
	}
}

func TestNoSuggestionOfAMuchShorterName(t *testing.T) {
	lib := "pub function on(): i32 { return 1; }\npub function join_lines(): i32 { return 2; }\n"
	err := loadWithLib(t, `import "./lib";`+"\n"+`function main(): i32 { return lib.join(); }`, lib)
	if err == nil {
		t.Fatalf("expected an error")
	}
	if !strings.Contains(err.Error(), `module "lib" has no function "join"`) || strings.Contains(err.Error(), "did you mean") {
		t.Fatalf("wanted the missing function and no neighbour in:\n%s", err.Error())
	}
}

func TestNoSuggestionWhenNothingIsClose(t *testing.T) {
	lib := `pub function shown_fn(): i32 { return 1; }` + "\n"
	err := loadWithLib(t, `import "./lib";`+"\n"+`function main(): i32 { return lib.zzzzzzqqqqq(); }`, lib)
	if err == nil {
		t.Fatalf("expected an error")
	}
	if strings.Contains(err.Error(), "did you mean") {
		t.Fatalf("suggested a neighbour for an unrelated name:\n%s", err.Error())
	}
}

func TestEditDistance(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"abc", "abc", 0},
		{"abc", "abd", 1},
		{"rng_sed", "rng_seed", 1},
		{"Shwon", "Shown", 2},
		{"", "abc", 3},
		{"abc", "", 3},
	}
	for _, tc := range cases {
		if got := editDistance(tc.a, tc.b); got != tc.want {
			t.Fatalf("editDistance(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestMethodIsNotOfferedAsAModuleFunction(t *testing.T) {
	lib := `pub function (n: i32) doubled(): i32 { return n * 2; }
pub function plain_fn(): i32 { return 1; }
pub function (n: i32) both(): i32 { return n; }
pub function both(v: i32): i32 { return v; }
`
	cases := []struct {
		name      string
		src       string
		want      string
		notSubstr string
	}{
		{
			name: "method written module-qualified with no receiver names the receiver form",
			src:  `import "./lib";` + "\n" + `function main(): i32 { return lib.doubled(); }`,
			want: "lib.doubled is a method — call it on the value: `x.doubled(…)`",
		},
		{
			name: "method written module-qualified takes its first argument as the receiver",
			src:  `import "./lib";` + "\n" + `function main(): i32 { return lib.doubled(2); }`,
			want: "",
		},
		{
			name: "a pipe reaches a method",
			src:  `import "./lib";` + "\n" + `function main(): i32 { return 2 |> lib.doubled(); }`,
			want: "",
		},
		{
			name:      "a typo near a method does not suggest a module call",
			src:       `import "./lib";` + "\n" + `function main(): i32 { return lib.doubld(2); }`,
			want:      "\"doubled\" is a method, call it on the value: `x.doubled(…)`",
			notSubstr: `did you mean "doubled"?`,
		},
		{
			name:      "a typo near a plain function keeps the ordinary suggestion",
			src:       `import "./lib";` + "\n" + `function main(): i32 { return lib.plan_fn(); }`,
			want:      `did you mean "plain_fn"?`,
			notSubstr: "is a method",
		},
		{
			name:      "a name that is also a plain function still resolves",
			src:       `import "./lib";` + "\n" + `function main(): i32 { return lib.both(2); }`,
			want:      "",
			notSubstr: "is a method",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := loadWithLib(t, tc.src, lib)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("expected no error, got:\n%s", err.Error())
				}
				return
			}
			if err == nil {
				t.Fatalf("expected an error")
			}
			got := err.Error()
			if !strings.Contains(got, tc.want) {
				t.Fatalf("wanted %q in:\n%s", tc.want, got)
			}
			if tc.notSubstr != "" && strings.Contains(got, tc.notSubstr) {
				t.Fatalf("did not want %q in:\n%s", tc.notSubstr, got)
			}
		})
	}
}
