package e2e

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const intentsToml = `[package]
name = "native"
lib = "app.fern"

[android]
package = "dev.fern.reader"

[[android.intent_filter]]
actions = ["android.intent.action.VIEW"]
categories = ["android.intent.category.DEFAULT", "android.intent.category.BROWSABLE"]
data = ["scheme:https", "host:example.com", "path_prefix:/books/"]

[[android.intent_filter]]
actions = ["android.intent.action.SEND"]
label = "Read, now"
categories = ["android.intent.category.DEFAULT"]
data = ["mime:text/plain", "mime:image/*"]

[[android.activity]]
name = "dev.fern.reader.Open"
exported = true
actions = ["android.intent.action.VIEW"]
categories = ["android.intent.category.DEFAULT"]
data = ["scheme:fern", "host:open", "path:/a", "path_pattern:/b/.*"]
`

// Each [[android.intent_filter]] table of fern.toml gives the first
// activity one more intent filter after its launcher filter, and each item
// of a data key gives a filter one data element with one attribute. The
// data key of an [[android.activity]] table does the same for the filter of
// that activity.
func TestApkIntentFilters(t *testing.T) {
	dir := activityApp(t, nativeApp, []string{"app.fern", "face.fern"}, intentsToml)
	path, o, err := fernApk(t, dir, "reader.apk")
	if err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	// A filter with one action, two categories and three data elements, a
	// filter with one action, one category and two data elements, and an
	// activity with its meta-data and a filter with one action, one category
	// and four data elements.
	_, plain := buildApk(t, t.TempDir())
	before := xmlElements(t, "AndroidManifest.xml", readZipEntry(t, zipOf(t, plain), "AndroidManifest.xml"))
	if n := xmlElements(t, "AndroidManifest.xml", man); n != before+21 {
		t.Errorf("the manifest has %d elements, want %d", n, before+21)
	}
	for _, s := range []string{"scheme", "host", "path", "pathPrefix", "pathPattern", "mimeType", "https", "Read, now", "example.com", "/books/", "text/plain", "image/*", "fern", "open", "/a", "/b/.*", "android.intent.category.BROWSABLE"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if tree, ok := aaptTree(t, path, "AndroidManifest.xml"); ok {
		activities := strings.Split(tree, "E: activity ")
		if len(activities) != 3 {
			t.Fatalf("the manifest has %d activity elements, want 2 in\n%s", len(activities)-1, tree)
		}
		// The filters of the first activity, in the order of the tables, after
		// the launcher filter, which has no data.
		filters := strings.Split(activities[1], "E: intent-filter")
		if len(filters) != 4 {
			t.Fatalf("the first activity has %d intent filters, want 3 in\n%s", len(filters)-1, activities[1])
		}
		if !strings.Contains(filters[1], "android.intent.action.MAIN") || strings.Contains(filters[1], "E: data") {
			t.Errorf("the launcher filter is not the first filter with no data:\n%s", filters[1])
		}
		for i, tc := range []struct {
			in   string
			data int
			want []string
		}{
			{filters[2], 3, []string{`"android.intent.action.VIEW"`, `"android.intent.category.DEFAULT"`, `"android.intent.category.BROWSABLE"`, `A: android:scheme(0x01010027)="https"`, `A: android:host(0x01010028)="example.com"`, `A: android:pathPrefix(0x0101002b)="/books/"`}},
			{filters[3], 2, []string{`A: android:label(0x01010001)="Read, now"`, `"android.intent.action.SEND"`, `"android.intent.category.DEFAULT"`, `A: android:mimeType(0x01010026)="text/plain"`, `A: android:mimeType(0x01010026)="image/*"`}},
			{activities[2], 4, []string{`"dev.fern.reader.Open"`, `"android.intent.action.VIEW"`, `A: android:scheme(0x01010027)="fern"`, `A: android:host(0x01010028)="open"`, `A: android:path(0x0101002a)="/a"`, `A: android:pathPattern(0x0101002c)="/b/.*"`}},
		} {
			if n := strings.Count(tc.in, "E: data"); n != tc.data {
				t.Errorf("the filter %d has %d data elements, want %d in\n%s", i, n, tc.data, tc.in)
			}
			for _, w := range tc.want {
				if !strings.Contains(tc.in, w) {
					t.Errorf("the filter %d has no %s in\n%s", i, w, tc.in)
				}
			}
		}
	}
	verifyApkV2(t, raw)

	// An Android App Bundle has the same filters.
	path, o, err = fernApk(t, dir, "reader.aab")
	if err != nil {
		t.Fatalf("fern -apk for a bundle: %v\n%s", err, o)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	man = readZipEntry(t, zipOf(t, raw), "base/manifest/AndroidManifest.xml")
	if !wellFormedProto(man) {
		t.Error("the manifest of the bundle is not a well-formed protocol buffer")
	}
	for _, s := range []string{"pathPrefix", "/books/", "mimeType", "image/*", "pathPattern", "/b/.*", "example.com", "Read, now"} {
		if !bytes.Contains(man, []byte(s)) {
			t.Errorf("the manifest of the bundle has no %q", s)
		}
	}
}

// An app with no [[android.intent_filter]] table and no data key has the
// manifest that it had: no data element.
func TestApkNoIntentFilter(t *testing.T) {
	dir := activityApp(t, nativeApp, []string{"app.fern", "face.fern"}, activitiesToml)
	path, o, err := fernApk(t, dir, "two.apk")
	if err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	man := readZipEntry(t, zipOf(t, raw), "AndroidManifest.xml")
	for _, s := range []string{"scheme", "mimeType", "pathPrefix"} {
		if bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest of an app with no data has the string %q", s)
		}
	}
}

// fern -apk refuses an intent filter table with a key that it does not
// have, a filter with no action, and each data item that Android cannot
// use, and writes no APK.
func TestApkIntentFilterRefusals(t *testing.T) {
	const filter = "[[android.intent_filter]]\n"
	const view = "actions = [\"android.intent.action.VIEW\"]\n"
	const activity = "[[android.activity]]\nname = \"dev.fern.two.More\"\nexported = true\n"
	for _, tc := range []struct{ tables, want string }{
		{filter + "name = \"dev.fern.two.More\"\n", "error[E088]: [[android.intent_filter]] name: unknown key (supported: label, actions, categories, data)"},
		{filter + "data = \"scheme:https\"\n", "[[android.intent_filter]] data: expected an array"},
		{filter + "label = [\"Read\"]\n", "[[android.intent_filter]] label: expected"},
		{filter + view + view, `duplicate key "actions" in [[android.intent_filter]]`},
		{filter, "[[android.intent_filter]] actions: an intent filter needs an action, and the table has none"},
		{filter + "categories = [\"android.intent.category.DEFAULT\"]\n", "[[android.intent_filter]] categories: an intent filter needs an action, and the table has no actions"},
		{filter + "data = [\"scheme:https\"]\n", "[[android.intent_filter]] data: an intent filter needs an action, and the table has no actions"},
		{filter + view + "data = [\"https://example.com\"]\n", `[[android.intent_filter]] data: takes items such as scheme:https, host:example.com, path:/a, path_prefix:/a/, path_pattern:/a/.* and mime:application/pdf (got "https://example.com")`},
		{filter + view + "data = [\"port:80\"]\n", `(got "port:80")`},
		{filter + view + "data = [\"scheme:\"]\n", `(got "scheme:")`},
		{filter + view + "data = [\"scheme:HTTPS\"]\n", `[[android.intent_filter]] data: a scheme has lower-case letters, digits, "+", "-" and "." after its first letter, and no ":" (got "HTTPS")`},
		{filter + view + "data = [\"scheme:https:\"]\n", `(got "https:")`},
		{filter + view + "data = [\"scheme:2go\"]\n", `(got "2go")`},
		{filter + view + "data = [\"mime:pdf\"]\n", `[[android.intent_filter]] data: a MIME type is TYPE/SUBTYPE, such as application/pdf or image/* (got "pdf")`},
		{filter + view + "data = [\"scheme:https\", \"host:example.com\", \"path:books\"]\n", `[[android.intent_filter]] data: a path starts with "/" (got "books")`},
		{filter + view + "data = [\"host:example.com\"]\n", "[[android.intent_filter]] data: a host needs a scheme, and the items have none"},
		{filter + view + "data = [\"scheme:https\", \"path_prefix:/books/\"]\n", "[[android.intent_filter]] data: a path needs a host, and the items have none"},
		{activity + "data = [\"mime:text/plain\"]\n", "[[android.activity]] data: an intent filter needs an action, and dev.fern.two.More has no actions"},
		{activity + view + "data = [\"mime:text\"]\n", `[[android.activity]] data: a MIME type is TYPE/SUBTYPE, such as application/pdf or image/* (got "text")`},
	} {
		toml := "[package]\nname = \"native\"\nlib = \"app.fern\"\n\n" + tc.tables
		dir := activityApp(t, nativeApp, []string{"app.fern", "face.fern"}, toml)
		path, o, err := fernApk(t, dir, "x.apk")
		if err == nil || !strings.Contains(o, tc.want) {
			t.Errorf("%q: want a refusal with %q, got %v\n%s", tc.tables, tc.want, err, o)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%q: the refusal left an APK: %v", tc.tables, err)
		}
	}
}

// The app of tests/android/intents builds with its own fern.toml. Its @jni
// class with onNewIntent is the first activity, and the activity of its
// table has a class that fern -apk writes.
func TestApkIntentsApp(t *testing.T) {
	toml, err := os.ReadFile(e2eharness.RepoPath("tests/android/intents", "fern.toml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := activityApp(t, "tests/android/intents", []string{"app.fern"}, string(toml))
	path, o, err := fernApk(t, dir, "intents.apk")
	if err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.intentstest.Main", "dev.fern.intentstest.Second", "fernintents", "pathPrefix", "text/plain"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if bytes.Contains(man, utf16le("android.app.NativeActivity")) {
		t.Error("the first activity is NativeActivity, not the @jni class of the app")
	}
	first := readZipEntry(t, zr, "classes.dex")
	checkDex(t, first)
	for _, s := range []string{"Ldev/fern/intentstest/Main;", "onNewIntent", "Landroid/content/Intent;"} {
		if !bytes.Contains(first, []byte(s)) {
			t.Errorf("classes.dex has no string %q", s)
		}
	}
	if second := readZipEntry(t, zr, "classes2.dex"); !bytes.Contains(second, []byte("Ldev/fern/intentstest/Second;")) {
		t.Error("classes2.dex has no class of the activity table")
	}
	verifyApkV2(t, raw)
}
