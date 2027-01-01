package sourcelint

import (
	"regexp"
	"testing"
)

// One job of the Android lane builds the APKs, and other jobs install them on
// an emulator. An APK or a map file that no upload list names does not get to
// those jobs.
func TestAndroidCheckedFilesAreUploaded(t *testing.T) {
	src := workflowSource(t, "android.yml")
	uploaded := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^ +(build/\S+\.(?:apk|pmtiles))$`).FindAllStringSubmatch(src, -1) {
		uploaded[m[1]] = true
	}
	checks := regexp.MustCompile(`(?m)^ +python3 .*$`).FindAllString(src, -1)
	seen := 0
	for _, line := range checks {
		for _, file := range regexp.MustCompile(`build/\S+\.(?:apk|pmtiles)`).FindAllString(line, -1) {
			seen++
			if !uploaded[file] {
				t.Errorf("a check in android.yml reads %s, but no upload list has it", file)
			}
		}
	}
	if seen == 0 {
		t.Fatal("found no check in android.yml that installs an APK")
	}
}
