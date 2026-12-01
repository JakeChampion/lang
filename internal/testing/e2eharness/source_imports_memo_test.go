package e2eharness

import (
	"reflect"
	"testing"
)

func TestSourceImportsMemoGivesTheLexedAnswer(t *testing.T) {
	for _, src := range []string{
		"import \"./util\";\npub use \"./ast\";\nlet s = \"import \\\"./no\\\";\";\n",
		"function main(): i32 { return 0; }\n",
		"let s = \"unterminated;\n",
	} {
		want, wantErr := lexSourceImports(src)
		for range 2 {
			got, err := fernSourceImports(src)
			if !reflect.DeepEqual(got, want) || (err == nil) != (wantErr == nil) {
				t.Fatalf("%q: got %v, %v; want %v, %v", src, got, err, want, wantErr)
			}
		}
	}
}
