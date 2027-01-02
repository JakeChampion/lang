package checker

import (
	"strings"
	"testing"
)

// A map literal local takes its key and value types from its first typed
// use, as an array literal local does.
func TestLiteralMapLocalTakesItsFirstTypedUse(t *testing.T) {
	const head = "import \"core/map\";\nimport \"std/option\";\n"
	for _, tc := range []struct{ name, body string }{
		{"whole local", `let m = Map { "a": 1 }; let k: Map[string, u8] = m;`},
		{"wider whole local", `let m = Map { 1: 2 }; let n: Map[i64, i64] = m;`},
		{"float column", `let m = Map { 1: 2.5 }; let k: Map[i64, f32] = m;`},
		{"get", `let m = Map { 1: 2 }; let o: Option[u8] = m.get(1);`},
		{"get then unwrap_or", `let m = Map { 1: 2 }; let x: u8 = m.get(1).unwrap_or(0);`},
		{"get_or", `let m = Map { 1: 2 }; let x: u8 = m.get_or(1, 0);`},
		{"result of insert", `let m = Map { "a": 1 }; let n = m.insert("b", 2); let k: Map[string, u8] = n;`},
		{"result of remove", `let m = Map { "a": 1 }; let n = m.remove("b"); let k: Map[string, u8] = n;`},
		{"float element of values", `let m = Map { 1: 2.5 }; let x: f32 = m.values()[0];`},
		{"typed insert value", `let m = Map { "a": 1 }; let x: u8 = 5; m = m.insert("b", x);`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := head + "function main(): i32 { " + tc.body + " return 0; }\n"
			if err := checkModuleSource(t, src); err != nil {
				t.Fatalf("want a clean check, got: %v\n%s", err, src)
			}
		})
	}
	for _, tc := range []struct{ name, body, want string }{
		{"second use", `let m = Map { "a": 1 }; let k: Map[string, u8] = m; let j: Map[string, i64] = m;`, "expected Map[string, i64], got Map[string, u8]"},
		{"result and local", `let m = Map { "a": 1 }; let n = m.insert("b", 2); let k: Map[string, u8] = n; let j: Map[string, i64] = m;`, "expected Map[string, i64], got Map[string, u8]"},
		{"literal past the use", `let m = Map { "a": 300 }; let k: Map[string, u8] = m;`, "literal 300 does not fit in u8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := head + "function main(): i32 { " + tc.body + " return 0; }\n"
			err := checkModuleSource(t, src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got: %v\n%s", tc.want, err, src)
			}
		})
	}
}
