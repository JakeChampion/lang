package checker

import (
	"strings"
	"testing"
)

func TestMapLitEntriesMustMatchInferredTypes(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{
			"key type mismatch",
			`import "core/map";
function main(): i32 { let m = Map { 1: "a", "two": "b" }; return 0; }`,
			"map key type string, expected i32",
		},
		{
			"value type mismatch",
			`import "core/map";
function main(): i32 { let m = Map { 1: "a", 2: 42 }; return 0; }`,
			"map value type i32, expected string",
		},
		{
			"struct value type mismatch",
			`import "core/map";
struct P { x: i32 }
struct Q { y: i32 }
function main(): i32 { let m = Map { 1: P { x: 1 }, 2: Q { y: 2 } }; return 0; }`,
			"map value type Q, expected P",
		},
		{
			"later value wider than the first",
			`import "core/map";
function main(): i32 { let m = Map { 1: 2, 3: 4294967296 }; return m.len(); }`,
			"literal 4294967296 does not fit in i32",
		},
		{
			"value past its annotation",
			`import "core/map";
function main(): i32 { let m: Map[string, u8] = Map { "a": 1, "b": 300 }; return m.len(); }`,
			"literal 300 does not fit in u8",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkModuleSource(t, tc.src)
			if err == nil {
				t.Fatalf("expected E045, got a clean check for:\n%s", tc.src)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("want %q, got: %v", tc.want, err)
			}
		})
	}

	for _, src := range []string{
		`import "core/map";
function main(): i32 { let m = Map { 1: "a", 2: "b" }; return m.len(); }`,
		`import "core/map";
function main(): i32 { let m = Map { 1: 2.5, 3: 4 }; return m.len(); }`,
		`import "core/map";
function main(): i32 { let m: Map[i64, i32] = Map { 1 as i64: 10, 2 as i64: 20 }; return m.len(); }`,
		`import "core/map";
function main(): i32 { let m = Map { "a": 1, "b": 2 }; return m.len(); }`,
		`import "core/map";
function main(): i32 { let m = Map { 4294967296: 2, 3: 4 }; return m.len(); }`,
		`import "core/map";
function main(): i32 { let m: Map[i64, f64] = Map { 1: 2.0, 3: 4 }; return m.len(); }`,
		`import "core/map";
function main(): i32 { let m: Map[i64, i64] = Map { 1: 2, 3: 4294967296 }; return m.len(); }`,
	} {
		if err := checkModuleSource(t, src); err != nil {
			t.Errorf("expected a clean check for:\n%s\ngot: %v", src, err)
		}
	}
}
