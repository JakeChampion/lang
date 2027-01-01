package sourcelint

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/stdlib"
)

// androidNumberParams lists each `usize` parameter of a safe public function
// of std/android and std/jni. Each one is a value, not an address.
var androidNumberParams = map[string]string{
	"std/android.fern.md tell arg":                "the argument of a command",
	"std/jni.fern.md set_boolean_field value":     "a Java primitive",
	"std/jni.fern.md set_byte_field value":        "a Java primitive",
	"std/jni.fern.md set_char_field value":        "a Java primitive",
	"std/jni.fern.md set_short_field value":       "a Java primitive",
	"std/jni.fern.md set_int_field value":         "a Java primitive",
	"std/jni.fern.md set_long_field value":        "a Java primitive",
	"std/jni.fern.md set_static_long_field value": "a Java primitive",
	"std/jni.fern.md jvalue_set_int v":            "a Java primitive",
	"std/jni.fern.md write_field value":           "a Java primitive",
	"std/jni.fern.md write_static_field value":    "a Java primitive",
	"std/jni.fern.md jvalues args":                "untyped jvalue slots (#22457)",
	"std/jni.fern.md call_object values":          "untyped jvalue slots (#22457)",
	"std/jni.fern.md call_void values":            "untyped jvalue slots (#22457)",
}

var (
	safePubFunction = regexp.MustCompile(`^pub function (?:\([^)]*\) )?(\w+)\(([^{;]*)`)
	usizeParam      = regexp.MustCompile(`\b(\w+): usize\b`)
)

// A safe public function of std/android or std/jni that takes an address as
// a `usize` lets a program give the system a forged number. Such a parameter
// takes an opaque type, or the function is `pub unsafe`.
func TestAndroidSafeFunctionsTakeNoRawAddress(t *testing.T) {
	root := filepath.Join("..", "..", "stdlib")
	seen := map[string]bool{}
	files := 0
	err := filepath.WalkDir(filepath.Join(root, "std"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		inScope := rel == "std/android.fern.md" || rel == "std/jni.fern.md" || strings.HasPrefix(rel, "std/android/") || strings.HasPrefix(rel, "std/jni/")
		if entry.IsDir() || !inScope || !(strings.HasSuffix(rel, ".fern") || strings.HasSuffix(rel, ".fern.md")) {
			return nil
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(rel, ".fern.md") {
			// The examples in the prose are not functions of the module.
			module, err := stdlib.ReadModule(stdlib.ModuleName(rel))
			if err != nil {
				return err
			}
			text = []byte(module.Code)
		}
		files++
		for n, line := range strings.Split(string(text), "\n") {
			m := safePubFunction.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			for _, p := range usizeParam.FindAllStringSubmatch(m[2], -1) {
				key := rel + " " + m[1] + " " + p[1]
				seen[key] = true
				if _, ok := androidNumberParams[key]; !ok {
					t.Errorf("%s: line %d of the code: the safe function %q takes %q as a usize: give the parameter an opaque type, make the function `pub unsafe`, or list a value parameter in androidNumberParams", rel, n+1, m[1], p[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 {
		t.Fatalf("read %d files of std/android and std/jni, want at least 100", files)
	}
	var stale []string
	for key := range androidNumberParams {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("androidNumberParams lists %q, which no safe public function has: remove the row", key)
	}
}
