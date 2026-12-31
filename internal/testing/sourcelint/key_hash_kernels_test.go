package sourcelint

import (
	"os"
	"strings"
	"testing"
)

// The key helper module of the compiler cannot call core/cmp, so it has its
// own text of each seeded hash kernel. The two texts must stay the same.
func TestKeyHashKernelsMatchCoreCmp(t *testing.T) {
	const root = "../../../"
	cmp, err := os.ReadFile(root + "internal/stdlib/core/cmp.fern.md")
	if err != nil {
		t.Fatal(err)
	}
	names := strings.NewReplacer(
		"__hash_mix_i64", "__fern_key_mix",
		"__hash_seed_i32", "__fern_key_seed_i32",
		"__hash_seed_i64", "__fern_key_seed_i64",
		"__hash_str", "__fern_key_str",
	)
	for _, kernel := range []string{"__hash_mix_i64", "__hash_seed_i32", "__hash_seed_i64", "__hash_str"} {
		head := "pub(package) function " + kernel + "("
		_, rest, ok := strings.Cut(string(cmp), head)
		if !ok {
			t.Errorf("core/cmp has no %s", kernel)
			continue
		}
		body, _, ok := strings.Cut(rest, "\n}\n")
		if !ok {
			t.Errorf("core/cmp: no end of %s", kernel)
			continue
		}
		want := names.Replace("function " + kernel + "(" + body + "\n}\n")
		path := "compiler/runtime/templates/" + names.Replace(kernel) + ".fern"
		got, err := os.ReadFile(root + path)
		if err != nil {
			t.Error(err)
			continue
		}
		if code := withoutComments(string(got)); code != want {
			t.Errorf("%s is not the text of %s in core/cmp.\n got:\n%s\nwant:\n%s", path, kernel, code, want)
		}
	}
}

func withoutComments(src string) string {
	var out strings.Builder
	for _, line := range strings.SplitAfter(src, "\n") {
		if !strings.HasPrefix(line, "//") {
			out.WriteString(line)
		}
	}
	return out.String()
}
