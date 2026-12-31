package sourcelint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The std/test suites of the example apps for Android run only when a Go test
// names them. The Go file that runs a suite has the directory of the app and
// the name of the suite. runAppIconSuite runs ui_test.fern.
func TestEachAndroidSuiteHasAGoTest(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	files, err := filepath.Glob(filepath.Join(root, "internal", "testing", "e2e", "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "examples/android/") {
			sources = append(sources, string(src))
		}
	}
	suites, err := filepath.Glob(filepath.Join(root, "examples", "android", "*", "*_test.fern"))
	if err != nil {
		t.Fatal(err)
	}
	if len(suites) == 0 || len(sources) == 0 {
		t.Fatalf("found %d suites and %d Go files of the example apps", len(suites), len(sources))
	}
	for _, suite := range suites {
		app := "examples/android/" + filepath.Base(filepath.Dir(suite))
		name := filepath.Base(suite)
		run := false
		for _, src := range sources {
			whole := strings.Contains(src, `"`+app+`/`+name+`"`)
			named := strings.Contains(src, `"`+name+`"`) || name == "ui_test.fern" && strings.Contains(src, "runAppIconSuite(t, ")
			run = run || whole || strings.Contains(src, `"`+app+`"`) && named
		}
		if !run {
			t.Errorf("no Go test runs %s/%s", app, name)
		}
	}
}
